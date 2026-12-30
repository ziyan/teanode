package com.teanode.app.coding

import android.text.format.DateUtils
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.AccountTree
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.feed.feedEpochMS
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.ui.components.ConfirmationDialog
import com.teanode.app.ui.components.openWebPage
import com.teanode.app.ui.components.relativeTimeText
import com.teanode.kit.coding.CodingAssignment
import com.teanode.kit.coding.TeamFactRow
import com.teanode.kit.coding.TeamQuestion
import com.teanode.kit.coding.TeamSession
import com.teanode.kit.coding.answerCodingQuestion
import com.teanode.kit.coding.answerProjectQuestion
import com.teanode.kit.coding.cancelCodingAssignment
import com.teanode.kit.coding.clearCodingGoal
import com.teanode.kit.coding.postponeProjectQuestion
import com.teanode.kit.coding.retireCodingSession
import kotlin.math.roundToInt

// The pieces the team's screen and a project's screen are drawn from.

/** A moment near now, short enough for a line of a list. */
@Composable
internal fun shortMomentText(moment: String): String {
    val epochMS = feedEpochMS(moment) ?: return ""
    val isSoon = kotlin.math.abs(epochMS - System.currentTimeMillis()) < 6 * DateUtils.DAY_IN_MILLIS
    val dayFlags = if (isSoon) DateUtils.FORMAT_SHOW_WEEKDAY else DateUtils.FORMAT_SHOW_DATE
    return DateUtils.formatDateTime(LocalContext.current, epochMS, dayFlags or DateUtils.FORMAT_SHOW_TIME or DateUtils.FORMAT_ABBREV_ALL)
}

/** A moment gone by, as the rest of the app says it: "2 hours ago". */
@Composable
internal fun agoText(moment: String?): String = moment?.let { text -> feedEpochMS(text) }?.let { epochMS -> relativeTimeText(epochMS) }.orEmpty()

@Composable
internal fun mutedColor() = MaterialTheme.colorScheme.onSurfaceVariant

@Composable
internal fun MutedText(text: String, modifier: Modifier = Modifier, maxLines: Int = Int.MAX_VALUE) {
    Text(text, modifier, style = MaterialTheme.typography.bodySmall, color = mutedColor(), maxLines = maxLines, overflow = TextOverflow.Ellipsis)
}

@Composable
internal fun WarningText(text: String, modifier: Modifier = Modifier) {
    Text(text, modifier, style = MaterialTheme.typography.bodyMedium, color = askingColor)
}

/** One card of the team, with its heading when it has one. */
@Composable
internal fun TeamCard(title: String? = null, content: @Composable ColumnScope.() -> Unit) {
    Card(
        Modifier.fillMaxWidth().padding(vertical = 6.dp),
        shape = RectangleShape,
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
    ) {
        Column(Modifier.fillMaxWidth().padding(vertical = 8.dp)) {
            if (title != null) {
                Text(title, Modifier.semantics { heading() }.padding(horizontal = 16.dp, vertical = 8.dp), style = MaterialTheme.typography.titleMedium)
            }
            content()
        }
    }
}

/** Figures a project's own sessions published, shown as they are. */
@Composable
internal fun TeamFactRows(factRows: List<TeamFactRow>) {
    factRows.forEach { row ->
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 2.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(row.factLabel, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, color = mutedColor())
            Text(row.factValue, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
        }
    }
}

/** A project's size in a line: its sessions and how many work. */
@Composable
internal fun sessionCountsText(sessions: List<TeamSession>): String {
    val workingCount = sessions.count { session -> session.herdrSessionState == "working" }
    val count = pluralStringResource(R.plurals.coding_team_session_count, sessions.size, sessions.size)
    return if (workingCount > 0) count + " · " + stringResource(R.string.coding_working_count, workingCount) else count
}

/** How many need a look, null when none does. */
@Composable
internal fun attentionCountText(sessions: List<TeamSession>): String? {
    val count = sessions.count { session -> session.teamAttention.isNotEmpty() }
    return if (count > 0) pluralStringResource(R.plurals.coding_team_need_look, count, count) else null
}

@Composable
private fun TeamStateTag(herdrSessionState: String) {
    when (herdrSessionState) {
        "asking" -> Tag(stringResource(R.string.coding_state_asking), askingColor, isFilled = true)
        "working" -> Tag(stringResource(R.string.coding_state_working), MaterialTheme.colorScheme.primary, isFilled = true)
        "idle" -> Tag(stringResource(R.string.coding_state_idle), mutedColor(), isFilled = false)
        // A state this app does not know is shown as sent.
        else -> Tag(herdrSessionState, mutedColor(), isFilled = false)
    }
}

private val attentionWords = mapOf(
    "asking" to R.string.coding_team_attention_asking,
    "goal_failed" to R.string.coding_team_attention_goal_failed,
    "idle_with_goal" to R.string.coding_team_attention_idle_with_goal,
    "silent" to R.string.coding_team_attention_silent,
    "forgotten" to R.string.coding_team_attention_forgotten,
    "changes_merged" to R.string.coding_team_attention_changes_merged,
)

/** How far a session says it is, read out as one. */
@Composable
private fun SessionProgress(fraction: Float, progressText: String) {
    val percentText = "${(fraction * 100).roundToInt()}%"
    val description = stringResource(R.string.coding_team_progress, listOf(percentText, progressText).filter { part -> part.isNotEmpty() }.joinToString(", "))
    Column(Modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = description }, verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            LinearProgressIndicator(progress = { fraction }, modifier = Modifier.weight(1f), drawStopIndicator = {})
            MutedText(percentText)
        }
        if (progressText.isNotEmpty()) MutedText(progressText)
    }
}

/** What a session gets next, or why it could not be given. */
@Composable
private fun NextWork(assignment: CodingAssignment) {
    val words = when (assignment.assignmentStatus) {
        "waiting_for_idle" -> stringResource(R.string.coding_team_next_work, assignment.workText)
        "waiting_for_handoff" -> stringResource(R.string.coding_team_next_after_note, assignment.sourcePaneName, assignment.workText)
        "retire_failed" -> stringResource(R.string.coding_team_assignment_retire_failed, assignment.paneName)
        else -> stringResource(R.string.coding_team_assignment_failed, assignment.workText)
    }
    if (assignment.isFailed) {
        WarningText(listOf(words, assignment.failureText).filter { part -> part.isNotEmpty() }.joinToString(" · "))
    } else {
        Text(words, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
    }
}

/** All of what a session is given next, and the way to take it back. */
@Composable
private fun NextWorkDialog(assignments: List<CodingAssignment>, actions: TeamActions, onDismiss: () -> Unit) {
    val connection = LocalConnection.current
    val failedText = stringResource(R.string.coding_team_cancel_failed)
    val canceledText = stringResource(R.string.coding_team_canceled)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.coding_team_what_is_next)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                assignments.forEach { assignment ->
                    if (assignment.taskName.isNotEmpty()) Text(assignment.taskName, style = MaterialTheme.typography.titleSmall)
                    listOf(assignment.goalText, assignment.instructionText).filter { part -> part.isNotEmpty() }.forEach { part -> Text(part) }
                    OutlinedButton(onClick = { onDismiss(); actions.run(failedText) { connection.cancelCodingAssignment(assignment.id); canceledText } }) {
                        Text(stringResource(R.string.coding_team_take_back), color = MaterialTheme.colorScheme.error)
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.common_done)) } },
    )
}

/** One session of the team: its task, what it says, why it needs a look, and what it runs. It opens the session. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun TeamSessionRow(
    session: TeamSession, observedAt: String, actions: TeamActions, assignments: List<CodingAssignment> = emptyList(), canRetire: Boolean = false,
) {
    val waitingWork = assignments.filter { assignment -> !assignment.isFailed }
    var isNextShown by remember { mutableStateOf(false) }
    var isRetireAsked by remember { mutableStateOf(false) }
    var isMenuOpen by remember { mutableStateOf(false) }
    val navigator = LocalAppNavigator.current
    val connection = LocalConnection.current
    val failedText = stringResource(R.string.coding_team_assign_failed)
    Column(
        Modifier.fillMaxWidth().clickable(role = Role.Button) { navigator.navigate(codingSessionRoute(session.computerName, session.paneId)) }
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(session.sessionName, Modifier.weight(1f), style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (session.isLead) Tag(stringResource(R.string.coding_team_lead), MaterialTheme.colorScheme.tertiary, isFilled = true)
            TeamStateTag(session.herdrSessionState)
            IconButton(onClick = { isMenuOpen = true }, modifier = Modifier.testTag("coding-session-actions-${session.sessionKey}")) {
                Icon(Icons.Outlined.MoreVert, stringResource(R.string.coding_actions))
            }
            DropdownMenu(isMenuOpen, onDismissRequest = { isMenuOpen = false }) {
                if (waitingWork.isNotEmpty()) {
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_what_is_next)) }, onClick = { isMenuOpen = false; isNextShown = true })
                }
                DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_assign_work)) }, onClick = { isMenuOpen = false; navigator.navigate(codingAssignRoute(targetKey = session.sessionKey)) })
                DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_hand_off)) }, onClick = { isMenuOpen = false; navigator.navigate(codingAssignRoute(isHandoff = true, accountKey = session.accountKey, sourceKey = session.sessionKey)) })
                if (session.goalText.isNotEmpty()) DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_clear_goal)) },
                    onClick = { isMenuOpen = false; actions.run(failedText) { connection.clearCodingGoal(session); "" } })
                if (canRetire && !session.isLead && session.retiringAssignmentId.isEmpty()) {
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_retire)) }, onClick = { isMenuOpen = false; isRetireAsked = true })
                }
                if (session.runningSubagentCount > 0) DropdownMenuItem(text = { Text(pluralStringResource(R.plurals.coding_agents_count, session.runningSubagentCount, session.runningSubagentCount)) },
                    onClick = { isMenuOpen = false; navigator.navigate(codingAgentsRoute(session.computerName, session.paneId)) })
            }
        }
        MutedText(listOf(session.codingAgentName, session.computerName, session.paneName).filter { part -> part.isNotEmpty() }.joinToString(" · "), maxLines = 1)
        if (session.goalText.isNotEmpty()) MutedText(stringResource(R.string.coding_team_goal) + ": " + session.goalText, maxLines = 2)
        if (session.openingText.isNotEmpty()) {
            Text(inlineMarkdown(session.openingText), style = MaterialTheme.typography.bodyMedium, maxLines = 3, overflow = TextOverflow.Ellipsis)
        } else {
            MutedText(stringResource(R.string.coding_team_nothing_said))
        }
        session.progressFraction?.let { fraction -> SessionProgress(fraction.coerceIn(0f, 1f), session.progressText) }
        assignments.forEach { assignment -> NextWork(assignment) }
        attentionWords[session.teamAttention]?.let { words ->
            val reason = if (session.teamAttention == "goal_failed" && session.goalReason.isNotEmpty()) ": " + session.goalReason else ""
            WarningText(stringResource(words) + reason)
        }
        if (session.runningCommandCount > 0) {
            val commands = pluralStringResource(R.plurals.coding_team_commands, session.runningCommandCount, session.runningCommandCount)
            val oldest = session.oldestCommandAt?.let(::feedEpochMS)
            val now = feedEpochMS(observedAt)
            val span = if (oldest == null || now == null) {
                null
            } else if (now - oldest < 60_000) {
                stringResource(R.string.coding_team_under_a_minute)
            } else {
                durationText(((now - oldest) / 60_000 * 60).toDouble())?.removeSuffix(" 0s")
            }
            MutedText(listOfNotNull(commands, span).joinToString(", "))
        }
        val isRetiring = session.retiringAssignmentId.isNotEmpty()
        if (isRetiring) MutedText(stringResource(R.string.coding_team_closes_once_done))
        val hasRetireButton = canRetire && !session.isLead
        if (hasRetireButton && isRetiring) {
            val keptText = stringResource(R.string.coding_team_kept_open, session.sessionName)
            val cancelFailedText = stringResource(R.string.coding_team_cancel_failed)
            OutlinedButton(onClick = { actions.run(cancelFailedText) { connection.cancelCodingAssignment(session.retiringAssignmentId); keptText } }) {
                Text(stringResource(R.string.coding_team_keep_open))
            }
        }
    }
    if (isNextShown && waitingWork.isNotEmpty()) NextWorkDialog(waitingWork, actions, onDismiss = { isNextShown = false })
    if (isRetireAsked) {
        val retiringText = stringResource(R.string.coding_team_retiring, session.sessionName)
        val retireFailedText = stringResource(R.string.coding_team_retire_failed)
        ConfirmationDialog(
            title = stringResource(R.string.coding_team_retire_title, session.sessionName), text = stringResource(R.string.coding_team_retire_message),
            confirmLabel = stringResource(R.string.coding_team_retire),
            onConfirm = { isRetireAsked = false; actions.run(retireFailedText) { connection.retireCodingSession(session); retiringText } },
            onDismiss = { isRetireAsked = false },
        )
    }
}

/** The sessions of a card, a line between each. */
@Composable
internal fun TeamSessionRows(
    sessions: List<TeamSession>, observedAt: String, actions: TeamActions, assignments: List<CodingAssignment>, canRetire: Boolean = false,
) {
    if (sessions.isEmpty()) {
        MutedText(stringResource(R.string.coding_team_no_sessions), Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
    }
    sessions.forEachIndexed { index, session ->
        if (index > 0) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
        androidx.compose.runtime.key(session.sessionKey) {
            TeamSessionRow(session, observedAt, actions, assignments.filter { assignment -> assignment.isOpen && assignment.sessionKey == session.sessionKey }, canRetire)
        }
    }
}

/** A form a session shows on its screen, which stands still until it is answered. */
@Composable
internal fun ScreenQuestionCard(session: TeamSession, actions: TeamActions) {
    val question = session.screenQuestion ?: return
    val connection = LocalConnection.current
    val navigator = LocalAppNavigator.current
    val draft = CodingTeamModel.of(connection).draft(question)
    val failedText = stringResource(R.string.coding_team_answer_failed)
    TeamCard {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            androidx.compose.runtime.key(question.questionFingerprint) {
                CodingAnswerCard(question) { options, freeText ->
                    actions.run(failedText) { draft.send { connection.answerCodingQuestion(question, options, freeText) } }
                }
            }
            OutlinedButton(onClick = { navigator.navigate(codingSessionRoute(session.computerName, session.paneId)) }) {
                Text(listOf(session.sessionName, session.computerName).joinToString(" · "), Modifier.weight(1f, fill = false), maxLines = 1, overflow = TextOverflow.Ellipsis)
                Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, Modifier.size(18.dp))
            }
        }
    }
}

/** One question of a project's list: what is asked, the answers as buttons, a reply of the person's own, or later. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun TeamQuestionCard(teamQuestion: TeamQuestion, isProjectNamed: Boolean, actions: TeamActions, onAnswered: () -> Unit = {}) {
    val connection = LocalConnection.current
    val question = teamQuestion.question
    val model = CodingTeamModel.of(connection)
    // Restore after process death only. A live draft may have changed on another page.
    val draft = rememberSaveable(
        model, question.id,
        saver = listSaver<CodingReplyDraft, String>(
            save = { listOf(connection.accountKey, question.id, it.text, it.isReplying.toString()) },
            restore = { (accountKey, questionId, text, isReplying) ->
                if (accountKey != connection.accountKey || questionId != question.id) null
                else model.draft(questionId) {
                    CodingReplyDraft().apply {
                        this.text = text
                        this.isReplying = isReplying.toBoolean()
                    }
                }
            },
        ),
    ) { model.draft(question.id) }
    val failedText = stringResource(R.string.coding_team_answer_failed)
    val answeredText = stringResource(R.string.coding_team_answered)
    val postponedText = stringResource(R.string.coding_team_postponed)
    fun answer(answerText: String) = actions.run(failedText, onAnswered) {
        draft.send { connection.answerProjectQuestion(question.id, answerText).deliveryText.ifEmpty { answeredText } }
    }
    TeamCard {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            CodingMarkdown(question.questionText)
            if (question.isUrgent) Tag(stringResource(R.string.coding_team_urgent), askingColor, isFilled = true)
            if (question.questionDetail.isNotEmpty()) {
                CompositionLocalProvider(LocalContentColor provides mutedColor()) { CodingMarkdown(question.questionDetail) }
            }
            val suggested = if (question.suggestedAnswer.isNotEmpty() && question.answerOptions.isNotEmpty()) {
                stringResource(R.string.coding_team_suggested, question.suggestedAnswer)
            } else {
                ""
            }
            MutedText(
                listOf(
                    teamQuestion.questionLabel,
                    if (isProjectNamed) teamQuestion.projectName else "",
                    listOf(question.askerName, question.askerComputerName).filter { part -> part.isNotEmpty() }.joinToString(", "),
                    agoText(question.createdAt),
                    suggested,
                ).filter { part -> part.isNotEmpty() }.joinToString(" · "),
            )
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                question.answerButtons.forEach { option ->
                    if (option == question.suggestedAnswer) {
                        Button(enabled = !draft.isBusy, onClick = { answer(option) }) { Text(option) }
                    } else {
                        OutlinedButton(enabled = !draft.isBusy, onClick = { answer(option) }) { Text(option) }
                    }
                }
                OutlinedButton(enabled = !draft.isBusy, onClick = { draft.isReplying = !draft.isReplying }) { Text(stringResource(R.string.coding_team_reply)) }
                OutlinedButton(enabled = !draft.isBusy, onClick = {
                    actions.run(failedText, onAnswered) {
                        draft.send(isPostponing = true) { connection.postponeProjectQuestion(question.id).deliveryText.ifEmpty { postponedText } }
                    }
                }) { Text(stringResource(R.string.coding_team_later)) }
            }
            if (draft.isReplying) {
                OutlinedTextField(
                    draft.text, { draft.text = it }, Modifier.fillMaxWidth(),
                    enabled = !draft.isBusy, placeholder = { Text(stringResource(R.string.coding_type_an_answer)) }, minLines = 2, maxLines = 6,
                )
                Button(onClick = { answer(draft.text.trim()) }, enabled = !draft.isBusy && draft.text.isNotBlank()) { Text(stringResource(R.string.coding_team_send_answer)) }
            }
        }
    }
}
