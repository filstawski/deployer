package io.github.filstawski.deployer.ui.theme

import androidx.compose.foundation.LocalIndication
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.LineHeightStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.filstawski.deployer.R
import io.github.filstawski.deployer.model.Tone
import io.github.filstawski.deployer.ui.motion.PressIndication

/**
 * The app's colors. Two of them speak: [time] when a preview ends soon, and
 * [trouble] when it failed. Everything healthy is neutral, and the dot's shape
 * tells the states apart. A [button] with a [dot] is the next useful step.
 */
@Immutable
data class Palette(
    /** The page, and the emblem's cuts, which show it. */
    val ground: Color,
    val card: Color,
    val ink: Color,
    val muted: Color,
    val line: Color,
    /** Quiet buttons and the chosen tab. */
    val tint: Color,
    /** A sunken area, such as the build log. */
    val well: Color,
    /** The large emblem a card turns into. */
    val letter: Color,
    /** The emblem where it only decorates. */
    val pale: Color,
    /** A card chosen for an action on several. */
    val pick: Color,
    val link: Color,
    val button: Color,
    val onButton: Color,
    val dot: Color,
    val onDot: Color,
    val live: Color,
    val time: Color,
    val trouble: Color,
    val quiet: Color,
    /** The surfaces at the top and bottom edge. */
    val panel: Color,
    val panel2: Color,
    val panelLine: Color,
    val danger: Color,
    val onDanger: Color,
) {
    fun tone(tone: Tone): Color = when (tone) {
        Tone.Time -> time
        Tone.Trouble -> trouble
    }
}

val LightPalette = Palette(
    ground = Color(0xFFE9EFF0),
    card = Color(0xFFFFFFFF),
    ink = Color(0xFF0B2A30),
    muted = Color(0xFF55676B),
    line = Color(0xFFD5DEE0),
    tint = Color(0xFFDBE4E6),
    well = Color(0xFFDFE7E9),
    letter = Color(0xFFFFFFFF),
    pale = Color(0xFFD3DEE1),
    pick = Color(0xFFC9DCE1),
    link = Color(0xFF1B5C69),
    button = Color(0xFF0B2A30),
    onButton = Color(0xFFF3F8F8),
    dot = Color(0xFF5CCFE6),
    onDot = Color(0xFF0B2A30),
    live = Color(0xFF2E5B65),
    time = Color(0xFF935706),
    trouble = Color(0xFFAD3A31),
    quiet = Color(0xFF70848A),
    panel = Color(0xFFFFFFFF),
    panel2 = Color(0xFFEEF2F2),
    panelLine = Color(0xFFE0E7E8),
    danger = Color(0xFFAD3A31),
    onDanger = Color(0xFFFFFFFF),
)

val DarkPalette = Palette(
    ground = Color(0xFF0B1517),
    card = Color(0xFF142225),
    ink = Color(0xFFE4EEF0),
    muted = Color(0xFF96A8AC),
    line = Color(0xFF213438),
    tint = Color(0xFF22353A),
    well = Color(0xFF111D20),
    letter = Color(0xFF1B2D31),
    pale = Color(0xFF24383D),
    pick = Color(0xFF2A464E),
    link = Color(0xFFA5CDD6),
    button = Color(0xFFD2E0E3),
    onButton = Color(0xFF0B2A30),
    dot = Color(0xFF5CCFE6),
    onDot = Color(0xFF0B2A30),
    live = Color(0xFFB4CDD3),
    time = Color(0xFFE5B36A),
    trouble = Color(0xFFEB938B),
    quiet = Color(0xFF71878D),
    panel = Color(0xFF192A2E),
    panel2 = Color(0xFF22363B),
    panelLine = Color(0xFF2B4147),
    danger = Color(0xFFAD3A31),
    onDanger = Color(0xFFFFFFFF),
)

private val Overpass = FontFamily(Font(R.font.overpass_extrabold, FontWeight.ExtraBold))

private fun headline(size: Int, spacing: Double) = TextStyle(
    fontFamily = Overpass,
    fontWeight = FontWeight.ExtraBold,
    fontSize = size.sp,
    lineHeight = (size * 1.04f).sp,
    letterSpacing = spacing.em,
)

/** Headlines are Overpass, names and logs are monospaced, the rest is the phone's own font. */
object DeployerType {
    val hero = headline(44, -0.025)
    val page = headline(40, -0.025)
    val panel = headline(30, -0.02)
    val name = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.02).em)
    val title = name.copy(fontSize = 17.sp)
    val mono = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 14.sp, lineHeight = 20.sp, letterSpacing = (-0.02).em)

    /** Every line of a log is a text of its own, so each keeps its full line height. */
    val log = TextStyle(
        fontFamily = FontFamily.Monospace, fontSize = 12.5.sp, lineHeight = 19.sp, letterSpacing = 0.sp,
        lineHeightStyle = LineHeightStyle(LineHeightStyle.Alignment.Center, LineHeightStyle.Trim.None),
    )
    val action = TextStyle(fontSize = 17.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold)
    val strong = TextStyle(fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.SemiBold)
    val body = TextStyle(fontSize = 16.sp, lineHeight = 23.sp)
    val small = TextStyle(fontSize = 14.sp, lineHeight = 20.sp)
    val tool = TextStyle(fontSize = 13.sp, lineHeight = 18.sp, fontWeight = FontWeight.SemiBold)
}

/** Every surface is the emblem's D: flat where it meets the edge, round at its end. */
fun dShape(round: Dp, flat: Dp = 0.dp) = RoundedCornerShape(topStart = flat, topEnd = round, bottomEnd = round, bottomStart = flat)

/** The strip of ground to the right of everything that is attached to the left edge. */
val EdgeGap = 14.dp

private val LocalPalette = staticCompositionLocalOf { LightPalette }

object DeployerTheme {
    val colors: Palette
        @Composable @ReadOnlyComposable get() = LocalPalette.current
}

@Composable
fun DeployerTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val p = if (dark) DarkPalette else LightPalette
    // Material only supplies text, icons, and the text cursor.
    val scheme = (if (dark) darkColorScheme() else lightColorScheme()).copy(
        primary = p.link,
        background = p.ground,
        onBackground = p.ink,
        surface = p.ground,
        onSurface = p.ink,
        onSurfaceVariant = p.muted,
        error = p.trouble,
    )
    MaterialTheme(colorScheme = scheme) {
        CompositionLocalProvider(
            LocalPalette provides p,
            LocalContentColor provides p.ink,
            LocalIndication provides PressIndication(p.link),
            content = content,
        )
    }
}
