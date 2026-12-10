package io.github.filstawski.deployer.ui.components

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.snapshots.Snapshot
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layoutId
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.constrainHeight
import androidx.compose.ui.unit.constrainWidth
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.filstawski.deployer.ui.motion.Rates
import io.github.filstawski.deployer.ui.motion.Springs
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private val Glide = CubicBezierEasing(0.2f, 0.8f, 0.2f, 1f)

/** Fades what is there out, and what replaces it in from just below. */
private fun <T> AnimatedContentTransitionScope<T>.replacing(rise: Int) =
    (fadeIn(tween(200, 50)) + slideInVertically(tween(320, 50, Glide)) { rise }) togetherWith fadeOut(tween(120)) using
        SizeTransform(clip = false) { _, _ -> tween(280, easing = Glide) }

/** A phrase that is replaced as a whole. A change of only its digits, as in a countdown, just shows. */
@Composable
fun SwapText(
    text: String,
    style: TextStyle,
    modifier: Modifier = Modifier,
    color: Color = Color.Unspecified,
    end: Boolean = false,
    maxLines: Int = Int.MAX_VALUE,
    /** Where there is no room for the text at this size, it gets smaller before it is cut. */
    shrink: Boolean = false,
) {
    val size = if (shrink) TextAutoSize.StepBased(style.fontSize * 0.6f, style.fontSize, 0.5.sp) else null
    val rise = with(LocalDensity.current) { 6.dp.roundToPx() }
    AnimatedContent(
        targetState = text,
        modifier = modifier,
        transitionSpec = { replacing(rise) },
        contentAlignment = if (end) Alignment.TopEnd else Alignment.TopStart,
        contentKey = { it.filterNot(Char::isDigit) },
        label = "text",
    ) { Text(it, style = style, color = color, maxLines = maxLines, overflow = TextOverflow.Ellipsis, autoSize = size) }
}

/** An icon that another one can take the place of. */
@Composable
fun SwapIcon(icon: ImageVector, size: Dp, modifier: Modifier = Modifier, tint: Color = Color.Unspecified, description: String? = null) {
    val rise = with(LocalDensity.current) { 6.dp.roundToPx() }
    AnimatedContent(icon, modifier, { replacing(rise) }, Alignment.Center, label = "icon") { LineIcon(it, size, tint = tint, description = description) }
}

/** One word of a headline, with where it is on its way to its place. */
@Stable
private class Word(val text: String, val id: Int, isNew: Boolean, val wait: Long) {
    /** How far it is from its place, and how visible. */
    val shift = Springs(0f, 0f, near = 0.1f)
    val alpha = Springs(if (isNew) 0f else 1f)
    val leaving = mutableStateOf(false)
    var place: IntOffset? = null

    fun moveTo(to: IntOffset, rise: Float, scope: CoroutineScope) {
        val from = place
        if (from == to) return
        place = to
        if (from == null) {
            if (alpha[0] >= 1f) return
            shift.snap(1, rise)
            scope.launch {
                delay(wait)
                launch { alpha.to(0, 1f, Rates.Panel) }
                shift.to(1, 0f, Rates.Panel)
            }
        } else {
            shift.snapAll(shift[0] + from.x - to.x, shift[1] + from.y - to.y)
            scope.launch { shift.toAll(floatArrayOf(0f, 0f)) { Rates.Quick } }
        }
    }
}

/**
 * A headline whose words move on their own: those that stay glide to their new
 * place, new ones rise in, and old ones fade where they were.
 */
@Composable
fun Words(text: String, style: TextStyle, modifier: Modifier = Modifier, heading: Boolean = false) {
    val words = remember { mutableStateListOf<Word>() }
    val next = remember { intArrayOf(0) }
    remember(text) {
        Snapshot.withoutReadObservation {
            val first = words.isEmpty()
            val old = words.filterNot { it.leaving.value }.toMutableList()
            var fresh = 0
            val now = text.split(' ').filter(String::isNotEmpty).map { w ->
                old.firstOrNull { it.text == w }?.also(old::remove)
                    ?: Word(w, next[0]++, !first, if (first) 0L else 40L + 35L * fresh++)
            }
            old.forEach { it.leaving.value = true }
            val going = words.filter { it.leaving.value }
            words.clear()
            words.addAll(now + going)
        }
        text
    }
    val scope = rememberCoroutineScope()
    val rise = with(LocalDensity.current) { 12.dp.toPx() }
    Layout(
        modifier = modifier.clearAndSetSemantics {
            contentDescription = text
            if (heading) heading()
        },
        content = {
            words.forEach { word ->
                key(word.id) {
                    Text(word.text, style = style, maxLines = 1, modifier = Modifier.layoutId(word))
                    if (word.leaving.value) {
                        LaunchedEffect(word) {
                            word.alpha.to(0, 0f, Rates.Quick)
                            words.remove(word)
                        }
                    }
                }
            }
            // As wide as a space in this style, to set the words apart.
            Text(" ", style = style, modifier = Modifier.layoutId(Unit))
        },
    ) { measurables, constraints ->
        val loose = constraints.copy(minWidth = 0, minHeight = 0)
        val space = measurables.last().measure(loose)
        // Android never makes a single line lower than the font wants it, so the lines are set here.
        val line = style.lineHeight.roundToPx()
        val placed = measurables.dropLast(1).map { it.layoutId as Word to it.measure(loose) }
        var x = 0
        var y = 0
        var width = 0
        val spots = placed.map { (word, p) ->
            if (word.leaving.value) return@map word.place ?: IntOffset.Zero
            if (x > 0 && x + p.width > constraints.maxWidth) {
                x = 0
                y += line
            }
            IntOffset(x, y).also {
                x += p.width + space.width
                width = maxOf(width, x - space.width)
            }
        }
        layout(constraints.constrainWidth(width), constraints.constrainHeight(y + line)) {
            placed.forEachIndexed { i, (word, p) ->
                if (!isLookingAhead) word.moveTo(spots[i], rise, scope)
                p.placeWithLayer(spots[i].x, spots[i].y + (line - p.height) / 2) {
                    translationX = word.shift[0]
                    translationY = word.shift[1]
                    alpha = word.alpha[0].coerceIn(0f, 1f)
                }
            }
        }
    }
}

/** Keeps a name in one piece: without this, a line may break after each of its hyphens. */
fun unbroken(name: String): String = name.replace("-", "-⁠")
