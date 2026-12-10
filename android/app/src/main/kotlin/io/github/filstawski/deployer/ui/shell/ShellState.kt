package io.github.filstawski.deployer.ui.shell

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.filstawski.deployer.AppContainer
import io.github.filstawski.deployer.PairingRequest
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.data.Connection
import io.github.filstawski.deployer.model.StateFilter
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotMotion
import io.github.filstawski.deployer.ui.brand.DotTone
import io.github.filstawski.deployer.ui.components.Message
import io.github.filstawski.deployer.ui.components.Messages
import io.github.filstawski.deployer.ui.deployments.CardRound
import io.github.filstawski.deployer.ui.deployments.DeploymentsViewModel
import io.github.filstawski.deployer.ui.deployments.Shelf
import io.github.filstawski.deployer.ui.deployments.originOf
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.Palette
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** One server's list, and the preview that is open on it. */
@Stable
class Session(
    val connection: Connection,
    val home: DeploymentsViewModel,
    val list: LazyListState,
    val shelf: Shelf,
    val pager: Pager,
)

/** Where everything in the app is: the pages, the panels in front of them, and the ways between. */
@Stable
class ShellState(private val scope: CoroutineScope, val scopes: Scopes, private val density: Density, panel: Dock?, tab: Tab, serial: Int) {
    val dock = EdgeState()
    val top = EdgeState()
    val messages = Messages()

    /** How much of the page the scrim covers, from 0 to 1. */
    val dim = Springs(if (panel != null) 1f else 0f)

    var session by mutableStateOf<Session?>(null)
    var colors: Palette? = null

    /** The screen's size in pixels, and where Android's bars end. */
    var size = IntSize.Zero
    var space = Space(0.dp, 0.dp, 0.dp, 0.dp)
    var landing = Landing(0f, 1f)

    /** The panel at the bottom, or null while only buttons are there. */
    var panel by mutableStateOf(panel)
        private set
    var tab by mutableStateOf(tab)
        private set

    /** Counts panels, so that each opens with a view model of its own. */
    var serial by mutableIntStateOf(serial)
        private set

    /** A pairing from a link, for the connect screen to fill in. */
    var pairing by mutableStateOf<PairingRequest?>(null)

    /** The dot a panel's button left behind, for the preview that comes out of it. */
    var dot: DotMotion? = null
        private set

    fun open(panel: Dock) {
        serial++
        messages.hide()
        this.panel = panel
    }

    fun close() {
        panel = null
    }

    fun servers() {
        panel = null
        messages.hide()
        tab = Tab.Servers
    }

    fun connect(first: Boolean) {
        if (tab is Tab.Connect) return
        serial++
        panel = null
        messages.hide()
        tab = Tab.Connect(first)
    }

    /** Back to the server's name. An attempt to connect that is still running ends. */
    fun closeTab() {
        if (tab is Tab.Connect) scopes.close(CONNECT)
        tab = Tab.Chip
    }

    fun pair(request: PairingRequest) {
        connect(first = session == null)
        pairing = request
    }

    /** Opens a preview from its card. */
    fun open(deployment: Deployment) {
        val session = session ?: return
        if (session.pager.open) return
        show(session, deployment.name, deployment)
    }

    /** Opens the preview called [name], from wherever the app is. */
    fun show(name: String) {
        val session = session ?: return
        panel = null
        if (tab is Tab.Servers) tab = Tab.Chip
        if (session.pager.open && session.pager.name == name) return
        val known = session.home.state.value.deployments.firstOrNull { it.name == name }
        scope.launch {
            back()?.join()
            show(session, name, known)
        }
    }

    private fun show(session: Session, name: String, known: Deployment?) {
        messages.hide()
        dot = null
        session.pager.open(name, known, known?.let { card(session, it) } ?: edge())
    }

    /** The New panel turns into the preview it started: [at] is where its button's dot is. */
    fun showFromPanel(deployment: Deployment, at: Offset) {
        val session = session ?: return
        val colors = colors ?: return
        val bottom = size.height - dock.offset
        val from = Origin(
            rect = Rect(0f, bottom - dock.height, dock.width, bottom),
            top = dock.round,
            bottom = dock.roundBottom,
            dot = at,
            dotRadius = with(density) { 30.dp.toPx() },
            color = colors.panel,
        )
        dot = DotMotion(DotLook.full(DotTone.Button), colors.button)
        session.home.take(deployment)
        session.list.requestScrollToItem(0)
        session.shelf[deployment.id]?.dot = null
        session.pager.open(deployment.name, deployment, from, fromPanel = true)
        // The panel is the preview now, so the tools come in as something new.
        dock.startOver()
        dim.snap(0, 0f)
        panel = null
    }

    /** The open preview is gone: its dot leaves, the emblem goes back, and then its card leaves, too. */
    fun destroyed(deployment: Deployment) {
        val session = session ?: return
        session.home.take(deployment.copy(state = State.Destroyed))
        scope.launch {
            delay(320)
            val done = {
                session.home.remove(deployment.id)
                messages.say(Message("Destroyed ${deployment.name}"))
            }
            if (session.pager.open) back(done) else done()
        }
    }

    /** Lets a surface that was pulled by the back gesture return to its place. */
    fun settle(surface: EdgeState) {
        scope.launch { surface.settle() }
    }

    fun back(then: () -> Unit = {}) = session?.let { s -> s.pager.back({ target() }, then) }

    /** Where the open preview goes back to: its card, scrolled into sight, or beyond the edge when there is none. */
    suspend fun target(): Origin {
        val session = session ?: return edge()
        val name = session.pager.name
        val d = session.home.state.value.deployments.firstOrNull { it.name == name } ?: return edge()
        session.pager.morph.subject = d.id
        if (session.shelf[d.id] == null) {
            session.home.setFilter(StateFilter.All)
            repeat(3) { withFrameNanos { } }
        }
        card(session, d)?.takeIf { it.rect.top > visibleFrom && it.rect.bottom < visibleTo }?.let { return it }
        // The cards are the list's last items; what comes before them varies.
        val index = session.shelf.slots.indexOfFirst { it.id == d.id }
        if (index < 0) return edge()
        session.list.scrollToItem(session.list.layoutInfo.totalItemsCount - session.shelf.slots.size + index, -(size.height * 0.3f).toInt())
        return card(session, d) ?: edge()
    }

    private val visibleFrom get() = with(density) { (space.top + 60.dp).toPx() }
    private val visibleTo get() = size.height - with(density) { (space.bottom + 100.dp).toPx() }

    private fun card(session: Session, d: Deployment): Origin? =
        session.list.originOf(d.id, session.shelf, colors?.card ?: Color.Transparent, density)

    /** A card waiting beyond the edge, level with the emblem. */
    private fun edge(): Origin = with(density) {
        val height = 84.dp.toPx()
        val width = size.width * 0.9f
        val round = CardRound.toPx()
        val left = -width - 24.dp.toPx()
        val top = landing.top + (landing.side - height) / 2
        Origin(Rect(left, top, left + width, top + height), round, round, Offset(left + width - round, top + round), 17.dp.toPx(), colors?.card ?: Color.Transparent)
    }

    companion object {
        const val CONNECT = "connect"
        const val PREVIEW = "preview"
        const val PANEL = "panel"
    }
}

@Composable
fun rememberShellState(container: AppContainer, scopes: Scopes, active: Connection?): ShellState {
    val scope = rememberCoroutineScope()
    val density = LocalDensity.current
    val colors = DeployerTheme.colors
    val saver = remember(scopes) {
        listSaver<ShellState, Any>(
            save = { s -> with(DockSaver) { with(TabSaver) { listOf(save(s.panel) ?: "", save(s.tab) ?: "", s.serial) } } },
            restore = { (panel, tab, serial) ->
                ShellState(scope, scopes, density, DockSaver.restore(panel as String), TabSaver.restore(tab as String) ?: Tab.Chip, serial as Int)
            },
        )
    }
    val shell = rememberSaveable(saver = saver) {
        ShellState(scope, scopes, density, null, if (active == null) Tab.Connect(first = true) else Tab.Chip, 0)
    }
    val session = active?.let { rememberSession(container, it, scope) }
    SideEffect {
        shell.session = session
        shell.colors = colors
    }
    return shell
}

@Composable
private fun rememberSession(container: AppContainer, connection: Connection, scope: CoroutineScope): Session {
    val home = viewModel(key = "deployments:${connection.id}:${connection.token.hashCode()}") {
        DeploymentsViewModel(
            container.api(connection),
            onLoaded = { status, list -> container.showOnWidget(connection.name, status, list) },
            onSubmitted = { operations -> container.followUp(connection.id, operations) },
        )
    }
    val list = rememberSaveable(connection.id, saver = LazyListState.Saver) { LazyListState() }
    val pager = rememberSaveable(
        connection.id,
        saver = listSaver<Pager, Any>(
            save = { p -> listOf(p.name?.takeIf { _ -> p.open } ?: "", p.serial) },
            restore = { (name, serial) -> Pager(scope, (name as String).ifEmpty { null }, serial as Int) },
        ),
    ) { Pager(scope, null, 0) }
    return remember(connection, home, list, pager) { Session(connection, home, list, Shelf(scope), pager) }
}
