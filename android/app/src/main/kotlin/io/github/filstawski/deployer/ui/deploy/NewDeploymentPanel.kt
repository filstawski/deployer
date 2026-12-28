package io.github.filstawski.deployer.ui.deploy

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.exclude
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.model.uploaded
import io.github.filstawski.deployer.ui.brand.Dot
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.addD
import io.github.filstawski.deployer.ui.components.BigButton
import io.github.filstawski.deployer.ui.components.CommandBox
import io.github.filstawski.deployer.ui.components.ErrorNotice
import io.github.filstawski.deployer.ui.components.Field
import io.github.filstawski.deployer.ui.components.Notice
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.Tabs
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.Tick
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import kotlinx.coroutines.delay

private const val MAX_BRANCHES = 100
private val ButtonDot = 30.dp

/** Below this height, the settings go next to the branches instead of below them. */
internal val LowScreen = 480.dp

/**
 * Deploys branches: pick a project and a branch, take or change the suggested
 * name, and choose a lifetime. Holding a branch starts choosing several.
 *
 * The button of a single deployment draws itself together into a dot, which
 * becomes the new preview's: [onOpened] receives where that dot is.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun NewDeploymentPanel(
    viewModel: NewDeploymentViewModel,
    state: NewDeploymentState,
    bottom: Dp,
    onOpened: (Deployment, dot: Offset) -> Unit,
    /** Several branches were started; [message] says what. */
    onFinished: (message: String) -> Unit,
) {
    val colors = DeployerTheme.colors
    val focus = LocalFocusManager.current
    var searching by remember { mutableStateOf(false) }
    val dot = remember { arrayOf(Offset.Zero) }
    val leaving = state.opened != null
    val rest by animateFloatAsState(if (leaving) 0f else 1f, tween(160), label = "rest")
    LaunchedEffect(state.opened) {
        val opened = state.opened ?: return@LaunchedEffect
        // Everything else has to be gone before the panel turns into the preview.
        delay(220)
        onOpened(opened, dot[0])
    }
    LaunchedEffect(state.finished) { state.finished?.let(onFinished) }

    val choice: @Composable (Modifier) -> Unit = { modifier ->
        Column(modifier.graphicsLayer { alpha = rest }) {
            Text(
                "New preview",
                style = DeployerType.panel,
                color = colors.ink,
                modifier = Modifier
                    .padding(start = 20.dp, end = 76.dp, top = 28.dp, bottom = 12.dp)
                    .semantics { heading() },
            )
            when {
                !state.loaded -> Loading("Asking the server for its projects")
                state.projects.isEmpty() -> state.error?.let {
                    ErrorNotice(it, "Can't load the projects", surface = colors.panel2, action = "Try again", onAction = viewModel::load)
                } ?: NoProjects()
                else -> Branches(
                    viewModel, state,
                    onSearching = { searching = it },
                    onChosen = { focus.clearFocus() },
                )
            }
        }
    }
    val settings: @Composable (Modifier, beside: Boolean) -> Unit = { modifier, beside ->
        // The keyboard needs the room while somebody searches; what was chosen comes back after.
        val kind = when {
            state.selected.isEmpty() || state.projects.isEmpty() || searching && WindowInsets.isImeVisible -> Kind.None
            state.selected.size > 1 -> Kind.Several
            state.existing != null -> Kind.Update
            else -> Kind.New
        }
        AnimatedContent(
            kind to state,
            modifier,
            transitionSpec = {
                fadeIn(tween(200, 60)) togetherWith fadeOut(tween(120)) using
                    SizeTransform(clip = true) { _, _ -> spring(0.9f, 480f, IntSize(1, 1)) }
            },
            contentAlignment = Alignment.BottomStart,
            contentKey = { it.first },
            label = "foot",
        ) { (shown, s) ->
            if (shown == Kind.None) return@AnimatedContent Spacer(Modifier.fillMaxWidth())
            Column(
                Modifier
                    .fillMaxWidth()
                    .drawBehind { if (!beside) drawRect(colors.panelLine, size = Size(size.width, 1.dp.toPx()), alpha = rest) }
                    // [bottom] already keeps clear of the navigation bar, which the keyboard covers.
                    .windowInsetsPadding(WindowInsets.ime.exclude(WindowInsets.navigationBars))
                    .padding(top = 14.dp, bottom = bottom + 8.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Column(
                    Modifier
                        .weight(1f, fill = false)
                        .graphicsLayer { alpha = rest }
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) { Plan(shown, s, viewModel) }
                BigButton(
                    submitLabel(s),
                    DeployerIcons.Arrow,
                    {
                        focus.clearFocus()
                        viewModel.submit()
                    },
                    Modifier
                        .padding(end = EdgeGap)
                        .onGloballyPositioned { c ->
                            val box = c.boundsInRoot()
                            dot[0] = Offset(box.right - ButtonDot.value * (box.height / 60f), box.center.y)
                        },
                    enabled = s.canSubmit,
                    working = s.submitting && s.selected.size > 1,
                    gathered = (s.submitting || s.opened != null) && s.selected.size == 1,
                    turning = s.opened == null,
                )
            }
        }
    }
    BoxWithConstraints(Modifier.fillMaxSize()) {
        if (maxHeight < LowScreen && maxWidth > LowScreen) {
            // Too low for both, as on a phone held sideways.
            Row(Modifier.fillMaxSize()) {
                choice(Modifier.weight(1f))
                settings(
                    Modifier
                        .weight(1f)
                        .padding(top = 76.dp)
                        .align(Alignment.Bottom),
                    true,
                )
            }
        } else {
            Column(Modifier.fillMaxSize()) {
                choice(Modifier.weight(1f))
                settings(Modifier.fillMaxWidth(), false)
            }
        }
    }
}

private enum class Kind { None, New, Update, Several }

private fun submitLabel(s: NewDeploymentState): String {
    val existing = s.existing
    if (s.selected.size <= 1) return if (existing != null) "Update ${existing.name}" else "Deploy ${s.branch.orEmpty()}"
    val updates = s.plans.count { it.update != null }
    val new = s.plans.size - updates
    return when {
        updates == 0 -> "Deploy $new branches"
        new == 0 -> "Update $updates previews"
        else -> "Deploy $new, update $updates"
    }
}

@Composable
private fun Loading(text: String) {
    Row(
        Modifier.padding(20.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Dot(DotLook.Working, 26.dp)
        Text(text, style = DeployerType.body, color = DeployerTheme.colors.muted)
    }
}

@Composable
private fun Branches(
    viewModel: NewDeploymentViewModel,
    state: NewDeploymentState,
    onSearching: (Boolean) -> Unit,
    onChosen: () -> Unit,
) {
    val colors = DeployerTheme.colors
    val list = rememberLazyListState()
    val matches = state.matches.take(MAX_BRANCHES)
    LaunchedEffect(state.project) { list.scrollToItem(0) }
    // Locked while deploying: the result is about this project's branches.
    if (state.projects.size > 1) {
        Tabs(state.projects, state.project, viewModel::selectProject, { it.name }, enabled = !state.submitting)
    } else {
        Text(state.projects.single().name, style = DeployerType.small, color = colors.muted, modifier = Modifier.padding(horizontal = 20.dp))
    }
    Field(
        state.query, viewModel::setQuery,
        Modifier
            .padding(top = 10.dp, end = 20.dp)
            .onFocusChanged { onSearching(it.hasFocus) },
        icon = DeployerIcons.Search,
        placeholder = "Search, or type a branch or commit",
        keyboard = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done, autoCorrectEnabled = false),
        actions = KeyboardActions(onDone = { onChosen() }),
    )
    SwapText(
        when {
            state.picking -> "${state.selected.size} chosen. Tap to add or remove."
            else -> "Hold a branch to choose several"
        },
        DeployerType.small,
        Modifier.padding(start = 20.dp, end = 20.dp, top = 12.dp, bottom = 6.dp),
        color = colors.muted,
    )
    state.branchError?.let {
        ErrorNotice(it, "Can't list the branches", Modifier.padding(vertical = 6.dp), surface = colors.panel2, action = "Try again", onAction = { state.project?.let(viewModel::selectProject) })
    }
    if (state.loadingBranches) Loading("Asking the repository for its branches")

    // One mark for the one chosen branch: it slides there, also while the list scrolls.
    val only = if (state.picking) -1 else matches.indexOf(state.branch)
    val mark = remember { Springs(0f, 0f) }
    LaunchedEffect(only) {
        if (only < 0) return@LaunchedEffect mark.to(1, 0f, Rates.Quick)
        if (mark[1] < 0.1f) mark.snap(0, only.toFloat())
        mark.toAll(floatArrayOf(only.toFloat(), 1f)) { Rates.Quick }
    }
    val path = remember { Path() }
    LazyColumn(
        Modifier
            .fillMaxSize()
            .clipToBounds()
            .drawBehind {
                val first = list.layoutInfo.visibleItemsInfo.firstOrNull() ?: return@drawBehind
                if (mark[1] <= 0.01f) return@drawBehind
                val y = first.offset + (mark[0] - first.index) * first.size
                path.rewind()
                path.addD(Rect(0f, y, size.width - EdgeGap.toPx(), y + first.size), first.size / 2f, first.size / 2f)
                drawPath(path, colors.panel2, alpha = mark[1].coerceIn(0f, 1f))
            },
        state = list,
    ) {
        items(matches, key = { it }) { name ->
            BranchRow(
                state, name,
                onClick = {
                    onChosen()
                    viewModel.selectBranch(name)
                },
                onLongClick = {
                    onChosen()
                    viewModel.pick(name)
                },
                Modifier.animateItem(fadeInSpec = tween(200), fadeOutSpec = tween(120), placementSpec = spring(0.9f, 480f)),
            )
        }
        if (state.matches.size > MAX_BRANCHES) {
            item {
                Text(
                    "${state.matches.size - MAX_BRANCHES} more. Search to find them.",
                    style = DeployerType.small,
                    color = colors.muted,
                    modifier = Modifier.padding(horizontal = 20.dp, vertical = 14.dp),
                )
            }
        }
    }
}

@Composable
private fun BranchRow(state: NewDeploymentState, name: String, onClick: () -> Unit, onLongClick: () -> Unit, modifier: Modifier) {
    val colors = DeployerTheme.colors
    val haptics = LocalHapticFeedback.current
    val chosen = name in state.selected
    val branch = state.branches.firstOrNull { it.name == name }
    val live = state.live.firstOrNull { it.projectId == state.project?.id && !it.uploaded && it.ref == name }
    val ground by animateColorAsState(if (chosen && state.picking) colors.panel2 else colors.panel2.copy(alpha = 0f), tween(200), label = "chosen")
    val path = remember { Path() }
    Row(
        modifier
            .fillMaxWidth()
            .padding(end = EdgeGap)
            .heightIn(min = 60.dp)
            .drawBehind {
                path.rewind()
                path.addD(Rect(Offset.Zero, size), size.height / 2, size.height / 2)
                drawPath(path, ground)
            }
            .combinedClickable(
                enabled = !state.submitting,
                onClick = onClick,
                onLongClick = {
                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                    onLongClick()
                },
                onLongClickLabel = "Choose several",
            )
            .semantics {
                if (state.picking) {
                    role = Role.Checkbox
                    toggleableState = ToggleableState(chosen)
                } else {
                    role = Role.RadioButton
                    selected = chosen
                }
            }
            .padding(start = 20.dp, end = 16.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Text(name, style = DeployerType.name, color = colors.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val details = listOfNotNull(
                "default".takeIf { branch?.default == true },
                branch?.commit?.take(7),
                live?.let { "live as ${it.name}" },
                "not listed; deploys as typed".takeIf { branch == null },
            )
            Text(details.joinToString(" · "), style = DeployerType.small, color = colors.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Tick(chosen, many = state.picking)
    }
}

/** What deploying the chosen branches will do, and what can still be changed about it. */
@Composable
private fun Plan(kind: Kind, state: NewDeploymentState, viewModel: NewDeploymentViewModel) {
    val colors = DeployerTheme.colors
    when (kind) {
        Kind.None -> Unit
        Kind.New -> {
            Field(
                state.name, viewModel::setName, Modifier.padding(end = EdgeGap),
                label = "Name",
                error = state.nameError != null,
                enabled = !state.submitting,
                keyboard = KeyboardOptions(keyboardType = KeyboardType.Ascii, imeAction = ImeAction.Done, autoCorrectEnabled = false),
            )
            val address = state.status?.previewUrl?.replace("{name}", state.name.ifEmpty { "name" })?.removePrefix("https://")
            SmallText(state.nameError ?: address?.let { "Preview at $it" }.orEmpty(), if (state.nameError != null) colors.trouble else colors.muted)
            state.match?.let { match -> TextAction("Update ${match.name} instead", { viewModel.setCreateNew(false) }, Modifier.padding(start = 8.dp)) }
        }
        Kind.Update -> {
            val name = state.existing?.name.orEmpty()
            Text(
                "$name already runs this branch. Updating rebuilds it from the latest commit and keeps its address and lifetime.",
                style = DeployerType.body,
                color = colors.ink,
                modifier = Modifier.padding(horizontal = 20.dp),
            )
            TextAction("Create a new preview instead", { viewModel.setCreateNew(true) }, Modifier.padding(start = 8.dp))
        }
        Kind.Several -> Column(
            Modifier
                .heightIn(max = 168.dp)
                .verticalScroll(rememberScrollState()),
        ) { state.plans.forEach { PlanRow(state, it, viewModel) } }
    }
    if (state.overLimit > 0) {
        val room = state.plans.count { it.update == null } - state.overLimit
        SmallText(
            if (state.plans.size == 1) "The server has no room left. Destroy a preview first, or it won't start."
            else "The server has ${if (room > 0) "room for $room more" else "no room left"}. ${state.overLimit} of these won't start.",
            colors.time,
        )
    }
    if (state.plans.any { it.update == null }) {
        Tabs(state.lifetimes, state.lifetime, viewModel::setLifetime, { it.label + if (it.isMax) " (max)" else "" }, enabled = !state.submitting)
    }
    state.error?.let { ErrorNotice(it, "That didn't work", trouble = true, surface = colors.panel2) }
    if (state.failures.isNotEmpty()) {
        Notice(
            if (state.started > 0) "${state.started} started, ${state.failures.size} didn't" else "None of them started",
            state.failures.joinToString("\n") { (branch, error) -> "$branch: ${error.message}" },
            trouble = true,
            surface = colors.panel2,
        )
    }
}

@Composable
private fun SmallText(text: String, color: androidx.compose.ui.graphics.Color) =
    Text(text, style = DeployerType.small, color = color, modifier = Modifier.padding(horizontal = 20.dp))

/** One of several chosen branches: the preview it creates, or the one it updates. */
@Composable
private fun PlanRow(state: NewDeploymentState, plan: Plan, viewModel: NewDeploymentViewModel) {
    val colors = DeployerTheme.colors
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 44.dp)
            .padding(start = 20.dp, end = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(plan.name, style = DeployerType.mono, fontWeight = FontWeight.SemiBold, color = colors.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
        if (state.matchFor(plan.branch) == null) {
            Text("New", style = DeployerType.small, color = colors.muted, modifier = Modifier.padding(horizontal = 12.dp))
        } else {
            // Tapping it switches between updating the preview the branch has and creating another.
            TextAction(if (plan.update != null) "Update" else "New", { viewModel.setCreateNew(plan.branch, plan.update != null) }, enabled = !state.submitting)
        }
    }
}

@Composable
private fun NoProjects() {
    val colors = DeployerTheme.colors
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text("No projects yet", style = DeployerType.strong, color = colors.ink, modifier = Modifier.padding(horizontal = 20.dp))
        Text(
            "A project is a repository the server builds from. Run this in a repository on your computer; it registers the project and deploys the branch.",
            style = DeployerType.body,
            color = colors.muted,
            modifier = Modifier.padding(horizontal = 20.dp),
        )
        CommandBox("deployer deploy", Modifier.padding(end = EdgeGap))
    }
}
