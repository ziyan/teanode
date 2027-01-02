package com.teanode.kit.coding

import com.teanode.kit.Account
import com.teanode.kit.Connection
import com.teanode.kit.FakeServer
import com.teanode.kit.ServerAddress
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import java.util.Locale

class CodingTeamTest {
    @Test
    fun onlyTheOpenedAccountRequestsSamples() = runBlocking {
        val fake = FakeServer { _ -> 200 to """{"data":{"GetCodingAccount":{"accountKey":"selected"}}}""" }
        val account = Account(ServerAddress.parse("assistant.example.com"), "test-client", "tnt_test", "", Long.MAX_VALUE / 4, "reader")
        val opened = Connection(account, fake).codingAccount("selected")
        assertEquals("selected", opened.accountKey)
        assertTrue(String(fake.sent.single().body!!).contains("selected"))
        assertFalse(CodingTeamDocuments.GET_CODING_TEAM.contains("samples {"))
        assertTrue(CodingTeamDocuments.GET_CODING_ACCOUNT.contains("samples {"))
    }

    @Test
    fun visibleAccountsKeepOldUsageAndStopsWithoutWindows() {
        val unknown = TeamAccount(accountKey = "unknown", sessionCount = 1)
        val known = unknown.copy(accountKey = "known", usageWindows = listOf(CodingUsageWindow(windowMinutes = 300, hasReset = true)))
        val stopped = unknown.copy(accountKey = "stopped", isUsedUp = true)
        val timed = unknown.copy(accountKey = "timed", usedUpUntil = "2035-01-01T00:00:00Z")
        val team = CodingTeam(accounts = listOf(unknown, known, stopped, timed))
        assertEquals(listOf(known, stopped, timed), team.visibleAccounts)
        assertTrue(CodingTeam(accounts = listOf(unknown)).visibleAccounts.isEmpty())
    }

    @Test
    fun projectRetriesWithoutMergeDetailsOnAnOlderServer() = runBlocking {
        val fake = FakeServer { request ->
            if (String(request.body!!).contains("mergedItems")) {
                200 to """{"errors":[{"message":"Cannot query field mergedItems on ProjectActivity"}]}"""
            } else {
                200 to """{"data":{"GetCodingProject":{"activity":{"mergedAts":["2030-01-01T02:00:00Z"]}}}}"""
            }
        }
        val account = Account(ServerAddress.parse("assistant.example.com"), "test-client", "tnt_test", "", Long.MAX_VALUE / 4, "reader")
        val project = Connection(account, fake).codingProject("garden", null)
        assertEquals(2, fake.sent.size)
        assertTrue(String(fake.sent.last().body!!).contains("mergedAts"))
        assertEquals(1, project.activity?.mergedAts?.size)
        assertTrue(project.activity!!.mergedItems.isEmpty())
    }

    @Test
    fun projectStatusDecodesWithAbsentOlderFields() {
        val old = codingTeamJson.decodeFromString(CodingTeam.serializer(), """{"projects":[{"project":{"id":"garden"}}]}""")
        assertNull(old.projects.single().progressFraction)
        assertTrue(old.projects.single().project.projectSteps.isEmpty())
        assertTrue(old.computers.isEmpty())

        val current = codingTeamJson.decodeFromString(CodingTeam.serializer(), """{"accounts":[{"isUsedUp":true}],
            "computers":[{"computerSamples":[{"sampledAt":"2030-05-01T10:00:00Z","cpuUsedPercent":34}]}],
            "projects":[{"progressFraction":0.6,"progressChange":-0.05,"isPaused":true,
            "changeCounts":{"mergedTodayCount":4,"openCount":2,"failingCount":1},
            "project":{"id":"garden","headlineText":"A gate waits.","projectSteps":[{"stepLabel":"Gate","stepState":"waiting_for_person"}]}}]}""")
        assertTrue(current.accounts.single().isUsedUp)
        assertEquals(34.0, current.computers.single().computerSamples.single().cpuUsedPercent)
        assertEquals(-0.05f, current.projects.single().progressChange)
        assertEquals("Gate", current.projects.single().project.projectSteps.single().stepLabel)
    }

    @Test
    fun sessionOpeningFallsBackToItsFirstParagraph() {
        val current = TeamSession(lastAgentOpeningText = "A short beginning", lastAgentText = "A long message\n\nMore")
        assertEquals("A short beginning", current.openingText)
        assertEquals("A long message", current.copy(lastAgentOpeningText = "").openingText)
    }

    @Test
    fun suggestedAnswerIsFirstEvenWhenItIsNotAnOption() {
        val question = CodingProjectQuestion(suggestedAnswer = "Ask for a sketch", answerOptions = listOf("Keep it", "Replace it"))
        assertEquals(listOf("Ask for a sketch", "Keep it", "Replace it"), question.answerButtons)
    }
    private val teamJson = """
        {"observedAt":"2030-05-01T10:00:00Z","waitingQuestionCount":3,"somethingNew":true,
         "accounts":[{"accountKey":"a1","codingAgentKind":"claude","planName":"max 20x","computerNames":["shed"],"sessionCount":2,"isUsageLow":true,
           "usageWindows":[{"windowMinutes":300,"usedPercent":20.0},{"windowMinutes":10080,"usedPercent":94.4,"resetsAt":null,"hasReset":false}]}],
         "computers":[{"computerName":"shed","computerHealth":null},{"computerName":"porch","computerHealth":{"coreCount":8,"disks":[{"mountPath":"/","freeBytes":25,"totalBytes":100}]}}],
         "projects":[{"project":{"id":"p1","projectName":"Seedling","projectKey":"SEED","commonQuestions":null},
           "sessions":[{"computerName":"shed","paneId":"w1:p1","sessionName":"beds","isLead":true,"codingGoalState":"active","goalText":"Plan the beds","changes":null},
             {"computerName":"shed","paneId":"w1:p2","sessionName":"seeds","teamAttention":"changes_merged","herdrSessionState":"something_else",
              "question":{"questionFingerprint":"f","herdrQuestionKind":"question","questionText":"Which bed?","isMultipleChoice":false,"isFromTranscript":false,"options":[]}}],
           "shownQuestions":[{"questionLabel":"SEED-1","question":{"id":"q1","questionText":"Tomatoes or beans?","suggestedAnswer":"Beans"}}],"laterQuestionCount":2}],
         "otherSessions":[{"computerName":"porch","paneId":"p9","repositoryUrl":"https://github.com/example/pantry"}],
         "suggestedProjects":[{"projectName":"pantry","repositoryMatch":"github.com/example/pantry","sessionCount":2}],
         "assignments":[{"id":"as1","computerName":"shed","paneId":"w1:p1","goalText":"Water the beds","assignmentStatus":"waiting_for_idle"},{"id":"as2","assignmentStatus":"sent"}]}
    """.trimIndent()

    private fun team(): CodingTeam = codingTeamJson.decodeFromString(CodingTeam.serializer(), teamJson)

    @Test
    fun aTeamDecodesWithUnknownAndMissingFields() {
        val team = team()
        assertEquals("Claude Code max 20x", team.accounts.single().accountName)
        assertEquals(6, team.accounts.single().longWindow?.leftPercent)
        assertEquals(80, team.accounts.single().shortWindow?.leftPercent)
        assertTrue(team.accounts.single().isRunningOut)
        assertNull(team.computers.first().computerHealth)
        assertEquals(75, team.computers.last().computerHealth?.disks?.single()?.fullPercent)
        assertEquals(3, team.allSessions.size)
        assertEquals(2, team.waitingCount)
        assertTrue(team.projects.single().project.commonQuestions.isEmpty())
        assertEquals(listOf("Beans"), team.shownQuestions.single().question.answerButtons)
        assertEquals("something_else", team.session("shed/w1:p2")?.herdrSessionState)
        assertEquals("Which bed?", team.session("shed/w1:p2")?.screenQuestion?.questionText)
        assertEquals(listOf("as1"), team.assignments.filter { assignment -> assignment.isOpen }.map { assignment -> assignment.id })
        assertEquals("Water the beds", team.assignments.first().workText)
        assertEquals(listOf("github.com/example/pantry"), team.addableRepositories(emptyList()))
        assertTrue(team.addableRepositories(listOf("github.com/example/pantry")).isEmpty())
    }

    @Test
    fun aSessionsProgressIsANumberOrNothing() {
        val json = """{"otherSessions":[{"computerName":"shed","paneId":"p1","progressFraction":0.6,"progressText":"Writing the tests","progressReportedAt":"2030-05-01T09:00:00Z"},
            {"computerName":"shed","paneId":"p2","progressFraction":null,"progressText":"","progressReportedAt":null}]}"""
        val sessions = codingTeamJson.decodeFromString(CodingTeam.serializer(), json).otherSessions
        assertEquals(0.6f, sessions[0].progressFraction)
        assertEquals("Writing the tests", sessions[0].progressText)
        assertEquals(null, sessions[1].progressFraction)
        assertEquals(null, sessions[1].progressReportedAt)
    }

    @Test
    fun aProjectPageDecodes() {
        val json = """{"teamProject":{"project":{"id":"p1"}},"sinceAt":"2030-05-01T09:00:00Z","workItems":[
            {"teamWorkState":"merged","itemLabel":"#3","itemUrl":"https://example.com/3"},{"teamWorkState":"open","itemLabel":"#4"}],"workFailures":null}"""
        val read = codingTeamJson.decodeFromString(CodingProjectRead.serializer(), json)
        assertEquals(listOf("#3"), read.mergedItems.map { item -> item.itemLabel })
        assertEquals(listOf("#4"), read.items("open").map { item -> item.itemLabel })
        assertTrue(read.workFailures.isEmpty())
    }

    @Test
    fun hidesEmptySuggestions() {
        val move = CodingSuggestion(suggestionKind = "move")
        val page = CodingProjectRead(suggestions = listOf(CodingSuggestion(suggestionKind = "none"), move))
        assertEquals(listOf(move), page.visibleSuggestions)
    }

    @Test
    fun readyItemsAreShownOnceWithTheirProof() {
        val page = CodingProjectRead(workItems = listOf(TeamWorkItem(teamWorkState = "open", readyCommit = "abcd", proofText = "Verified")))
        assertEquals("Verified", page.items("ready").single().proofText)
        assertTrue(page.items("open").isEmpty())
    }

    @Test
    fun onlyChangedSettingsAreSent() {
        val project = CodingProject(id = "p1", projectName = "Seedling", projectKey = "SEED", leadComputerName = "shed", leadPaneId = "gone")
        val draft = CodingProjectDraft.of(project)
        assertEquals(setOf("project"), draft.changes(project, null).keys)
        assertEquals(JsonArray(emptyList()), draft.changes(project, null, emptyList())["allowedAccountKeys"])
        assertEquals(JsonPrimitive(0), draft.copy(leadMessageMinutes = 0).changes(project, null)["leadMessageMinutes"])
        val changed = draft.copy(projectName = " Garden ", matchesText = "github.com/example/seedling\n\n", leadKey = "")
        val changes = changed.changes(project, null)
        assertEquals(setOf("project", "projectName", "sessionMatches", "leadComputer", "leadPane"), changes.keys)
        assertEquals(JsonPrimitive("Garden"), changes["projectName"])
        assertEquals(JsonArray(listOf(JsonPrimitive("github.com/example/seedling"))), changes["sessionMatches"])
        assertEquals(JsonPrimitive(""), changes["leadPane"])
    }

    @Test
    fun aNewProjectSendsEverythingButWhatIsLeftEmpty() {
        val changes = CodingProjectDraft(projectName = "Pantry").changes(null, null)
        assertFalse("project" in changes)
        assertFalse("projectKey" in changes)
        assertFalse("commonQuestions" in changes)
        assertFalse("leadPane" in changes)
        assertEquals(JsonPrimitive("session"), changes["questionAsker"])
    }

    @Test
    fun workReplacingAnActiveGoalNeedsTheTick() {
        val target = team().session("shed/w1:p1")!!
        val request = CodingWorkRequest(target, goalText = "Water the beds")
        assertFalse(request.canSend)
        assertTrue(request.copy(shouldReplaceGoal = true).canSend)
        assertTrue(CodingWorkRequest(target, instructionText = "Water them").canSend)
        assertFalse(CodingWorkRequest(target).canSend)
        assertFalse(CodingWorkRequest(target, source = target, shouldReplaceGoal = true).canSend)
        val handoff = CodingWorkRequest(target, source = team().session("shed/w1:p2"), goalText = "ignored", shouldReplaceGoal = true)
        assertTrue(handoff.canSend)
        assertEquals(setOf("computer", "pane", "fromComputer", "fromPane", "shouldReplaceGoal"), handoff.variables().keys)
    }

    @Test
    fun workForASessionThatDidOtherWorkSaysHowItStarts() {
        val target = TeamSession(computerName = "shed", paneId = "w1:p4", lastAgentText = "The pond is filled.")
        val request = CodingWorkRequest(target, goalText = "Water the beds")
        assertFalse(request.canSend)
        assertTrue(request.copy(codingWorkStart = CodingWorkStart.CONTINUE).canSend)
        assertFalse(request.copy(codingWorkStart = CodingWorkStart.FRESH).canSend)
        val fresh = request.copy(taskName = "Beds", codingWorkStart = CodingWorkStart.FRESH)
        assertTrue(fresh.canSend)
        assertEquals(JsonPrimitive("fresh"), fresh.variables()["codingWorkStart"])
        assertTrue(CodingWorkRequest(target, taskName = "Beds").canSend)
        assertTrue(request.copy(target = target.copy(isLead = true)).canSend)
        assertTrue(request.copy(target = target.copy(lastAgentText = "")).canSend)
    }

    @Test
    fun sizesAreToldInGigabytesAndTerabytes() {
        assertEquals("1.5 GB", codingSizeText(1_610_612_736, Locale.US))
        assertEquals("64 GB", codingSizeText(64L * 1024 * 1024 * 1024, Locale.US))
        assertEquals("2 TB", codingSizeText(2048L * 1024 * 1024 * 1024, Locale.US))
    }

    @Test
    fun onlyAFinishedGoalCanBeCleared() {
        assertTrue(team().session("shed/w1:p2")!!.canClearGoal)
        assertFalse(team().session("shed/w1:p1")!!.canClearGoal)
    }
}
