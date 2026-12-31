package eu.kanade.tachiyomi.network

import kotlinx.coroutines.ThreadContextElement
import kotlin.coroutines.AbstractCoroutineContextElement
import kotlin.coroutines.CoroutineContext

/** Identity carried through extension calls and coroutine dispatcher changes. */
internal data class ExtensionNetworkIdentity(
    val runtimeId: String,
    val sourceId: Long?,
) {
    val namespace: String
        get() = if (sourceId != null && sourceId > 0) {
            "${runtimeId}_source_${sourceId}"
        } else {
            "${runtimeId}_default"
        }
}

internal object ExtensionNetworkContext {
    private val current = ThreadLocal<ExtensionNetworkIdentity?>()

    fun currentIdentity(): ExtensionNetworkIdentity? = current.get()

    fun enter(identity: ExtensionNetworkIdentity): ExtensionNetworkIdentity? {
        val previous = current.get()
        current.set(identity)
        return previous
    }

    fun restore(previous: ExtensionNetworkIdentity?) {
        if (previous == null) current.remove() else current.set(previous)
    }

    fun <T> withIdentity(identity: ExtensionNetworkIdentity, block: () -> T): T {
        val previous = enter(identity)
        return try {
            block()
        } finally {
            restore(previous)
        }
    }

    fun element(identity: ExtensionNetworkIdentity): CoroutineContext.Element =
        IdentityElement(identity)

    private class IdentityElement(
        private val identity: ExtensionNetworkIdentity,
    ) : ThreadContextElement<ExtensionNetworkIdentity?>,
        AbstractCoroutineContextElement(Key) {
        companion object Key : CoroutineContext.Key<IdentityElement>

        override fun updateThreadContext(context: CoroutineContext): ExtensionNetworkIdentity? {
            val previous = current.get()
            current.set(identity)
            return previous
        }

        override fun restoreThreadContext(
            context: CoroutineContext,
            oldState: ExtensionNetworkIdentity?,
        ) {
            if (oldState == null) current.remove() else current.set(oldState)
        }
    }
}
