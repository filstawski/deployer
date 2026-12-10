package io.github.filstawski.deployer.ui.logs

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.interaction.collectIsDraggedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.ui.brand.Dot
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotTone
import io.github.filstawski.deployer.ui.components.ErrorNotice
import io.github.filstawski.deployer.ui.components.IconAction
import io.github.filstawski.deployer.ui.components.SmallButton
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.Tabs
import io.github.filstawski.deployer.ui.components.rememberCopy
import io.github.filstawski.deployer.ui.components.rememberDone
import io.github.filstawski.deployer.ui.components.shareText
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import kotlinx.coroutines.launch

/** What the app or its build writes, following new lines until somebody scrolls back. */
@Composable
fun LogsPanel(viewModel: LogsViewModel, state: LogsState, name: String, bottom: Dp) {
    val colors = DeployerTheme.colors
    val copy = rememberCopy()
    val copied = rememberDone()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val list = rememberLazyListState()
    var follow by remember { mutableStateOf(true) }
    val dragged by list.interactionSource.collectIsDraggedAsState()
    LaunchedEffect(dragged) {
        if (dragged) snapshotFlow { list.canScrollForward }.collect { if (it) follow = false }
    }
    LaunchedEffect(list) {
        // Scrolling back down to the end follows again.
        snapshotFlow { list.isScrollInProgress }.collect { scrolling -> if (!scrolling && state.loaded) follow = !list.canScrollForward }
    }
    val last = state.lines.lastOrNull()?.number
    LaunchedEffect(last, state.build) {
        if (!follow || state.lines.isEmpty()) return@LaunchedEffect
        val shown = list.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
        // The first lines are simply there; what comes later pushes them up.
        if (shown == 0 || state.lines.lastIndex - shown > 40) list.scrollToItem(state.lines.lastIndex) else list.animateScrollToItem(state.lines.lastIndex)
    }

    Column(Modifier.fillMaxSize()) {
        Column(Modifier.padding(start = 20.dp, end = 76.dp, top = 28.dp, bottom = 10.dp)) {
            Text("Logs", style = DeployerType.panel, color = colors.ink, modifier = Modifier.semantics { heading() })
            Text(name, style = DeployerType.mono, color = colors.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Tabs(
            listOf(false, true), state.build,
            {
                follow = true
                viewModel.setBuild(it)
            },
            { if (it) "Build" else "App" },
        )
        state.error?.let { ErrorNotice(it, "Can't read the logs", Modifier.padding(top = 8.dp), surface = colors.panel2) }
        val side = with(LocalDensity.current) { 16.dp.roundToPx() }
        AnimatedContent(
            state.build to state,
            Modifier.weight(1f),
            transitionSpec = {
                (fadeIn(tween(200, 50)) + slideInHorizontally(tween(320, 50)) { if (targetState.first) side else -side }) togetherWith fadeOut(tween(120))
            },
            contentKey = { it.first },
            label = "source",
        ) { (build, s) ->
            Box(Modifier.fillMaxSize()) {
                when {
                    !s.loaded -> Row(
                        Modifier.padding(20.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(14.dp),
                    ) {
                        Dot(DotLook.Working, 26.dp)
                        Text("Reading the logs", style = DeployerType.body, color = colors.muted)
                    }
                    s.lines.isEmpty() -> if (s.error == null) {
                        Text(if (build) "No build log yet" else "No output yet", style = DeployerType.body, color = colors.muted, modifier = Modifier.padding(20.dp))
                    }
                    // The list belongs to the source that is shown; the one fading out keeps its own.
                    else -> SelectionContainer {
                        LazyColumn(
                            Modifier.fillMaxSize(),
                            state = if (build == state.build) list else rememberLazyListState(Int.MAX_VALUE),
                            contentPadding = PaddingValues(horizontal = 20.dp, vertical = 10.dp),
                        ) {
                            items(s.lines, key = { it.number }) { line ->
                                Text(line.text.ifEmpty { " " }, style = DeployerType.log, color = line.tone?.let(colors::tone) ?: colors.ink)
                            }
                        }
                    }
                }
            }
        }
        Row(
            Modifier
                .drawBehind { drawRect(colors.panelLine, size = Size(size.width, 1.dp.toPx())) }
                .padding(start = 20.dp, end = 10.dp, top = 6.dp, bottom = bottom + 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Dot(if (state.paused) DotLook.of(io.github.filstawski.deployer.api.State.Stopped) else DotLook.full(DotTone.Live), 18.dp)
            SwapText(
                when {
                    state.paused -> "Paused"
                    follow -> "Following new lines"
                    else -> "Scrolled back"
                },
                DeployerType.small,
                Modifier
                    .weight(1f)
                    .padding(start = 12.dp),
                color = colors.muted,
                maxLines = 1,
            )
            AnimatedVisibility(
                !follow,
                enter = fadeIn(tween(200)) + expandHorizontally(tween(260)),
                exit = fadeOut(tween(120)) + shrinkHorizontally(tween(260)),
            ) {
                SmallButton("Latest", {
                    follow = true
                    scope.launch { if (state.lines.isNotEmpty()) list.animateScrollToItem(state.lines.lastIndex) }
                }, icon = DeployerIcons.Latest)
            }
            IconAction(if (state.paused) DeployerIcons.Play else DeployerIcons.Pause, if (state.paused) "Resume" else "Pause", { viewModel.setPaused(!state.paused) })
            IconAction(if (copied.showing) DeployerIcons.Check else DeployerIcons.Copy, "Copy logs", {
                copy("Logs", viewModel.text())
                copied.show()
            }, enabled = state.lines.isNotEmpty())
            IconAction(DeployerIcons.Share, "Share logs", { context.shareText(viewModel.text(), "$name logs") }, enabled = state.lines.isNotEmpty())
        }
    }
}
