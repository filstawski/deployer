package io.github.filstawski.deployer.widget

import android.content.Context
import android.content.Intent
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Canvas
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.drawscope.CanvasDrawScope
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.glance.ColorFilter
import androidx.glance.GlanceId
import androidx.glance.GlanceModifier
import androidx.glance.Image
import androidx.glance.ImageProvider
import androidx.glance.action.clickable
import androidx.glance.appwidget.GlanceAppWidget
import androidx.glance.appwidget.GlanceAppWidgetReceiver
import androidx.glance.appwidget.action.actionStartActivity
import androidx.glance.appwidget.cornerRadius
import androidx.glance.appwidget.provideContent
import androidx.glance.background
import androidx.glance.color.ColorProvider
import androidx.glance.layout.Alignment
import androidx.glance.layout.Column
import androidx.glance.layout.Row
import androidx.glance.layout.Spacer
import androidx.glance.layout.fillMaxSize
import androidx.glance.layout.fillMaxWidth
import androidx.glance.layout.height
import androidx.glance.layout.padding
import androidx.glance.layout.size
import androidx.glance.layout.width
import androidx.glance.text.FontFamily
import androidx.glance.text.FontWeight
import androidx.glance.text.Text
import androidx.glance.text.TextStyle
import io.github.filstawski.deployer.DeployerApplication
import io.github.filstawski.deployer.MainActivity
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.model.label
import io.github.filstawski.deployer.model.phoneTimes
import io.github.filstawski.deployer.model.previews
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.DotMotion
import io.github.filstawski.deployer.ui.brand.DotTone
import io.github.filstawski.deployer.ui.brand.drawDot
import io.github.filstawski.deployer.ui.brand.tone
import io.github.filstawski.deployer.ui.theme.DarkPalette
import io.github.filstawski.deployer.ui.theme.LightPalette
import java.time.Duration
import java.time.Instant
import kotlin.math.roundToInt

/** The active server's previews on the home screen, as of the last refresh. */
class DeploymentsWidget : GlanceAppWidget() {
    override suspend fun provideGlance(context: Context, id: GlanceId) {
        val store = (context.applicationContext as DeployerApplication).container.widget
        provideContent {
            // Read in the composition: an update during a running session only recomposes it.
            val data by store.data.collectAsState()
            Content(context, data)
        }
    }
}

class DeploymentsWidgetReceiver : GlanceAppWidgetReceiver() {
    override val glanceAppWidget = DeploymentsWidget()
}

private val background = ColorProvider(day = LightPalette.card, night = DarkPalette.card)
private val text = ColorProvider(day = LightPalette.ink, night = DarkPalette.ink)
private val muted = ColorProvider(day = LightPalette.muted, night = DarkPalette.muted)

private fun tone(tone: DotTone) = ColorProvider(day = LightPalette.tone(tone), night = DarkPalette.tone(tone))

/** A preview's dot, as the app draws it, to be tinted: a widget can only show pictures. */
private fun picture(look: DotLook, context: Context): ImageProvider {
    val pixels = (DOT * context.resources.displayMetrics.density).roundToInt()
    val image = ImageBitmap(pixels, pixels)
    val dot = DotMotion(look, Color.White)
    CanvasDrawScope().draw(Density(1f), LayoutDirection.Ltr, Canvas(image), Size(pixels.toFloat(), pixels.toFloat())) { drawDot(dot, center, pixels / 20f) }
    return ImageProvider(image.asAndroidBitmap())
}

private const val DOT = 18

@Composable
private fun Content(context: Context, data: WidgetData?) {
    Column(
        GlanceModifier
            .fillMaxSize()
            .background(background)
            .cornerRadius(24.dp)
            .padding(16.dp)
            .clickable(actionStartActivity(Intent(context, MainActivity::class.java))),
    ) {
        if (data == null) {
            Text("Deployer", style = TextStyle(color = text, fontSize = 15.sp, fontWeight = FontWeight.Bold))
            Spacer(GlanceModifier.height(6.dp))
            Text("Open the app to connect to a server.", style = TextStyle(color = muted, fontSize = 13.sp))
            return@Column
        }
        Row(GlanceModifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text(data.server, style = TextStyle(color = text, fontSize = 15.sp, fontWeight = FontWeight.Bold), modifier = GlanceModifier.defaultWeight())
            Text(
                if (data.max > 0) "${data.live} of ${previews(data.max)}" else previews(data.live),
                style = TextStyle(color = muted, fontSize = 13.sp),
            )
        }
        Spacer(GlanceModifier.height(8.dp))
        if (data.rows.isEmpty()) {
            Text("Nothing deployed yet", style = TextStyle(color = muted, fontSize = 13.sp))
        }
        val now = Instant.now()
        val times = phoneTimes(context)
        data.rows.forEach { row ->
            val ends = row.expiresAt?.let { Instant.parse(it) }?.takeIf { row.state == State.Running && it.isAfter(now) }
            val left = ends?.let { Duration.between(now, it) }
            val share = left?.let { l -> row.leaseSeconds?.takeIf { it > 0 }?.let { l.seconds.toFloat() / it } }
            val look = DotLook.of(row.state, share ?: 1f, soon = left != null && left < Duration.ofHours(1))
            Row(
                GlanceModifier
                    .fillMaxWidth()
                    .padding(vertical = 5.dp)
                    .clickable(actionStartActivity(openIntent(context, row.name))),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Image(
                    picture(look, context),
                    contentDescription = null,
                    modifier = GlanceModifier.size(DOT.dp),
                    colorFilter = ColorFilter.tint(tone(look.tone)),
                )
                Spacer(GlanceModifier.width(10.dp))
                Text(
                    row.name,
                    style = TextStyle(color = text, fontSize = 14.sp, fontFamily = FontFamily.Monospace),
                    maxLines = 1,
                    modifier = GlanceModifier.defaultWeight(),
                )
                Text(
                    ends?.let { "until " + times.short(it, now) } ?: row.state.label,
                    style = TextStyle(color = if (look.tone == DotTone.Time || look.tone == DotTone.Trouble) tone(look.tone) else muted, fontSize = 13.sp),
                )
            }
        }
    }
}

private fun openIntent(context: Context, name: String) =
    Intent(context, MainActivity::class.java)
        .putExtra(MainActivity.EXTRA_DEPLOYMENT, name)
        .putExtra(MainActivity.EXTRA_SERVER, (context.applicationContext as DeployerApplication).container.connections.activeId.value)
