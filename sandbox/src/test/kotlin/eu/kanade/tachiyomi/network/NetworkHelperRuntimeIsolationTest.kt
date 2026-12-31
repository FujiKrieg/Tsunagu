package eu.kanade.tachiyomi.network

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import okhttp3.Cookie
import okhttp3.HttpUrl.Companion.toHttpUrl
import java.io.File
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class NetworkHelperRuntimeIsolationTest {
    @Test
    fun runtimeAndSourceCookiesAndUserAgentsAreIndependentAcrossDispatcherHops() = runBlocking {
        val root = Files.createTempDirectory("source-network-isolation").toFile()
        val helper = NetworkHelper(File(root, "cookies.json"))
        val url = "https://example.test/catalog".toHttpUrl()
        val runtimeA = ExtensionNetworkIdentity("runtime-a", 42001L)
        val runtimeB = ExtensionNetworkIdentity("runtime-b", 42001L)
        val runtimeAOtherSource = ExtensionNetworkIdentity("runtime-a", 42002L)

        fun cookie(value: String) = Cookie.Builder()
            .name("session")
            .value(value)
            .hostOnlyDomain(url.host)
            .path("/")
            .expiresAt(System.currentTimeMillis() + 60 * 60 * 1000)
            .build()

        try {
            withContext(Dispatchers.IO + ExtensionNetworkContext.element(runtimeA)) {
                assertEquals(runtimeA, ExtensionNetworkContext.currentIdentity())
                helper.cookieStore.addAll(url, listOf(cookie("a-source-42001")))
                helper.cookieStore.setUserAgent(url, "Agent-A-42001")
            }
            withContext(Dispatchers.Default + ExtensionNetworkContext.element(runtimeB)) {
                assertEquals(runtimeB, ExtensionNetworkContext.currentIdentity())
                assertTrue(helper.cookieStore.get(url).isEmpty())
                assertEquals(null, helper.cookieStore.userAgent(url))
                helper.cookieStore.addAll(url, listOf(cookie("b-source-42001")))
                helper.cookieStore.setUserAgent(url, "Agent-B-42001")
            }
            withContext(Dispatchers.IO + ExtensionNetworkContext.element(runtimeAOtherSource)) {
                assertTrue(helper.cookieStore.get(url).isEmpty())
                assertEquals(null, helper.cookieStore.userAgent(url))
            }

            withContext(Dispatchers.Default + ExtensionNetworkContext.element(runtimeA)) {
                assertEquals("a-source-42001", helper.cookieStore.get(url).single().value)
                assertEquals("Agent-A-42001", helper.cookieStore.userAgent(url))
            }
            withContext(Dispatchers.IO + ExtensionNetworkContext.element(runtimeB)) {
                assertEquals("b-source-42001", helper.cookieStore.get(url).single().value)
                assertEquals("Agent-B-42001", helper.cookieStore.userAgent(url))
            }

            // Browser-cookie compatibility has no extension identity and must
            // continue to use the untouched legacy/default store.
            assertTrue(helper.cookieStore.get(url).isEmpty())
            assertFalse(File(root, "cookies.json").exists())
        } finally {
            helper.clearRuntimeSessions("runtime-a")
            helper.clearRuntimeSessions("runtime-b")
            root.deleteRecursively()
        }
    }

    @Test
    fun clearingRuntimeSessionsClosesMemoryButKeepsItsPersistentCookieFile() = runBlocking {
        val root = Files.createTempDirectory("source-network-persistence").toFile()
        val file = File(root, "cookies.json")
        val url = "https://reader.example/chapter".toHttpUrl()
        val identity = ExtensionNetworkIdentity("runtime-persisted", 9001L)
        val helper = NetworkHelper(file)

        try {
            withContext(Dispatchers.IO + ExtensionNetworkContext.element(identity)) {
                helper.cookieStore.addAll(
                    url,
                    listOf(
                        Cookie.Builder()
                            .name("clearance")
                            .value("kept")
                            .hostOnlyDomain(url.host)
                            .path("/")
                            .expiresAt(System.currentTimeMillis() + 60 * 60 * 1000)
                            .build(),
                    ),
                )
                helper.cookieStore.setUserAgent(url, "Persisted-Agent")
            }
            val scopedFile = File(root, "runtime-sessions/runtime-persisted_source_9001/cookies.json")
            assertTrue(scopedFile.isFile, "runtime/source session must persist outside the shared legacy cookie file")

            helper.clearRuntimeSessions(identity.runtimeId)

            withContext(Dispatchers.Default + ExtensionNetworkContext.element(identity)) {
                assertEquals("kept", helper.cookieStore.get(url).single().value)
                assertEquals("Persisted-Agent", helper.cookieStore.userAgent(url))
            }
            assertTrue(scopedFile.isFile)
            assertFalse(file.exists(), "unowned legacy cookies must not be overwritten by a runtime session")
        } finally {
            helper.clearRuntimeSessions(identity.runtimeId)
            root.deleteRecursively()
        }
    }
}
