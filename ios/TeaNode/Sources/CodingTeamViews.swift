import SwiftUI
import TeaNodeKit

/// CodingProjectPlace is where a card or a notification opens the Coding
/// screen: a project, and a question of it, empty for none.
struct CodingProjectPlace: Hashable {
    let projectId: String
    let questionId: String
}

/// CodingTeamRoute is a screen opened over the projects.
enum CodingTeamRoute: Hashable {
    case project(String)
    /// Every session under the agents it runs, of a project, or of none.
    case agents(String)
    case otherSessions
    case waiting
    /// The questions one after another, of one project or of all, the one
    /// named first.
    case questions(CodingQuestionRoute, firstId: String?)
    case accounts
    case forecast(String)
    case leadMessages(String)
    case computers
    case work(projectId: String, teamWorkState: String)
    case prompts(String)
}

/// CodingTeamModel is the person's team, shared by the screens over it.
@MainActor
@Observable
final class CodingTeamModel {
    let connection: Connection
    var team: CodingTeam?
    var loadFailureText: String?
    /// The project last read, with the moment the person looked before this
    /// visit, so what is new stays on the page while they read it.
    var projectReads: [String: CodingProjectRead] = [:]
    private var projectReadAts: [String: Date] = [:]
    private struct ProjectVisit {
        var sinceAt: String?
        var lastOpenedAt: Date
        var isOpen: Bool
        var hasMarkedLooked: Bool
    }
    private var projectVisits: [String: ProjectVisit] = [:]
    /// The questions answered here, which the next read may still have.
    var doneQuestionIds: Set<String> = []
    var questionPostponement = CodingQuestionPostponement()
    let drafts: CodingQuestionDrafts

    init(connection: Connection) {
        self.connection = connection
        drafts = AppModel.shared.questionDrafts(for: connection.accountKey)
    }

    func load() async {
        do {
            team = try await connection.codingTeam()
            loadFailureText = nil
        } catch is CancellationError {
        } catch {
            if (error as? URLError)?.code != .cancelled { loadFailureText = error.localizedDescription }
        }
    }

    func project(id: String) -> CodingTeamProject? {
        team?.projects.first { $0.id == id }
    }

    func session(id: String) -> CodingTeamSession? {
        team?.sessions.first { $0.id == id }
    }

    func keepProjectRead(_ read: CodingProjectRead, for projectId: String) {
        projectReads[projectId] = read
        projectReadAts[projectId] = .now
    }

    func beginProjectVisit(id: String) {
        if var visit = projectVisits[id], visit.isOpen || Date.now.timeIntervalSince(visit.lastOpenedAt) < 600 {
            visit.isOpen = true
            projectVisits[id] = visit
            return
        }
        if projectVisits[id] != nil {
            projectReads.removeValue(forKey: id)
            projectReadAts.removeValue(forKey: id)
        }
        projectVisits[id] = ProjectVisit(sinceAt: projectReads[id]?.sinceAt, lastOpenedAt: .now,
            isOpen: true, hasMarkedLooked: false)
    }

    func endProjectVisit(id: String) {
        guard var visit = projectVisits[id] else { return }
        visit.isOpen = false
        visit.lastOpenedAt = .now
        projectVisits[id] = visit
    }

    func projectSinceAt(id: String) -> String? { projectVisits[id]?.sinceAt }

    func keepProjectVisitRead(_ read: CodingProjectRead, for projectId: String) {
        keepProjectRead(read, for: projectId)
        guard var visit = projectVisits[projectId] else { return }
        if visit.sinceAt == nil { visit.sinceAt = read.sinceAt }
        projectVisits[projectId] = visit
    }

    func shouldMarkProjectLooked(id: String) -> Bool {
        guard var visit = projectVisits[id], !visit.hasMarkedLooked else { return false }
        visit.hasMarkedLooked = true
        projectVisits[id] = visit
        return true
    }

    func readAheadProject(id: String) async {
        if let visit = projectVisits[id], !visit.isOpen, Date.now.timeIntervalSince(visit.lastOpenedAt) >= 600 {
            projectVisits.removeValue(forKey: id)
            projectReads.removeValue(forKey: id)
            projectReadAts.removeValue(forKey: id)
        }
        if let lastRead = projectReadAts[id], Date.now.timeIntervalSince(lastRead) < 60 { return }
        do {
            let read = try await connection.codingProject(id: id, since: projectSinceAt(id: id), isKeptWorkEnough: true)
            guard !Task.isCancelled else { return }
            keepProjectRead(read, for: id)
        } catch is CancellationError {
        } catch {
            // The project page will try again when opened.
        }
    }

    /// The questions that show, of the project named or of all, without
    /// those just answered.
    func shownQuestions(projectId: String?) -> [CodingProjectQuestion] {
        let projects = (team?.projects ?? []).filter { projectId == nil || $0.id == projectId }
        var now = Date.now
        #if DEBUG
            // In the tap test the four hours pass while the next question is answered.
            if DemoServer.isRequested, DemoServer.screen == "coding-draft", doneQuestionIds.contains("question-2") {
                now = now.addingTimeInterval(4 * 60 * 60)
            }
        #endif
        return projects.flatMap(\.shownQuestions).filter {
            !doneQuestionIds.contains($0.id) && !questionPostponement.isPostponed(id: $0.id, now: now)
        }
    }

    func postponeQuestion(id: String) {
        questionPostponement.postpone(id: id)
    }
}

/// CodingWords are the words several of these screens share.
enum CodingWords {
    /// A moment near now, short enough for a line of a list.
    static func moment(_ text: String?) -> String {
        guard let date = ServerTime.date(text) else { return "" }
        let isSoon = abs(date.timeIntervalSinceNow) < 6 * 24 * 3600
        let moment = isSoon
            ? date.formatted(.dateTime.weekday(.abbreviated).hour().minute())
            : date.formatted(.dateTime.month(.abbreviated).day().hour().minute())
        let clock = date.formatted(.dateTime.hour().minute())
        return moment.replacingOccurrences(of: clock, with: clock.replacingOccurrences(of: " ", with: "\u{00a0}"))
    }

    /// What a session gets next, or why it could not be given.
    static func next(_ assignment: CodingAssignment) -> String {
        switch assignment.assignmentStatus {
        case "waiting_for_idle": return String(localized: "Next: \(assignment.workText)")
        case "waiting_for_handoff":
            return String(localized: "Next, after a note from \(assignment.sourcePaneName): \(assignment.workText)")
        default:
            let words = assignment.assignmentStatus == "retire_failed"
                ? String(localized: "\(assignment.paneName) could not be closed.")
                : String(localized: "Could not be given: \(assignment.workText)")
            return [words, assignment.failureText].filter { !$0.isEmpty }.joined(separator: " · ")
        }
    }

    /// A moment gone by, as the rest of the app says it: "2 hours ago".
    static func ago(_ text: String?) -> String {
        ServerTime.date(text)?.formatted(.relative(presentation: .named)) ?? ""
    }

    static func attention(_ session: CodingTeamSession) -> String {
        switch session.teamAttention {
        case "asking": String(localized: "Waits for an answer on its screen")
        case "goal_failed":
            [String(localized: "Says its goal cannot be met"), session.goalReason].filter { !$0.isEmpty }.joined(separator: ": ")
        case "idle_with_goal": String(localized: "Stopped with its goal unmet")
        case "silent": String(localized: "Works, but wrote nothing for a while")
        case "forgotten": String(localized: "Idle for over a day")
        case "changes_merged": String(localized: "Its work is merged, its goal still open")
        default: ""
        }
    }

    /// "5 sessions · 3 working".
    static func counts(_ sessions: [CodingTeamSession]) -> String {
        let workingCount = sessions.filter { $0.herdrSessionState == "working" }.count
        var parts = [String(localized: "\(sessions.count) sessions")]
        if workingCount > 0 { parts.append(String(localized: "\(workingCount) working")) }
        return parts.joined(separator: " · ")
    }

    /// "2 need a look"; empty when none does.
    static func needsLook(_ sessions: [CodingTeamSession]) -> String {
        let attentionCount = sessions.filter { !$0.teamAttention.isEmpty }.count
        return attentionCount > 0 ? String(localized: "\(attentionCount) need a look") : ""
    }

    static func size(_ bytes: Double) -> String {
        Int64(bytes).formatted(.byteCount(style: .memory))
    }
}

/// CodingTeamList is the Projects view of the Coding section: what waits on
/// the person, the accounts running low, and each project with the sessions
/// worth knowing of.
struct CodingTeamList: View {
    let model: CodingTeamModel
    let onOpenForecast: (String) -> Void
    let onOpenProject: (String) -> Void
    let onOpenSession: (CodingTeamSession) -> Void
    @Binding var sheet: CodingTeamSheet?
    @Binding var doneText: String?
    @Binding var problemText: String?
    @State private var retired: CodingTeamSession?
    /// This many sessions of a project show here: its lead, and those that
    /// need a look. The rest are on the project's own screen.
    private static let sessionsShown = 3

    var body: some View {
        List {
            if let team = model.team, !team.computers.isEmpty {
                if !team.visibleAccounts.isEmpty {
                    Section {
                        CodingAccountsOverview(team: team, onOpenForecast: onOpenForecast)
                        NavigationLink(value: CodingTeamRoute.accounts) {
                            Text("coding-all-accounts", comment: "Opens the Claude and Codex accounts")
                        }
                    }
                }
                Section {
                    CodingComputersOverview(team: team)
                    NavigationLink("All computers", value: CodingTeamRoute.computers)
                }
                Section { CodingTeamSummary(team: team, waitingCount: model.shownQuestions(projectId: nil).count + team.askingSessions.count) }
                waitingSection(team)
                ForEach(team.projects) { teamProject in
                    Section { projectCard(teamProject) }
                }
                if team.projects.isEmpty {
                    Section {
                        Button("New project", systemImage: "folder.badge.plus") { sheet = .project(nil) }
                            .actionColor()
                    } footer: {
                        Text("Make a project to see its sessions together, with a lead, its questions and what is left.")
                    }
                }
                if !team.otherSessions.isEmpty {
                    Section {
                        NavigationLink(value: CodingTeamRoute.otherSessions) {
                            CodingCountsRow(
                                title: team.projects.isEmpty ? String(localized: "Sessions") : String(localized: "Everything else"),
                                sessions: team.otherSessions)
                        }
                        ForEach(team.suggestedProjects) { suggested in
                            Button {
                                sheet = .suggested(suggested)
                            } label: {
                                Label {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text("Make \(suggested.projectName) a project")
                                        Text("\(suggested.sessionCount) sessions work on \(suggested.repositoryMatch)")
                                            .font(.subheadline)
                                            .foregroundStyle(.secondary)
                                    }
                                } icon: {
                                    Image(systemName: "folder.badge.plus")
                                }
                            }
                            .actionColor()
                        }
                    }
                }
                Section {
                    NavigationLink(value: CodingSessionsRoute.all) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("All sessions")
                            Text(verbatim: CodingWords.counts(team.sessions))
                                .font(.subheadline).foregroundStyle(.secondary)
                        }
                    }
                }
            }
        }
        .modifier(CodingFullWidthCards())
        .retiresCodingSession($retired, model: model, doneText: $doneText, problemText: $problemText)
        .refreshable { await model.load() }
        .overlay {
            if let team = model.team {
                if team.computers.isEmpty {
                    ContentUnavailableView(
                        "No computer is connected", systemImage: "desktopcomputer",
                        description: Text("Your coding sessions show here again once TeaNode on your computer is back online."))
                }
            } else if let failure = model.loadFailureText {
                ContentUnavailableView("The coding sessions could not be read", systemImage: "wifi.exclamationmark", description: Text(verbatim: failure))
            } else {
                ProgressView()
            }
        }
    }

    @ViewBuilder
    private func waitingSection(_ team: CodingTeam) -> some View {
        let waitingCount = team.askingSessions.count + model.shownQuestions(projectId: nil).count
        if waitingCount > 0 || team.laterQuestionCount > 0 {
            Section {
                NavigationLink(value: CodingTeamRoute.waiting) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("\(waitingCount) waiting on you")
                            .font(.headline)
                            .contentTransition(.numericText())
                        if team.laterQuestionCount > 0 {
                            Text("\(team.laterQuestionCount) more later")
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }
        }
    }

    private func projectCard(_ teamProject: CodingTeamProject) -> some View {
        CodingProjectCard(teamProject: teamProject, model: model, sheet: $sheet, retired: $retired,
            problemText: $problemText, sessionsShown: Self.sessionsShown, onOpenProject: onOpenProject, onOpenSession: onOpenSession)
    }
}

/// CodingFullWidthCards runs the cards from edge to edge on a phone, whose
/// width they need, and keeps them inset where there is room.
private struct CodingFullWidthCards: ViewModifier {
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass

    func body(content: Content) -> some View {
        if horizontalSizeClass == .compact {
            content.listStyle(.grouped).listSectionSpacing(12)
        } else {
            content.listStyle(.insetGrouped).listSectionSpacing(12)
        }
    }
}

/// CodingCountsRow is a project, or the sessions of none: its name, how many
/// sessions it has and work, and how many need a look.
struct CodingCountsRow: View {
    let title: String
    let sessions: [CodingTeamSession]
    var problemText = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(verbatim: title)
                .font(.title3.weight(.semibold))
            Text(verbatim: CodingWords.counts(sessions))
                .font(.subheadline)
                .foregroundStyle(.secondary)
            ForEach([CodingWords.needsLook(sessions), problemText].filter { !$0.isEmpty }, id: \.self) { text in
                Text(verbatim: text)
                    .font(.subheadline)
                    .foregroundStyle(.orange)
            }
        }
        .accessibilityElement(children: .combine)
    }
}

/// CodingProgressBar is how far a session says it is with its work.
struct CodingProgressBar: View {
    let fraction: Double
    var words = ""

    private var percentText: String { fraction.formatted(.percent.precision(.fractionLength(0))) }

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 8) {
                ProgressView(value: min(1, max(0, fraction)))
                Text(verbatim: percentText)
                    .monospacedDigit()
            }
            if !words.isEmpty {
                Text(verbatim: words)
            }
        }
        .font(.footnote)
        .foregroundStyle(.secondary)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("Progress: \(percentText)"))
        .accessibilityValue(Text(verbatim: words))
    }
}

private struct CodingTeamSessionActionOptions: Equatable {
    let sessionId: String
    let hasNext: Bool
    let canGiveWork: Bool
    let canHandoff: Bool
    let canClearGoal: Bool
    let canRetire: Bool
}

private struct CodingTeamSessionActionMenu: View, Equatable {
    let options: CodingTeamSessionActionOptions
    let showsButton: Bool
    let onNext: () -> Void
    let onGiveWork: () -> Void
    let onHandoff: () -> Void
    let onClearGoal: () -> Void
    let onRetire: () -> Void

    nonisolated static func == (left: CodingTeamSessionActionMenu, right: CodingTeamSessionActionMenu) -> Bool {
        left.options == right.options && left.showsButton == right.showsButton
    }

    @ViewBuilder var body: some View {
        if showsButton {
            Menu { actions } label: {
                Label("Session actions", systemImage: "ellipsis.circle")
                    .labelStyle(.iconOnly)
                    .frame(minWidth: 44, minHeight: 44)
            }
        } else {
            actions
        }
    }

    @ViewBuilder private var actions: some View {
        if options.hasNext { Button("What is next", systemImage: "text.line.first.and.arrowtriangle.forward", action: onNext) }
        if options.canGiveWork { Button("Give it work", systemImage: "person.crop.circle.badge.plus", action: onGiveWork) }
        if options.canHandoff { Button("Hand off", systemImage: "arrow.left.arrow.right", action: onHandoff) }
        if options.canClearGoal { Button("Clear goal", systemImage: "flag.slash", action: onClearGoal) }
        if options.canRetire { Button("Retire", systemImage: "archivebox", action: onRetire) }
    }
}

/// CodingTeamSessionLink is a session in a project: its task, what it said
/// last or why it needs a look, its changes as links, and where it runs. A
/// press opens the session itself.
struct CodingTeamSessionLink: View {
    let session: CodingTeamSession
    /// The work it gets next, and what could not be given to it.
    var assignments: [CodingAssignment] = []
    /// On the list of projects: one line of words, and no place.
    var isShort = false
    /// Opens the session without the chevron of a link, which takes width.
    var onOpen: (() -> Void)?
    var onNext: (() -> Void)?
    var onGiveWork: (() -> Void)?
    var onHandoff: (() -> Void)?
    var onClearGoal: (() -> Void)?
    var onRetire: (() -> Void)?
    var onKeepOpen: (() -> Void)?

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var attentionText: String { CodingWords.attention(session) }

    private var nameLine: some View {
        Text(verbatim: session.sessionName)
            .font(.headline)
            .lineLimit(dynamicTypeSize.isAccessibilitySize ? 5 : isShort ? 1 : 2)
    }

    @ViewBuilder private var marks: some View {
        if session.isLead {
            Text("coding-lead", comment: "The session that leads a project")
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color(.tertiarySystemFill), in: .capsule)
                .fixedSize()
        }
        if !dynamicTypeSize.isAccessibilitySize { Spacer(minLength: 8) }
        CodingStateLabel(session: session)
    }

    private var runningText: String {
        var parts: [String] = []
        if session.runningSubagentCount > 0 { parts.append(String(localized: "\(session.runningSubagentCount) agents")) }
        if session.runningCommandCount > 0 { parts.append(String(localized: "\(session.runningCommandCount) commands")) }
        return parts.joined(separator: " · ")
    }

    /// The changes its last words, when they are shown, do not link already.
    private var unsaidChanges: [CodingChange] {
        session.changes.filter { !isSaidShown || !session.openingText.contains($0.changeUrl) }
    }

    private var isSaidShown: Bool { !session.openingText.isEmpty && (!isShort || attentionText.isEmpty) }

    private var placeText: String {
        [session.codingAgentName, session.computerName, session.paneName].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    var body: some View {
        HStack(spacing: 4) {
            if let onOpen {
                Button(action: onOpen) {
                    words
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .contentShape(.rect)
                }
                .buttonStyle(.plain)
            } else {
                NavigationLink(value: CodingTarget(computer: session.computerName, paneId: session.paneId)) { words }
            }
            if !session.retiringAssignmentId.isEmpty, let onKeepOpen {
                Button("Keep it open", action: onKeepOpen).font(.footnote).buttonStyle(.borderless)
            }
            if hasActions {
                actionMenu(showsButton: true).equatable()
            }
        }
        .contextMenu { actionMenu(showsButton: false).equatable() }
    }

    private var words: some View {
        VStack(alignment: .leading, spacing: 4) {
            // At the largest text the marks leave the name no room beside them.
            if dynamicTypeSize.isAccessibilitySize {
                nameLine
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline) { marks }
                    VStack(alignment: .leading, spacing: 4) { marks }
                }
            } else {
                HStack(alignment: .firstTextBaseline) {
                    nameLine
                    marks
                }
            }
            if !attentionText.isEmpty {
                Text(verbatim: attentionText)
                    .font(.subheadline)
                    .foregroundStyle(.orange)
                    .lineLimit(isShort ? 2 : nil)
            }
            if isSaidShown {
                Text(MarkdownView.inline(session.openingText))
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .lineLimit(dynamicTypeSize.isAccessibilitySize ? 6 : 3)
            }
            if let fraction = session.progressFraction {
                CodingProgressBar(fraction: fraction, words: session.progressText ?? "")
            }
            ForEach(assignments) { assignment in
                Text(verbatim: CodingWords.next(assignment))
                    .font(.footnote)
                    .foregroundStyle(assignment.isFailed ? .orange : .primary)
                    .lineLimit(assignment.isFailed ? nil : dynamicTypeSize.isAccessibilitySize ? 6 : 2)
            }
            if !session.retiringAssignmentId.isEmpty {
                Text("Retiring once done").font(.footnote).foregroundStyle(.secondary)
            }
            if !unsaidChanges.isEmpty {
                CodingChangeLinks(changes: unsaidChanges)
            }
            if !runningText.isEmpty {
                Text(verbatim: runningText)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
            if !isShort {
                Text(verbatim: placeText)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
        }
    }

    private var actionOptions: CodingTeamSessionActionOptions {
        CodingTeamSessionActionOptions(
            sessionId: session.id, hasNext: onNext != nil && assignments.contains { !$0.isFailed },
            canGiveWork: onGiveWork != nil && session.retiringAssignmentId.isEmpty,
            canHandoff: onHandoff != nil && session.retiringAssignmentId.isEmpty,
            canClearGoal: onClearGoal != nil && !session.goalText.isEmpty,
            canRetire: onRetire != nil && !session.isLead && session.retiringAssignmentId.isEmpty)
    }

    private var hasActions: Bool {
        let options = actionOptions
        return options.hasNext || options.canGiveWork || options.canHandoff || options.canClearGoal || options.canRetire
    }

    private func actionMenu(showsButton: Bool) -> CodingTeamSessionActionMenu {
        CodingTeamSessionActionMenu(
            options: actionOptions, showsButton: showsButton,
            onNext: { onNext?() }, onGiveWork: { onGiveWork?() }, onHandoff: { onHandoff?() },
            onClearGoal: { onClearGoal?() }, onRetire: { onRetire?() })
    }
}

/// CodingChangeLinks are the pull requests a session named, each its own
/// link inside the session's row.
struct CodingChangeLinks: View {
    let changes: [CodingChange]

    private var words: AttributedString {
        var words = AttributedString()
        for change in changes {
            var link = AttributedString(change.changeLabel)
            link.link = URL(string: change.changeUrl)
            if !words.characters.isEmpty { words += AttributedString("  ") }
            words += link
        }
        return words
    }

    var body: some View {
        Text(words).font(.subheadline)
    }
}

/// CodingTeamDestination is the screen of a route, reading the team again
/// while it is shown.
struct CodingTeamDestination: View {
    let route: CodingTeamRoute
    @Binding var path: NavigationPath
    @Binding var skippedParent: CodingTeamRoute?
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    @Binding var doneText: String?
    @Binding var problemText: String?
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        content
            .navigationBarTitleDisplayMode(.inline)
            .overlay {
                if model.team == nil {
                    if let failure = model.loadFailureText {
                        LoadFailedView(problemText: failure) { await model.load() }
                    } else {
                        ProgressView()
                    }
                }
            }
            .task(id: scenePhase == .active) {
                guard scenePhase == .active else { return }
                while !Task.isCancelled {
                    await model.load()
                    #if DEBUG
                        let isFastDemoRead = DemoServer.isRequested && ProcessInfo.processInfo.arguments.contains("-TeaNodeFastHerdrRead")
                        let readDelay: Duration = isFastDemoRead ? .milliseconds(600) : .seconds(5)
                    #else
                        let readDelay: Duration = .seconds(5)
                    #endif
                    do { try await Task.sleep(for: readDelay) } catch { return }
                }
            }
    }

    @ViewBuilder
    private var content: some View {
        switch route {
        case .project(let projectId):
            CodingProjectScreen(projectId: projectId, model: model, sheet: $sheet, doneText: $doneText, problemText: $problemText)
        case .agents(let projectId):
            CodingProjectAgentsScreen(projectId: projectId, model: model)
        case .otherSessions:
            CodingOtherSessionsScreen(model: model, sheet: $sheet, doneText: $doneText, problemText: $problemText)
        case .waiting:
            CodingWaitingScreen(model: model)
        case .questions(let origin, let firstId):
            CodingQuestionsScreen(origin: origin, firstId: firstId, path: $path, skippedParent: $skippedParent, model: model, doneText: $doneText, problemText: $problemText)
        case .leadMessages(let projectId):
            CodingLeadMessagesScreen(projectId: projectId, model: model)
        case .forecast(let accountKey):
            if let account = model.team?.visibleAccounts.first(where: { $0.accountKey == accountKey }) {
                CodingForecastScreen(account: account, model: model)
            } else if model.team != nil {
                ContentUnavailableView("No reading", systemImage: "chart.xyaxis.line")
            }
        case .accounts:
            CodingAccountsScreen(model: model)
        case .computers:
            CodingComputersScreen(model: model)
        case .work(let projectId, let teamWorkState):
            CodingWorkScreen(projectId: projectId, teamWorkState: teamWorkState, model: model)
        case .prompts(let projectId):
            CodingPromptsScreen(projectId: projectId, connection: model.connection)
        }
    }
}

// MARK: The questions

/// CodingWaitingScreen is everything that waits on the person: what sessions
/// ask on their screens, then each project's questions.
struct CodingWaitingScreen: View {
    let model: CodingTeamModel

    var body: some View {
        List {
            if let team = model.team {
                let questions = model.shownQuestions(projectId: nil)
                if questions.count > 1 {
                    Section {
                        NavigationLink(value: CodingTeamRoute.questions(.waiting, firstId: nil)) {
                            Text("Go through them one by one")
                        }
                    }
                }
                if !team.askingSessions.isEmpty {
                    Section("On a session's screen") {
                        ForEach(team.askingSessions) { session in
                            CodingScreenQuestionLink(session: session)
                        }
                    }
                }
                ForEach(team.projects) { teamProject in
                    let shown = model.shownQuestions(projectId: teamProject.id)
                    if !shown.isEmpty || teamProject.laterQuestionCount > 0 {
                        Section {
                            CodingQuestionLinks(questions: shown, origin: .waiting)
                            if shown.isEmpty {
                                Text("\(teamProject.laterQuestionCount) held back")
                                    .foregroundStyle(.secondary)
                            }
                        } header: {
                            Text(verbatim: teamProject.project.projectName)
                        } footer: {
                            if teamProject.laterQuestionCount > 0, !shown.isEmpty {
                                CodingLaterText(laterCount: teamProject.laterQuestionCount)
                            }
                        }
                    }
                }
            }
        }
        .navigationTitle("Waiting on you")
        .refreshable { await model.load() }
        .overlay {
            if let team = model.team, team.askingSessions.isEmpty, model.shownQuestions(projectId: nil).isEmpty, team.laterQuestionCount == 0 {
                ContentUnavailableView("All answered", systemImage: "checkmark.circle", description: Text("Nothing waits on you."))
            }
        }
    }
}

struct CodingUrgentLabel: View {
    var body: some View {
        Label("Urgent", systemImage: "exclamationmark")
            .labelStyle(.tag)
            .foregroundStyle(.orange)
    }
}

struct CodingLaterText: View {
    let laterCount: Int

    var body: some View {
        Text("\(laterCount) more later")
    }
}

/// CodingQuestionLinks are a project's questions as rows, each opening the
/// question with its answers.
struct CodingQuestionLinks: View {
    let questions: [CodingProjectQuestion]
    let origin: CodingQuestionRoute

    var body: some View {
        ForEach(questions) { question in
            NavigationLink(value: CodingTeamRoute.questions(origin, firstId: question.id)) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(MarkdownView.inline(question.question.questionText))
                        .lineLimit(3)
                    HStack(spacing: 6) {
                        if question.question.isUrgent {
                            CodingUrgentLabel()
                        }
                        Text(verbatim: [question.questionLabel, question.question.askerName].filter { !$0.isEmpty }.joined(separator: " · "))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                    .font(.footnote)
                }
            }
        }
    }
}

/// CodingScreenQuestionLink is a session standing still on a question of its
/// own screen; the session's screen has the answers.
struct CodingScreenQuestionLink: View {
    let session: CodingTeamSession

    var body: some View {
        NavigationLink(value: CodingTarget(computer: session.computerName, paneId: session.paneId)) {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: session.questionHeadline)
                    .lineLimit(3)
                Text(verbatim: [session.sessionName, session.computerName].joined(separator: " · "))
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
        }
    }
}

/// CodingQuestionsScreen asks one question at a time: the words, the answers
/// offered as rows, an answer in the person's own words, and later. The next
/// one follows an answer; after the last the screen closes.
struct CodingQuestionsScreen: View {
    let origin: CodingQuestionRoute
    @Binding var path: NavigationPath
    @Binding var skippedParent: CodingTeamRoute?
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Binding var problemText: String?
    @Environment(AppModel.self) private var app
    @State private var isVisible = false
    @State private var shownId: String?
    @State private var answeredCount = 0

    init(origin: CodingQuestionRoute, firstId: String?, path: Binding<NavigationPath>, skippedParent: Binding<CodingTeamRoute?>, model: CodingTeamModel,
        doneText: Binding<String?>, problemText: Binding<String?>)
    {
        self.origin = origin
        _skippedParent = skippedParent
        _path = path
        self.model = model
        _doneText = doneText
        _problemText = problemText
        _shownId = State(initialValue: firstId)
    }

    private var questions: [CodingProjectQuestion] { model.shownQuestions(projectId: origin.projectId) }
    private var shown: CodingProjectQuestion? { questions.first { $0.id == shownId } ?? questions.first }

    var body: some View {
        Form {
            if let shown {
                questionSections(shown, draft: model.drafts[.project(shown.id)])
                    .id(shown.id)
            }
        }
        .navigationTitle(questions.isEmpty ? Text("All answered") : Text("\(questions.count) to answer"))
        .overlay {
            if model.team != nil, questions.isEmpty {
                ContentUnavailableView("All answered", systemImage: "checkmark.circle", description: Text("Nothing waits on you."))
            }
        }
        .onAppear { isVisible = true }
        .onDisappear { isVisible = false }
        .sensoryFeedback(.success, trigger: answeredCount)
    }

    @ViewBuilder
    private func questionSections(_ shown: CodingProjectQuestion, draft: CodingQuestionReplyDraft) -> some View {
        @Bindable var draft = draft
        let question = shown.question
        Section {
            VStack(alignment: .leading, spacing: 8) {
                if question.isUrgent {
                    CodingUrgentLabel().font(.footnote.weight(.semibold))
                }
                MarkdownView(text: question.questionText)
                    .font(.headline)
                if !question.questionDetail.isEmpty {
                    MarkdownView(text: question.questionDetail)
                }
                Text(
                    verbatim: [
                        shown.questionLabel, shown.projectName,
                        [question.askerName, question.askerComputerName].filter { !$0.isEmpty }.joined(separator: ", "),
                        CodingWords.ago(question.createdAt),
                    ].filter { !$0.isEmpty }.joined(separator: " · ")
                )
                .font(.footnote)
                .foregroundStyle(.secondary)
            }
        }
        if !shown.answers.isEmpty {
            Section {
                ForEach(shown.answers, id: \.self) { answerText in
                    Button {
                        Task { await answer(shown, with: answerText) }
                    } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(verbatim: answerText)
                            if answerText == question.suggestedAnswer {
                                Text("Suggested")
                                    .font(.footnote)
                                    .foregroundStyle(Color(.secondaryLabel))
                            }
                        }
                    }
                    .actionColor()
                }
            }
            .disabled(draft.isBusy)
        }
        Section {
            TextField("Type an answer", text: $draft.text, axis: .vertical)
                .lineLimit(1...6)
                .disabled(draft.isBusy)
            Button("Send answer", systemImage: "arrow.up") {
                let answerText = draft.text.trimmed
                Task { await answer(shown, with: answerText) }
            }
            .actionColor()
            .disabled(draft.text.trimmed.isEmpty || draft.isBusy)
        }
        Section {
            Button("Ask me later", systemImage: "clock") {
                Task { await postpone(shown) }
            }
            .actionColor()
            .disabled(draft.isBusy)
        }
    }

    private func answer(_ shown: CodingProjectQuestion, with answerText: String) async {
        await run(shown) {
            let deliveryText = try await model.connection.answerCodingProjectQuestion(id: shown.id, answerText: answerText)
            if !deliveryText.isEmpty { doneText = deliveryText }
            model.drafts[.project(shown.id)].answered()
            answeredCount += 1
        }
    }

    private func postpone(_ shown: CodingProjectQuestion) async {
        await run(shown, isPostponed: true) { try await model.connection.postponeCodingQuestion(id: shown.id) }
    }

    /// Runs what deals with the question, then shows the next one.
    private func run(_ shown: CodingProjectQuestion, isPostponed: Bool = false, _ operation: () async throws -> Void) async {
        let draft = model.drafts[.project(shown.id)]
        guard !draft.isBusy else { return }
        let submittedPath = path
        draft.isBusy = true
        defer { draft.isBusy = false }
        do {
            try await operation()
            if isPostponed { model.postponeQuestion(id: shown.id) }
            else { model.doneQuestionIds.insert(shown.id) }
            shownId = nil
            switch origin.afterAnswer(isCurrent: isVisible && path == submittedPath, hasMoreQuestions: !questions.isEmpty) {
            case .stay: break
            case .close: path.removeLast()
            case .returnToCoding: path = NavigationPath()
            case .skipParent: skippedParent = origin.projectId.map(CodingTeamRoute.project) ?? .waiting
            }
            Task { await model.load() }
        } catch {
            problemText = app.describe(error)
        }
    }
}

// MARK: The accounts and the computers

/// CodingAccountsScreen is what is left on each Claude and Codex account, and
/// how each computer does.
struct CodingAccountsScreen: View {
    let model: CodingTeamModel

    var body: some View {
        List {
            if let team = model.team {
                Section {
                    if team.visibleAccounts.isEmpty {
                        Text("No Claude or Codex account was found on your computers.")
                            .foregroundStyle(.secondary)
                    }
                    ForEach(team.visibleAccounts) { account in
                        if account.usageWindows.contains(where: { $0.forecast != nil }) {
                            NavigationLink(value: CodingTeamRoute.forecast(account.accountKey)) {
                                CodingAccountRow(account: account)
                            }
                        } else {
                            CodingAccountRow(account: account)
                        }
                    }
                }
            }
        }
        .navigationTitle(Text("coding-accounts", comment: "Claude and Codex accounts"))
        .refreshable { await model.load() }
    }
}

struct CodingComputersScreen: View {
    let model: CodingTeamModel

    var body: some View {
        List {
            if let team = model.team {
                ForEach(team.computers) { computer in CodingComputerRow(computer: computer) }
            }
        }
        .navigationTitle("Computers")
        .refreshable { await model.load() }
    }
}

struct CodingAccountRow: View {
    let account: CodingAccount

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: account.name).font(.headline)
                Text(verbatim: ([String(localized: "\(account.sessionCount) sessions")] + account.computerNames).joined(separator: " · "))
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            if let first = account.usageWindows.first(where: { $0.forecast?.isFirst == true }) {
                CodingForecastText(window: first)
            }
            ForEach(account.usageWindows, id: \.windowMinutes) { window in
                CodingUsageRow(window: window, isLow: window.isLong ? account.isUsageLow : window.usedPercent >= 90)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }
}

/// CodingUsageRow is what is left in one window of an account.
struct CodingUsageRow: View {
    let window: CodingUsageWindow
    let isLow: Bool

    private var windowName: String {
        window.isLong ? String(localized: "This week") : String(localized: "\(max(1, window.windowMinutes / 60)) hours")
    }

    private var stateText: String {
        // The window began again since it was last seen, and nothing said how
        // much of the new one is used.
        if window.hasReset { return String(localized: "Started again, not used yet") }
        let moment = CodingWords.moment(window.resetsAt)
        if window.leftPercent <= 0, !moment.isEmpty { return String(localized: "Stopped until \(moment)") }
        let leftText = String(localized: "\(window.leftPercent)% left")
        return moment.isEmpty ? leftText : [leftText, String(localized: "resets \(moment)")].joined(separator: " · ")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            ViewThatFits(in: .horizontal) {
                HStack {
                    Text(verbatim: windowName)
                    Spacer(minLength: 8)
                    state
                }
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: windowName)
                    state
                }
            }
            .font(.subheadline)
            if !window.hasReset {
                ProgressView(value: Double(min(100, max(0, window.leftPercent))), total: 100)
                    .tint(isLow ? .orange : Color.secondary)
                    .accessibilityHidden(true)
            }
        }
    }

    private var state: some View {
        Text(verbatim: stateText)
            .foregroundStyle(isLow && !window.hasReset ? Color.orange : Color.secondary)
    }
}

struct CodingComputerRow: View {
    let computer: CodingTeamComputer

    private var problemText: String {
        if !computer.isAnswering { return String(localized: "Does not answer") }
        return computer.isProgramTooOld ? String(localized: "Its program needs an update") : ""
    }

    /// What is measured, as name and figure; a computer says only some.
    private var figures: [(name: String, figure: String)] {
        guard let health = computer.computerHealth else { return [] }
        var figures: [(name: String, figure: String)] = []
        if let loadAverage = health.loadAverage {
            let load = loadAverage.formatted(.number.precision(.fractionLength(0...1)))
            figures.append(
                (
                    String(localized: "coding-load", defaultValue: "Load"),
                    health.coreCount > 0 ? String(localized: "\(load) on \(health.coreCount) cores") : load
                ))
        }
        if let cpuUsedPercent = health.cpuUsedPercent {
            figures.append((String(localized: "Processor"), (cpuUsedPercent / 100).formatted(.percent.precision(.fractionLength(0)))))
        }
        if let used = health.memoryUsedBytes {
            let total = health.memoryTotalBytes.map { CodingWords.size($0) } ?? ""
            figures.append(
                (
                    String(localized: "coding-memory", defaultValue: "Memory"),
                    total.isEmpty ? CodingWords.size(used) : String(localized: "\(CodingWords.size(used)) of \(total)")
                ))
        }
        if let temperature = health.temperatureCelsius {
            figures.append((String(localized: "Temperature"), "\(Int(temperature.rounded())) °C"))
        }
        return figures
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(verbatim: computer.computerName).font(.headline)
                Spacer(minLength: 8)
                Text("\(computer.sessionCount) sessions")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            if !problemText.isEmpty {
                Text(verbatim: problemText)
                    .font(.subheadline)
                    .foregroundStyle(.orange)
            }
            ForEach(figures, id: \.name) { figure in
                LabeledContent(figure.name) { Text(verbatim: figure.figure) }
            }
            .font(.subheadline)
            ForEach(computer.computerHealth?.disks ?? [], id: \.mountPath) { disk in
                LabeledContent {
                    Text("\(CodingWords.size(disk.freeBytes)) free, \(disk.usedPercent)% full")
                } label: {
                    Text(verbatim: disk.mountPath).monospaced()
                }
            }
            .font(.subheadline)
        }
        .padding(.vertical, 4)
    }
}
