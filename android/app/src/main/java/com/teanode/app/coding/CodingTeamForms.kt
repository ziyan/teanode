package com.teanode.app.coding

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowDownward
import androidx.compose.material.icons.outlined.ArrowDropDown
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Remove
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.listSaver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.ui.components.ConfirmationDialog
import com.teanode.app.ui.components.EmptyState
import com.teanode.app.ui.components.ErrorState
import com.teanode.app.ui.components.LoadingState
import com.teanode.app.ui.components.TeaNodeScreen
import com.teanode.kit.coding.CODING_QUESTIONS_SHOWN_LIMIT
import com.teanode.kit.coding.CODING_STATUS_MINUTES
import com.teanode.kit.coding.CodingProject
import com.teanode.kit.coding.CodingProjectDraft
import com.teanode.kit.coding.CodingPrompt
import com.teanode.kit.coding.CodingTeam
import com.teanode.kit.coding.CodingWorkRequest
import com.teanode.kit.coding.CodingWorkStart
import com.teanode.kit.coding.SuggestedProject
import com.teanode.kit.coding.TeamSession
import com.teanode.kit.coding.assignCodingWork
import com.teanode.kit.coding.codingLinesOf
import com.teanode.kit.coding.codingPrompts
import com.teanode.kit.coding.codingProject
import com.teanode.kit.coding.CodingProjectRead
import com.teanode.kit.coding.deleteCodingProject
import com.teanode.kit.coding.orderCodingProjects
import com.teanode.kit.coding.saveCodingProject

// The forms of the team: giving work to a session or handing it from one to another, a project's settings, the order of
// the projects, the questions one at a time and the command prompts that were answered with yes.

/** A screen that needs the team read before it can be drawn. */
@Composable
private fun TeamScreen(title: String, model: CodingTeamModel, onBack: () -> Unit, content: @Composable (CodingTeam) -> Unit) {
    val session = LocalAppSession.current
    val team = model.team
    val failure = model.loadFailure
    val actions = rememberTeamActions { model.load() }
    val readFailedText = stringResource(R.string.coding_team_read_failed)
    TeaNodeScreen(title = title, onBack = onBack) { contentPadding ->
        Box(Modifier.fillMaxSize().padding(contentPadding).imePadding()) {
            when {
                team != null -> content(team)
                failure != null -> ErrorState(session.describe(failure), onRetry = { actions.run(readFailedText) { model.load(); "" } })
                else -> LoadingState()
            }
        }
    }
}

/** A form's fields, one under another, scrolling. */
@Composable
private fun FormColumn(content: @Composable ColumnScope.() -> Unit) {
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
        content = content,
    )
}

@Composable
private fun FieldHeading(text: String) {
    Text(text, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleSmall)
}

/** A button that opens a list to choose one thing from. */
@Composable
internal fun ChoiceButton(label: String, chosenText: String, menu: @Composable ColumnScope.(close: () -> Unit) -> Unit) {
    var isOpen by remember { mutableStateOf(false) }
    Column {
        FieldHeading(label)
        Box {
            OutlinedButton(onClick = { isOpen = true }, modifier = Modifier.fillMaxWidth()) {
                Text(chosenText, Modifier.weight(1f))
                Icon(Icons.Outlined.ArrowDropDown, null)
            }
            DropdownMenu(expanded = isOpen, onDismissRequest = { isOpen = false }) { menu { isOpen = false } }
        }
    }
}

@Composable
private fun sessionWords(session: TeamSession): String {
    val stateText = when (session.herdrSessionState) {
        "asking" -> stringResource(R.string.coding_state_asking)
        "working" -> stringResource(R.string.coding_state_working)
        "idle" -> stringResource(R.string.coding_state_idle)
        else -> session.herdrSessionState
    }
    return listOf(session.sessionName, session.codingAgentName, stateText).joinToString(" · ")
}

/** Chooses one session, listed by computer. */
@Composable
private fun SessionChoice(label: String, noneText: String, sessions: List<TeamSession>, chosenKey: String, onChoose: (String) -> Unit) {
    val chosen = sessions.firstOrNull { session -> session.sessionKey == chosenKey }
    ChoiceButton(label, chosen?.let { session -> sessionWords(session) + " · " + session.computerName } ?: noneText) { close ->
        DropdownMenuItem(text = { Text(noneText) }, onClick = { close(); onChoose("") })
        sessions.map { session -> session.computerName }.distinct().sorted().forEach { computerName ->
            HorizontalDivider()
            Text(computerName, Modifier.padding(horizontal = 12.dp, vertical = 4.dp), style = MaterialTheme.typography.labelLarge, color = mutedColor())
            sessions.filter { session -> session.computerName == computerName }.forEach { session ->
                DropdownMenuItem(text = { Text(sessionWords(session)) }, onClick = { close(); onChoose(session.sessionKey) })
            }
        }
    }
}

/** A tick with what it does, the whole row pressed. */
@Composable
private fun TickRow(isTicked: Boolean, label: String, hint: String = "", onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().toggleable(isTicked, role = Role.Checkbox, onValueChange = onChange).padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Checkbox(isTicked, onCheckedChange = null, modifier = Modifier.padding(end = 12.dp))
        Column(Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.bodyLarge)
            if (hint.isNotEmpty()) MutedText(hint)
        }
    }
}

@Composable
private fun RadioRow(isChosen: Boolean, label: String, hint: String = "", onChoose: () -> Unit) {
    Row(Modifier.fillMaxWidth().selectable(isChosen, role = Role.RadioButton, onClick = onChoose).padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
        RadioButton(isChosen, onClick = null, modifier = Modifier.padding(end = 12.dp))
        Column(Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.bodyLarge)
            if (hint.isNotEmpty()) MutedText(hint)
        }
    }
}

/** How many questions show at once, one more or fewer at a press. */
@Composable
private fun ShownStepper(shown: Int, onChange: (Int) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        IconButton(onClick = { onChange(shown - 1) }, enabled = shown > 0) {
            Icon(Icons.Outlined.Remove, contentDescription = stringResource(R.string.coding_team_fewer_shown))
        }
        Text(shown.toString(), style = MaterialTheme.typography.titleMedium)
        IconButton(onClick = { onChange(shown + 1) }, enabled = shown < CODING_QUESTIONS_SHOWN_LIMIT) {
            Icon(Icons.Outlined.Add, contentDescription = stringResource(R.string.coding_team_more_shown))
        }
    }
}

/** Gives work to a session: new work, or what another session hands off. */
@Composable
fun CodingAssignScreen(isHandoffFirst: Boolean, accountKey: String, onBack: () -> Unit, initialTargetKey: String = "", initialSourceKey: String = "") {
    val connection = LocalConnection.current
    val model = rememberCodingTeamModel()
    val actions = rememberTeamActions { model.load() }
    var isHandoff by rememberSaveable { mutableStateOf(isHandoffFirst) }
    var targetKey by rememberSaveable { mutableStateOf(initialTargetKey) }
    var sourceKey by rememberSaveable { mutableStateOf(initialSourceKey) }
    var taskName by rememberSaveable { mutableStateOf("") }
    var goalText by rememberSaveable { mutableStateOf("") }
    var instructionText by rememberSaveable { mutableStateOf("") }
    var shouldReplaceGoal by rememberSaveable { mutableStateOf(false) }
    var codingWorkStart by rememberSaveable { mutableStateOf<CodingWorkStart?>(null) }
    var isSending by remember { mutableStateOf(false) }

    TeamScreen(stringResource(R.string.coding_team_assign_title), model, onBack) { team ->
        val sessions = team.allSessions
        // Handing off from a low account offers only its sessions.
        val account = team.accounts.firstOrNull { each -> each.accountKey == accountKey }
        val sources = if (account == null) sessions else sessions.filter { session -> session.accountKey == account.accountKey }
        val source = if (isHandoff) team.session(sourceKey) else null
        val request = team.session(targetKey)?.takeIf { !isHandoff || source != null }?.let { target ->
            CodingWorkRequest(target, source, taskName, goalText, instructionText, shouldReplaceGoal, codingWorkStart)
        }
        val failedText = stringResource(R.string.coding_team_assign_failed)
        val sentText = request?.let { work ->
            val from = work.source
            when {
                from != null -> stringResource(R.string.coding_team_handoff_started, from.sessionName, work.target.sessionName)
                work.target.herdrSessionState == "idle" -> stringResource(R.string.coding_team_assigned, work.target.sessionName)
                else -> stringResource(R.string.coding_team_assigned_later, work.target.sessionName)
            }
        }.orEmpty()
        FormColumn {
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                listOf(false to R.string.coding_team_new_work, true to R.string.coding_team_hand_off).forEachIndexed { index, (choice, words) ->
                    SegmentedButton(selected = isHandoff == choice, onClick = { isHandoff = choice }, shape = SegmentedButtonDefaults.itemShape(index, 2)) {
                        Text(stringResource(words))
                    }
                }
            }
            val noneText = stringResource(R.string.coding_team_choose_session)
            if (isHandoff) {
                MutedText(stringResource(R.string.coding_team_hand_off_hint))
                val fromText = account?.let { each -> stringResource(R.string.coding_team_from_on_account, each.accountName) }
                    ?: stringResource(R.string.coding_team_from_session)
                SessionChoice(fromText, noneText, sources, sourceKey) { key -> sourceKey = key }
            }
            SessionChoice(
                stringResource(if (isHandoff) R.string.coding_team_to_session else R.string.coding_team_session), noneText,
                sessions.filter { session -> !isHandoff || session.sessionKey != sourceKey }, targetKey,
            ) { key -> targetKey = key; shouldReplaceGoal = false; codingWorkStart = null }
            OutlinedTextField(
                taskName, { taskName = it }, Modifier.fillMaxWidth(), label = { Text(stringResource(R.string.coding_team_task_name)) },
                placeholder = source?.let { from -> { Text(from.sessionName) } }, singleLine = true,
            )
            if (!isHandoff) {
                OutlinedTextField(
                    goalText, { goalText = it }, Modifier.fillMaxWidth(), label = { Text(stringResource(R.string.coding_team_goal)) },
                    supportingText = { Text(stringResource(R.string.coding_team_goal_hint)) }, minLines = 2,
                )
                OutlinedTextField(
                    instructionText, { instructionText = it }, Modifier.fillMaxWidth(),
                    label = { Text(stringResource(R.string.coding_team_instruction)) }, minLines = 3,
                )
            }
            val target = team.session(targetKey)
            if (target != null && target.hasActiveGoal && (isHandoff || goalText.isNotBlank())) {
                TickRow(shouldReplaceGoal, stringResource(R.string.coding_team_replace_goal), target.goalText) { isTicked -> shouldReplaceGoal = isTicked }
            }
            if (request?.isWorkStartAsked == true) {
                Text(stringResource(R.string.coding_team_work_start), style = MaterialTheme.typography.titleSmall)
                val freshHint = if (isHandoff) R.string.coding_team_work_start_fresh_handoff_hint else R.string.coding_team_work_start_fresh_hint
                RadioRow(codingWorkStart == CodingWorkStart.FRESH, stringResource(R.string.coding_team_work_start_fresh), stringResource(freshHint)) {
                    codingWorkStart = CodingWorkStart.FRESH
                }
                RadioRow(
                    codingWorkStart == CodingWorkStart.CONTINUE, stringResource(R.string.coding_team_work_start_continue),
                    stringResource(R.string.coding_team_work_start_continue_hint),
                ) { codingWorkStart = CodingWorkStart.CONTINUE }
            }
            Button(
                onClick = {
                    val work = request ?: return@Button
                    isSending = true
                    actions.run(failedText, done = onBack) {
                        try {
                            connection.assignCodingWork(work)
                            sentText
                        } finally {
                            isSending = false
                        }
                    }
                },
                enabled = request?.canSend == true && !isSending, modifier = Modifier.fillMaxWidth(),
            ) { Text(stringResource(if (isHandoff) R.string.coding_team_hand_off else R.string.coding_team_assign)) }
        }
    }
}

private val draftSaver = listSaver<CodingProjectDraft?, Any>(
    save = { draft ->
        if (draft == null) emptyList() else listOf(
            draft.projectName, draft.projectKey, draft.matchesText, draft.leadKey, draft.isLeadKeptRunning, draft.questionAsker,
            draft.questionsShownMost, draft.commonQuestionsText, draft.statusUpdateMinutes, draft.commandPromptPolicy,
            draft.isAskingBeforeDelete, draft.isAskingBeforeSudoOrForcePush, draft.leadMessageMinutes,
        )
    },
    restore = { values ->
        CodingProjectDraft(
            values[0] as String, values[1] as String, values[2] as String, values[3] as String, values[4] as Boolean, values[5] as String,
            values[6] as Int, values[7] as String, values[8] as Int, values[9] as String, values[10] as Boolean, values[11] as Boolean, values[12] as Int,
        )
    },
)

@Composable
private fun statusMinutesText(minutes: Int): String = when {
    minutes == 0 -> stringResource(R.string.coding_team_status_never)
    minutes < 60 -> stringResource(R.string.coding_team_every_minutes, minutes)
    minutes == 60 -> stringResource(R.string.coding_team_every_hour)
    else -> stringResource(R.string.coding_team_every_hours, minutes / 60)
}

/** The settings of a project, or of a new one when [projectId] is empty. */
@Composable
fun CodingProjectSettingsScreen(projectId: String, onBack: () -> Unit, suggestedRepository: String = "") {
    val model = rememberCodingTeamModel()
    val project = model.team?.project(projectId)?.project
    val title = when {
        projectId.isEmpty() -> stringResource(R.string.coding_team_new_project)
        project != null -> stringResource(R.string.coding_team_project_settings, project.projectName)
        else -> stringResource(R.string.coding_team_settings)
    }
    TeamScreen(title, model, onBack) { team ->
        if (projectId.isNotEmpty() && project == null) {
            EmptyState(Icons.Outlined.Settings, stringResource(R.string.coding_team_project_gone))
        } else {
            ProjectForm(model, team, project, team.suggestedProjects.firstOrNull { suggested -> suggested.repositoryMatch == suggestedRepository }, onBack)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ProjectForm(model: CodingTeamModel, team: CodingTeam, project: CodingProject?, suggested: SuggestedProject?, onBack: () -> Unit) {
    val connection = LocalConnection.current
    val navigator = LocalAppNavigator.current
    val actions = rememberTeamActions { model.load() }
    var held by rememberSaveable(stateSaver = draftSaver) { mutableStateOf<CodingProjectDraft?>(null) }
    val draft = held ?: project?.let { existing -> CodingProjectDraft.of(existing) }
        ?: CodingProjectDraft(projectName = suggested?.projectName.orEmpty(), matchesText = suggested?.repositoryMatch.orEmpty())
    var isConfirmingDelete by rememberSaveable { mutableStateOf(false) }
    var isSaving by remember { mutableStateOf(false) }
    var accountSettings by remember(project?.id) { mutableStateOf<CodingProjectRead?>(null) }
    var changedAccountKeys by rememberSaveable(project?.id) { mutableStateOf<List<String>?>(null) }
    val snackbar = com.teanode.app.ui.components.LocalSnackbar.current
    val session = LocalAppSession.current
    LaunchedEffect(connection, project?.id) {
        if (project == null) return@LaunchedEffect
        try {
            accountSettings = connection.codingProject(project.id, null, isKeptWorkEnough = true)
        } catch (cancelled: kotlinx.coroutines.CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            snackbar.showProblem(session.describe(error))
        }
    }
    val sessions = team.allSessions
    val lead = team.session(draft.leadKey)
    val savedText = stringResource(R.string.coding_team_project_saved, draft.projectName.trim())
    val saveFailedText = if (project == null) stringResource(R.string.coding_team_new_project) else
        stringResource(R.string.coding_team_project_settings, project.projectName)

    FormColumn {
        OutlinedTextField(
            draft.projectName, { held = draft.copy(projectName = it) }, Modifier.fillMaxWidth(),
            label = { Text(stringResource(R.string.coding_team_project_name)) }, singleLine = true,
        )
        OutlinedTextField(
            draft.projectKey, { held = draft.copy(projectKey = it.uppercase()) }, Modifier.fillMaxWidth(),
            label = { Text(stringResource(R.string.coding_team_project_key)) },
            supportingText = { Text(stringResource(R.string.coding_team_project_key_hint)) }, singleLine = true,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Characters),
        )
        accountSettings?.let { settings ->
            if (settings.accountChoices.isNotEmpty()) {
                Column {
                    FieldHeading(stringResource(R.string.coding_allowed))
                    val selected = changedAccountKeys ?: settings.allowedAccountKeys
                    settings.accountChoices.forEach { choice ->
                        TickRow(choice.accountKey in selected, choice.accountLabel) { isAllowed ->
                            changedAccountKeys = if (isAllowed) selected + choice.accountKey else selected - choice.accountKey
                        }
                    }
                }
            }
        }
        OutlinedTextField(
            draft.matchesText, { held = draft.copy(matchesText = it) }, Modifier.fillMaxWidth(),
            label = { Text(stringResource(R.string.coding_team_matches)) },
            placeholder = { Text("github.com/example/website\n~/src/website") },
            supportingText = { Text(stringResource(R.string.coding_team_matches_hint)) },
            textStyle = MaterialTheme.typography.bodyMedium.copy(fontFamily = FontFamily.Monospace), minLines = 3,
        )
        val repositories = team.addableRepositories(codingLinesOf(draft.matchesText))
        if (repositories.isNotEmpty()) {
            Column {
                FieldHeading(stringResource(R.string.coding_team_add_repository))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    repositories.forEach { repository ->
                        AssistChip(
                            onClick = { held = draft.copy(matchesText = (codingLinesOf(draft.matchesText) + repository).joinToString("\n")) },
                            label = { Text(repository) }, leadingIcon = { Icon(Icons.Outlined.Add, null) },
                        )
                    }
                }
            }
        }
        if (project != null && draft.leadKey.isNotEmpty() && draft.leadKey == project.leadKey && lead == null) {
            WarningText(stringResource(R.string.coding_team_lead_gone, project.leadComputerName))
        }
        SessionChoice(stringResource(R.string.coding_team_lead), stringResource(R.string.coding_team_no_lead), sessions, draft.leadKey) { key ->
            held = draft.copy(leadKey = key)
        }
        TickRow(draft.isLeadKeptRunning, stringResource(R.string.coding_team_keep_lead), stringResource(R.string.coding_team_keep_lead_hint)) { isTicked ->
            held = draft.copy(isLeadKeptRunning = isTicked)
        }
        val interval = if (draft.leadMessageMinutes == 0) stringResource(R.string.coding_lead_immediately)
            else stringResource(R.string.coding_lead_minutes, draft.leadMessageMinutes)
        ChoiceButton(stringResource(R.string.coding_lead_messages), interval) { close ->
            listOf(0, 1, 5, 10, 15, 30, 60, 120, 240, 480, 720, 1440).forEach { minutes ->
                DropdownMenuItem(
                    text = { Text(if (minutes == 0) stringResource(R.string.coding_lead_immediately) else stringResource(R.string.coding_lead_minutes, minutes)) },
                    onClick = { close(); held = draft.copy(leadMessageMinutes = minutes) },
                )
            }
        }
        MutedText(stringResource(R.string.coding_lead_minutes_hint))
        ChoiceButton(stringResource(R.string.coding_team_status_every), statusMinutesText(draft.statusUpdateMinutes)) { close ->
            CODING_STATUS_MINUTES.forEach { minutes ->
                DropdownMenuItem(text = { Text(statusMinutesText(minutes)) }, onClick = { close(); held = draft.copy(statusUpdateMinutes = minutes) })
            }
        }
        MutedText(stringResource(R.string.coding_team_status_hint))
        Column {
            FieldHeading(stringResource(R.string.coding_team_who_may_ask))
            listOf(
                Triple("lead", R.string.coding_team_asker_lead, R.string.coding_team_asker_lead_hint),
                Triple("session", R.string.coding_team_asker_session, R.string.coding_team_asker_session_hint),
                Triple("nobody", R.string.coding_team_asker_nobody, R.string.coding_team_asker_nobody_hint),
            ).forEach { (asker, words, hint) ->
                RadioRow(draft.questionAsker == asker, stringResource(words), stringResource(hint)) { held = draft.copy(questionAsker = asker) }
            }
        }
        Column {
            FieldHeading(stringResource(R.string.coding_team_shown_at_once))
            ShownStepper(draft.questionsShownMost) { shown -> held = draft.copy(questionsShownMost = shown) }
            MutedText(stringResource(R.string.coding_team_shown_at_once_hint))
        }
        OutlinedTextField(
            draft.commonQuestionsText, { held = draft.copy(commonQuestionsText = it) }, Modifier.fillMaxWidth(),
            label = { Text(stringResource(R.string.coding_team_common_questions)) },
            supportingText = { Text(stringResource(R.string.coding_team_common_questions_hint)) }, minLines = 3,
        )
        Column {
            FieldHeading(stringResource(R.string.coding_team_command_prompts))
            RadioRow(draft.commandPromptPolicy == "ask", stringResource(R.string.coding_team_prompts_ask)) { held = draft.copy(commandPromptPolicy = "ask") }
            RadioRow(
                draft.commandPromptPolicy == "always_yes", stringResource(R.string.coding_team_prompts_yes),
                stringResource(R.string.coding_team_prompts_yes_hint),
            ) { held = draft.copy(commandPromptPolicy = "always_yes") }
            if (draft.commandPromptPolicy == "always_yes") {
                Column(Modifier.padding(start = 32.dp)) {
                    TickRow(draft.isAskingBeforeDelete, stringResource(R.string.coding_team_ask_before_delete)) { isTicked ->
                        held = draft.copy(isAskingBeforeDelete = isTicked)
                    }
                    TickRow(draft.isAskingBeforeSudoOrForcePush, stringResource(R.string.coding_team_ask_before_sudo)) { isTicked ->
                        held = draft.copy(isAskingBeforeSudoOrForcePush = isTicked)
                    }
                    MutedText(stringResource(R.string.coding_team_best_effort))
                }
            }
            if (project != null) {
                OutlinedButton(onClick = { navigator.navigate(codingPromptsRoute(project.id)) }) { Text(stringResource(R.string.coding_team_see_prompts)) }
            }
        }
        Button(
            onClick = {
                isSaving = true
                actions.run(saveFailedText, done = onBack) {
                    try {
                        val selected = changedAccountKeys?.takeUnless { keys -> keys.toSet() == accountSettings?.allowedAccountKeys?.toSet() }
                        connection.saveCodingProject(draft.changes(project, lead, selected))
                        savedText
                    } finally {
                        isSaving = false
                    }
                }
            },
            enabled = draft.projectName.isNotBlank() && !isSaving, modifier = Modifier.fillMaxWidth(),
        ) { Text(stringResource(if (project == null) R.string.coding_team_create else R.string.coding_team_save)) }
        if (project != null) {
            OutlinedButton(onClick = { isConfirmingDelete = true }, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(R.string.coding_team_delete), color = MaterialTheme.colorScheme.error)
            }
        }
    }

    if (isConfirmingDelete && project != null) {
        val deletedText = stringResource(R.string.coding_team_project_deleted, project.projectName)
        val deleteTitle = stringResource(R.string.coding_team_delete_project_title, project.projectName)
        ConfirmationDialog(
            title = deleteTitle, text = stringResource(R.string.coding_team_delete_project_body),
            confirmLabel = stringResource(R.string.coding_team_delete), isDestructive = true,
            onConfirm = {
                isConfirmingDelete = false
                actions.run(deleteTitle, done = onBack) {
                    connection.deleteCodingProject(project.id)
                    model.deletedProjectIds.add(project.id)
                    deletedText
                }
            },
            onDismiss = { isConfirmingDelete = false },
        )
    }
}

/** The order of the projects, which is whose questions come first, and how many of each project's questions show at once. */
@Composable
fun CodingProjectsScreen(onBack: () -> Unit) {
    val connection = LocalConnection.current
    val navigator = LocalAppNavigator.current
    val model = rememberCodingTeamModel()
    val actions = rememberTeamActions { model.load() }
    // The order and the numbers as changed here, "id=shown" one after another; empty until something is changed.
    var held by rememberSaveable { mutableStateOf("") }
    TeamScreen(stringResource(R.string.coding_team_projects), model, onBack) { team ->
        val changed = held.split(",").filter { each -> each.isNotEmpty() }.map { each -> each.substringBefore('=') to each.substringAfter('=').toInt() }
        // A project made or deleted since the change is added or left out.
        val kept = changed.filter { (id, _) -> team.project(id) != null }
        val rows = kept + team.projects.filter { project -> kept.none { (id, _) -> id == project.id } }
            .map { project -> project.id to project.project.questionsShownMost }
        fun keep(next: List<Pair<String, Int>>) {
            held = next.joinToString(",") { (id, shown) -> "$id=$shown" }
        }
        fun move(index: Int, by: Int) = keep(rows.toMutableList().apply { add(index + by, removeAt(index)) })
        val savedText = stringResource(R.string.coding_team_order_saved)
        val title = stringResource(R.string.coding_team_edit_projects)
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
            item { MutedText(stringResource(R.string.coding_team_projects_hint), Modifier.padding(16.dp, 8.dp)) }
            itemsIndexed(rows, key = { _, row -> row.first }) { index, (id, shown) ->
                val teamProject = team.project(id) ?: return@itemsIndexed
                val name = teamProject.project.projectName
                Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(name, style = MaterialTheme.typography.titleSmall)
                            MutedText(teamProject.project.projectKey)
                        }
                        IconButton(onClick = { move(index, -1) }, enabled = index > 0) {
                            Icon(Icons.Outlined.ArrowUpward, contentDescription = "$name: " + stringResource(R.string.coding_team_move_up))
                        }
                        IconButton(onClick = { move(index, 1) }, enabled = index < rows.size - 1) {
                            Icon(Icons.Outlined.ArrowDownward, contentDescription = "$name: " + stringResource(R.string.coding_team_move_down))
                        }
                        IconButton(onClick = { navigator.navigate(codingProjectSettingsRoute(id)) }) {
                            Icon(Icons.Outlined.Settings, contentDescription = "$name: " + stringResource(R.string.coding_team_settings))
                        }
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(stringResource(R.string.coding_team_shown), style = MaterialTheme.typography.bodyMedium)
                        ShownStepper(shown) { next -> keep(rows.toMutableList().apply { set(index, id to next) }) }
                        MutedText(stringResource(R.string.coding_team_held_back) + ": " + teamProject.laterQuestionCount)
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }
            item {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(
                        onClick = {
                            actions.run(title, done = onBack) {
                                rows.forEach { (id, shown) ->
                                    if (team.project(id)?.project?.questionsShownMost != shown) {
                                        connection.saveCodingProject(
                                            mapOf("project" to kotlinx.serialization.json.JsonPrimitive(id), "questionsShownMost" to kotlinx.serialization.json.JsonPrimitive(shown)),
                                        )
                                    }
                                }
                                val order = rows.map { row -> row.first }
                                if (order != team.projects.map { project -> project.id }) connection.orderCodingProjects(order)
                                savedText
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text(stringResource(R.string.coding_team_save)) }
                    OutlinedButton(onClick = { navigator.navigate(codingProjectSettingsRoute("")) }, modifier = Modifier.fillMaxWidth()) {
                        Text(stringResource(R.string.coding_team_new_project))
                    }
                }
            }
        }
    }
}

/** Goes through the questions that show, one at a time. */
@Composable
fun CodingOneByOneScreen(onBack: () -> Unit) {
    val model = rememberCodingTeamModel()
    val actions = rememberTeamActions { model.load() }
    // The ones dealt with here, which the next read of the team may still have.
    var doneIds by rememberSaveable { mutableStateOf("") }
    PollWhileVisible(model) { model.load() }
    val questions = model.team?.shownQuestions.orEmpty().filter { question -> question.id !in doneIds.split(",") }
    val title = when {
        model.team == null -> stringResource(R.string.coding_team_one_by_one)
        questions.isEmpty() -> stringResource(R.string.coding_team_all_answered)
        else -> stringResource(R.string.coding_team_left_to_answer, questions.size)
    }
    TeamScreen(title, model, onBack) {
        val current = questions.firstOrNull()
        if (current == null) {
            EmptyState(Icons.Outlined.Settings, stringResource(R.string.coding_team_all_answered))
        } else {
            FormColumn {
                androidx.compose.runtime.key(current.id) {
                    TeamQuestionCard(current, isProjectNamed = true, actions) { doneIds = "$doneIds,${current.id}" }
                }
            }
        }
    }
}

private const val PROMPTS_PER_PAGE = 25

/** The permission prompts that were answered with yes for a project, the newest first. */
@Composable
fun CodingPromptsScreen(projectId: String, onBack: () -> Unit) {
    val connection = LocalConnection.current
    val session = LocalAppSession.current
    val model = rememberCodingTeamModel()
    var prompts by remember { mutableStateOf<List<CodingPrompt>>(emptyList()) }
    var totalCount by remember { mutableStateOf<Int?>(null) }
    var failureText by remember { mutableStateOf<String?>(null) }
    var wantedCount by remember { mutableStateOf(PROMPTS_PER_PAGE) }
    val listState = rememberLazyListState()

    LaunchedEffect(projectId, wantedCount) {
        try {
            val page = connection.codingPrompts(projectId, PROMPTS_PER_PAGE, prompts.size)
            prompts = prompts + page.prompts
            totalCount = page.totalCount
        } catch (cancelled: kotlinx.coroutines.CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            failureText = session.describe(error)
        }
    }
    val name = model.team?.project(projectId)?.project?.projectName.orEmpty()
    TeaNodeScreen(title = stringResource(R.string.coding_team_prompts_title, name), onBack = onBack) { contentPadding ->
        Box(Modifier.fillMaxSize().padding(contentPadding)) {
            val failed = failureText
            when {
                totalCount == null && failed != null -> ErrorState(failed, onRetry = { failureText = null; wantedCount++ })
                totalCount == null -> LoadingState()
                prompts.isEmpty() -> EmptyState(Icons.Outlined.Settings, stringResource(R.string.coding_team_no_prompts))
                else -> LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = PaddingValues(bottom = 24.dp)) {
                    itemsIndexed(prompts) { index, prompt ->
                        // The next page is read as the end of this one comes up.
                        if (index == prompts.lastIndex && prompts.size < (totalCount ?: 0)) {
                            LaunchedEffect(prompts.size) { wantedCount = prompts.size + PROMPTS_PER_PAGE }
                        }
                        Column(Modifier.fillMaxWidth().padding(16.dp, 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            MutedText(listOf(agoText(prompt.createdAt), prompt.paneName, prompt.computerName).filter { part -> part.isNotEmpty() }.joinToString(" · "))
                            SelectionContainer { Text(prompt.promptText, style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace)) }
                        }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    }
                }
            }
        }
    }
}
