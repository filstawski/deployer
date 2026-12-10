package io.github.filstawski.deployer.ui.brand

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.graphics.withSaveLayer
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp
import io.github.filstawski.deployer.ui.motion.share

/** What happens on the branch inside the large emblem. */
@Immutable
data class BranchLook(
    /** The commit the branch starts from. */
    val source: Float = 0f,
    /** How far the branch has grown toward the dot. */
    val line: Float = 0f,
    /** Commits running along the branch while it builds. */
    val commits: Float = 0f,
    /** Keeps the turning ring closed where the branch runs into it. */
    val joint: Float = 0f,
) {
    companion object {
        val Empty = BranchLook()

        val Building = BranchLook(source = 1f, commits = 1f)

        fun of(state: State): BranchLook = when (state) {
            State.Building -> Building
            State.Starting -> BranchLook(source = 1f, line = 1f, joint = 1f)
            // A running dot is wider than the ring, so the branch ends earlier.
            State.Running -> BranchLook(source = 1f, line = 0.94f)
            else -> Empty
        }
    }
}

@Stable
class BranchMotion {
    private val numbers = Springs(0f, 0f, 0f, 0f)

    val source get() = numbers[0].coerceAtLeast(0f)
    val line get() = numbers[1].coerceIn(0f, 1f)
    val commits get() = numbers[2].coerceAtLeast(0f)
    val joint get() = numbers[3].coerceIn(0f, 1f)

    /** Lets the branch follow a finger. */
    fun hold(line: Float) {
        numbers.snap(0, 1f)
        numbers.snap(1, line)
    }

    suspend fun moveTo(look: BranchLook) =
        numbers.toAll(floatArrayOf(look.source, look.line, look.commits, look.joint)) { i -> if (i == 0) Rates.Panel else Rates.Flow }

    @Composable
    fun Follow(look: BranchLook) {
        LaunchedEffect(this, look) { moveTo(look) }
    }
}

/** The emblem's lines, on its own grid: the D spans 6 to 58 in both directions. */
private object Lines {
    const val ORIGIN = 6f
    const val SIZE = 52f
    const val SOURCE = 2.9f
    const val COMMIT = 1.9f
    const val DOT = 9f
    val dot = Offset(46.5f, 17f)
    val source = Offset(19.5f, 46f)

    private val measure = PathMeasure().apply {
        setPath(PathParser().parsePathString("M19.5 46C19.5 33.07 42.09 38.05 45.56 23.94").toPath(), false)
    }

    fun at(share: Float): Offset = measure.getPosition(share * measure.length)

    /** The branch's direction there, toward the dot. */
    fun heading(share: Float): Offset = measure.getTangent(share * measure.length)

    /** Where the branch is this far from the source's center, and from the dot's, which it ends seven units before. */
    fun fromSource(distance: Float): Float = distance / measure.length
    fun fromDot(distance: Float): Float = 1f - (distance - 7f) / measure.length

    /** The branch's first [share], written into [into]. */
    fun branch(share: Float, into: Path): Path {
        into.rewind()
        measure.getSegment(0f, share * measure.length, into, true)
        return into
    }
}

/** Reused between frames, so that drawing doesn't allocate paths. */
private class Scratch {
    val line = Path()
    val shape = Path()
}

private val scratch = Scratch()

/** The size of one of the emblem's units when the D is [side] pixels high. */
fun emblemUnit(side: Float): Float = side / Lines.SIZE

/** The D itself, without its cuts. */
fun DrawScope.drawLetter(rect: Rect, color: Color, top: Float = rect.height / 2, bottom: Float = rect.height / 2) {
    scratch.shape.rewind()
    scratch.shape.addD(rect, top, bottom)
    drawPath(scratch.shape, color)
}

/**
 * The branch cut into the D, and what happens in it. [origin] is the D's top
 * left corner and [side] its height. [cut] runs from 0, a plain surface with a
 * dot of [dotSize] at [dotAt], to 1, the emblem. Without [withDot], the dot's
 * place stays empty, because something else has become of it.
 */
fun DrawScope.drawBranch(
    origin: Offset,
    side: Float,
    ground: Color,
    dot: DotMotion,
    branch: BranchMotion,
    cut: Float = 1f,
    dotAt: Offset = origin + (Lines.dot - Offset(Lines.ORIGIN, Lines.ORIGIN)) * emblemUnit(side),
    dotSize: Float = 1f,
    withDot: Boolean = true,
) {
    val unit = emblemUnit(side) * dotSize
    withTransform({
        translate(dotAt.x - Lines.dot.x * unit, dotAt.y - Lines.dot.y * unit)
        scale(unit, unit, Offset.Zero)
    }) {
        val stem = share(cut, 0.3f, 0.75f)
        val slot = share(cut, 0.38f, 0.98f)
        val hole = 5.5f * share(cut, 0.28f, 0.68f)
        val notch = 13.5f * share(cut, 0f, 0.75f)
        val groove = Stroke(5f)
        if (stem > 0f) drawLine(ground, Offset(19.5f, 18f), Offset(19.5f, lerp(18f, 46f, stem)), 5f)
        if (hole > 0f) {
            drawCircle(ground, hole, Offset(19.5f, 18f))
            drawCircle(ground, hole, Lines.source)
        }
        if (slot > 0f) drawPath(Lines.branch(slot, scratch.line), ground, style = groove)
        if (notch > 0f) drawCircle(ground, notch, Lines.dot)
        val inside = share(cut, 0.7f, 0.99f)
        if (inside >= 1f) {
            drawFlow(dot, branch)
        } else if (inside > 0f) {
            drawContext.canvas.withSaveLayer(Rect(0f, 0f, 64f, 64f), Paint().apply { alpha = inside }) { drawFlow(dot, branch) }
        }
        if (withDot) drawDot(dot, Lines.dot, 1f)
    }
}

/** Half the width of the branch that grew in. */
private const val HALF = 1.3f

/** The source, the growing branch, and the commits on it. What touches melts together. */
private fun DrawScope.drawFlow(dot: DotMotion, branch: BranchMotion) {
    val color = dot.color
    val source = Lines.SOURCE * branch.source
    if (source > 0.05f) drawCircle(color, source, Lines.source)
    val line = branch.line
    if (line > 0.01f) {
        drawPath(Lines.branch(line, scratch.line), color, style = Stroke(HALF * 2, cap = StrokeCap.Round))
        val shape = scratch.shape
        shape.rewind()
        val corner = 1.4f * share(line, 0.05f, 0.2f)
        val leaves = Lines.fromSource(flareReach(source, HALF, corner))
        if (source > HALF) shape.addFlare(Lines.source, source, Lines.at(leaves), Lines.heading(leaves), HALF, corner)
        val edge = dot.radius + dot.width / 2
        val fillet = 1.8f * share(line, 0.86f, 0.94f)
        val arrives = Lines.fromDot(flareReach(edge, HALF, fillet))
        if (edge > 4f && arrives < 1f) shape.addFlare(Lines.dot, edge, Lines.at(arrives), -Lines.heading(arrives), HALF, fillet)
        drawPath(shape, color)
    }
    if (branch.joint > 0.01f && dot.width > 0f) {
        val sweep = 50f * branch.joint
        val r = dot.radius
        drawArc(color, 97.75f - sweep / 2, sweep, false, Lines.dot - Offset(r, r), Size(r * 2, r * 2), style = Stroke(dot.width))
    }
    val radius = Lines.COMMIT * branch.commits
    if (radius > 0.05f) {
        val shape = scratch.shape
        repeat(4) { k ->
            // Three commits at a time, on the ring's clock: each arrives while the ring is closed there.
            val place = (-13.667f + 33.333f * (dot.spin.turns + k)) / 100f
            if (place < 0f || place > 0.995f) return@repeat
            val at = Lines.at(place)
            drawCircle(color, radius, at)
            shape.rewind()
            shape.addNeck(Lines.source, source, at, radius, 2.4f)
            shape.addNeck(Lines.dot, Lines.DOT, at, radius, 2.2f)
            drawPath(shape, color)
        }
    }
}

/** The whole emblem in one place: the logo on the list, and the one that connects to a server. */
@Composable
fun Emblem(
    dot: DotMotion,
    branch: BranchMotion,
    letter: Color,
    ground: Color,
    modifier: Modifier = Modifier,
) = Canvas(modifier) {
    drawLetter(Rect(Offset.Zero, size), letter)
    drawBranch(Offset.Zero, size.height, ground, dot, branch)
}
