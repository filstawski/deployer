package io.github.filstawski.deployer.ui.motion

import androidx.compose.foundation.IndicationNodeFactory
import androidx.compose.foundation.interaction.FocusInteraction
import androidx.compose.foundation.interaction.InteractionSource
import androidx.compose.foundation.interaction.PressInteraction
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.ContentDrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.node.DelegatableNode
import androidx.compose.ui.node.DrawModifierNode
import androidx.compose.ui.node.invalidateDraw
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

/**
 * What tapping looks like everywhere in the app: the content gives way under
 * the finger and springs back. Keyboards and switches get a ring in [focus].
 */
data class PressIndication(private val focus: Color) : IndicationNodeFactory {
    override fun create(interactionSource: InteractionSource): DelegatableNode = PressNode(interactionSource, focus)
}

private class PressNode(private val source: InteractionSource, private val focus: Color) : Modifier.Node(), DrawModifierNode {
    private val depth = Springs(0f)
    private var focused = false
    private var movement: Job? = null

    override fun onAttach() {
        coroutineScope.launch {
            source.interactions.collect { interaction ->
                when (interaction) {
                    is PressInteraction.Press -> move(1f, Rates.Quick)
                    is PressInteraction.Release, is PressInteraction.Cancel -> move(0f, Rates.Lift)
                    is FocusInteraction.Focus -> ring(true)
                    is FocusInteraction.Unfocus -> ring(false)
                }
            }
        }
    }

    private fun move(to: Float, rate: Rate) {
        movement?.cancel()
        movement = coroutineScope.launch { depth.to(0, to, rate) }
    }

    private fun ring(on: Boolean) {
        focused = on
        invalidateDraw()
    }

    override fun ContentDrawScope.draw() {
        // A wide row shrinks by as many pixels as a small button, not by the same share, and stays attached to the left edge.
        val give = minOf(0.04f, 5.dp.toPx() / maxOf(size.width, 1f))
        val pivot = if (size.width > size.height * 3) Offset(0f, center.y) else center
        scale(1f - give * depth[0], pivot) { this@draw.drawContent() }
        if (focused) {
            val width = 3.dp.toPx()
            drawRoundRect(
                focus,
                topLeft = Offset(width / 2, width / 2),
                size = Size(size.width - width, size.height - width),
                cornerRadius = CornerRadius(size.minDimension / 2),
                style = Stroke(width),
            )
        }
    }
}
