package io.github.filstawski.deployer.ui.shell

import androidx.compose.foundation.ScrollState
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import io.github.filstawski.deployer.api.Deployment
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

/** Which preview is open, and the way there and back. */
@Stable
class Pager(private val scope: CoroutineScope, name: String?, serial: Int) {
    val morph = Morph()

    /** The name of the open preview; still set while it turns back into its card. */
    var name by mutableStateOf(name)
        private set

    /** Counts the previews that were opened, so that each gets a view model of its own. */
    var serial by mutableIntStateOf(serial)
        private set

    /** What the list knew about it, to show before the server answers. */
    var known: Deployment? = null
        private set

    var leaving by mutableStateOf(false)
        private set

    /** It came out of a panel: the list stays out of sight until it has arrived. */
    var fromPanel by mutableStateOf(false)
        private set

    var scroll by mutableStateOf(ScrollState(0))
        private set

    private var way: Job? = null

    /** Open, and not on the way back. */
    val open: Boolean get() = name != null && !leaving

    init {
        // Open already before a rotation, or before Android ended the app in the background.
        if (name != null) morph.finish()
    }

    fun open(name: String, known: Deployment?, from: Origin, fromPanel: Boolean = false) {
        way?.cancel()
        morph.start()
        morph.origin = from
        morph.subject = known?.id
        this.name = name
        this.known = known
        this.fromPanel = fromPanel
        serial++
        leaving = false
        scroll = ScrollState(0)
        way = scope.launch {
            // It has to be there before it starts to move: its first frame takes the longest.
            repeat(2) { withFrameNanos { } }
            morph.open()
            this@Pager.fromPanel = false
        }
    }

    /** Goes back to the list. [target] says where its card is now, and [then] runs once it is there. */
    fun back(target: suspend () -> Origin, then: () -> Unit = {}): Job? {
        if (!open) return null
        leaving = true
        fromPanel = false
        way?.cancel()
        return scope.launch {
            try {
                morph.origin = target()
                morph.close()
                name = null
                known = null
                morph.subject = null
                leaving = false
            } finally {
                then()
            }
        }.also { way = it }
    }

    /** The back gesture took hold of it. */
    fun grab() {
        way?.cancel()
        fromPanel = false
    }

    /** The back gesture let go without going back. */
    fun stay() {
        way = scope.launch { morph.open() }
    }
}
