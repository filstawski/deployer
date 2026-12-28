package io.github.filstawski.deployer.ui.shell

import android.content.pm.PackageManager
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import io.github.filstawski.deployer.AppContainer
import io.github.filstawski.deployer.BuildConfig
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.data.Connection
import io.github.filstawski.deployer.model.BulkAction
import io.github.filstawski.deployer.model.TimeFormat
import io.github.filstawski.deployer.model.canStart
import io.github.filstawski.deployer.model.canStop
import io.github.filstawski.deployer.model.canUpdate
import io.github.filstawski.deployer.model.durationLabel
import io.github.filstawski.deployer.model.expiryAfter
import io.github.filstawski.deployer.model.leaseRemaining
import io.github.filstawski.deployer.model.previews
import io.github.filstawski.deployer.model.ttl
import io.github.filstawski.deployer.model.uploaded
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotMotion
import io.github.filstawski.deployer.ui.brand.tone
import io.github.filstawski.deployer.ui.components.Message
import io.github.filstawski.deployer.ui.components.MessageHost
import io.github.filstawski.deployer.ui.components.Tool
import io.github.filstawski.deployer.ui.components.rememberLast
import io.github.filstawski.deployer.ui.connect.ConnectPanel
import io.github.filstawski.deployer.ui.connect.ConnectViewModel
import io.github.filstawski.deployer.ui.deploy.NewDeploymentPanel
import io.github.filstawski.deployer.ui.deploy.NewDeploymentViewModel
import io.github.filstawski.deployer.ui.deployment.DeploymentScreen
import io.github.filstawski.deployer.ui.deployment.DeploymentState
import io.github.filstawski.deployer.ui.deployment.DeploymentViewModel
import io.github.filstawski.deployer.ui.deployment.dotLook
import io.github.filstawski.deployer.ui.deployments.ChosenTools
import io.github.filstawski.deployer.ui.deployments.DeploymentsScreen
import io.github.filstawski.deployer.ui.deployments.DeploymentsState
import io.github.filstawski.deployer.ui.deployments.bulkQuestion
import io.github.filstawski.deployer.ui.extend.BulkExtendPanel
import io.github.filstawski.deployer.ui.extend.ExtendPanel
import io.github.filstawski.deployer.ui.logs.LogsPanel
import io.github.filstawski.deployer.ui.logs.LogsViewModel
import io.github.filstawski.deployer.ui.motion.Rate
import io.github.filstawski.deployer.ui.rememberNotifications
import io.github.filstawski.deployer.ui.servers.ServerTab
import io.github.filstawski.deployer.ui.servers.ServersPanel
import io.github.filstawski.deployer.ui.servers.removeQuestion
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import java.time.Instant
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

private val DimRate = Rate(260f, 32f)
private const val DIM = 0.74f

/** How far a panel leans toward its edge while the back gesture is held. */
private val Lean = 56.dp

/**
 * The whole app. The list lies at the bottom, an open preview in front of it,
 * and over both the two surfaces at the left edge, which hold everything else.
 */
@Composable
fun Shell(shell: ShellState, container: AppContainer, connections: List<Connection>, active: Connection?, times: TimeFormat) {
    val colors = DeployerTheme.colors
    val density = LocalDensity.current
    val scope = rememberCoroutineScope()
    val session = active?.let { shell.session?.takeIf { s -> s.connection == it } }
    val home = session?.home?.state?.collectAsStateWithLifecycle()?.value ?: DeploymentsState()
    val notifications = rememberNotifications(container)
    val pager = session?.pager
    // What somebody is choosing in the Extend panel, for the open preview's dot to show.
    var held by remember { mutableStateOf<Duration?>(null) }
    var corner by remember { mutableStateOf(Offset.Zero) }

    BoxWithConstraints(
        Modifier
            .fillMaxSize()
            .background(colors.ground)
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal))
            .clipToBounds()
            .onGloballyPositioned { corner = it.positionInRoot() },
    ) {
        val bars = WindowInsets.safeDrawing.only(WindowInsetsSides.Top).asPaddingValues()
        val space = Space(maxWidth, maxHeight, bars.calculateTopPadding(), WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding())
        val landing = with(density) {
            Landing((space.top + 60.dp).toPx(), minOf(constraints.maxWidth * 0.54f, constraints.maxHeight * 0.25f).toInt().toFloat())
        }
        SideEffect {
            shell.space = space
            shell.size = IntSize(constraints.maxWidth, constraints.maxHeight)
            shell.landing = landing
        }

        BackGestures(shell, home)

        // The preview's own state, from the moment it opens until it is a card again.
        val page = pager?.name?.let { name ->
            key(pager.serial) {
                val model = shell.scopes.remember(ShellState.PREVIEW, "${session.connection.id}:${pager.serial}") {
                    DeploymentViewModel(
                        container.api(session.connection), name,
                        onSubmitted = { operations -> container.followUp(session.connection.id, operations) },
                        known = pager.known,
                        status = home.status,
                    )
                }
                Page(name, model, model.state.collectAsStateWithLifecycle().value)
            }
        }
        val open = pager?.open == true
        val panel = shell.panel
        val tab = if (active == null && shell.tab !is Tab.Connect) Tab.Connect(first = true) else shell.tab

        if (session != null) {
            WhileVisible(session.home, pager?.name == null) { session.home.poll() }
            key(session.connection.id) {
                DeploymentsScreen(
                    session.home, home,
                    serverName = session.connection.name,
                    shelf = session.shelf,
                    list = session.list,
                    morph = session.pager.morph,
                    top = space.top,
                    bottom = space.bottom,
                    hidden = session.pager.fromPanel,
                    covered = open || panel != null || tab != Tab.Chip,
                    logoHidden = tab != Tab.Chip,
                    askForNotifications = notifications.ask,
                    onAllowNotifications = notifications.enable,
                    onDeclineNotifications = notifications.decline,
                    onOpen = shell::open,
                    onExtend = { shell.open(Dock.Extend(listOf(it), several = false)) },
                )
            }
        }
        if (session != null && page != null) {
            key(session.pager.serial) {
                OpenPreview(shell, session, page, times, space, landing, held, covered = panel != null || tab != Tab.Chip)
            }
        }
        Box(
            Modifier
                .align(Alignment.BottomStart)
                .fillMaxWidth()
                .height(space.bottom + 96.dp)
                .background(Brush.verticalGradient(0f to colors.ground.copy(alpha = 0f), 0.75f to colors.ground)),
        )
        Reports(shell, home, page, open)
        MessageHost(
            shell.messages,
            Modifier
                .align(Alignment.BottomStart)
                .padding(bottom = space.bottom + 92.dp),
        )
        Scrim(shell, shown = panel != null || tab == Tab.Servers)

        val canWrite = if (open) page?.state?.canWrite == true else home.canWrite
        val base = when {
            session == null -> Dock.None
            open -> Dock.Tools
            home.selecting -> Dock.Choose
            home.canWrite -> Dock.Home
            else -> Dock.None
        }
        val dock = panel ?: base
        val pull = with(density) { 500.dp.toPx() }
        fun dimmed(by: Float) {
            if (by == 0f) scope.launch { shell.dim.to(0, 1f, DimRate) } else shell.dim.snap(0, 1f - (by / pull).coerceIn(0f, 1f))
        }
        EdgeSurface(
            shell.top, tab,
            tab.spec(space, hidden = tab == Tab.Chip && (open || panel?.isTall == true)),
            fromTop = true,
            color = if (tab == Tab.Chip) colors.card else colors.panel,
            knobLabel = "Close",
            onKnob = if (tab == Tab.Servers || tab is Tab.Connect && !tab.first) shell::closeTab else null,
            onDismiss = if (tab == Tab.Servers) shell::closeTab else null,
            onPull = ::dimmed,
        ) { mode -> TabContent(mode, shell, container, connections, session, home, space, notifications.on, notifications.enable) }
        EdgeSurface(
            shell.dock, dock,
            dock.spec(space, canWrite, hidden = tab != Tab.Chip),
            fromTop = false,
            color = colors.panel,
            knobLabel = if (dock == Dock.Choose) "Stop choosing" else "Close",
            onKnob = when {
                dock.isPanel -> shell::close
                dock == Dock.Choose -> session?.home?.let { it::clearSelection }
                else -> null
            },
            onDismiss = if (dock.isPanel) shell::close else null,
            onPull = ::dimmed,
        ) { mode ->
            if (session != null) DockContent(mode, shell, container, session, home, page, times, space, onHold = { held = it }, corner = { corner })
        }
    }
}

/** The open preview with everything that is known about it. */
private class Page(val name: String, val model: DeploymentViewModel, val state: DeploymentState)

/** Runs [block] again and again while the app is on screen and [on] is set. */
@Composable
private fun WhileVisible(key: Any, on: Boolean, block: suspend () -> Unit) {
    val lifecycle = LocalLifecycleOwner.current
    LaunchedEffect(lifecycle, key, on) { if (on) lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { block() } }
}

@Composable
private fun OpenPreview(
    shell: ShellState,
    session: Session,
    page: Page,
    times: TimeFormat,
    space: Space,
    landing: Landing,
    held: Duration?,
    covered: Boolean,
) {
    val pager = session.pager
    val state = page.state
    val deployment = state.deployment
    val now = remember(state, held) { Instant.now() }
    WhileVisible(page.model, pager.open) { page.model.poll() }
    LaunchedEffect(deployment, state.destroyed) {
        val d = deployment ?: return@LaunchedEffect
        if (state.destroyed || d.state == State.Destroyed) return@LaunchedEffect
        session.home.take(d)
        if (pager.morph.subject == null) pager.morph.subject = d.id
    }
    LaunchedEffect(state.destroyed) { if (state.destroyed && deployment != null) shell.destroyed(deployment) }

    // The card's own dot becomes the emblem's, so it keeps turning where it was.
    val slot = pager.morph.subject?.let { id -> session.shelf.slots.firstOrNull { it.id == id } }
    val look = state.dotLook(now, null)
    val tone = DeployerTheme.colors.tone(look.tone)
    val dot = remember { shell.dot ?: slot?.dot ?: DotMotion(look, tone) }
    SideEffect { if (slot != null && slot.dot !== dot) slot.dot = dot }

    DeploymentScreen(
        page.model, state, page.name, times,
        morph = pager.morph,
        landing = landing,
        dot = dot,
        scroll = pager.scroll,
        top = space.top,
        bottom = space.bottom,
        held = held?.let { by -> deployment?.expiryAfter(by, now)?.let { deployment.copy(expiresAt = it).leaseRemaining(now) } },
        covered = covered || !pager.open,
        leaving = pager.leaving,
        onBack = { shell.back() },
        onLogs = { build -> shell.open(Dock.Logs(build)) },
        onExtend = { shell.open(Dock.Extend(listOf(it), several = false)) },
    )
}

/** Says what happened, and what is still going on. */
@Composable
private fun Reports(shell: ShellState, home: DeploymentsState, page: Page?, open: Boolean) {
    val messages = shell.messages
    val run = home.bulk?.takeUnless { it.finished || open }
    LaunchedEffect(run) {
        if (run != null) {
            messages.say(Message("${run.action.doing} ${previews(run.total)}", "${run.done} of ${run.total} done", DotLook.Working, stays = true))
        } else if (messages.current?.stays == true) {
            messages.hide()
        }
    }
    LaunchedEffect(home.message, open) {
        val text = home.message ?: return@LaunchedEffect
        if (open) return@LaunchedEffect
        messages.say(Message(text))
        shell.session?.home?.messageShown()
    }
    val state = page?.state ?: return
    LaunchedEffect(state.message) {
        val text = state.message ?: return@LaunchedEffect
        messages.say(Message(text, look = state.deployment?.let { DotLook.of(it, Instant.now()) }))
        page.model.messageShown()
    }
}

/** Dims the pages while a panel is open. Tapping it closes the panel. */
@Composable
private fun BoxScope.Scrim(shell: ShellState, shown: Boolean) {
    val colors = DeployerTheme.colors
    LaunchedEffect(shown) { shell.dim.to(0, if (shown) 1f else 0f, DimRate) }
    val visible by remember(shell) { derivedStateOf { shell.dim[0] > 0.001f } }
    if (!visible && !shown) return
    Box(
        Modifier
            .matchParentSize()
            .graphicsLayer { alpha = DIM * shell.dim[0].coerceIn(0f, 1f) }
            .background(colors.ground)
            .then(
                // While it fades, the page behind can be used already.
                if (shown) Modifier.pointerInput(shell) { detectTapGestures { if (shell.panel != null) shell.close() else shell.closeTab() } } else Modifier,
            ),
    )
}

/** Back closes what is in front. The gesture can hold it on the way, and let it go again. */
@Composable
private fun BackGestures(shell: ShellState, home: DeploymentsState) {
    val lean = with(LocalDensity.current) { Lean.toPx() }
    val pager = shell.session?.pager
    val tab = shell.tab
    val closable = tab == Tab.Servers || tab is Tab.Connect && !tab.first
    PredictiveBackHandler(shell.panel != null || closable || pager?.open == true || home.selecting) { events ->
        val surface = if (shell.panel != null) shell.dock else if (closable) shell.top else null
        val page = pager?.takeIf { surface == null && it.open }
        var pulled = 0f
        var grabbed = false
        try {
            events.collect { event ->
                if (surface != null) {
                    surface.pull(event.progress * lean - pulled, GIVE)
                    pulled = event.progress * lean
                } else if (page != null) {
                    if (!grabbed) {
                        page.grab()
                        page.morph.origin = shell.target()
                        grabbed = true
                    }
                    page.morph.hold(1f - 0.8f * event.progress)
                }
            }
        } catch (e: CancellationException) {
            if (surface != null) shell.settle(surface)
            if (grabbed) page?.stay()
            throw e
        }
        when {
            shell.panel != null -> shell.close()
            closable -> shell.closeTab()
            page != null -> shell.back()
            else -> shell.session?.home?.clearSelection()
        }
    }
}

@Composable
private fun TabContent(
    tab: Tab,
    shell: ShellState,
    container: AppContainer,
    connections: List<Connection>,
    session: Session?,
    home: DeploymentsState,
    space: Space,
    notifications: Boolean,
    onEnableNotifications: () -> Unit,
) {
    val store = container.connections
    when (tab) {
        Tab.Chip -> rememberLast(session?.connection?.name)?.let { ServerTab(it, shell::servers) }
        Tab.Servers -> Box(Modifier.semantics { paneTitle = "Servers" }) {
            ServersPanel(
                connections, session?.connection?.id, home.status, BuildConfig.VERSION_NAME, notifications,
                onNotifications = { on -> if (on) onEnableNotifications() else container.settings.setNotifications(false) },
                onSelect = {
                    store.activate(it.id)
                    shell.closeTab()
                },
                onAdd = { shell.connect(first = false) },
                onRemove = { connection ->
                    shell.closeTab()
                    shell.open(
                        Dock.Ask(
                            removeQuestion(connection, home.status) {
                                store.remove(connection.id)
                                container.checker.forget(connection.id)
                                container.serversChanged()
                            },
                        ),
                    )
                },
            )
        }
        is Tab.Connect -> {
            val serial = remember { shell.serial }
            val model = shell.scopes.remember(ShellState.CONNECT, serial.toString()) {
                ConnectViewModel(store, container::api, container.allowPlainHttp)
            }
            val request = shell.pairing
            LaunchedEffect(request) {
                val r = request ?: return@LaunchedEffect
                shell.pairing = null
                model.usePairing(r.pairing, r.connect)
            }
            val context = LocalContext.current
            val hasCamera = remember { context.packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY) }
            Box(Modifier.semantics { paneTitle = "Connect to a server" }) {
                ConnectPanel(
                    model, model.state.collectAsStateWithLifecycle().value,
                    first = tab.first,
                    hasCamera = hasCamera,
                    allowPlainHttp = container.allowPlainHttp,
                    top = space.top,
                    onConnected = {
                        container.serversChanged()
                        shell.closeTab()
                    },
                )
            }
        }
    }
}

@Composable
private fun DockContent(
    dock: Dock,
    shell: ShellState,
    container: AppContainer,
    session: Session,
    home: DeploymentsState,
    page: Page?,
    times: TimeFormat,
    space: Space,
    onHold: (Duration?) -> Unit,
    corner: () -> Offset,
) {
    val api = remember(session) { container.api(session.connection) }
    val limit = (page?.state?.status ?: home.status)?.deployments?.maxTtlSeconds?.seconds
    when (dock) {
        Dock.None -> Unit
        Dock.Home -> Box(
            Modifier
                .fillMaxHeight()
                .clickable(role = Role.Button) { shell.open(Dock.New) }
                // The knob has its place at the end.
                .padding(start = 20.dp, end = 80.dp),
            contentAlignment = Alignment.CenterStart,
        ) { Text("Deploy a branch", style = DeployerType.action, color = DeployerTheme.colors.onButton, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        Dock.Tools -> rememberLast(page)?.let { Tools(it, shell) }
        Dock.Choose -> ChosenTools(home, session.home::selectAll) { action ->
            val targets = home.targets(action)
            when (action) {
                BulkAction.Start -> session.home.runBulk(action)
                BulkAction.Extend -> shell.open(Dock.Extend(targets, several = true))
                else -> shell.open(Dock.Ask(bulkQuestion(action, targets) { session.home.runBulk(action) }))
            }
        }
        is Dock.Ask -> Box(Modifier.semantics { paneTitle = dock.question.title }) {
            Ask(
                dock.question,
                onConfirm = {
                    shell.close()
                    dock.question.onConfirm()
                },
                onCancel = shell::close,
            )
        }
        is Dock.Extend -> Box(Modifier.semantics { paneTitle = "Extend" }) {
            if (limit == null) return@Box
            if (dock.several) {
                BulkExtendPanel(
                    dock.deployments, limit,
                    onExtend = { by ->
                        shell.close()
                        session.home.runBulk(BulkAction.Extend, by)
                    },
                    onClose = shell::close,
                )
            } else {
                val deployment = dock.deployments.single()
                ExtendPanel(
                    deployment, limit, times, onHold,
                    extend = { seconds -> page?.model?.extend(seconds) ?: session.home.extend(deployment, seconds) },
                    onExtended = { updated ->
                        shell.close()
                        val until = updated.expiresAt?.let { "ends " + times.at(it, Instant.now()) } ?: "will run for ${durationLabel(updated.ttl())}"
                        shell.messages.say(Message("${updated.name} $until", look = DotLook.of(updated, Instant.now())))
                    },
                    onClose = shell::close,
                )
            }
        }
        Dock.New -> {
            val serial = remember { shell.serial }
            val model = shell.scopes.remember(ShellState.PANEL, "${session.connection.id}:$serial") {
                NewDeploymentViewModel(api) { operations -> container.followUp(session.connection.id, operations) }
            }
            Box(Modifier.semantics { paneTitle = "New preview" }) {
                NewDeploymentPanel(
                    model, model.state.collectAsStateWithLifecycle().value,
                    bottom = space.bottom,
                    onOpened = { deployment, at -> shell.showFromPanel(deployment, at - corner()) },
                    onFinished = { message ->
                        shell.close()
                        session.home.refresh()
                        session.list.requestScrollToItem(0)
                        shell.messages.say(Message(message, look = DotLook.Working))
                    },
                )
            }
        }
        is Dock.Logs -> {
            val serial = remember { shell.serial }
            val name = rememberLast(page)?.name ?: return
            val model = shell.scopes.remember(ShellState.PANEL, "${session.connection.id}:$serial") { LogsViewModel(api, name, dock.build) }
            WhileVisible(model, shell.panel == dock) { model.poll() }
            Box(Modifier.semantics { paneTitle = "Logs" }) {
                LogsPanel(model, model.state.collectAsStateWithLifecycle().value, name, bottom = space.bottom)
            }
        }
    }
}

/** What can be done to the open preview. With a token that may only look, its logs. */
@Composable
private fun Tools(page: Page, shell: ShellState) {
    val state = page.state
    val d = state.deployment
    val idle = d != null && state.pending == null && !state.destroyed
    Row(
        Modifier
            .fillMaxSize()
            .padding(start = 6.dp, end = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (state.canWrite && d != null && !d.uploaded) Tool("Update", DeployerIcons.Update, idle && d.canUpdate, { shell.open(Dock.Ask(updateQuestion(d, page.model::update))) })
        Tool("Logs", DeployerIcons.Terminal, d != null, { shell.open(Dock.Logs(build = d?.state?.inProgress == true || d?.image.isNullOrEmpty())) })
        if (state.canWrite && d != null) {
            if (d.state == State.Running || d.state.inProgress) {
                Tool("Stop", DeployerIcons.Stop, idle && d.canStop, { shell.open(Dock.Ask(stopQuestion(d, page.model::stop))) })
            } else {
                Tool("Start", DeployerIcons.Play, idle && d.canStart, page.model::start)
            }
            Tool("Destroy", DeployerIcons.Trash, idle && d.state != State.Destroyed, { shell.open(Dock.Ask(destroyQuestion(d, page.model::destroy))) })
        }
    }
}

private fun updateQuestion(d: Deployment, onConfirm: () -> Unit) = Question(
    "Update ${d.name}?",
    "It is rebuilt from the latest commit of ${d.ref}. Visitors see a progress page while the new version starts. " +
        "If it fails, the current version comes back.",
    "Update",
    DeployerIcons.Update,
    onConfirm = onConfirm,
)

private fun stopQuestion(d: Deployment, onConfirm: () -> Unit) =
    Question("Stop ${d.name}?", "Visitors see an offline page until you start it again.", "Stop", DeployerIcons.Stop, onConfirm = onConfirm)

private fun destroyQuestion(d: Deployment, onConfirm: () -> Unit) = Question(
    "Destroy ${d.name}?",
    "${d.hostname} and everything in it will be removed. This can't be undone.",
    "Destroy",
    DeployerIcons.Trash,
    danger = true,
    onConfirm = onConfirm,
)
