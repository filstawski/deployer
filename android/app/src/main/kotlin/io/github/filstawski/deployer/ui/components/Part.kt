package io.github.filstawski.deployer.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp

/**
 * A part of a page that can come and go. The space below belongs to it, so
 * the parts after it move by exactly what it takes, without a jump at the end.
 */
@Composable
fun ColumnScope.Part(visible: Boolean, modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    AnimatedVisibility(
        visible,
        enter = fadeIn(tween(200, 90)) + expandVertically(spring(0.9f, 480f, IntSize(1, 1))),
        exit = fadeOut(tween(120)) + shrinkVertically(spring(0.9f, 480f, IntSize(1, 1))),
    ) { Box(Modifier.padding(bottom = 14.dp).then(modifier)) { content() } }
}

/** The last value that was there, to keep showing while it leaves. */
@Composable
fun <T : Any> rememberLast(value: T?): T? {
    val last = remember { arrayOfNulls<Any>(1) }
    if (value != null) last[0] = value
    @Suppress("UNCHECKED_CAST") return last[0] as T?
}
