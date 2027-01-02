package com.teanode.app.coding

import com.teanode.app.demo.DemoAnswerer
import com.teanode.app.demo.graphQLField
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import java.time.Instant
import java.time.ZonedDateTime
import java.time.temporal.ChronoUnit

// The demo's team: an invented garden planner and recipe box, run by the sessions of the demo's two computers.

private fun secondsAgo(seconds: Long): String = Instant.now().minusSeconds(seconds).toString()

private fun secondsAhead(seconds: Long): String = Instant.now().plusSeconds(seconds).toString()

private fun teamSession(
    computer: String,
    paneId: String,
    name: String,
    state: String,
    said: String,
    isLead: Boolean = false,
    kind: String = "claude",
    goal: String = "",
    attention: String = "",
    changes: String = "[]",
    commandCount: Int = 0,
    agentCount: Int = 0,
    question: String = "null",
    repository: String = "https://github.com/example/seedling",
    account: String = "claude-garden",
    progressFraction: Float? = null,
    progressText: String = "",
    retiringId: String = "",
): String =
    """{"computerName":"$computer","paneId":"$paneId","paneName":"$name","codingAgentKind":"$kind","herdrSessionState":"$state","workingDirectory":"/work/seedling","repositoryUrl":"$repository","retiringAssignmentId":"$retiringId","accountKey":"$account","sessionName":"$name","isLead":$isLead,"goalText":"$goal","codingGoalState":"${if (goal.isEmpty()) "" else "active"}","goalReason":"","lastAgentText":"$said","lastAgentOpeningText":"$said","lastAgentTextAt":"${secondsAgo(240)}","lastWrittenAt":"${secondsAgo(60)}","changes":$changes,"runningCommandCount":$commandCount,"oldestCommandAt":${if (commandCount > 0) "\"" + secondsAgo(420) + "\"" else "null"},"runningSubagentCount":$agentCount,"teamAttention":"$attention","progressFraction":$progressFraction,"progressText":"$progressText","progressReportedAt":${if (progressFraction == null) "null" else "\"" + secondsAgo(90) + "\""},"question":$question}"""

private fun leadSession() = teamSession(
    "laptop", "p1", "Garden lead", "working",
    "Merged the planting calendar. [#12](https://github.com/example/seedling/pull/12) waits for its checks, then the watering reminders go out.",
    isLead = true, goal = "Ship the spring planting planner", commandCount = 1, agentCount = 3, progressFraction = 0.6f, progressText = "Writing the tests",
    changes = """[{"changeLabel":"#12","changeUrl":"https://github.com/example/seedling/pull/12"}]""",
)

private fun gardenSessions() = listOf(
    leadSession(),
    teamSession("laptop", "p2", "Bed layout", "asking", "Two ways to show the contact link. Waiting for a choice.", attention = "asking", question = DEMO_QUESTION),
    teamSession(
        "laptop", "p3", "Frost dates", "idle", "The frost table is merged and the tests pass.", kind = "codex",
        goal = "Show the last frost date for a garden", attention = "changes_merged", account = "codex-garden", progressFraction = 1f, progressText = "Done",
    ),
)

private fun otherSessions() = listOf(
    teamSession("desk", "p4", "Seed notes", "idle", "Sorted the seed list by sowing month.", repository = "https://github.com/example/seed-notes", retiringId = "assignment-2"),
    teamSession("desk", "p5", "Seed labels", "working", "Half of the labels are printed.", repository = "https://github.com/example/seed-notes"),
)

private const val COMMON_QUESTIONS = """["What is left?","What did you finish today?","Is anything blocked?"]"""

private fun project(id: String, name: String, key: String, facts: String, lead: String = "p1", leadComputer: String = "laptop") =
    """{"id":"$id","projectName":"$name","projectKey":"$key","sessionMatches":["github.com/example/seedling"],"leadComputerName":"${if (lead.isEmpty()) "" else leadComputer}","leadPaneId":"$lead","isLeadKeptRunning":true,"questionAsker":"session","questionsShownMost":2,"commonQuestions":$COMMON_QUESTIONS,"statusUpdateMinutes":60,"commandPromptPolicy":"always_yes","isAskingBeforeDelete":true,"isAskingBeforeSudoOrForcePush":true,"factRows":$facts,"factsPublishedAt":"${secondsAgo(600)}","lastLookedAt":"${secondsAgo(7_200)}"}"""

private fun question(id: String, label: String, project: String, text: String, detail: String, options: String, suggested: String, isUrgent: Boolean = false) =
    """{"questionLabel":"$label","projectName":"$project","question":{"id":"$id","questionText":"$text","questionDetail":"$detail","suggestedAnswer":"$suggested","answerOptions":$options,"isUrgent":$isUrgent,"askerName":"Garden lead","askerComputerName":"laptop","createdAt":"${secondsAgo(900)}"}}"""

private fun gardenQuestions() = listOf(
    question(
        "question-1", "SEED-4", "Seedling", "Should the planner remind about watering in the morning or the evening?",
        "Both work with the weather check. Morning is what most gardens do.", """["Morning","Evening"]""", "Morning", isUrgent = true,
    ),
    question("question-2", "SEED-5", "Seedling", "May the old seed import be removed?", "Nothing reads it since the new list.", "[]", "Yes, remove it"),
)

private fun gardenProject() =
    """{"project":${project("seedling", "Seedling", "SEED", """[{"factLabel":"Build time","factValue":"2 min 10 s"},{"factLabel":"Plants listed","factValue":"148"}]""")},"sessions":[${gardenSessions().joinToString(",")}],"projectFolders":[{"computerName":"laptop","workingDirectory":"~/work/seedling","sessionCount":3},{"computerName":"desk","workingDirectory":"~/work/seedling","sessionCount":1}],"isLeadMissing":false,"workingSessionCount":1,"attentionCount":2,"shownQuestions":[${gardenQuestions().joinToString(",")}],"laterQuestionCount":2}"""

private fun pantryProject() =
    """{"project":${project("pantry", "Pantry", "PAN", "[]", lead = "")},"sessions":[],"isLeadMissing":false,"workingSessionCount":0,"attentionCount":0,"shownQuestions":[${question("question-3", "PAN-1", "Pantry", "Grams or cups for the soup recipes?", "", """["Grams","Cups"]""", "Grams")}],"laterQuestionCount":0}"""

private fun overviewProject(id: String, name: String, report: String, extra: String, sessions: String = "[]", questions: String = "[]", lead: String = "", leadComputer: String = "laptop") =
    """{"project":${project(id, name, name.uppercase().take(3), "[]", lead = lead, leadComputer = leadComputer).dropLast(1)},$report},"sessions":$sessions,"isLeadMissing":false,"workingSessionCount":1,"attentionCount":0,"shownQuestions":$questions,"laterQuestionCount":0,$extra}"""

private fun overviewGardenProject(): String {
    val gardenQuestion = question(
        "garden-question", "GAR-1", "Garden", "Keep the old gate, or order a new one?",
        "", """["Order a new one","Keep it"]""", "Order a new one",
    )
    return overviewProject(
    "garden", "Garden",
    """"progressFraction":0.6,"headlineText":"Paths are laid. The greenhouse is moving, and the gate waits for you.","projectSteps":[{"stepLabel":"Paths","stepState":"done"},{"stepLabel":"Pond","stepState":"done"},{"stepLabel":"Gate","stepState":"waiting_for_person"},{"stepLabel":"Greenhouse","stepState":"in_progress"},{"stepLabel":"Lights","stepState":"not_started"}],"nextText":"the lights, about 2 h","pictureAttachmentId":"garden-picture","reportedAt":"${secondsAgo(300)}"""",
    """"progressFraction":0.6,"progressChange":0.18,"changeSinceAt":"${secondsAgo(3600)}","isPaused":false,"changeCounts":{"mergedTodayCount":4,"openCount":2,"failingCount":1},"pictureUrl":"/demo/feed/media/project-garden/1600/900"""",
    sessions = "[${teamSession("laptop", "p1", "Garden lead", "working", "The paths are laid, and the gate waits for a choice.", isLead = true)},${teamSession("laptop", "p6", "Greenhouse", "working", "Moving the frame", progressFraction = 0.35f)},${teamSession("desk", "p7", "Paths", "working", "Washing them down", progressFraction = 0.9f)}]",
    questions = "[$gardenQuestion]",
    lead = "p1",
)
}

private fun overviewKitchenProject() = overviewProject(
    "kitchen", "Kitchen", "\"headlineText\":\"\"", "\"isPaused\":false,\"changeCounts\":null,\"pictureUrl\":\"\"",
    sessions = "[${teamSession("tower", "p9", "Kitchen lead", "working", "The new tiles are live. Only the sink is left, and its checks are running.", isLead = true)}]",
    lead = "p9",
    leadComputer = "tower",
)

private fun overviewWorkshopProject() = overviewProject(
    "workshop", "Workshop", """"progressFraction":0.72,"headlineText":"The second bench waits for a test.","projectSteps":[{"stepLabel":"First bench","stepState":"done"},{"stepLabel":"Second bench","stepState":"in_progress"},{"stepLabel":"Saw","stepState":"not_started"}]""",
    """"progressFraction":0.72,"isPaused":true,"pausedUntil":"${secondsAhead(3600)}","changeCounts":{"mergedTodayCount":0,"openCount":2,"failingCount":0}""",
    sessions = "[${teamSession("attic", "p10", "Workshop lead", "idle", "The second bench waits for a test.", isLead = true)}]",
    lead = "p10",
    leadComputer = "attic",
)

private fun assignments() =
    """[{"id":"assignment-1","computerName":"laptop","paneId":"p3","paneName":"Frost dates","taskName":"Harvest calendar","goalText":"Show when each bed can be harvested, week by week.","instructionText":"Start with the beans, then the squash.","sourcePaneName":"","assignmentStatus":"waiting_for_idle","failureText":"","createdAt":"${secondsAgo(300)}"}]"""

private fun demoAccounts(shouldIncludeSamples: Boolean): List<String> {
    fun forecast(week: Int, isLow: Boolean, reset: String): String {
        val projectedAt = if (isLow) secondsAhead(48_000) else reset
        val projection = """{"observedAt":"${secondsAgo(120)}","projectedAt":"$projectedAt","projectedPercent":${if (isLow) 100 else week + 25},
            "isWarning":$isLow,"isAverage":false,"isStale":false,"isFirst":true"""
        if (!shouldIncludeSamples) return "$projection}"
        val samples = listOf(1, 8, 11, 26, 35, 57, 61, 66, 70, 77, 81, 96, 100).mapIndexed { index, fraction ->
            """{"observedAt":"${secondsAgo((12 - index) * 26_000L + 120)}","usedPercent":${week * fraction / 100.0}}"""
        }
        return """$projection,"samples":[${samples.joinToString(",")}]}"""
    }

    fun account(key: String, kind: String, plan: String, computers: String, sessionCount: Int, week: Int, hours: Int, isLow: Boolean, accountEmail: String = "gardener@example.com", reset: String = secondsAhead(3 * 86_400)) =
        """{"accountKey":"$key","codingAgentKind":"$kind","accountEmail":"$accountEmail","organizationName":"","planName":"$plan","computerNames":$computers,"sessionCount":$sessionCount,"usageObservedAt":"${secondsAgo(120)}","usageWindows":[{"windowMinutes":10080,"forecast":${forecast(week, isLow, reset)},"usedPercent":$week,"resetsAt":"$reset","hasReset":false},{"windowMinutes":300,"usedPercent":$hours,"resetsAt":"${secondsAhead(7_200)}","hasReset":false}],"isUsageLow":$isLow}"""

    return listOf(
        account("claude-garden", "claude", "Max", """["laptop","desk"]""", 3, week = 93, hours = 41, isLow = true, accountEmail = "a@x.test"),
        account("claude-home", "claude", "home", """["tower"]""", 1, week = 26, hours = 20, isLow = false),
        account("codex-garden", "codex", "Pro", """["laptop"]""", 1, week = 22, hours = 8, isLow = false),
        account("codex-home", "codex", "home", """["attic"]""", 1, week = 42, hours = 12, isLow = false),
        account("claude-lab", "claude", "Max", """["desk"]""", 1, week = 7, hours = 4, isLow = false, accountEmail = "b@x.test"),
    )
}

private fun demoTeam(): String {
    val accounts = demoAccounts(shouldIncludeSamples = false)
    val computers = listOf(
        """{"computerName":"laptop","sessionCount":3,"workingSessionCount":1,"isProgramTooOld":false,"isAnswering":true,"computerHealth":{"loadAverage":3.4,"coreCount":8,"cpuUsedPercent":37,"memoryUsedBytes":12884901888,"memoryTotalBytes":34359738368,"temperatureCelsius":61,"disks":[{"mountPath":"/","freeBytes":128849018880,"totalBytes":536870912000},{"mountPath":"/data","freeBytes":1649267441664,"totalBytes":2199023255552}]},"computerSamples":[{"sampledAt":"${secondsAgo(600)}","cpuUsedPercent":20},{"sampledAt":"${secondsAgo(300)}","cpuUsedPercent":38},{"sampledAt":"${secondsAgo(60)}","cpuUsedPercent":34}]}""",
        """{"computerName":"desk","sessionCount":1,"workingSessionCount":0,"isProgramTooOld":true,"isAnswering":true,"computerHealth":null,"computerSamples":[]}""",
        """{"computerName":"tower","sessionCount":0,"workingSessionCount":0,"isAnswering":true,"computerHealth":{"cpuUsedPercent":73,"memoryUsedBytes":12884901888,"memoryTotalBytes":17179869184,"temperatureCelsius":74},"computerSamples":[{"sampledAt":"${secondsAgo(600)}","cpuUsedPercent":60},{"sampledAt":"${secondsAgo(300)}","cpuUsedPercent":70},{"sampledAt":"${secondsAgo(60)}","cpuUsedPercent":73}]}""",
        """{"computerName":"attic","sessionCount":0,"workingSessionCount":0,"isAnswering":true,"computerHealth":{"cpuUsedPercent":9,"memoryUsedBytes":4294967296,"memoryTotalBytes":17179869184,"temperatureCelsius":41},"computerSamples":[{"sampledAt":"${secondsAgo(600)}","cpuUsedPercent":8},{"sampledAt":"${secondsAgo(300)}","cpuUsedPercent":10},{"sampledAt":"${secondsAgo(60)}","cpuUsedPercent":9}]}""",
        """{"computerName":"porch","sessionCount":0,"workingSessionCount":0,"isAnswering":false,"computerHealth":null,"computerSamples":[]}""",
    )
    return """{"observedAt":"${Instant.now()}","waitingQuestionCount":5,"accounts":[${accounts.joinToString(",")}],"computers":[${computers.joinToString(",")}],"projects":[${overviewGardenProject()},${overviewKitchenProject()},${overviewWorkshopProject()},${gardenProject()},${pantryProject()}],"otherSessions":[${otherSessions().joinToString(",")}],"suggestedProjects":[{"projectName":"seed-notes","repositoryMatch":"github.com/example/seed-notes","sessionCount":2}],"assignments":${assignments()}}"""
}

private fun workItem(state: String, label: String, title: String, checks: String = "", isDraft: Boolean = false, hasConflict: Boolean = false, session: String = "", changedSecondsAgo: Long = 25_000, proofText: String = "") =
    """{"readyCommit":"${if (proofText.isNotEmpty()) "ab12".repeat(10) else ""}","proofText":"$proofText","teamWorkState":"$state","itemLabel":"$label","itemTitle":"$title","itemUrl":"https://github.com/example/seedling/pull/${label.drop(1)}","isChange":true,"isDraft":$isDraft,"hasConflict":$hasConflict,"changeChecksState":"$checks","updatedAt":"${secondsAgo(changedSecondsAgo)}","mergedAt":${if (state == "merged") "\"${secondsAgo(changedSecondsAgo)}\"" else "null"},"sessionName":"$session","computerName":""}"""

private fun demoProject(projectId: String): String {
    val teamProject = when (projectId) {
        "garden" -> overviewGardenProject()
        "kitchen" -> overviewKitchenProject()
        "workshop" -> overviewWorkshopProject()
        "pantry" -> pantryProject()
        else -> gardenProject()
    }
    val workItems = if (projectId == "pantry") emptyList() else listOf(
        workItem("open", "#16", "Show soil volume per bed", checks = "passed", proofText = "The totals match for raised and level beds."),
        workItem("merged", "#9", "Add the planting calendar", checks = "passed"),
        workItem("merging", "#12", "Watering reminders", checks = "running", session = "Garden lead", changedSecondsAgo = 300),
        workItem("open", "#13", "Raised bed layout", checks = "failed", hasConflict = true, session = "Bed layout"),
        workItem("in_work", "#14", "Frost date table", isDraft = true, session = "Frost dates"),
        workItem("not_started", "#15", "Print a sowing plan for the shed", changedSecondsAgo = 400_000),
    )
    val metGoals = if (projectId == "pantry") "[]" else """["Frost dates"]"""
    val activity = demoProjectActivity()
    val reports = """[
        {"id":"beds","senderName":"Raised beds","createdAt":"${secondsAgo(60)}","isUrgent":false,"messageText":"The plans now show how much soil each bed needs."},
        {"id":"gate","senderName":"Garden gate","createdAt":"${secondsAgo(420)}","toldAt":"${secondsAgo(420)}","isUrgent":true,"messageText":"The latch test failed. I am checking the hinge."},
        {"id":"pump","senderName":"Pond pump","createdAt":"${secondsAgo(1080)}","toldAt":"${secondsAgo(900)}","isUrgent":false,"messageText":"The new timer passed the overnight test."}
    ]"""
    return """{"accountChoices":[{"accountKey":"claude-garden","accountLabel":"Claude Code Max"},
      {"accountKey":"claude-home","accountLabel":"Claude Code Home"},{"accountKey":"codex-garden","accountLabel":"Codex Pro"}],
      "allowedAccountKeys":["claude-garden","claude-home"],"freshStartNotice":"Claude Code can leave background commands running after /clear. Include how to find them in the note.",
      "suggestions":[{"suggestionId":"move","suggestionKind":"move","accountLabel":"Claude Code Max","targetAccountLabel":"Claude Code Home",
      "computerName":"tower","codingAgentKind":"claude","sessionNames":["Bed layout","Garden lead"],"waitingNames":["Seed list"],"pausedNames":["Frost dates"],
      "isUrgent":true,"projectedAt":"${secondsAhead(10800)}","resetsAt":"${secondsAhead(46200)}","targetResetsAt":"${secondsAhead(61200)}",
      "targetProjectedPercent":84,"workingCount":2,"idleCount":1,"openChangeCount":3,"waitingCount":1,"usedPercent":96,"cpuUsedPercent":27,"memoryUsedPercent":46,"diskFreeGb":123}],
      "leadMessages":$reports,"leadWaitingCount":1,"teamProject":$teamProject,"sinceAt":"${secondsAgo(7_200)}","workItems":[${workItems.joinToString(",")}],"workFailures":[],"isWorkTruncated":false,"metGoalSessionNames":$metGoals,"answeredPromptCount":${if (projectId == "pantry") 0 else 3},"activity":$activity}"""
}

internal fun demoProjectActivity(): String {
    val start = ZonedDateTime.now().truncatedTo(ChronoUnit.HOURS).minusHours(23).toInstant()
    val samples = listOf(
        1, 1, 2, 2, 3, 4, 4, 3, 4, 6, 5, 4, null, null, 2, 2, 3, 4, 3, 2, 1, 1, 2, 3,
        3, 4, 3, 3, 4, 5, 6, 7, 6, 5, 6, 6, 7, 6, 4, 4, 5, 5, 6, 7, 6, 5, 6, 6,
    )
    val titles = listOf("Quieter pump", "Label the greenhouse beds", "Fix the gate latch", "Seed list for spring", "Keep the pond filter running at night")
    val mergeCounts = listOf(2, 3, 1, 2, 4, 1, 0, 2, 3, 1, 0, 1, 2, 0, 3, 4, 2, 5, 2, 1, 3, 2, 1, 0)
    val merges = mergeCounts.flatMapIndexed { hour, mergeCount ->
        List(mergeCount) { index -> start.plusSeconds(hour * 3600L + index * 600L) to titles[index] }
    }
    val items = merges.mapIndexed { index, (mergedAt, title) ->
        val number = index + 20
        """{"itemLabel":"#$number","itemTitle":"$title","itemUrl":"https://example.org/garden/$number","mergedAt":"$mergedAt"}"""
    }
    val times = merges.joinToString(",") { (mergedAt, _) -> "\"$mergedAt\"" }
    return """{"activityStartsAt":"$start","activityStepMinutes":30,"workingSessionCounts":$samples,"mergedAts":[$times],"mergedItems":[${items.joinToString(",")}]}"""
}

private fun demoPrompts() =
    """{"totalCount":2,"prompts":[{"computerName":"laptop","paneName":"Garden lead","promptText":"Bash command\nnpm test -- planting","answeredWith":"Yes","createdAt":"${secondsAgo(1_200)}"},{"computerName":"laptop","paneName":"Frost dates","promptText":"Bash command\ngit fetch origin","answeredWith":"Yes","createdAt":"${secondsAgo(5_400)}"}]}"""

private const val DEMO_ASSIGNMENT =
    """{"id":"assignment-2","computerName":"laptop","paneId":"p1","paneName":"Garden lead","taskName":"","goalText":"","instructionText":"","sourcePaneName":"","assignmentStatus":"waiting_for_idle","failureText":"","createdAt":"2030-05-01T10:00:00Z"}"""

/** What demo mode answers for the team of coding sessions. */
val codingTeamDemoAnswerers: List<DemoAnswerer> = listOf(
    graphQLField("ApplyCodingSuggestion") { _ -> "true" },
    graphQLField("FreshStartCodingLead") { _ -> """"The lead will start afresh when idle."""" },
    graphQLField("GetCodingTeam") { _ -> demoTeam() },
    graphQLField("GetCodingAccount") { variables ->
        demoAccounts(shouldIncludeSamples = true).firstOrNull { account -> Json.parseToJsonElement(account).jsonObject["accountKey"] == variables["accountKey"] } ?: "null"
    },
    graphQLField("GetCodingProject") { variables -> demoProject((variables["project"] as? JsonPrimitive)?.content ?: "seedling") },
    graphQLField("ListCodingPrompts") { _ -> demoPrompts() },
    graphQLField("MarkCodingProjectLooked") { _ -> "true" },
    graphQLField("SaveCodingProject") { _ -> project("seedling", "Seedling", "SEED", "[]") },
    graphQLField("DeleteCodingProject") { _ -> "true" },
    graphQLField("OrderCodingProjects") { _ -> """[{"id":"seedling"}]""" },
    graphQLField("AnswerCodingQuestion") { _ -> """{"waitingCount":1,"deliveryText":"Typed into Garden lead"}""" },
    graphQLField("PostponeCodingQuestion") { _ -> """{"waitingCount":1,"deliveryText":""}""" },
    graphQLField("AssignCodingWork") { _ -> DEMO_ASSIGNMENT },
    graphQLField("RetireCodingSession") { _ -> """{"id":"assignment-2"}""" },
    graphQLField("CancelCodingAssignment") { _ -> """{"id":"assignment-1"}""" },
    graphQLField("AskCodingLead") { _ -> """{"herdrSessionState":"working"}""" },
)
