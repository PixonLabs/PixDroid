package io.pixdroid.feature.chat.screen

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringArrayResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.pixdroid.feature.chat.R

/**
 * Shown after a thumbs-down: say what it should have done and pick what went wrong. Save teaches Pix,
 * "Send to Claude" also shares a report, and tapping outside records the rating (a written note still teaches).
 */
@Composable
fun FeedbackDialog(
    onDismiss: (reason: String, note: String) -> Unit,
    onSave: (reason: String, note: String) -> Unit,
    onSend: (reason: String, note: String, includeDebug: Boolean) -> Unit,
    debugAvailable: Boolean = false
) {
    val reasons = stringArrayResource(R.array.feedback_reasons)
    var selected by remember { mutableIntStateOf(0) }
    var note by remember { mutableStateOf("") }
    var includeDebug by remember { mutableStateOf(true) }
    AlertDialog(
        onDismissRequest = { onDismiss(reasons[selected], note) },
        title = { Text(stringResource(R.string.feedback_title)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                OutlinedTextField(
                    value = note,
                    onValueChange = { note = it },
                    label = { Text(stringResource(R.string.feedback_note)) },
                    supportingText = { Text(stringResource(R.string.feedback_note_hint)) },
                    minLines = 3,
                    modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp)
                )
                reasons.forEachIndexed { i, label ->
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.fillMaxWidth().clickable { selected = i }
                    ) {
                        RadioButton(selected = selected == i, onClick = { selected = i })
                        Text(label)
                    }
                }
                if (debugAvailable) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.fillMaxWidth().clickable { includeDebug = !includeDebug }
                    ) {
                        androidx.compose.material3.Checkbox(checked = includeDebug, onCheckedChange = { includeDebug = it })
                        Text(stringResource(R.string.feedback_include_debug))
                    }
                }
            }
        },
        confirmButton = {
            Button(onClick = { onSave(reasons[selected], note) }) { Text(stringResource(R.string.feedback_skip)) }
        },
        dismissButton = {
            TextButton(onClick = { onSend(reasons[selected], note, debugAvailable && includeDebug) }) { Text(stringResource(R.string.feedback_send)) }
        },
    )
}
