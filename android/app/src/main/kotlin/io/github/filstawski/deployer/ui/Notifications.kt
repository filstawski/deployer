package io.github.filstawski.deployer.ui

import android.Manifest
import android.content.Intent
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.filstawski.deployer.AppContainer

/** Whether to notify, and asking Android for permission where it needs to be asked. */
class Notifications(
    val on: Boolean,
    /** Offer to turn notifications on: Android 13 and later ask the person first. */
    val ask: Boolean,
    val enable: () -> Unit,
    val decline: () -> Unit,
)

@Composable
fun rememberNotifications(container: AppContainer): Notifications {
    val context = LocalContext.current
    val enabled by container.settings.notifications.collectAsStateWithLifecycle()
    val asked by container.settings.askedForNotifications.collectAsStateWithLifecycle()
    var allowed by remember { mutableStateOf(container.notifier.allowed()) }
    // Permission can change in the system settings while the app is away.
    LifecycleResumeEffect(Unit) {
        allowed = container.notifier.allowed()
        onPauseOrDispose {}
    }
    val request = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        container.settings.askedForNotifications()
        container.settings.setNotifications(granted)
        allowed = container.notifier.allowed()
    }
    return Notifications(
        on = enabled && allowed,
        ask = Build.VERSION.SDK_INT >= 33 && !allowed && !asked,
        enable = {
            when {
                allowed -> container.settings.setNotifications(true)
                Build.VERSION.SDK_INT >= 33 && !asked -> request.launch(Manifest.permission.POST_NOTIFICATIONS)
                // Refused before, or blocked: only the system settings can allow them now.
                else -> context.startActivity(
                    Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName),
                )
            }
        },
        decline = { container.settings.askedForNotifications() },
    )
}
