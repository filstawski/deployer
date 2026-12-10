package io.github.filstawski.deployer.ui.shell

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshots.Snapshot
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.layoutId
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.ui.brand.addD
import io.github.filstawski.deployer.ui.components.LineIcon
import io.github.filstawski.deployer.ui.motion.Rate
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import kotlin.math.ceil
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/** The shape a surface takes for one of its contents. */
@Immutable
data class EdgeSpec(
    /** Null: as wide, or as high, as the content. */
    val width: Dp?,
    val height: Dp?,
    /** The distance from the top or bottom of the screen. */
    val offset: Dp,
    val round: Dp,
    val roundBottom: Dp = round,
    /** Waits beyond the left edge of the screen. */
    val hidden: Boolean = false,
    /** The knob's center, from the right and from the top. */
    val knobX: Dp = round,
    val knobY: Dp = round,
    val knob: Float = 1f,
    /** 0 shows a plus, 45 a cross. */
    val knobTurn: Float = 45f,
    /** 1 when the surface is a filled button, whose color comes out of the knob. */
    val fill: Float = 0f,
    /** Covers most of the screen, so it moves more calmly. */
    val large: Boolean = false,
    /** The most height the content may take when [height] is null. */
    val most: Dp = Dp.Infinity,
)

/**
 * Where a surface is and how it looks right now. It never appears or
 * disappears: it changes from one shape into the next, or waits beyond the edge.
 */
@Stable
class EdgeState {
    private val numbers = Springs(*FloatArray(COUNT), near = 0.05f)
    private var aimed: FloatArray? = null
    private var pulled = 0f

    /** The next content appears at once instead of growing out of the last one. */
    internal var renew = false
        private set

    val x get() = numbers[X]
    val offset get() = numbers[OFFSET]
    val width get() = numbers[WIDTH].coerceAtLeast(0f)
    val height get() = numbers[HEIGHT].coerceAtLeast(0f)
    val round get() = numbers[ROUND].coerceAtLeast(0f)
    val roundBottom get() = numbers[ROUND_BOTTOM].coerceAtLeast(0f)
    internal val knob get() = Offset(width - numbers[KNOB_X], numbers[KNOB_Y])
    internal val knobScale get() = numbers[KNOB].coerceAtLeast(0f) / 100
    internal val knobTurn get() = numbers[KNOB_TURN]
    internal val fill get() = numbers[FILL].coerceAtLeast(0f) / 100

    /** Lets the next content slide in from the edge, because something else took over this surface's shape. */
    fun startOver() {
        renew = true
    }

    internal fun aim(target: FloatArray, large: Boolean, scope: CoroutineScope) {
        val before = aimed
        if (before != null && before.contentEquals(target) && !renew) return
        aimed = target
        pulled = 0f
        if (before == null || renew) {
            numbers.snapAll(*target)
            if (renew) {
                renew = false
                numbers.snap(X, -target[WIDTH] * 1.1f)
                scope.launch { numbers.to(X, target[X], Rates.Edge) }
            }
            return
        }
        scope.launch { numbers.toAll(target) { rate(it, large) } }
    }

    private fun rate(index: Int, large: Boolean): Rate = when {
        index == X -> Rates.Edge
        index == FILL -> Rates.Quick
        large -> Rates.Large
        else -> Rates.Panel
    }

    /** Follows a finger that pulls the surface toward its edge; the other way it barely gives. */
    internal fun pull(by: Float, give: Float): Float {
        pulled += by
        numbers.snap(OFFSET, (aimed ?: return 0f)[OFFSET] - if (pulled > 0) pulled else pulled / (1 - pulled / give))
        return pulled
    }

    /** Leaves with the speed of the finger: whatever comes next takes over from there. */
    internal fun letGo(velocity: Float) {
        numbers.push(OFFSET, -velocity)
        pulled = 0f
    }

    internal suspend fun settle() {
        pulled = 0f
        aimed?.let { numbers.toAll(it) { Rates.Panel } }
    }

    internal companion object {
        const val X = 0
        const val OFFSET = 1
        const val WIDTH = 2
        const val HEIGHT = 3
        const val ROUND = 4
        const val ROUND_BOTTOM = 5
        const val KNOB_X = 6
        const val KNOB_Y = 7
        const val KNOB = 8
        const val KNOB_TURN = 9
        const val FILL = 10
        const val COUNT = 11
    }
}

/** One content of a surface: shown, or fading while the next one takes over. */
@Stable
private class Sheet<M>(val mode: M, val id: Int, visible: Boolean) {
    val alpha = Animatable(if (visible) 1f else 0f)
    var leaving by mutableStateOf(false)
    var constraints: Constraints? = null
}

/**
 * The surface at the top or bottom left of the screen. Buttons, tools, and
 * panels are its contents, and it takes the shape each one asks for.
 *
 * [onKnob] is what its round end does, or null where the whole surface is the
 * button. With [onDismiss] it can be dragged away; [onPull] hears how far.
 */
@Composable
fun <M : Any> EdgeSurface(
    state: EdgeState,
    mode: M,
    spec: EdgeSpec,
    fromTop: Boolean,
    color: Color,
    knobLabel: String,
    onKnob: (() -> Unit)?,
    onDismiss: (() -> Unit)?,
    onPull: (Float) -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable (M) -> Unit,
) {
    val colors = DeployerTheme.colors
    val scope = rememberCoroutineScope()
    val sheets = remember { mutableStateListOf(Sheet(mode, 0, true)) }
    val ids = remember { intArrayOf(0) }
    remember(mode) {
        Snapshot.withoutReadObservation {
            if (sheets.lastOrNull()?.mode != mode) {
                if (state.renew) sheets.clear() else sheets.forEach { it.leaving = true }
                sheets += Sheet(mode, ++ids[0], visible = state.renew)
            }
        }
        mode
    }
    val filled = spec.fill > 0f
    val knobColor by animateColorAsState(if (filled) colors.dot else colors.panel2, tween(220), label = "knob")
    val knobInk by animateColorAsState(if (filled) colors.onDot else colors.ink, tween(220), label = "knob ink")
    val ground by animateColorAsState(color, tween(220), label = "surface")
    val path = remember { Path() }
    val petrol = remember { Path() }
    val closeAfter = with(LocalDensity.current) { CLOSE_AFTER.toPx() }
    val closeSpeed = with(LocalDensity.current) { CLOSE_SPEED.toPx() }
    val dismiss by rememberUpdatedState(onDismiss)
    val heard by rememberUpdatedState(onPull)

    Layout(
        modifier = modifier
            .layout { measurable, constraints ->
                val surface = measurable.measure(constraints)
                layout(constraints.maxWidth, constraints.maxHeight) {
                    surface.placeWithLayer(0, 0) {
                        translationX = state.x
                        translationY = if (fromTop) state.offset else constraints.maxHeight - state.height - state.offset
                        shape = EdgeOutline(state.width, state.height, state.round, state.roundBottom)
                        shadowElevation = 10.dp.toPx()
                        // Android leaves out the part of a shadow that an opaque surface hides, and cuts
                        // a few pixels too much at the lower edge. This makes it draw all of it.
                        alpha = 0.999f
                        compositingStrategy = CompositingStrategy.ModulateAlpha
                        ambientShadowColor = Color.Black.copy(alpha = 0.5f)
                        spotShadowColor = Color.Black.copy(alpha = 0.4f)
                    }
                }
            }
            .draggable(
                rememberDraggableState { by -> heard(state.pull(if (fromTop) -by else by, GIVE)) },
                Orientation.Vertical,
                enabled = onDismiss != null,
                onDragStopped = { speed ->
                    val away = if (fromTop) -speed else speed
                    if (state.pull(0f, GIVE) > closeAfter || away > closeSpeed) {
                        state.letGo(away)
                        dismiss?.invoke()
                    } else {
                        heard(0f)
                        state.settle()
                    }
                },
            )
            .drawWithContent {
                path.rewind()
                path.addD(Rect(Offset(-LINE.toPx() * 2, 0f), Size(state.width + LINE.toPx() * 2, state.height)), state.round, state.roundBottom)
                drawPath(path, ground)
                clipPath(path) {
                    drawPath(path, colors.panelLine, style = Stroke(LINE.toPx() * 2))
                    if (state.fill > 0.001f) {
                        petrol.rewind()
                        petrol.addOval(Rect(state.knob, FLOOD.toPx() * state.fill))
                        drawPath(petrol, colors.button)
                    }
                    this@drawWithContent.drawContent()
                }
            },
        content = {
            sheets.forEach { sheet ->
                key(sheet.id) {
                    Box(
                        Modifier
                            .layoutId(sheet)
                            .graphicsLayer { alpha = sheet.alpha.value }
                            .then(if (sheet.leaving) Modifier.clearAndSetSemantics { } else Modifier),
                    ) { content(sheet.mode) }
                    LaunchedEffect(sheet.leaving) {
                        if (sheet.leaving) {
                            sheet.alpha.animateTo(0f, tween(120))
                            sheets.remove(sheet)
                        } else if (sheet.alpha.value < 1f) {
                            sheet.alpha.animateTo(1f, tween(200, delayMillis = 90))
                        }
                    }
                }
            }
            Box(
                Modifier
                    .layoutId(Unit)
                    .size(48.dp)
                    .then(
                        if (onKnob != null) {
                            Modifier
                                .clickable(role = Role.Button, onClick = onKnob)
                                .semantics { contentDescription = knobLabel }
                        } else {
                            Modifier
                        },
                    ),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    Modifier
                        .size(40.dp)
                        .background(knobColor, CircleShape),
                    contentAlignment = Alignment.Center,
                ) { LineIcon(DeployerIcons.Plus, 22.dp, tint = knobInk) }
            }
        },
    ) { measurables, constraints ->
        // Every content keeps its own size while the surface around it changes.
        val placed = measurables.dropLast(1).map { m ->
            @Suppress("UNCHECKED_CAST") val sheet = m.layoutId as Sheet<M>
            if (!sheet.leaving) sheet.constraints = spec.constraints(this, constraints)
            sheet to m.measure(sheet.constraints ?: spec.constraints(this, constraints))
        }
        placed.lastOrNull()?.let { (sheet, p) -> if (!sheet.leaving) state.aim(spec.numbers(this, p.width, p.height), spec.large, scope) }
        val knob = measurables.last().measure(Constraints())
        layout(ceil(state.width).toInt(), ceil(state.height).toInt()) {
            placed.forEach { (_, p) -> p.place(0, 0) }
            knob.placeWithLayer(0, 0) {
                translationX = state.knob.x - knob.width / 2f
                translationY = state.knob.y - knob.height / 2f
                scaleX = state.knobScale
                scaleY = state.knobScale
                rotationZ = state.knobTurn
            }
        }
    }
}

private fun EdgeSpec.constraints(density: Density, screen: Constraints): Constraints = with(density) {
    val w = width?.roundToPx()
    val h = height?.roundToPx()
    val tallest = if (most == Dp.Infinity) screen.maxHeight else minOf(most.roundToPx(), screen.maxHeight)
    Constraints(w ?: 0, w ?: screen.maxWidth, h ?: 0, h ?: tallest)
}

private fun EdgeSpec.numbers(density: Density, contentWidth: Int, contentHeight: Int): FloatArray = with(density) {
    val w = width?.toPx() ?: contentWidth.toFloat()
    floatArrayOf(
        if (hidden) -w - 24.dp.toPx() else 0f,
        offset.toPx(),
        w,
        height?.toPx() ?: contentHeight.toFloat(),
        round.toPx(),
        roundBottom.toPx(),
        knobX.toPx(),
        knobY.toPx(),
        knob * 100,
        knobTurn,
        fill * 100,
    )
}

/** The surface's outline for its shadow. A new size is a new shape, which makes Android draw the shadow again. */
private data class EdgeOutline(val width: Float, val height: Float, val top: Float, val bottom: Float) : Shape {
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val most = minOf(width, height / 2)
        return Outline.Rounded(
            RoundRect(
                Rect(0f, 0f, width, height),
                topRight = CornerRadius(minOf(top, most)),
                bottomRight = CornerRadius(minOf(bottom, most)),
            ),
        )
    }
}

private val LINE = 1.dp

/** The radius at which a button's color covers it. */
private val FLOOD = 260.dp
internal const val GIVE = 160f
private val CLOSE_AFTER = 100.dp
private val CLOSE_SPEED = 600.dp
