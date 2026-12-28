package io.pixdroid.brief

import android.content.Context
import io.pixdroid.AppLog
import io.pixdroid.account.UserSpace
import io.pixdroid.google.GoogleAccount
import io.pixdroid.prefs.PixPrefs
import kotlinx.coroutines.async
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.util.Currency
import java.util.Locale
import kotlin.math.abs

/** One monitored symbol as Google Finance last answered; [price] is null when it has none. */
data class Holding(val symbol: String, val name: String = "", val price: Double? = null, val change: Double? = null, val currency: String = "") {
    val label: String get() = name.ifBlank { symbol }.let { if (it.length > 24) it.take(23).trimEnd() + "…" else it }
}

private val EXCHANGES = setOf(
    "NASDAQ", "NYSE", "NYSEARCA", "NYSEAMERICAN", "BATS", "OTCMKTS", "TLV", "LON", "ETR", "FRA", "EPA", "AMS", "BIT", "BME",
    "SWX", "TYO", "HKG", "SHA", "SHE", "KRX", "NSE", "BOM", "ASX", "TSE", "CVE", "INDEXDJX", "INDEXSP", "INDEXNASDAQ",
    "INDEXTLV", "CURRENCY", "MUTF",
)
private val SYMBOL = Regex("^[A-Z0-9.]{1,15}(:[A-Z0-9.\\-_]{1,15})?$")
private val QUOTE_LINK = Regex("^(?:https?://)?(?:www\\.)?google\\.com/finance(?:/beta)?/quote/([^/?#]+)/?(?:[?#].*)?$", RegexOption.IGNORE_CASE)

/**
 * Turns what was typed or pasted into the EXCHANGE:TICKER the GOOGLEFINANCE formula takes, or null.
 * The result goes into a formula, so only [SYMBOL] may pass.
 */
fun normalizeSymbol(input: String): String? {
    var s = input.trim()
    QUOTE_LINK.find(s)?.let { s = it.groupValues[1].replace("%3A", ":", ignoreCase = true) }
    s = s.uppercase(Locale.ROOT)
    Regex("^([A-Z]{3,5})-([A-Z]{3})$").find(s)?.let { s = "CURRENCY:${it.groupValues[1]}${it.groupValues[2]}" }
    // Google Finance pages write TICKER:EXCHANGE; the formula wants it the other way round.
    val parts = s.split(':')
    if (parts.size == 2 && parts[1] in EXCHANGES && parts[0] !in EXCHANGES) s = "${parts[1]}:${parts[0]}"
    return s.takeIf { SYMBOL.matches(it) }
}

/** The sheet that makes Google compute the quotes. Only normalised symbols may be passed. */
fun quoteSheet(symbols: List<String>): String {
    fun cell(v: String) = "\"" + v.replace("\"", "\"\"") + "\""
    val rows = symbols.map { s ->
        fun finance(attr: String?) = "=GOOGLEFINANCE(\"$s\"" + (attr?.let { ",\"$it\"" } ?: "") + ")"
        // Currencies only have a price: the other attributes answer #N/A.
        val cells = if (s.startsWith("CURRENCY:")) listOf(s, "", finance(null), "", "")
        else listOf(s, finance("name"), finance("price"), finance("changepct"), finance("currency"))
        cells.joinToString(",", transform = ::cell)
    }
    return (listOf("symbol,name,price,changepct,currency") + rows).joinToString("\n")
}

private fun csvCells(line: String): List<String> {
    val out = ArrayList<String>()
    val cell = StringBuilder()
    var quoted = false
    var i = 0
    while (i < line.length) {
        val c = line[i]
        if (quoted && c == '"' && line.getOrNull(i + 1) == '"') { cell.append('"'); i++ }
        else if (c == '"') quoted = !quoted
        else if (c == ',' && !quoted) { out += cell.toString(); cell.clear() }
        else cell.append(c)
        i++
    }
    out += cell.toString()
    return out
}

/** Reads the exported sheet. */
fun parseHoldings(csv: String): List<Holding> = csv.lines().drop(1).filter { it.isNotBlank() }.map { line ->
    val c = csvCells(line)
    fun cell(i: Int) = c.getOrNull(i)?.trim().orEmpty().takeUnless { it.startsWith("#") || it == "Loading..." }.orEmpty()
    // shortcut: a comma-decimal account shows no price rather than a wrong one; read the sheet's locale to support it.
    fun number(i: Int) = cell(i).toDoubleOrNull()
    val symbol = cell(0)
    var name = cell(1)
    var price = number(2)
    var currency = cell(4)
    if (symbol.startsWith("CURRENCY:")) {
        val pair = symbol.substringAfter(':')
        name = pair.dropLast(3) + "/" + pair.takeLast(3)
        currency = pair.takeLast(3)
    }
    // Some exchanges quote in agorot and pence.
    val minor = mapOf("ILA" to "ILS", "GBX" to "GBP")[currency]
    if (minor != null) { price = price?.div(100); currency = minor }
    Holding(symbol, name, price, number(3), currency)
}

fun priceText(price: Double, currency: String): String {
    val symbol = runCatching { Currency.getInstance(currency).getSymbol(Locale.US) }.getOrDefault(currency)
    val number = String.format(Locale.US, if (abs(price) < 10) "%,.4f" else "%,.2f", price)
    return when {
        symbol.isEmpty() -> number
        symbol.all { it.isLetter() } -> "$symbol $number"
        else -> symbol + number
    }
}

fun changeText(change: Double?): String? {
    if (change == null) return null
    val size = String.format(Locale.US, "%.2f", abs(change))
    return when {
        size == "0.00" -> "0.00%"
        change > 0 -> "▲$size%"
        else -> "▼$size%"
    }
}

/** "Teva  ₪133.00 ▼0.97%". */
fun holdingLine(h: Holding, gap: String = "  "): String =
    h.label + gap + listOfNotNull(h.price?.let { priceText(it, h.currency) } ?: "—", changeText(h.change)).joinToString(" ")

/** The daily message's one line: the three biggest moves. Empty when nothing has a price. */
fun movesLine(holdings: List<Holding>): String = holdings.filter { it.price != null }
    .sortedByDescending { h -> h.change?.let { abs(it) } ?: -1.0 }.take(3)
    .joinToString(", ") { holdingLine(it, " ") }
    .let { if (it.isEmpty()) "" else "- Biggest moves: $it" }

const val SIGN_IN_NOTE = "Sign in with Google to see prices."
const val CONSENT_NOTE = "Allow Google Drive to see prices."

/**
 * Google Finance has no API: a temporary Google Sheet in the person's Drive computes GOOGLEFINANCE formulas,
 * is read back and deleted. A sheet read later gives stale values, so each refresh makes a new one.
 */
private object Quotes {
    private const val PREFS = "pix_brief"
    private const val CACHE_MS = 55 * 60_000L
    private const val RETRY_MS = 10 * 60_000L
    private const val NAME = "PixDroid prices (temporary)"
    private const val API = "https://www.googleapis.com"
    private val http = OkHttpClient()

    fun cached(context: Context, symbols: List<String>): List<Holding> {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val csv = sp.getString("inv_csv", null)?.takeIf { sp.getString("inv_symbols", "") == symbols.joinToString("\n") }
        return csv?.let { parse(it, symbols) } ?: symbols.map { Holding(it) }
    }

    private fun parse(csv: String, symbols: List<String>) =
        parseHoldings(csv).zip(symbols) { h, s -> h.copy(symbol = s) }

    // Locked: several widgets load at once, and only the first should make a sheet.
    @Synchronized
    fun load(context: Context, symbols: List<String>, force: Boolean): Pair<List<Holding>, String?> {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val key = symbols.joinToString("\n")
        val now = System.currentTimeMillis()
        val failed = "Couldn't update prices right now."
        if (!force && sp.getString("inv_symbols", "") == key && now - sp.getLong("inv_at", 0) < CACHE_MS) return cached(context, symbols) to null
        if (UserSpace.of(context).email() == null) return cached(context, symbols) to SIGN_IN_NOTE
        if (!force && now - sp.getLong("inv_fail_at", 0) < RETRY_MS) return cached(context, symbols) to failed
        val token = try {
            GoogleAccount.token(context, "drive_write")
        } catch (t: Throwable) {
            AppLog.add("brief", "prices: no token: ${t.message}")
            return cached(context, symbols) to if (t.message?.startsWith("Google needs your OK") == true) CONSENT_NOTE else failed
        }
        return try {
            val csv = fetch(context, token, symbols)
            sp.edit().putString("inv_csv", csv).putString("inv_symbols", key).putLong("inv_at", System.currentTimeMillis())
                .remove("inv_fail_at").apply()
            parse(csv, symbols) to null
        } catch (t: Throwable) {
            AppLog.add("brief", "prices failed: ${t.message}")
            sp.edit().putLong("inv_fail_at", now).apply()
            cached(context, symbols) to failed
        }
    }

    private fun fetch(context: Context, first: String, symbols: List<String>): String {
        var token = first
        fun call(build: Request.Builder.() -> Unit): String {
            for (attempt in 0..1) {
                val request = Request.Builder().apply(build).header("Authorization", "Bearer $token").build()
                http.newCall(request).execute().use { response ->
                    if (response.code == 401 && attempt == 0) {
                        token = GoogleAccount.token(context, "drive_write", token)
                    } else {
                        val body = response.body.string()
                        check(response.isSuccessful) { "Google Drive answered ${response.code}: ${body.take(300)}" }
                        return body
                    }
                }
            }
            error("Google Drive refused the sign-in")
        }
        try {
            val meta = JSONObject().put("name", NAME).put("mimeType", "application/vnd.google-apps.spreadsheet")
            val body = MultipartBody.Builder().setType("multipart/related".toMediaType())
                .addPart(meta.toString().toRequestBody("application/json".toMediaType()))
                .addPart(quoteSheet(symbols).toRequestBody("text/csv".toMediaType()))
                .build()
            val id = JSONObject(call { url("$API/upload/drive/v3/files?uploadType=multipart&fields=id").post(body) }).getString("id")
            fun export() = call { url("$API/drive/v3/files/$id/export?mimeType=text/csv") }
            val csv = export()
            if (parseHoldings(csv).none { it.price == null }) return csv
            // The formulas may still be loading.
            Thread.sleep(2000)
            return export()
        } finally {
            // With drive.file the app sees only its own files, so this also clears what a killed run left.
            runCatching {
                val url = "$API/drive/v3/files".toHttpUrl().newBuilder()
                    .addQueryParameter("spaces", "drive")
                    .addQueryParameter("q", "name='$NAME' and trashed=false")
                    .addQueryParameter("fields", "files(id)")
                    .build()
                val files = JSONObject(call { url(url) }).getJSONArray("files")
                for (i in 0 until files.length()) call { url("$API/drive/v3/files/${files.getJSONObject(i).getString("id")}").delete() }
            }.onFailure { AppLog.add("brief", "temporary sheet not deleted: ${it.message}") }
        }
    }
}

/** The monitored investments with their prices, and a note when they could not be refreshed. */
suspend fun loadInvestments(context: Context, force: Boolean = false, waitMs: Long = FEED_WAIT_MS): Pair<List<Holding>, String?> {
    val app = context.applicationContext
    val symbols = PixPrefs.from(app).investments
    if (symbols.isEmpty()) return emptyList<Holding>() to null
    // A blocking fetch can't be cancelled, so it runs outside the caller and fills the cache even when not waited for.
    val job = feedScope.async { Quotes.load(app, symbols, force) }
    return withTimeoutOrNull(waitMs) { job.await() } ?: (Quotes.cached(app, symbols) to "Prices are taking long. Try Refresh in a moment.")
}
