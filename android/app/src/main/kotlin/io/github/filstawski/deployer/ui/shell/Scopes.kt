package io.github.filstawski.deployer.ui.shell

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory

/**
 * The view models of what is open now: the preview, a panel. They survive a
 * rotation like any other, and end when the next one of their kind opens.
 */
class Scopes : ViewModel() {
    private class Entry(val key: String, val store: ViewModelStore, val model: ViewModel)

    private val entries = mutableMapOf<String, Entry>()

    @PublishedApi
    internal fun find(kind: String, key: String): ViewModel? = entries[kind]?.takeIf { it.key == key }?.model

    @PublishedApi
    internal fun keep(kind: String, key: String, store: ViewModelStore, model: ViewModel) {
        close(kind)
        entries[kind] = Entry(key, store, model)
    }

    inline fun <reified T : ViewModel> get(kind: String, key: String, crossinline create: () -> T): T {
        find(kind, key)?.let { return it as T }
        val store = ViewModelStore()
        val model = ViewModelProvider.create(store, viewModelFactory { initializer { create() } })[T::class]
        keep(kind, key, store, model)
        return model
    }

    /** Ends what is still running there, such as a connection attempt that was abandoned. */
    fun close(kind: String) {
        entries.remove(kind)?.store?.clear()
    }

    override fun onCleared() = entries.keys.toList().forEach(::close)
}

/** The view model of [kind], which is a new one for each [key]. It stays the same here even after it was closed. */
@Composable
inline fun <reified T : ViewModel> Scopes.remember(kind: String, key: String, crossinline create: () -> T): T =
    remember(this, kind, key) { get(kind, key, create) }
