package io.pixdroid.brief

import android.content.Context
import android.icu.util.ULocale
import android.telephony.TelephonyManager
import io.pixdroid.prefs.PixPrefs
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.withTimeoutOrNull
import org.xml.sax.InputSource
import java.io.StringReader
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale
import javax.xml.parsers.DocumentBuilderFactory

data class NewsItem(
    val title: String,
    val source: String,
    val link: String,
    val time: Long,
    /** Google grouped it with other outlets' stories, so several of them cover it. */
    val cluster: Boolean = false,
)

/** Google News topic ids and their names, in the order they are shown. */
val NEWS_TOPICS = listOf(
    "TECHNOLOGY" to "Tech", "POLITICS" to "Politics", "BUSINESS" to "Business", "WORLD" to "World",
    "NATION" to "My country", "SCIENCE" to "Science", "HEALTH" to "Health", "SPORTS" to "Sports",
    "ENTERTAINMENT" to "Entertainment",
)
val DEFAULT_NEWS_TOPICS = setOf("TECHNOLOGY", "POLITICS", "NATION")
val DEFAULT_NEWS_PLACES = setOf("country")

/** Reads a Google News RSS feed. Empty when it is not usable. */
fun parseNews(xml: String): List<NewsItem> = try {
    // A feed never needs a DTD, and refusing one rules out entity tricks on any XML parser.
    require("<!DOCTYPE" !in xml && "<!ENTITY" !in xml)
    val items = DocumentBuilderFactory.newInstance().newDocumentBuilder()
        .parse(InputSource(StringReader(xml))).getElementsByTagName("item")
    (0 until items.length).mapNotNull { i ->
        val item = items.item(i) as org.w3c.dom.Element
        fun text(tag: String) = item.getElementsByTagName(tag).item(0)?.textContent?.replace(Regex("\\s+"), " ")?.trim().orEmpty()
        val source = text("source")
        val title = text("title").removeSuffix(" - $source")
        val link = text("link")
        val time = runCatching { ZonedDateTime.parse(text("pubDate"), DateTimeFormatter.RFC_1123_DATE_TIME).toInstant().toEpochMilli() }.getOrNull()
        if (title.isEmpty() || !link.startsWith("https://") || time == null) null
        else NewsItem(title, source, link, time, "news.google.com/stories/" in text("description"))
    }
} catch (_: Exception) {
    emptyList()
}

/** The last day's headlines, widely covered ones first, taken in turn from each feed. */
fun pickNews(feeds: List<List<NewsItem>>, now: Long, max: Int = 5): List<NewsItem> {
    val queues = feeds.map { feed -> ArrayDeque(feed.filter { it.time >= now - 24 * 3600_000L }.sortedByDescending { it.cluster }) }
    val seen = HashSet<String>()
    val out = ArrayList<NewsItem>()
    while (out.size < max && queues.any { it.isNotEmpty() }) {
        for (q in queues) {
            if (out.size >= max) break
            while (q.isNotEmpty()) {
                val item = q.removeFirst()
                val title = item.title.lowercase()
                if (title in seen || item.link in seen) continue
                seen += title
                seen += item.link
                out += item
                break
            }
        }
    }
    return out
}

/** The feeds to ask for. [language] is the country edition's language; the global edition is always English. */
fun newsUrls(topics: Set<String>, places: Set<String>, country: String, language: String): List<String> {
    fun url(topic: String, hl: String, cc: String, lang: String) =
        "https://news.google.com/rss/headlines/section/topic/$topic?hl=$hl&gl=$cc&ceid=$cc:$lang"
    return NEWS_TOPICS.map { it.first }.filter { it in topics }.flatMap { topic ->
        listOfNotNull(
            if ("country" in places) url(topic, if (language == "en") "en-$country" else language, country, language) else null,
            if ("global" in places) url(if (topic == "NATION") "WORLD" else topic, "en-US", "US", "en") else null,
        )
    }.distinct()
}

/** The SIM's country, else the network's, else the phone's region setting. */
fun newsCountry(context: Context): String {
    val tm = context.getSystemService(TelephonyManager::class.java)
    return listOf(tm?.simCountryIso, tm?.networkCountryIso, Locale.getDefault().country)
        .firstOrNull { it != null && it.matches(Regex("[A-Za-z]{2}")) }?.uppercase(Locale.ROOT) ?: "US"
}

fun countryLanguage(country: String): String = ULocale.addLikelySubtags(ULocale("und_$country")).language.ifEmpty { "en" }

/** The headlines for the chosen categories, and a line to show when there is nothing to fetch them from. */
suspend fun loadNews(context: Context, force: Boolean = false, max: Int = 5): Pair<List<NewsItem>, String?> {
    val prefs = PixPrefs.from(context)
    val country = newsCountry(context)
    val urls = newsUrls(prefs.briefNewsTopics, prefs.briefNewsPlaces, country, if (prefs.briefNewsLocal) countryLanguage(country) else "en")
    // A blocking fetch can't be cancelled, so it runs outside the caller and is only waited for.
    val jobs = urls.map { url -> feedScope.async { BriefRepository.fetchText(url, url, fresh = force)?.let(::parseNews).orEmpty() } }
    withTimeoutOrNull(FEED_WAIT_MS) { jobs.awaitAll() }
    val feeds = jobs.map { if (it.isCompleted) it.await() else emptyList() }
    val note = if (feeds.all { it.isEmpty() }) "News is offline right now." else null
    return pickNews(feeds, System.currentTimeMillis(), max) to note
}

/** "3h ago", "12m ago". */
fun ago(time: Long, now: Long): String {
    val minutes = ((now - time) / 60_000).coerceAtLeast(0)
    return if (minutes < 60) "${minutes}m ago" else "${minutes / 60}h ago"
}
