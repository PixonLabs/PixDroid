package io.pixdroid.prefs

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import io.pixdroid.account.UserSpace
import io.pixdroid.brief.Holding
import io.pixdroid.brief.NEWS_TOPICS
import io.pixdroid.brief.changeText
import io.pixdroid.brief.countryLanguage
import io.pixdroid.brief.loadInvestments
import io.pixdroid.brief.newsCountry
import io.pixdroid.brief.normalizeSymbol
import io.pixdroid.brief.priceText
import io.pixdroid.core.ui.component.ChoiceRow
import io.pixdroid.core.ui.component.PlainRow
import io.pixdroid.core.ui.component.SettingsGroup
import io.pixdroid.core.ui.theme.TextSecondary
import io.pixdroid.google.GoogleAccount
import io.pixdroid.widget.refreshWidgets
import java.util.Locale

/** The news and investments of the daily brief. */
@Composable
internal fun FeedsSettings(prefs: PixPrefs, onOpenSection: (String) -> Unit) {
    val context = LocalContext.current
    var symbols by remember { mutableStateOf(prefs.investments) }
    var quotes by remember { mutableStateOf<Map<String, Holding>?>(null) }
    var note by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var adding by remember { mutableStateOf(false) }
    // Above zero asks for fresh prices.
    var reload by remember { mutableIntStateOf(0) }
    var consent by remember { mutableStateOf<android.app.PendingIntent?>(null) }
    val email = remember { UserSpace.of(context).email() }

    LaunchedEffect(reload) {
        quotes = null
        val (holdings, why) = loadInvestments(context, force = reload > 0, waitMs = 30_000)
        quotes = holdings.associateBy { it.symbol }
        note = why
        if (reload > 0) refreshWidgets(context)
    }
    LaunchedEffect(reload) {
        if (email != null) GoogleAccount.authorize(context, email, listOf("drive_write"))
            .addOnSuccessListener { consent = if (it.hasResolution()) it.pendingIntent else null }
    }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.StartIntentSenderForResult()) { reload++ }

    SettingsGroup("News") {
        PlainRow(
            "News preferences", NEWS_TOPICS.filter { it.first in prefs.briefNewsTopics }.joinToString { it.second },
            divider = false, onClick = { onOpenSection("brief_news") },
        )
    }
    SettingsGroup("Investments") {
        symbols.forEachIndexed { i, symbol ->
            val h = quotes?.get(symbol)
            val price = h?.price
            val line = when {
                quotes == null -> "Checking…"
                price != null -> listOfNotNull(h.name.ifBlank { null }, priceText(price, h.currency), changeText(h.change)).joinToString(" · ")
                note == null -> "Not found on Google Finance"
                else -> null
            }
            PlainRow(symbol, line, divider = i > 0) {
                TextButton(onClick = {
                    symbols = symbols - symbol; prefs.investments = symbols
                    refreshWidgets(context)
                }) { Text("Remove") }
            }
        }
        PlainRow("Add an investment", divider = symbols.isNotEmpty(), onClick = { adding = true })
        if (email == null) PlainRow("Sign in with Google", "Needed to see prices", onClick = { onOpenSection("accounts") })
        consent?.let { intent ->
            PlainRow("Allow Google Drive", "Needed to see prices", onClick = { launcher.launch(IntentSenderRequest.Builder(intent.intentSender).build()) })
        }
    }
    (error ?: note)?.let { Text(it, color = TextSecondary) }
    Note("Prices come from Google Finance through a temporary sheet in your Google Drive, deleted right after. They can be 20 minutes late.")

    if (adding) TextDialog("Add an investment", "TEVA:TLV, AAPL, BTC-USD or a Google Finance link", max = 200, onDismiss = { adding = false }) { value, _ ->
        val symbol = normalizeSymbol(value)
        error = if (symbol == null) "“$value” isn't a symbol. Use one like TEVA:TLV, AAPL or BTC-USD, or paste a Google Finance link." else null
        if (symbol != null && symbol !in symbols) {
            symbols = symbols + symbol; prefs.investments = symbols
            reload++
        }
    }
}

/** Which news the daily brief shows, from where and in which language. */
@Composable
internal fun NewsSettings(prefs: PixPrefs) {
    val context = LocalContext.current
    var topics by remember { mutableStateOf(prefs.briefNewsTopics) }
    var places by remember { mutableStateOf(prefs.briefNewsPlaces) }
    var local by remember { mutableStateOf(prefs.briefNewsLocal) }
    var picking by remember { mutableStateOf<String?>(null) }
    val country = remember { newsCountry(context) }
    val language = remember { countryLanguage(country) }
    val placeNames = listOf("country" to "My country (${Locale("", country).getDisplayCountry(Locale.ENGLISH)})", "global" to "Global")

    SettingsGroup {
        PlainRow("Categories", NEWS_TOPICS.filter { it.first in topics }.joinToString { it.second }, divider = false, onClick = { picking = "topics" })
        PlainRow("From", placeNames.filter { it.first in places }.joinToString { it.second }, onClick = { picking = "places" })
        if (language != "en") ChoiceRow(
            "Language", listOf("en" to "English", "local" to Locale(language).getDisplayLanguage(Locale.ENGLISH)), if (local) "local" else "en",
        ) { local = it == "local"; prefs.briefNewsLocal = local; refreshWidgets(context) }
    }
    Note("Headlines come from Google News. The global edition is always in English.")

    // At least one of each stays chosen.
    when (picking) {
        "topics" -> ChecklistDialog("Categories", NEWS_TOPICS, topics, onDismiss = { picking = null }) { id ->
            val next = if (id in topics) topics - id else topics + id
            if (next.isNotEmpty()) { topics = next; prefs.briefNewsTopics = next; refreshWidgets(context) }
        }
        "places" -> ChecklistDialog("From", placeNames, places, onDismiss = { picking = null }) { id ->
            val next = if (id in places) places - id else places + id
            if (next.isNotEmpty()) { places = next; prefs.briefNewsPlaces = next; refreshWidgets(context) }
        }
    }
}
