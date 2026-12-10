package io.github.filstawski.deployer.ui.scan

import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.Observer
import androidx.lifecycle.compose.LocalLifecycleOwner
import java.util.concurrent.CancellationException
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * The back camera's preview, with each frame searched for a QR code. [onCode]
 * returns true to stop scanning; [onReady] is called with the first picture,
 * and [onUnavailable] when there is no back camera or it won't start.
 */
@Composable
fun Camera(onCode: (String) -> Boolean, onReady: () -> Unit, onUnavailable: () -> Unit, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current
    val currentOnCode by rememberUpdatedState(onCode)
    val currentOnReady by rememberUpdatedState(onReady)
    val currentOnUnavailable by rememberUpdatedState(onUnavailable)
    // A view of its own layer couldn't be clipped to a circle or scaled.
    val preview = remember { PreviewView(context).apply { implementationMode = PreviewView.ImplementationMode.COMPATIBLE } }

    DisposableEffect(lifecycle) {
        val executor = Executors.newSingleThreadExecutor()
        val decoder = QrDecoder()
        val done = AtomicBoolean(false)
        val main = ContextCompat.getMainExecutor(context)
        val future = ProcessCameraProvider.getInstance(context)
        val streaming = Observer<PreviewView.StreamState> { if (it == PreviewView.StreamState.STREAMING) currentOnReady() }
        preview.previewStreamState.observe(lifecycle, streaming)
        future.addListener({
            if (done.get()) return@addListener
            try {
                val provider = future.get()
                val show = Preview.Builder().build().also { it.setSurfaceProvider(preview.surfaceProvider) }
                val analysis = ImageAnalysis.Builder().setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST).build()
                analysis.setAnalyzer(executor) { image ->
                    val text = image.use { if (done.get()) null else decoder.decode(it.luminance(), it.width, it.height) }
                    if (text != null) main.execute { if (!done.get() && currentOnCode(text)) done.set(true) }
                }
                provider.unbindAll()
                provider.bindToLifecycle(lifecycle, CameraSelector.DEFAULT_BACK_CAMERA, show, analysis)
            } catch (e: Exception) {
                // No back camera, a camera disabled by policy, or CameraX failing to start.
                if (e is CancellationException) return@addListener
                currentOnUnavailable()
            }
        }, main)
        onDispose {
            done.set(true)
            preview.previewStreamState.removeObserver(streaming)
            future.addListener({ runCatching { future.get().unbindAll() } }, main)
            executor.shutdown()
        }
    }
    AndroidView(factory = { preview }, modifier = modifier)
}

/** The frame's luminance plane, without the padding at the end of each row. */
private fun ImageProxy.luminance(): ByteArray {
    val plane = planes[0]
    val buffer = plane.buffer
    val data = ByteArray(width * height)
    if (plane.rowStride == width) {
        buffer.get(data, 0, data.size)
    } else {
        for (row in 0 until height) {
            buffer.position(row * plane.rowStride)
            buffer.get(data, row * width, width)
        }
    }
    return data
}
