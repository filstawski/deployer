package io.github.filstawski.deployer.ui.servers

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.ServerStatus
import io.github.filstawski.deployer.data.Connection
import io.github.filstawski.deployer.model.serverIsNewer
import io.github.filstawski.deployer.ui.components.LineIcon
import io.github.filstawski.deployer.ui.components.Notice
import io.github.filstawski.deployer.ui.components.SmallButton
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.Tick
import io.github.filstawski.deployer.ui.components.ToggleRow
import io.github.filstawski.deployer.ui.shell.Question
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import io.github.filstawski.deployer.ui.theme.dShape

/** The server in use, as a tab at the top left. It opens into [ServersPanel]. */
@Composable
fun ServerTab(name: String, onClick: () -> Unit) {
    Row(
        Modifier
            .heightIn(min = 48.dp)
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { contentDescription = "Server $name. Switch servers" }
            .padding(start = 20.dp, end = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text(name, style = DeployerType.strong, color = DeployerTheme.colors.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
        LineIcon(DeployerIcons.ChevronDown, 18.dp)
    }
}

/** Switches between saved servers, and shows what this phone's token may do. */
@Composable
fun ServersPanel(
    connections: List<Connection>,
    activeId: String?,
    status: ServerStatus?,
    appVersion: String,
    notifications: Boolean,
    onNotifications: (Boolean) -> Unit,
    onSelect: (Connection) -> Unit,
    onAdd: () -> Unit,
    onRemove: (Connection) -> Unit,
) {
    val colors = DeployerTheme.colors
    val uri = LocalUriHandler.current
    Column(Modifier.padding(top = 26.dp, bottom = 12.dp)) {
        Text(
            "Servers",
            style = DeployerType.panel,
            color = colors.ink,
            modifier = Modifier
                .padding(start = 20.dp, end = 76.dp, bottom = 26.dp)
                .semantics { heading() },
        )
        connections.forEach { connection ->
            val active = connection.id == activeId
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(end = EdgeGap)
                    .heightIn(min = 68.dp)
                    .background(if (active) colors.panel2 else Color.Transparent, dShape(34.dp))
                    .selectable(active, role = Role.RadioButton) { onSelect(connection) }
                    .padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Column(Modifier.weight(1f)) {
                    Text(connection.name, style = DeployerType.strong, color = colors.ink)
                    Text(connection.url.removePrefix("https://"), style = DeployerType.mono, color = colors.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    if (active && status != null) {
                        val role = status.token.role?.let { " · $it" }.orEmpty()
                        Text("${status.token.name} (${status.token.id})$role · server ${status.version}", style = DeployerType.small, color = colors.muted)
                    }
                }
                Tick(active, many = false)
            }
        }
        if (status != null && serverIsNewer(appVersion, status.version)) {
            Notice(
                "A newer app is available",
                "This app is $appVersion; the server runs ${status.version}.",
                Modifier.padding(top = 8.dp),
                surface = colors.panel2,
            ) {
                SmallButton("Download the matching app", { uri.openUri("https://github.com/filstawski/deployer/releases/tag/${status.version}") }, Modifier.padding(start = 12.dp))
            }
        }
        ToggleRow("Notifications", "Ready, failed, updated, and about to end", notifications, onNotifications)
        Row(
            Modifier
                .fillMaxWidth()
                .padding(start = 8.dp, end = 22.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            TextAction("Add server", onAdd, icon = DeployerIcons.Plus)
            connections.firstOrNull { it.id == activeId }?.let { active -> TextAction("Remove", { onRemove(active) }, color = colors.muted) }
        }
    }
}

/** Asks before forgetting a server. Its token stays valid, so this says how to end that. */
fun removeQuestion(connection: Connection, status: ServerStatus?, onConfirm: () -> Unit) = Question(
    title = "Remove ${connection.name}?",
    text = "This phone forgets the server and its token. The token stays valid until an administrator runs " +
        "deployer token revoke" + status?.let { " ${it.token.id}" }.orEmpty() + ".",
    verb = "Remove",
    icon = DeployerIcons.Trash,
    danger = true,
    onConfirm = onConfirm,
)
