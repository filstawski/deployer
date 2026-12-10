package io.github.filstawski.deployer.model

import kotlin.math.exp
import kotlin.math.ln
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes

/**
 * The track that chooses how much longer a preview runs. Its stops are the
 * usual extensions and the most the server allows, evenly spaced; anything
 * between them can be chosen too, in whole hours. Places run from 0 to 1.
 */
class ExtendScale(options: List<ExtendOption>) {
    /** At most [MOST_STOPS], so that their labels fit next to each other. */
    val stops: List<ExtendOption> =
        if (options.size <= MOST_STOPS) options else options.filterNot { it.by == 4.hours && !it.isMax }

    private val most: Duration = stops.lastOrNull()?.by ?: Duration.ZERO

    fun placeOf(stop: Int): Float = if (stops.size < 2) 1f else stop / (stops.size - 1f)

    /** The stop to start from: a day, or the one closest below it. */
    val start: Int get() = stops.indexOfLast { it.by <= 24.hours }.coerceAtLeast(0)

    /** The extension at [place]. Equal ways multiply it equally, as the stops do. */
    fun at(place: Float): Duration {
        if (stops.size < 2) return most
        val x = place.coerceIn(0f, 1f) * (stops.size - 1)
        val stop = x.toInt().coerceAtMost(stops.size - 2)
        val from = stops[stop].by
        val to = stops[stop + 1].by
        val share = x - stop
        if (share <= 0f) return from
        if (share >= 1f) return to
        val low = ln(from.inWholeMinutes.toDouble())
        val high = ln(to.inWholeMinutes.toDouble())
        val minutes = exp(low + (high - low) * share)
        return Math.round(minutes / 60).coerceAtLeast(1).hours.coerceIn(from, to)
    }

    /** The stop that is as good as reached at [place], to settle on. */
    fun near(place: Float, reach: Float): Int? =
        stops.indices.minByOrNull { kotlin.math.abs(placeOf(it) - place) }?.takeIf { kotlin.math.abs(placeOf(it) - place) < reach }

    /** Whether [by] is the most the server allows. */
    fun isMost(by: Duration): Boolean = by >= most - 1.minutes && stops.lastOrNull()?.isMax == true

    private companion object {
        const val MOST_STOPS = 6
    }
}

/** A stop's short label: "+4 h", "+3 d", "Max". */
val ExtendOption.short: String
    get() = when {
        isMax -> "Max"
        by.inWholeHours % 24 == 0L -> "+${by.inWholeDays} d"
        else -> "+${by.inWholeHours} h"
    }
