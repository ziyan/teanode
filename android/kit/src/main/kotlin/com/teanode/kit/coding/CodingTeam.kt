package com.teanode.kit.coding

import com.teanode.kit.Connection
import com.teanode.kit.TeaNodeError
import com.teanode.kit.TeaNodeJson
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.serializer
import java.util.Locale
import kotlin.math.roundToInt

// The person's coding sessions as a team: the accounts they run on, the computers, the projects with a lead, and the
// questions that wait. The same operations as the dashboard's Coding page (web/src/components/codingTeam.tsx).

@Serializable
data class CodingUsageSample(val observedAt: String, val usedPercent: Double)

@Serializable
data class CodingForecast(
    val observedAt: String,
    val projectedAt: String,
    val projectedPercent: Double,
    val isAverage: Boolean,
    val isStale: Boolean,
    val isWarning: Boolean,
    val isFirst: Boolean,
    val samples: List<CodingUsageSample> = emptyList(),
)

@Serializable
data class CodingLeadMessage(
    val id: String,
    val senderName: String,
    val messageText: String,
    val createdAt: String,
    val toldAt: String? = null,
    val isUrgent: Boolean,
)

/** How much of one window of a plan is used. */
@Serializable
data class CodingUsageWindow(
    val windowMinutes: Int = 0,
    val usedPercent: Double = 0.0,
    val resetsAt: String? = null,
    /** The window began again since it was last seen. */
    val hasReset: Boolean = false,
    val forecast: CodingForecast? = null,
) {
    val leftPercent: Int get() = (100 - usedPercent).roundToInt()
}

/** A sign-in to Claude or Codex with a limit of its own. */
@Serializable
data class TeamAccount(
    val accountKey: String = "",
    val codingAgentKind: String = "",
    val accountEmail: String = "",
    val organizationName: String = "",
    /** Exactly as the tool names it. */
    val planName: String = "",
    val computerNames: List<String> = emptyList(),
    val sessionCount: Int = 0,
    val usageObservedAt: String? = null,
    val usageWindows: List<CodingUsageWindow> = emptyList(),
    val isUsageLow: Boolean = false,
    val isUsedUp: Boolean = false,
    val usedUpUntil: String? = null,
) {
    val accountName: String get() = listOf(codingAgentNameOf(codingAgentKind), planName).filter { part -> part.isNotEmpty() }.joinToString(" ")

    val longWindow: CodingUsageWindow? get() = usageWindows.firstOrNull { window -> window.windowMinutes >= LONG_WINDOW_MINUTES }
    val shortWindow: CodingUsageWindow? get() = usageWindows.firstOrNull { window -> window.windowMinutes < LONG_WINDOW_MINUTES }

    /** Low with sessions on it, which is worth a warning. */
    val isRunningOut: Boolean get() = isUsageLow && sessionCount > 0

    companion object {
        /** A plan has a long window, the week, and a short one, of hours. */
        const val LONG_WINDOW_MINUTES = 2 * 24 * 60
    }
}

@Serializable
data class ComputerDisk(val mountPath: String = "", val freeBytes: Long = 0, val totalBytes: Long = 0) {
    val fullPercent: Int get() = (100 - 100.0 * freeBytes / maxOf(1L, totalBytes)).roundToInt()
}

@Serializable
data class ComputerHealth(
    val loadAverage: Double? = null,
    val coreCount: Int = 0,
    val cpuUsedPercent: Double? = null,
    val memoryUsedBytes: Long? = null,
    val memoryTotalBytes: Long? = null,
    val temperatureCelsius: Double? = null,
    val disks: List<ComputerDisk> = emptyList(),
)

@Serializable
data class ComputerSample(val sampledAt: String = "", val cpuUsedPercent: Double = 0.0)

@Serializable
data class TeamComputer(
    val computerName: String = "",
    val sessionCount: Int = 0,
    val workingSessionCount: Int = 0,
    val isProgramTooOld: Boolean = false,
    val isAnswering: Boolean = true,
    val computerHealth: ComputerHealth? = null,
    val computerSamples: List<ComputerSample> = emptyList(),
)

@Serializable
data class TeamChange(val changeLabel: String = "", val changeUrl: String = "")

@Serializable
data class TeamSession(
    val computerName: String = "",
    val paneId: String = "",
    val paneName: String = "",
    val codingAgentKind: String = "",
    val herdrSessionState: String = "unknown",
    val workingDirectory: String = "",
    val repositoryUrl: String = "",
    val accountKey: String = "",
    val sessionName: String = "",
    val isLead: Boolean = false,
    val goalText: String = "",
    val codingGoalState: String = "",
    val goalReason: String = "",
    val lastAgentText: String = "",
    val lastAgentOpeningText: String = "",
    val lastAgentTextAt: String? = null,
    val lastWrittenAt: String? = null,
    val changes: List<TeamChange> = emptyList(),
    val runningCommandCount: Int = 0,
    val oldestCommandAt: String? = null,
    val runningSubagentCount: Int = 0,
    /** Why it needs a look, empty when it does not. */
    val teamAttention: String = "",
    /** How far it says it is, 0 to 1; null when it reported none. */
    val progressFraction: Float? = null,
    val progressText: String = "",
    /** Set while it retires: it is closed once it is done. */
    val retiringAssignmentId: String = "",
    val progressReportedAt: String? = null,
    /** The form it waits on, on its screen. */
    val question: HerdrQuestion? = null,
) {
    val sessionKey: String get() = "$computerName/$paneId"
    val openingText: String get() = lastAgentOpeningText.ifEmpty { lastAgentText.trim().substringBefore("\n\n") }
    val codingAgentName: String get() = codingAgentNameOf(codingAgentKind)

    /** Its goal is over one way or the other and still set. */
    val canClearGoal: Boolean get() = teamAttention == "goal_failed" || teamAttention == "changes_merged"

    /** Whether it is at a goal that new work would replace. */
    val hasActiveGoal: Boolean get() = codingGoalState == "active" && goalText.isNotEmpty()

    /** Whether work has to say if it builds on what the session did before. A lead always keeps what it knows of its project. */
    val isWorkStartAsked: Boolean get() = !isLead && lastAgentText.isNotEmpty()

    /** The question on its screen, as the card that answers it holds one. */
    val screenQuestion: CodingQuestion?
        get() {
            val asked = question ?: return null
            return CodingQuestion(
                computerName, paneId, asked.questionFingerprint, codingAgentKind, sessionName, asked.questionText, asked.isMultipleChoice,
                asked.options.map { option -> CodingQuestion.Option(option.optionNumber, option.optionLabel, option.optionDescription, option.herdrOptionKind) },
            )
        }
}

/** A figure a project's own sessions published, shown as it was given. */
@Serializable
data class TeamFactRow(val factLabel: String = "", val factValue: String = "")

@Serializable
data class CodingProjectStep(val stepLabel: String = "", val stepState: String = "not_started")

@Serializable
data class CodingProject(
    val id: String = "",
    val projectName: String = "",
    val projectKey: String = "",
    val sessionMatches: List<String> = emptyList(),
    val leadComputerName: String = "",
    val leadPaneId: String = "",
    val isLeadKeptRunning: Boolean = false,
    /** "lead", "session" or "nobody". */
    val questionAsker: String = "session",
    val questionsShownMost: Int = 3,
    val commonQuestions: List<String> = emptyList(),
    val statusUpdateMinutes: Int = 0,
    /** "ask" or "always_yes". */
    val commandPromptPolicy: String = "ask",
    val isAskingBeforeDelete: Boolean = true,
    val isAskingBeforeSudoOrForcePush: Boolean = true,
    val leadMessageMinutes: Int = 10,
    val factRows: List<TeamFactRow> = emptyList(),
    val factsPublishedAt: String? = null,
    val lastLookedAt: String? = null,
    val progressFraction: Float? = null,
    val headlineText: String = "",
    val projectSteps: List<CodingProjectStep> = emptyList(),
    val nextText: String = "",
    val pictureAttachmentId: String = "",
    val reportedAt: String? = null,
) {
    val leadKey: String get() = if (leadPaneId.isEmpty()) "" else "$leadComputerName/$leadPaneId"
}

/** A question a session asked of the person through the project. */
@Serializable
data class CodingProjectQuestion(
    val id: String = "",
    val questionText: String = "",
    val questionDetail: String = "",
    val suggestedAnswer: String = "",
    val answerOptions: List<String> = emptyList(),
    val isUrgent: Boolean = false,
    val askerName: String = "",
    val askerComputerName: String = "",
    val createdAt: String = "",
) {
    /** The answers offered as buttons: the options, or else the suggestion alone. */
    val answerButtons: List<String>
        get() = (listOf(suggestedAnswer).filter { answer -> answer.isNotEmpty() } + answerOptions).distinct()
}

@Serializable
data class TeamQuestion(
    val questionLabel: String = "",
    val projectName: String = "",
    val question: CodingProjectQuestion = CodingProjectQuestion(),
) {
    val id: String get() = question.id
}

@Serializable
data class TeamChangeCounts(val mergedTodayCount: Int = 0, val openCount: Int = 0, val failingCount: Int = 0)

@Serializable
data class TeamProject(
    val project: CodingProject = CodingProject(),
    val sessions: List<TeamSession> = emptyList(),
    val projectFolders: List<ProjectFolder> = emptyList(),
    val isLeadMissing: Boolean = false,
    val workingSessionCount: Int = 0,
    val attentionCount: Int = 0,
    val shownQuestions: List<TeamQuestion> = emptyList(),
    val laterQuestionCount: Int = 0,
    val progressFraction: Float? = null,
    val progressChange: Float? = null,
    val changeSinceAt: String? = null,
    val isPaused: Boolean = false,
    val pausedUntil: String? = null,
    val changeCounts: TeamChangeCounts? = null,
    val pictureUrl: String = "",
) {
    val id: String get() = project.id
    val screenQuestionSessions: List<TeamSession> get() = sessions.filter { session -> session.question != null }
    val lead: TeamSession? get() = sessions.firstOrNull { session -> session.isLead }

    /** Questions to answer now: on screens and shown in the list. */
    val waitingCount: Int get() = shownQuestions.size + screenQuestionSessions.size
}

/** Where sessions of a project work, on one computer. */
@Serializable
data class ProjectFolder(val computerName: String = "", val workingDirectory: String = "", val sessionCount: Int = 0)

/** Work on its way into a session. */
@Serializable
data class CodingAssignment(
    val id: String = "",
    val computerName: String = "",
    val paneId: String = "",
    val paneName: String = "",
    val taskName: String = "",
    val goalText: String = "",
    val instructionText: String = "",
    val sourcePaneName: String = "",
    /** "waiting_for_handoff", "waiting_for_idle", "sent", "failed", "canceled", "waiting_to_retire", "retired" or "retire_failed". */
    val assignmentStatus: String = "",
    val failureText: String = "",
    val createdAt: String = "",
) {
    val sessionKey: String get() = "$computerName/$paneId"
    /** What the work is. A name alone does not say it. */
    val workText: String get() = goalText.ifEmpty { instructionText.ifEmpty { taskName.ifEmpty { paneName } } }

    /** Not typed in yet, or could not be. */
    val isOpen: Boolean get() = assignmentStatus == "waiting_for_handoff" || assignmentStatus == "waiting_for_idle" || isFailed
    val isFailed: Boolean get() = assignmentStatus == "failed" || assignmentStatus == "retire_failed"
}

/** A repository several sessions of no project work on. */
@Serializable
data class SuggestedProject(
    val projectName: String = "",
    /** What puts its sessions in a project: one of its session matches. */
    val repositoryMatch: String = "",
    val sessionCount: Int = 0,
)

@Serializable
data class CodingTeam(
    val observedAt: String = "",
    val accounts: List<TeamAccount> = emptyList(),
    val computers: List<TeamComputer> = emptyList(),
    val projects: List<TeamProject> = emptyList(),
    /** Sessions of no project. */
    val otherSessions: List<TeamSession> = emptyList(),
    val suggestedProjects: List<SuggestedProject> = emptyList(),
    val assignments: List<CodingAssignment> = emptyList(),
    val waitingQuestionCount: Int = 0,
) {
    val visibleAccounts: List<TeamAccount>
        get() = accounts.filter { account -> account.usageWindows.isNotEmpty() || account.isUsedUp || account.usedUpUntil != null }

    val computerNames: List<String> get() = computers.map { computer -> computer.computerName }

    /** Every session, those of a project first. */
    val allSessions: List<TeamSession> get() = projects.flatMap { project -> project.sessions } + otherSessions

    val screenQuestionSessions: List<TeamSession> get() = allSessions.filter { session -> session.question != null }
    val shownQuestions: List<TeamQuestion> get() = projects.flatMap { project -> project.shownQuestions }

    /** What waits on the person now: the number on the badge. */
    val waitingCount: Int get() = screenQuestionSessions.size + shownQuestions.size

    fun session(key: String): TeamSession? = allSessions.firstOrNull { session -> session.sessionKey == key }
    fun project(projectId: String): TeamProject? = projects.firstOrNull { project -> project.id == projectId }

    /** The repositories of sessions in no project, without the scheme, that are not listed yet. */
    fun addableRepositories(listed: List<String>): List<String> = otherSessions
        .map { session -> session.repositoryUrl.removePrefix("https://") }
        .filter { repository -> repository.isNotEmpty() && repository !in listed }
        .distinct()
        .take(6)
}

/** One thing of a project's work: a pull request, an issue, work in a session. */
@Serializable
data class TeamWorkItem(
    val readyCommit: String = "",
    val proofText: String = "",
    /** "merging", "open", "in_work", "not_started" or "merged". */
    val teamWorkState: String = "",
    val itemLabel: String = "",
    val itemTitle: String = "",
    val itemUrl: String = "",
    val isChange: Boolean = false,
    val isDraft: Boolean = false,
    val hasConflict: Boolean = false,
    /** "", "passed", "failed" or "running". */
    val changeChecksState: String = "",
    val updatedAt: String? = null,
    val mergedAt: String? = null,
    val sessionName: String = "",
    val computerName: String = "",
) {
    /** When it was merged, or last changed while it is not. */
    val changedAt: String? get() = if (teamWorkState == "merged") mergedAt else updatedAt
}

@Serializable
data class CodingProjectActivity(
    val activityStartsAt: String = "",
    val activityStepMinutes: Int = 30,
    val workingSessionCounts: List<Double?> = emptyList(),
    val mergedAts: List<String> = emptyList(),
    val mergedItems: List<TeamWorkItem> = emptyList(),
)

@Serializable
data class CodingAccountChoice(val accountKey: String, val accountLabel: String)

@Serializable
data class CodingSuggestion(
    val suggestionId: String = "",
    val suggestionKind: String = "",
    val accountLabel: String = "",
    val targetAccountLabel: String = "",
    val computerName: String = "",
    val codingAgentKind: String = "",
    val sessionNames: List<String> = emptyList(),
    val waitingNames: List<String> = emptyList(),
    val pausedNames: List<String> = emptyList(),
    val isUrgent: Boolean = false,
    val isUsedUp: Boolean = false,
    val projectedAt: String? = null,
    val resetsAt: String? = null,
    val targetResetsAt: String? = null,
    val workingCount: Int = 0,
    val idleCount: Int = 0,
    val openChangeCount: Int = 0,
    val waitingCount: Int = 0,
    val usedPercent: Double = 0.0,
    val targetProjectedPercent: Double = 0.0,
    val cpuUsedPercent: Double = 0.0,
    val memoryUsedPercent: Double = 0.0,
    val diskFreeGb: Double = 0.0,
)

@Serializable
data class CodingProjectRead(
    val suggestions: List<CodingSuggestion> = emptyList(),
    val accountChoices: List<CodingAccountChoice> = emptyList(),
    val allowedAccountKeys: List<String> = emptyList(),
    val freshStartNotice: String = "",
    val teamProject: TeamProject = TeamProject(),
    val sinceAt: String = "",
    val workItems: List<TeamWorkItem> = emptyList(),
    val workFailures: List<String> = emptyList(),
    val isWorkTruncated: Boolean = false,
    val metGoalSessionNames: List<String> = emptyList(),
    val answeredPromptCount: Int = 0,
    val leadWaitingCount: Int = 0,
    val activity: CodingProjectActivity? = null,
) {
    val visibleSuggestions: List<CodingSuggestion> get() = suggestions.filter { it.suggestionKind != "none" }
    val mergedItems: List<TeamWorkItem> get() = workItems.filter { item -> item.teamWorkState == "merged" }
    fun items(group: String): List<TeamWorkItem> = workItems.filter { item ->
        if (item.readyCommit.isNotEmpty()) group == "ready" else item.teamWorkState == group
    }
}

/** A permission prompt that was answered with yes by itself. */
@Serializable
data class CodingPrompt(
    val computerName: String = "",
    val paneName: String = "",
    val promptText: String = "",
    val answeredWith: String = "",
    val createdAt: String = "",
)

@Serializable
data class CodingPromptPage(val totalCount: Int = 0, val prompts: List<CodingPrompt> = emptyList())

/** What answering or postponing a question said of where the answer went. */
@Serializable
data class CodingQuestionResult(val deliveryText: String = "")

@Serializable
data class AskedCodingLead(val herdrSessionState: String = "")

@Serializable
private data class SavedIdentifier(val id: String = "")

/** The coding agents TeaNode opens, in the order they are offered. */
val codingAgentKinds: List<String> = listOf("claude", "codex", "agy", "grok")

/** What a coding agent is called. One the app does not know keeps the name herdr has for it. */
fun codingAgentNameOf(codingAgentKind: String): String = when (codingAgentKind) {
    "claude" -> "Claude Code"
    "codex" -> "Codex"
    "agy" -> "Antigravity"
    "grok" -> "Grok"
    else -> codingAgentKind
}

/** The flag that starts a coding agent without asking before it acts. */
fun skipPermissionsFlagOf(codingAgentKind: String): String = when (codingAgentKind) {
    "codex" -> "--yolo"
    "grok" -> "--always-approve"
    else -> "--dangerously-skip-permissions"
}

/** A memory's or a disk's size, in the units sizes are told in. */
fun codingSizeText(bytes: Long, locale: Locale): String {
    val gigabytes = bytes / (1024.0 * 1024 * 1024)
    fun written(value: Double, digits: Int) = java.text.NumberFormat.getNumberInstance(locale).apply { maximumFractionDigits = digits }.format(value)
    return if (gigabytes < 1000) "${written(gigabytes, if (gigabytes < 10) 1 else 0)} GB" else "${written(gigabytes / 1024, 1)} TB"
}

/** The lines of a field that holds one thing a line. */
fun codingLinesOf(text: String): List<String> = text.split("\n").map { line -> line.trim() }.filter { line -> line.isNotEmpty() }

/** How often a status update can be asked for, in minutes; 0 is never. */
val CODING_STATUS_MINUTES = listOf(0, 15, 30, 60, 120, 240, 480)

/** The most questions a project can show at once. */
const val CODING_QUESTIONS_SHOWN_LIMIT = 20

/** What the settings form holds. */
data class CodingProjectDraft(
    val projectName: String = "",
    val projectKey: String = "",
    val matchesText: String = "",
    val leadKey: String = "",
    val isLeadKeptRunning: Boolean = false,
    val questionAsker: String = "session",
    val questionsShownMost: Int = 3,
    val commonQuestionsText: String = "",
    val statusUpdateMinutes: Int = 0,
    val commandPromptPolicy: String = "ask",
    val isAskingBeforeDelete: Boolean = true,
    val isAskingBeforeSudoOrForcePush: Boolean = true,
    val leadMessageMinutes: Int = 10,
) {
    /**
     * The variables of SaveCodingProject. For a project that exists only what was changed is sent, so that a lead whose
     * computer is away is not looked for again. [lead] is the session [leadKey] names, when it runs.
     */
    fun changes(project: CodingProject?, lead: TeamSession?, allowedAccountKeys: List<String>? = null): Map<String, JsonElement> {
        val before = project?.let { existing -> of(existing) }
        val changes = linkedMapOf<String, JsonElement>()
        if (allowedAccountKeys != null) changes["allowedAccountKeys"] = JsonArray(allowedAccountKeys.map { key -> JsonPrimitive(key) })
        project?.let { existing -> changes["project"] = JsonPrimitive(existing.id) }
        fun <Value> put(name: String, was: Value?, now: Value, element: (Value) -> JsonElement) {
            if (before == null || was != now) changes[name] = element(now)
        }
        fun texts(values: List<String>) = JsonArray(values.map { value -> JsonPrimitive(value) })
        put("projectName", before?.projectName, projectName.trim()) { value -> JsonPrimitive(value) }
        if (projectKey.trim().isNotEmpty()) put("projectKey", before?.projectKey, projectKey.trim()) { value -> JsonPrimitive(value) }
        put("sessionMatches", before?.let { codingLinesOf(it.matchesText) }, codingLinesOf(matchesText), ::texts)
        if (leadKey != (before?.leadKey ?: "")) {
            changes["leadComputer"] = JsonPrimitive(lead?.computerName ?: "")
            changes["leadPane"] = JsonPrimitive(lead?.paneId ?: "")
        }
        put("isLeadKeptRunning", before?.isLeadKeptRunning, isLeadKeptRunning) { value -> JsonPrimitive(value) }
        put("questionAsker", before?.questionAsker, questionAsker) { value -> JsonPrimitive(value) }
        put("questionsShownMost", before?.questionsShownMost, questionsShownMost) { value -> JsonPrimitive(value) }
        // Left empty, a new project gets the usual questions.
        val common = codingLinesOf(commonQuestionsText)
        if (if (before == null) common.isNotEmpty() else codingLinesOf(before.commonQuestionsText) != common) changes["commonQuestions"] = texts(common)
        put("leadMessageMinutes", before?.leadMessageMinutes, leadMessageMinutes) { minutes -> JsonPrimitive(minutes) }
        put("statusUpdateMinutes", before?.statusUpdateMinutes, statusUpdateMinutes) { value -> JsonPrimitive(value) }
        put("commandPromptPolicy", before?.commandPromptPolicy, commandPromptPolicy) { value -> JsonPrimitive(value) }
        put("isAskingBeforeDelete", before?.isAskingBeforeDelete, isAskingBeforeDelete) { value -> JsonPrimitive(value) }
        put("isAskingBeforeSudoOrForcePush", before?.isAskingBeforeSudoOrForcePush, isAskingBeforeSudoOrForcePush) { value -> JsonPrimitive(value) }
        return changes
    }

    companion object {
        fun of(project: CodingProject): CodingProjectDraft = CodingProjectDraft(
            projectName = project.projectName, projectKey = project.projectKey, matchesText = project.sessionMatches.joinToString("\n"),
            leadKey = project.leadKey, isLeadKeptRunning = project.isLeadKeptRunning, questionAsker = project.questionAsker,
            questionsShownMost = project.questionsShownMost, commonQuestionsText = project.commonQuestions.joinToString("\n"),
            leadMessageMinutes = project.leadMessageMinutes, statusUpdateMinutes = project.statusUpdateMinutes, commandPromptPolicy = project.commandPromptPolicy,
            isAskingBeforeDelete = project.isAskingBeforeDelete, isAskingBeforeSudoOrForcePush = project.isAskingBeforeSudoOrForcePush,
        )
    }
}

/** How a session begins on work, after what it did before. */
enum class CodingWorkStart(val wireName: String) {
    /** Its conversation is cleared first, and it remembers nothing. */
    FRESH("fresh"),

    /** The work builds on what it just did. */
    CONTINUE("continue"),
}

/** Work to give a session, or to have it take over from another. */
data class CodingWorkRequest(
    val target: TeamSession,
    /** The session handing off; null for new work. */
    val source: TeamSession? = null,
    val taskName: String = "",
    val goalText: String = "",
    val instructionText: String = "",
    val shouldReplaceGoal: Boolean = false,
    val codingWorkStart: CodingWorkStart? = null,
) {
    val isHandoff: Boolean get() = source != null

    /** Whether it gives the target a goal, which an active one must make way for. */
    val isGoalGiven: Boolean get() = isHandoff || goalText.isNotBlank()

    val canSend: Boolean
        get() = target.sessionKey != source?.sessionKey &&
            (isHandoff || taskName.isNotBlank() || goalText.isNotBlank() || instructionText.isNotBlank()) &&
            !(target.hasActiveGoal && isGoalGiven && !shouldReplaceGoal) && isWorkStartComplete

    val isWorkStartAsked: Boolean get() = target.isWorkStartAsked && (isGoalGiven || instructionText.isNotBlank())

    /** A cleared session knows only the name and the goal it is given. */
    private val isWorkStartComplete: Boolean
        get() = !isWorkStartAsked || codingWorkStart == CodingWorkStart.CONTINUE ||
            (codingWorkStart == CodingWorkStart.FRESH && (isHandoff || (taskName.isNotBlank() && goalText.isNotBlank())))

    fun variables(): Map<String, JsonElement> {
        val variables = linkedMapOf<String, JsonElement>("computer" to JsonPrimitive(target.computerName), "pane" to JsonPrimitive(target.paneId))
        fun put(name: String, text: String) {
            if (text.isNotBlank()) variables[name] = JsonPrimitive(text.trim())
        }
        put("taskName", taskName)
        if (source == null) {
            put("goalText", goalText)
            put("instructionText", instructionText)
        } else {
            variables["fromComputer"] = JsonPrimitive(source.computerName)
            variables["fromPane"] = JsonPrimitive(source.paneId)
        }
        variables["shouldReplaceGoal"] = JsonPrimitive(target.hasActiveGoal && shouldReplaceGoal)
        if (isWorkStartAsked) codingWorkStart?.let { start -> variables["codingWorkStart"] = JsonPrimitive(start.wireName) }
        return variables
    }
}

/** The GraphQL documents of the team: the same text as the dashboard's CODING_TEAM_DOCUMENTS. */
object CodingTeamDocuments {
    const val GET_CODING_ACCOUNT = "query (\$accountKey: String!) { GetCodingAccount(accountKey: \$accountKey) { accountKey codingAgentKind accountEmail organizationName planName computerNames sessionCount usageWindows { windowMinutes usedPercent resetsAt hasReset forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst samples { observedAt usedPercent } } } isUsageLow isUsedUp usedUpUntil } }"
    const val GET_CODING_TEAM =
        "query { GetCodingTeam { observedAt waitingQuestionCount\n" +
            "    accounts { accountKey codingAgentKind accountEmail organizationName planName computerNames sessionCount usageObservedAt\n" +
            "      usageWindows { windowMinutes usedPercent resetsAt hasReset forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst } } isUsageLow isUsedUp usedUpUntil }\n" +
            "    computers { computerName sessionCount workingSessionCount isProgramTooOld isAnswering computerHealth { loadAverage coreCount\n" +
            "      cpuUsedPercent memoryUsedBytes memoryTotalBytes temperatureCelsius disks { mountPath freeBytes totalBytes } } computerSamples { sampledAt cpuUsedPercent } }\n" +
            "    projects { project { id projectName projectKey sessionMatches leadComputerName leadPaneId isLeadKeptRunning questionAsker\n" +
            "  questionsShownMost commonQuestions statusUpdateMinutes leadMessageMinutes commandPromptPolicy isAskingBeforeDelete isAskingBeforeSudoOrForcePush\n" +
            "  factRows { factLabel factValue } factsPublishedAt lastLookedAt progressFraction headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt }\n" +
            "  progressFraction progressChange changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl sessions { computerName paneId paneName codingAgentKind herdrSessionState workingDirectory repositoryUrl accountKey\n" +
            "  sessionName isLead goalText codingGoalState goalReason lastAgentText lastAgentOpeningText lastAgentTextAt lastWrittenAt changes { changeLabel changeUrl }\n" +
            "  runningCommandCount oldestCommandAt runningSubagentCount teamAttention progressFraction progressText progressReportedAt retiringAssignmentId\n" +
            "  question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript\n" +
            "    options { optionNumber optionLabel optionDescription herdrOptionKind } } } projectFolders { computerName workingDirectory sessionCount } isLeadMissing workingSessionCount\n" +
            "  attentionCount shownQuestions { questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent\n" +
            "  askerName askerComputerName createdAt } } laterQuestionCount } otherSessions { computerName paneId paneName codingAgentKind herdrSessionState workingDirectory repositoryUrl accountKey\n" +
            "  sessionName isLead goalText codingGoalState goalReason lastAgentText lastAgentOpeningText lastAgentTextAt lastWrittenAt changes { changeLabel changeUrl }\n" +
            "  runningCommandCount oldestCommandAt runningSubagentCount teamAttention progressFraction progressText progressReportedAt retiringAssignmentId\n" +
            "  question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript\n" +
            "    options { optionNumber optionLabel optionDescription herdrOptionKind } } } suggestedProjects { projectName repositoryMatch sessionCount } assignments { id computerName paneId paneName taskName goalText instructionText sourcePaneName assignmentStatus\n" +
            "  failureText createdAt } } }"
    const val CODING_LEAD_MESSAGES =
        "query (\$project: String!) { GetCodingProject(project: \$project, isKeptWorkEnough: true) { leadMessages { id senderName messageText createdAt toldAt isUrgent } } }"
    const val APPLY_CODING_SUGGESTION =
        "mutation (\$project: String!, \$suggestionId: String!, \$isDismissed: Boolean!) { ApplyCodingSuggestion(project: \$project, suggestionId: \$suggestionId, isDismissed: \$isDismissed) }"
    const val FRESH_START_CODING_LEAD =
        "mutation (\$project: String!, \$noteText: String!) { FreshStartCodingLead(project: \$project, noteText: \$noteText) }"
    const val GET_CODING_PROJECT =
        "query (\$project: String!, \$since: DateTime, \$isKeptWorkEnough: Boolean) { GetCodingProject(project: \$project, since: \$since, isKeptWorkEnough: \$isKeptWorkEnough) {\n" +
            "    teamProject { project { id projectName projectKey sessionMatches leadComputerName leadPaneId isLeadKeptRunning questionAsker\n" +
            "  questionsShownMost commonQuestions statusUpdateMinutes leadMessageMinutes commandPromptPolicy isAskingBeforeDelete isAskingBeforeSudoOrForcePush\n" +
            "  factRows { factLabel factValue } factsPublishedAt lastLookedAt progressFraction headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt }\n" +
            "  progressFraction progressChange changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl sessions { computerName paneId paneName codingAgentKind herdrSessionState workingDirectory repositoryUrl accountKey\n" +
            "  sessionName isLead goalText codingGoalState goalReason lastAgentText lastAgentOpeningText lastAgentTextAt lastWrittenAt changes { changeLabel changeUrl }\n" +
            "  runningCommandCount oldestCommandAt runningSubagentCount teamAttention progressFraction progressText progressReportedAt retiringAssignmentId\n" +
            "  question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript\n" +
            "    options { optionNumber optionLabel optionDescription herdrOptionKind } } } projectFolders { computerName workingDirectory sessionCount } isLeadMissing workingSessionCount\n" +
            "  attentionCount shownQuestions { questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent\n" +
            "  askerName askerComputerName createdAt } } laterQuestionCount } sinceAt workItems { readyCommit proofText teamWorkState itemLabel itemTitle itemUrl isChange isDraft hasConflict\n" +
            "      changeChecksState updatedAt mergedAt sessionName computerName } workFailures isWorkTruncated metGoalSessionNames answeredPromptCount leadWaitingCount accountChoices { accountKey accountLabel } allowedAccountKeys freshStartNotice suggestions { suggestionId suggestionKind accountLabel targetAccountLabel computerName codingAgentKind sessionNames waitingNames pausedNames isUrgent isUsedUp projectedAt resetsAt targetResetsAt workingCount idleCount openChangeCount waitingCount usedPercent targetProjectedPercent cpuUsedPercent memoryUsedPercent diskFreeGb }\n" +
            "      activity { activityStartsAt activityStepMinutes workingSessionCounts mergedAts mergedItems { itemLabel itemTitle itemUrl mergedAt } } } }"
    const val LIST_CODING_PROMPTS =
        "query (\$project: String!, \$limit: Int, \$offset: Int) {\n" +
            "    ListCodingPrompts(project: \$project, limit: \$limit, offset: \$offset) { totalCount\n" +
            "      prompts { computerName paneName promptText answeredWith createdAt } } }"
    const val SAVE_CODING_PROJECT =
        "mutation (\$project: String, \$projectName: String, \$projectKey: String, \$sessionMatches: [String!],\n" +
            "    \$leadComputer: String, \$leadPane: String, \$isLeadKeptRunning: Boolean, \$questionAsker: String, \$questionsShownMost: Int,\n" +
            "    \$commonQuestions: [String!], \$statusUpdateMinutes: Int, \$leadMessageMinutes: Int, \$allowedAccountKeys: [String!], \$commandPromptPolicy: String, \$isAskingBeforeDelete: Boolean,\n" +
            "    \$isAskingBeforeSudoOrForcePush: Boolean) {\n" +
            "    SaveCodingProject(project: \$project, projectName: \$projectName, projectKey: \$projectKey, sessionMatches: \$sessionMatches,\n" +
            "      leadComputer: \$leadComputer, leadPane: \$leadPane, isLeadKeptRunning: \$isLeadKeptRunning, questionAsker: \$questionAsker,\n" +
            "      questionsShownMost: \$questionsShownMost, commonQuestions: \$commonQuestions, statusUpdateMinutes: \$statusUpdateMinutes, leadMessageMinutes: \$leadMessageMinutes, allowedAccountKeys: \$allowedAccountKeys,\n" +
            "      commandPromptPolicy: \$commandPromptPolicy, isAskingBeforeDelete: \$isAskingBeforeDelete,\n" +
            "      isAskingBeforeSudoOrForcePush: \$isAskingBeforeSudoOrForcePush) { id projectName projectKey sessionMatches leadComputerName leadPaneId isLeadKeptRunning questionAsker\n" +
            "  questionsShownMost commonQuestions statusUpdateMinutes leadMessageMinutes commandPromptPolicy isAskingBeforeDelete isAskingBeforeSudoOrForcePush\n" +
            "  factRows { factLabel factValue } factsPublishedAt lastLookedAt } }"
    const val DELETE_CODING_PROJECT =
        "mutation (\$project: String!) { DeleteCodingProject(project: \$project) }"
    const val ORDER_CODING_PROJECTS =
        "mutation (\$projects: [String!]!) { OrderCodingProjects(projects: \$projects) { id } }"
    const val MARK_CODING_PROJECT_LOOKED =
        "mutation (\$project: String!) { MarkCodingProjectLooked(project: \$project) }"
    const val ANSWER_CODING_QUESTION =
        "mutation (\$question: String!, \$answerText: String!) {\n" +
            "    AnswerCodingQuestion(question: \$question, answerText: \$answerText) { question { questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent\n" +
            "  askerName askerComputerName createdAt } } nextQuestion { questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent\n" +
            "  askerName askerComputerName createdAt } } waitingCount deliveryText } }"
    const val POSTPONE_CODING_QUESTION =
        "mutation (\$question: String!) { PostponeCodingQuestion(question: \$question) { question { questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent\n" +
            "  askerName askerComputerName createdAt } } nextQuestion { questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent\n" +
            "  askerName askerComputerName createdAt } } waitingCount deliveryText } }"
    const val ASSIGN_CODING_WORK =
        "mutation (\$computer: String, \$pane: String!, \$taskName: String, \$goalText: String, \$instructionText: String,\n" +
            "    \$isGoalCleared: Boolean, \$shouldReplaceGoal: Boolean, \$codingWorkStart: String, \$fromComputer: String, \$fromPane: String) {\n" +
            "    AssignCodingWork(computer: \$computer, pane: \$pane, taskName: \$taskName, goalText: \$goalText, instructionText: \$instructionText,\n" +
            "      isGoalCleared: \$isGoalCleared, shouldReplaceGoal: \$shouldReplaceGoal, codingWorkStart: \$codingWorkStart, fromComputer: \$fromComputer, fromPane: \$fromPane) {\n" +
            "      id computerName paneId paneName taskName goalText instructionText sourcePaneName assignmentStatus\n" +
            "  failureText createdAt } }"
    const val RETIRE_CODING_SESSION =
        "mutation (\$computer: String, \$pane: String!) { RetireCodingSession(computer: \$computer, pane: \$pane) { id } }"
    const val CANCEL_CODING_ASSIGNMENT =
        "mutation (\$assignmentId: String!) { CancelCodingAssignment(assignmentId: \$assignmentId) { id } }"
    const val ASK_CODING_LEAD =
        "mutation (\$project: String!, \$text: String!) { AskCodingLead(project: \$project, text: \$text) { herdrSessionState } }"
}

/** A newer or older server may send null where a list or a word is expected; the default stands then. */
internal val codingTeamJson = Json(TeaNodeJson) { coerceInputValues = true }

private suspend fun <Answer> Connection.teamField(document: String, field: String, deserializer: KSerializer<Answer>, variables: Map<String, JsonElement> = emptyMap()): Answer {
    val answer: JsonObject = execute(document, variables)
    val element = answer[field]?.takeIf { value -> value !is JsonNull } ?: throw TeaNodeError.UnreadableAnswer
    return try {
        codingTeamJson.decodeFromJsonElement(deserializer, element)
    } catch (_: Exception) {
        throw TeaNodeError.UnreadableAnswer
    }
}

private fun variablesOf(vararg pairs: Pair<String, String>): Map<String, JsonElement> = pairs.associate { (name, value) -> name to JsonPrimitive(value) }

private fun legacyCodingDocument(document: String): String = document
    .replace(", \$isKeptWorkEnough: Boolean", "")
    .replace(", isKeptWorkEnough: \$isKeptWorkEnough", "")
    .replace(" leadMessageMinutes", "")
    .replace(" leadWaitingCount", "")
    .replace(" accountChoices { accountKey accountLabel } allowedAccountKeys freshStartNotice suggestions { suggestionId suggestionKind accountLabel targetAccountLabel computerName codingAgentKind sessionNames waitingNames pausedNames isUrgent isUsedUp projectedAt resetsAt targetResetsAt workingCount idleCount openChangeCount waitingCount usedPercent targetProjectedPercent cpuUsedPercent memoryUsedPercent diskFreeGb }", "")
    .replace(" readyCommit proofText", "")
    .replace(" forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst }", "")
    .replace(" isUsedUp usedUpUntil", "")
    .replace(" computerSamples { sampledAt cpuUsedPercent }", "")
    .replace(" progressFraction headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt", "")
    .replace(" progressFraction progressChange changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl", "")
    .replace(" lastAgentOpeningText", "")
    .replace(" activity { activityStartsAt activityStepMinutes workingSessionCounts mergedAts }", "")

private fun Throwable.isMissingCodingField(): Boolean = this is TeaNodeError.Refused &&
    (reason.contains("field", ignoreCase = true) || reason.contains("argument", ignoreCase = true))

suspend fun Connection.codingAccount(accountKey: String): TeamAccount =
    teamField(CodingTeamDocuments.GET_CODING_ACCOUNT, "GetCodingAccount", TeamAccount.serializer(), variablesOf("accountKey" to accountKey))

suspend fun Connection.codingTeam(): CodingTeam = try {
    teamField(CodingTeamDocuments.GET_CODING_TEAM, "GetCodingTeam", serializer())
} catch (error: Throwable) {
    if (!error.isMissingCodingField()) throw error
    teamField(legacyCodingDocument(CodingTeamDocuments.GET_CODING_TEAM), "GetCodingTeam", serializer())
}

suspend fun Connection.applyCodingSuggestion(projectId: String, suggestionId: String, isDismissed: Boolean): Boolean =
    teamField(CodingTeamDocuments.APPLY_CODING_SUGGESTION, "ApplyCodingSuggestion", serializer(),
        variablesOf("project" to projectId, "suggestionId" to suggestionId) + ("isDismissed" to JsonPrimitive(isDismissed)))

suspend fun Connection.freshStartCodingLead(projectId: String, noteText: String): String =
    teamField(CodingTeamDocuments.FRESH_START_CODING_LEAD, "FreshStartCodingLead", serializer(), variablesOf("project" to projectId, "noteText" to noteText))

/** One project whole. [since] is null on the first read of a visit, then that answer's sinceAt. */
suspend fun Connection.codingProject(projectId: String, since: String?, isKeptWorkEnough: Boolean = false): CodingProjectRead {
    val variables = buildMap<String, JsonElement> {
        put("project", JsonPrimitive(projectId))
        since?.let { moment -> put("since", JsonPrimitive(moment)) }
        if (isKeptWorkEnough) put("isKeptWorkEnough", JsonPrimitive(true))
    }
    return try {
        teamField(CodingTeamDocuments.GET_CODING_PROJECT, "GetCodingProject", serializer(), variables)
    } catch (error: Throwable) {
        if (!error.isMissingCodingField()) throw error
        val document = CodingTeamDocuments.GET_CODING_PROJECT.replace(" mergedItems { itemLabel itemTitle itemUrl mergedAt }", "")
        if (error is TeaNodeError.Refused && error.reason.contains("mergedItems")) {
            teamField(document, "GetCodingProject", serializer(), variables)
        } else {
            teamField(legacyCodingDocument(document), "GetCodingProject", serializer(), variables - "isKeptWorkEnough")
        }
    }
}

@Serializable
private data class ProjectInbox(val leadMessages: List<CodingLeadMessage>)

suspend fun Connection.codingLeadMessages(projectId: String): List<CodingLeadMessage> =
    teamField(CodingTeamDocuments.CODING_LEAD_MESSAGES, "GetCodingProject", ProjectInbox.serializer(), variablesOf("project" to projectId)).leadMessages

suspend fun Connection.markCodingProjectLooked(projectId: String) {
    execute<JsonObject>(CodingTeamDocuments.MARK_CODING_PROJECT_LOOKED, variablesOf("project" to projectId))
}

suspend fun Connection.codingPrompts(projectId: String, limit: Int, offset: Int): CodingPromptPage = teamField(
    CodingTeamDocuments.LIST_CODING_PROMPTS, "ListCodingPrompts", serializer(),
    mapOf("project" to JsonPrimitive(projectId), "limit" to JsonPrimitive(limit), "offset" to JsonPrimitive(offset)),
)

suspend fun Connection.saveCodingProject(changes: Map<String, JsonElement>): CodingProject =
    teamField(CodingTeamDocuments.SAVE_CODING_PROJECT, "SaveCodingProject", serializer(), changes)

suspend fun Connection.deleteCodingProject(projectId: String) {
    execute<JsonObject>(CodingTeamDocuments.DELETE_CODING_PROJECT, variablesOf("project" to projectId))
}

suspend fun Connection.orderCodingProjects(projectIds: List<String>) {
    execute<JsonObject>(CodingTeamDocuments.ORDER_CODING_PROJECTS, mapOf("projects" to JsonArray(projectIds.map { id -> JsonPrimitive(id) })))
}

suspend fun Connection.answerProjectQuestion(questionId: String, answerText: String): CodingQuestionResult = teamField(
    CodingTeamDocuments.ANSWER_CODING_QUESTION, "AnswerCodingQuestion", serializer(), variablesOf("question" to questionId, "answerText" to answerText),
)

suspend fun Connection.postponeProjectQuestion(questionId: String): CodingQuestionResult =
    teamField(CodingTeamDocuments.POSTPONE_CODING_QUESTION, "PostponeCodingQuestion", serializer(), variablesOf("question" to questionId))

private suspend fun Connection.assign(variables: Map<String, JsonElement>): CodingAssignment = try {
    teamField(CodingTeamDocuments.ASSIGN_CODING_WORK, "AssignCodingWork", serializer(), variables)
} catch (error: Throwable) {
    // An older server always goes on with the conversation.
    if (!error.isMissingCodingField() || variables["codingWorkStart"] == JsonPrimitive(CodingWorkStart.FRESH.wireName)) throw error
    val document = CodingTeamDocuments.ASSIGN_CODING_WORK.replace(", \$codingWorkStart: String", "").replace(", codingWorkStart: \$codingWorkStart", "")
    teamField(document, "AssignCodingWork", serializer(), variables - "codingWorkStart")
}

suspend fun Connection.assignCodingWork(request: CodingWorkRequest): CodingAssignment = assign(request.variables())

suspend fun Connection.clearCodingGoal(session: TeamSession): CodingAssignment = assign(
    mapOf("computer" to JsonPrimitive(session.computerName), "pane" to JsonPrimitive(session.paneId), "isGoalCleared" to JsonPrimitive(true)),
)

/** Closes a session once it is done with what it does. */
suspend fun Connection.retireCodingSession(session: TeamSession) {
    execute<JsonObject>(CodingTeamDocuments.RETIRE_CODING_SESSION, variablesOf("computer" to session.computerName, "pane" to session.paneId))
}

suspend fun Connection.cancelCodingAssignment(assignmentId: String) {
    execute<JsonObject>(CodingTeamDocuments.CANCEL_CODING_ASSIGNMENT, variablesOf("assignmentId" to assignmentId))
}

suspend fun Connection.askCodingLead(projectId: String, text: String): AskedCodingLead =
    teamField(CodingTeamDocuments.ASK_CODING_LEAD, "AskCodingLead", serializer(), variablesOf("project" to projectId, "text" to text))
