import XCTest

@testable import TeaNodeKit

final class CodingTeamTests: XCTestCase {
    func testVisibleAccountsKeepOldUsageAndStopsWithoutWindows() {
        func account(_ key: String, windows: [CodingUsageWindow] = [], isUsedUp: Bool = false, until: String? = nil) -> CodingAccount {
            CodingAccount(accountKey: key, codingAgentKind: "codex", accountEmail: "", organizationName: nil,
                          planName: "", computerNames: [], sessionCount: 1, usageWindows: windows,
                          isUsageLow: false, isUsedUp: isUsedUp, usedUpUntil: until)
        }
        let oldWindow = CodingUsageWindow(windowMinutes: 300, usedPercent: 0, resetsAt: nil, hasReset: true, forecast: nil)
        let accounts = [account("unknown"), account("known", windows: [oldWindow]),
                        account("stopped", isUsedUp: true), account("timed", until: "2035-01-01T00:00:00Z")]
        let team = CodingTeam(observedAt: "", accounts: accounts, computers: [], projects: [], otherSessions: [],
                              suggestedProjects: [], assignments: [])
        XCTAssertEqual(team.visibleAccounts.map(\.accountKey), ["known", "stopped", "timed"])
    }

    func testOnlyTheOpenedAccountRequestsSamples() async throws {
        let (client, fake) = try connection(answering: """
        {"data":{"GetCodingAccount":{"accountKey":"selected","codingAgentKind":"codex","accountEmail":"","planName":"",
          "computerNames":[],"sessionCount":0,"usageWindows":[],"isUsageLow":false}}}
        """)
        let account = try await client.codingAccount(accountKey: "selected")
        XCTAssertEqual(account.accountKey, "selected")
        XCTAssertEqual(try sentVariables(fake), ["accountKey": .string("selected")])
        XCTAssertFalse(Documents.getCodingTeam.contains("samples {"))
        XCTAssertTrue(Documents.getCodingAccount.contains("samples {"))
    }

    func testEachCodingAgentIsCalledByItsOwnName() {
        XCTAssertEqual(CodingTeam.agentKinds.map(CodingTeam.agentName), ["Claude Code", "Codex", "Antigravity", "Grok"])
        XCTAssertEqual(CodingTeam.agentName("example-agent"), "example-agent", "one the app does not know is not called Claude Code")
    }

    func testReturnFromCodingQuestions() {
        let waiting = CodingQuestionRoute.waiting
        let project = CodingQuestionRoute.project("garden")
        let notification = CodingQuestionRoute.notification("garden")
        for route in [waiting, project, notification] {
            XCTAssertEqual(route.afterAnswer(isCurrent: false, hasMoreQuestions: false), .stay)
            XCTAssertEqual(route.afterAnswer(isCurrent: false, hasMoreQuestions: true), .stay)
        }
        XCTAssertEqual(project.afterAnswer(isCurrent: true, hasMoreQuestions: true), .stay)
        XCTAssertEqual(project.afterAnswer(isCurrent: true, hasMoreQuestions: false), .close)
        for route in [waiting, notification] {
            XCTAssertEqual(route.afterAnswer(isCurrent: true, hasMoreQuestions: true), .skipParent)
            XCTAssertEqual(route.afterAnswer(isCurrent: true, hasMoreQuestions: false), .returnToCoding)
        }
    }

    private func connection(answering body: String) throws -> (Connection, FakeServer) {
        let fake = FakeServer { _ in (200, body) }
        let account = Account(
            server: try ServerAddress(parsing: "assistant.example.com"), clientId: "test-client", accessToken: "tnt_test", refreshToken: "",
            expiresAt: Date().addingTimeInterval(3600), username: "robin")
        return (Connection(account: account, transport: fake), fake)
    }

    private func sentVariables(_ fake: FakeServer) throws -> [String: JSONValue] {
        let body = try JSONDecoder().decode([String: JSONValue].self, from: fake.sent.last?.httpBody ?? Data())
        guard case .object(let variables) = body["variables"] else {
            XCTFail("no variables")
            return [:]
        }
        return variables
    }

    private func sessionJSON(paneId: String, isLead: Bool, question: String = "null") -> String {
        """
        {"computerName":"laptop","paneId":"\(paneId)","paneName":"website","codingAgentKind":"claude","herdrSessionState":"idle",
         "repositoryUrl":"","accountKey":"a","sessionName":"Footer","isLead":\(isLead),"goalText":"","codingGoalState":"","goalReason":"",
         "lastAgentText":"","lastAgentTextAt":null,"changes":[],"runningCommandCount":0,"oldestCommandAt":null,"runningSubagentCount":0,
         "teamAttention":"","progressFraction":\(isLead ? "0.6" : "null"),"progressText":"","retiringAssignmentId":"","question":\(question)}
        """
    }

    func testTheBadgeCountsScreensAndShownQuestionsButNotLaterOnes() async throws {
        let form = #"{"questionFingerprint":"f","herdrQuestionKind":"question","questionText":"Go on?","isMultipleChoice":false,"isFromTranscript":false,"options":[]}"#
        let asked = #"{"questionLabel":"WEB-1","projectName":"Website","question":{"id":"q1","questionText":"With tax?","questionDetail":"","suggestedAnswer":"Yes","answerOptions":[],"isUrgent":false,"askerName":"","askerComputerName":"","createdAt":"2033-03-04T15:30:00Z"}}"#
        let project = #"{"id":"website","projectName":"Website","projectKey":"WEB","sessionMatches":[],"leadComputerName":"laptop","leadPaneId":"p1","isLeadKeptRunning":true,"questionAsker":"lead","questionsShownMost":1,"commonQuestions":[],"statusUpdateMinutes":0,"commandPromptPolicy":"ask","isAskingBeforeDelete":true,"isAskingBeforeSudoOrForcePush":true,"factRows":[]}"#
        let (connection, _) = try connection(
            answering: """
                {"data":{"GetCodingTeam":{"observedAt":"2033-03-04T15:30:00Z","accounts":[],"computers":[],
                 "projects":[{"project":\(project),"sessions":[\(sessionJSON(paneId: "p1", isLead: true))],"projectFolders":[{"computerName":"laptop","workingDirectory":"~/website","sessionCount":1}],"isLeadMissing":false,
                   "workingSessionCount":0,"attentionCount":0,"shownQuestions":[\(asked)],"laterQuestionCount":3}],
                 "otherSessions":[\(sessionJSON(paneId: "p2", isLead: false, question: form))],
                 "suggestedProjects":[{"projectName":"pantry","repositoryMatch":"github.com/example/pantry","sessionCount":2}],"assignments":[]}}}
                """)
        let team = try await connection.codingTeam()
        XCTAssertEqual(team.waitingCount, 2)
        XCTAssertEqual(team.laterQuestionCount, 3)
        XCTAssertEqual(team.projects.first?.lead?.paneId, "p1")
        XCTAssertEqual(team.projects.first?.projectFolders.first?.workingDirectory, "~/website")
        XCTAssertEqual(team.projects.first?.lead?.progressFraction, 0.6)
        XCTAssertNil(team.otherSessions.first?.progressFraction)
        XCTAssertEqual(team.suggestedProjects.first?.repositoryMatch, "github.com/example/pantry")
        // With no options of its own, a question offers what it suggests.
        XCTAssertEqual(team.shownQuestions.first?.answers, ["Yes"])
    }

    private var projectJSON: String {
        let project = #"{"id":"garden","projectName":"Garden","projectKey":"GAR","sessionMatches":[],"leadComputerName":"laptop","leadPaneId":"p1","isLeadKeptRunning":true,"questionAsker":"lead","questionsShownMost":1,"commonQuestions":[],"statusUpdateMinutes":0,"commandPromptPolicy":"ask","isAskingBeforeDelete":true,"isAskingBeforeSudoOrForcePush":true,"factRows":[],"headlineText":"The gate waits.","projectSteps":[{"stepLabel":"Gate","stepState":"waiting_for_person"}]}"#
        return #"{"project":\#(project),"sessions":[\#(sessionJSON(paneId: "p1", isLead: true))],"projectFolders":[],"isLeadMissing":false,"workingSessionCount":1,"attentionCount":0,"shownQuestions":[],"laterQuestionCount":0,"progressFraction":0.6,"progressChange":0.18,"isPaused":false,"pictureUrl":"/picture"}"#
    }

    func testProjectStatusAndOpeningTextDecodeWhenPresentOrAbsent() throws {
        let payload = projectJSON
        let status = try JSONDecoder().decode(CodingTeamProject.self, from: Data(payload.utf8))
        XCTAssertEqual(status.progressFraction, 0.6)
        XCTAssertEqual(status.progressChange, 0.18)
        XCTAssertEqual(status.project.projectSteps?.first?.stepState, "waiting_for_person")
        XCTAssertEqual(status.pictureUrl, "/picture")
        XCTAssertNil(status.changeCounts)
        XCTAssertEqual(status.lead?.openingText, "")
        let olderPayload = payload
            .replacingOccurrences(of: "progressFraction", with: "oldProgressFraction")
            .replacingOccurrences(of: "progressChange", with: "oldProgressChange")
            .replacingOccurrences(of: "isPaused", with: "oldIsPaused")
            .replacingOccurrences(of: "pictureUrl", with: "oldPictureUrl")
        let older = try JSONDecoder().decode(CodingTeamProject.self, from: Data(olderPayload.utf8))
        XCTAssertNil(older.progressFraction)
    }

    func testOlderCodingTeamQueryOmitsOrganizationName() {
        XCTAssertTrue(Documents.getCodingTeam.contains(" organizationName"))
        XCTAssertFalse(Documents.getCodingTeamBeforeStatus.contains(" organizationName"))
    }

    @MainActor
    func testReplyDraftBelongsToItsQuestion() {
        let drafts = CodingQuestionDrafts()
        let first = drafts[.project("first")]
        first.text = "First reply"
        first.isBusy = true
        let second = drafts[.project("second")]
        XCTAssertEqual(second.text, "")
        XCTAssertFalse(second.isBusy)
        second.text = "Second reply"
        first.isBusy = false
        XCTAssertEqual(drafts[.project("first")].text, "First reply")
        second.answered()
        XCTAssertEqual(drafts[.project("second")].text, "")
        XCTAssertEqual(first.text, "First reply")
    }

    @MainActor
    func testSessionQuestionStateBelongsToPaneAndFingerprint() {
        let drafts = CodingQuestionDrafts()
        let key = CodingQuestionDrafts.Key.session(computer: "desktop", paneId: "left", fingerprint: "fruit")
        drafts[key].chosen = [1]
        drafts[key].isShowingDetails = true
        XCTAssertTrue(drafts[.session(computer: "desktop", paneId: "right", fingerprint: "fruit")].chosen.isEmpty)
        XCTAssertFalse(drafts[.session(computer: "desktop", paneId: "left", fingerprint: "color")].isShowingDetails)
        XCTAssertEqual(drafts[key].chosen, [1])
        XCTAssertTrue(drafts[key].isShowingDetails)
    }

    func testPostponedQuestionReturnsAfterFourHours() {
        let now = Date(timeIntervalSince1970: 2_000_000_000)
        var postponement = CodingQuestionPostponement()
        postponement.postpone(id: "first", now: now)
        XCTAssertTrue(postponement.isPostponed(id: "first", now: now.addingTimeInterval(4 * 60 * 60 - 1)))
        XCTAssertFalse(postponement.isPostponed(id: "first", now: now.addingTimeInterval(4 * 60 * 60)))
        XCTAssertFalse(postponement.isPostponed(id: "second", now: now))
    }

    func testAccountRecoveryUsesTheLastExhaustedWindowOrTheStressedWindow() throws {
        func account(weekPercent: Int, shortPercent: Int, isUsedUp: Bool) throws -> CodingAccount {
            let payload = """
                {"accountKey":"a","codingAgentKind":"codex","accountEmail":"a@example.invalid","planName":"Starter",
                 "computerNames":[],"sessionCount":0,"isUsageLow":true,"isUsedUp":\(isUsedUp),
                 "usageWindows":[
                   {"windowMinutes":10080,"usedPercent":\(weekPercent),"resetsAt":"2033-03-05T00:00:00Z","hasReset":false},
                   {"windowMinutes":300,"usedPercent":\(shortPercent),"resetsAt":"2033-03-04T16:00:00Z","hasReset":false}]}
                """
            return try JSONDecoder().decode(CodingAccount.self, from: Data(payload.utf8))
        }
        XCTAssertEqual(try account(weekPercent: 100, shortPercent: 100, isUsedUp: true).recoveryAt, "2033-03-05T00:00:00Z")
        XCTAssertEqual(try account(weekPercent: 95, shortPercent: 20, isUsedUp: false).recoveryAt, "2033-03-05T00:00:00Z")
        XCTAssertEqual(try account(weekPercent: 25, shortPercent: 92, isUsedUp: false).recoveryAt, "2033-03-04T16:00:00Z")
    }

    func testSuggestedAnswerPrecedesDifferentOptions() throws {
        let data = Data(#"{"questionLabel":"GAR-1","projectName":"Garden","question":{"id":"q1","questionText":"Choose a gate","questionDetail":"","suggestedAnswer":"Steel","answerOptions":["Wood","Stone"],"isUrgent":false,"askerName":"","askerComputerName":"","createdAt":"2033-03-04T15:30:00Z"}}"#.utf8)
        let question = try JSONDecoder().decode(CodingProjectQuestion.self, from: data)
        XCTAssertEqual(question.answers, ["Steel", "Wood", "Stone"])
    }

    func testReadyItemHasOneGroupAndEmptySuggestionsAreHidden() throws {
        let page = try JSONDecoder().decode(CodingProjectRead.self, from: Data("""
            {"teamProject":\(projectJSON),"sinceAt":"","workFailures":[],"isWorkTruncated":false,"metGoalSessionNames":[],
             "answeredPromptCount":0,"workItems":[
               {"readyCommit":"ab12ab12ab12ab12","teamWorkState":"open","itemLabel":"#3","itemTitle":"Planting plan",
                "itemUrl":"","isDraft":false,"hasConflict":false,"changeChecksState":"passed","sessionName":"Seed list"}],
             "suggestions":[
               {"suggestionId":"empty","suggestionKind":"none","accountLabel":"","targetAccountLabel":"","computerName":"",
                "codingAgentKind":"","sessionNames":[],"waitingNames":[],"pausedNames":[],"isUrgent":false,"isUsedUp":false,
                "workingCount":0,"idleCount":0,"openChangeCount":0,"waitingCount":0,"usedPercent":0,"targetProjectedPercent":0,
                "cpuUsedPercent":0,"memoryUsedPercent":0,"diskFreeGb":0}]}
            """.utf8))
        XCTAssertTrue(page.visibleSuggestions.isEmpty)
        XCTAssertTrue(page.items(in: "open").isEmpty)
        let change = try XCTUnwrap(page.items(in: "ready").first)
        XCTAssertEqual(change.shortReadyCommit, "ab12ab12a")
        XCTAssertEqual(change.readyCommit, "ab12ab12ab12ab12")
    }

    func testClearingEveryAllowedAccountIsExplicit() {
        var change = CodingProjectChange()
        XCTAssertNil(change.variables(projectId: "garden")["allowedAccountKeys"])
        change.allowedAccountKeys = []
        XCTAssertEqual(change.variables(projectId: "garden")["allowedAccountKeys"], .array([]))
    }

    func testStartAfreshKeepsTheNote() async throws {
        let (client, fake) = try connection(answering: #"{"data":{"FreshStartCodingLead":"Accepted"}}"#)
        let notice = try await client.freshStartCodingLead(projectId: "garden", noteText: "First\nSecond")
        XCTAssertEqual(notice, "Accepted")
        XCTAssertEqual(try sentVariables(fake)["noteText"], .string("First\nSecond"))
    }

    func testOnlyWhatWasChangedOfAProjectIsSent() throws {
        var change = CodingProjectChange()
        change.leadMessageMinutes = 0
        change.questionsShownMost = 0
        change.leadPaneId = ""
        XCTAssertEqual(change.variables(projectId: "website"), ["project": .string("website"), "leadMessageMinutes": .number(0), "questionsShownMost": .number(0), "leadPane": .string("")])
    }

    func testAHandoffNamesBothSessionsAndNoEmptyFields() async throws {
        let answer = #"{"data":{"AssignCodingWork":{"id":"1","computerName":"desk","paneId":"p2","paneName":"Notes","taskName":"","goalText":"","instructionText":"","sourcePaneName":"Footer","assignmentStatus":"waiting_for_handoff","failureText":""}}}"#
        let (connection, fake) = try connection(answering: answer)
        var work = CodingWork()
        work.sourceComputerName = "laptop"
        work.sourcePaneId = "p1"
        let assignment = try await connection.assignCodingWork(computerName: "desk", paneId: "p2", work: work)
        XCTAssertTrue(assignment.isOpen)
        XCTAssertEqual(
            try sentVariables(fake), ["computer": .string("desk"), "pane": .string("p2"), "fromComputer": .string("laptop"), "fromPane": .string("p1")])
    }

    func testWorkSaysHowASessionStarts() {
        var work = CodingWork()
        work.taskName = "Pond"
        XCTAssertNil(work.variables(computerName: "desk", paneId: "p2")["codingWorkStart"])
        work.codingWorkStart = .fresh
        XCTAssertEqual(work.variables(computerName: "desk", paneId: "p2")["codingWorkStart"], .string("fresh"))
        work.codingWorkStart = .continue
        XCTAssertEqual(work.variables(computerName: "desk", paneId: "p2")["codingWorkStart"], .string("continue"))
        // An older server is asked without what it does not know.
        XCTAssertTrue(Documents.assignCodingWork.contains("codingWorkStart: $codingWorkStart"))
        XCTAssertFalse(Documents.assignCodingWorkBeforeWorkStart.contains("codingWorkStart"))
    }

    func testAProjectsQuestionNotificationNamesTheQuestion() throws {
        let json = #"{"notificationKind":"coding_question","codingProjectId":"website","codingQuestionId":"q1","title":"Website asks","body":"With tax?"}"#
        let content = try JSONDecoder().decode(NotificationContent.self, from: Data(json.utf8))
        XCTAssertEqual(content.codingProjectId, "website")
        XCTAssertEqual(content.codingQuestionId, "q1")
    }
}
