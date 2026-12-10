package io.github.filstawski.deployer.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp as mix
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.ui.brand.Dot
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotTone
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp
import io.github.filstawski.deployer.ui.motion.share
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.dShape
import kotlinx.coroutines.delay

@Composable
fun LineIcon(icon: ImageVector, size: Dp, modifier: Modifier = Modifier, tint: Color = Color.Unspecified, description: String? = null) =
    Icon(icon, description, modifier.size(size), if (tint == Color.Unspecified) DeployerTheme.colors.ink else tint)

/**
 * The logo as a button: a D with a dot that carries the icon. It is always the
 * next useful step, so a screen has one. While that step has to wait
 * ([filled] is false) it stays pale, and fills from its dot once it is there.
 */
@Composable
fun BigButton(
    label: String,
    icon: ImageVector,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    filled: Boolean = true,
    danger: Boolean = false,
    /** The server is working on it: the dot turns. */
    working: Boolean = false,
    /** Draws itself together into its dot. */
    gathered: Boolean = false,
    /** The gathered dot turns. */
    turning: Boolean = true,
) {
    val colors = DeployerTheme.colors
    val fill = remember { Springs(if (filled) 1f else 0f) }
    val gather = remember { Springs(0f) }
    LaunchedEffect(filled) { fill.to(0, if (filled) 1f else 0f, Rates.Flow) }
    LaunchedEffect(gathered) { gather.to(0, if (gathered) 1f else 0f, Rates.Panel) }
    val both by remember { derivedStateOf { fill[0] < 0.999f } }
    val front = if (danger) colors.danger else colors.button
    val text = if (danger) colors.onDanger else colors.onButton
    val path = remember { Path() }
    val circle = remember { Path() }
    val ready by animateFloatAsState(if (enabled || working || gathered) 1f else 0.4f, tween(200), label = "enabled")

    Box(
        modifier
            .heightIn(min = 60.dp)
            .alpha(ready)
            .clickable(enabled = enabled && !working && !gathered, role = Role.Button, onClick = onClick),
    ) {
        if (both) {
            BigButtonFace(label, icon, working, colors.ink, colors.tint, colors.ink, gather, Modifier.drawBehind { path.setD(size, 0f); drawPath(path, colors.card) })
        }
        BigButtonFace(
            label, icon, working, text, if (danger) colors.onDanger.copy(alpha = 0.2f) else colors.dot, if (danger) colors.onDanger else colors.onDot, gather,
            Modifier
                .then(if (both) Modifier.clearAndSetSemantics { } else Modifier)
                .drawWithContent {
                    val g = gather[0].coerceIn(0f, 1f)
                    path.setD(size, g)
                    val f = fill[0].coerceIn(0f, 1f)
                    if (f >= 0.999f) {
                        drawPath(path, front)
                        drawContent()
                    } else if (f > 0f) {
                        circle.rewind()
                        val center = Offset(size.width - 30.dp.toPx(), size.height / 2)
                        circle.addOval(Rect(center, size.width * f))
                        clipPath(circle) {
                            drawPath(path, front)
                            this@drawWithContent.drawContent()
                        }
                    }
                },
        )
        if (gathered) {
            val ring by animateFloatAsState(if (turning) 1f else 0f, tween(160), label = "turning")
            Dot(
                DotLook.Working.copy(tone = DotTone.OnButton), 34.dp,
                Modifier
                    .align(Alignment.CenterEnd)
                    .padding(end = 13.dp)
                    .graphicsLayer { alpha = ring * share(gather[0], 0.7f, 1f) },
            )
        }
    }
}

/** A D as wide as [size], or with [gather] at 1 only the circle at its right end. */
private fun Path.setD(size: Size, gather: Float) {
    rewind()
    val r = size.height / 2
    val flat = CornerRadius(r * gather)
    addRoundRect(RoundRect(Rect(lerp(0f, size.width - size.height, gather), 0f, size.width, size.height), flat, CornerRadius(r), CornerRadius(r), flat))
}

@Composable
private fun BigButtonFace(
    label: String,
    icon: ImageVector,
    working: Boolean,
    text: Color,
    knob: Color,
    onKnob: Color,
    gather: Springs,
    modifier: Modifier,
) {
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = 60.dp)
            .graphicsLayer { alpha = 1f - share(gather[0], 0f, 0.4f) }
            .padding(start = 20.dp, end = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        SwapText(label, DeployerType.action, Modifier.weight(1f), color = text, maxLines = 1)
        Box(
            Modifier
                .size(38.dp)
                .background(knob, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (working) Dot(DotLook.Working.copy(tone = DotTone.OnDot), 26.dp) else SwapIcon(icon, 20.dp, tint = onKnob)
        }
    }
}

/** A round button beside the big one. */
@Composable
fun RoundButton(icon: ImageVector, description: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Box(
        modifier
            .size(60.dp)
            .background(DeployerTheme.colors.card, CircleShape)
            .clip(CircleShape)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) { SwapIcon(icon, 22.dp) }
}

/** An icon alone, 48 dp to touch. */
@Composable
fun IconAction(
    icon: ImageVector,
    description: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    size: Dp = 22.dp,
    tint: Color = DeployerTheme.colors.ink,
) {
    Box(
        modifier
            .size(48.dp)
            .clip(CircleShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) { SwapIcon(icon, size, tint = if (enabled) tint else tint.copy(alpha = 0.35f)) }
}

/** A word to tap, for what isn't the next step. */
@Composable
fun TextAction(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    color: Color = DeployerTheme.colors.link,
    enabled: Boolean = true,
) {
    Row(
        modifier
            .heightIn(min = 48.dp)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (icon != null) LineIcon(icon, 19.dp, tint = color)
        Text(label, style = DeployerType.strong, color = if (enabled) color else color.copy(alpha = 0.4f), maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** A small quiet button inside a card. */
@Composable
fun SmallButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, icon: ImageVector? = null) {
    val colors = DeployerTheme.colors
    Box(
        modifier
            .heightIn(min = 48.dp)
            .clickable(role = Role.Button, onClick = onClick),
        contentAlignment = Alignment.CenterStart,
    ) {
        Row(
            Modifier
                .heightIn(min = 38.dp)
                .background(colors.tint, dShape(19.dp, 4.dp))
                .padding(start = if (icon != null) 12.dp else 16.dp, end = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (icon != null) LineIcon(icon, 18.dp)
            Text(label, style = DeployerType.small, fontWeight = FontWeight.SemiBold, color = colors.ink)
        }
    }
}

/** One of the tools in the bar at the bottom. */
@Composable
fun RowScope.Tool(label: String, icon: ImageVector, enabled: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val visible by animateFloatAsState(if (enabled) 1f else 0.35f, tween(300), label = "tool")
    Column(
        modifier
            .weight(1f)
            .heightIn(min = 56.dp)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .graphicsLayer { alpha = visible },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(5.dp, Alignment.CenterVertically),
    ) {
        SwapIcon(icon, 23.dp)
        SwapText(label, DeployerType.tool, color = DeployerTheme.colors.ink, maxLines = 1, shrink = true)
    }
}

/** A text field in the shape of everything else, with its label inside. */
@Composable
fun Field(
    value: String,
    onValueChange: (String) -> Unit,
    modifier: Modifier = Modifier,
    label: String? = null,
    icon: ImageVector? = null,
    placeholder: String? = null,
    enabled: Boolean = true,
    error: Boolean = false,
    keyboard: KeyboardOptions = KeyboardOptions.Default,
    actions: KeyboardActions = KeyboardActions.Default,
    transformation: VisualTransformation = VisualTransformation.None,
    trailing: @Composable (() -> Unit)? = null,
) {
    val colors = DeployerTheme.colors
    var focused by remember { mutableStateOf(false) }
    val ring by animateColorAsState(if (error) colors.trouble else if (focused) colors.link else colors.panel2, tween(160), label = "ring")
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
        modifier = modifier
            .fillMaxWidth()
            .onFocusChanged { focused = it.isFocused }
            .semantics { contentDescription = label ?: placeholder.orEmpty() },
        enabled = enabled,
        singleLine = true,
        textStyle = DeployerType.name.copy(color = colors.ink, fontWeight = FontWeight.Normal),
        keyboardOptions = keyboard,
        keyboardActions = actions,
        visualTransformation = transformation,
        cursorBrush = SolidColor(colors.link),
        decorationBox = { inner ->
            Row(
                Modifier
                    .heightIn(min = 52.dp)
                    .background(colors.panel2, dShape(26.dp))
                    .drawBehind {
                        val w = 2.dp.toPx()
                        // Open at the edge, like the surfaces it lies on.
                        val shape = dShape(26.dp).createOutline(Size(size.width, size.height - w), layoutDirection, this)
                        translate(-w / 2, w / 2) { drawPath(Path().apply { addOutlineOf(shape) }, ring, style = Stroke(w)) }
                    }
                    .padding(start = 20.dp, end = if (trailing != null) 4.dp else 20.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (icon != null) LineIcon(icon, 20.dp, tint = colors.muted)
                if (label != null) Text(label, style = DeployerType.small, color = colors.muted, modifier = Modifier.clearAndSetSemantics { })
                Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (value.isEmpty() && placeholder != null) {
                        Text(placeholder, style = DeployerType.body, color = colors.muted, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.clearAndSetSemantics { })
                    }
                    inner()
                }
                trailing?.invoke()
            }
        },
    )
}

/** On or off. The color runs out of the dot. */
@Composable
fun Toggle(checked: Boolean, modifier: Modifier = Modifier) {
    val colors = DeployerTheme.colors
    val on = remember { Springs(if (checked) 1f else 0f) }
    LaunchedEffect(checked) { on.to(0, if (checked) 1f else 0f, Rates.Panel) }
    val path = remember { Path() }
    val fill = remember { Path() }
    Canvas(modifier.size(60.dp, 36.dp)) {
        val v = on[0].coerceIn(0f, 1f)
        val r = CornerRadius(size.height / 2)
        val flat = CornerRadius(4.dp.toPx())
        path.rewind()
        path.addRoundRect(RoundRect(Rect(Offset.Zero, size), flat, r, r, flat))
        drawPath(path, colors.panel2)
        val line = 1.5.dp.toPx()
        clipPath(path) { drawPath(path, colors.panelLine, style = Stroke(line * 2)) }
        val x = lerp(18.dp.toPx(), 42.dp.toPx(), v)
        fill.rewind()
        fill.addOval(Rect(Offset(x, size.height / 2), 62.dp.toPx() * v))
        clipPath(fill) { drawPath(path, colors.button) }
        drawCircle(mix(colors.quiet, colors.onButton, v), 12.dp.toPx(), Offset(x, size.height / 2))
    }
}

/** A row with a [Toggle], which is one thing to tap. */
@Composable
fun ToggleRow(title: String, text: String, checked: Boolean, onChange: (Boolean) -> Unit, modifier: Modifier = Modifier) {
    Row(
        modifier
            .fillMaxWidth()
            .toggleable(checked, role = Role.Switch, onValueChange = onChange)
            .padding(horizontal = 20.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, style = DeployerType.strong, color = DeployerTheme.colors.ink)
            Text(text, style = DeployerType.small, color = DeployerTheme.colors.muted)
        }
        Toggle(checked)
    }
}

/**
 * The check mark of something chosen. With [many], what isn't chosen shows an
 * empty ring, because more than one can be.
 */
@Composable
fun Tick(selected: Boolean, many: Boolean, modifier: Modifier = Modifier, size: Dp = 28.dp) {
    val colors = DeployerTheme.colors
    val motion = remember { Springs(if (many) 1f else 0f, if (selected) 1f else 0f) }
    LaunchedEffect(many, selected) {
        motion.toAll(floatArrayOf(if (many) 1f else 0f, if (selected) 1f else 0f)) { Rates.Panel }
    }
    Canvas(modifier.size(size)) { drawTick(center, this.size.minDimension / 20f, motion[0], motion[1], colors.muted, colors.button, colors.onButton) }
}

/** An empty ring at [open], a filled disc with a check mark at [selected]. */
fun DrawScope.drawTick(
    center: Offset, unit: Float, open: Float, selected: Float, ring: Color, disc: Color, mark: Color,
) {
    val s = selected.coerceIn(0f, 1f)
    val radius = lerp(8.4f, 4.6f, s) * unit
    val width = lerp(1.4f * open.coerceIn(0f, 1f), 9.4f, s) * unit
    if (width > 0.01f) drawCircle(mix(ring, disc, s), radius, center, style = Stroke(width))
    // The mark is written once the disc is there.
    val drawn = share(s, 0.45f, 1f)
    if (drawn > 0f) {
        val a = center + Offset(-4f, 0.2f) * unit
        val b = center + Offset(-1.2f, 3f) * unit
        val c = center + Offset(4.2f, -3f) * unit
        val path = Path()
        path.moveTo(a.x, a.y)
        val first = share(drawn, 0f, 0.35f)
        path.lineTo(lerp(a.x, b.x, first), lerp(a.y, b.y, first))
        val second = share(drawn, 0.35f, 1f)
        if (second > 0f) path.lineTo(lerp(b.x, c.x, second), lerp(b.y, c.y, second))
        drawPath(path, mark, style = Stroke(2.4f * unit, cap = StrokeCap.Round, join = StrokeJoin.Round))
    }
}

private fun Path.addOutlineOf(outline: Outline) = when (outline) {
    is Outline.Rounded -> addRoundRect(outline.roundRect)
    is Outline.Rectangle -> addRect(outline.rect)
    is Outline.Generic -> addPath(outline.path)
}

/** A command to copy, with the button for it. */
@Composable
fun CommandBox(command: String, modifier: Modifier = Modifier, surface: Color = DeployerTheme.colors.panel2) {
    val colors = DeployerTheme.colors
    val copy = rememberCopy()
    val done = rememberDone()
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = 52.dp)
            .background(surface, dShape(26.dp))
            .padding(start = 20.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(command, style = DeployerType.name, fontWeight = FontWeight.Normal, color = colors.ink, modifier = Modifier.weight(1f))
        IconAction(if (done.showing) DeployerIcons.Check else DeployerIcons.Copy, "Copy command", { copy("Command", command); done.show() })
    }
}

/** Shows for a moment that something was done, in place of what was tapped. */
class Done {
    private var times by mutableIntStateOf(0)
    var showing by mutableStateOf(false)
        private set

    fun show() {
        times++
    }

    @Composable
    internal fun Follow() = LaunchedEffect(times) {
        if (times == 0) return@LaunchedEffect
        showing = true
        delay(1_300)
        showing = false
    }
}

@Composable
fun rememberDone(): Done = remember { Done() }.also { it.Follow() }
