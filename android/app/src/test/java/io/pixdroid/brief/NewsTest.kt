package io.pixdroid.brief

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class NewsTest {
    private fun item(title: String, source: String, at: String, cluster: Boolean = false, link: String = "https://n.example/$title") =
        "<item><title>$title - $source</title><link>$link</link><pubDate>$at</pubDate>" +
            "<description>${if (cluster) "&lt;a href=\"https://news.google.com/stories/x\"&gt;full&lt;/a&gt;" else "x"}</description>" +
            "<source url=\"https://e.example\">$source</source></item>"

    private fun feed(vararg items: String) = parseNews("<?xml version=\"1.0\"?><rss><channel>${items.joinToString("")}</channel></rss>")

    private val today = "Mon, 28 Dec 2026 06:00:00 GMT"
    private val now = java.time.Instant.parse("2026-12-28T08:00:00Z").toEpochMilli()

    @Test
    fun readsAFeedAndRefusesAnUnsafeOne() {
        val items = feed(item("Chips - and more", "Times", today, cluster = true), item("Bad link", "Times", today, link = "http://x"))
        assertEquals(listOf(NewsItem("Chips - and more", "Times", "https://n.example/Chips - and more", now - 7_200_000, true)), items)
        assertTrue(parseNews("<!DOCTYPE rss [<!ENTITY a SYSTEM \"file:///etc/hosts\">]><rss/>").isEmpty())
        assertTrue(parseNews("<rss><channel>").isEmpty())
    }

    @Test
    fun picksTodayWidelyCoveredFirstFromEveryFeed() {
        val tech = feed(item("Old", "A", "Sat, 26 Dec 2026 06:00:00 GMT"), item("T1", "A", today), item("T2", "A", today, cluster = true))
        val politics = feed(item("t2", "B", today), item("P1", "B", today))
        assertEquals(listOf("T2", "P1", "T1"), pickNews(listOf(tech, politics), now).map { it.title })
    }

    @Test
    fun globalNewsIsEnglishAndHasNoNation() {
        val urls = newsUrls(setOf("NATION", "WORLD"), setOf("country", "global"), "IL", "he")
        assertEquals(3, urls.size)
        assertTrue(urls.any { it.endsWith("/NATION?hl=he&gl=IL&ceid=IL:he") })
        assertEquals(1, urls.count { it.endsWith("/WORLD?hl=en-US&gl=US&ceid=US:en") })
    }
}
