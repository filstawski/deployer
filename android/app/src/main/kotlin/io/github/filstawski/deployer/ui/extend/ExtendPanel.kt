package io.github.filstawski.deployer.ui.extend

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.ApiException
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.model.ExtendOption
import io.github.filstawski.deployer.model.ExtendScale
import io.github.filstawski.deployer.model.TimeFormat
import io.github.filstawski.deployer.model.commonDurations
import io.github.filstawski.deployer.model.durationLabel
import io.github.filstawski.deployer.model.expiryAfter
import io.github.filstawski.deployer.model.extendOptions
import io.github.filstawski.deployer.model.extensionFor
import io.github.filstawski.deployer.model.formatDuration
import io.github.filstawski.deployer.model.previews
import io.github.filstawski.deployer.model.ttl
import io.github.filstawski.deployer.ui.components.BigButton
import io.github.filstawski.deployer.ui.components.ErrorNotice
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.unbroken
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import java.time.Instant
import kotlin.time.Duration
import kotlinx.coroutines.launch

/**
 * Gives a preview more time, up to what the server still allows. [extend]
 * calls the API, and [onHold] hears what is being chosen, so that the
 * preview's dot can show it.
 */
@Composable
fun ExtendPanel(
    deployment: Deployment,
    maxTtl: Duration,
    times: TimeFormat,
    onHold: (Duration?) -> Unit,
    extend: suspend (seconds: Long) -> Deployment,
    onExtended: (Deployment) -> Unit,
    onClose: () -> Unit,
) {
    val colors = DeployerTheme.colors
    val now = remember { Instant.now() }
    val scale = remember { ExtendScale(deployment.extendOptions(maxTtl, now)) }
    var by by remember { mutableStateOf(scale.stops.getOrNull(scale.start)?.by ?: Duration.ZERO) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<ApiException?>(null) }
    val scope = rememberCoroutineScope()
    LaunchedEffect(by) { if (by > Duration.ZERO) onHold(by) }
    DisposableEffect(Unit) { onDispose { onHold(null) } }

    val expires = deployment.expiresAt
    val current = when {
        expires == null -> "It will run for ${durationLabel(deployment.ttl())} once it's ready."
        expires.isAfter(now) -> "It ends ${times.at(expires, now)}."
        else -> "It gets a new lifetime from now."
    }
    Frame(
        title = "Extend ${unbroken(deployment.name)}",
        note = "$current The server allows at most ${durationLabel(maxTtl)} from now.",
        result = deployment.expiryAfter(by, now)?.let { times.at(it, now).replaceFirstChar(Char::uppercase) } ?: "For ${durationLabel(deployment.ttl() + by)}",
        scale = scale,
        by = by,
        onBy = {
            by = it
            error = null
        },
        nothingLeft = "It already has the longest lifetime the server allows.",
        detail = null,
        error = error,
        busy = busy,
        onConfirm = {
            busy = true
            error = null
            scope.launch {
                try {
                    val extended = extend(by.inWholeSeconds)
                    // It has the time now; held any longer, the dot would show it twice.
                    onHold(null)
                    onExtended(extended)
                } catch (e: ApiException) {
                    error = e
                } finally {
                    busy = false
                }
            }
        },
        onClose = onClose,
        ink = colors.ink,
    )
}

/**
 * Extends several previews at once. Each gets the chosen extension, or as much
 * of it as the server still allows that one; the end of the track gives each
 * its own maximum. [onExtend] receives the choice, null for that end.
 */
@Composable
fun BulkExtendPanel(deployments: List<Deployment>, maxTtl: Duration, onExtend: (Duration?) -> Unit, onClose: () -> Unit) {
    val now = remember { Instant.now() }
    val scale = remember {
        val most = deployments.mapNotNull { it.extensionFor(null, maxTtl, now) }.maxOrNull()
        ExtendScale(most?.let { m -> commonDurations.filter { it < m }.map { ExtendOption(it, "+" + durationLabel(it), false) } + ExtendOption(m, "Max", true) }.orEmpty())
    }
    var by by remember { mutableStateOf(scale.stops.getOrNull(scale.start)?.by ?: Duration.ZERO) }
    val choice = by.takeUnless(scale::isMost)
    Frame(
        title = "Extend ${previews(deployments.size)}",
        note = "Each gets this much more time. The server allows at most ${durationLabel(maxTtl)} from now.",
        result = previews(deployments.size),
        scale = scale,
        by = by,
        onBy = { by = it },
        nothingLeft = "They already have the longest lifetimes the server allows.",
        detail = bulkSummary(deployments, choice, maxTtl, now),
        error = null,
        busy = false,
        onConfirm = { onExtend(choice) },
        onClose = onClose,
        ink = DeployerTheme.colors.ink,
    )
}

@Composable
private fun Frame(
    title: String,
    note: String,
    result: String,
    scale: ExtendScale,
    by: Duration,
    onBy: (Duration) -> Unit,
    nothingLeft: String,
    detail: String?,
    error: ApiException?,
    busy: Boolean,
    onConfirm: () -> Unit,
    onClose: () -> Unit,
    ink: androidx.compose.ui.graphics.Color,
) {
    val colors = DeployerTheme.colors
    Column(Modifier.padding(top = 26.dp, bottom = 14.dp)) {
        Text(title, style = DeployerType.panel, color = ink, modifier = Modifier.padding(start = 20.dp, end = 80.dp))
        Text(note, style = DeployerType.body, color = colors.muted, modifier = Modifier.padding(start = 20.dp, end = 28.dp, top = 8.dp))
        if (scale.stops.isEmpty()) {
            Text(nothingLeft, style = DeployerType.body, color = ink, modifier = Modifier.padding(start = 20.dp, end = 28.dp, top = 12.dp, bottom = 16.dp))
            return@Column
        }
        val most = scale.isMost(by)
        val label = if (most) formatDuration(by) else durationLabel(by)
        Row(
            Modifier
                .fillMaxWidth()
                .padding(start = 20.dp, end = 24.dp, top = 20.dp),
            verticalAlignment = Alignment.Bottom,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(result, style = DeployerType.action, color = ink, modifier = Modifier.weight(1f))
            Text("+$label", style = DeployerType.strong, color = ink)
        }
        if (detail != null) Text(detail, style = DeployerType.small, color = colors.muted, modifier = Modifier.padding(start = 20.dp, end = 28.dp, top = 2.dp))
        if (scale.stops.size > 1) ExtendTrack(scale, label, onBy, Modifier.padding(top = 12.dp))
        if (error != null) ErrorNotice(error, "That didn't work", Modifier.padding(vertical = 8.dp), trouble = true, surface = colors.panel2)
        Row(
            Modifier.padding(top = 10.dp, end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            BigButton("Extend by $label", DeployerIcons.Check, onConfirm, Modifier.weight(1f), working = busy)
            TextAction("Cancel", onClose, color = ink)
        }
    }
}

/** What each deployment gets: "All get +1 day", "2 get +1 day; 1 gets 6h, its most". */
internal fun bulkSummary(deployments: List<Deployment>, choice: Duration?, maxTtl: Duration, now: Instant): String {
    val by = deployments.map { it.extensionFor(choice, maxTtl, now) }
    val full = if (choice == null) by.count { it != null } else by.count { it == choice }
    val less = by.filterNotNull().filter { choice != null && it < choice }
    val none = by.count { it == null }
    val what = choice?.let { "+" + durationLabel(it) } ?: "its maximum"
    return listOfNotNull(
        when {
            full == deployments.size && choice == null -> "Each gets its maximum."
            full == deployments.size -> "All get $what."
            full > 0 -> "$full ${if (full == 1) "gets" else "get"} $what."
            else -> null
        },
        less.takeIf { it.isNotEmpty() }?.let { l ->
            if (l.size == 1) "1 gets ${formatDuration(l.single())}, its most." else "${l.size} get less, as much as each still may."
        },
        if (none == 1) "1 can't be extended further." else if (none > 1) "$none can't be extended further." else null,
    ).joinToString(" ")
}
