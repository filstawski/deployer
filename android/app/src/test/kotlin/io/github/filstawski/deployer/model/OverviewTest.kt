package io.github.filstawski.deployer.model

import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.DeploymentsStatus
import io.github.filstawski.deployer.api.State
import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class OverviewTest {
    private val now = Instant.parse("2026-10-28T12:00:00Z")

    private fun deployment(state: State, minutesLeft: Long = 600, image: String = "img") = Deployment(
        id = "dep_1", name = "demo", projectId = "prj_1", project = "shop", ref = "main", state = state, hostname = "demo.example.com",
        url = "https://demo.example.com", ttlSeconds = 86_400, createdBy = "tok_1", createdAt = now, updatedAt = now,
        readyAt = now, expiresAt = now.plusSeconds(minutesLeft * 60), image = image,
    )

    private fun limits(live: Int, max: Int) = DeploymentsStatus(live, max, 86_400, 604_800)

    @Test fun saysWhatNeedsSomebodyThenWhatFits() {
        val list = listOf(
            deployment(State.Running), deployment(State.Running, minutesLeft = 40), deployment(State.Failed), deployment(State.Stopped),
        )
        assertEquals("4 previews", headline(list))
        assertEquals("1 failed, 1 ends soon, room for 6 more", overview(list, limits(4, 10), now))
        assertEquals("Room for 9 more", overview(list.take(1), limits(1, 10), now))
        assertEquals("2 end soon, no room left", overview(List(2) { list[1] }, limits(10, 10), now))
    }

    @Test fun countsWhatTheTokenCannotSee() {
        assertEquals("Room for 1 more", overview(listOf(deployment(State.Running)), limits(9, 10), now))
    }

    @Test fun anEmptyServerAndOneWithoutALimit() {
        assertEquals("Nothing deployed yet", headline(emptyList()))
        assertEquals("Room for 10", overview(emptyList(), limits(0, 10), now))
        assertEquals("", overview(listOf(deployment(State.Running)), limits(1, 0), now))
        assertEquals("", overview(emptyList(), null, now))
    }

    @Test fun theNextStepFollowsTheState() {
        fun next(state: State, write: Boolean = true, image: String = "img") = deployment(state, image = image).nextStep(write)
        assertEquals(NextStep.Open, next(State.Running))
        assertEquals(NextStep.Open, next(State.Building))
        assertEquals(NextStep.Logs, next(State.Failed))
        assertEquals(NextStep.Start, next(State.Stopped))
        assertEquals(NextStep.Extend, next(State.Expired))
        // A token that may only look is never offered a change.
        assertEquals(NextStep.Open, next(State.Stopped, write = false))
        assertEquals(NextStep.Open, next(State.Expired, write = false))
        assertEquals(NextStep.Logs, next(State.Failed, write = false))
    }

    @Test fun onlyTroubleAndTimeHaveATone() {
        assertEquals(Tone.Trouble, deployment(State.Failed).tone(now))
        assertEquals(Tone.Time, deployment(State.Running, minutesLeft = 40).tone(now))
        for (state in listOf(State.Running, State.Building, State.Stopped, State.Expired)) assertNull(deployment(state).tone(now))
    }
}
