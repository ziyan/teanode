package com.teanode.app.coding

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.ui.components.EmptyState
import com.teanode.app.ui.components.ErrorState
import com.teanode.app.ui.components.LoadingState
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.app.ui.components.PullToRefresh
import com.teanode.kit.coding.CodingTeam
import com.teanode.kit.coding.CodingUsageWindow
import com.teanode.kit.coding.TeamAccount
import com.teanode.kit.coding.TeamComputer
import com.teanode.kit.coding.TeamProject
import com.teanode.kit.coding.codingSizeText
import kotlin.math.roundToInt

/**
 * The team's view of Coding: what waits on the person, the accounts and computers, and a card for each project with who
 * does what in it.
 */
@Composable
internal fun CodingTeamView() {
    val connection = LocalConnection.current
    val session = LocalAppSession.current
    val snackbar = LocalSnackbar.current
    val model = remember(connection) { CodingTeamModel.of(connection) }
    val team = model.team
    val failure = model.loadFailure
    val readFailedText = stringResource(R.string.coding_team_read_failed)

    PollWhileVisible(model) {
        model.load()
        val read = model.team ?: return@PollWhileVisible
        if (read.computers.isNotEmpty()) session.noteCodingComputers()
        session.setBadgeCount(com.teanode.kit.AppSection.Coding, read.waitingCount)
    }
    val failureText = failure?.let { error -> session.describe(error) }
    LaunchedEffect(failureText) {
        if (failureText != null && model.team != null) snackbar.showProblem("$readFailedText $failureText")
    }
    val actions = rememberTeamActions { model.load() }

    when {
        team != null && team.computers.isEmpty() && team.projects.isEmpty() -> EmptyState(
            Icons.Outlined.Terminal, stringResource(R.string.coding_no_computer_title),
            description = stringResource(R.string.coding_no_computer_description),
        )
        team != null -> PullToRefresh(onRefresh = { model.load() }, modifier = Modifier.fillMaxSize()) {
            CodingTeamList(team, actions)
        }
        failureText != null -> ErrorState("$readFailedText $failureText", onRetry = { actions.run(readFailedText) { model.load(); "" } })
        else -> LoadingState()
    }
}

/** The project that stands for the sessions of none, in what is opened. */
private const val OTHER_SESSIONS = "other"

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CodingTeamList(team: CodingTeam, actions: TeamActions) {
    val navigator = LocalAppNavigator.current
    var chosenProjectId by rememberSaveable { mutableStateOf("") }
    // The cards opened or folded by hand; the first project is open before that.
    var openedIds by rememberSaveable { mutableStateOf<String?>(null) }
    val openIds = openedIds?.split(",")?.filter { id -> id.isNotEmpty() }
        ?: listOf(team.projects.firstOrNull()?.id ?: OTHER_SESSIONS)
    fun toggle(id: String) {
        openedIds = (if (id in openIds) openIds - id else openIds + id).joinToString(",")
    }
    val chosenProject = team.project(chosenProjectId)
    val questionProjects = chosenProject?.let { project -> listOf(project) } ?: team.projects
    val screenQuestionSessions = chosenProject?.screenQuestionSessions ?: team.screenQuestionSessions
    val shownQuestions = questionProjects.flatMap { project -> project.shownQuestions }
    val laterCount = questionProjects.sumOf { project -> project.laterQuestionCount }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 24.dp)) {
        item(key = "actions") {
            FlowRow(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(onClick = { navigator.navigate(codingAssignRoute()) }, enabled = team.allSessions.isNotEmpty()) {
                    Text(stringResource(R.string.coding_team_assign_work))
                }
                OutlinedButton(onClick = { navigator.navigate(if (team.projects.isEmpty()) codingProjectSettingsRoute("") else CODING_PROJECTS_ROUTE) }) {
                    Text(stringResource(if (team.projects.isEmpty()) R.string.coding_team_new_project else R.string.coding_team_edit_projects))
                }
            }
        }
        if (team.waitingCount > 0 || laterCount > 0) {
            item(key = "waiting") {
                Column {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text(stringResource(R.string.coding_team_waiting_on_you), Modifier.weight(1f).semantics { heading() }, style = MaterialTheme.typography.titleMedium)
                        if (team.shownQuestions.size > 1) {
                            OutlinedButton(onClick = { navigator.navigate(CODING_QUESTIONS_ROUTE) }) { Text(stringResource(R.string.coding_team_one_by_one)) }
                        }
                    }
                    if (team.projects.size > 1) {
                        Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            FilterChip(
                                selected = chosenProject == null, onClick = { chosenProjectId = "" },
                                label = { Text(stringResource(R.string.coding_team_all_count, team.waitingCount)) },
                            )
                            team.projects.filter { project -> project.waitingCount > 0 || project.laterQuestionCount > 0 || project.id == chosenProject?.id }.forEach { project ->
                                FilterChip(
                                    selected = project.id == chosenProject?.id, onClick = { chosenProjectId = project.id },
                                    label = { Text("${project.project.projectName} ${project.waitingCount}") },
                                )
                            }
                        }
                    }
                }
            }
            items(screenQuestionSessions, key = { session -> "screen-${session.sessionKey}" }) { session -> ScreenQuestionCard(session, actions) }
            items(shownQuestions, key = { question -> "question-${question.id}" }) { question ->
                TeamQuestionCard(question, isProjectNamed = chosenProject == null && team.projects.size > 1, actions)
            }
            if (laterCount > 0) {
                item(key = "later") { MutedText(pluralStringResource(R.plurals.coding_team_later, laterCount, laterCount), Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) }
            }
        }
        item(key = "accounts") { AccountsCard(team.accounts) { account -> navigator.navigate(codingAssignRoute(isHandoff = true, accountKey = account.accountKey)) } }
        item(key = "computers") { ComputersCard(team.computers) }
        if (team.projects.isEmpty()) {
            item(key = "no-projects") { MutedText(stringResource(R.string.coding_team_no_projects), Modifier.padding(16.dp)) }
        }
        items(team.projects, key = { project -> "project-${project.id}" }) { project ->
            ProjectCard(project, project.id in openIds, team.observedAt, actions, onToggle = { toggle(project.id) })
        }
        if (team.otherSessions.isNotEmpty()) {
            item(key = "other") {
                val isOpen = OTHER_SESSIONS in openIds
                TeamCard {
                    CardHeading(
                        stringResource(if (team.projects.isEmpty()) R.string.coding_team_sessions else R.string.coding_team_everything_else),
                        isOpen, onToggle = { toggle(OTHER_SESSIONS) }, onOpen = null,
                    )
                    CardCounts(sessionCountsText(team.otherSessions), attentionCountText(team.otherSessions))
                    team.suggestedProjects.forEach { suggested ->
                        Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp)) {
                            MutedText(pluralStringResource(R.plurals.coding_team_suggested, suggested.sessionCount, suggested.sessionCount, suggested.repositoryMatch))
                            OutlinedButton(onClick = { navigator.navigate(codingProjectSettingsRoute("", suggested.repositoryMatch)) }) {
                                Text(stringResource(R.string.coding_team_make_project, suggested.projectName))
                            }
                        }
                    }
                    if (isOpen) TeamSessionRows(team.otherSessions, team.observedAt, actions, canRetire = true)
                }
            }
        }
    }
}

/** A card's name, which opens what it names when there is a screen for it, and the button that folds its sessions. */
@Composable
private fun CardHeading(title: String, isOpen: Boolean, onToggle: () -> Unit, onOpen: (() -> Unit)?) {
    Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(
            Modifier.weight(1f).then(if (onOpen != null) Modifier.clickable(role = Role.Button, onClick = onOpen) else Modifier).padding(vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(title, Modifier.weight(1f, fill = false).semantics { heading() }, style = MaterialTheme.typography.titleMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (onOpen != null) Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = MaterialTheme.colorScheme.primary)
        }
        IconButton(onClick = onToggle) {
            Icon(
                if (isOpen) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                contentDescription = stringResource(if (isOpen) R.string.coding_team_hide else R.string.coding_team_show),
            )
        }
    }
}

@Composable
private fun CardCounts(countsText: String, attentionText: String?) {
    Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 6.dp)) {
        MutedText(countsText)
        if (attentionText != null) WarningText(attentionText)
    }
}

@Composable
private fun ProjectCard(teamProject: TeamProject, isOpen: Boolean, observedAt: String, actions: TeamActions, onToggle: () -> Unit) {
    val navigator = LocalAppNavigator.current
    TeamCard {
        CardHeading(teamProject.project.projectName, isOpen, onToggle) { navigator.navigate(codingProjectRoute(teamProject.id)) }
        CardCounts(sessionCountsText(teamProject.sessions), attentionCountText(teamProject.sessions))
        if (teamProject.isLeadMissing) WarningText(stringResource(R.string.coding_team_lead_missing), Modifier.padding(horizontal = 16.dp))
        if (isOpen) {
            TeamFactRows(teamProject.project.factRows)
            HorizontalDivider(Modifier.padding(16.dp, 8.dp, 16.dp, 0.dp), color = MaterialTheme.colorScheme.outlineVariant)
            TeamSessionRows(teamProject.sessions, observedAt, actions)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun UsageLine(label: String, window: CodingUsageWindow?, isLow: Boolean) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        val leftText = when {
            window == null -> stringResource(R.string.coding_team_usage_unknown)
            window.hasReset -> stringResource(R.string.coding_team_usage_reset)
            else -> stringResource(R.string.coding_team_percent_left, window.leftPercent)
        }
        val resetsAt = window?.takeIf { usage -> !usage.hasReset }?.resetsAt
        FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text("$label · $leftText", Modifier.padding(end = 8.dp), style = MaterialTheme.typography.bodyMedium)
            if (resetsAt != null) {
                val isStopped = window.leftPercent <= 0
                val text = stringResource(if (isStopped) R.string.coding_team_stopped_until else R.string.coding_team_resets_at, shortMomentText(resetsAt))
                Text(text, style = MaterialTheme.typography.bodySmall, color = if (isStopped) askingColor else mutedColor())
            }
        }
        if (window != null && !window.hasReset) UsageBar(window.leftPercent, isLow, leftText)
    }
}

@Composable
private fun UsageBar(percent: Int, isLow: Boolean, description: String) {
    LinearProgressIndicator(
        progress = { (percent / 100f).coerceIn(0f, 1f) },
        modifier = Modifier.fillMaxWidth().semantics { contentDescription = description },
        color = if (isLow) askingColor else MaterialTheme.colorScheme.primary,
        trackColor = MaterialTheme.colorScheme.surfaceContainerHighest,
        drawStopIndicator = {},
    )
}

@Composable
private fun AccountsCard(accounts: List<TeamAccount>, onHandOff: (TeamAccount) -> Unit) {
    TeamCard(stringResource(R.string.coding_team_accounts)) {
        if (accounts.isEmpty()) MutedText(stringResource(R.string.coding_team_no_accounts), Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
        accounts.forEachIndexed { index, account ->
            if (index > 0) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
            Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(account.accountName, style = MaterialTheme.typography.titleSmall)
                MutedText(
                    account.computerNames.joinToString(", ") + " · " +
                        pluralStringResource(R.plurals.coding_team_session_count, account.sessionCount, account.sessionCount),
                )
                UsageLine(stringResource(R.string.coding_team_week), account.longWindow, account.isUsageLow)
                account.shortWindow?.let { window -> UsageLine(stringResource(R.string.coding_team_hours), window, window.usedPercent >= 90) }
                if (account.isRunningOut) {
                    WarningText(stringResource(R.string.coding_team_runs_out, account.accountName, account.computerNames.joinToString(", ")))
                    OutlinedButton(onClick = { onHandOff(account) }) { Text(stringResource(R.string.coding_team_hand_off)) }
                }
            }
        }
    }
}

@Composable
private fun ComputerLine(label: String, value: String) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(label, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, color = mutedColor())
        Text(value, Modifier.weight(2f), style = MaterialTheme.typography.bodyMedium)
    }
}

@Composable
private fun ComputersCard(computers: List<TeamComputer>) {
    val locale = LocalConfiguration.current.locales[0]
    TeamCard(stringResource(R.string.coding_team_computers)) {
        computers.forEachIndexed { index, computer ->
            if (index > 0) HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
            Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(computer.computerName, Modifier.weight(1f), style = MaterialTheme.typography.titleSmall)
                    MutedText(pluralStringResource(R.plurals.coding_team_session_count, computer.sessionCount, computer.sessionCount))
                }
                if (!computer.isAnswering) {
                    WarningText(stringResource(R.string.coding_team_not_answering))
                } else if (computer.isProgramTooOld) {
                    WarningText(stringResource(R.string.coding_team_program_too_old))
                }
                val health = computer.computerHealth ?: return@Column
                health.loadAverage?.let { load ->
                    val loadText = java.text.NumberFormat.getNumberInstance(locale).apply { maximumFractionDigits = 1 }.format(load)
                    val coresText = if (health.coreCount > 0) " · " + stringResource(R.string.coding_team_cores, health.coreCount) else ""
                    ComputerLine(stringResource(R.string.coding_team_load), loadText + coresText)
                }
                health.cpuUsedPercent?.let { percent ->
                    ComputerLine(stringResource(R.string.coding_team_processor), "${percent.roundToInt()}%")
                    UsageBar(percent.roundToInt(), isLow = false, stringResource(R.string.coding_team_processor))
                }
                health.memoryUsedBytes?.let { used ->
                    val total = health.memoryTotalBytes?.let { bytes -> " " + stringResource(R.string.coding_team_of, codingSizeText(bytes, locale)) }
                    ComputerLine(stringResource(R.string.coding_team_memory), codingSizeText(used, locale) + total.orEmpty())
                }
                health.temperatureCelsius?.let { temperature -> ComputerLine(stringResource(R.string.coding_team_temperature), "${temperature.roundToInt()} °C") }
                health.disks.forEachIndexed { diskIndex, disk ->
                    ComputerLine(
                        if (diskIndex == 0) stringResource(R.string.coding_team_disk_free) else "",
                        "${disk.mountPath}  ${codingSizeText(disk.freeBytes, locale)} · " + stringResource(R.string.coding_team_full, disk.fullPercent),
                    )
                }
            }
        }
    }
}
