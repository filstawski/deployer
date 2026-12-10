package io.github.filstawski.deployer.ui.deployments

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import io.github.filstawski.deployer.ui.brand.BranchLook
import io.github.filstawski.deployer.ui.brand.BranchMotion
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotMotion
import io.github.filstawski.deployer.ui.brand.rememberDot
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import kotlin.math.exp
import kotlin.math.ln
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Pulling the list down refreshes it, and the logo shows how: its branch grows
 * under the finger, commits run along it while the server answers, and it
 * closes the dot when the list is fresh.
 */
@Stable
class PullToRefresh(private val density: Density, private val onRefresh: () -> Unit) : NestedScrollConnection {
    private val place = Springs(0f, near = 0.05f)
    private var pulled = 0f

    /** A finger holds the list. */
    var held by mutableStateOf(false)
        private set

    /** Set from letting go until the list is fresh and goes back to its place. */
    var running by mutableStateOf(false)
        internal set
    var enabled by mutableStateOf(true)

    /** How far the list is pulled down, in pixels. */
    val distance: Float get() = place[0]

    private val most = with(density) { 110.dp.toPx() }
    private val ease = with(density) { 130.dp.toPx() }
    private val enough = with(density) { 60.dp.toPx() }
    private val waiting = with(density) { 58.dp.toPx() }

    /** How much of the branch the pull has drawn. */
    val drawn: Float get() = (distance / (enough * 1.1f)).coerceIn(0f, 1f)

    override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
        if (!held || available.y >= 0f) return Offset.Zero
        // Moving back up first takes the pull back, then scrolls.
        val before = pulled
        pulled = (pulled + available.y).coerceAtLeast(0f)
        follow()
        return Offset(0f, pulled - before)
    }

    override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset {
        if (source != NestedScrollSource.UserInput || available.y <= 0f || running || !enabled) return Offset.Zero
        if (!held) {
            held = true
            // It may still be on its way back: the finger takes it up where it is.
            pulled = -ease * ln(1 - (distance / most).coerceIn(0f, 0.99f))
        }
        pulled += available.y
        follow()
        return available.copy(x = 0f)
    }

    private fun follow() = place.snap(0, most * (1 - exp(-pulled / ease)))

    override suspend fun onPreFling(available: Velocity): Velocity {
        if (!held) return Velocity.Zero
        held = false
        pulled = 0f
        if (distance > enough) {
            running = true
            onRefresh()
            place.to(0, waiting, Rates.Panel)
        } else {
            place.to(0, 0f, Rates.Panel)
        }
        return available
    }

    internal suspend fun rest() = place.to(0, 0f, Rates.Panel)
}

/** The logo's dot and branch while the list loads, is pulled, and is refreshed. */
@Composable
fun rememberLogo(pull: PullToRefresh, loading: Boolean, refreshing: Boolean): Pair<DotMotion, BranchMotion> {
    var fresh by remember { mutableStateOf(false) }
    val working = loading || pull.running && !fresh
    val dot = rememberDot(if (working) DotLook.Working else DotLook.full())
    val branch = remember { BranchMotion() }
    val scope = rememberCoroutineScope()
    val look = when {
        pull.held -> null
        working -> BranchLook.Building
        pull.running -> BranchLook(source = 1f, line = 0.94f)
        else -> BranchLook.Empty
    }
    LaunchedEffect(look) { look?.let { branch.moveTo(it) } }
    LaunchedEffect(pull.running, refreshing) {
        if (!pull.running || refreshing) return@LaunchedEffect
        // A refresh that takes no time still has to be seen, or it looks as if nothing happened.
        delay(700)
        fresh = true
        delay(620)
        // Not in this effect, which ends as soon as [PullToRefresh.running] changes.
        scope.launch { pull.rest() }
        pull.running = false
        fresh = false
    }
    return dot to branch
}
