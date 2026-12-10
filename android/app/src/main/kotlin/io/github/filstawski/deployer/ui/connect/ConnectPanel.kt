package io.github.filstawski.deployer.ui.connect

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import io.github.filstawski.deployer.api.State
import io.github.filstawski.deployer.data.Connection
import io.github.filstawski.deployer.model.parsePairingLink
import io.github.filstawski.deployer.ui.brand.BranchLook
import io.github.filstawski.deployer.ui.brand.BranchMotion
import io.github.filstawski.deployer.ui.brand.DotLook
import io.github.filstawski.deployer.ui.brand.drawBranch
import io.github.filstawski.deployer.ui.brand.drawLetter
import io.github.filstawski.deployer.ui.brand.rememberDot
import io.github.filstawski.deployer.ui.components.BigButton
import io.github.filstawski.deployer.ui.components.CommandBox
import io.github.filstawski.deployer.ui.components.ErrorNotice
import io.github.filstawski.deployer.ui.components.Field
import io.github.filstawski.deployer.ui.components.IconAction
import io.github.filstawski.deployer.ui.components.Notice
import io.github.filstawski.deployer.ui.components.Part
import io.github.filstawski.deployer.ui.components.SwapText
import io.github.filstawski.deployer.ui.components.TextAction
import io.github.filstawski.deployer.ui.components.Words
import io.github.filstawski.deployer.ui.components.rememberLast
import io.github.filstawski.deployer.ui.components.unbroken
import io.github.filstawski.deployer.ui.motion.Rate
import io.github.filstawski.deployer.ui.motion.Springs
import io.github.filstawski.deployer.ui.motion.lerp
import io.github.filstawski.deployer.ui.motion.share
import io.github.filstawski.deployer.ui.scan.Camera
import io.github.filstawski.deployer.ui.theme.DeployerIcons
import io.github.filstawski.deployer.ui.theme.DeployerTheme
import io.github.filstawski.deployer.ui.theme.DeployerType
import io.github.filstawski.deployer.ui.theme.EdgeGap
import kotlinx.coroutines.delay

/** How to hand over the server and its token. */
private enum class Way { Code, Camera, Form }

/** The way to the camera's circle and back into the dot. */
private val LensRate = Rate(170f, 24f)

/**
 * Adds a server: by scanning what `deployer pair` shows, or by typing it. The
 * emblem's dot grows into the camera, and shows how connecting goes.
 */
@Composable
fun ConnectPanel(
    viewModel: ConnectViewModel,
    state: ConnectState,
    /** No server is saved yet. */
    first: Boolean,
    hasCamera: Boolean,
    allowPlainHttp: Boolean,
    top: Dp,
    onConnected: (Connection) -> Unit,
) {
    val colors = DeployerTheme.colors
    val context = LocalContext.current
    val density = LocalDensity.current
    val focus = LocalFocusManager.current
    val haptics = LocalHapticFeedback.current
    var way by rememberSaveable { mutableStateOf(if (hasCamera && state.address.isEmpty()) Way.Code else Way.Form) }
    // A link opened elsewhere fills the form, which then waits for a tap.
    LaunchedEffect(state.address) { if (state.address.isNotEmpty() && !state.busy && way == Way.Code) way = Way.Form }
    LaunchedEffect(state.connected) {
        val connection = state.connected ?: return@LaunchedEffect
        // Long enough to see the branch arrive, and to read what the phone may do.
        delay(1_500)
        onConnected(connection)
    }

    // Asking for the camera comes first, so the circle never opens to an empty picture.
    var refused by rememberSaveable { mutableStateOf(false) }
    var unavailable by rememberSaveable { mutableStateOf(false) }
    /** A code that isn't a pairing link, such as a web address. */
    var other by remember { mutableStateOf(false) }
    val request = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        refused = !granted
        if (granted) way = Way.Camera
    }
    fun scan() {
        focus.clearFocus()
        other = false
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            refused = false
            way = Way.Camera
        } else {
            request.launch(Manifest.permission.CAMERA)
        }
    }
    BackHandler(enabled = way == Way.Camera) { way = Way.Code }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        val width = constraints.maxWidth.toFloat()
        val height = constraints.maxHeight.toFloat()
        val side = minOf(width * 0.6f, height * 0.27f)
        val start = with(density) { (top + 58.dp).toPx() }
        val unit = side / 52
        val dotAt = Offset(40.5f * unit, start + 11 * unit)
        val middle = Offset(width / 2, height * 0.4f)
        val wide = with(density) { minOf(160.dp.toPx(), width * 0.38f, height * 0.26f) }

        // The dot, and the circle it grows into.
        val lens = remember { Springs(0f, near = 0.002f) }
        var resting by remember { mutableStateOf(true) }
        LaunchedEffect(way) {
            if (way == Way.Camera) resting = false
            lens.to(0, if (way == Way.Camera) 1f else 0f, LensRate)
            if (way != Way.Camera) resting = true
        }
        val dot = rememberDot(
            when {
                // The circle has to be back before the dot can start to work.
                !resting -> DotLook.full()
                state.busy -> DotLook.Working
                state.error != null -> DotLook.of(State.Failed)
                else -> DotLook.full()
            },
        )
        val branch = remember { BranchMotion() }
        branch.Follow(
            when {
                !resting -> BranchLook.Empty
                state.busy -> BranchLook.Building
                state.connected != null -> BranchLook.of(State.Running)
                else -> BranchLook.Empty
            },
        )
        var taken by remember { mutableFloatStateOf(0f) }
        val keyboard = WindowInsets.ime.union(WindowInsets.navigationBars)

        /** The emblem's size in what the texts and the keyboard leave of its room. */
        fun fits(): Float {
            val room = height - taken - keyboard.getBottom(density) - start - with(density) { 12.dp.toPx() }
            return (room / side).coerceIn(0f, 1f)
        }
        Canvas(
            Modifier
                .fillMaxSize()
                .graphicsLayer {
                    val fits = fits()
                    alpha = share(fits, 0.45f, 0.75f) * (1f - share(lens[0], 0f, 0.4f))
                    transformOrigin = TransformOrigin(0f, start / size.height.coerceAtLeast(1f))
                    scaleX = fits
                    scaleY = fits
                },
        ) {
            drawLetter(Rect(Offset(0f, start), Size(side, side)), colors.pale)
            drawBranch(Offset(0f, start), side, colors.panel, dot, branch, withDot = resting)
        }

        if (!resting) {
            var streaming by remember { mutableStateOf(false) }
            val picture by animateFloatAsState(if (streaming && way == Way.Camera) 1f else 0f, tween(260), label = "picture")
            Box(
                Modifier
                    .size(with(density) { (wide * 2).toDp() })
                    .graphicsLayer {
                        val p = lens[0]
                        val fits = fits()
                        val radius = lerp(9 * unit * fits, wide, p).coerceAtLeast(0f)
                        val at = androidx.compose.ui.geometry.lerp(Offset(dotAt.x * fits, start + (dotAt.y - start) * fits), middle, p)
                        translationX = at.x - size.width / 2
                        translationY = at.y - size.height / 2
                        scaleX = radius / wide
                        scaleY = radius / wide
                        shape = CircleShape
                        clip = true
                    },
            ) {
                Canvas(Modifier.fillMaxSize()) { drawRect(colors.live) }
                if (way == Way.Camera) {
                    Camera(
                        onCode = { text ->
                            val pairing = parsePairingLink(text, allowPlainHttp)
                            if (pairing == null) {
                                other = true
                            } else {
                                haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                                way = Way.Code
                                viewModel.usePairing(pairing, connect = true)
                            }
                            pairing != null
                        },
                        onReady = { streaming = true },
                        onUnavailable = {
                            unavailable = true
                            way = Way.Form
                        },
                        modifier = Modifier
                            .fillMaxSize()
                            .graphicsLayer { alpha = picture },
                    )
                }
            }
            val hint by animateFloatAsState(if (way == Way.Camera) 1f else 0f, tween(if (way == Way.Camera) 260 else 120, if (way == Way.Camera) 200 else 0), label = "hint")
            SwapText(
                if (other) "This code isn't from deployer pair" else "Point the camera at the code",
                DeployerType.body.copy(textAlign = TextAlign.Center),
                Modifier
                    .align(Alignment.TopCenter)
                    .offset(y = with(density) { (middle.y + wide).toDp() } + 26.dp)
                    .graphicsLayer { alpha = hint }
                    .semantics { liveRegion = LiveRegionMode.Polite },
                color = colors.muted,
            )
        }

        val connecting = state.busy || state.connected != null
        Column(
            Modifier
                .align(Alignment.BottomStart)
                .windowInsetsPadding(keyboard)
                .heightIn(max = with(density) { height.toDp() } - top - 12.dp)
                .verticalScroll(rememberScrollState())
                .onSizeChanged { taken = it.height.toFloat() }
                .widthIn(max = 600.dp)
                .fillMaxWidth()
                .padding(bottom = 8.dp),
        ) {
            Texts(state, way, first, hasCamera)
            val error = rememberLast(state.error)
            Part(state.error != null && way != Way.Camera) { if (error != null) ErrorNotice(error, "Can't connect", surface = colors.panel2) }
            Part(refused && way == Way.Code && !connecting) {
                Notice("Scanning needs the camera", "The app uses it only here. Allow it in the app's settings, or type the address instead.", surface = colors.panel2) {
                    TextAction("Open settings", {
                        context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", context.packageName, null)))
                    })
                }
            }
            Part(unavailable && way == Way.Form && !connecting) {
                Notice("The camera isn't available", "Type the address and token that deployer pair prints.", surface = colors.panel2)
            }
            Part((way == Way.Code || way == Way.Form && !hasCamera) && !connecting) { CommandBox("deployer pair", Modifier.padding(end = EdgeGap)) }
            Part(way == Way.Code && !connecting) {
                Text(
                    buildAnnotatedString {
                        append("Add ")
                        withStyle(SpanStyle(fontFamily = FontFamily.Monospace, color = colors.ink)) { append("--role viewer") }
                        append(" for a phone that should only look.")
                    },
                    style = DeployerType.small,
                    color = colors.muted,
                    modifier = Modifier.padding(horizontal = 20.dp),
                )
            }
            Part(way == Way.Code && hasCamera && !connecting) {
                BigButton("Scan QR code", DeployerIcons.Scan, ::scan, Modifier.padding(end = EdgeGap))
            }
            Part(way == Way.Form && !connecting) {
                Form(viewModel, state) {
                    focus.clearFocus()
                    viewModel.connect()
                }
            }
            Part(!connecting) {
                Row(Modifier.padding(start = 8.dp)) {
                    if (way == Way.Camera) TextAction("Cancel", { way = Way.Code }, color = colors.muted)
                    if (way != Way.Form) {
                        TextAction("Type the address instead", { way = Way.Form })
                    } else if (hasCamera && !unavailable) {
                        TextAction("Scan the code instead", ::scan)
                    }
                }
            }
        }
    }
}

/** What to do next, or how connecting goes. */
@Composable
private fun ColumnScope.Texts(state: ConnectState, way: Way, first: Boolean, hasCamera: Boolean) {
    val colors = DeployerTheme.colors
    val host = state.address.substringAfter("://").substringBefore('/').ifEmpty { "the server" }
    val connected = state.connected
    Part(way != Way.Camera) {
        Column(Modifier.padding(horizontal = 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Words(
                when {
                    connected != null -> "Connected to ${connected.name}"
                    state.busy -> "Connecting to $host"
                    first -> "Connect to your server"
                    else -> "Add a server"
                }.let(::unbroken),
                DeployerType.page.copy(color = colors.ink),
                Modifier.fillMaxWidth(),
                heading = true,
            )
            SwapText(
                when {
                    connected != null && state.canWrite -> "This phone can start, change and destroy previews."
                    connected != null -> "This phone can look at everything, and change nothing."
                    state.busy -> "Asking it whether it knows this token."
                    way != Way.Form -> "On a computer where the CLI is logged in as an administrator, run this and scan the code it shows."
                    hasCamera -> "Enter the address and token that deployer pair prints. The token is stored encrypted on this phone."
                    else -> "On a computer where the CLI is logged in as an administrator, run this, then enter the address and token it prints."
                },
                DeployerType.body,
                Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                color = colors.muted,
            )
        }
    }
}

@Composable
private fun Form(viewModel: ConnectViewModel, state: ConnectState, onConnect: () -> Unit) {
    var showToken by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.padding(end = EdgeGap), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Field(
            state.address, viewModel::setAddress,
            label = "Address",
            placeholder = "https://api.example.com",
            keyboard = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next, autoCorrectEnabled = false),
        )
        Field(
            state.token, viewModel::setToken,
            label = "Token",
            placeholder = "dpl_…",
            keyboard = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done, autoCorrectEnabled = false),
            actions = KeyboardActions(onDone = { onConnect() }),
            transformation = if (showToken) VisualTransformation.None else PasswordVisualTransformation(),
            trailing = {
                IconAction(if (showToken) DeployerIcons.EyeOff else DeployerIcons.Eye, if (showToken) "Hide token" else "Show token", { showToken = !showToken })
            },
        )
        BigButton("Connect", DeployerIcons.Arrow, onConnect)
    }
}
