package io.github.filstawski.deployer.ui.deployments

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.model.Tone
import io.github.filstawski.deployer.model.expiresSoon
import io.github.filstawski.deployer.model.formatDuration
import io.github.filstawski.deployer.model.label
import io.github.filstawski.deployer.model.origin
import io.github.filstawski.deployer.model.timeLeft
import io.github.filstawski.deployer.model.tone
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotMotion
import io.github.filstawski.deployer.ui.brand.addD
import io.github.filstawski.deployer.ui.brand.drawDot
import io.github.filstawski.deployer.ui.brand.tone
import io.github.filstawski.deployer.ui.components.SmallButton
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.drawTick
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import java.time.Instant
import kotlin.math.hypot

/** The radius of a card's round end, and where its dot sits: at the center of that round. */
val CardRound = 42.dp
val CardDot: Dp = 38.dp

/** What a card shows besides its dot; also drawn while the card turns into the emblem. */
@Composable
fun CardTexts(
    deployment: Deployment,
    now: Instant,
    /** The action running on it, such as "Stopping". */
    busy: String?,
    canExtend: Boolean,
    onExtend: () -> Unit,
    modifier: Modifier = Modifier,
    /** The name is drawn elsewhere, because it is on its way to become the title. */
    nameless: Boolean = false,
    onName: (LayoutCoordinates, width: Int) -> Unit = { _, _ -> },
    dot: @Composable () -> Unit,
) {
    val colors = DeployerTheme.colors
    val tone = deployment.tone(now)
    Column(modifier) {
        Row(
            Modifier
                .fillMaxWidth()
                .heightIn(min = CardRound * 2)
                .padding(start = 20.dp, end = CardRound - CardDot / 2, top = 10.dp, bottom = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    deployment.name,
                    style = DeployerType.name,
                    color = colors.ink,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .onPlaced { onName(it, it.size.width) }
                        .graphicsLayer { alpha = if (nameless) 0f else 1f },
                )
                Text("${deployment.project} · ${deployment.origin}", style = DeployerType.small, color = colors.muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(2.dp)) {
                val time = cardTime(deployment, now)
                if (time.isNotEmpty()) {
                    SwapText(time, DeployerType.strong, color = if (tone == Tone.Time) colors.time else colors.ink, end = true, maxLines = 1)
                }
                SwapText(
                    busy?.lowercase() ?: deployment.state.label,
                    if (tone == Tone.Trouble) DeployerType.small.copy(fontWeight = DeployerType.strong.fontWeight) else DeployerType.small,
                    color = if (tone == Tone.Trouble) colors.trouble else colors.muted,
                    end = true,
                    maxLines = 1,
                )
            }
            dot()
        }
        val more = when {
            deployment.state == State.Failed && deployment.error != null -> More.Why
            deployment.expiresSoon(now) && canExtend && busy == null -> More.Extend
            else -> null
        }
        AnimatedVisibility(
            more != null,
            enter = fadeIn(tween(200, 100)) + expandVertically(spring(0.9f, 480f, IntSize(1, 1))),
            exit = fadeOut(tween(120)) + shrinkVertically(spring(0.9f, 480f, IntSize(1, 1))),
        ) {
            // Closer to the first lines than the row's height leaves it.
            AnimatedContent(more ?: More.Why, Modifier.tuck(12.dp), label = "more") { what ->
                when (what) {
                    More.Why -> Text(
                        deployment.error?.message.orEmpty(),
                        style = DeployerType.small,
                        color = colors.muted,
                        maxLines = 4,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(start = 20.dp, end = 62.dp, top = 4.dp, bottom = 18.dp),
                    )
                    More.Extend -> SmallButton("Extend", onExtend, Modifier.padding(start = 20.dp, bottom = 12.dp), DeployerIcons.Clock)
                }
            }
        }
    }
}

private enum class More { Why, Extend }

/** "1d 4h left", "3h ago", or nothing while there is no time to tell. */
private fun cardTime(d: Deployment, now: Instant): String {
    val left = d.timeLeft(now) ?: return ""
    return when {
        left.isNegative() -> formatDuration(left) + " ago"
        d.state == State.Running || d.state == State.Stopped -> formatDuration(left) + " left"
        else -> ""
    }
}

/** Moves the content up by [by], into the space above it. */
private fun Modifier.tuck(by: Dp) = layout { measurable, constraints ->
    val p = measurable.measure(constraints)
    val up = by.roundToPx()
    layout(p.width, (p.height - up).coerceAtLeast(0)) { p.place(0, -up) }
}

/**
 * A preview in the list: the logo's D, with the preview's dot in its round end.
 * Holding it starts choosing several; then the color floods it from the dot,
 * which turns into a check mark.
 */
@Composable
fun PreviewCard(
    slot: Slot,
    now: Instant,
    busy: String?,
    canWrite: Boolean,
    choosing: Boolean,
    chosen: Boolean,
    /** It is the emblem of the open preview right now. */
    away: Boolean,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)?,
    onExtend: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = DeployerTheme.colors
    val haptics = LocalHapticFeedback.current
    val deployment = slot.deployment
    val look = DotLook.of(deployment, now, busy != null)
    val tone = colors.tone(look.tone)
    val dot = remember(slot, slot.dot) { slot.dot ?: DotMotion(look, tone).also { slot.dot = it } }
    if (!away) dot.Follow(look)
    val choice = remember { Springs(if (choosing) 1f else 0f, if (chosen) 1f else 0f, if (chosen) 1f else 0f) }
    LaunchedEffect(choosing, chosen) {
        val on = if (chosen) 1f else 0f
        choice.toAll(floatArrayOf(if (choosing) 1f else 0f, on, on)) { if (it == 2) Rates.Flow else Rates.Panel }
    }
    val path = remember { Path() }
    val flood = remember { Path() }
    val card = remember { arrayOfNulls<LayoutCoordinates>(1) }
    Box(
        modifier
            .fillMaxWidth()
            .padding(end = EdgeGap)
            .onPlaced { card[0] = it }
            .graphicsLayer {
                val arrived = slot.arrived.value
                translationX = (arrived - 1f) * 110.dp.toPx() - slot.gone.value * (size.width * 1.05f)
                alpha = if (away) 0f else arrived.coerceIn(0f, 1f)
            }
            .drawBehind {
                path.rewind()
                path.addD(Rect(Offset.Zero, size), CardRound.toPx(), CardRound.toPx())
                drawPath(path, colors.card)
                val amount = choice[2]
                if (amount > 0.001f) {
                    flood.rewind()
                    flood.addOval(Rect(slot.dotPlace, hypot(size.width, size.height) * amount))
                    clipPath(path) { drawPath(flood, colors.pick) }
                }
            }
            .combinedClickable(
                onClick = onClick,
                onLongClick = onLongClick?.let {
                    {
                        haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                        it()
                    }
                },
                onLongClickLabel = if (chosen) "Deselect" else "Select",
            )
            .semantics { if (choosing) selected = chosen },
    ) {
        CardTexts(
            deployment, now, busy,
            canExtend = canWrite && !choosing,
            onExtend = onExtend,
            onName = { name, width ->
                card[0]?.let { slot.namePlace = it.localPositionOf(name) }
                slot.nameWidth = width.toFloat()
            },
        ) {
            Canvas(
                Modifier
                    .size(CardDot)
                    .onPlaced { dotAt ->
                        card[0]?.let { slot.dotPlace = it.localPositionOf(dotAt) + Offset(dotAt.size.width / 2f, dotAt.size.height / 2f) }
                    },
            ) {
                val unit = size.minDimension / 20f
                // The dot steps back for the ring to tick, and further for the check mark.
                drawDot(dot, center, unit, lerp(lerp(1f, 0.62f, choice[0]), 0.3f, choice[1].coerceIn(0f, 1f)))
                drawTick(center, unit, choice[0], choice[1], colors.muted, colors.button, colors.onButton)
            }
        }
    }
}
