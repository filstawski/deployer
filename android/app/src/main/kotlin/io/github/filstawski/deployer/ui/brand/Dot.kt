package io.github.filstawski.deployer.ui.brand

import androidx.compose.animation.Animatable
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.unit.Dp
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.model.expiresSoon
import io.github.filstawski.deployer.model.leaseRemaining
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.eachFrame
import io.github.filstawski.deployer.ui.motion.share
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.Palette
import java.time.Instant
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch

enum class DotTone { Live, Time, Trouble, Quiet, Button, OnButton, OnDot }

fun Palette.tone(tone: DotTone): Color = when (tone) {
    DotTone.Live -> live
    DotTone.Time -> time
    DotTone.Trouble -> trouble
    DotTone.Quiet -> quiet
    DotTone.Button -> button
    DotTone.OnButton -> onButton
    DotTone.OnDot -> onDot
}

/**
 * The emblem's dot, which is the preview itself. Every state is a set of these
 * numbers, so any state can turn into any other instead of being replaced.
 * Lengths are in the emblem's units; the dot's radius is 9.
 */
@Immutable
data class DotLook(
    val tone: DotTone,
    /** The ring's radius and width. */
    val radius: Float,
    val width: Float,
    /** The ring's four parts, the gaps between them, and the gap at the end, in percent. */
    val part: Float = 25f,
    val gap: Float = 0f,
    val last: Float = 0f,
    /** The share of the lifetime that is left, as a filled sector. */
    val left: Float = 0f,
    /** 1 for the cross of a failure. */
    val cross: Float = 0f,
    val turning: Boolean = false,
) {
    /** The open middle of the sector. A full dot opens into the ring from here instead of closing like a clock. */
    val hole: Float
        get() = when {
            left > 0f -> 0f
            radius == 0f -> 9f
            else -> maxOf(0f, radius - width / 2)
        }

    internal val numbers: FloatArray get() = floatArrayOf(radius, width, part, gap, last, left, cross, hole)

    companion object {
        /** A plain filled dot, as in the logo. */
        fun full(tone: DotTone = DotTone.Live) = DotLook(tone, radius = 8.2f, width = 1.6f, left = 1f)

        val None = DotLook(DotTone.Quiet, radius = 0f, width = 0f)

        /** Something is being worked on. */
        val Working = DotLook(DotTone.Live, radius = 7f, width = 4f, part = 17.5f, last = 30f, turning = true)

        fun of(state: State, left: Float = 0f, soon: Boolean = false): DotLook = when (state) {
            State.Queued, State.Building -> Working
            State.Starting -> Working.copy(part = 22f, last = 12f)
            State.Running -> full(if (soon) DotTone.Time else DotTone.Live).copy(left = left.coerceIn(0.03f, 1f))
            State.Stopped -> DotLook(DotTone.Quiet, radius = 7f, width = 4f)
            State.Expired -> DotLook(DotTone.Quiet, radius = 7f, width = 4f, part = 12.5f, gap = 12.5f, last = 12.5f)
            State.Failed -> DotLook(DotTone.Trouble, radius = 1.2f, width = 2.4f, cross = 1f)
            // Nothing is left; the card shows the place where it was.
            State.Destroyed -> None
            State.Unknown -> DotLook(DotTone.Quiet, radius = 8.2f, width = 1.6f)
        }

        /** The dot of [deployment] now; [busy] while an action on it is running. */
        fun of(deployment: Deployment, now: Instant, busy: Boolean = false): DotLook {
            val look = of(deployment.state, deployment.leaseRemaining(now) ?: 1f, deployment.expiresSoon(now))
            return if (busy && !look.turning) Working.copy(tone = look.tone) else look
        }
    }
}

/** A wheel that gains and loses speed, so a turning ring coasts to a stop instead of freezing. */
@Stable
class Spin {
    /** Full turns so far. */
    var turns by mutableFloatStateOf(0f)
        private set

    private val speed = Springs(0f)

    suspend fun drive(on: Boolean) {
        coroutineScope {
            val coasting = CompletableDeferred<Unit>()
            launch {
                speed.to(0, if (on) 1f else 0f, Rates.Coast)
                coasting.complete(Unit)
            }
            eachFrame { seconds ->
                turns = (turns + speed[0].coerceAtLeast(0f) * seconds / PERIOD) % 1f
                on || !coasting.isCompleted
            }
        }
    }

    private companion object {
        /** Seconds for one turn. The commits on the branch use the same clock, so they arrive where the ring is closed. */
        const val PERIOD = 1.5f
    }
}

/** One dot in motion. A card and the emblem it turns into share it, so they can't disagree. */
@Stable
class DotMotion(look: DotLook, color: Color) {
    private val numbers = Springs(*look.numbers)
    val spin = Spin()
    private val tone = Animatable(color)
    private val shake = Animatable(0f)
    private var target by mutableStateOf(look)

    val radius get() = numbers[0].coerceAtLeast(0f)
    val width get() = numbers[1].coerceAtLeast(0f)
    val part get() = numbers[2].coerceIn(0f, 25f)
    val gap get() = numbers[3].coerceIn(0f, 25f)
    val last get() = numbers[4].coerceIn(0f, 100f)
    val left get() = numbers[5].coerceIn(0f, 1f)
    val hole get() = numbers[7].coerceIn(0f, 8.9f)

    /** The ring gathers first; then the cross grows out of it. */
    val cross get() = share(numbers[6], 0.35f, 1f)
    val color: Color get() = tone.value
    val shift get() = shake.value

    /** Turns the dot into [look]. With [held], the time left follows a finger and can't lag behind. */
    @Composable
    fun Follow(look: DotLook, held: Boolean = false) {
        val color = DeployerTheme.colors.tone(look.tone)
        LaunchedEffect(this, look, held) {
            val failed = look.cross > 0f && target.cross == 0f
            target = look
            launch {
                numbers.toAll(look.numbers) { i ->
                    when {
                        i < 2 -> if (look.cross > 0f) Rates.Panel else Rates.Lift
                        i == 5 && held -> Rates.Quick
                        i == 7 -> Rates.Panel
                        else -> Rates.Flow
                    }
                }
            }
            if (failed) {
                shake.snapTo(0f)
                shake.animateTo(0f, keyframes {
                    durationMillis = 1_000
                    0f at 600
                    -1f at 680
                    0.8f at 760
                    -0.5f at 840
                    0.25f at 920
                })
            }
        }
        LaunchedEffect(this, look.turning) { spin.drive(look.turning) }
        LaunchedEffect(this, color) { tone.animateTo(color, tween(300, easing = LinearEasing)) }
    }
}

@Composable
fun rememberDot(look: DotLook, held: Boolean = false): DotMotion {
    val color = DeployerTheme.colors.tone(look.tone)
    val motion = remember { DotMotion(look, color) }
    motion.Follow(look, held)
    return motion
}

/** Draws the dot around [center], with [unit] pixels to one of the emblem's units. */
fun DrawScope.drawDot(dot: DotMotion, center: Offset, unit: Float, size: Float = 1f) = scale(size, center) {
    val middle = center + Offset(dot.shift * unit, 0f)
    val color = dot.color
    val width = dot.width * unit
    val radius = dot.radius * unit
    if (width > 0f && radius > 0f) {
        val box = Size(radius * 2, radius * 2)
        val corner = middle - Offset(radius, radius)
        val start = -90f + 360f * dot.spin.turns
        val stroke = Stroke(width)
        when {
            dot.gap > 0.05f -> repeat(4) { i ->
                drawArc(color, start + i * 3.6f * (dot.part + dot.gap), dot.part * 3.6f, false, corner, box, style = stroke)
            }
            dot.part > 24.95f -> drawCircle(color, radius, middle, style = stroke)
            else -> drawArc(color, start, minOf(360f, dot.part * 4 * 3.6f), false, corner, box, style = stroke)
        }
    }
    if (dot.left > 0.002f) {
        // The time left: a sector as thick as the dot, or what is left of it around the open middle.
        val hole = dot.hole * unit
        val full = 9f * unit
        val line = (hole + full) / 2
        val turn = if (dot.left > 0.998f) 360f else 360f * dot.left
        if (hole < 0.1f && turn == 360f) drawCircle(color, full, middle)
        else if (hole < 0.1f) drawArc(color, 270f - turn, turn, true, middle - Offset(full, full), Size(full * 2, full * 2))
        else drawArc(color, 270f - turn, turn, false, middle - Offset(line, line), Size(line * 2, line * 2), style = Stroke(full - hole))
    }
    if (dot.cross > 0f) {
        val arm = 5.8f * unit * dot.cross
        drawLine(color, middle + Offset(-arm, -arm), middle + Offset(arm, arm), 4.8f * unit)
        drawLine(color, middle + Offset(arm, -arm), middle + Offset(-arm, arm), 4.8f * unit)
    }
}

/** A dot on its own, for rows and messages. */
@Composable
fun Dot(look: DotLook, size: Dp, modifier: Modifier = Modifier) {
    val dot = rememberDot(look)
    Canvas(modifier.size(size)) { drawDot(dot, center, this.size.minDimension / 20f) }
}
