package io.github.filstawski.deployer.ui.shell

import androidx.compose.runtime.Immutable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.lerp
import androidx.compose.ui.graphics.Color
import io.github.filstawski.deployer.ui.brand.emblemUnit
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp

/** A surface that can become the large emblem: a card, or the panel a preview was started from. In pixels. */
@Immutable
data class Origin(
    val rect: Rect,
    val top: Float,
    val bottom: Float,
    /** Its dot, which becomes the emblem's. */
    val dot: Offset,
    val dotRadius: Float,
    val color: Color,
    /** Where its name is, if it shows one. */
    val name: Offset? = null,
    val nameWidth: Float = 0f,
)

/** The emblem's place on an open preview. */
@Immutable
data class Landing(val top: Float, val side: Float)

/** The shape somewhere on the way between an [Origin] and the emblem. */
@Immutable
data class MorphShape(val rect: Rect, val top: Float, val bottom: Float, val dot: Offset, /** Relative to the emblem's own. */ val dotSize: Float)

/** The dot's center in the emblem, as shares of its side. */
private val DotPlace = Offset(40.5f / 52f, 11f / 52f)
private const val DOT_UNITS = 9f

/**
 * The shape at [progress], from the origin at 0 to the emblem at 1. Everything
 * follows this one number, so a finger can hold it anywhere or turn it back.
 */
fun morphShape(from: Origin, to: Landing, progress: Float): MorphShape {
    // It may swing a little past its size, but never past the edge it is attached to.
    val q = progress.coerceIn(0f, 1.04f)
    val end = Rect(0f, to.top, to.side, to.top + to.side)
    val rect = lerp(from.rect, end, q)
    return MorphShape(
        rect = rect,
        top = lerp(from.top, to.side / 2, q),
        bottom = lerp(from.bottom, to.side / 2, q),
        dot = lerp(from.dot, end.topLeft + DotPlace * to.side, q),
        dotSize = lerp(from.dotRadius / (DOT_UNITS * emblemUnit(to.side)), 1f, q),
    )
}

/** Opening a preview and going back: a card that becomes the emblem, and the emblem that becomes the card. */
@Stable
class Morph {
    private val numbers = Springs(0f)

    /** 0 on the list, 1 on the preview. */
    val progress: Float get() = numbers[0]

    var origin by mutableStateOf<Origin?>(null)

    /** The open preview's ID: its card is missing from the list, because it is the emblem now. */
    var subject by mutableStateOf<String?>(null)

    /** The emblem is complete, so its branch can start to work. */
    var arrived by mutableStateOf(false)
        private set

    suspend fun open() {
        numbers.to(0, 1f, Rates.Morph)
        arrived = true
    }

    suspend fun close() {
        arrived = false
        numbers.to(0, 0f, Rates.Morph)
    }

    /** Follows the back gesture. */
    fun hold(progress: Float) {
        arrived = false
        numbers.snap(0, progress)
    }

    fun start() = hold(0f)

    /** Shows the preview at once, as after the app was away. */
    fun finish() {
        numbers.snap(0, 1f)
        arrived = true
    }
}
