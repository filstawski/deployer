package io.github.filstawski.deployer.ui.brand

import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.model.deployment
import java.time.Instant
import kotlin.time.Duration.Companion.days
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class DotLookTest {
    private val now = Instant.parse("2026-10-28T15:00:00Z")

    @Test fun statesCanBeToldApartWithoutColor() {
        val known = State.entries - State.Queued - State.Destroyed
        val shapes = known.map { DotLook.of(it, left = 0.5f).copy(tone = DotTone.Live) }
        assertEquals(known.size, shapes.toSet().size)
    }

    @Test fun onlyWhatNeedsSomebodyIsColored() {
        val colored = State.entries.filter { DotLook.of(it).tone in setOf(DotTone.Time, DotTone.Trouble) }
        assertEquals(listOf(State.Failed), colored)
        assertEquals(DotTone.Live, DotLook.of(deployment(now.plusSeconds(7_200)), now).tone)
        assertEquals(DotTone.Time, DotLook.of(deployment(now.plusSeconds(1_800)), now).tone)
    }

    @Test fun showsHowMuchOfTheLifetimeIsLeft() {
        val start = now.minusSeconds(6 * 3_600)
        val d = deployment(now.plusSeconds(18 * 3_600), ttl = 1.days, readyAt = start)
        assertEquals(0.75f, DotLook.of(d, now).left, 0.001f)
        assertTrue("the last minutes still show", DotLook.of(deployment(now.plusSeconds(5), readyAt = start), now).left > 0f)
    }

    @Test fun turnsWhileSomethingIsDoneWithIt() {
        val d = deployment(now.plusSeconds(7_200))
        assertTrue(DotLook.of(d, now, busy = true).turning)
        assertTrue(DotLook.of(State.Building).turning)
    }
}
