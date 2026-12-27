package io.pixdroid.prefs

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import io.pixdroid.backend.config.ConfigApiClient
import io.pixdroid.core.ui.component.GlassCard
import io.pixdroid.core.ui.component.PixScreen
import io.pixdroid.core.ui.component.SwitchRow
import io.pixdroid.core.ui.theme.TextSecondary
import io.pixdroid.core.ui.theme.TextTertiary
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.koin.compose.koinInject
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** Where the embedded backend keeps long-term memory and lessons (HOME is the app's files dir). */
private fun memoryFile(context: android.content.Context, name: String = "MEMORY.md") =
    File(context.filesDir, ".pixdroid/data/memory/$name")

/** Reads `tools.memory.learn` from the full config JSON. */
internal fun readLearn(config: JsonObject): Boolean =
    config["tools"]?.jsonObject?.get("memory")?.jsonObject?.get("learn")?.jsonPrimitive?.booleanOrNull ?: false

/** Partial config that switches learning; the backend merges it into the saved config. */
internal fun learnPatch(enabled: Boolean): JsonObject = JsonObject(
    mapOf("tools" to JsonObject(mapOf("memory" to JsonObject(mapOf("learn" to JsonPrimitive(enabled))))))
)

/**
 * What to write on Save: the [edited] text, plus the lines the backend added to the file
 * ([current]) since the screen read it ([loaded]).
 */
internal fun mergeLessons(loaded: String, current: String, edited: String): String {
    val known = (loaded.lines() + edited.lines()).map { it.trim() }.toSet()
    val added = current.lines().filter { it.trim() !in known }
    if (added.isEmpty()) return edited
    return (listOf(edited.trimEnd()).filter { it.isNotEmpty() } + added).joinToString("\n", postfix = "\n")
}

@Composable
private fun LessonsCard() {
    val context = LocalContext.current
    val api: ConfigApiClient = koinInject()
    val scope = rememberCoroutineScope()
    val file = remember { memoryFile(context, "LESSONS.md") }
    var loaded by remember { mutableStateOf(runCatching { file.readText() }.getOrDefault("")) }
    var text by remember { mutableStateOf(loaded) }
    var learn by remember { mutableStateOf<Boolean?>(null) }
    var status by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        runCatching { readLearn(api.getConfig()) }
            .onSuccess { learn = it }
            .onFailure { status = "Could not reach the backend: ${it.message}" }
    }

    GlassCard("Lessons") {
        Text(
            "Rules Pix wrote after a mistake, a correction from you or a 👎. One per line. You can fix or delete anything.",
            color = TextSecondary,
        )
        learn?.let { current ->
            SwitchRow("Learn from mistakes", "Changing it restarts the backend for a second", current, divider = false) { on ->
                learn = on
                scope.launch {
                    runCatching { api.saveConfig(learnPatch(on)) }
                        .onFailure { learn = current; status = "Could not save: ${it.message}" }
                }
            }
        }
        OutlinedTextField(
            value = text, onValueChange = { text = it },
            modifier = Modifier.fillMaxWidth().heightIn(min = 160.dp),
            placeholder = { Text("No lessons yet.") },
        )
        Button(onClick = {
            status = runCatching {
                val merged = mergeLessons(loaded, if (file.exists()) file.readText() else "", text)
                file.parentFile?.mkdirs(); file.writeText(merged)
                loaded = merged; text = merged
                "Saved."
            }.getOrElse { "Save failed: ${it.message}" }
        }) { Text("Save") }
        status?.let { Text(it, color = TextTertiary) }
    }
}

@Composable
fun MemoryScreen(onBack: () -> Unit) {
    val context = LocalContext.current
    val file = remember { memoryFile(context) }
    var text by remember { mutableStateOf(runCatching { file.readText() }.getOrDefault("")) }
    var status by remember { mutableStateOf<String?>(null) }

    PixScreen(title = "Memory", onBack = onBack) {
        GlassCard {
            Text(
                "Things I've learned about you. Ask me to \"remember\" something and it lands here. " +
                    "You can fix or delete anything.",
                color = TextSecondary,
            )
            OutlinedTextField(
                value = text, onValueChange = { text = it },
                modifier = Modifier.fillMaxWidth().heightIn(min = 240.dp),
                placeholder = { Text("Nothing remembered yet.") },
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = {
                    status = runCatching {
                        file.parentFile?.mkdirs(); file.writeText(text); "Saved."
                    }.getOrElse { "Save failed: ${it.message}" }
                }) { Text("Save") }
                OutlinedButton(onClick = {
                    status = runCatching {
                        val name = "pixdroid-memory-" + SimpleDateFormat("yyyyMMdd-HHmm", Locale.US).format(Date()) + ".md"
                        PixStorage.openOutput(context, "memory", name, "text/markdown")!!.use { it.write(text.toByteArray()) }
                        "Exported to ${PixStorage.describe(context)}/memory/$name"
                    }.getOrElse { "Export failed: ${it.message}" }
                }) { Text("Export") }
            }
            status?.let { Text(it, color = TextTertiary) }
        }
        LessonsCard()
    }
}
