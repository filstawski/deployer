package io.github.filstawski.deployer.model

import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.State
import kotlin.time.Duration.Companion.hours

/**
 * The two things worth a color: something ends soon, or something failed.
 * Everything else is neutral, and the dot's shape tells the states apart.
 */
enum class Tone { Time, Trouble }

/** What [this] deployment needs somebody for, or null while it needs nobody. */
fun Deployment.tone(now: java.time.Instant): Tone? = when {
    state == State.Failed -> Tone.Trouble
    expiresSoon(now) -> Tone.Time
    else -> null
}

val State.label: String get() = wire

/** Groups for the list's filters. */
enum class StateFilter(val label: String) {
    All("All"),
    Running("Running"),
    InProgress("In progress"),
    Failed("Failed"),
    Stopped("Stopped");

    fun matches(state: State): Boolean = when (this) {
        All -> true
        Running -> state == State.Running
        InProgress -> state.inProgress
        Failed -> state == State.Failed
        Stopped -> state == State.Stopped || state == State.Expired
    }
}

/** A running deployment with less than an hour left, worth a prompt to extend. */
fun Deployment.expiresSoon(now: java.time.Instant): Boolean {
    val left = timeLeft(now) ?: return false
    return state == State.Running && left < 1.hours
}

// What a deployment can do next, following the controller's checks. The server
// has the final word; these only decide which buttons are offered.
val Deployment.canStop: Boolean get() = state == State.Running
val Deployment.canStart: Boolean get() = (state == State.Stopped || state == State.Failed) && image.isNotEmpty()
val Deployment.canUpdate: Boolean get() = !uploaded && state != State.Expired && state != State.Destroyed && !state.inProgress

/** Uploaded from a folder. Only a computer that has the folder can update it. */
val Deployment.uploaded: Boolean get() = source == "upload"

/** What it was built from, in a few words. */
val Deployment.origin: String get() = if (uploaded) "uploaded folder" else ref
