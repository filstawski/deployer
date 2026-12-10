package io.github.filstawski.deployer.model

import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.DeploymentsStatus
import io.github.filstawski.deployer.api.State
import java.time.Instant

/** The list's headline. */
fun headline(deployments: List<Deployment>): String =
    if (deployments.isEmpty()) "Nothing deployed yet" else previews(deployments.size)

/**
 * The line below it: what needs somebody, then how much fits on the server,
 * such as "1 failed, 2 end soon, room for 4 more". The server's own count
 * decides, because a token limited to some projects doesn't see the others'.
 */
fun overview(deployments: List<Deployment>, limits: DeploymentsStatus?, now: Instant): String {
    val failed = deployments.count { it.state == State.Failed }
    val soon = deployments.count { it.expiresSoon(now) }
    val room = limits?.takeIf { it.max > 0 }?.let { l -> l.max - maxOf(l.live, deployments.count { it.state != State.Destroyed }) }
    return listOfNotNull(
        "$failed failed".takeIf { failed > 0 },
        (if (soon == 1) "1 ends soon" else "$soon end soon").takeIf { soon > 0 },
        room?.let { if (it <= 0) "no room left" else "room for $it" + if (deployments.isEmpty()) "" else " more" },
    ).joinToString(", ").replaceFirstChar(Char::uppercase)
}

/** The most useful thing to do with a deployment now: what its one filled button does. */
enum class NextStep { Open, Logs, Start, Extend }

fun Deployment.nextStep(canWrite: Boolean): NextStep = when {
    state == State.Failed -> NextStep.Logs
    !canWrite -> NextStep.Open
    state == State.Stopped && canStart -> NextStep.Start
    state == State.Expired -> NextStep.Extend
    else -> NextStep.Open
}
