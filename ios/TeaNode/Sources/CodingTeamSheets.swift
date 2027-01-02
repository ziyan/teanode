import SwiftUI
import TeaNodeKit

/// CodingAssignStart is what the sheet of giving work opens with.
struct CodingAssignStart: Hashable {
    var isHandoff = false
    var sourceSessionId = ""
    var targetSessionId = ""
    /// The account running low, whose sessions hand off.
    var account: CodingAccount?
}

/// CodingTeamSheet is a sheet over the projects.
enum CodingTeamSheet: Identifiable, Hashable {
    case freshStart(String, String, String)
    case assign(CodingAssignStart)
    /// A new session of a project.
    case open(CodingTeamProject)
    /// A project's settings; nil makes a new one.
    case project(CodingProject?)
    /// A new project of the sessions that share a repository.
    case suggested(CodingSuggestedProject)
    case order
    case askLead(CodingTeamProject)
    /// The work a session gets once it is idle.
    case next([CodingAssignment])

    var id: String {
        switch self {
        case .freshStart(let projectId, _, _): "fresh-\(projectId)"
        case .assign: "assign"
        case .open(let teamProject): "open-\(teamProject.id)"
        case .project(let project): "project-\(project?.id ?? "")"
        case .suggested(let suggested): "suggested-\(suggested.id)"
        case .order: "order"
        case .askLead(let teamProject): "ask-lead-\(teamProject.id)"
        case .next(let assignments): "next-\(assignments.map(\.id).joined(separator: "-"))"
        }
    }
}

struct CodingTeamSheetView: View {
    let sheet: CodingTeamSheet
    let model: CodingTeamModel
    @Binding var doneText: String?
    let onOpened: (HerdrSession) -> Void

    var body: some View {
        switch sheet {
        case .freshStart(let projectId, let notice, let codingAgentKind): CodingFreshStartSheet(projectId: projectId, notice: notice, codingAgentKind: codingAgentKind, model: model, doneText: $doneText)
        case .assign(let start): CodingAssignSheet(start: start, model: model, doneText: $doneText)
        case .open(let teamProject):
            CodingOpenSheet(
                computerNames: model.team?.computers.map(\.computerName) ?? [], connection: model.connection, teamProject: teamProject, onOpened: onOpened)
        case .project(let project): CodingProjectSheet(project: project, model: model, doneText: $doneText)
        case .suggested(let suggested): CodingProjectSheet(project: nil, suggested: suggested, model: model, doneText: $doneText)
        case .order: CodingOrderSheet(model: model, doneText: $doneText)
        case .askLead(let teamProject): CodingAskLeadSheet(teamProject: teamProject, model: model, doneText: $doneText)
        case .next(let assignments): CodingNextSheet(assignments: assignments, model: model, doneText: $doneText)
        }
    }
}

/// CodingNextSheet is all of what a session is given next, and the way to take
/// it back.
private struct CodingNextSheet: View {
    let assignments: [CodingAssignment]
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var isCanceling = false
    @State private var problemText: String?

    var body: some View {
        NavigationStack {
            Form {
                ForEach(assignments) { assignment in
                    Section {
                        ForEach([assignment.goalText, assignment.instructionText].filter { !$0.isEmpty }, id: \.self) { text in
                            Text(verbatim: text).textSelection(.enabled)
                        }
                        Button("Take it back", systemImage: "arrow.uturn.backward", role: .destructive) {
                            Task { await cancel(assignment) }
                        }
                        .tint(.red)
                        .actionColor(isDestructive: true)
                        .disabled(isCanceling)
                    } header: {
                        Text(verbatim: assignment.taskName.isEmpty ? assignment.paneName : assignment.taskName)
                    }
                }
            }
            .navigationTitle(Text("What is next"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .topBarTrailing) { Button("Done") { dismiss() } } }
        }
        .toast(done: .constant(nil), problem: $problemText)
    }

    private func cancel(_ assignment: CodingAssignment) async {
        isCanceling = true
        defer { isCanceling = false }
        do {
            try await model.connection.cancelCodingAssignment(id: assignment.id)
            doneText = String(localized: "Taken back")
            dismiss()
        } catch { problemText = app.describe(error) }
        await model.load()
    }
}

private struct CodingAskLeadSheet: View {
    let teamProject: CodingTeamProject
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var questionText = ""
    @State private var isSending = false
    @State private var problemText: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Ask the lead", text: $questionText, axis: .vertical)
                        .lineLimit(2...8)
                    Button("Send question") { Task { await send() } }
                        .disabled(questionText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isSending)
                }
            }
            .navigationTitle(Text(verbatim: teamProject.project.projectName))
            .toolbar { ToolbarItem(placement: .topBarTrailing) { Button("Done") { dismiss() } } }
        }
        .toast(done: .constant(nil), problem: $problemText)
    }

    private func send() async {
        isSending = true
        defer { isSending = false }
        do {
            _ = try await model.connection.askCodingLead(projectId: teamProject.id, text: questionText)
            doneText = String(localized: "Sent to the lead")
            dismiss()
        } catch { problemText = app.describe(error) }
    }
}

/// CodingSessionPicker chooses a session, by computer.
struct CodingSessionPicker<Title: View>: View {
    let sessions: [CodingTeamSession]
    let noneText: String
    @Binding var sessionId: String
    @ViewBuilder let title: () -> Title

    var body: some View {
        Picker(selection: $sessionId) {
            Text(verbatim: noneText).tag("")
            ForEach(Set(sessions.map(\.computerName)).sorted(), id: \.self) { computerName in
                Section {
                    ForEach(sessions.filter { $0.computerName == computerName }) { session in
                        VStack(alignment: .leading) {
                            Text(verbatim: session.sessionName)
                            Text(verbatim: [session.codingAgentName, session.paneName].filter { !$0.isEmpty }.joined(separator: " · "))
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                        }
                        .tag(session.id)
                    }
                } header: {
                    Text(verbatim: computerName)
                }
            }
        } label: {
            title()
        }
        .pickerStyle(.navigationLink)
    }
}

/// CodingAssignSheet gives work to a session: something new, or what another
/// session does now, on any computer and either coding agent.
struct CodingAssignSheet: View {
    let start: CodingAssignStart
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var isHandoff: Bool
    @State private var sourceId = ""
    @State private var targetId = ""
    @State private var work = CodingWork()
    @State private var isBusy = false
    @State private var problemText: String?
    @State private var unusedText: String?

    init(start: CodingAssignStart, model: CodingTeamModel, doneText: Binding<String?>) {
        self.start = start
        self.model = model
        _doneText = doneText
        _isHandoff = State(initialValue: start.isHandoff)
        _sourceId = State(initialValue: start.sourceSessionId)
        _targetId = State(initialValue: start.targetSessionId)
    }

    private var sessions: [CodingTeamSession] { model.team?.sessions ?? [] }
    private var sources: [CodingTeamSession] {
        sessions.filter { session in start.account.map { session.accountKey == $0.accountKey } ?? true }
    }
    private var source: CodingTeamSession? { sessions.first { $0.id == sourceId } }
    private var target: CodingTeamSession? { sessions.first { $0.id == targetId } }
    private var isReplacingGoal: Bool {
        target?.hasActiveGoal == true && (isHandoff || !work.goalText.trimmed.isEmpty)
    }
    private var isWorkStartAsked: Bool {
        target?.isWorkStartAsked == true && (isHandoff || !work.goalText.trimmed.isEmpty || !work.instructionText.trimmed.isEmpty)
    }
    private var isComplete: Bool {
        guard target != nil, !isReplacingGoal || work.shouldReplaceGoal else { return false }
        if isWorkStartAsked {
            guard let start = work.codingWorkStart else { return false }
            // A cleared session knows only what it is given here.
            if start == .fresh, !isHandoff, work.taskName.trimmed.isEmpty || work.goalText.trimmed.isEmpty { return false }
        }
        if isHandoff { return source != nil && sourceId != targetId }
        return [work.taskName, work.goalText, work.instructionText].contains { !$0.trimmed.isEmpty }
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("Kind of work", selection: $isHandoff) {
                        Text("New work").tag(false)
                        Text("Hand off").tag(true)
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets())
                } footer: {
                    if isHandoff {
                        Text(
                            "The session handing off writes a note of what is done and what is left. The note, the name and the goal go to the other one, on any computer, Claude Code or Codex."
                        )
                    }
                }
                Section {
                    if isHandoff {
                        CodingSessionPicker(sessions: sources, noneText: String(localized: "Choose a session"), sessionId: $sourceId) {
                            Text("coding-from-session", comment: "The session handing its work off")
                        }
                    }
                    CodingSessionPicker(
                        sessions: sessions.filter { !isHandoff || $0.id != sourceId }, noneText: String(localized: "Choose a session"),
                        sessionId: $targetId
                    ) {
                        if isHandoff {
                            Text("coding-to-session", comment: "The session taking the work over")
                        } else {
                            Text("Session")
                        }
                    }
                }
                Section {
                    TextField("Name of the task", text: $work.taskName, prompt: isHandoff ? source.map { Text(verbatim: $0.sessionName) } : nil)
                    if !isHandoff {
                        TextField("Goal: what is true when it is done", text: $work.goalText, axis: .vertical)
                            .lineLimit(2...6)
                        TextField("Instruction", text: $work.instructionText, axis: .vertical)
                            .lineLimit(3...10)
                    }
                }
                if isReplacingGoal, let target {
                    Section {
                        Toggle("Replace the goal it works on", isOn: $work.shouldReplaceGoal)
                    } footer: {
                        Text(verbatim: target.goalText)
                    }
                }
                if isWorkStartAsked {
                    Section {
                        Picker("This session did other work before", selection: $work.codingWorkStart) {
                            Text("Start fresh").tag(CodingWorkStart?.some(.fresh))
                            Text("Build on that work").tag(CodingWorkStart?.some(.continue))
                        }
                        .pickerStyle(.inline)
                        .labelsHidden()
                    } header: {
                        Text("This session did other work before")
                    } footer: {
                        switch work.codingWorkStart {
                        case .continue: Text("The session keeps what it just learned.")
                        case _ where isHandoff:
                            Text("Start fresh for work that has nothing to do with it. The session forgets its conversation and is given the note.")
                        default:
                            Text(
                                "Start fresh for work that has nothing to do with it. The session forgets its conversation, so the name and the goal have to say it all."
                            )
                        }
                    }
                }
            }
            .navigationTitle(isHandoff ? Text("Hand off") : Text("Assign work"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if isBusy {
                        ProgressView()
                    } else {
                        Button {
                            Task { await assign() }
                        } label: {
                            if isHandoff { Text("Hand off") } else { Text("Assign") }
                        }
                        .disabled(!isComplete)
                    }
                }
            }
            .onChange(of: targetId) {
                work.shouldReplaceGoal = false
                work.codingWorkStart = nil
            }
            .toast(done: $unusedText, problem: $problemText)
        }
        .interactiveDismissDisabled(isBusy)
    }

    private func assign() async {
        guard let target else { return }
        isBusy = true
        defer { isBusy = false }
        var given = CodingWork()
        given.taskName = work.taskName.trimmed
        given.shouldReplaceGoal = isReplacingGoal && work.shouldReplaceGoal
        given.codingWorkStart = isWorkStartAsked ? work.codingWorkStart : nil
        if isHandoff {
            given.sourceComputerName = source?.computerName ?? ""
            given.sourcePaneId = source?.paneId ?? ""
        } else {
            given.goalText = work.goalText.trimmed
            given.instructionText = work.instructionText.trimmed
        }
        do {
            try await model.connection.assignCodingWork(computerName: target.computerName, paneId: target.paneId, work: given)
            if isHandoff, let source {
                doneText = String(localized: "\(source.sessionName) is asked for a note, then \(target.sessionName) takes over")
            } else if target.herdrSessionState == "idle" {
                doneText = String(localized: "Given to \(target.sessionName)")
            } else {
                doneText = String(localized: "\(target.sessionName) gets it as soon as it is idle")
            }
            dismiss()
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }
}

/// CodingProjectSheet makes a project, or changes one. Only what was changed
/// is sent, so that a lead whose computer is away is not looked for again.
struct CodingProjectSheet: View {
    let project: CodingProject?
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var projectName: String
    @State private var projectKey: String
    @State private var matchesText: String
    @State private var leadId: String
    @State private var isLeadKeptRunning: Bool
    @State private var questionAsker: String
    @State private var questionsShownMost: Int
    @State private var commonText: String
    @State private var allowedAccountKeys: Set<String>?
    @State private var choices: [CodingAccountChoice] = []
    @State private var initialAllowedKeys = Set<String>()
    @State private var leadMessageMinutes: Int
    @State private var statusUpdateMinutes: Int
    @State private var isAlwaysYes: Bool
    @State private var isAskingBeforeDelete: Bool
    @State private var isAskingBeforeSudoOrForcePush: Bool
    @State private var isConfirmingDelete = false
    @State private var isBusy = false
    @State private var problemText: String?
    @State private var unusedText: String?

    private static let statusMinutes = [0, 15, 30, 60, 120, 240, 480]

    init(project: CodingProject?, suggested: CodingSuggestedProject? = nil, model: CodingTeamModel, doneText: Binding<String?>) {
        self.project = project
        self.model = model
        _doneText = doneText
        _projectName = State(initialValue: project?.projectName ?? suggested?.projectName ?? "")
        _projectKey = State(initialValue: project?.projectKey ?? "")
        _matchesText = State(initialValue: (project?.sessionMatches ?? [suggested?.repositoryMatch].compactMap { $0 }).joined(separator: "\n"))
        _leadId = State(initialValue: Self.leadId(of: project))
        _isLeadKeptRunning = State(initialValue: project?.isLeadKeptRunning ?? false)
        _questionAsker = State(initialValue: project?.questionAsker ?? "session")
        _questionsShownMost = State(initialValue: project?.questionsShownMost ?? 3)
        _commonText = State(initialValue: (project?.commonQuestions ?? []).joined(separator: "\n"))
        _leadMessageMinutes = State(initialValue: project?.leadMessageMinutes ?? 10)
        _statusUpdateMinutes = State(initialValue: project?.statusUpdateMinutes ?? 0)
        _isAlwaysYes = State(initialValue: project?.commandPromptPolicy == "always_yes")
        _isAskingBeforeDelete = State(initialValue: project?.isAskingBeforeDelete ?? true)
        _isAskingBeforeSudoOrForcePush = State(initialValue: project?.isAskingBeforeSudoOrForcePush ?? true)
    }

    private static func leadId(of project: CodingProject?) -> String {
        guard let project, !project.leadPaneId.isEmpty else { return "" }
        return "\(project.leadComputerName)/\(project.leadPaneId)"
    }

    private static func lines(of text: String) -> [String] {
        text.split(separator: "\n").map { String($0).trimmed }.filter { !$0.isEmpty }
    }

    private var sessions: [CodingTeamSession] { model.team?.sessions ?? [] }
    private var isLeadGone: Bool {
        !leadId.isEmpty && leadId == Self.leadId(of: project) && !sessions.contains { $0.id == leadId }
    }

    /// The repositories of sessions no project has yet, to add with a press.
    private var repositories: [String] {
        let known = Self.lines(of: matchesText)
        let found = Set((model.team?.otherSessions ?? []).map { $0.repositoryUrl.replacingOccurrences(of: "https://", with: "") })
        return found.filter { !$0.isEmpty && !known.contains($0) }.sorted()
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name of the project", text: $projectName)
                    LabeledContent("Short key") {
                        TextField("Short key", text: $projectKey, prompt: Text("From the name"))
                            .multilineTextAlignment(.trailing)
                            .textInputAutocapitalization(.characters)
                            .autocorrectionDisabled()
                    }
                }
                sessionsSection
                leadSection
                if !choices.isEmpty {
                    Section("Allowed accounts") {
                        ForEach(choices, id: \.accountKey) { choice in
                            Toggle(isOn: Binding(
                                get: { (allowedAccountKeys ?? initialAllowedKeys).contains(choice.accountKey) },
                                set: { isAllowed in
                                    var keys = allowedAccountKeys ?? initialAllowedKeys
                                    if isAllowed { keys.insert(choice.accountKey) } else { keys.remove(choice.accountKey) }
                                    allowedAccountKeys = keys
                                }
                            )) { Text(verbatim: choice.accountLabel) }
                        }
                    }
                }
                leadMessageSection
                statusSection
                questionsSection
                commandsSection
                if let project {
                    Section {
                        NavigationLink {
                            CodingPromptsScreen(projectId: project.id, connection: model.connection)
                        } label: {
                            Text("See what was allowed")
                        }
                    }
                    Section {
                        Button("Delete project", systemImage: "trash", role: .destructive) { isConfirmingDelete = true }
                            .tint(.red)
                            .actionColor(isDestructive: true)
                            .actionColor(isDestructive: true)
                            .confirmationDialog("Delete \(project.projectName)?", isPresented: $isConfirmingDelete, titleVisibility: .visible) {
                                Button("Delete", role: .destructive) { Task { await delete(project) } }
                            } message: {
                                Text("Its questions and settings are deleted with it. Its sessions keep running.")
                            }
                    }
                }
            }
            .task {
                guard let project else { return }
                do {
                    let page = try await model.connection.codingProject(id: project.id, since: nil, isKeptWorkEnough: true)
                    choices = page.accountChoices ?? []
                    initialAllowedKeys = Set(page.allowedAccountKeys ?? [])
                } catch is CancellationError {
                } catch {
                    problemText = app.describe(error)
                }
            }
            .navigationTitle(project == nil ? Text("New project") : Text("Project settings"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if isBusy {
                        ProgressView()
                    } else {
                        Button {
                            Task { await save() }
                        } label: {
                            if project == nil { Text("Create") } else { Text("Save") }
                        }
                        .disabled(projectName.trimmed.isEmpty)
                    }
                }
            }
            .toast(done: $unusedText, problem: $problemText)
        }
        .interactiveDismissDisabled(isBusy)
    }

    private var sessionsSection: some View {
        Section {
            TextField("Sessions that belong to it", text: $matchesText, prompt: Text(verbatim: "github.com/example/website"), axis: .vertical)
                .lineLimit(2...8)
                .monospaced()
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
            ForEach(repositories.prefix(4), id: \.self) { repository in
                Button {
                    matchesText = (Self.lines(of: matchesText) + [repository]).joined(separator: "\n")
                } label: {
                    Label {
                        Text(verbatim: repository)
                    } icon: {
                        Image(systemName: "plus")
                    }
                }
                .actionColor()
            }
        } header: {
            Text("Sessions that belong to it")
        } footer: {
            Text("One a line: a repository, a directory, or the name of a herdr workspace.")
        }
    }

    @ViewBuilder
    private var leadSection: some View {
        Section {
            CodingSessionPicker(sessions: sessions, noneText: String(localized: "No lead"), sessionId: $leadId) {
                Text("coding-lead", comment: "The session that leads a project")
            }
            if isLeadGone {
                Text("The lead on \(project?.leadComputerName ?? "") is not running now.")
                    .foregroundStyle(.orange)
            }
            Toggle("Keep the lead running", isOn: $isLeadKeptRunning)
        } footer: {
            Text("Opened again with its conversation when its pane is gone.")
        }
    }

    private var leadMessageSection: some View {
        Section {
            Stepper(value: $leadMessageMinutes, in: 0...1440) {
                LabeledContent("Messages to the lead") {
                    if leadMessageMinutes == 0 {
                        Text("Immediately")
                    } else {
                        Text("\(leadMessageMinutes) min")
                    }
                }
            }
        } footer: {
            Text("The first message and urgent messages go through immediately.")
        }
    }

    private var statusSection: some View {
        Section {
            Picker("Status update in the feed", selection: $statusUpdateMinutes) {
                ForEach(Self.statusMinutes, id: \.self) { minutes in
                    Text(verbatim: Self.everyText(minutes)).tag(minutes)
                }
            }
        } footer: {
            Text("The lead is asked for it, and your phone is told. Nothing is posted while nothing happens.")
        }
    }

    private static func everyText(_ minutes: Int) -> String {
        if minutes == 0 { return String(localized: "coding-status-never", defaultValue: "Never") }
        if minutes < 60 { return String(localized: "Every \(minutes) minutes") }
        return minutes == 60 ? String(localized: "Every hour") : String(localized: "Every \(minutes / 60) hours")
    }

    @ViewBuilder
    private var questionsSection: some View {
        Section {
            Picker("Who may ask you", selection: $questionAsker) {
                Text("Only the lead").tag("lead")
                Text("Every session").tag("session")
                Text("Nobody").tag("nobody")
            }
            Stepper(value: $questionsShownMost, in: 0...20) {
                LabeledContent("Questions shown at once") { Text(verbatim: "\(questionsShownMost)") }
            }
        } footer: {
            VStack(alignment: .leading, spacing: 6) {
                switch questionAsker {
                case "lead": Text("Other sessions ask the lead.")
                case "nobody": Text("Sessions decide and report what they chose.")
                default: Text("Straight to your list, the lead is not disturbed.")
                }
                Text("The rest wait, and the next appears when you answer one. 0 holds them all back. Urgent ones always show.")
            }
        }
        Section {
            TextField("Questions you often ask the lead", text: $commonText, axis: .vertical)
                .lineLimit(2...8)
        } header: {
            Text("Questions you often ask the lead")
        } footer: {
            Text("One a line. Each is a button on the project's page.")
        }
    }

    private var commandsSection: some View {
        Section {
            Picker("When a session asks to run a command", selection: $isAlwaysYes) {
                Text("Ask me").tag(false)
                Text("Always say yes").tag(true)
            }
            .pickerStyle(.inline)
            .labelsHidden()
            if isAlwaysYes {
                Toggle("Still ask me before deleting outside the project", isOn: $isAskingBeforeDelete)
                Toggle("Still ask me before sudo and force push", isOn: $isAskingBeforeSudoOrForcePush)
            }
        } header: {
            Text("When a session asks to run a command")
        } footer: {
            if isAlwaysYes {
                Text(
                    "TeaNode answers at once and keeps a list of what it allowed. The exceptions are found by reading the command, so one hidden inside a script is missed."
                )
            }
        }
    }

    private var change: CodingProjectChange {
        func changed<Value: Equatable>(_ after: Value, _ before: Value?) -> Value? { after == before ? nil : after }
        var change = CodingProjectChange()
        change.projectName = changed(projectName.trimmed, project?.projectName)
        if !projectKey.trimmed.isEmpty { change.projectKey = changed(projectKey.trimmed, project?.projectKey) }
        change.sessionMatches = changed(Self.lines(of: matchesText), project?.sessionMatches)
        if leadId != Self.leadId(of: project) {
            let lead = sessions.first { $0.id == leadId }
            change.leadComputerName = lead?.computerName ?? ""
            change.leadPaneId = lead?.paneId ?? ""
        }
        change.isLeadKeptRunning = changed(isLeadKeptRunning, project?.isLeadKeptRunning)
        change.questionAsker = changed(questionAsker, project?.questionAsker)
        change.questionsShownMost = changed(questionsShownMost, project?.questionsShownMost)
        // Left empty, a new project gets the usual questions.
        let commonQuestions = Self.lines(of: commonText)
        if project != nil || !commonQuestions.isEmpty { change.commonQuestions = changed(commonQuestions, project?.commonQuestions) }
        if let allowedAccountKeys, allowedAccountKeys != initialAllowedKeys {
            change.allowedAccountKeys = allowedAccountKeys.sorted()
        }
        change.leadMessageMinutes = changed(leadMessageMinutes, project?.leadMessageMinutes)
        change.statusUpdateMinutes = changed(statusUpdateMinutes, project?.statusUpdateMinutes)
        change.commandPromptPolicy = changed(isAlwaysYes ? "always_yes" : "ask", project?.commandPromptPolicy)
        change.isAskingBeforeDelete = changed(isAskingBeforeDelete, project?.isAskingBeforeDelete)
        change.isAskingBeforeSudoOrForcePush = changed(isAskingBeforeSudoOrForcePush, project?.isAskingBeforeSudoOrForcePush)
        return change
    }

    private func save() async {
        isBusy = true
        defer { isBusy = false }
        do {
            let saved = try await model.connection.saveCodingProject(id: project?.id, change: change)
            doneText = String(localized: "\(saved.projectName) is saved")
            dismiss()
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }

    private func delete(_ project: CodingProject) async {
        isBusy = true
        defer { isBusy = false }
        do {
            try await model.connection.deleteCodingProject(id: project.id)
            doneText = String(localized: "\(project.projectName) is deleted")
            dismiss()
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }
}

/// CodingOrderSheet is the order of the projects, whose first one's questions
/// come first, and how many questions of each show at once.
struct CodingOrderSheet: View {
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.dismiss) private var dismiss
    @State private var projects: [CodingTeamProject]
    @State private var shownMost: [String: Int]
    @State private var isBusy = false
    @State private var problemText: String?
    @State private var unusedText: String?

    init(model: CodingTeamModel, doneText: Binding<String?>) {
        self.model = model
        _doneText = doneText
        let projects = model.team?.projects ?? []
        _projects = State(initialValue: projects)
        _shownMost = State(initialValue: Dictionary(uniqueKeysWithValues: projects.map { ($0.id, $0.project.questionsShownMost) }))
    }

    var body: some View {
        NavigationStack {
            List {
                Section {
                    ForEach(projects) { teamProject in
                        if dynamicTypeSize.isAccessibilitySize {
                            VStack(alignment: .leading) {
                                words(of: teamProject)
                                Stepper(value: shownBinding(teamProject.id), in: 0...20) { words(of: teamProject) }
                                    .labelsHidden()
                            }
                        } else {
                            Stepper(value: shownBinding(teamProject.id), in: 0...20) { words(of: teamProject) }
                        }
                    }
                    .onMove { projects.move(fromOffsets: $0, toOffset: $1) }
                } footer: {
                    Text("The first project's questions come first.")
                }
            }
            .environment(\.editMode, .constant(.active))
            .navigationTitle("Edit projects")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if isBusy {
                        ProgressView()
                    } else {
                        Button("Save") { Task { await save() } }
                    }
                }
            }
            .toast(done: $unusedText, problem: $problemText)
        }
        .interactiveDismissDisabled(isBusy)
    }

    private func words(of teamProject: CodingTeamProject) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(verbatim: teamProject.project.projectName).font(.headline)
            Text("\(shownMost[teamProject.id] ?? 0) shown, \(teamProject.laterQuestionCount) held back")
                .font(.subheadline)
                .foregroundStyle(.secondary)
        }
    }

    private func shownBinding(_ projectId: String) -> Binding<Int> {
        Binding(get: { shownMost[projectId] ?? 0 }, set: { shownMost[projectId] = $0 })
    }

    private func save() async {
        isBusy = true
        defer { isBusy = false }
        do {
            for teamProject in projects where shownMost[teamProject.id] != teamProject.project.questionsShownMost {
                var change = CodingProjectChange()
                change.questionsShownMost = shownMost[teamProject.id]
                try await model.connection.saveCodingProject(id: teamProject.id, change: change)
            }
            if projects.map(\.id) != (model.team?.projects ?? []).map(\.id) {
                try await model.connection.orderCodingProjects(ids: projects.map(\.id))
            }
            dismiss()
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }
}
