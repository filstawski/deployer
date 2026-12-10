package io.github.filstawski.deployer.ui.deployments

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.tween
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import io.github.filstawski.deployer.api.Deployment
import io.github.filstawski.deployer.ui.brand.DotMotion
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

/** A card that outlives being scrolled out of sight: its dot keeps turning where it was, and it isn't new twice. */
@Stable
class Slot(deployment: Deployment, isNew: Boolean) {
    val id = deployment.id
    var deployment by mutableStateOf(deployment)

    /** 1 in its place, 0 before it came in from the edge. */
    val arrived = Animatable(if (isNew) 0f else 1f)

    /** 1 when it has left over the edge. */
    val gone = Animatable(0f)
    internal var leaving = false
    internal var movement: Job? = null

    /** Shared with the emblem the card turns into. */
    var dot by mutableStateOf<DotMotion?>(null)

    /** Where the card shows its name and its dot, from its own top left corner, in pixels. */
    var namePlace = Offset.Zero
    var nameWidth = 0f
    var dotPlace = Offset.Zero
}

/**
 * The cards on screen. New ones slide in from the edge one after the other, and
 * destroyed ones leave the same way. What a filter only hides simply fades.
 */
@Stable
class Shelf(private val scope: CoroutineScope) {
    val slots = mutableStateListOf<Slot>()

    operator fun get(id: String): Slot? = slots.firstOrNull { it.id == id }

    /** Shows [visible], which is [all] of them or a filtered part. */
    fun show(visible: List<Deployment>, all: List<Deployment>) {
        val known = slots.associateBy { it.id }
        val ids = visible.map { it.id }.toSet()
        val existing = all.map { it.id }.toSet()
        var fresh = 0
        val next = visible.mapTo(mutableListOf()) { d ->
            known[d.id]?.also { slot ->
                slot.deployment = d
                if (slot.leaving) comeBack(slot)
            } ?: Slot(d, isNew = true).also { arrive(it, fresh++) }
        }
        // A destroyed one keeps its place among the others until it is gone.
        slots.forEachIndexed { index, slot ->
            if (slot.id in ids || slot.id in existing) return@forEachIndexed
            val before = slots.subList(0, index).lastOrNull { it in next }
            next.add(if (before == null) 0 else next.indexOf(before) + 1, slot)
            if (!slot.leaving) leave(slot)
        }
        if (next != slots.toList()) {
            slots.clear()
            slots.addAll(next)
        }
    }

    private fun arrive(slot: Slot, order: Int) {
        slot.movement = scope.launch { slot.arrived.animateTo(1f, tween(380, delayMillis = 60 + 45 * minOf(order, 7), easing = Glide)) }
    }

    private fun comeBack(slot: Slot) {
        slot.leaving = false
        slot.movement?.cancel()
        slot.movement = scope.launch { slot.gone.animateTo(0f, tween(300, easing = Glide)) }
    }

    private fun leave(slot: Slot) {
        slot.leaving = true
        slot.movement?.cancel()
        slot.movement = scope.launch {
            slot.gone.animateTo(1f, tween(300, easing = Away))
            slots.remove(slot)
        }
    }

    private companion object {
        val Glide = CubicBezierEasing(0.2f, 0.8f, 0.2f, 1f)
        val Away = CubicBezierEasing(0.5f, 0f, 0.9f, 0.5f)
    }
}
