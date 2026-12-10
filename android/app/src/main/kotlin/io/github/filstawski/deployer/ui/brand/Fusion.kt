package io.github.filstawski.deployer.ui.brand

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Path
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.acos
import kotlin.math.asin
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt

/**
 * Adds the neck between two circles that are close enough to melt together,
 * like two drops. It is as thin as a thread at [reach] between their edges and
 * as wide as the circles once they overlap.
 */
fun Path.addNeck(a: Offset, ra: Float, b: Offset, rb: Float, reach: Float) {
    val d = (b - a).getDistance()
    val most = ra + rb + reach
    if (ra <= 0f || rb <= 0f || d >= most || d <= abs(ra - rb)) return
    val close = ((most - d) / reach).coerceIn(0f, 1f)
    // Where the circles cut each other, seen from each center.
    val u1 = if (d < ra + rb) acos(((ra * ra + d * d - rb * rb) / (2 * ra * d)).coerceIn(-1f, 1f)) else 0f
    val u2 = if (d < ra + rb) acos(((rb * rb + d * d - ra * ra) / (2 * rb * d)).coerceIn(-1f, 1f)) else 0f
    val axis = atan2(b.y - a.y, b.x - a.x)
    val spread = acos(((ra - rb) / d).coerceIn(-1f, 1f))
    val pi = PI.toFloat()
    val v = 0.5f * close
    val a1 = u1 + (spread - u1) * v
    val b1 = pi - u2 - (pi - u2 - spread) * v
    fun at(center: Offset, radius: Float, angle: Float) = center + Offset(cos(angle), sin(angle)) * radius
    val p1 = at(a, ra, axis + a1)
    val p2 = at(a, ra, axis - a1)
    val q1 = at(b, rb, axis + b1)
    val q2 = at(b, rb, axis - b1)
    val pull = minOf(1.2f, (p1 - q1).getDistance() / (ra + rb)) * minOf(1f, d * 2 / (ra + rb))
    moveTo(p1.x, p1.y)
    curve(at(p1, ra * pull, axis + a1 - pi / 2), at(q1, rb * pull, axis + b1 + pi / 2), q1)
    lineTo(q2.x, q2.y)
    curve(at(q2, rb * pull, axis - b1 - pi / 2), at(p2, ra * pull, axis - a1 + pi / 2), p2)
    close()
}

private fun Path.curve(c1: Offset, c2: Offset, to: Offset) =
    cubicTo(c1.x, c1.y, c2.x, c2.y, to.x, to.y)

/** How far from a circle's center a line of half width [half] is free of the corners [addFlare] adds. */
fun flareReach(radius: Float, half: Float, fillet: Float): Float {
    val reach = radius + fillet
    return sqrt((reach * reach - (half + fillet) * (half + fillet)).coerceAtLeast(0f))
}

/**
 * Adds the rounded corners where a line of half width [half] runs into a
 * circle. [from] is where the line is free of them, at [flareReach], and
 * [along] its direction there, away from the circle. [fillet] is the corners'
 * radius.
 */
fun Path.addFlare(center: Offset, radius: Float, from: Offset, along: Offset, half: Float, fillet: Float) {
    if (fillet <= 0.01f || radius <= half) return
    val way = from - center
    val distance = way.getDistance()
    val middle = atan2(way.y, way.x)
    val open = asin((half + fillet) / (radius + fillet))
    fun onCircle(angle: Float, r: Float) = center + Offset(cos(middle + angle), sin(middle + angle)) * r
    val ahead = along / along.getDistance()
    val across = Offset(-ahead.y, ahead.x) * half
    // The corners end on the circle and on the line; each is one curve that leaves both smoothly.
    val back = ahead * ((distance - radius * cos(open)) * 0.75f)
    val right = onCircle(open, radius)
    val left = onCircle(-open, radius)
    // A little inside the circle's own line, so that no seam shows, but never in its open middle.
    val innerRight = onCircle(open, radius * 0.92f)
    val innerLeft = onCircle(-open, radius * 0.92f)
    val lineRight = from + across
    val lineLeft = from - across
    moveTo(innerLeft.x, innerLeft.y)
    lineTo(left.x, left.y)
    quadraticTo(lineLeft.x - back.x, lineLeft.y - back.y, lineLeft.x, lineLeft.y)
    lineTo(lineRight.x, lineRight.y)
    quadraticTo(lineRight.x - back.x, lineRight.y - back.y, right.x, right.y)
    lineTo(innerRight.x, innerRight.y)
    close()
}

/** A rectangle that is flat on the left and round on the right: the emblem's outline at any size. */
fun Path.addD(rect: Rect, top: Float, bottom: Float) {
    val most = minOf(rect.height / 2, rect.width)
    val t = top.coerceIn(0f, most)
    val b = bottom.coerceIn(0f, most)
    moveTo(rect.left, rect.top)
    lineTo(rect.right - t, rect.top)
    if (t > 0f) arcTo(Rect(rect.right - 2 * t, rect.top, rect.right, rect.top + 2 * t), -90f, 90f, false)
    lineTo(rect.right, rect.bottom - b)
    if (b > 0f) arcTo(Rect(rect.right - 2 * b, rect.bottom - 2 * b, rect.right, rect.bottom), 0f, 90f, false)
    lineTo(rect.left, rect.bottom)
    close()
}
