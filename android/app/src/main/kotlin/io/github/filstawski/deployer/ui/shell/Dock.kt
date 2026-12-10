package io.github.filstawski.deployer.ui.shell

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.saveable.Saver
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.ui.components.BigButton
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.unbroken
import io.github.filstawski.deployer.ui.deploy.LowScreen
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap

/** What the surface at the bottom holds. It is one surface, so each of these turns into the next. */
@Immutable
sealed interface Dock {
    /** Nothing: it waits beyond the edge. */
    data object None : Dock

    /** The button that deploys a branch. */
    data object Home : Dock

    /** What can be done to the open preview. */
    data object Tools : Dock

    /** What can be done to the chosen previews. */
    data object Choose : Dock

    data class Ask(val question: Question) : Dock

    data class Extend(val deployments: List<Deployment>, /** Chosen together, so each gets what it still may. */ val several: Boolean) : Dock

    data object New : Dock

    data class Logs(val build: Boolean) : Dock

    /** Opened over the page, until it is closed again. */
    val isPanel: Boolean get() = this is Ask || this is Extend || isTall

    /** Covers nearly all of the screen. */
    val isTall: Boolean get() = this is New || this is Logs
}

/** Keeps the panels somebody works in through a rotation. A question is simply asked again. */
val DockSaver = Saver<Dock?, String>(
    save = {
        when (it) {
            Dock.New -> "new"
            is Dock.Logs -> if (it.build) "build" else "logs"
            else -> ""
        }
    },
    restore = {
        when (it) {
            "new" -> Dock.New
            "logs" -> Dock.Logs(false)
            "build" -> Dock.Logs(true)
            else -> null
        }
    },
)

/** What the surface at the top left holds. */
@Immutable
sealed interface Tab {
    /** The server in use. */
    data object Chip : Tab

    data object Servers : Tab

    /** Adding a server; the [first] one can't be put off. */
    data class Connect(val first: Boolean) : Tab
}

val TabSaver = Saver<Tab, String>(
    save = {
        when (it) {
            is Tab.Connect -> if (it.first) "first" else "connect"
            else -> ""
        }
    },
    restore = {
        when (it) {
            "first" -> Tab.Connect(true)
            "connect" -> Tab.Connect(false)
            else -> Tab.Chip
        }
    },
)

/** The screen, with the heights of the bars Android draws over it. */
@Immutable
data class Space(val width: Dp, val height: Dp, val top: Dp, val bottom: Dp) {
    /** Panels don't grow with a tablet; their lines would get too long. */
    val panel: Dp get() = minOf(width - EdgeGap, 560.dp)

    /** On a low screen they use its width instead, for two columns. */
    val tall: Dp get() = minOf(width, if (height < LowScreen) 840.dp else 640.dp)
}

private val PanelRound = 44.dp

fun Dock.spec(space: Space, canWrite: Boolean, hidden: Boolean): EdgeSpec {
    val offset = space.bottom + 2.dp
    return when (this) {
        Dock.None -> EdgeSpec(222.dp, 64.dp, offset, 32.dp, hidden = true, knobTurn = 0f, fill = 1f)
        Dock.Home -> EdgeSpec(null, 64.dp, offset, 32.dp, hidden = hidden, knobTurn = 0f, fill = 1f)
        // A token that may only look has one tool: the logs.
        Dock.Tools -> EdgeSpec(if (canWrite) space.panel else 108.dp, 76.dp, offset, 38.dp, hidden = hidden, knob = 0f)
        Dock.Choose -> EdgeSpec(space.panel, null, offset, 40.dp, hidden = hidden, knobX = 37.dp, knobY = 37.dp, knob = 0.95f)
        is Dock.Ask, is Dock.Extend ->
            EdgeSpec(space.panel, null, offset, PanelRound, hidden = hidden, large = true, most = space.height - space.top - offset - 8.dp)
        Dock.New, is Dock.Logs ->
            EdgeSpec(space.tall, space.height - space.top - 4.dp, 0.dp, PanelRound, roundBottom = 0.dp, hidden = hidden, large = true)
    }
}

fun Tab.spec(space: Space, hidden: Boolean): EdgeSpec = when (this) {
    Tab.Chip -> EdgeSpec(null, 48.dp, space.top + 6.dp, 24.dp, hidden = hidden, knob = 0f)
    Tab.Servers ->
        EdgeSpec(space.panel, null, space.top + 6.dp, PanelRound, large = true, most = space.height - space.top - space.bottom - 20.dp)
    is Tab.Connect ->
        EdgeSpec(space.width, space.height, 0.dp, 0.dp, knobX = 44.dp, knobY = space.top + 30.dp, knob = if (first) 0f else 1f, large = true)
}

/** Something to confirm before it happens. */
@Immutable
data class Question(
    val title: String,
    val text: String,
    val verb: String,
    val icon: ImageVector,
    /** It can't be undone. */
    val danger: Boolean = false,
    val onConfirm: () -> Unit,
)

@Composable
fun Ask(question: Question, onConfirm: () -> Unit, onCancel: () -> Unit) {
    val colors = DeployerTheme.colors
    Column(Modifier.padding(top = 26.dp, bottom = 14.dp)) {
        Text(
            unbroken(question.title),
            style = DeployerType.panel,
            color = colors.ink,
            modifier = Modifier
                .padding(start = 20.dp, end = 80.dp)
                .semantics { heading() },
        )
        Text(question.text, style = DeployerType.body, color = colors.muted, modifier = Modifier.padding(start = 20.dp, end = 28.dp, top = 12.dp))
        Row(
            Modifier.padding(top = 20.dp, end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            BigButton(question.verb, question.icon, onConfirm, Modifier.weight(1f), danger = question.danger)
            TextAction("Cancel", onCancel, color = colors.ink)
        }
    }
}
