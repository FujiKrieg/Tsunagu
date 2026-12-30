package tsunagu.grpc

import eu.kanade.tachiyomi.source.model.Page
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertEquals
import java.util.concurrent.ConcurrentHashMap

class PageResolutionTest {
    @Test
    fun concurrentImageResolutionPreservesTheSourcePageOrder() = runBlocking {
        val pages = listOf(Page(index = 0), Page(index = 1), Page(index = 2))
        val started = List(pages.size) { CompletableDeferred<Unit>() }
        val results = List(pages.size) { CompletableDeferred<String>() }

        val resolved = async {
            resolvePageURLs(pages) { page ->
                started[page.index].complete(Unit)
                results[page.index].await()
            }
        }

        // All three source pages may resolve concurrently, but finish in a
        // deliberately different order from the source list.
        withTimeout(5_000) { started.awaitAll() }
        results[2].complete("third-page")
        results[0].complete("first-page")
        results[1].complete("second-page")

        assertEquals(
            listOf("first-page", "second-page", "third-page"),
            resolved.await(),
        )
    }

    @Test
    fun aPageWithAnExistingImageUrlKeepsItsOriginalPosition() = runBlocking {
        val pages = listOf(
            Page(index = 0),
            Page(index = 1, imageUrl = "https://example.test/page-2"),
            Page(index = 2),
        )
        val resolvedIndexes = ConcurrentHashMap.newKeySet<Int>()

        val resolved = resolvePageURLs(pages) { page ->
            resolvedIndexes.add(page.index)
            "resolved-page-${page.index + 1}"
        }

        assertEquals(
            listOf(
                "resolved-page-1",
                "https://example.test/page-2",
                "resolved-page-3",
            ),
            resolved,
        )
        assertEquals(setOf(0, 2), resolvedIndexes)
    }
}
