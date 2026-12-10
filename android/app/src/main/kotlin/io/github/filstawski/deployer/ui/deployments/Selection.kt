package io.github.filstawski.deployer.ui.deployments

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.model.BulkAction
import io.github.filstawski.deployer.model.names
import io.github.filstawski.deployer.model.previews
import io.github.filstawski.deployer.ui.components.Notice
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.Tool
import io.github.filstawski.deployer.ui.shell.Question
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType

private val icons = mapOf(
    BulkAction.Start to DeployerIcons.Play,
    BulkAction.Stop to DeployerIcons.Stop,
    BulkAction.Update to DeployerIcons.Update,
    BulkAction.Extend to DeployerIcons.Clock,
    BulkAction.Destroy to DeployerIcons.Trash,
)

/** How many are chosen and what can be done to them, each action with how many of them it applies to. */
@Composable
fun ChosenTools(state: DeploymentsState, onSelectAll: () -> Unit, onAction: (BulkAction) -> Unit) {
    val colors = DeployerTheme.colors
    val idle = state.bulk?.finished != false
    Column {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = 62.dp)
                .padding(start = 20.dp, end = 76.dp, top = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            SwapText("${state.selected.size} chosen", DeployerType.action, color = colors.ink)
            TextAction("Choose all", onSelectAll, enabled = state.visible.any { it.id !in state.selected })
        }
        Row(Modifier.padding(start = 6.dp, end = 12.dp, bottom = 10.dp)) {
            BulkAction.entries.forEach { action ->
                val count = state.targets(action).size
                Tool(if (count > 0) "${action.verb} $count" else action.verb, icons.getValue(action), enabled = idle && count > 0, onClick = { onAction(action) })
            }
        }
    }
}

/** Asks before stopping, updating, or destroying several at once, naming them. */
fun bulkQuestion(action: BulkAction, targets: List<Deployment>, onConfirm: () -> Unit): Question {
    val list = names(targets.map { it.name })
    return Question(
        title = "${action.verb} ${previews(targets.size)}?",
        text = when (action) {
            BulkAction.Stop -> "$list. Visitors see an offline page until you start them again."
            BulkAction.Update -> "$list. Each is rebuilt from the latest commit of its branch and started, stopped ones too. " +
                "If a new version fails, a running one keeps its current version."
            BulkAction.Destroy -> "$list and everything in them will be removed. This can't be undone."
            else -> list
        },
        verb = "${action.verb} ${targets.size}",
        icon = icons.getValue(action),
        danger = action == BulkAction.Destroy,
        onConfirm = onConfirm,
    )
}

/** What failed once an action on several is done. */
@Composable
fun BulkFailures(run: BulkRun, onDismiss: () -> Unit, modifier: Modifier = Modifier) {
    Notice(
        "${run.action.done} ${run.total - run.failures.size} of ${run.total}",
        run.failures.joinToString("\n\n") { (name, error) -> listOfNotNull("$name: ${error.message}", error.hint).joinToString("\n") },
        modifier,
        trouble = true,
    ) { TextAction("Dismiss", onDismiss) }
}
