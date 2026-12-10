package io.github.filstawski.deployer.ui.extend

import io.github.filstawski.deployer.model.deployment
import java.time.Instant
import kotlin.time.Duration
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import org.junit.Assert.assertEquals
import org.junit.Test

class BulkSummaryTest {
    private val now = Instant.parse("2026-10-28T15:00:00Z")

    private fun endingIn(left: Duration) = deployment(now.plusSeconds(left.inWholeSeconds))

    private fun summary(first: Duration, second: Duration, choice: Duration? = 1.days) =
        bulkSummary(listOf(endingIn(first), endingIn(second)), choice, 7.days, now)

    @Test fun saysWhenAllGetTheSame() {
        assertEquals("All get +1 day.", summary(1.days, 2.days))
        assertEquals("Each gets its maximum.", summary(1.days, 2.days, choice = null))
    }

    @Test fun saysWhoGetsLess() {
        assertEquals("1 gets +1 day. 1 gets 1h 59m, its most.", summary(1.days, 7.days - 2.hours))
        assertEquals("2 get less, as much as each still may.", summary(7.days - 3.hours, 7.days - 2.hours))
    }

    @Test fun saysWhoGetsNothing() {
        assertEquals("1 gets its maximum. 1 can't be extended further.", summary(1.days, 7.days, choice = null))
        assertEquals("2 can't be extended further.", summary(7.days, 7.days))
    }
}
