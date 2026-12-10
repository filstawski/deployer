package io.github.filstawski.deployer.ui.motion

import androidx.compose.foundation.MutatorMutex
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.MotionDurationScale
import kotlin.math.abs
import kotlin.math.ceil
import kotlinx.coroutines.currentCoroutineContext

/** A spring: how hard it pulls toward its target, and how much it is slowed down. */
@Immutable
data class Rate(val pull: Float, val drag: Float)

/** The app's springs, from small and quick to large and calm. */
object Rates {
    /** Follows a finger or a choice. */
    val Quick = Rate(480f, 40f)

    /** A surface changing its shape. */
    val Panel = Rate(300f, 29.5f)

    /** A surface growing over most of the screen. */
    val Large = Rate(250f, 29.5f)

    /** A card becoming the emblem. */
    val Morph = Rate(150f, 23f)

    /** Leaving or returning over the screen's edge: a long way needs a soft start. */
    val Edge = Rate(150f, 24.5f)

    /** The dot's ring, which swings a little past its new size. */
    val Lift = Rate(330f, 20.7f)

    /** The dot's parts and the branch, which flow without swinging. */
    val Flow = Rate(120f, 22f)

    /** A wheel gaining or losing speed. */
    val Coast = Rate(90f, 19f)
}

/**
 * Numbers that move together on springs. A new target takes over at the
 * current place and speed, so every movement can be interrupted or reversed.
 * Reading a number while drawing or placing only redraws, it doesn't recompose.
 */
@Stable
class Springs(
    vararg start: Float,
    /** How close to its target a number has to be to count as arrived; 0.1 suits pixels. */
    private val near: Float = 0.0008f,
) {
    private val place = Array(start.size) { mutableFloatStateOf(start[it]) }
    private val speed = FloatArray(start.size)
    private val target = start.copyOf()
    private val rates = Array(start.size) { Rates.Panel }
    private val mutex = MutatorMutex()

    operator fun get(index: Int): Float = place[index].floatValue

    fun target(index: Int): Float = target[index]

    /** Puts one number somewhere at once, as under a finger. */
    fun snap(index: Int, value: Float) {
        place[index].floatValue = value
        target[index] = value
        speed[index] = 0f
    }

    fun snapAll(vararg values: Float) = values.forEachIndexed(::snap)

    /** Gives a number the speed it was let go with, in units per second. */
    fun push(index: Int, velocity: Float) {
        speed[index] = velocity
    }

    /** Moves one number; the others keep going to where they were going. */
    suspend fun to(index: Int, value: Float, rate: Rate) {
        target[index] = value
        rates[index] = rate
        run()
    }

    suspend fun toAll(values: FloatArray, rate: (Int) -> Rate) {
        for (i in values.indices) {
            target[i] = values[i]
            rates[i] = rate(i)
        }
        run()
    }

    /** Runs until everything rests. A newer call takes over, and cancels this one's caller. */
    private suspend fun run() = mutex.mutate {
        val moves = eachFrame { seconds -> !step(seconds) }
        if (!moves) for (i in target.indices) snap(i, target[i])
    }

    /** Advances every number, in steps small enough for the stiffest spring; returns whether all rest. */
    private fun step(seconds: Float): Boolean {
        val steps = maxOf(1, ceil(seconds / 0.004f).toInt())
        val h = seconds / steps
        var rest = true
        for (i in place.indices) {
            var x = place[i].floatValue
            var v = speed[i]
            val goal = target[i]
            if (x == goal && v == 0f) continue
            val rate = rates[i]
            repeat(steps) {
                v += (rate.pull * (goal - x) - rate.drag * v) * h
                x += v * h
            }
            if (abs(goal - x) < near && abs(v) < near * 12) {
                x = goal
                v = 0f
            } else {
                rest = false
            }
            place[i].floatValue = x
            speed[i] = v
        }
        return rest
    }
}

/**
 * Calls [step] every frame with the seconds that passed, until it returns
 * false. A late frame counts for less than it took, so a slow start makes a
 * movement longer instead of making it leap. Returns false without calling
 * [step] when animations are turned off in the phone's settings.
 */
suspend fun eachFrame(step: (seconds: Float) -> Boolean): Boolean {
    val scale = currentCoroutineContext()[MotionDurationScale]?.scaleFactor ?: 1f
    if (scale <= 0f) return false
    var last = 0L
    var young = 5
    while (true) {
        val more = withFrameNanos { time ->
            val passed = if (last == 0L) FRAME else (time - last) / 1e6f
            last = time
            step(minOf(passed, if (young-- > 0) FRAME else SLOWEST) / scale / 1000f)
        }
        if (!more) return true
    }
}

private const val FRAME = 16.7f
private const val SLOWEST = 34f

fun lerp(from: Float, to: Float, share: Float): Float = from + (to - from) * share

/** How far [value] is on its way from [from] to [to], between 0 and 1. */
fun share(value: Float, from: Float, to: Float): Float = ((value - from) / (to - from)).coerceIn(0f, 1f)
