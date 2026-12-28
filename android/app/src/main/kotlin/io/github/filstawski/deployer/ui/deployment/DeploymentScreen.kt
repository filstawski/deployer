package io.github.filstawski.deployer.ui.deployment

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentWidth
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.lerp
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp as mix
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.ApiError
import io.github.filstawski.deployer.api.ApiException
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.model.NextStep
import io.github.filstawski.deployer.model.TimeFormat
import io.github.filstawski.deployer.model.durationLabel
import io.github.filstawski.deployer.model.extendOptions
import io.github.filstawski.deployer.model.extended
import io.github.filstawski.deployer.model.formatDuration
import io.github.filstawski.deployer.model.nextStep
import io.github.filstawski.deployer.model.timeLeft
import io.github.filstawski.deployer.model.ttl
import io.github.filstawski.deployer.model.uploaded
import io.github.filstawski.deployer.ui.brand.BranchLook
import io.github.filstawski.deployer.ui.brand.BranchMotion
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotMotion
import io.github.filstawski.deployer.ui.brand.DotTone
import io.github.filstawski.deployer.ui.brand.drawBranch
import io.github.filstawski.deployer.ui.brand.drawLetter
import io.github.filstawski.deployer.ui.components.BigButton
import io.github.filstawski.deployer.ui.components.ErrorNotice
import io.github.filstawski.deployer.ui.components.IconAction
import io.github.filstawski.deployer.ui.components.LineIcon
import io.github.filstawski.deployer.ui.components.Part
import io.github.filstawski.deployer.ui.components.RoundButton
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.Words
import io.github.filstawski.deployer.ui.components.rememberCopy
import io.github.filstawski.deployer.ui.components.rememberDone
import io.github.filstawski.deployer.ui.components.rememberLast
import io.github.filstawski.deployer.ui.components.rememberNow
import io.github.filstawski.deployer.ui.components.shareText
import io.github.filstawski.deployer.ui.deployments.CardDot
import io.github.filstawski.deployer.ui.deployments.CardTexts
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp
import io.github.filstawski.deployer.ui.motion.share
import io.github.filstawski.deployer.ui.shell.Landing
import io.github.filstawski.deployer.ui.shell.Morph
import io.github.filstawski.deployer.ui.shell.Origin
import io.github.filstawski.deployer.ui.shell.morphShape
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import io.github.filstawski.deployer.ui.theme.dShape
import java.time.Instant
import kotlin.time.Duration.Companion.seconds

private val PageWidth = 600.dp

/** The dot of an open preview: [held] shows a lifetime that is being chosen. */
fun DeploymentState.dotLook(now: Instant, held: Float?): DotLook {
    val d = deployment ?: return DotLook.Working.copy(tone = DotTone.Quiet)
    return when {
        destroyed -> DotLook.None
        held != null && d.state == State.Running -> DotLook.full().copy(left = held)
        else -> DotLook.of(d, now, busy = pending != null || updating)
    }
}

private fun DeploymentState.branchLook(): BranchLook {
    val d = deployment ?: return BranchLook.Empty
    return when {
        destroyed -> BranchLook.Empty
        updating || pending == "Updating" -> BranchLook.Building
        pending != null && d.state == State.Running -> BranchLook.of(State.Starting)
        else -> BranchLook.of(d.state)
    }
}

/**
 * One preview. Its emblem is the card it was opened from: [morph] says how far
 * it has come, and everything here follows that.
 */
@Composable
fun DeploymentScreen(
    viewModel: DeploymentViewModel,
    state: DeploymentState,
    name: String,
    times: TimeFormat,
    morph: Morph,
    landing: Landing,
    dot: DotMotion,
    scroll: ScrollState,
    top: Dp,
    bottom: Dp,
    /** The card shows this action, such as "Stopping", while it turns into the emblem. */
    held: Float?,
    covered: Boolean,
    /** On the way back: what can't be seen any more must not catch taps meant for the list. */
    leaving: Boolean,
    onBack: () -> Unit,
    onLogs: (build: Boolean) -> Unit,
    onExtend: (Deployment) -> Unit,
) {
    val colors = DeployerTheme.colors
    val now by rememberNow()
    val deployment = state.deployment
    val look = state.dotLook(now, held)
    dot.Follow(look, held = held != null)
    val branch = remember { BranchMotion() }
    branch.Follow(if (morph.arrived) state.branchLook() else BranchLook.Empty)

    Box(
        Modifier
            .fillMaxSize()
            .then(if (covered) Modifier.clearAndSetSemantics { } else Modifier),
    ) {
        Canvas(Modifier.fillMaxSize()) {
            val place = landing.copy(top = landing.top - scroll.value)
            val from = morph.origin ?: place.asOrigin(colors.letter)
            val p = morph.progress
            val shape = morphShape(from, place, p)
            drawLetter(shape.rect, mix(from.color, colors.letter, (p * 1.15f).coerceIn(0f, 1f)), shape.top, shape.bottom)
            drawBranch(shape.rect.topLeft, landing.side, colors.ground, dot, branch, p.coerceIn(0f, 1f), shape.dot, shape.dotSize)
        }
        val reachable by remember(leaving) { derivedStateOf { !leaving || morph.progress > 0.5f } }
        if (reachable) Column(
            Modifier
                .fillMaxSize()
                .verticalScroll(scroll)
                .wrapContentWidth(Alignment.Start)
                .widthIn(max = PageWidth)
                .fillMaxWidth()
                .padding(top = with(LocalDensity.current) { (landing.top + landing.side).toDp() } + 26.dp, bottom = bottom + 124.dp),
        ) {
            Head(state, morph, now)
            Rise(morph, 1, state.error != null) {
                val error = rememberLast(state.error) ?: return@Rise
                ErrorNotice(error, if (deployment == null) "Can't load it" else "Can't refresh", action = "Try again", onAction = viewModel::refresh)
            }
            Rise(morph, 1, state.actionError != null) {
                val error = rememberLast(state.actionError) ?: return@Rise
                ErrorNotice(error, "That didn't work", trouble = true, action = "Dismiss", onAction = viewModel::dismissActionError)
            }
            if (deployment != null) Facts(viewModel, state, deployment, times, now, morph, onLogs, onExtend)
        }
        Echo(morph, deployment, now, state)
        Bar(name, deployment?.project.orEmpty(), morph, top, onBack.takeIf { reachable })
    }
}

/** The emblem itself as where it comes from: it simply is there. */
private fun Landing.asOrigin(color: androidx.compose.ui.graphics.Color) = Origin(
    Rect(0f, top, side, top + side), side / 2, side / 2, Offset(side * 40.5f / 52, top + side * 11 / 52), side * 9 / 52, color,
)

/**
 * A row of the page. Rows rise in one after the other once the emblem is
 * nearly there, and make room or close up when they come and go later.
 */
@Composable
private fun ColumnScope.Rise(morph: Morph, index: Int, visible: Boolean = true, content: @Composable () -> Unit) {
    Part(
        visible,
        Modifier.graphicsLayer {
            val q = (morph.progress - 0.6f - index * 0.025f) * 4
            alpha = q.coerceIn(0f, 1f)
            translationY = (1f - q).coerceIn(0f, 1f) * 14.dp.toPx()
        },
        content,
    )
}

/** What it is doing, and what that means for visitors. */
@Composable
private fun ColumnScope.Head(state: DeploymentState, morph: Morph, now: Instant) {
    val colors = DeployerTheme.colors
    val (title, text) = story(state, now)
    Rise(morph, 0) {
        Column(Modifier.padding(horizontal = 20.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Words(title, DeployerType.hero.copy(color = colors.ink), Modifier.fillMaxWidth(), heading = true)
            SwapText(text, DeployerType.body, color = colors.muted)
        }
    }
}

private fun story(state: DeploymentState, now: Instant): Pair<String, String> {
    val d = state.deployment ?: return if (state.error != null) "No answer" to "The app keeps trying." else "One moment" to "Asking the server about it."
    when {
        state.destroyed -> return "Destroyed" to "It and everything in it are gone."
        (state.pending == "Updating" || state.updating) && d.state == State.Starting ->
            return "Updating" to "The new version is starting. Visitors see a progress page."
        state.pending == "Updating" || state.updating -> return "Updating" to "The current version keeps serving while the new one is built."
        state.pending == "Stopping" -> return "Stopping" to "Visitors will see an offline page."
        state.pending != null && !d.state.inProgress -> return state.pending to "The server is working on it."
    }
    return when (d.state) {
        State.Queued -> "In the queue" to "Waiting for a build slot."
        State.Building -> "Building" to "Fetching the source and building the image."
        State.Starting -> "Starting" to "Started; waiting for the health check."
        State.Running -> (d.timeLeft(now)?.takeIf { it.isPositive() }?.let { "Live for ${formatDuration(it)}" } ?: "Live") to "Healthy and serving visitors."
        State.Stopped -> "Stopped" to "Visitors see an offline page until you start it again."
        State.Expired -> "Expired" to "Its lifetime ended. Extend it, then start it again."
        State.Failed -> "It didn't start" to "Visitors see a page that says so."
        State.Destroyed -> "Destroyed" to "Removed; kept as history."
        State.Unknown -> "Something new" to "The server reports a state this app doesn't know. Update the app to see it."
    }
}

@Composable
private fun ColumnScope.Facts(
    viewModel: DeploymentViewModel,
    state: DeploymentState,
    d: Deployment,
    times: TimeFormat,
    now: Instant,
    morph: Morph,
    onLogs: (build: Boolean) -> Unit,
    onExtend: (Deployment) -> Unit,
) {
    val colors = DeployerTheme.colors
    val uri = LocalUriHandler.current
    val context = LocalContext.current
    val copy = rememberCopy()
    val copied = rememberDone()

    val why = d.error.takeIf { d.state == State.Failed }
    Rise(morph, 1, why != null) {
        val error: ApiError = rememberLast(why) ?: return@Rise
        ErrorNotice(ApiException(error, 0, null), "Why it failed", trouble = true)
    }
    Rise(morph, 1, state.building) {
        // It leaves with its last lines.
        val build = rememberLast(state.takeIf { it.building }) ?: return@Rise
        BuildLog(build, onLogs = { onLogs(true) })
    }
    Rise(morph, 2) {
        Row(
            Modifier
                .heightIn(min = 44.dp)
                .clickable(onClickLabel = "Open preview", role = Role.Button) { uri.openUri(d.url) }
                .padding(horizontal = 20.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(7.dp),
        ) {
            Text(d.hostname, style = DeployerType.mono, color = colors.ink, modifier = Modifier.weight(1f, fill = false))
            LineIcon(DeployerIcons.Open, 15.dp, tint = colors.muted)
        }
    }
    Rise(morph, 3) {
        val next = d.nextStep(state.canWrite)
        val limit = state.status?.deployments?.maxTtlSeconds?.seconds
        Row(
            Modifier.padding(end = EdgeGap),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            BigButton(
                label = when (next) {
                    NextStep.Open -> "Open preview"
                    NextStep.Logs -> "See the logs"
                    NextStep.Start -> "Start"
                    NextStep.Extend -> "Extend"
                },
                icon = when (next) {
                    NextStep.Open -> DeployerIcons.Open
                    NextStep.Logs -> DeployerIcons.Terminal
                    NextStep.Start -> DeployerIcons.Play
                    NextStep.Extend -> DeployerIcons.Clock
                },
                onClick = {
                    when (next) {
                        NextStep.Open -> uri.openUri(d.url)
                        NextStep.Logs -> onLogs(d.image.isEmpty())
                        NextStep.Start -> viewModel.start()
                        NextStep.Extend -> onExtend(d)
                    }
                },
                modifier = Modifier.weight(1f),
                enabled = !state.destroyed && state.pending != "Destroying" && (next != NextStep.Extend || limit != null),
                // Until it is live, opening it only shows the progress page.
                filled = !d.state.inProgress && state.pending == null,
            )
            RoundButton(if (copied.showing) DeployerIcons.Check else DeployerIcons.Copy, "Copy preview address", {
                copy("Preview address", d.url)
                copied.show()
            })
            RoundButton(DeployerIcons.Share, "Share preview address", { context.shareText(d.url, d.name) })
        }
    }
    Rise(morph, 4, d.state != State.Destroyed) { Lease(d, state, times, now, onExtend) }
    Rise(morph, 5) {
        Column(Modifier.padding(start = 20.dp, end = 20.dp, top = 6.dp)) {
            if (d.uploaded) Fact("Source", "Uploaded from a computer") else Fact("Branch", d.ref, mono = true)
            Fact(if (d.uploaded) "Upload" else "Commit", d.commit.take(7).ifEmpty { "not built yet" }, mono = d.commit.isNotEmpty())
            if (d.port > 0) Fact("Health check", ":${d.port}${d.healthPath}", mono = true)
            Fact("Created", times.ago(d.createdAt, now) + if (d.createdBy == state.status?.token?.id) " by this phone" else "")
        }
    }
}

/** How long it still runs. Tapping it gives it more time. */
@Composable
private fun Lease(d: Deployment, state: DeploymentState, times: TimeFormat, now: Instant, onExtend: (Deployment) -> Unit) {
    val colors = DeployerTheme.colors
    val expires = d.expiresAt
    val (title, text) = when {
        expires == null -> "Runs for ${durationLabel(d.ttl())}" to "Counts from when it's ready"
        expires.isAfter(now) -> "Ends ${times.at(expires, now)}" to if (d.extended) "extended" else "lifetime ${durationLabel(d.ttl())}"
        else -> "Expired ${times.ago(expires, now)}" to (d.purgeAt?.let { "Removed for good ${times.at(it, now)}" } ?: "Extend it to use it again")
    }
    val limit = state.status?.deployments?.maxTtlSeconds?.seconds
    val able = state.canWrite && state.pending == null && !state.destroyed && limit != null && d.extendOptions(limit, now).isNotEmpty()
    val strength by animateFloatAsState(if (able) 1f else 0.3f, tween(300), label = "extend")
    Row(
        Modifier
            .fillMaxWidth()
            .padding(end = EdgeGap)
            .heightIn(min = 84.dp)
            .background(colors.card, dShape(42.dp))
            .clickable(enabled = able, onClickLabel = "Extend", role = Role.Button) { onExtend(d) }
            .padding(start = 20.dp, end = 17.dp, top = 10.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(Modifier.weight(1f)) {
            SwapText(title, DeployerType.strong, color = colors.ink)
            SwapText(text, DeployerType.small, color = colors.muted)
        }
        if (state.canWrite) {
            Text("Extend", style = DeployerType.strong, color = colors.link, modifier = Modifier.graphicsLayer { alpha = strength })
            Box(
                Modifier
                    .graphicsLayer { alpha = strength }
                    .size(50.dp)
                    .background(colors.tint, CircleShape),
                contentAlignment = Alignment.Center,
            ) { LineIcon(DeployerIcons.Clock, 20.dp) }
        }
    }
}

@Composable
private fun Fact(label: String, value: String, mono: Boolean = false) {
    val colors = DeployerTheme.colors
    Box(Modifier.fillMaxWidth().height(1.dp).background(colors.line))
    Row(Modifier.padding(vertical = 13.dp), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
        Text(label, style = DeployerType.small, color = colors.muted)
        Text(value, style = if (mono) DeployerType.mono else DeployerType.small, color = colors.ink, textAlign = TextAlign.End, modifier = Modifier.weight(1f))
    }
}

/** The end of the build log. New lines push the others up. */
@Composable
private fun BuildLog(state: DeploymentState, onLogs: () -> Unit) {
    val colors = DeployerTheme.colors
    val lines = state.buildLog
    val shift = remember { Springs(0f, near = 0.05f) }
    val before = remember { arrayOf<List<String>>(lines) }
    val density = LocalDensity.current
    var lineHeight by remember { mutableFloatStateOf(with(density) { DeployerType.log.lineHeight.toPx() }) }
    LaunchedEffect(lines) {
        val added = added(before[0], lines)
        before[0] = lines
        if (added > 0) {
            shift.snap(0, minOf(shift[0] + added * lineHeight, 6 * lineHeight))
            shift.to(0, 0f, Rates.Panel)
        }
    }
    Column(
        Modifier
            .fillMaxWidth()
            .padding(end = EdgeGap)
            .clip(dShape(34.dp))
            .background(colors.well)
            .padding(top = 2.dp, bottom = 16.dp),
    ) {
        Row(Modifier.padding(start = 20.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            SwapText(if (state.updating || state.pending == "Updating") "Building the new version" else "Build log", DeployerType.small, Modifier.weight(1f), color = colors.muted)
            TextAction("Full log", onLogs)
        }
        Box(
            Modifier
                .fillMaxWidth()
                .height(with(LocalDensity.current) { (DeployerType.log.lineHeight * 5).toDp() })
                .clipToBounds()
                .drawWithContent {
                    drawContent()
                    drawRect(Brush.verticalGradient(0f to colors.well, 1f to colors.well.copy(alpha = 0f), endY = 34.dp.toPx()), size = size.copy(height = 34.dp.toPx()))
                },
            contentAlignment = Alignment.BottomStart,
        ) {
            Column(
                Modifier
                    .layout { measurable, constraints ->
                        // As high as it wants to be; what doesn't fit has scrolled away at the top.
                        val p = measurable.measure(constraints.copy(minHeight = 0, maxHeight = Constraints.Infinity))
                        if (lines.isNotEmpty()) lineHeight = p.height / lines.size.toFloat()
                        layout(p.width, constraints.maxHeight) { p.placeWithLayer(0, constraints.maxHeight - p.height) { translationY = shift[0] } }
                    }
                    .padding(start = 20.dp, end = 30.dp),
            ) {
                if (lines.none(String::isNotBlank)) Text("Waiting for output", style = DeployerType.log, color = colors.muted)
                else lines.forEach { Text(it, style = DeployerType.log, color = colors.ink, maxLines = 1, overflow = TextOverflow.Ellipsis) }
            }
        }
    }
}

/** How many lines came after the ones shown before, which the new ones start with. */
internal fun added(before: List<String>, now: List<String>): Int {
    val kept = (minOf(before.size, now.size) downTo 1).firstOrNull { before.takeLast(it) == now.take(it) } ?: 0
    return now.size - kept
}

/** What was written on the card, fading where it was while the card turns into the emblem. */
@Composable
private fun Echo(morph: Morph, deployment: Deployment?, now: Instant, state: DeploymentState) {
    val from = morph.origin ?: return
    if (morph.arrived || deployment == null || from.name == null) return
    CardTexts(
        if (state.destroyed) deployment.copy(state = State.Destroyed) else deployment,
        now,
        state.pending.takeUnless { state.destroyed },
        canExtend = state.canWrite,
        onExtend = {},
        nameless = true,
        modifier = Modifier
            .clearAndSetSemantics { }
            .layout { measurable, constraints ->
                val p = measurable.measure(Constraints(maxWidth = from.rect.width.toInt(), minWidth = from.rect.width.toInt()))
                layout(constraints.maxWidth, constraints.maxHeight) {
                    p.placeWithLayer(0, 0) {
                        translationX = from.rect.left
                        translationY = from.rect.top
                        alpha = (1f - morph.progress * 8).coerceIn(0f, 1f)
                    }
                }
            },
    ) { Spacer(Modifier.size(CardDot)) }
}

/** The way back, and the preview's name, which comes from the card. */
@Composable
private fun BoxScope.Bar(name: String, project: String, morph: Morph, top: Dp, onBack: (() -> Unit)?) {
    val colors = DeployerTheme.colors
    Box(
        Modifier
            .fillMaxWidth()
            .height(top + 64.dp)
            .graphicsLayer { alpha = ((morph.progress - 0.7f) * 3.3f).coerceIn(0f, 1f) }
            .background(Brush.verticalGradient(0.76f to colors.ground, 1f to colors.ground.copy(alpha = 0f))),
    )
    if (onBack != null) IconAction(
        DeployerIcons.Back, "Back", onBack,
        Modifier
            .offset(x = 8.dp, y = top + 6.dp)
            .graphicsLayer {
                alpha = ((morph.progress - 0.4f) * 2.5f).coerceIn(0f, 1f)
                translationX = (1f - morph.progress.coerceIn(0f, 1f)) * 16.dp.toPx()
            },
    )
    Text(
        name,
        style = DeployerType.title,
        color = colors.ink,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        modifier = Modifier.layout { measurable, constraints ->
            val q = morph.progress.coerceIn(0f, 1.04f)
            val end = Offset(60.dp.toPx(), (top + 7.dp).toPx())
            val room = constraints.maxWidth - 80.dp.toPx()
            val from = morph.origin
            val start = from?.name
            val small = DeployerType.name.fontSize.value / DeployerType.title.fontSize.value
            // On the card there was less room for it.
            val width = if (start != null) lerp(from.nameWidth / small + 2, room, q.coerceAtMost(1f)) else room
            val p = measurable.measure(Constraints(maxWidth = width.toInt().coerceAtLeast(1)))
            layout(p.width, p.height) {
                p.placeWithLayer(0, 0) {
                    transformOrigin = TransformOrigin(0f, 0f)
                    val at = if (start != null) lerp(start, end, q) else end
                    translationX = at.x
                    translationY = at.y
                    scaleX = if (start != null) lerp(small, 1f, q) else 1f
                    scaleY = scaleX
                    alpha = if (start != null) 1f else share(q, 0.5f, 0.92f)
                }
            }
        },
    )
    val titleHeight = with(LocalDensity.current) { DeployerType.title.lineHeight.toDp() }
    SwapText(
        project, DeployerType.small,
        Modifier
            .padding(start = 60.dp, end = 20.dp, top = top + 7.dp + titleHeight)
            .graphicsLayer { alpha = share(morph.progress, 0.5f, 0.92f) },
        color = colors.muted,
        maxLines = 1,
    )
}
