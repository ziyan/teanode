package com.teanode.app.coding

import androidx.compose.foundation.clickable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.PlainTooltip
import androidx.compose.material3.TooltipBox
import androidx.compose.material3.TooltipDefaults
import androidx.compose.material3.rememberTooltipState
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.layout.width
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.foundation.shape.RoundedCornerShape
import com.teanode.app.R
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.ui.components.ErrorState
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.app.ui.components.PullToRefresh
import com.teanode.app.ui.components.TeaNodeScreen
import com.teanode.app.ui.components.openWebPage
import com.teanode.kit.coding.CodingAssignment
import com.teanode.kit.coding.CodingProjectRead
import com.teanode.kit.coding.TeamSession
import com.teanode.kit.coding.TeamWorkItem
import com.teanode.kit.coding.askCodingLead
import com.teanode.kit.coding.codingProject
import com.teanode.kit.coding.markCodingProjectLooked
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

/**
 * One project: what happened since the person last looked, what waits on them, what is left, a word with its lead, and
 * who does what.
 */
@Composable
fun CodingProjectScreen(projectId: String, onBack: () -> Unit, shouldFocusLead: Boolean = false) {
    val connection = LocalConnection.current
    val session = LocalAppSession.current
    val snackbar = LocalSnackbar.current
    val navigator = LocalAppNavigator.current
    val scope = rememberCoroutineScope()
    val model = remember(connection) { CodingTeamModel.of(connection) }
    var read by remember(projectId, connection) { mutableStateOf<CodingProjectRead?>(model.projectRead(projectId)) }
    var failureText by remember(projectId, connection) { mutableStateOf<String?>(null) }
    var isMenuOpen by remember { mutableStateOf(false) }
    var isFreshStartOpen by rememberSaveable { mutableStateOf(false) }
    remember(projectId, connection) { model.beginProjectVisit(projectId) }
    val readFailedText = stringResource(R.string.coding_team_read_failed)

    suspend fun load() {
        if (projectId in model.deletedProjectIds) return
        try {
            val answer = connection.codingProject(projectId, model.projectSinceAt(projectId), isKeptWorkEnough = true)
            read = answer
            failureText = null
            if (model.finishProjectRead(projectId, answer)) {
                // Not being able to note it is nothing to tell the person of.
                scope.launch {
                    try {
                        connection.markCodingProjectLooked(projectId)
                    } catch (cancelled: CancellationException) {
                        throw cancelled
                    } catch (_: Exception) {
                    }
                }
            }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            val described = session.describe(error)
            if (read != null && described != failureText) snackbar.showProblem("$readFailedText $described")
            failureText = described
        }
        model.load()
    }
    PollWhileVisible(projectId) { load() }
    LaunchedEffect(projectId) { if (projectId in model.deletedProjectIds) onBack() }
    val actions = rememberTeamActions { load() }
    val projectRead = read ?: model.projectRead(projectId)
    val project = projectRead?.teamProject?.project
    if (isFreshStartOpen && projectRead != null) {
        FreshStartForm(projectId, projectRead.freshStartNotice, projectRead.teamProject.lead?.codingAgentKind.orEmpty(), actions) { isFreshStartOpen = false }
        return
    }
    val projectTitle = project?.projectName ?: model.team?.project(projectId)?.project?.projectName ?: stringResource(R.string.coding_team_project_placeholder_title)

    TeaNodeScreen(
        title = projectTitle,
        onBack = onBack,
        actions = {
            if (project != null) {
                IconButton(onClick = { navigator.navigate(codingOpenRoute(projectId)) }) {
                    Icon(Icons.Outlined.Add, contentDescription = stringResource(R.string.coding_open_title))
                }
                IconButton(onClick = { isMenuOpen = true }) {
                    Icon(Icons.Outlined.MoreVert, contentDescription = stringResource(R.string.coding_actions))
                }
                DropdownMenu(isMenuOpen, onDismissRequest = { isMenuOpen = false }) {
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_assign_work)) }, onClick = { isMenuOpen = false; navigator.navigate(codingAssignRoute()) })
                    if (projectRead.teamProject.lead != null && projectRead.freshStartNotice.isNotEmpty()) {
                        DropdownMenuItem(text = { Text(stringResource(R.string.coding_new_lead)) }, onClick = {
                            isMenuOpen = false
                            isFreshStartOpen = true
                        })
                    }
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_settings)) }, onClick = { isMenuOpen = false; navigator.navigate(codingProjectSettingsRoute(projectId)) })
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_team_see_prompts)) }, onClick = { isMenuOpen = false; navigator.navigate(codingPromptsRoute(projectId)) })
                }
            }
        },
    ) { contentPadding ->
        Column(Modifier.fillMaxSize().padding(contentPadding).imePadding()) {
            when {
                projectRead != null -> PullToRefresh(onRefresh = { load() }, modifier = Modifier.fillMaxSize()) {
                    ProjectContent(projectRead, model.team?.assignments.orEmpty(), model.team?.observedAt.orEmpty(), actions, shouldFocusLead)
                }
                failureText != null -> ErrorState(
                    stringResource(R.string.coding_team_project_gone) + " " + failureText,
                    onRetry = { scope.launch { load() } },
                )
                else -> CodingProjectPlaceholder()
            }
        }
    }
}

@Composable
internal fun CodingProjectPlaceholder() {
    Column(Modifier.fillMaxSize().testTag("coding-project-placeholder").padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Box(Modifier.fillMaxWidth().height(170.dp).background(MaterialTheme.colorScheme.surfaceContainerLow, RoundedCornerShape(16.dp)))
        LinearProgressIndicator(Modifier.fillMaxWidth())
    }
}

@Composable
private fun ProjectContent(read: CodingProjectRead, assignments: List<CodingAssignment>, observedAt: String, actions: TeamActions, shouldFocusLead: Boolean) {
    val teamProject = read.teamProject
    val project = teamProject.project
    // The groups of work opened to all their items.
    var openStates by rememberSaveable { mutableStateOf("") }
    val listState = rememberLazyListState()
    val hasQuestions = teamProject.waitingCount > 0 || teamProject.laterQuestionCount > 0
    val hasWork = WORK_GROUPS.any { (state, _) -> read.items(state).isNotEmpty() } || read.workFailures.isNotEmpty()
    LaunchedEffect(shouldFocusLead, project.id) {
        if (shouldFocusLead) {
            val questionItems = if (hasQuestions) 1 + teamProject.screenQuestionSessions.size + teamProject.shownQuestions.size +
                (if (teamProject.laterQuestionCount > 0) 1 else 0) else 0
            listState.scrollToItem(2 + read.visibleSuggestions.size + (if (read.activity != null) 1 else 0) + questionItems)
        }
    }
    LazyColumn(Modifier.fillMaxSize(), state = listState, contentPadding = PaddingValues(bottom = 24.dp)) {
        item(key = "status") { CodingProjectStatus(teamProject, showNext = true, showPicture = true) }
        items(read.visibleSuggestions, key = { suggestion -> "suggestion-" + suggestion.suggestionId }) { suggestion ->
            CodingSuggestionCard(project.id, suggestion, actions)
        }
        read.activity?.let { activity -> item(key = "activity") { CodingProjectActivityGraph(activity) } }
        if (hasQuestions) {
            item(key = "waiting") {
                Text(
                    stringResource(R.string.coding_team_waiting_on_you),
                    Modifier.padding(16.dp, 8.dp).semantics { heading() }, style = MaterialTheme.typography.titleMedium,
                )
            }
            items(teamProject.screenQuestionSessions, key = { session -> "screen-${session.sessionKey}" }) { session -> ScreenQuestionCard(session, actions) }
            items(teamProject.shownQuestions, key = { question -> "question-${question.id}" }) { question ->
                TeamQuestionCard(question, isProjectNamed = false, actions)
            }
            val laterCount = teamProject.laterQuestionCount
            if (laterCount > 0) {
                item(key = "later") { MutedText(pluralStringResource(R.plurals.coding_team_later, laterCount, laterCount), Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) }
            }
        }
        item(key = "sessions") {
            TeamCard(stringResource(R.string.coding_team_sessions)) { TeamSessionRows(teamProject.sessions, observedAt, actions, assignments, canRetire = true) }
        }
        item(key = "lead") { AskLeadCard(project.id, project.commonQuestions, project.leadPaneId.isNotEmpty(), teamProject.lead, actions, shouldFocusLead) }
        item(key = "inbox") {
            val navigator = LocalAppNavigator.current
            Row(
                Modifier.fillMaxWidth().clickable(role = Role.Button) { navigator.navigate(codingInboxRoute(project.id)) }.padding(16.dp),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(stringResource(R.string.coding_lead_messages), Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                MutedText(stringResource(R.string.coding_lead_waiting_count, read.leadWaitingCount))
                Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = mutedColor())
            }
        }
        item(key = "since") { SinceCard(read) }
        if (hasWork) {
            item(key = "work") {
                WorkCard(read, openStates.split(",")) { state ->
                    val states = openStates.split(",").filter { each -> each.isNotEmpty() }
                    openStates = (if (state in states) states - state else states + state).joinToString(",")
                }
            }
        }
    }
}

@Composable
private fun SinceCard(read: CodingProjectRead) {
    val teamProject = read.teamProject
    val navigator = LocalAppNavigator.current
    val merged = read.mergedItems
    TeamCard(stringResource(R.string.coding_team_since_you_looked)) {
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            MutedText(agoText(read.sinceAt))
            val goalsMet = if (read.metGoalSessionNames.isNotEmpty()) {
                stringResource(R.string.coding_team_goals_met, read.metGoalSessionNames.joinToString(", "))
            } else {
                null
            }
            Text(
                listOfNotNull(
                    sessionCountsText(teamProject.sessions),
                    pluralStringResource(R.plurals.coding_team_merged, merged.size, merged.size),
                    goalsMet,
                ).joinToString(" · "),
                style = MaterialTheme.typography.bodyMedium,
            )
            attentionCountText(teamProject.sessions)?.let { text -> WarningText(text) }
            if (teamProject.isLeadMissing) WarningText(stringResource(R.string.coding_team_lead_missing))
        }
        if (merged.isNotEmpty()) WorkColumnTitles(areMerged = true)
        merged.forEach { item -> WorkItemRow(item) }
        TeamFactRows(teamProject.project.factRows)
        val answered = read.answeredPromptCount
        if (answered > 0) {
            Column(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                MutedText(pluralStringResource(R.plurals.coding_team_prompts_answered, answered, answered))
            }
        }
    }
}

/** This many items of a kind are listed; the rest are counted, and opened. */
private const val WORK_ITEMS_SHOWN = 8

private val WORK_GROUPS = listOf(
    "ready" to R.string.coding_ready,
    "merging" to R.string.coding_team_work_merging,
    "open" to R.string.coding_team_work_open,
    "in_work" to R.string.coding_team_work_in_work,
    "not_started" to R.string.coding_team_work_not_started,
)

/** The number's and the time's column. They grow with the size the person reads at, so a row keeps its columns. */
private const val WORK_NUMBER_WIDTH = 48
private const val WORK_TIME_WIDTH = 76

/** Text larger than this leaves the title no room beside the other columns, so they go under each other. */
private const val WORK_COLUMNS_FONT_SCALE_MOST = 1.5f

/** Lays a number, words and a time out as the columns of a table. */
@Composable
private fun WorkColumns(modifier: Modifier, number: @Composable () -> Unit, time: @Composable () -> Unit, words: @Composable () -> Unit) {
    val fontScale = LocalDensity.current.fontScale
    if (fontScale > WORK_COLUMNS_FONT_SCALE_MOST) {
        Column(modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            number()
            words()
            time()
        }
    } else {
        Row(modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Box(Modifier.width((WORK_NUMBER_WIDTH * fontScale).dp)) { number() }
            Box(Modifier.weight(1f)) { words() }
            Box(Modifier.width((WORK_TIME_WIDTH * fontScale).dp), contentAlignment = Alignment.TopEnd) { time() }
        }
    }
}

/** Names the columns above the rows of work. Read out loud a row says all of itself, so only the eyes need them. */
@Composable
private fun WorkColumnTitles(areMerged: Boolean) {
    if (LocalDensity.current.fontScale > WORK_COLUMNS_FONT_SCALE_MOST) return
    WorkColumns(
        Modifier.clearAndSetSemantics {},
        number = { MutedText(stringResource(R.string.coding_team_work_number), maxLines = 1) },
        time = { MutedText(stringResource(if (areMerged) R.string.coding_team_work_merged_at else R.string.coding_team_work_updated_at), maxLines = 1) },
        words = { MutedText(stringResource(R.string.coding_team_work_title), maxLines = 1) },
    )
}

/** One item of work, which opens in the browser when it has a page. */
@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
private fun WorkItemRow(item: TeamWorkItem) {
    val context = LocalContext.current
    val opens = if (item.itemUrl.isNotEmpty()) Modifier.clickable(role = Role.Button) { openWebPage(context, item.itemUrl) } else Modifier
    HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
    WorkColumns(
        opens,
        number = { Text(item.itemLabel, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.primary) },
        time = { Text(agoText(item.changedAt), style = MaterialTheme.typography.bodySmall, color = mutedColor(), textAlign = TextAlign.End) },
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(item.itemTitle, style = MaterialTheme.typography.bodyMedium)
            if (item.readyCommit.isNotEmpty()) {
                if (item.proofText.isNotEmpty()) MutedText(item.proofText)
                TooltipBox(
                    positionProvider = TooltipDefaults.rememberPlainTooltipPositionProvider(),
                    tooltip = { PlainTooltip { Text(item.readyCommit) } },
                    state = rememberTooltipState(),
                ) {
                    Text(item.readyCommit.take(9), style = MaterialTheme.typography.bodySmall, fontFamily = androidx.compose.ui.text.font.FontFamily.Monospace)
                }
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                if (item.isDraft) Tag(stringResource(R.string.coding_team_draft), mutedColor(), isFilled = false)
                if (item.hasConflict) Tag(stringResource(R.string.coding_team_conflict), MaterialTheme.colorScheme.error, isFilled = true)
                when (item.changeChecksState) {
                    "passed" -> Tag(stringResource(R.string.coding_team_checks_passed), MaterialTheme.colorScheme.primary, isFilled = true)
                    "failed" -> Tag(stringResource(R.string.coding_team_checks_failed), MaterialTheme.colorScheme.error, isFilled = true)
                    "running" -> Tag(stringResource(R.string.coding_team_checks_running), mutedColor(), isFilled = false)
                    "" -> {}
                    else -> Tag(item.changeChecksState, mutedColor(), isFilled = false)
                }
                if (item.sessionName.isNotEmpty()) MutedText(item.sessionName)
            }
        }
    }
}

@Composable
private fun WorkCard(read: CodingProjectRead, openStates: List<String>, onToggle: (String) -> Unit) {
    TeamCard(stringResource(R.string.coding_team_what_is_left)) {
        if (WORK_GROUPS.any { (state, _) -> read.items(state).isNotEmpty() }) WorkColumnTitles(areMerged = false)
        WORK_GROUPS.forEach { (state, words) ->
            val items = read.items(state)
            if (items.isEmpty()) return@forEach
            val isAllShown = state in openStates || items.size <= WORK_ITEMS_SHOWN
            Text(
                stringResource(words) + "  " + items.size, Modifier.padding(horizontal = 16.dp, vertical = 4.dp).semantics { heading() },
                style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary,
            )
            (if (isAllShown) items else items.take(WORK_ITEMS_SHOWN)).forEach { item -> WorkItemRow(item) }
            if (items.size > WORK_ITEMS_SHOWN) {
                OutlinedButton(onClick = { onToggle(state) }, modifier = Modifier.padding(horizontal = 16.dp)) {
                    Text(if (isAllShown) stringResource(R.string.coding_team_show_fewer) else stringResource(R.string.coding_team_show_all, items.size))
                }
            }
        }
        if (read.isWorkTruncated) MutedText(stringResource(R.string.coding_team_work_truncated), Modifier.padding(horizontal = 16.dp))
        read.workFailures.forEach { failure -> WarningText(failure, Modifier.padding(horizontal = 16.dp, vertical = 2.dp)) }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AskLeadCard(projectId: String, commonQuestions: List<String>, isLeadChosen: Boolean, lead: TeamSession?, actions: TeamActions, shouldFocusLead: Boolean) {
    val connection = LocalConnection.current
    val focusRequester = remember { FocusRequester() }
    LaunchedEffect(shouldFocusLead, projectId) { if (shouldFocusLead && lead != null && lead.herdrSessionState != "asking") focusRequester.requestFocus() }
    var text by rememberSaveable(projectId) { mutableStateOf("") }
    val failedText = stringResource(R.string.coding_team_ask_lead_failed)
    val askedText = stringResource(R.string.coding_team_lead_asked)
    val willReadText = stringResource(R.string.coding_team_lead_will_read)
    fun ask(said: String) = actions.run(failedText, done = { if (said == text.trim()) text = "" }) {
        val asked = connection.askCodingLead(projectId, said)
        if (asked.herdrSessionState == "working") willReadText else askedText
    }
    TeamCard(stringResource(R.string.coding_team_ask_the_lead)) {
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (lead == null) {
                if (isLeadChosen) WarningText(stringResource(R.string.coding_team_lead_missing)) else MutedText(stringResource(R.string.coding_team_no_lead_yet))
                return@Column
            }
            val stateText = when (lead.herdrSessionState) {
                "asking" -> stringResource(R.string.coding_state_asking)
                "working" -> stringResource(R.string.coding_state_working)
                "idle" -> stringResource(R.string.coding_state_idle)
                else -> lead.herdrSessionState
            }
            MutedText(listOf(lead.sessionName, lead.computerName, stateText).filter { part -> part.isNotEmpty() }.joinToString(" · "))
            if (lead.lastAgentText.isNotEmpty()) {
                MutedText(stringResource(R.string.coding_team_last_said, agoText(lead.lastAgentTextAt)))
                CodingMarkdown(lead.lastAgentText)
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }
            val canAsk = lead.herdrSessionState != "asking"
            if (!canAsk) WarningText(stringResource(R.string.coding_team_lead_asks))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                commonQuestions.forEach { question -> OutlinedButton(onClick = { ask(question) }, enabled = canAsk) { Text(question) } }
            }
            OutlinedTextField(
                text, { text = it }, Modifier.fillMaxWidth().focusRequester(focusRequester).testTag("coding-project-lead-composer"), enabled = canAsk,
                placeholder = { Text(stringResource(R.string.coding_team_ask_else)) }, maxLines = 4,
            )
            Button(onClick = { ask(text.trim()) }, enabled = canAsk && text.isNotBlank()) { Text(stringResource(R.string.coding_send)) }
        }
    }
}
