package io.github.filstawski.deployer.ui

import android.text.format.DateFormat
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.filstawski.deployer.AppContainer
import io.github.filstawski.deployer.model.TimeFormat
import io.github.filstawski.deployer.model.phoneTimes
import io.github.filstawski.deployer.ui.shell.Scopes
import io.github.filstawski.deployer.ui.shell.Shell
import io.github.filstawski.deployer.ui.shell.rememberShellState

@Composable
fun DeployerApp(container: AppContainer) {
    val store = container.connections
    val connections by store.connections.collectAsStateWithLifecycle()
    val activeId by store.activeId.collectAsStateWithLifecycle()
    val active = connections.firstOrNull { it.id == activeId }
    val scopes = viewModel { Scopes() }
    val shell = rememberShellState(container, scopes, active)

    // Without a server there is nothing else to show.
    LaunchedEffect(active == null) { if (active == null) shell.connect(first = true) }

    // A deployer://pair link opened from elsewhere goes to the connect screen.
    val pairing by container.pairings.collectAsStateWithLifecycle()
    LaunchedEffect(pairing) {
        val request = pairing ?: return@LaunchedEffect
        container.pairings.value = null
        shell.pair(request)
    }

    // A preview from a notification or the widget, on whichever server it is.
    val open by container.opens.collectAsStateWithLifecycle()
    LaunchedEffect(open, active?.id) {
        val request = open ?: return@LaunchedEffect
        if (request.serverId != null && request.serverId != active?.id) {
            // From a server since removed from the phone: there is nothing to open.
            if (connections.none { it.id == request.serverId }) container.opens.value = null else store.activate(request.serverId)
            return@LaunchedEffect
        }
        container.opens.value = null
        shell.show(request.deployment)
    }

    Shell(shell, container, connections, active, rememberTimeFormat())
}

@Composable
private fun rememberTimeFormat(): TimeFormat {
    val context = LocalContext.current
    return remember(DateFormat.is24HourFormat(context)) { phoneTimes(context) }
}
