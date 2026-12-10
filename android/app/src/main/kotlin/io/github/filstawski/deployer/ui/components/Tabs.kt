package io.github.filstawski.deployer.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType

/**
 * Choices in a row, of which one is marked. The mark slides to the choice, and
 * the row scrolls when it doesn't fit. What [shows] excludes makes room.
 */
@Composable
fun <T : Any> Tabs(
    options: List<T>,
    selected: T?,
    onSelect: (T) -> Unit,
    label: (T) -> String,
    modifier: Modifier = Modifier,
    shows: (T) -> Boolean = { true },
    count: (T) -> Int? = { null },
    enabled: Boolean = true,
    padding: PaddingValues = PaddingValues(start = 8.dp, end = 20.dp),
) {
    val colors = DeployerTheme.colors
    val places = remember { mutableStateMapOf<T, Pair<Float, Float>>() }
    val mark = remember { Springs(0f, 0f, 0f, near = 0.05f) }
    val scroll = rememberScrollState()
    val path = remember { Path() }
    val place = selected?.let { places[it] }
    LaunchedEffect(place) {
        if (place == null) return@LaunchedEffect mark.to(2, 0f, Rates.Quick)
        // The first choice is simply marked; from then on the mark moves.
        if (mark[2] < 1f) {
            mark.snapAll(place.first, place.second, 100f)
        } else {
            mark.toAll(floatArrayOf(place.first, place.second, 100f)) { Rates.Quick }
        }
    }
    LaunchedEffect(selected) {
        val (x, width) = places[selected ?: return@LaunchedEffect] ?: return@LaunchedEffect
        val over = x + width + 40 - scroll.value - scroll.viewportSize
        val under = x - 40 - scroll.value
        if (over > 0) scroll.animateScrollTo((scroll.value + over).toInt()) else if (under < 0) scroll.animateScrollTo((scroll.value + under).toInt().coerceAtLeast(0))
    }
    Box(modifier.horizontalScroll(scroll)) {
        Row(
            Modifier
                .padding(padding)
                .selectableGroup()
                .drawBehind {
                    val width = mark[1]
                    if (mark[2] < 1f || width <= 0f) return@drawBehind
                    val inset = (size.height - 36.dp.toPx()) / 2
                    val round = CornerRadius(18.dp.toPx())
                    val flat = CornerRadius(4.dp.toPx())
                    path.rewind()
                    path.addRoundRect(RoundRect(Rect(mark[0], inset, mark[0] + width, size.height - inset), flat, round, round, flat))
                    drawPath(path, colors.tint, alpha = (mark[2] / 100).coerceIn(0f, 1f))
                },
        ) {
            options.forEach { option ->
                key(option) {
                    AnimatedVisibility(
                        shows(option),
                        modifier = Modifier.onPlaced { places[option] = it.positionInParent().x to it.size.width.toFloat() },
                        enter = fadeIn(tween(200, 80)) + expandHorizontally(tween(260)),
                        exit = fadeOut(tween(120)) + shrinkHorizontally(tween(260)),
                    ) {
                        val on = option == selected
                        val ink by animateColorAsState(if (on) colors.ink else colors.muted, tween(200), label = "tab")
                        Row(
                            Modifier
                                .heightIn(min = 48.dp)
                                .selectable(on, enabled, Role.Tab) { onSelect(option) }
                                .padding(horizontal = 14.dp),
                            horizontalArrangement = Arrangement.spacedBy(5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(label(option), style = DeployerType.small, fontWeight = FontWeight.SemiBold, color = ink, maxLines = 1)
                            count(option)?.let { Text("$it", style = DeployerType.small, color = ink.copy(alpha = 0.7f)) }
                        }
                    }
                }
            }
        }
    }
}
