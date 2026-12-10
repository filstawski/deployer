package io.github.filstawski.deployer.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalAccessibilityManager
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.ui.brand.Dot
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import io.github.filstawski.deployer.ui.theme.dShape
import kotlinx.coroutines.delay

/** Something that happened, such as "Stopped 3 previews". */
@Immutable
data class Message(
    val text: String,
    val detail: String? = null,
    val look: DotLook? = null,
    /** Stays until something replaces or hides it, as for work in progress. */
    val stays: Boolean = false,
)

@Stable
class Messages {
    internal var current by mutableStateOf<Message?>(null)
        private set

    /** Counts what was said, so that saying the same thing twice shows it twice as long. */
    internal var count by mutableIntStateOf(0)
        private set

    /** A new message takes over the place of the one before it. */
    fun say(message: Message) {
        current = message
        count++
    }

    fun hide() {
        current = null
    }
}

/** Slides messages in from the left edge, where everything in the app is attached. Tapping one sends it back. */
@Composable
fun MessageHost(messages: Messages, modifier: Modifier = Modifier, onTap: (Message) -> Unit = {}) {
    val colors = DeployerTheme.colors
    val accessibility = LocalAccessibilityManager.current
    val place = remember { Animatable(0f) }
    var shown by remember { mutableStateOf<Message?>(null) }
    LaunchedEffect(messages.count, messages.current == null) {
        val message = messages.current
        if (message == null) {
            place.animateTo(0f, tween(280, easing = Leave))
            shown = null
            return@LaunchedEffect
        }
        shown = message
        place.animateTo(1f, tween(420, easing = Arrive))
        if (message.stays) return@LaunchedEffect
        delay(accessibility?.calculateRecommendedTimeoutMillis(2_900, containsText = true) ?: 2_900)
        messages.hide()
    }
    Box(modifier.semantics { liveRegion = LiveRegionMode.Polite }) {
        val message = shown ?: return@Box
        // Keeps the last dot while it makes room for a message without one.
        val look = remember { arrayOf(DotLook.None) }
        message.look?.let { look[0] = it }
        Row(
            Modifier
                .padding(end = EdgeGap)
                .graphicsLayer { translationX = (place.value - 1f) * (size.width + 24.dp.toPx()) }
                .shadow(10.dp, dShape(28.dp))
                .background(colors.panel, dShape(28.dp))
                .border(1.dp, colors.panelLine, dShape(28.dp))
                .clickable(onClickLabel = "Dismiss") {
                    messages.hide()
                    onTap(message)
                }
                .heightIn(min = 56.dp)
                .widthIn(max = 520.dp)
                .padding(start = 20.dp, end = 13.dp, top = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            AnimatedVisibility(
                message.look != null,
                enter = fadeIn() + expandHorizontally(),
                exit = fadeOut() + shrinkHorizontally(),
            ) { Dot(look[0], 30.dp) }
            Column(Modifier.padding(start = if (message.look != null) 14.dp else 0.dp, end = 9.dp)) {
                SwapText(message.text, DeployerType.strong, color = colors.ink)
                message.detail?.let { SwapText(it, DeployerType.small, color = colors.muted) }
            }
        }
    }
}

private val Arrive = CubicBezierEasing(0.2f, 0.8f, 0.2f, 1f)
private val Leave = CubicBezierEasing(0.5f, 0f, 0.9f, 0.5f)
