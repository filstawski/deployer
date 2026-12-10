package io.github.filstawski.deployer.model

import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ExtendScaleTest {
    private fun option(by: kotlin.time.Duration, max: Boolean = false) = ExtendOption(by, durationLabel(by), max)

    private val week = ExtendScale(listOf(option(1.hours), option(4.hours), option(1.days), option(3.days), option(160.hours, max = true)))

    @Test fun stopsAreEvenlySpacedAndExact() {
        assertEquals(listOf("+1 h", "+4 h", "+1 d", "+3 d", "Max"), week.stops.map { it.short })
        week.stops.forEachIndexed { i, stop -> assertEquals(stop.by, week.at(week.placeOf(i))) }
        assertEquals(1.days, week.stops[week.start].by)
    }

    @Test fun betweenStopsItMovesInWholeHoursAndNeverBackward() {
        var last = 0.hours
        for (i in 0..1000) {
            val by = week.at(i / 1000f)
            assertTrue("at $i", by >= last)
            assertEquals("at $i", 0, by.inWholeMinutes % 60)
            last = by
        }
        // Halfway between 4 hours and a day is the hour that multiplies both alike.
        assertEquals(10.hours, week.at(0.375f))
    }

    @Test fun neverExceedsTheMost() {
        val odd = ExtendScale(listOf(option(1.hours), option(100.minutes, max = true)))
        for (i in 0..100) assertTrue(odd.at(i / 100f) <= 100.minutes)
        assertEquals(100.minutes, odd.at(1f))
        assertEquals(100.minutes, odd.at(2f))
        assertTrue(odd.isMost(100.minutes))
        assertFalse(odd.isMost(1.hours))
    }

    @Test fun settlesOnAStopOnlyWhenClose() {
        assertEquals(2, week.near(0.51f, 0.05f))
        assertNull(week.near(0.4f, 0.05f))
    }

    @Test fun aSingleOrNoOptionIsNoTrack() {
        val only = ExtendScale(listOf(option(40.minutes, max = true)))
        assertEquals(40.minutes, only.at(0.3f))
        assertEquals(0, only.start)
        assertTrue(ExtendScale(emptyList()).stops.isEmpty())
    }

    @Test fun manyStopsDropTheLeastUseful() {
        val month = ExtendScale(commonDurations.dropLast(1).map { option(it) } + option(29.days, max = true))
        assertEquals(listOf("+1 h", "+1 d", "+3 d", "+7 d", "+14 d", "Max"), month.stops.map { it.short })
    }
}
