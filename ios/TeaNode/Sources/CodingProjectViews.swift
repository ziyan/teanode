import SwiftUI
import TeaNodeKit

private struct CodingProjectPageMenuButton: View {
    let projectId: String
    let hasPermissionPrompts: Bool
    let onFreshStart: (() -> Void)?
    let onAssign: () -> Void
    let onSettings: () -> Void

    var body: some View {
        Menu {
            Button("Assign work", systemImage: "person.crop.circle.badge.plus", action: onAssign)
            if let onFreshStart { Button("Start the lead afresh", action: onFreshStart) }
            Button("Project settings", systemImage: "gearshape", action: onSettings)
            if hasPermissionPrompts {
                NavigationLink("Permission prompts", value: CodingTeamRoute.prompts(projectId))
            }
        } label: {
            Label("Project actions", systemImage: "ellipsis.circle")
        }
    }
}

private struct CodingProjectToolbarSnapshot: Equatable {
    let title: String
    let freshStartNotice: String?
    let codingAgentKind: String
    let hasPermissionPrompts: Bool

    init(project: CodingTeamProject, read: CodingProjectRead?) {
        title = project.project.projectName
        codingAgentKind = project.lead?.codingAgentKind ?? ""
        freshStartNotice = project.lead == nil ? nil : read?.freshStartNotice
        hasPermissionPrompts = (read?.answeredPromptCount ?? 0) > 0
    }
}

/// CodingProjectScreen keeps its toolbar apart from the project's live read.
struct CodingProjectScreen: View {
    let projectId: String
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    @Binding var doneText: String?
    @Binding var problemText: String?
    @State private var toolbarSnapshot: CodingProjectToolbarSnapshot?

    init(
        projectId: String, model: CodingTeamModel, sheet: Binding<CodingTeamSheet?>,
        doneText: Binding<String?>, problemText: Binding<String?>
    ) {
        self.projectId = projectId
        self.model = model
        _sheet = sheet
        _doneText = doneText
        _problemText = problemText
        let read = model.projectReads[projectId]
        if let project = model.project(id: projectId) ?? read?.teamProject {
            _toolbarSnapshot = State(initialValue: CodingProjectToolbarSnapshot(project: project, read: read))
        }
    }

    var body: some View {
        CodingProjectContentView(
            projectId: projectId, model: model, sheet: $sheet,
            doneText: $doneText, problemText: $problemText,
            onToolbarSnapshot: { snapshot in
                if toolbarSnapshot != snapshot { toolbarSnapshot = snapshot }
            }
        )
        .navigationTitle(Text(verbatim: toolbarSnapshot?.title ?? ""))
        .toolbar {
            if let snapshot = toolbarSnapshot {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Open a session", systemImage: "plus") {
                        if let project = model.project(id: projectId) ?? model.projectReads[projectId]?.teamProject {
                            sheet = .open(project)
                        }
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    CodingProjectPageMenuButton(
                        projectId: projectId, hasPermissionPrompts: snapshot.hasPermissionPrompts,
                        onFreshStart: snapshot.freshStartNotice.map { notice in { sheet = .freshStart(projectId, notice, snapshot.codingAgentKind) } },
                        onAssign: { sheet = .assign(CodingAssignStart()) },
                        onSettings: {
                            if let project = model.project(id: projectId) ?? model.projectReads[projectId]?.teamProject {
                                sheet = .project(project.project)
                            }
                        }
                    )
                }
            }
        }
    }
}

/// CodingProjectContentView shows what happened since the last look, what
/// waits, what is left, and who does what.
private struct CodingProjectContentView: View {
    let projectId: String
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    @Binding var doneText: String?
    @Binding var problemText: String?
    let onToolbarSnapshot: (CodingProjectToolbarSnapshot?) -> Void
    @Environment(AppModel.self) private var app
    @State private var askText = ""
    @State private var isAsking = false
    @State private var askedCount = 0
    @State private var retired: CodingTeamSession?

    /// This many items of a kind are listed; the rest have a screen.
    private static let itemsShown = 5

    private var read: CodingProjectRead? { model.projectReads[projectId] }
    private var teamProject: CodingTeamProject? { model.project(id: projectId) ?? read?.teamProject }

    private var toolbarSnapshot: CodingProjectToolbarSnapshot? {
        guard let teamProject else { return nil }
        return CodingProjectToolbarSnapshot(project: teamProject, read: read)
    }

    init(
        projectId: String, model: CodingTeamModel, sheet: Binding<CodingTeamSheet?>,
        doneText: Binding<String?>, problemText: Binding<String?>,
        onToolbarSnapshot: @escaping (CodingProjectToolbarSnapshot?) -> Void
    ) {
        self.projectId = projectId
        self.model = model
        _sheet = sheet
        _doneText = doneText
        _problemText = problemText
        self.onToolbarSnapshot = onToolbarSnapshot
    }

    var body: some View {
        List {
            if let teamProject {
                if read == nil {
                    Section {
                        CodingProjectOverview(teamProject: teamProject, isDetailed: true)
                            .redacted(reason: .placeholder)
                            .accessibilityIdentifier("coding-project-placeholder")
                        ProgressView().frame(maxWidth: .infinity)
                    }
                } else if Self.isShownAlone("coding-project-activity") || Self.isShownAlone("coding-project-activity-selected") {
                    if let activity = read?.activity { CodingProjectActivityView(activity: activity) }
                } else if Self.isShownAlone("coding-project-lead") {
                    leadSection(teamProject)
                } else if Self.isShownAlone("coding-project-sessions") {
                    sessionsSection(teamProject)
                } else if Self.isShownAlone("coding-suggestions") {
                    suggestionSections
                } else if Self.isShownAlone("coding-project-work") {
                    readySection
                    sinceSection(teamProject)
                    workSections
                } else {
                    readySection
                    Section {
                        CodingProjectOverview(teamProject: teamProject, isDetailed: true)
                            .accessibilityIdentifier("coding-project-content")
                    }
                    suggestionSections
                    if let activity = read?.activity {
                        CodingProjectActivityView(activity: activity)
                    }
                    waitingSection(teamProject)
                    sessionsSection(teamProject)
                    leadSection(teamProject)
                    sinceSection(teamProject)
                    workSections
                }
            } else {
                Section {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("Project status").font(.title3.weight(.bold))
                        Text("Project progress").font(.subheadline)
                    }
                    .redacted(reason: .placeholder)
                    .accessibilityIdentifier("coding-project-placeholder")
                    ProgressView().frame(maxWidth: .infinity)
                }
            }
        }
        .onChange(of: toolbarSnapshot, initial: true) { _, snapshot in onToolbarSnapshot(snapshot) }
        .refreshable {
            await model.load()
            await readProject()
        }
        .overlay {
            if model.team != nil, teamProject == nil {
                ContentUnavailableView("This project is gone", systemImage: "folder.badge.questionmark")
            }
        }
        .sensoryFeedback(.success, trigger: askedCount)
        .retiresCodingSession($retired, model: model, doneText: $doneText, problemText: $problemText)
        .task {
            model.beginProjectVisit(id: projectId)
            var observedAt = model.team?.observedAt
            await readProject()
            while !Task.isCancelled {
                let currentObservedAt = model.team?.observedAt
                if currentObservedAt != observedAt {
                    observedAt = currentObservedAt
                    await readProject()
                } else {
                    try? await Task.sleep(for: .seconds(1))
                }
            }
        }
        .onDisappear { model.endProjectVisit(id: projectId) }
    }

    /// Reads the project again. The first read says when the person looked
    /// before this visit; the later ones ask for the same moment.
    private func readProject() async {
        do {
            let read = try await model.connection.codingProject(id: projectId, since: model.projectSinceAt(id: projectId), isKeptWorkEnough: true)
            model.keepProjectVisitRead(read, for: projectId)
            if model.shouldMarkProjectLooked(id: projectId) {
                // Not being able to note it is nothing to tell the person of.
                try? await model.connection.markCodingProjectLooked(id: projectId)
            }
        } catch is CancellationError {
        } catch {
            if (error as? URLError)?.code != .cancelled, read == nil { problemText = app.describe(error) }
        }
    }

    /// The sessions and the tables of its work are further down a long page,
    /// which a screenshot does not reach: a screen of the demo shows each alone.
    private static func isShownAlone(_ screen: String) -> Bool {
        #if DEBUG
            DemoServer.screen == screen
        #else
            false
        #endif
    }

    @ViewBuilder
    private var readySection: some View {
        if let ready = read?.readyItems, !ready.isEmpty {
            Section("Ready to merge") {
                CodingWorkColumnTitles(areMerged: false)
                ForEach(ready) { item in CodingWorkItemRow(item: item) }
            }
        }
    }

    @ViewBuilder
    private var suggestionSections: some View {
        ForEach(read?.suggestions ?? [], id: \.suggestionId) { suggestion in
            CodingSuggestionSection(suggestion: suggestion) { isDismissed in
                do {
                    let applied = try await model.connection.applyCodingSuggestion(
                        projectId: projectId, suggestionId: suggestion.suggestionId, isDismissed: isDismissed)
                    if applied {
                        doneText = isDismissed ? String(localized: "Suggestion dismissed") : String(localized: "Request accepted")
                    } else {
                        problemText = String(localized: "This suggestion changed. Check it again.")
                    }
                    await readProject()
                } catch {
                    problemText = app.describe(error)
                }
            }
        }
    }

    // MARK: What happened

    private func sinceSection(_ teamProject: CodingTeamProject) -> some View {
        let merged = (read?.workItems ?? []).filter { $0.teamWorkState == "merged" }
        let needsLookText = CodingWords.needsLook(teamProject.sessions)
        return Section {
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: CodingWords.counts(teamProject.sessions))
                if read != nil {
                    Text("\(merged.count) merged")
                }
                if let names = read?.metGoalSessionNames, !names.isEmpty {
                    Text("Goals met: \(names.joined(separator: ", "))")
                }
                if !needsLookText.isEmpty {
                    Text(verbatim: needsLookText).foregroundStyle(.orange)
                }
            }
            if !merged.isEmpty { CodingWorkColumnTitles(areMerged: true) }
            ForEach(merged.prefix(Self.itemsShown)) { item in
                CodingWorkItemRow(item: item)
            }
            if merged.count > Self.itemsShown {
                showAllLink(teamWorkState: "merged", count: merged.count)
            }
            ForEach(teamProject.project.factRows, id: \.factLabel) { fact in
                LabeledContent {
                    Text(verbatim: fact.factValue)
                } label: {
                    Text(verbatim: fact.factLabel)
                }
            }
        } header: {
            if let sinceAt = read?.sinceAt {
                Text("Since you last looked, \(CodingWords.ago(sinceAt))")
            } else {
                Text("Since you last looked")
            }
        }
    }

    // MARK: What waits

    @ViewBuilder
    private func waitingSection(_ teamProject: CodingTeamProject) -> some View {
        let shown = model.shownQuestions(projectId: projectId)
        if !shown.isEmpty || !teamProject.askingSessions.isEmpty || teamProject.laterQuestionCount > 0 {
            Section {
                ForEach(teamProject.askingSessions) { session in
                    CodingScreenQuestionLink(session: session)
                }
                CodingQuestionLinks(questions: shown, origin: .project(projectId))
            } header: {
                Text("Waiting on you")
            } footer: {
                if teamProject.laterQuestionCount > 0 {
                    CodingLaterText(laterCount: teamProject.laterQuestionCount)
                }
            }
        }
    }

    // MARK: What is left

    @ViewBuilder
    private var workSections: some View {
        if let read {
            let groups = CodingWorkState.allCases.map { state in
                (state: state, items: read.workItems.filter { !$0.isReady && $0.teamWorkState == state.rawValue })
            }.filter { !$0.items.isEmpty }
            if !groups.isEmpty {
                Section {
                    CodingWorkColumnTitles(areMerged: false)
                    ForEach(groups, id: \.state) { group in
                        Text(verbatim: "\(group.state.title)  \(group.items.count)")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(.secondary)
                            .accessibilityAddTraits(.isHeader)
                        ForEach(group.items.prefix(Self.itemsShown)) { item in
                            CodingWorkItemRow(item: item)
                        }
                        if group.items.count > Self.itemsShown {
                            showAllLink(teamWorkState: group.state.rawValue, count: group.items.count)
                        }
                    }
                } header: {
                    Text("What is left")
                }
            }
            if !read.workFailures.isEmpty {
                Section {
                    ForEach(read.workFailures, id: \.self) { failure in
                        Label {
                            Text(verbatim: failure)
                        } icon: {
                            Image(systemName: "exclamationmark.triangle")
                        }
                        .foregroundStyle(.orange)
                    }
                }
            }
        }
    }

    private func showAllLink(teamWorkState: String, count: Int) -> some View {
        NavigationLink(value: CodingTeamRoute.work(projectId: projectId, teamWorkState: teamWorkState)) {
            Text("Show all \(count)")
        }
    }

    // MARK: The lead

    @ViewBuilder
    private func leadSection(_ teamProject: CodingTeamProject) -> some View {
        Section {
            NavigationLink(value: CodingTeamRoute.leadMessages(projectId)) {
                LabeledContent("Messages to the lead") {
                    Text("\(read?.leadWaitingCount ?? 0) waiting")
                }
            }
            if let lead = teamProject.lead {
                let isWaiting = lead.herdrSessionState == "asking"
                if !lead.lastAgentText.isEmpty {
                    VStack(alignment: .leading, spacing: 6) {
                        MarkdownView(text: lead.lastAgentText)
                        Text(verbatim: CodingWords.ago(lead.lastAgentTextAt))
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                if isWaiting {
                    Text("The lead waits for an answer on its screen first.")
                        .foregroundStyle(.orange)
                }
                Group {
                    ForEach(teamProject.project.commonQuestions, id: \.self) { question in
                        Button {
                            Task { await ask(question) }
                        } label: {
                            Text(verbatim: question)
                        }
                        .actionColor()
                    }
                    TextField("Ask something else", text: $askText, axis: .vertical)
                        .lineLimit(1...5)
                    if !askText.trimmed.isEmpty {
                        Button("Ask", systemImage: "arrow.up") {
                            Task {
                                if await ask(askText.trimmed) { askText = "" }
                            }
                        }
                        .actionColor()
                    }
                }
                .disabled(isWaiting || isAsking)
                NavigationLink(value: CodingTarget(computer: lead.computerName, paneId: lead.paneId)) {
                    Text("The lead's conversation")
                }
            } else {
                if teamProject.isLeadMissing {
                    Text("The lead is not running.").foregroundStyle(.orange)
                }
                Button("Choose a lead", systemImage: "person.badge.key") { sheet = .project(teamProject.project) }
                    .actionColor()
            }
        } header: {
            Text("Ask the lead")
        }
    }

    @discardableResult
    private func ask(_ text: String) async -> Bool {
        isAsking = true
        defer { isAsking = false }
        do {
            let state = try await model.connection.askCodingLead(projectId: projectId, text: text)
            doneText = state == "working" ? String(localized: "The lead reads it in its turn") : String(localized: "Asked")
            askedCount += 1
            await model.load()
            return true
        } catch {
            problemText = app.describe(error)
            return false
        }
    }

    // MARK: Who does what

    private func sessionsSection(_ teamProject: CodingTeamProject) -> some View {
        Section {
            if teamProject.sessions.isEmpty {
                Text("No session belongs to it now.").foregroundStyle(.secondary)
            } else {
                CodingSessionLinks(sessions: teamProject.sessions, model: model, sheet: $sheet, retired: $retired,
                    doneText: $doneText, problemText: $problemText)
                NavigationLink(value: CodingTeamRoute.agents(projectId)) {
                    Text("Sessions and their agents")
                }
            }
        } header: {
            Text("Sessions")
        }
    }
}

/// CodingWorkState is a kind of what is left, in the order it is listed.
enum CodingWorkState: String, CaseIterable, Identifiable {
    case merging, open, inWork = "in_work", notStarted = "not_started", merged

    var id: String { rawValue }

    /// What is merged is told apart, with what happened.
    static let allCases: [CodingWorkState] = [.merging, .open, .inWork, .notStarted]

    var title: String {
        switch self {
        case .merging: String(localized: "Merging now")
        case .open: String(localized: "Open pull requests")
        case .inWork: String(localized: "In work")
        case .notStarted: String(localized: "Not started")
        case .merged: String(localized: "coding-work-merged", defaultValue: "Merged")
        }
    }
}

/// CodingWorkColumns lays a number, words and a time out as the columns of a
/// table. At the largest text sizes they stand under each other instead.
private struct CodingWorkColumns<NumberCell: View, WordsCell: View, TimeCell: View>: View {
    @ViewBuilder let numberCell: NumberCell
    @ViewBuilder let wordsCell: WordsCell
    @ViewBuilder let timeCell: TimeCell
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .subheadline) private var numberWidth = 54.0
    @ScaledMetric(relativeTo: .footnote) private var timeWidth = 78.0

    var body: some View {
        if dynamicTypeSize.isAccessibilitySize {
            VStack(alignment: .leading, spacing: 4) {
                numberCell
                wordsCell
                timeCell
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        } else {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                numberCell.frame(width: numberWidth, alignment: .leading)
                wordsCell.frame(maxWidth: .infinity, alignment: .leading)
                timeCell.frame(width: timeWidth, alignment: .trailing).multilineTextAlignment(.trailing)
            }
        }
    }
}

/// CodingWorkColumnTitles names the columns above the rows of work. Read out
/// loud a row says all of itself, so only the eyes need them.
struct CodingWorkColumnTitles: View {
    let areMerged: Bool
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        if !dynamicTypeSize.isAccessibilitySize {
            CodingWorkColumns {
                Text("Number")
            } wordsCell: {
                Text("Title")
            } timeCell: {
                if areMerged {
                    Text(verbatim: CodingWorkState.merged.title)
                } else {
                    Text("Updated")
                }
            }
            .font(.footnote)
            .foregroundStyle(.secondary)
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .accessibilityHidden(true)
        }
    }
}

/// CodingWorkItemRow is one pull request or issue, opening where it is.
struct CodingWorkItemRow: View {
    let item: CodingWorkItem

    /// How it stands, the words that need the person apart from the rest.
    private var stateTexts: [(text: String, isProblem: Bool)] {
        var texts: [(text: String, isProblem: Bool)] = []
        if item.isDraft { texts.append((String(localized: "draft"), false)) }
        if item.hasConflict { texts.append((String(localized: "conflict"), true)) }
        switch item.changeChecksState {
        case "passed": texts.append((String(localized: "checks passed"), false))
        case "failed": texts.append((String(localized: "checks failed"), true))
        case "running": texts.append((String(localized: "checks run"), false))
        default: break
        }
        if !item.sessionName.isEmpty { texts.append((item.sessionName, false)) }
        return texts
    }

    private var stateWords: AttributedString {
        var words = AttributedString()
        for state in stateTexts {
            if !words.characters.isEmpty { words += AttributedString(" · ") }
            var part = AttributedString(state.text)
            if state.isProblem { part.foregroundColor = .orange }
            words += part
        }
        return words
    }

    var body: some View {
        if let url = URL(string: item.itemUrl) {
            Link(destination: url) {
                CodingWorkColumns {
                    Text(verbatim: item.itemLabel)
                        .font(.subheadline)
                        .foregroundStyle(Color.accentColor)
                } wordsCell: {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: item.itemTitle)
                            .foregroundStyle(Color(.label))
                            .lineLimit(3)
                        if item.isReady, let commit = item.readyCommit {
                            if let proof = item.proofText, !proof.isEmpty {
                                Text(verbatim: proof).font(.footnote).foregroundStyle(.primary)
                            }
                            Text(verbatim: commit).font(.caption2.monospaced()).foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        if !stateTexts.isEmpty {
                            Text(stateWords)
                                .font(.footnote)
                                .foregroundStyle(Color(.secondaryLabel))
                        }
                    }
                } timeCell: {
                    if let changedAt = ServerTime.date(item.changedAt) {
                        Text(changedAt, format: .relative(presentation: .named, unitsStyle: .abbreviated))
                            .font(.footnote)
                            .foregroundStyle(Color(.secondaryLabel))
                    }
                }
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
        }
    }
}

/// CodingWorkScreen is every item of one kind of a project's work.
struct CodingWorkScreen: View {
    let projectId: String
    let teamWorkState: String
    let model: CodingTeamModel

    private var read: CodingProjectRead? { model.projectReads[projectId] }

    var body: some View {
        List {
            Section {
                CodingWorkColumnTitles(areMerged: teamWorkState == "merged")
                ForEach((read?.workItems ?? []).filter { !$0.isReady && $0.teamWorkState == teamWorkState }) { item in
                    CodingWorkItemRow(item: item)
                }
            } footer: {
                if read?.isWorkTruncated == true { Text("Only the newest are listed.") }
            }
        }
        .navigationTitle(CodingWorkState(rawValue: teamWorkState)?.title ?? "")
    }
}

/// CodingSessionLinks are the sessions of a project, each opening itself.
struct CodingSessionLinks: View {
    let sessions: [CodingTeamSession]
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    /// The one to retire, asked about by the list these are in.
    @Binding var retired: CodingTeamSession?
    @Binding var doneText: String?
    @Binding var problemText: String?
    @Environment(AppModel.self) private var app

    var body: some View {
        ForEach(sessions) { session in
            let assignments = (model.team?.assignments ?? []).filter { $0.isOpen && $0.sessionId == session.id }
            CodingTeamSessionLink(session: session, assignments: assignments,
                onNext: {
                    let current = (model.team?.assignments ?? []).filter { $0.isOpen && $0.sessionId == session.id && !$0.isFailed }
                    sheet = .next(current)
                },
                onGiveWork: { sheet = .assign(CodingAssignStart(targetSessionId: session.id)) },
                onHandoff: { sheet = .assign(CodingAssignStart(isHandoff: true, sourceSessionId: session.id)) },
                onClearGoal: { Task { await clearGoal(model.session(id: session.id) ?? session) } },
                onRetire: { retired = model.session(id: session.id) ?? session },
                onKeepOpen: { Task { await keepOpen(model.session(id: session.id) ?? session) } })
        }
    }

    private func keepOpen(_ session: CodingTeamSession) async {
        do {
            try await model.connection.cancelCodingAssignment(id: session.retiringAssignmentId)
            doneText = String(localized: "\(session.sessionName) stays open")
        } catch {
            problemText = app.describe(error)
        }
        await model.load()
    }

    private func clearGoal(_ session: CodingTeamSession) async {
        do {
            var work = CodingWork()
            work.isGoalCleared = true
            try await model.connection.assignCodingWork(computerName: session.computerName, paneId: session.paneId, work: work)
            doneText = String(localized: "The goal of \(session.sessionName) is cleared")
        } catch {
            problemText = app.describe(error)
        }
        await model.load()
    }
}

/// Asks before a session retires. It sits on the list: on a row it would close
/// as the row is drawn again.
private struct CodingRetireAlert: ViewModifier {
    @Binding var retired: CodingTeamSession?
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Binding var problemText: String?
    @Environment(AppModel.self) private var app

    func body(content: Content) -> some View {
        content.alert(
            Text("Retire \(retired?.sessionName ?? "")?"), isPresented: Binding(get: { retired != nil }, set: { if !$0 { retired = nil } }), presenting: retired
        ) { session in
            Button("Retire") { Task { await retire(session) } }
            Button("Cancel", role: .cancel) {}
        } message: { _ in
            Text("It finishes what it is doing, then its session is closed. Its lead is told. Until then you can keep it open.")
        }
    }

    private func retire(_ session: CodingTeamSession) async {
        do {
            try await model.connection.retireCodingSession(computerName: session.computerName, paneId: session.paneId)
            doneText = String(localized: "\(session.sessionName) closes once it is done")
        } catch {
            problemText = app.describe(error)
        }
        await model.load()
    }
}

extension View {
    func retiresCodingSession(
        _ retired: Binding<CodingTeamSession?>, model: CodingTeamModel, doneText: Binding<String?>, problemText: Binding<String?>
    ) -> some View {
        modifier(CodingRetireAlert(retired: retired, model: model, doneText: doneText, problemText: problemText))
    }
}

/// CodingOtherSessionsScreen is the sessions no project has.
struct CodingOtherSessionsScreen: View {
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    @Binding var doneText: String?
    @Binding var problemText: String?
    @State private var retired: CodingTeamSession?

    var body: some View {
        List {
            if let team = model.team {
                CodingSessionLinks(sessions: team.otherSessions, model: model, sheet: $sheet, retired: $retired,
                    doneText: $doneText, problemText: $problemText)
            }
        }
        .navigationTitle(model.team?.projects.isEmpty == true ? Text("Sessions") : Text("Everything else"))
        .refreshable { await model.load() }
        .retiresCodingSession($retired, model: model, doneText: $doneText, problemText: $problemText)
    }
}

/// CodingProjectAgentsScreen is a project's tree: its lead, the other
/// sessions, and under each the agents it started.
struct CodingProjectAgentsScreen: View {
    let projectId: String
    let model: CodingTeamModel
    /// The agents of each session for its current request, by the session's id.
    @State private var reads: [String: HerdrSubagents] = [:]

    private var sessions: [CodingTeamSession] { model.project(id: projectId)?.sessions ?? [] }

    var body: some View {
        List {
            ForEach(sessions) { session in
                Section {
                    CodingTeamSessionLink(session: session, isShort: true)
                    ForEach(reads[session.id]?.tree ?? []) { node in
                        CodingAgentNodeView(node: node)
                    }
                    if session.runningSubagentCount > 0, reads[session.id] == nil {
                        ProgressView().frame(maxWidth: .infinity)
                    }
                }
            }
        }
        .navigationTitle("Sessions and their agents")
        .task(id: model.team?.observedAt) {
            // Those that ended are read once: they do not change.
            for session in sessions where session.runningSubagentCount > 0 || reads[session.id] == nil {
                guard !Task.isCancelled else { return }
                // A session that cannot be read keeps what was read before.
                if let read = try? await model.connection.readHerdrSubagents(computer: session.computerName, paneId: session.paneId) {
                    reads[session.id] = read
                }
            }
        }
    }
}

/// CodingPromptsScreen is the commands TeaNode allowed by itself.
struct CodingPromptsScreen: View {
    let projectId: String
    let connection: Connection
    @Environment(AppModel.self) private var app
    @State private var prompts: [CodingPrompt] = []
    @State private var totalCount: Int?
    @State private var problemText: String?
    private static let pageCount = 50

    var body: some View {
        List {
            ForEach(Array(prompts.enumerated()), id: \.offset) { _, prompt in
                VStack(alignment: .leading, spacing: 4) {
                    Text(verbatim: prompt.promptText)
                        .font(.callout)
                        .monospaced()
                    Text(verbatim: [prompt.paneName, prompt.computerName, CodingWords.ago(prompt.createdAt)].filter { !$0.isEmpty }.joined(separator: " · "))
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
            }
            if let totalCount, prompts.count < totalCount {
                ProgressView()
                    .frame(maxWidth: .infinity)
                    .task(id: prompts.count) { await load() }
            }
        }
        .navigationTitle("Allowed commands")
        .overlay {
            if totalCount == 0 {
                ContentUnavailableView("Nothing was allowed by itself yet", systemImage: "checkmark.shield")
            } else if totalCount == nil {
                if let problemText {
                    LoadFailedView(problemText: problemText) { await load() }
                } else {
                    ProgressView()
                }
            }
        }
        .task { if totalCount == nil { await load() } }
    }

    private func load() async {
        do {
            let page = try await connection.codingPrompts(projectId: projectId, limit: Self.pageCount, offset: prompts.count)
            prompts += page.prompts
            // Fewer than were counted, when some went meanwhile.
            totalCount = page.prompts.isEmpty ? prompts.count : page.totalCount
        } catch is CancellationError {
        } catch {
            problemText = app.describe(error)
        }
    }
}
