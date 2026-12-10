package io.github.filstawski.deployer.ui.deployments

import androidx.compose.animation.core.VisibilityThreshold
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.model.StateFilter
import io.github.filstawski.deployer.model.headline
import io.github.filstawski.deployer.model.overview
import io.github.filstawski.deployer.ui.brand.Emblem
import io.github.filstawski.deployer.ui.components.CommandBox
import io.github.filstawski.deployer.ui.components.ErrorNotice
import io.github.filstawski.deployer.ui.components.Notice
import io.github.filstawski.deployer.ui.components.SmallButton
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.Tabs
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.Words
import io.github.filstawski.deployer.ui.components.rememberNow
import io.github.filstawski.deployer.ui.shell.Morph
import io.github.filstawski.deployer.ui.shell.Origin
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap

/** The list's width on large screens, where a line across all of it would be hard to follow. */
val ListWidth = 600.dp

/** Every preview on the server, behind whatever else is open. */
@Composable
fun DeploymentsScreen(
    viewModel: DeploymentsViewModel,
    state: DeploymentsState,
    serverName: String,
    shelf: Shelf,
    list: LazyListState,
    morph: Morph,
    top: Dp,
    bottom: Dp,
    /** Out of sight altogether, while a panel turns into a preview in front of it. */
    hidden: Boolean,
    /** Another layer is in front: nothing here can be reached. */
    covered: Boolean,
    /** A panel opened over the logo's corner. */
    logoHidden: Boolean,
    askForNotifications: Boolean,
    onAllowNotifications: () -> Unit,
    onDeclineNotifications: () -> Unit,
    onOpen: (Deployment) -> Unit,
    onExtend: (Deployment) -> Unit,
) {
    val colors = DeployerTheme.colors
    val now by rememberNow()
    val density = LocalDensity.current
    val pull = remember(viewModel, density) { PullToRefresh(density, viewModel::refresh) }
    SideEffect { pull.enabled = !state.selecting && state.loaded }
    LaunchedEffect(state.visible, state.deployments) { shelf.show(state.visible, state.deployments) }
    val (logo, branch) = rememberLogo(pull, loading = !state.loaded, refreshing = state.refreshing)
    val glide = spring(dampingRatio = 0.9f, stiffness = 380f, visibilityThreshold = IntOffset.VisibilityThreshold)

    Box(
        Modifier
            .fillMaxSize()
            .graphicsLayer { alpha = if (hidden) 0f else 1f }
            .then(if (covered) Modifier.clearAndSetSemantics { } else Modifier),
    ) {
        LazyColumn(
            Modifier
                .fillMaxSize()
                .nestedScroll(pull)
                .semantics {
                    customActions = listOf(CustomAccessibilityAction("Refresh") { viewModel.refresh(); true })
                }
                .graphicsLayer { translationY = pull.distance },
            state = list,
            contentPadding = PaddingValues(top = top + 70.dp, bottom = bottom + 128.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            userScrollEnabled = !covered,
        ) {
            val leaves = Modifier.graphicsLayer { alpha = 1f - (morph.progress * 3).coerceIn(0f, 1f) }
            item(key = "headline") {
                Column(leaves.animateItem(placementSpec = glide)) {
                    Words(
                        when {
                            !state.loaded -> "Loading previews"
                            state.deployments.isEmpty() && state.error != null -> "Can't reach $serverName"
                            else -> headline(state.deployments)
                        },
                        DeployerType.page.copy(color = colors.ink),
                        Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp),
                        heading = true,
                    )
                    val line = if (state.loaded && state.status != null) overview(state.deployments, state.status.deployments, now) else ""
                    SwapText(
                        line,
                        DeployerType.body,
                        Modifier
                            .padding(start = 20.dp, end = 20.dp, top = 6.dp)
                            .heightIn(min = 24.dp),
                        color = colors.muted,
                    )
                    if (state.deployments.isNotEmpty()) {
                        Tabs(
                            StateFilter.entries,
                            state.filter,
                            viewModel::setFilter,
                            { it.label },
                            Modifier.padding(top = 8.dp, bottom = 2.dp),
                            shows = { it == StateFilter.All || state.count(it) > 0 },
                            count = state::count,
                        )
                    }
                }
            }
            state.error?.let { error ->
                item(key = "error") {
                    ErrorNotice(
                        error,
                        title = if (state.deployments.isEmpty()) "No answer" else "Can't refresh",
                        modifier = leaves.width().animateItem(placementSpec = glide),
                        action = "Try again",
                        onAction = viewModel::refresh,
                    )
                }
            }
            state.bulk?.takeIf { it.finished && it.failures.isNotEmpty() }?.let { run ->
                item(key = "bulk") { BulkFailures(run, viewModel::dismissBulk, leaves.width().animateItem(placementSpec = glide)) }
            }
            if (askForNotifications && state.loaded && state.error == null) {
                item(key = "notifications") {
                    Notice(
                        "Get notified",
                        "When a preview is ready, fails, or has less than an hour left. The app checks about every 15 minutes, " +
                            "and every few seconds after you start something here.",
                        leaves.width().animateItem(placementSpec = glide),
                    ) {
                        SmallButton("Turn on", onAllowNotifications, Modifier.padding(start = 12.dp))
                        TextAction("Not now", onDeclineNotifications)
                    }
                }
            }
            items(shelf.slots, key = { it.id }) { slot ->
                val d = slot.deployment
                val busy = state.bulk?.takeIf { d.name in it.waiting }?.action?.doing
                PreviewCard(
                    slot, now, busy,
                    canWrite = state.canWrite,
                    choosing = state.selecting,
                    chosen = d.id in state.selected,
                    away = morph.subject == d.id,
                    onClick = { if (state.selecting) viewModel.toggle(d) else onOpen(d) },
                    // Only a token that may change deployments can act on several.
                    onLongClick = if (state.canWrite) ({ viewModel.toggle(d) }) else null,
                    onExtend = { onExtend(d) },
                    modifier = Modifier
                        .width()
                        .animateItem(fadeInSpec = null, placementSpec = glide, fadeOutSpec = tween(120))
                        .graphicsLayer {
                            val p = morph.progress
                            if (p > 0f && morph.subject != d.id) {
                                alpha = 1f - (p * 3).coerceIn(0f, 1f)
                                translationY = p * 26.dp.toPx() * morph.side(d.id, shelf)
                            }
                        },
                )
            }
            if (state.loaded && state.deployments.isEmpty() && state.error == null) {
                item(key = "empty") {
                    Column(leaves.width().padding(end = EdgeGap, top = 4.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                        Text(
                            if (state.canWrite) "Deploy a branch with the button below, or from a repository on your computer:" else "Previews show up here once somebody deploys a branch:",
                            style = DeployerType.body,
                            color = colors.muted,
                            modifier = Modifier.padding(horizontal = 20.dp),
                        )
                        CommandBox("deployer deploy", surface = colors.card)
                    }
                }
            }
        }
        val gone by animateFloatAsState(if (logoHidden) 0f else 1f, tween(200), label = "logo")
        Box(
            Modifier
                .fillMaxWidth()
                .height(top + 60.dp)
                .graphicsLayer { alpha = 1f - (morph.progress * 3).coerceIn(0f, 1f) }
                .background(Brush.verticalGradient(0.7f to colors.ground, 1f to colors.ground.copy(alpha = 0f))),
        )
        Emblem(
            logo, branch, colors.pale, colors.ground,
            Modifier
                .align(Alignment.TopEnd)
                .offset(x = (-18).dp, y = top + 7.dp)
                .size(44.dp)
                .graphicsLayer {
                    if (pull.held) branch.hold(pull.drawn)
                    // The logo comes closer while it is at work.
                    val near = pull.distance / 76.dp.toPx()
                    transformOrigin = TransformOrigin(1f, 0f)
                    translationX = -4.dp.toPx() * near.coerceAtMost(1f)
                    translationY = pull.distance * 0.18f
                    scaleX = 1f + near.coerceIn(0f, 1.3f) * 0.75f
                    scaleY = scaleX
                    alpha = gone * (1f - (morph.progress * 3).coerceIn(0f, 1f))
                },
        )
    }
}

private fun Modifier.width() = widthIn(max = ListWidth)

/** Cards above the open one step up, those below it step down. */
private fun Morph.side(id: String, shelf: Shelf): Float {
    val open = shelf.slots.indexOfFirst { it.id == subject }
    return if (open < 0) 0f else if (shelf.slots.indexOfFirst { it.id == id } < open) -1f else 1f
}

/** The card of [id] as it is on screen now, or null when it is scrolled away. */
fun LazyListState.originOf(id: String, shelf: Shelf, color: androidx.compose.ui.graphics.Color, density: Density): Origin? = with(density) {
    val slot = shelf[id] ?: return null
    val item = layoutInfo.visibleItemsInfo.firstOrNull { it.key == id } ?: return null
    val y = (item.offset - layoutInfo.viewportStartOffset).toFloat()
    val width = minOf(layoutInfo.viewportSize.width.toFloat(), ListWidth.toPx()) - EdgeGap.toPx()
    val round = minOf(CardRound.toPx(), item.size / 2f)
    Origin(
        rect = Rect(0f, y, width, y + item.size),
        top = round,
        bottom = round,
        dot = Offset(0f, y) + slot.dotPlace,
        dotRadius = CardDot.toPx() / 20 * 9,
        color = color,
        name = Offset(0f, y) + slot.namePlace,
        nameWidth = slot.nameWidth,
    )
}
