package com.teanode.app.coding

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.feed.feedEpochMS
import com.teanode.app.session.LocalConnection
import com.teanode.app.ui.components.TeaNodeScreen
import com.teanode.kit.coding.CodingSuggestion
import com.teanode.kit.coding.applyCodingSuggestion
import com.teanode.kit.coding.codingAgentNameOf
import com.teanode.kit.coding.freshStartCodingLead
import kotlin.math.roundToInt

@Composable
internal fun CodingSuggestionCard(projectId: String, suggestion: CodingSuggestion, actions: TeamActions) {
    val connection = LocalConnection.current
    val title = stringResource(R.string.coding_suggestion)
    val accepted = stringResource(R.string.coding_accepted)
    val dismissed = stringResource(R.string.coding_dismissed)
    val changed = stringResource(R.string.coding_suggestion_changed)
    var isSending by remember(suggestion.suggestionId) { mutableStateOf(false) }
    val buttonTitle = when (suggestion.suggestionKind) {
        "move" -> R.string.coding_move_work.takeIf { suggestion.sessionNames.isNotEmpty() }
        "open" -> R.string.coding_suggest_open
        "retire" -> R.string.coding_suggest_retire
        else -> null
    }

    fun choose(isDismissed: Boolean) {
        if (isSending) return
        isSending = true
        actions.run(title) {
            try {
                if (!connection.applyCodingSuggestion(projectId, suggestion.suggestionId, isDismissed)) changed
                else if (isDismissed) dismissed else accepted
            } finally {
                isSending = false
            }
        }
    }

    TeamCard(title) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            if (suggestion.isUrgent) WarningText(stringResource(R.string.coding_team_urgent))
            if (suggestion.suggestionKind == "none") {
                Text(stringResource(R.string.coding_suggest_none))
            } else {
                val labels = listOf(suggestion.accountLabel, suggestion.targetAccountLabel).filter { it.isNotEmpty() }
                if (labels.isNotEmpty()) Text(labels.joinToString(" → "), style = MaterialTheme.typography.titleMedium)
            }
            if (suggestion.sessionNames.isNotEmpty()) Text(suggestion.sessionNames.joinToString(", "))
            if (suggestion.waitingNames.isNotEmpty()) WarningText(stringResource(R.string.coding_suggest_waiting, suggestion.waitingNames.joinToString(", ")))
            val reset = suggestion.resetsAt
            if (suggestion.pausedNames.isNotEmpty() && reset != null) {
                Text(stringResource(R.string.coding_suggest_paused, shortMomentText(reset), suggestion.pausedNames.joinToString(", ")))
            }
            MutedText(stringResource(R.string.coding_suggest_counts, suggestion.workingCount, suggestion.idleCount, suggestion.openChangeCount, suggestion.waitingCount))
            if (reset != null) {
                val projected = suggestion.projectedAt
                if (projected != null && !suggestion.isUsedUp && feedEpochMS(projected) != feedEpochMS(reset)) {
                    MutedText(stringResource(R.string.coding_forecast_exhaustion, shortMomentText(projected), shortMomentText(reset)))
                }
                MutedText(stringResource(R.string.coding_suggest_reset, suggestion.usedPercent.roundToInt(), shortMomentText(reset)))
            }
            suggestion.targetResetsAt?.let { targetReset ->
                MutedText(stringResource(R.string.coding_after_move, suggestion.targetProjectedPercent.roundToInt(), shortMomentText(targetReset)))
            }
            if (suggestion.computerName.isNotEmpty()) {
                MutedText(listOf(codingAgentNameOf(suggestion.codingAgentKind), suggestion.computerName).filter { it.isNotEmpty() }.joinToString(" · "))
                MutedText(stringResource(R.string.coding_suggest_machine, suggestion.cpuUsedPercent.roundToInt(), suggestion.memoryUsedPercent.roundToInt(), suggestion.diskFreeGb.toInt()))
            }
            if (suggestion.isUsedUp && suggestion.suggestionKind == "move") WarningText(stringResource(R.string.coding_no_handoff))
            if (buttonTitle != null) {
                Button(onClick = { choose(false) }, enabled = !isSending) { Text(stringResource(buttonTitle)) }
            }
            if (suggestion.suggestionKind != "none") {
                TextButton(onClick = { choose(true) }, enabled = !isSending) { Text(stringResource(R.string.coding_suggest_dismiss)) }
            }
        }
    }
}

@Composable
internal fun FreshStartForm(projectId: String, notice: String, codingAgentKind: String, actions: TeamActions, close: () -> Unit) {
    val connection = LocalConnection.current
    val title = stringResource(R.string.coding_new_lead)
    val queued = stringResource(R.string.coding_fresh_queued)
    val toolNotice = when (LocalConfiguration.current.locales[0].language) {
        "zh", "ja" -> when (codingAgentKind) {
            "claude" -> stringResource(R.string.coding_fresh_claude)
            "codex" -> stringResource(R.string.coding_fresh_codex)
            else -> stringResource(R.string.coding_fresh_other, codingAgentNameOf(codingAgentKind))
        }
        else -> null
    }
    var noteText by rememberSaveable(projectId) { mutableStateOf("") }
    var isSending by remember { mutableStateOf(false) }
    BackHandler { if (!isSending) close() }
    TeaNodeScreen(title = title, onBack = { if (!isSending) close() }) { padding ->
        Column(
            Modifier.padding(padding).imePadding().verticalScroll(rememberScrollState()).padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text(stringResource(R.string.coding_fresh_hint))
            if (notice.isNotEmpty()) MutedText(toolNotice ?: notice)
            OutlinedTextField(
                noteText, { noteText = it }, Modifier.fillMaxWidth(),
                label = { Text(stringResource(R.string.coding_handoff_note)) },
                placeholder = { Text(stringResource(R.string.coding_remember)) },
                minLines = 5, maxLines = 14, enabled = !isSending,
            )
            Button(
                enabled = noteText.isNotBlank() && !isSending,
                colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error, contentColor = MaterialTheme.colorScheme.onError),
                onClick = {
                    isSending = true
                    actions.run(title, done = close) {
                        try {
                            val answer = connection.freshStartCodingLead(projectId, noteText)
                            listOf(queued, toolNotice ?: answer).joinToString(" · ")
                        } finally {
                            isSending = false
                        }
                    }
                },
            ) { Text(stringResource(R.string.coding_fresh_submit)) }
            TextButton(onClick = close, enabled = !isSending) { Text(stringResource(R.string.coding_fresh_cancel)) }
        }
    }
}
