package io.github.filstawski.deployer.ui.extend

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.model.ExtendScale
import io.github.filstawski.deployer.model.short
import io.github.filstawski.deployer.ui.brand.addD
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.time.Duration
import kotlinx.coroutines.launch

/** The first and last stop's distance from the track's ends. */
private val Inset = 34.dp

/** The time to add, as a D to pull longer. Its handle is the preview's dot. */
@Composable
fun ExtendTrack(scale: ExtendScale, label: String, onBy: (Duration) -> Unit, modifier: Modifier = Modifier) {
    val colors = DeployerTheme.colors
    val scope = rememberCoroutineScope()
    val haptics = LocalHapticFeedback.current
    val handle = remember { Springs(scale.placeOf(scale.start)) }
    val press = remember { Springs(0f) }
    var place by remember { mutableFloatStateOf(scale.placeOf(scale.start)) }
    var stop by remember { mutableIntStateOf(scale.start) }
    val hear by rememberUpdatedState(onBy)
    val path = remember { Path() }

    fun choose(to: Float) {
        place = to.coerceIn(0f, 1f)
        hear(scale.at(place))
        val at = scale.near(place, 0.01f) ?: -1
        if (at != stop && at >= 0) haptics.performHapticFeedback(HapticFeedbackType.SegmentTick)
        stop = at
    }

    fun settle(at: Int) {
        choose(scale.placeOf(at))
        scope.launch { handle.to(0, scale.placeOf(at), Rates.Quick) }
    }

    fun step(by: Int) {
        val next = scale.stops.indices.firstOrNull { scale.placeOf(it) >= place - 0.001f } ?: scale.stops.lastIndex
        val exact = abs(scale.placeOf(next) - place) < 0.001f
        settle((if (by < 0 || exact) next + by else next).coerceIn(scale.stops.indices))
    }

    Column(modifier) {
        Canvas(
            Modifier
                .fillMaxWidth()
                .height(60.dp)
                .semantics {
                    contentDescription = "Extend by"
                    stateDescription = label
                    progressBarRangeInfo = ProgressBarRangeInfo(place, 0f..1f, (scale.stops.size - 2).coerceAtLeast(0))
                    setProgress { to ->
                        settle((to * (scale.stops.size - 1)).roundToInt().coerceIn(scale.stops.indices))
                        true
                    }
                }
                .onKeyEvent {
                    val by = when (it.key) {
                        Key.DirectionRight -> 1
                        Key.DirectionLeft -> -1
                        else -> return@onKeyEvent false
                    }
                    if (it.type == KeyEventType.KeyDown) step(by)
                    true
                }
                .focusable()
                .pointerInput(scale) {
                    val inset = Inset.toPx()
                    val way = size.width - 2 * inset
                    awaitEachGesture {
                        val down = awaitFirstDown()
                        down.consume()
                        // Touched on the handle, it keeps its distance to the finger; elsewhere, it comes over.
                        val at = inset + handle[0] * way
                        val grabbed = if (abs(down.position.x - at) < inset) at - down.position.x else 0f
                        var x = down.position.x + grabbed
                        scope.launch { press.to(0, 1f, Rates.Quick) }
                        fun follow(now: Boolean) {
                            val to = (x - inset) / way
                            val inside = to.coerceIn(0f, 1f)
                            val over = (to - inside) * way
                            val shown = inside + over / (1 + abs(over) / 14.dp.toPx()) * 0.5f / way
                            if (now) handle.snap(0, shown) else scope.launch { handle.to(0, shown, Rates.Quick) }
                            choose(inside)
                        }
                        follow(now = grabbed != 0f)
                        drag(down.id) { change ->
                            change.consume()
                            x = change.position.x + grabbed
                            follow(now = true)
                        }
                        scope.launch { press.to(0, 0f, Rates.Lift) }
                        val near = scale.near(place, 16.dp.toPx() / way)
                        if (near != null) settle(near) else scope.launch { handle.to(0, place, Rates.Quick) }
                    }
                },
        ) {
            val round = size.height / 2
            val inset = Inset.toPx()
            path.rewind()
            path.addD(Rect(Offset.Zero, size), round, round)
            drawPath(path, colors.panel2)
            val x = lerp(inset, size.width - inset, handle[0])
            path.rewind()
            path.addD(Rect(0f, 0f, (x + 30.dp.toPx()).coerceAtMost(size.width), size.height), round, round)
            drawPath(path, lerp(colors.panel2, colors.button, 0.16f))
            drawCircle(colors.button, lerp(21.dp.toPx(), 23.dp.toPx(), press[0]), Offset((x + 30.dp.toPx()).coerceAtMost(size.width) - round, round))
        }
        Layout(
            content = {
                scale.stops.forEachIndexed { i, option ->
                    val ink by animateColorAsState(if (stop == i) colors.ink else colors.muted, tween(200), label = "stop")
                    Box(
                        Modifier
                            .size(48.dp)
                            .clickable(role = Role.Button) { settle(i) },
                        contentAlignment = Alignment.Center,
                    ) { Text(option.short, style = DeployerType.small, fontWeight = FontWeight.SemiBold, color = ink, softWrap = false) }
                }
            },
            // The track says the same to a screen reader.
            modifier = Modifier.clearAndSetSemantics { },
        ) { measurables, constraints ->
            val placed = measurables.map { it.measure(constraints.copy(minWidth = 0, minHeight = 0)) }
            layout(constraints.maxWidth, placed.maxOfOrNull { it.height } ?: 0) {
                placed.forEachIndexed { i, p ->
                    val x = lerp(Inset.toPx(), constraints.maxWidth - Inset.toPx(), scale.placeOf(i))
                    p.place((x - p.width / 2f).roundToInt(), 0)
                }
            }
        }
    }
}
