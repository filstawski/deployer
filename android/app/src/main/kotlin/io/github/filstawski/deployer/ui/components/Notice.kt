package io.github.filstawski.deployer.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.State
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.ApiException
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import io.github.filstawski.deployer.ui.theme.dShape
import java.time.Instant
import kotlinx.coroutines.delay

/** The current time, updated every [periodMillis], for countdowns. */
@Composable
fun rememberNow(periodMillis: Long = 15_000): State<Instant> = produceState(Instant.now()) {
    while (true) {
        delay(periodMillis)
        value = Instant.now()
    }
}

/** Something to read and perhaps to answer, attached to the left edge like everything else. */
@Composable
fun Notice(
    title: String,
    text: String?,
    modifier: Modifier = Modifier,
    /** A command or detail, in monospace. */
    hint: String? = null,
    /** Red titles are for what went wrong with a preview, not for a missing connection. */
    trouble: Boolean = false,
    surface: Color = DeployerTheme.colors.card,
    actions: (@Composable () -> Unit)? = null,
) {
    val colors = DeployerTheme.colors
    Column(
        modifier
            .fillMaxWidth()
            .padding(end = EdgeGap)
            .background(surface, dShape(32.dp))
            .padding(start = 20.dp, end = 28.dp, top = 18.dp, bottom = if (actions != null) 8.dp else 18.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(title, style = DeployerType.strong, color = if (trouble) colors.trouble else colors.ink)
        if (text != null) Text(text, style = DeployerType.body, color = colors.ink)
        if (hint != null) SelectionContainer { Text(hint, style = DeployerType.mono, color = colors.muted, modifier = Modifier.padding(top = 4.dp)) }
        if (actions != null) {
            Row(Modifier.offset(x = (-12).dp), verticalAlignment = Alignment.CenterVertically) { actions() }
        }
    }
}

/** What the server or the network reported, with the hint when there is one. */
@Composable
fun ErrorNotice(
    error: ApiException,
    title: String,
    modifier: Modifier = Modifier,
    trouble: Boolean = false,
    surface: Color = DeployerTheme.colors.card,
    action: String? = null,
    onAction: () -> Unit = {},
) = Notice(
    title = title,
    text = error.message,
    modifier = modifier,
    hint = error.hint,
    trouble = trouble,
    surface = surface,
    actions = action?.let { label -> { TextAction(label, onAction) } },
)
