// Adapted from Mihon/Tachiyomi (https://github.com/mihonapp/mihon), licensed under Apache License 2.0.
// See /NOTICE.md and /THIRD_PARTY_LICENSES/Apache-2.0.txt for full attribution.

package eu.kanade.tachiyomi.network

import eu.kanade.tachiyomi.network.interceptor.CloudflareInterceptor
import eu.kanade.tachiyomi.network.interceptor.UncaughtExceptionInterceptor
import eu.kanade.tachiyomi.network.interceptor.UserAgentInterceptor
import io.github.oshai.kotlinlogging.KotlinLogging
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import okhttp3.Cache
import okhttp3.ConnectionSpec
import okhttp3.OkHttpClient
import okhttp3.logging.HttpLoggingInterceptor
import tsunagu.net.NativeHttp
import tsunagu.source.GetSource
import java.io.File
import java.nio.file.Files
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/** Per-runtime cookie, User-Agent and HTTP-cache sessions. */
class NetworkHelper(private val cookiesFile: File? = null) {
    private inner class RuntimeSession(file: File?) {
        val cookieStore = PersistentCookieStore(file)
        val userAgent = MutableStateFlow(DEFAULT_USER_AGENT)
        private val observerScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        private val agentObserver = userAgent
            .drop(1)
            .onEach { GetSource.unregisterAllSources() }
            .launchIn(observerScope)
        private val networkCacheDir =
            file?.parentFile?.let { File(it, "http-cache") }
                ?: Files.createTempDirectory("tsunagu_network_cache").toFile().apply {
                    Runtime.getRuntime().addShutdownHook(Thread { deleteRecursively() })
                }
        private val clientDelegate = lazy { buildClient(this) }
        val client: OkHttpClient get() = clientDelegate.value

        fun close() {
            agentObserver.cancel()
            observerScope.cancel()
            if (!clientDelegate.isInitialized()) return
            runCatching { client.cache?.close() }
            client.connectionPool.evictAll()
            client.dispatcher.executorService.shutdown()
        }

        fun cacheDirectory(): File = networkCacheDir
    }

    private val defaultSession by lazy { RuntimeSession(cookiesFile) }
    private val runtimeSessions = ConcurrentHashMap<String, RuntimeSession>()

    private fun currentSession(): RuntimeSession {
        val identity = ExtensionNetworkContext.currentIdentity() ?: return defaultSession
        return runtimeSessions.computeIfAbsent(identity.namespace) {
            val scopedFile = cookiesFile?.parentFile?.let { parent ->
                File(parent, "runtime-sessions/${identity.namespace}/cookies.json")
            }
            RuntimeSession(scopedFile)
        }
    }

    /** The session currently bound to the extension RPC/coroutine context. */
    val cookieStore: PersistentCookieStore get() = currentSession().cookieStore
    val userAgentFlow get() = currentSession().userAgent.asStateFlow()
    fun defaultUserAgentProvider(): String = currentSession().userAgent.value
    val client: OkHttpClient get() = currentSession().client

    @Deprecated("The regular client handles Cloudflare by default")
    val cloudflareClient: OkHttpClient get() = client

    /**
     * Drops only in-memory clients for one runtime. Persistent cookies and agent
     * state stay on disk, so a later load of the same row can safely resume them.
     */
    fun clearRuntimeSessions(runtimeId: String) {
        val prefix = "${runtimeId}_"
        runtimeSessions.entries.toList().forEach { entry ->
            if (entry.key.startsWith(prefix) && runtimeSessions.remove(entry.key, entry.value)) {
                entry.value.close()
            }
        }
    }

    private fun buildClient(session: RuntimeSession): OkHttpClient {
        val cookieStore = session.cookieStore
        val builder =
            OkHttpClient
                .Builder()
                .cookieJar(PersistentCookieJar(cookieStore))
                .connectTimeout(30, TimeUnit.SECONDS)
                .readTimeout(30, TimeUnit.SECONDS)
                .callTimeout(2, TimeUnit.MINUTES)
                .cache(
                    Cache(
                        directory = session.cacheDirectory(),
                        maxSize = 5L * 1024 * 1024,
                    ),
                ).dns(buildSandboxDns(System.getenv("SANDBOX_DOH") ?: "off"))
                .connectionSpecs(
                    listOf(
                        ConnectionSpec.RESTRICTED_TLS,
                        ConnectionSpec.MODERN_TLS,
                        ConnectionSpec.COMPATIBLE_TLS,
                        ConnectionSpec.CLEARTEXT,
                    ),
                )
                .addInterceptor(UncaughtExceptionInterceptor())
                .addInterceptor(UserAgentInterceptor { session.userAgent.value })
                // A clearance only works with the User-Agent that earned it, so it overrides the extension's.
                .addNetworkInterceptor { chain ->
                    val agent = cookieStore.userAgent(chain.request().url)
                    chain.proceed(
                        if (agent.isNullOrEmpty()) chain.request()
                        else chain.request().newBuilder().header("User-Agent", agent).build(),
                    )
                }

        val httpLoggingInterceptor =
            HttpLoggingInterceptor(
                object : HttpLoggingInterceptor.Logger {
                    val logger = KotlinLogging.logger { }

                    override fun log(message: String) {
                        logger.debug { message }
                    }
                },
            ).apply {
                level = HttpLoggingInterceptor.Level.BASIC
            }
        builder.addNetworkInterceptor(httpLoggingInterceptor)

        builder.addInterceptor(CloudflareInterceptor(cookieStore))
        // First, so it also runs interceptors extensions add later through newBuilder().
        builder.interceptors().add(0, NativeHttp.interceptor)
        return builder.build()
    }

    private companion object {
        const val DEFAULT_USER_AGENT =
            "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
                "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
    }
}
