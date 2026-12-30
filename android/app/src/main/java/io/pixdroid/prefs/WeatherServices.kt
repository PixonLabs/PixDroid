package io.pixdroid.prefs

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.PasswordVisualTransformation
import io.pixdroid.backend.config.ConfigApiClient
import io.pixdroid.core.ui.component.PlainRow
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import org.koin.compose.koinInject

/** The keyed weather services, in the order the backend tries them (config tools.weather). */
internal val WEATHER_SERVICES = listOf("microsoft" to "Microsoft (Azure Maps)", "foreca" to "Foreca", "openweather" to "OpenWeather", "weatherapi" to "WeatherAPI", "visual_crossing" to "Visual Crossing", "tomorrow" to "Tomorrow.io")

private data class KeyHelp(val name: String, val url: String, val steps: String)

private val KEY_HELP = listOf(
    KeyHelp(
        "Microsoft (Azure Maps)", "https://portal.azure.com",
        "1. Sign in with a Microsoft account and start a free Azure account (it asks for a card).\n" +
            "2. Create a resource, search Azure Maps, Create, pricing tier Gen2.\n" +
            "3. Open it, then Authentication, and copy the Primary Key.",
    ),
    KeyHelp(
        "Foreca (easiest, no card)", "https://business.foreca.com/weather-api/free-weather-api",
        "1. Choose the Freemium plan and create an account.\n2. Verify your email.\n" +
            "3. Open My API, tap Add new key and copy it.",
    ),
    KeyHelp(
        "OpenWeather", "https://openweathermap.org/api/one-call-4",
        "1. Create an account.\n2. Subscribe to One Call (it asks for a card) and set the daily limit to 1,000, so it stays free.\n" +
            "3. Copy the key from API keys. It can take up to two hours to start working.",
    ),
    KeyHelp(
        "WeatherAPI (free, no card)", "https://www.weatherapi.com/signup.aspx",
        "1. Sign up with your email.\n2. Verify the email and log in.\n3. Copy the API key from your dashboard.",
    ),
    KeyHelp(
        "Visual Crossing (free)", "https://www.visualcrossing.com/sign-up",
        "1. Create a free account.\n2. Sign in and open Account.\n3. Copy the API key.",
    ),
    KeyHelp(
        "Tomorrow.io (free)", "https://app.tomorrow.io/signup",
        "1. Sign up for the free plan.\n2. Open Development, then API Keys.\n3. Copy the key.",
    ),
)

internal data class ServiceKey(val on: Boolean = true, val key: String = "")

internal fun serviceKeys(config: JsonObject): Map<String, ServiceKey> {
    val weather = (config["tools"] as? JsonObject)?.get("weather") as? JsonObject
    return WEATHER_SERVICES.associate { (id, _) ->
        val s = weather?.get(id) as? JsonObject
        id to ServiceKey((s?.get("enabled") as? JsonPrimitive)?.booleanOrNull ?: true, (s?.get("api_key") as? JsonPrimitive)?.contentOrNull.orEmpty())
    }
}

internal fun weatherPatch(services: Map<String, ServiceKey>): JsonObject = JsonObject(mapOf("tools" to JsonObject(mapOf("weather" to JsonObject(
    services.mapValues { (_, s) -> JsonObject(mapOf("enabled" to JsonPrimitive(s.on), "api_key" to JsonPrimitive(s.key.trim()))) },
)))))

/** A row on the brief settings that opens the keys and switches. Saving restarts the backend. */
@Composable
internal fun WeatherServicesRow() {
    val api: ConfigApiClient = koinInject()
    val scope = rememberCoroutineScope()
    var saved by remember { mutableStateOf<Map<String, ServiceKey>?>(null) }
    var draft by remember { mutableStateOf<Map<String, ServiceKey>?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) { saved = runCatching { serviceKeys(api.getConfig()) }.getOrNull() }
    val used = saved?.let { s -> WEATHER_SERVICES.filter { s[it.first]?.run { on && key.isNotBlank() } == true }.map { it.second } }
    PlainRow(
        "Weather services",
        error ?: used?.let { (it + "Open-Meteo").joinToString(", then ") } ?: "PixDroid is still starting",
        onClick = {
            scope.launch {
                error = null
                runCatching { serviceKeys(api.getConfig()) }.onSuccess { saved = it; draft = it }.onFailure { error = "Could not load: ${it.message}" }
            }
        },
    )
    val open = draft ?: return
    var help by remember { mutableStateOf(false) }
    val links = LocalUriHandler.current
    AlertDialog(
        onDismissRequest = { draft = null },
        title = {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Weather services", Modifier.weight(1f))
                TextButton(onClick = { help = !help }, Modifier.semantics { contentDescription = "How to get the keys" }) { Text(if (help) "Back" else "?") }
            }
        },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                if (help) {
                    KEY_HELP.forEach { h ->
                        Text(h.name, style = MaterialTheme.typography.titleSmall)
                        Text(h.steps)
                        TextButton(onClick = { runCatching { links.openUri(h.url) } }) { Text("Open sign-up page") }
                    }
                    Text("Then tap Back, paste the key and Save.")
                    return@Column
                }
                Text("Tried from the top. If none has a key or answers, Open-Meteo is used.")
                WEATHER_SERVICES.forEach { (id, name) ->
                    val s = open.getValue(id)
                    Row(
                        Modifier.fillMaxWidth().toggleable(s.on, role = Role.Switch) { draft = open + (id to s.copy(on = it)) },
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(name, Modifier.weight(1f))
                        Switch(s.on, onCheckedChange = null)
                    }
                    OutlinedTextField(
                        s.key, { draft = open + (id to s.copy(key = it)) }, label = { Text("$name key") },
                        singleLine = true, visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        },
        confirmButton = {
            TextButton(onClick = {
                draft = null
                scope.launch {
                    runCatching { api.saveConfig(weatherPatch(open)) }.onSuccess { saved = open }.onFailure { error = "Could not save: ${it.message}" }
                }
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = { draft = null }) { Text("Cancel") } },
    )
}
