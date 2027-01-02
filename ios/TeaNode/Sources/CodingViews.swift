import PhotosUI
import SwiftUI
import TeaNodeKit

/// CodingTarget names one coding session to open: the computer and the pane,
/// as no two computers' panes are told apart by the pane's id alone.
struct CodingTarget: Hashable {
    let computer: String
    let paneId: String

    var id: String { "\(computer)/\(paneId)" }
}

/// CodingWorkspace is the coding sessions of one herdr workspace on one
/// computer, in tab order.
struct CodingWorkspace: Identifiable {
    let id: String
    let computer: String
    let title: String
    let sessions: [HerdrSession]
}

/// CodingModel is the list of the person's coding sessions, shared by the
/// list and the session on screen, which keeps the sessions' states.
@MainActor
@Observable
final class CodingModel {
    let connection: Connection
    var list: HerdrList?
    var loadFailureText: String?
    /// The turns last read of each session, by its id, so a session's screen
    /// made again (SwiftUI can make it again while it is shown) shows them at
    /// once rather than a spinner until its next read.
    var turnsRead: [String: HerdrRead] = [:]

    init(connection: Connection) { self.connection = connection }

    /// Reads the list again; what was known stays when it cannot be read.
    func load() async {
        do {
            let read = try await connection.herdrSessions()
            // A computer that did not answer this time keeps the sessions
            // last known for it, so a session open on screen does not
            // vanish for one slow answer.
            if let previous = list, !read.failedComputerNames.isEmpty {
                let carried = previous.sessions.filter { read.failedComputerNames.contains($0.computer) }
                list = HerdrList(
                    computerNames: read.computerNames, failedComputerNames: read.failedComputerNames,
                    sessions: read.sessions.filter { !read.failedComputerNames.contains($0.computer) } + carried,
                    shownQuestionCount: read.shownQuestionCount)
            } else {
                list = read
            }
            loadFailureText = nil
        } catch is CancellationError {
        } catch {
            if (error as? URLError)?.code != .cancelled { loadFailureText = error.localizedDescription }
        }
    }

    func session(id: String) -> HerdrSession? {
        list?.sessions.first { $0.id == id }
    }

    /// Puts a session as the server just answered it in the list, so a
    /// change shows before the list is read again.
    func upsert(_ session: HerdrSession) {
        guard let current = list else { return }
        var sessions = current.sessions
        if let index = sessions.firstIndex(where: { $0.id == session.id }) {
            sessions[index] = session
        } else {
            sessions.append(session)
        }
        list = HerdrList(
            computerNames: current.computerNames, failedComputerNames: current.failedComputerNames, sessions: sessions,
            shownQuestionCount: current.shownQuestionCount)
    }

    func remove(id: String) {
        guard let current = list else { return }
        list = HerdrList(
            computerNames: current.computerNames, failedComputerNames: current.failedComputerNames,
            sessions: current.sessions.filter { $0.id != id }, shownQuestionCount: current.shownQuestionCount)
    }

    /// Every workspace, by computer in name order, so each stays where the
    /// person last saw it, then by workspace number.
    var workspaces: [CodingWorkspace] {
        guard let list else { return [] }
        var result: [CodingWorkspace] = []
        var computers = list.computerNames
        for session in list.sessions where !computers.contains(session.computer) {
            computers.append(session.computer)
        }
        computers.sort { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
        for computer in computers {
            let onComputer = list.sessions.filter { $0.computer == computer }
            var seen: [String] = []
            for session in onComputer where !seen.contains(session.workspaceId) {
                seen.append(session.workspaceId)
            }
            let grouped = seen.map { workspaceId in
                let sessions = onComputer.filter { $0.workspaceId == workspaceId }.sorted { $0.tabNumber < $1.tabNumber }
                return CodingWorkspace(
                    id: "\(computer)/\(workspaceId)", computer: computer,
                    // A computer program too old to say where a pane is gives
                    // no workspace: its sessions are listed under no heading.
                    title: workspaceId.isEmpty ? "" : sessions.first?.workspaceTitle ?? computer, sessions: sessions)
            }
            result += grouped.sorted { ($0.sessions.first?.workspaceNumber ?? 0) < ($1.sessions.first?.workspaceNumber ?? 0) }
        }
        return result
    }

    /// The workspaces of each computer, computers in name order.
    var computers: [CodingComputer] {
        var result: [CodingComputer] = []
        for workspace in workspaces {
            if let last = result.last, last.name == workspace.computer {
                result[result.count - 1].workspaces.append(workspace)
            } else {
                result.append(CodingComputer(name: workspace.computer, workspaces: [workspace]))
            }
        }
        return result
    }
}

/// CodingComputer is one computer's workspaces, and what its sessions are
/// doing, for its heading in the list.
struct CodingComputer: Identifiable {
    let name: String
    var workspaces: [CodingWorkspace]

    var id: String { name }
    var sessions: [HerdrSession] { workspaces.flatMap(\.sessions) }
    var askingCount: Int { sessions.filter(\.isAsking).count }
    var workingCount: Int { sessions.filter(\.isWorking).count }
}

private struct CodingActionsMenuOptions: Equatable {
    let hasTeam: Bool
    let canAssign: Bool
    let hasProjects: Bool
    let computerNames: [String]
}

private struct CodingActionsMenuButton: View {
    let options: CodingActionsMenuOptions
    let onAssign: () -> Void
    let onNewProject: () -> Void
    let onOrder: () -> Void
    let onHooks: () -> Void
    let onPreview: () -> Void
    let onReadSessions: (String, String, String) -> Void

    var body: some View {
        Menu {
            if options.hasTeam {
                if options.canAssign {
                    Button("Assign work", systemImage: "person.crop.circle.badge.plus", action: onAssign)
                }
                Button("New project", systemImage: "folder.badge.plus", action: onNewProject)
                if options.hasProjects {
                    Button("Edit projects", systemImage: "arrow.up.arrow.down", action: onOrder)
                }
                Divider()
            }
            Button("Set up hooks", systemImage: "link", action: onHooks)
            Button("What a session sees", systemImage: "text.viewfinder", action: onPreview)
            Menu {
                ForEach(options.computerNames, id: \.self) { computer in
                    Menu {
                        Button { onReadSessions(computer, "claude-code", "Claude Code") } label: { Text(verbatim: "Claude Code") }
                        Button { onReadSessions(computer, "codex", "Codex") } label: { Text(verbatim: "Codex") }
                        Button { onReadSessions(computer, "antigravity", "Antigravity") } label: { Text(verbatim: "Antigravity") }
                        Button { onReadSessions(computer, "grok", "Grok") } label: { Text(verbatim: "Grok") }
                    } label: {
                        Text(verbatim: computer)
                    }
                }
            } label: {
                Label("Read new sessions", systemImage: "arrow.triangle.2.circlepath")
            }
            .disabled(options.computerNames.isEmpty)
        } label: {
            Label("Coding actions", systemImage: "ellipsis.circle")
        }
    }
}

private struct CodingActionsMenuObserver: View {
    let model: CodingModel
    let teamModel: CodingTeamModel
    let onOptions: (CodingActionsMenuOptions) -> Void
    let onWaitingCount: (Int) -> Void
    let onDemoComputers: () -> Void
    let onDemoTeam: () -> Void

    private var options: CodingActionsMenuOptions {
        let team = teamModel.team
        return CodingActionsMenuOptions(
            hasTeam: team != nil, canAssign: team?.sessions.isEmpty == false,
            hasProjects: team?.projects.isEmpty == false, computerNames: model.list?.computerNames ?? [])
    }

    var body: some View {
        Color.clear
            .onChange(of: options, initial: true) { _, options in onOptions(options) }
            .onChange(of: model.list?.waitingCount) { _, waitingCount in
                if let waitingCount { onWaitingCount(waitingCount) }
            }
            .onChange(of: teamModel.team?.waitingCount) { _, waitingCount in
                if let waitingCount { onWaitingCount(waitingCount) }
            }
            #if DEBUG
                .task(id: model.list?.computerNames.count ?? 0) { onDemoComputers() }
                .task(id: teamModel.team == nil) { onDemoTeam() }
            #endif
    }
}

/// CodingScreen is the Coding section: the person's projects with what waits
/// on them. Every session is a page under the projects.
struct CodingScreen: View {
    let connection: Connection
    @Environment(AppModel.self) private var app
    @Environment(\.scenePhase) private var scenePhase
    @State private var model: CodingModel
    @State private var teamModel: CodingTeamModel
    @State private var path = NavigationPath()
    // Removing a parent recreates the visible page. Show Coding underneath until the person goes back.
    @State private var skippedParent: CodingTeamRoute?
    @State private var sheet: CodingTeamSheet?
    @State private var isOpening = false
    @State private var tool: CodingTool?
    @State private var doneText: String?
    @State private var problemText: String?
    @State private var codingMenuOptions = CodingActionsMenuOptions(
        hasTeam: false, canAssign: false, hasProjects: false, computerNames: [])
    #if DEBUG
        @State private var hasOpenedProjectReturnDemo = false
    #endif

    init(connection: Connection) {
        self.connection = connection
        _model = State(initialValue: CodingModel(connection: connection))
        _teamModel = State(initialValue: CodingTeamModel(connection: connection))
    }

    private var projects: some View {
        CodingTeamList(model: teamModel, onOpenForecast: { path.append(CodingTeamRoute.forecast($0)) }, onOpenProject: { path.append(CodingTeamRoute.project($0)) },
            onOpenSession: { path.append(CodingTarget(computer: $0.computerName, paneId: $0.paneId)) },
            sheet: $sheet, doneText: $doneText, problemText: $problemText)
            .navigationTitle("Coding")
            .toolbar {
                MoreBackButton()
                ToolbarItem(placement: .topBarTrailing) {
                    codingMenu
                }
                if !codingMenuOptions.computerNames.isEmpty {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button {
                            isOpening = true
                        } label: {
                            Label("Open a session", systemImage: "plus")
                        }
                    }
                }
            }
    }

    var body: some View {
        NavigationStack(path: $path) {
            projects
                // Match the list revealed by the swipe, even if Waiting was opened after scrolling.
                .id(skippedParent)
                .navigationDestination(for: CodingTarget.self) { target in
                    CodingSessionView(model: model, initialId: target.id, doneText: $doneText, problemText: $problemText) {
                        var fromWaiting = NavigationPath([CodingTeamRoute.waiting])
                        fromWaiting.append(target)
                        if path == fromWaiting { skippedParent = .waiting }
                    }
                }
                .navigationDestination(for: CodingTeamRoute.self) { route in
                    if route == skippedParent {
                        projects
                            .navigationBarTitleDisplayMode(.large)
                            .navigationBarBackButtonHidden()
                    } else {
                        CodingTeamDestination(route: route, path: $path, skippedParent: $skippedParent, model: teamModel,
                            sheet: $sheet, doneText: $doneText, problemText: $problemText)
                    }
                }
                .onChange(of: path) {
                    guard let skippedParent, path.count < 2 else { return }
                    var transaction = Transaction()
                    transaction.disablesAnimations = true
                    withTransaction(transaction) {
                        if path == NavigationPath([skippedParent]) { path = NavigationPath() }
                        self.skippedParent = nil
                    }
                }
                .navigationDestination(for: CodingSessionsRoute.self) { _ in
                    sessionList
                        .navigationTitle("All sessions")
                }
                // Read while this list is what is on screen, and not while a
                // screen is open over it, which reads what it shows itself.
                .task(id: "\(path.isEmpty)-\(scenePhase == .active)") {
                    guard path.isEmpty, scenePhase == .active else { return }
                    while !Task.isCancelled {
                        await teamModel.load()
                        for teamProject in teamModel.team?.projects ?? [] {
                            guard !Task.isCancelled, scenePhase == .active, path.isEmpty else { return }
                            await teamModel.readAheadProject(id: teamProject.id)
                        }
                        #if DEBUG
                            if DemoServer.isRequested, DemoServer.screen == "coding-project-cached",
                               teamModel.projectReads["garden"] != nil {
                                path.append(CodingTeamRoute.project("garden"))
                                return
                            }
                        #endif
                        if model.list?.computerNames.isEmpty != false { await model.load() }
                        if model.list?.computerNames.isEmpty == false { app.noteCodingComputers() }
                        #if DEBUG
                            let isFastDemoRead = DemoServer.isRequested && ProcessInfo.processInfo.arguments.contains("-TeaNodeFastHerdrRead")
                            let readDelay: Duration = isFastDemoRead ? .milliseconds(600) : .seconds(5)
                        #else
                            let readDelay: Duration = .seconds(5)
                        #endif
                        do { try await Task.sleep(for: readDelay) } catch { return }
                    }
                }
                // A pressed notification of a session's question opens it here, on
                // the question, over whatever was open.
                .onChange(of: app.openedCodingTarget, initial: true) { _, target in
                    guard let target else { return }
                    app.openedCodingTarget = nil
                    skippedParent = nil
                    path = NavigationPath([target])
                }
                // A status card of the feed, or a pressed notification of a
                // project's question, opens the project here.
                .onChange(of: app.openedCodingProject, initial: true) { _, opened in
                    guard let opened else { return }
                    app.openedCodingProject = nil
                    skippedParent = nil
                    path = NavigationPath([CodingTeamRoute.project(opened.projectId)])
                    if !opened.questionId.isEmpty { path.append(CodingTeamRoute.questions(.notification(opened.projectId), firstId: opened.questionId)) }
                }
                .sheet(item: $sheet) { sheet in
                    CodingTeamSheetView(sheet: sheet, model: teamModel, doneText: $doneText) { session in
                        model.upsert(session)
                        path.append(CodingTarget(computer: session.computer, paneId: session.paneId))
                    }
                    #if DEBUG && targetEnvironment(simulator)
                        .onAppear { DemoScreenshot.sheetAppeared() }
                    #endif
                }
                .sheet(isPresented: $isOpening) {
                    CodingOpenSheet(computerNames: model.list?.computerNames ?? [], connection: model.connection) { session in
                        model.upsert(session)
                        path.append(CodingTarget(computer: session.computer, paneId: session.paneId))
                    }
                }
                .sheet(item: $tool) { tool in
                    let computerNames = model.list?.computerNames ?? []
                    switch tool {
                    case .hooks: CodingHooksSheet(computerNames: computerNames, connection: connection)
                    case .preview: CodingPreviewSheet(computerNames: computerNames, connection: connection)
                    }
                }
                #if DEBUG
                    // A screenshot of a session with its transcript, asking
                    // (`-TeaNodeScreen coding-session`) or working
                    // (`-TeaNodeScreen coding-session-working`), its agents, or its files.
                    .task {
                        guard DemoServer.isRequested, path.isEmpty else { return }
                        if DemoServer.screen == "coding-last-question", ProcessInfo.processInfo.arguments.contains("-TeaNodeQuestionNotification"),
                            !hasOpenedProjectReturnDemo
                        {
                            hasOpenedProjectReturnDemo = true
                            app.openedCodingProject = CodingProjectPlace(projectId: "garden", questionId: "question-1")
                        }
                        if DemoServer.screen == "coding-project-return" || DemoServer.screen == "coding-waiting" {
                            guard !hasOpenedProjectReturnDemo else { return }
                            hasOpenedProjectReturnDemo = true
                        }
                        if DemoServer.screen == "coding-all-sessions" { path.append(CodingSessionsRoute.all) }
                        if let route = CodingTeamRoute.demo(DemoServer.screen) { path.append(route) }
                        if DemoServer.screen == "coding-session" {
                            path.append(CodingTarget(computer: "laptop", paneId: "p2"))
                        } else if ["coding-session-working", "coding-session-agents", "coding-session-files", "coding-session-keys", "coding-session-paste-switch"].contains(DemoServer.screen ?? "") {
                            if DemoServer.screen == "coding-session-paste-switch" {
                                UIPasteboard.general.image = UIGraphicsImageRenderer(size: CGSize(width: 8, height: 8)).image { context in
                                    UIColor.green.setFill()
                                    context.cgContext.fill(CGRect(x: 0, y: 0, width: 8, height: 8))
                                }
                            }
                            path.append(CodingTarget(computer: "laptop", paneId: "p1"))
                        } else if DemoServer.screen == "coding-session-suggested" {
                            path.append(CodingTarget(computer: "desk", paneId: "p4"))
                        }
                    }
                    // A screenshot of the reporting hooks, once the computers
                    // are known (`-TeaNodeScreen coding-hooks`).
                #endif
        }
        .background {
            CodingActionsMenuObserver(
                model: model, teamModel: teamModel,
                onOptions: { options in
                    if codingMenuOptions != options { codingMenuOptions = options }
                },
                onWaitingCount: { app.noteCodingAsking($0) },
                onDemoComputers: {
                    #if DEBUG
                        if DemoServer.isRequested, DemoServer.screen == "coding-hooks", tool == nil,
                            !codingMenuOptions.computerNames.isEmpty {
                            tool = .hooks
                        }
                    #endif
                },
                onDemoTeam: {
                    #if DEBUG
                        if DemoServer.isRequested, let team = teamModel.team, sheet == nil {
                            sheet = .demo(DemoServer.screen, team: team)
                        }
                    #endif
                }
            )
        }
        .toast(done: $doneText, problem: $problemText)
    }

    /// Every coding session, by computer and workspace.
    private var sessionList: some View {
        List {
            if let list = model.list {
                // A section for each computer, and in it each workspace's
                // name above its tabs, laid out as the knowledge list is:
                // no chevrons, no lines, rows close together.
                ForEach(model.computers) { computer in
                    Section {
                        ForEach(computer.workspaces) { workspace in
                            if !workspace.title.isEmpty {
                                CodingWorkspaceHeader(workspace: workspace)
                                    .listRowInsets(EdgeInsets(top: 12, leading: 16, bottom: 0, trailing: 16))
                                    .listRowSeparator(.hidden)
                            }
                            ForEach(workspace.sessions) { session in
                                NavigationLink(value: CodingTarget(computer: session.computer, paneId: session.paneId)) {
                                    CodingSessionRow(session: session)
                                }
                                .knowledgeListRow()
                            }
                        }
                    } header: {
                        CodingComputerHeader(computer: computer)
                    }
                    .listSectionSeparator(.hidden)
                }
                if !list.failedComputerNames.isEmpty {
                    let names = list.failedComputerNames.joined(separator: ", ")
                    Section {
                        Label(String(localized: "\(names) did not answer, so their sessions are not listed."), systemImage: "wifi.exclamationmark")
                            .foregroundStyle(.secondary)
                    }
                }
            }
        }
        .listStyle(.plain)
        .listSectionSpacing(.compact)
        // A workspace's name is one short line, not a 44 point row.
        .environment(\.defaultMinListRowHeight, 24)
        .refreshable { await model.load() }
        .task {
            while !Task.isCancelled {
                await model.load()
                do { try await Task.sleep(for: .seconds(10)) } catch { return }
            }
        }
        .overlay {
            if let list = model.list {
                // Coding stays in the menu while the computers are away;
                // this is where that is said.
                if list.computerNames.isEmpty {
                    ContentUnavailableView(
                        "No computer is connected", systemImage: "desktopcomputer",
                        description: Text("Your coding sessions show here again once TeaNode on your computer is back online."))
                } else if list.sessions.isEmpty {
                    ContentUnavailableView(
                        "No coding sessions", systemImage: "chevron.left.forwardslash.chevron.right",
                        description: Text("Open one with the plus button, or start a coding agent in herdr on your computer."))
                }
            } else if let failure = model.loadFailureText {
                ContentUnavailableView("The coding sessions could not be read", systemImage: "wifi.exclamationmark", description: Text(failure))
            } else {
                ProgressView()
            }
        }
    }
}

extension CodingScreen {
    /// What the list does besides opening a session: set up the hooks, see
    /// what a session is shown, and read new sessions now.
    fileprivate var codingMenu: some View {
        return CodingActionsMenuButton(
            options: codingMenuOptions,
            onAssign: { sheet = .assign(CodingAssignStart()) },
            onNewProject: { sheet = .project(nil) },
            onOrder: { sheet = .order },
            onHooks: { tool = .hooks },
            onPreview: { tool = .preview },
            onReadSessions: { computer, assistant, assistantName in
                Task { await readNewSessions(computer: computer, assistant: assistant, assistantName: assistantName) }
            }
        )
    }

    fileprivate func readNewSessions(computer: String, assistant: String, assistantName: String) async {
        do {
            let isAsked = try await connection.captureCodingSession(computerName: computer, assistant: assistant)
            if isAsked {
                doneText = String(localized: "Reading new \(assistantName) sessions on \(computer)")
            } else {
                problemText = String(localized: "No source reads \(assistantName) sessions on \(computer).")
            }
        } catch {
            problemText = app.describe(error)
        }
    }
}

enum CodingSessionsRoute: Hashable { case all }

struct CodingMoreKeysSheet: View {
    let onPress: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var isControl = false
    @State private var isAlt = false
    @State private var isShift = false
    @State private var selectedKey = "character"
    @State private var character = ""

    private var keyName: String {
        let base = selectedKey == "character" ? character.lowercased() : selectedKey
        return (isControl ? "ctrl+" : "") + (isAlt ? "alt+" : "") + (isShift ? "shift+" : "") + base
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Toggle("Ctrl", isOn: $isControl)
                    Toggle("Alt", isOn: $isAlt)
                    Toggle("Shift", isOn: $isShift)
                }
                Section {
                    Picker("Key", selection: $selectedKey) {
                        Text("Character").tag("character")
                        Text("Space").tag("space")
                        ForEach(1...12, id: \.self) { number in
                            Text("F\(number)").tag("f\(number)")
                        }
                    }
                    if selectedKey == "character" {
                        TextField("One character", text: $character)
                            .onChange(of: character) { _, text in character = String(text.prefix(1)) }
                    }
                }
                Section {
                    Button("Press key") {
                        onPress(keyName)
                        dismiss()
                    }
                    .disabled(selectedKey == "character" && character.isEmpty)
                }
            }
            .navigationTitle("More keys")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .topBarTrailing) { Button("Done") { dismiss() } } }
        }
    }
}

/// CodingComputerHeader heads a computer's section, as the lists head
/// their periods: its name, and how many of its sessions ask and work.
struct CodingComputerHeader: View {
    let computer: CodingComputer
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        // The symbol close to the name, as the knowledge rows have theirs;
        // a Label sets it in a column of its own, far from the words.
        Group {
            if dynamicTypeSize.isAccessibilitySize {
                VStack(alignment: .leading, spacing: 4) {
                    name
                    Text(countsText).font(.subheadline).foregroundStyle(.secondary)
                }
            } else {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    name
                    Spacer(minLength: 8)
                    Text(countsText).font(.subheadline).foregroundStyle(.secondary)
                }
            }
        }
        .textCase(nil)
        .accessibilityElement(children: .combine)
    }

    private var name: some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            Image(systemName: "desktopcomputer")
                .foregroundStyle(.secondary)
            Text(verbatim: computer.name)
                .font(.title3.weight(.semibold))
                .foregroundStyle(Color(.label))
        }
    }

    private var countsText: String {
        var parts: [String] = []
        if computer.askingCount > 0 { parts.append(String(localized: "\(computer.askingCount) asking")) }
        if computer.workingCount > 0 { parts.append(String(localized: "\(computer.workingCount) working")) }
        return parts.joined(separator: " · ")
    }
}

/// CodingWorkspaceHeader names a workspace above its tabs, as the shared
/// knowledge list names each owner above their pages.
struct CodingWorkspaceHeader: View {
    let workspace: CodingWorkspace

    var body: some View {
        HStack(spacing: 4) {
            Image(systemName: "folder")
            Text(verbatim: workspace.title)
        }
        .font(.subheadline.weight(.semibold))
        .foregroundStyle(.secondary)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }
}

/// CodingSessionRow is one coding session in the list: its title, its tab
/// and agent, and what it is doing when that is working or asking.
struct CodingSessionRow: View {
    let session: HerdrSession

    var body: some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: session.rowTitle)
                    .font(.headline)
                    .lineLimit(1)
                if !session.rowDetail.isEmpty {
                    Text(verbatim: session.rowDetail)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            Spacer(minLength: 8)
            CodingStateLabel(session: session)
        }
        .accessibilityElement(children: .combine)
    }
}

/// CodingStateLabel is a session's state as a small capsule tag, as the
/// dashboard's list shows it: idle on a quiet ground, working in the
/// accent, asking in orange with a question mark, so color is never the only
/// thing that says it.
struct CodingStateLabel: View {
    private let isAsking: Bool
    private let isWorking: Bool

    init(session: HerdrSession) {
        isAsking = session.isAsking
        isWorking = session.isWorking
    }

    init(session: CodingTeamSession) {
        isAsking = session.herdrSessionState == "asking"
        isWorking = session.herdrSessionState == "working"
    }

    var body: some View {
        if isAsking {
            tag(color: .orange) {
                Label("Asking", systemImage: "questionmark").labelStyle(.tag)
            }
        } else if isWorking {
            tag(color: .accentColor) { Text("Working") }
        } else {
            Text("Idle")
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .overlay(Capsule().strokeBorder(Color(.separator)))
                .fixedSize()
        }
    }

    private func tag(color: Color, @ViewBuilder words: () -> some View) -> some View {
        words()
            .font(.caption.weight(.semibold))
            .foregroundStyle(color)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(color.opacity(0.15), in: .capsule)
            .fixedSize()
    }
}

/// CodingPart is what a session shows: its transcript, agents, files or screen.
enum CodingPart: String, CaseIterable, Identifiable {
    case turns, agents, files, screen

    var id: String { rawValue }

    /// The agents a session started have a key of their own: "Agents" alone
    /// is the person's assistants elsewhere, which Chinese words otherwise.
    var title: String {
        switch self {
        case .turns: String(localized: "Turns")
        case .agents: String(localized: "coding-part-agents", defaultValue: "Agents")
        case .files: String(localized: "Files")
        case .screen: String(localized: "Screen")
        }
    }

    var systemImage: String {
        switch self {
        case .turns: "text.bubble"
        case .agents: "point.3.connected.trianglepath.dotted"
        case .files: "folder"
        case .screen: "terminal"
        }
    }
}

/// A live page and the earlier turns the person asked to keep on screen.
private struct CodingTurnHistory {
    struct Row: Identifiable {
        let id: String
        let turn: HerdrTurn
    }

    private var earlierTurns: [HerdrTurn] = []
    private var latestTurns: [HerdrTurn] = []
    private var unseenPage: HerdrRead?
    private(set) var nextOffset = 0
    private(set) var isTruncated = false

    var turns: [HerdrTurn] { earlierTurns + latestTurns }
    var beforeTurnId: String? { turns.lazy.compactMap(\.turnId).first { !$0.isEmpty } }
    var canReadEarlier: Bool { isTruncated && (beforeTurnId != nil || nextOffset > 0) }
    var hasUnseenPage: Bool { unseenPage != nil }

    var rows: [Row] {
        turns.enumerated().map { index, turn in
            let turnId = turn.turnId ?? ""
            return Row(id: turnId.isEmpty ? "page-row-\(index - earlierTurns.count)" : turnId, turn: turn)
        }
    }

    var files: [HerdrTurnFile] {
        var seen: Set<String> = []
        return turns.reversed().flatMap(\.files).filter { file in
            let fileKey = file.filePath.isEmpty ? file.herdrFileReference : file.filePath
            return seen.insert(fileKey).inserted
        }
    }

    mutating func receiveLatest(_ page: HerdrRead, isReadingEarlier: Bool = false) {
        var detailedTurns: [String: HerdrTurn] = [:]
        for turn in latestTurns where turn.isToolDetailLoaded {
            if let turnId = turn.turnId, !turnId.isEmpty { detailedTurns[turnId] = turn }
        }
        if earlierTurns.isEmpty, !isReadingEarlier || latestTurns.isEmpty {
            isTruncated = page.isTruncated
            nextOffset = page.nextOffset ?? 0
        } else if let firstTurnId = page.turns.first?.turnId, !firstTurnId.isEmpty,
            let overlapStart = turns.firstIndex(where: { $0.turnId == firstTurnId })
        {
            // A moving newest page can push turns above it. Keep them with
            // the earlier pages so new activity never makes a gap.
            earlierTurns = Array(turns[..<overlapStart])
            if !page.isTruncated {
                isTruncated = false
                nextOffset = 0
            }
        } else {
            // A page arriving out of reach of the current turns starts its
            // own history. Keep the anchor until the person opens that page.
            unseenPage = page
            return
        }
        unseenPage = nil
        latestTurns = page.turns.map { turn in
            turn.isToolDetailLoaded ? turn : detailedTurns[turn.turnId ?? ""] ?? turn
        }
    }

    mutating func showUnseenPage() {
        guard let unseenPage else { return }
        earlierTurns = []
        receiveLatest(unseenPage)
    }

    mutating func receiveEarlier(_ page: HerdrRead) {
        let existingIds = Set(turns.compactMap(\.turnId).filter { !$0.isEmpty })
        earlierTurns = page.turns.filter { !existingIds.contains($0.turnId ?? "") } + earlierTurns
        isTruncated = page.isTruncated
        nextOffset = page.nextOffset ?? 0
    }

    mutating func updateDetails(_ turn: HerdrTurn) {
        guard let turnId = turn.turnId, !turnId.isEmpty else { return }
        if let index = earlierTurns.firstIndex(where: { $0.turnId == turnId }) {
            earlierTurns[index] = turn
        } else if let index = latestTurns.firstIndex(where: { $0.turnId == turnId }) {
            latestTurns[index] = turn
        }
    }
}

private struct CodingSessionMenuOptions: Equatable {
    let sessionId: String
    let canOpenTab: Bool
    let isShowingToolCalls: Bool
    let isWatched: Bool
    let canCloseTab: Bool
}

private struct CodingPartMenuButton: View, Equatable {
    let part: CodingPart
    let onSelect: (CodingPart) -> Void

    nonisolated static func == (left: CodingPartMenuButton, right: CodingPartMenuButton) -> Bool {
        left.part == right.part
    }

    var body: some View {
        Menu {
            Picker("View", selection: Binding(get: { part }, set: onSelect)) {
                ForEach(CodingPart.allCases) { option in
                    Label(option.title, systemImage: option.systemImage).tag(option)
                }
            }
            .pickerStyle(.inline)
        } label: {
            // The circle stays 44 points, so the symbol stops growing at the
            // largest sizes rather than spilling out of it.
            Image(systemName: part.systemImage)
                .font(.body.weight(.medium))
                .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                .frame(width: 44, height: 44)
                .glassEffect(.regular.interactive(), in: .circle)
                .contentShape(.circle)
        }
        .menuIndicator(.hidden)
        .accessibilityLabel(Text("Choose what to show"))
        .accessibilityValue(Text(verbatim: part.title))
        .padding(.trailing)
        .padding(.top, 4)
    }
}

private struct CodingSessionMenuButton: View {
    let options: CodingSessionMenuOptions
    let closeMessage: String
    let onOpenTab: (String) -> Void
    let onToggleToolCalls: () -> Void
    let onShow: () -> Void
    let onWatch: () -> Void
    let onClose: (String) -> Void
    @State private var closeRequest: (sessionId: String, message: String)?
    @State private var isConfirmingClose = false

    var body: some View {
        Menu {
            Menu {
                ForEach(CodingTeam.agentKinds, id: \.self) { kind in
                    Button { onOpenTab(kind) } label: { Text(verbatim: CodingTeam.agentName(kind)) }
                }
            } label: {
                Label("New tab", systemImage: "plus")
            }
            // A computer program too old to say where the pane is cannot
            // open beside it.
            .disabled(!options.canOpenTab)
            Button(options.isShowingToolCalls ? LocalizedStringKey("Hide tool calls") : "Show tool calls",
                   systemImage: options.isShowingToolCalls ? "eye.slash" : "eye", action: onToggleToolCalls)
            Button(action: onShow) {
                Label("Show on computer", systemImage: "display")
            }
            if options.isWatched {
                Button {} label: {
                    Label("Telling you when it finishes", systemImage: "bell.fill")
                }
                .disabled(true)
            } else {
                Button(action: onWatch) {
                    Label("Tell me when it finishes", systemImage: "bell")
                }
            }
            Button(role: .destructive) {
                closeRequest = (options.sessionId, closeMessage)
                isConfirmingClose = true
            } label: {
                Label("Close tab", systemImage: "xmark.circle")
            }
            .tint(.red)
            .disabled(!options.canCloseTab)
        } label: {
            Label("Actions", systemImage: "ellipsis.circle")
        }
        // On the menu, not on its item, which goes when the menu closes.
        .confirmationDialog("Close this coding session?", isPresented: $isConfirmingClose, titleVisibility: .visible) {
            Button("Close tab", role: .destructive) {
                if let closeRequest { onClose(closeRequest.sessionId) }
            }
        } message: {
            Text(closeRequest?.message ?? "")
        }
    }
}

private struct CodingSessionToolbarSnapshot: Equatable {
    let options: CodingSessionMenuOptions
    let title: String
    let subtitle: String
    let closeMessage: String

    init(session: HerdrSession, isShowingToolCalls: Bool, isOpeningTab: Bool) {
        options = CodingSessionMenuOptions(
            sessionId: session.id, canOpenTab: !isOpeningTab && !session.workspaceId.isEmpty,
            isShowingToolCalls: isShowingToolCalls, isWatched: session.isWatched, canCloseTab: !session.isWorking)
        title = session.workspaceTitle
        subtitle = session.computer
        closeMessage = String(localized: "This ends \(session.codingAgentName) in \(session.tabTitle) on \(session.computer) and closes its pane. What was said stays in its history.")
    }
}

/// CodingSessionView owns the toolbar apart from the live session read below it.
struct CodingSessionView: View {
    let model: CodingModel
    let initialId: String
    let onAnswered: () -> Void
    @Binding var doneText: String?
    @Binding var problemText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @AppStorage("showCodingToolCalls") private var isShowingToolCalls = true
    @State private var selectedId: String
    @State private var isOpeningTab = false
    @State private var isClosed = false
    @State private var toolbarSnapshot: CodingSessionToolbarSnapshot?

    init(model: CodingModel, initialId: String, doneText: Binding<String?>, problemText: Binding<String?>, onAnswered: @escaping () -> Void) {
        self.onAnswered = onAnswered
        self.model = model
        self.initialId = initialId
        _doneText = doneText
        _problemText = problemText
        _selectedId = State(initialValue: initialId)
        if let session = model.session(id: initialId) {
            let isShowing = UserDefaults.standard.object(forKey: "showCodingToolCalls") as? Bool ?? true
            _toolbarSnapshot = State(initialValue: CodingSessionToolbarSnapshot(
                session: session, isShowingToolCalls: isShowing, isOpeningTab: false))
        }
    }

    var body: some View {
        CodingSessionContentView(
            model: model, selectedId: $selectedId, isShowingToolCalls: $isShowingToolCalls,
            isOpeningTab: $isOpeningTab, isClosed: $isClosed,
            doneText: $doneText, problemText: $problemText,
            onAnswered: onAnswered,
            onToolbarSnapshot: { snapshot in
                if toolbarSnapshot != snapshot { toolbarSnapshot = snapshot }
            }
        )
        .navigationTitle(toolbarSnapshot?.title ?? "")
        .navigationSubtitle(toolbarSnapshot?.subtitle ?? "")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let snapshot = toolbarSnapshot {
                ToolbarItem(placement: .topBarTrailing) {
                    actionsMenu(snapshot)
                }
            }
        }
    }

    private func actionsMenu(_ snapshot: CodingSessionToolbarSnapshot) -> some View {
        let options = snapshot.options
        return CodingSessionMenuButton(
            options: options, closeMessage: snapshot.closeMessage,
            onOpenTab: { kind in
                guard let session = model.session(id: options.sessionId) else { return }
                Task { await openTab(beside: session, codingAgentKind: kind) }
            },
            onToggleToolCalls: { isShowingToolCalls.toggle() },
            onShow: {
                guard let session = model.session(id: options.sessionId) else { return }
                Task { await show(session) }
            },
            onWatch: {
                guard let session = model.session(id: options.sessionId) else { return }
                Task { await watch(session) }
            },
            onClose: { sessionId in
                guard let session = model.session(id: sessionId) else { return }
                Task { await close(session) }
            }
        )
    }

    private func show(_ session: HerdrSession) async {
        do {
            model.upsert(try await model.connection.focusHerdrSession(computer: session.computer, paneId: session.paneId))
            doneText = String(localized: "Shown on \(session.computer)")
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }

    private func watch(_ session: HerdrSession) async {
        do {
            model.upsert(try await model.connection.watchHerdrSession(computer: session.computer, paneId: session.paneId))
            doneText = String(localized: "Your agent will tell you when \(session.tabTitle) finishes")
        } catch {
            problemText = app.describe(error)
        }
    }

    private func close(_ session: HerdrSession) async {
        do {
            _ = try await model.connection.closeHerdrSession(computer: session.computer, paneId: session.paneId)
            doneText = String(localized: "Closed \(session.tabTitle)")
            isClosed = true
            model.remove(id: session.id)
            dismiss()
        } catch {
            problemText = app.describe(error)
        }
    }

    private func openTab(beside session: HerdrSession, codingAgentKind: String) async {
        isOpeningTab = true
        defer { isOpeningTab = false }
        do {
            let opened = try await model.connection.openHerdrSession(
                computer: session.computer, paneId: session.paneId, codingAgentKind: codingAgentKind)
            model.upsert(opened)
            selectedId = opened.id
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }
}

/// CodingSessionContentView reads the session without redrawing its parent's toolbar.
private struct CodingSessionContentView: View {
    let model: CodingModel
    @Binding var selectedId: String
    @Binding var isShowingToolCalls: Bool
    @Binding var isOpeningTab: Bool
    @Binding var isClosed: Bool
    @Binding var doneText: String?
    @Binding var problemText: String?
    let onAnswered: () -> Void
    let onToolbarSnapshot: (CodingSessionToolbarSnapshot?) -> Void
    @Environment(AppModel.self) private var app
    @Environment(\.scenePhase) private var scenePhase
    @State private var part: CodingPart = {
        #if DEBUG
            if DemoServer.isRequested {
                switch DemoServer.screen {
                case "coding-session-agents": return .agents
                case "coding-session-files": return .files
                case "coding-session-keys": return .screen
                default: break
                }
            }
        #endif
        return .turns
    }()
    @State private var history = CodingTurnHistory()
    @State private var activeHistoryKey: String?
    @State private var historyGeneration = UUID()
    @State private var isLoadingEarlier = false
    @State private var screenText = ""
    /// The agents the session started, once read for the Agents part.
    @State private var agentsRead: HerdrSubagents?
    @State private var isRead = false
    // What has been typed into each session's box and not sent, by session,
    // kept while the person looks at the workspace's other tabs.
    @State private var drafts: [String: String] = [:]
    @State private var pendingFilesBySession: [String: [PendingFile]] = [:]
    @State private var isSending = false
    @State private var isInterrupting = false
    @State private var keyPressTask: Task<Void, Never>?
    @State private var isShowingMoreKeys = false
    @State private var idleControlCCount = 0
    @State private var sentCount = 0
    @State private var answeredCount = 0
    @State private var isAtEnd = true
    /// Whether the person opened a tool call, so reads bring each one's
    /// input and result; until then they are left out, being most of a
    /// read's size.
    @State private var isToolDetailWanted = false
    /// The words of the turn opened to select part of them, from its menu.
    @State private var selectingText: String?
    /// Keeps a failed read from repeating the same message every few seconds.
    @State private var failureText: String?
    @State private var scrollPosition = ScrollPosition(edge: .bottom)
    @State private var filesScrollPosition = ScrollPosition(edge: .top)

    private static let turnPageCount = 50

    private var connection: Connection { model.connection }
    private var session: HerdrSession? { model.session(id: selectedId) }
    private var herdrTurnFilter: String? {
        if part == .files { return "files" }
        return part == .turns && !isShowingToolCalls ? "conversation" : nil
    }

    private var historyKey: String { "\(selectedId)-\(session?.codingSessionId ?? "")-\(part.rawValue)-\(herdrTurnFilter ?? "")" }
    /// The computer of the session on screen, from its id, which stands
    /// whether or not the list has it. A pane's id has no slash; a
    /// computer's name might.
    private var selectedComputer: String { String(selectedId[..<(selectedId.lastIndex(of: "/") ?? selectedId.endIndex)]) }

    private var toolbarSnapshot: CodingSessionToolbarSnapshot? {
        guard let session else { return nil }
        return CodingSessionToolbarSnapshot(
            session: session, isShowingToolCalls: isShowingToolCalls, isOpeningTab: isOpeningTab)
    }

    var body: some View {
        Group {
            if isClosed {
                // Closed here and on its way out: nothing to say about it.
                Color.clear
            } else if let session {
                content(session)
            } else if let list = model.list, !list.failedComputerNames.contains(selectedComputer) {
                // The list was read and the session is not in it: closed on
                // the computer, or its agent ended. The back button leads on.
                ContentUnavailableView("This session is no longer open.", systemImage: "xmark.circle")
            } else {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .onChange(of: toolbarSnapshot, initial: true) { _, snapshot in onToolbarSnapshot(snapshot) }
        // Read while this is on screen and the app is in front: quickly
        // while the session works or asks, slowly while it is idle.
        .task(id: "\(historyKey)-\(isToolDetailWanted)-\(scenePhase == .active)") {
            guard scenePhase == .active else { return }
            resetHistoryIfNeeded()
            if !isRead, part == .turns, herdrTurnFilter == nil, let known = model.turnsRead[selectedId],
                known.herdrSession.codingSessionId == session?.codingSessionId
            {
                history.receiveLatest(known)
                isRead = true
            }
            while !Task.isCancelled {
                await refresh()
                #if DEBUG && targetEnvironment(simulator)
                    // Polling the same invented turns can invalidate every pair of frames.
                    if DemoScreenshot.launch != nil { return }
                #endif
                // The Agents part changes while the session works, and is
                // read every few seconds whatever the session says.
                let isBusy = part != .files && (session?.isWorking == true || session?.isAsking == true || part == .agents)
                #if DEBUG
                    let isFastDemoRead = DemoServer.isRequested && ProcessInfo.processInfo.arguments.contains("-TeaNodeFastHerdrRead")
                    let readDelay: Duration = isFastDemoRead ? .milliseconds(600) : .seconds(isBusy ? 3 : 15)
                #else
                    let readDelay: Duration = .seconds(isBusy ? 3 : 15)
                #endif
                do { try await Task.sleep(for: readDelay) } catch { return }
            }
        }
        .messagePresentations()
        .sheet(isPresented: $isShowingMoreKeys) {
            CodingMoreKeysSheet { keyName in
                if let session { pressKeys([keyName], in: session) }
            }
        }
        .sensoryFeedback(.success, trigger: sentCount + answeredCount)
    }

    // MARK: Layout

    @ViewBuilder
    private func content(_ session: HerdrSession) -> some View {
        // No strip of the workspace's tabs: the list a step back holds them,
        // and a new tab beside this one is in the actions menu.
        VStack(spacing: 0) {
            // One round button floating
            // over the top right of what is shown, rather than a row of its
            // own.
            Group {
                switch part {
                case .turns: transcript(session)
                case .agents: CodingAgentsList(session: session, read: agentsRead, isRead: isRead)
                case .files: sessionFiles(session)
                case .screen: screen(session)
                }
            }
            .overlay(alignment: .topTrailing) {
                partMenu
            }
        }
        // Nothing can be sent while the session asks, and its question takes
        // a typed answer of its own, so the box gives its room to it.
        .safeAreaInset(edge: .bottom) {
            if !session.isAsking {
                composer(session)
            }
        }
        // The box is the session's own bottom bar, so a tab bar there gives way to it.
        .tabBarHiddenWhenAtBottom()
    }

    /// The round glass button that chooses what the session shows.
    private var partMenu: some View {
        CodingPartMenuButton(part: part, onSelect: { part = $0 }).equatable()
    }

    private func transcript(_ session: HerdrSession) -> some View {
        ScrollViewReader { scroller in
            transcriptScroll(session, scroller: scroller)
        }
    }

    private func transcriptScroll(_ session: HerdrSession, scroller: ScrollViewProxy) -> some View {
        ScrollView {
            // Not lazy: a lazy stack places the turns it has not drawn by
            // estimated heights, so when the box below takes the keyboard or
            // grows a line, the view moved to keep the end in place could land
            // where nothing was drawn, blank until the next change redrew it.
            // A page is fifty turns, and earlier pages come only when asked.
            VStack(alignment: .leading, spacing: 12) {
                if history.canReadEarlier {
                    Button {
                        Task { await readEarlier(session, scroller: scroller) }
                    } label: {
                        if isLoadingEarlier { ProgressView() } else { Text("Show earlier turns") }
                    }
                    .disabled(isLoadingEarlier)
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                    .frame(maxWidth: .infinity)
                }
                ForEach(history.rows) { row in
                    CodingTurnView(turn: row.turn, onSelectText: { text in selectingText = text }) {
                        Task { await readToolDetails(row.turn, session: session) }
                    }
                }
                // As the agent chat's dots while it answers, for as long as
                // the session works.
                if session.isWorking, isRead {
                    TypingBubble(label: Text("Working"))
                }
                if history.turns.isEmpty, isRead {
                    Text("Nothing has been said in this session yet.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 24)
                }
                questionCard(session)
            }
            // Lines of a width that reads well on a wide screen, as the
            // chat's; the scroll view itself still runs from edge to edge.
            .readableWidth()
            .padding(.horizontal)
            .padding(.vertical, 12)
            // The whole width even before anything is read: a scroll view
            // is as wide as what it holds, and an empty one narrowed to a
            // column, with the button over it in the middle of the screen.
            .frame(maxWidth: .infinity)
        }
        .scrollPosition($scrollPosition)
        .onScrollGeometryChange(for: Bool.self) { geometry in
            geometry.contentSize.height - geometry.visibleRect.maxY < 120
        } action: { _, isNearEnd in
            isAtEnd = isNearEnd
        }
        // The bars take their space after a cached transcript has already opened at its end.
        .onScrollGeometryChange(for: EdgeInsets.self) { geometry in
            geometry.contentInsets
        } action: { _, _ in
            if isRead, scrollPosition.edge == .bottom { scrollPosition.scrollTo(edge: .bottom) }
        }
        .defaultScrollAnchor(.bottom)
        .scrollDismissesKeyboard(.immediately)
        // On the scroll view, not on a turn: a sheet on a row of a lazy
        // stack closes as soon as the row scrolls away.
        .sheet(item: Binding(get: { selectingText.map(SelectingText.init) }, set: { selectingText = $0?.text })) { selecting in
            SelectTextSheet(text: selecting.text)
        }
        .overlay {
            if !isRead {
                ProgressView()
            }
        }
        .overlay(alignment: .bottom) {
            if history.hasUnseenPage {
                newestPageButton("New messages", systemImage: "arrow.down") {
                    history.showUnseenPage()
                    scrollPosition.scrollTo(edge: .bottom)
                }
            }
        }
        .onChange(of: session.question) {
            if isAtEnd { scrollPosition.scrollTo(edge: .bottom) }
        }
        .onChange(of: session.isWorking) {
            if isAtEnd { scrollPosition.scrollTo(edge: .bottom) }
        }
        .onChange(of: isRead) { _, isRead in
            if isRead { scrollPosition.scrollTo(edge: .bottom) }
        }
        .onChange(of: sentCount) {
            withAnimation { scrollPosition.scrollTo(edge: .bottom) }
        }
    }

    private func sessionFiles(_ session: HerdrSession) -> some View {
        let files = history.files
        return ScrollView {
            LazyVStack(alignment: .leading, spacing: 8) {
                ForEach(files) { file in
                    CodingTurnFileRow(file: file, isShowingDates: true)
                }
                if files.isEmpty, isRead, !history.canReadEarlier, failureText == nil {
                    ContentUnavailableView("No files in this session", systemImage: "folder")
                }
                if history.canReadEarlier {
                    Button {
                        Task { await readEarlier(session) }
                    } label: {
                        if isLoadingEarlier { ProgressView() } else { Text("Show earlier files") }
                    }
                    .disabled(isLoadingEarlier)
                    .buttonStyle(.bordered)
                    .frame(maxWidth: .infinity)
                }
            }
            .readableWidth()
            .padding(.horizontal)
            .padding(.vertical, 12)
            .frame(maxWidth: .infinity)
        }
        // The part switch floats over the top right of the list.
        .contentMargins(.top, 56, for: .scrollContent)
        .scrollPosition($filesScrollPosition)
        .overlay { if !isRead { ProgressView() } }
        .overlay(alignment: .bottom) {
            if history.hasUnseenPage {
                newestPageButton("Show newest files", systemImage: "arrow.up") {
                    history.showUnseenPage()
                    filesScrollPosition.scrollTo(edge: .top)
                }
            }
        }
    }

    private func newestPageButton(_ title: LocalizedStringKey, systemImage: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label(title, systemImage: systemImage)
                .padding(.horizontal, 16)
                .frame(minHeight: 44)
        }
        .disabled(isLoadingEarlier)
        .background(Color(.systemBackground).opacity(0.85), in: .capsule)
        .glassEffect(.regular.interactive(), in: .capsule)
        .padding()
    }

    /// The screen as the program in the pane colored it, on a terminal's
    /// dark ground whatever the app's appearance, since its colors were
    /// chosen against one.
    private var coloredScreen: AttributedString {
        var screen = AttributedString()
        for run in terminalRuns(screenText) {
            var part = AttributedString(run.text)
            var foreground = run.foreground.map(Color.init(terminal:)) ?? .terminalText
            var background = run.background.map(Color.init(terminal:))
            if run.isInverse {
                (foreground, background) = (background ?? .terminalBackground, foreground)
            }
            part.foregroundColor = run.isDim ? foreground.opacity(0.6) : foreground
            if let background { part.backgroundColor = background }
            if run.isBold { part.inlinePresentationIntent = .stronglyEmphasized }
            if run.isItalic { part.inlinePresentationIntent = (part.inlinePresentationIntent ?? []).union(.emphasized) }
            if run.isUnderlined { part.underlineStyle = .single }
            screen += part
        }
        return screen
    }

    private func screen(_ session: HerdrSession) -> some View {
        VStack(spacing: 0) {
            ScrollView([.vertical, .horizontal]) {
                VStack(alignment: .leading, spacing: 12) {
                    Text(coloredScreen)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                        .fixedSize()
                        .padding(10)
                        .background(Color.terminalBackground, in: .rect(cornerRadius: 8))
                    questionCard(session)
                }
                .padding()
            }
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    screenKey("Esc", name: "esc", session: session)
                    screenKey("Tab", name: "tab", session: session)
                    screenKey("Shift+Tab", name: "shift+tab", session: session)
                    screenKey("↑", name: "up", session: session)
                    screenKey("↓", name: "down", session: session)
                    screenKey("←", name: "left", session: session)
                    screenKey("→", name: "right", session: session)
                    screenKey("Enter", name: "enter", session: session)
                    screenKey("Backspace", name: "backspace", session: session)
                    screenKey("Ctrl+C", name: "ctrl+c", session: session)
                    Button("More") { isShowingMoreKeys = true }
                        .buttonStyle(.bordered)
                }
                .padding(.horizontal)
                .padding(.vertical, 8)
            }
            if !session.isWorking, idleControlCCount == 1 {
                Text("Another Ctrl+C ends this coding agent.")
                    .font(.footnote)
                    .foregroundStyle(.orange)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal)
            }
        }
        .overlay {
            if !isRead {
                ProgressView()
            }
        }
    }

    private func screenKey(_ title: LocalizedStringKey, name: String, session: HerdrSession) -> some View {
        Button(title) { pressKeys([name], in: session) }
            .buttonStyle(.bordered)
            .accessibilityLabel(Text(title))
    }

    private func pressKeys(_ keyNames: [String], in session: HerdrSession) {
        let previous = keyPressTask
        keyPressTask = Task {
            await previous?.value
            do {
                let response = try await connection.pressHerdrKeys(computer: session.computer, paneId: session.paneId, keyNames: keyNames)
                model.upsert(response.herdrSession)
                if selectedId == session.id { screenText = response.screenText }
                if keyNames == ["ctrl+c"], !session.isWorking { idleControlCCount += 1 }
                else { idleControlCCount = 0 }
            } catch {
                problemText = app.describe(error)
            }
        }
    }

    @ViewBuilder
    private func questionCard(_ session: HerdrSession) -> some View {
        if session.isAsking, let question = session.codingQuestion {
            let key = CodingQuestionDrafts.Key.session(computer: question.computer, paneId: question.paneId, fingerprint: question.questionFingerprint)
            let draft = app.questionDrafts(for: connection.accountKey)[key]
            CardSurface {
                CodingAnswerCard(question: question, draft: draft) { options, freeText in
                    await answer(question, options: options, freeText: freeText, draft: draft)
                }
            }
            .id(key)
        }
    }

    private func composer(_ session: HerdrSession) -> some View {
        let sessionId = session.id
        return CodingComposer(
            sessionId: sessionId,
            draft: Binding(get: { drafts[sessionId] ?? "" }, set: { drafts[sessionId] = $0 }),
            pendingFiles: Binding(get: { pendingFilesBySession[sessionId] ?? [] }, set: { pendingFilesBySession[sessionId] = $0 }),
            isSending: isSending, isDisabled: session.isAsking, isWorking: session.isWorking,
            isInterrupting: isInterrupting, connection: connection, suggestedText: session.suggestedText ?? ""
        ) {
            Task { await send(session) }
        } onInterrupt: {
            Task { await interrupt(session) }
        }
        // As wide as the transcript above it, not the whole window.
        .readableWidth()
    }

    // MARK: Reading

    private func resetHistoryIfNeeded() {
        let readingKey = historyKey
        guard activeHistoryKey != readingKey else { return }
        activeHistoryKey = readingKey
        history = CodingTurnHistory()
        historyGeneration = UUID()
        isLoadingEarlier = false
        screenText = ""
        agentsRead = nil
        isRead = false
        isToolDetailWanted = false
        failureText = nil
        scrollPosition = ScrollPosition(edge: .bottom)
        filesScrollPosition = ScrollPosition(edge: .top)
        isAtEnd = true
    }

    private func refresh() async {
        // Opened before the list was read (from a link or a notification):
        // read it first, rather than wait for the next turn of the loop.
        if session == nil { await model.load() }
        guard let session else { return }
        let readingKey = historyKey
        let generation = historyGeneration
        let readingPart = part
        // A read for another tab or the other part, finishing late, says
        // nothing about what is on screen now.
        let isCurrent = { !Task.isCancelled && readingKey == historyKey && generation == historyGeneration }
        do {
            switch readingPart {
            // A session that has not said anything yet has no history to
            // read: its transcript is empty, which is not a failure.
            case .turns, .files:
                if session.transcriptPath.isEmpty {
                    history = CodingTurnHistory()
                    break
                }
                let requestedFilter = herdrTurnFilter
                let read = try await connection.readHerdrSession(
                    computer: session.computer, paneId: session.paneId, turnCount: Self.turnPageCount,
                    shouldIncludeToolDetail: readingPart == .turns && isToolDetailWanted, herdrTurnFilter: requestedFilter)
                guard isCurrent() else { return }
                if readingPart == .turns, requestedFilter == nil { model.turnsRead[session.id] = read }
                if !isLoadingEarlier {
                    history.receiveLatest(read, isReadingEarlier: readingPart == .turns && !isAtEnd)
                    if readingPart == .turns, isAtEnd, !history.hasUnseenPage { scrollPosition.scrollTo(edge: .bottom) }
                }
                model.upsert(read.herdrSession)
            case .agents:
                let read = try await connection.readHerdrSubagents(computer: session.computer, paneId: session.paneId)
                guard isCurrent() else { return }
                agentsRead = read
                model.upsert(read.herdrSession)
            case .screen:
                let read = try await connection.readHerdrScreen(computer: session.computer, paneId: session.paneId)
                guard isCurrent() else { return }
                screenText = read.screenText
                model.upsert(read.herdrSession)
            }
            isRead = true
            failureText = nil
            // The list, for this session's state and the list a step back.
            await model.load()
        } catch is CancellationError {
        } catch {
            guard isCurrent(), (error as? URLError)?.code != .cancelled else { return }
            let described = app.describe(error)
            if described != failureText { problemText = described }
            failureText = described
            isRead = true
        }
    }

    /// Reads the page before the first turn shown, then puts that turn back
    /// at the top, where it was when the button above it was pressed. The
    /// files part, read the same way, is not moved.
    private func readEarlier(_ session: HerdrSession, scroller: ScrollViewProxy? = nil) async {
        guard history.canReadEarlier, !isLoadingEarlier else { return }
        let readingKey = historyKey
        let generation = historyGeneration
        let anchor = history.rows.first?.id
        let beforeTurnId = history.beforeTurnId
        let requestedFilter = herdrTurnFilter
        isLoadingEarlier = true
        defer {
            if readingKey == historyKey, generation == historyGeneration { isLoadingEarlier = false }
        }
        do {
            let read = try await connection.readHerdrSession(
                computer: session.computer, paneId: session.paneId, turnCount: Self.turnPageCount, shouldIncludeToolDetail: false,
                offset: beforeTurnId == nil ? history.nextOffset : 0, beforeTurnId: beforeTurnId, herdrTurnFilter: requestedFilter)
            guard !Task.isCancelled, readingKey == historyKey, generation == historyGeneration else { return }
            history.receiveEarlier(read)
            if part == .turns, let anchor, let scroller {
                // Once the new page has been laid out.
                try? await Task.sleep(for: .milliseconds(50))
                scroller.scrollTo(anchor, anchor: .top)
            }
        } catch is CancellationError {
        } catch {
            guard readingKey == historyKey, generation == historyGeneration else { return }
            problemText = app.describe(error)
        }
    }

    private func readToolDetails(_ turn: HerdrTurn, session: HerdrSession) async {
        let turns = history.turns
        guard let turnId = turn.turnId, !turnId.isEmpty, let index = turns.firstIndex(where: { $0.turnId == turnId }),
            let followingTurnId = turns[(index + 1)...].compactMap(\.turnId).first(where: { !$0.isEmpty })
        else {
            isToolDetailWanted = true
            await refresh()
            return
        }
        let readingKey = historyKey
        let generation = historyGeneration
        do {
            let read = try await connection.readHerdrSession(
                computer: session.computer, paneId: session.paneId, turnCount: 1, shouldIncludeToolDetail: true, beforeTurnId: followingTurnId)
            guard readingKey == historyKey, generation == historyGeneration,
                let detailed = read.turns.first(where: { $0.turnId == turnId })
            else { return }
            history.updateDetails(detailed)
        } catch is CancellationError {
        } catch {
            guard readingKey == historyKey, generation == historyGeneration else { return }
            problemText = app.describe(error)
        }
    }

    // MARK: Actions

    private func send(_ session: HerdrSession) async {
        let sessionId = session.id
        let text = (drafts[sessionId] ?? "").trimmed
        let pendingFiles = pendingFilesBySession[sessionId] ?? []
        guard !text.isEmpty || !pendingFiles.isEmpty, !isSending else { return }
        guard pendingFiles.reduce(0, { $0 + $1.data.count }) <= PendingFile.bytesMost else {
            problemText = String(localized: "The files come to more than 25 MB, more than the server takes in one message.")
            return
        }
        isSending = true
        defer { isSending = false }
        let sending = pendingFiles
        let sendingIds = Set(sending.map(\.id))
        do {
            var attachmentIds: [String] = []
            for file in sending {
                attachmentIds.append(try await connection.upload(name: file.name, contentType: file.contentType, data: file.data))
            }
            let sent = try await connection.sendHerdrSession(computer: session.computer, paneId: session.paneId, text: text, attachmentIds: attachmentIds)
            model.upsert(sent)
            drafts[sessionId] = nil
            // Files added while these were sent stay for the next message.
            pendingFilesBySession[sessionId]?.removeAll { sendingIds.contains($0.id) }
            sentCount += 1
            await refresh()
        } catch {
            problemText = app.describe(error)
        }
    }

    private func interrupt(_ session: HerdrSession) async {
        guard session.isWorking, !isInterrupting else { return }
        isInterrupting = true
        defer { isInterrupting = false }
        do {
            model.upsert(try await connection.interruptHerdrSession(
                computer: session.computer, paneId: session.paneId, expectedTurnId: session.currentTurnId))
            await refresh()
        } catch {
            problemText = app.describe(error)
        }
    }

    private func answer(_ question: CodingQuestion, options: [CodingQuestion.Option], freeText: String?, draft: CodingQuestionReplyDraft) async {
        do {
            _ = try await connection.answerCodingQuestion(question, options: options, freeText: freeText)
            answeredCount += 1
            onAnswered()
            await refresh()
            if freeText != nil { draft.text = "" }
            draft.chosen = []
        } catch {
            problemText = app.describe(error)
            await refresh()
        }
    }

}

/// CodingToolTurnView is a tool call: one line, which opens, when the read
/// gave them, to the tool's whole input and what it answered.
struct CodingToolTurnView: View {
    let turn: HerdrTurn
    var onWantDetail: () -> Void = {}
    @State private var isOpen = false

    var body: some View {
        if turn.hasToolDetail {
            // The system's own disclosure, which says open or closed to
            // VoiceOver as it does everywhere else.
            DisclosureGroup(isExpanded: $isOpen) {
                VStack(alignment: .leading, spacing: 10) {
                    if !turn.isToolDetailLoaded {
                        ProgressView().frame(maxWidth: .infinity)
                    }
                    if let input = turn.toolInputText, !input.isEmpty {
                        detail(title: String(localized: "Input"), text: input)
                    }
                    if let result = turn.toolResultText, !result.isEmpty {
                        detail(title: String(localized: "Result"), text: result)
                    }
                }
                .padding(10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 10))
                .padding(.top, 6)
            } label: {
                line
            }
            .tint(.secondary)
            .padding(.horizontal, 4)
            .onChange(of: isOpen) { _, isOpened in
                if isOpened, !turn.isToolDetailLoaded { onWantDetail() }
            }
        } else {
            line.padding(.horizontal, 4)
        }
    }

    private var line: some View {
        // A disclosure's label centers the lines of its text, and a tool
        // call is read from the left like the session around it.
        Text(verbatim: turn.turnText)
            .font(.caption.monospaced())
            .foregroundStyle(.secondary)
            .multilineTextAlignment(.leading)
            .lineLimit(isOpen ? nil : 2)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func detail(title: String, text: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
            Text(verbatim: text)
                .font(.caption.monospaced())
                .textSelection(.enabled)
        }
    }
}

/// CodingTurnView is one thing said or done in a session: the person's words
/// on the right in a bubble, the agent's on the left, a tool as one quiet
/// line, with the pictures and files of the turn under it. A prompt the
/// session has not taken yet is a paler bubble marked queued.
struct CodingTurnView: View {
    let turn: HerdrTurn
    /// Opens the turn's words to select part of them.
    var onSelectText: (String) -> Void = { _ in }
    /// Asks for the tool calls' detail, when one is opened before it came.
    var onWantToolDetail: () -> Void = {}

    /// What the history's reader writes for a picture the person sent
    /// (internal/computer/herdr_transcript.go); the picture is shown instead.
    private static let pictureStandIn = "(a picture)"

    private var isPerson: Bool { turn.herdrTurnRole == "person" }

    var body: some View {
        VStack(alignment: isPerson ? .trailing : .leading, spacing: 6) {
            said
            if !turn.files.isEmpty {
                CodingTurnFilesView(files: turn.files, isTrailing: isPerson)
                    .padding(.leading, isPerson ? 56 : 4)
            }
            if turn.isQueued == true {
                Text("Queued")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: isPerson ? .trailing : .leading)
    }

    @ViewBuilder
    private var said: some View {
        switch turn.herdrTurnRole {
        case "person":
            if !turn.turnText.isEmpty, !(turn.turnText == Self.pictureStandIn && !turn.files.isEmpty) {
                HStack {
                    Spacer(minLength: 56)
                    Text(verbatim: turn.turnText)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                        .background(Color.accentColor.opacity(0.2), in: .rect(cornerRadius: 20, style: .continuous))
                        .opacity(turn.isQueued == true ? 0.6 : 1)
                        .contentShape(.contextMenuPreview, .rect(cornerRadius: 20, style: .continuous))
                        .contextMenu { wordsMenu }
                }
            }
        case "tool":
            CodingToolTurnView(turn: turn, onWantDetail: onWantToolDetail)
        default:
            // The agent writes Markdown (tables, lists, code), drawn as the
            // chat draws an answer.
            // The chat's agent bubble, with the menu on the bubble itself
            // rather than on the row around it, so a long press lifts just
            // the bubble.
            HStack {
                // Selecting is off, so the long press reaches the menu rather
                // than the system's text selection; Select opens the sheet.
                MarkdownView(text: turn.turnText, isSelectable: false)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 10)
                    .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 20, style: .continuous))
                    .contentShape(.contextMenuPreview, .rect(cornerRadius: 20, style: .continuous))
                    .contextMenu { wordsMenu }
                Spacer(minLength: 40)
            }
        }
    }

    /// What a long press on a turn's words offers, as a chat message does:
    /// copy them whole, open them to select part, or share them.
    @ViewBuilder
    private var wordsMenu: some View {
        Button("Copy", systemImage: "doc.on.doc") {
            UIPasteboard.general.string = turn.turnText
        }
        Button("Select", systemImage: "selection.pin.in.out") {
            onSelectText(turn.turnText)
        }
        ShareLink(item: turn.turnText) {
            Label("Share", systemImage: "square.and.arrow.up")
        }
    }
}

/// CodingTurnFilesView is a turn's pictures, as previews in a row that open
/// full size in the lightbox, and its files, as the feed's file rows, which
/// open in Quick Look. A preview is read only once it scrolls into sight, and a file only
/// when it is opened: both come from the session's computer.
struct CodingTurnFilesView: View {
    let files: [HerdrTurnFile]
    var isTrailing = false
    @Environment(AppModel.self) private var app
    /// The picture being read to open, which shows a spinner over its preview.
    @State private var openingReference: String?

    var body: some View {
        VStack(alignment: isTrailing ? .trailing : .leading, spacing: 8) {
            let pictures = files.filter(\.isPicture)
            if !pictures.isEmpty {
                ScrollView(.horizontal) {
                    HStack(spacing: 8) {
                        ForEach(pictures) { file in
                            Button {
                                guard openingReference == nil else { return }
                                openingReference = file.id
                                Task {
                                    await app.openPicture(file.fileUrl, name: file.fileName)
                                    openingReference = nil
                                }
                            } label: {
                                CodingThumbnail(path: file.thumbnailUrl)
                                    .overlay {
                                        if openingReference == file.id { ProgressView() }
                                    }
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(Text(verbatim: file.fileName))
                            .accessibilityHint(Text("Opens the picture"))
                        }
                    }
                }
                .scrollIndicators(.hidden)
                .defaultScrollAnchor(isTrailing ? .trailing : .leading)
            }
            ForEach(files.filter { !$0.isPicture }) { file in
                CodingTurnFileRow(file: file)
            }
        }
    }
}

/// A file in the session can open in Quick Look, the picture viewer, or the
/// same artifact viewer used in conversations.
private struct CodingTurnFileRow: View {
    let file: HerdrTurnFile
    var isShowingDates = false
    @Environment(AppModel.self) private var app
    @Environment(\.messagePresenter) private var presenter
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        FeedFileRow(
            fileName: file.fileName, fileUrl: file.fileUrl,
            fileSymbolName: file.artifact == nil ? FileWords.symbolName(contentType: file.fileContentType) : "sparkles",
            detailText: detailText, onOpen: open)
    }

    private var detailText: String {
        var parts: [String] = []
        let kindText = FileWords.kindText(fileName: file.fileName, contentType: file.fileContentType)
        if !kindText.isEmpty { parts.append(kindText) }
        if file.fileByteCount > 0 { parts.append(Int64(file.fileByteCount).formatted(.byteCount(style: .file))) }
        var details = [parts.joined(separator: ", ")].filter { !$0.isEmpty }
        if isShowingDates {
            if let createdAt = formattedTimestamp(file.fileCreatedAt) { details.append(String(localized: "Created \(createdAt)")) }
            if let modifiedAt = formattedTimestamp(file.fileModifiedAt) { details.append(String(localized: "Updated \(modifiedAt)")) }
        }
        return details.joined(separator: "\n")
    }

    private func formattedTimestamp(_ timestamp: String?) -> String? {
        guard let timestamp,
            let date = try? Date(timestamp, strategy: Date.ISO8601FormatStyle(includingFractionalSeconds: timestamp.contains(".")))
        else { return nil }
        return date.formatted(date: .abbreviated, time: .shortened)
    }

    private func open() async {
        if let artifact = file.artifact, let connection = app.connection {
            do {
                if artifact.artifactKind == "markdown" {
                    let content = try await connection.download(artifact.path)
                    presenter?.present(.artifact(name: artifact.name, markdown: String(decoding: content, as: UTF8.self), address: nil))
                } else {
                    let address = try await connection.shareAddress(attachmentId: artifact.attachmentId)
                    guard var components = URLComponents(url: address, resolvingAgainstBaseURL: false) else { throw TeaNodeError.unreadableAnswer }
                    components.fragment = "theme=\(colorScheme == .dark ? "dark" : "light")"
                    guard let address = components.url else { throw TeaNodeError.unreadableAnswer }
                    presenter?.present(.artifact(name: artifact.name, markdown: nil, address: address))
                }
            } catch {
                app.previewProblemText = app.describe(error)
            }
        } else if file.isPicture {
            await app.openPicture(file.fileUrl, name: file.fileName)
        } else {
            await app.preview(file.fileUrl, name: file.fileName)
        }
    }
}

/// CodingThumbnail is one picture's preview, an empty tile until it has
/// scrolled into sight and been read.
struct CodingThumbnail: View {
    let path: String
    @State private var isSeen = false

    var body: some View {
        Group {
            if isSeen {
                FeedMediaImage(path: path)
            } else {
                Color(.tertiarySystemFill)
            }
        }
        .frame(width: 112, height: 112)
        .clipShape(.rect(cornerRadius: 12, style: .continuous))
        .onScrollVisibilityChange { isVisible in
            if isVisible { isSeen = true }
        }
    }
}

/// CodingAnswerCard is the question a session waits on, with its options as
/// rows to choose: one press answers, or with several allowed the chosen ones
/// are sent together. An option that takes typed text has a field.
struct CodingAnswerCard: View {
    let question: CodingQuestion
    @Bindable var draft: CodingQuestionReplyDraft
    let onAnswer: ([CodingQuestion.Option], String?) async -> Void
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                CardHeader(systemImage: "terminal", title: [question.codingAgentName, question.sessionName].filter { !$0.isEmpty }.joined(separator: " · "))
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 4)
                Button(draft.isShowingDetails ? "Hide details" : "Details") {
                    withAnimation { draft.isShowingDetails.toggle() }
                }
                .font(.footnote)
                .buttonStyle(.borderless)
            }
            Text(verbatim: question.headline)
                .lineLimit(draft.isShowingDetails ? 3 : nil)
            if draft.isShowingDetails {
                CodingQuestionDetails(text: question.shownText)
            }
            VStack(spacing: 0) {
                ForEach(Array(question.choices.enumerated()), id: \.element.optionNumber) { index, option in
                    if index > 0 { Divider() }
                    ChoiceRow(
                        title: option.optionLabel, detail: option.optionDescription, isChosen: draft.chosen.contains(option.optionNumber),
                        isMultiple: question.isMultipleChoice
                    ) {
                        if question.isMultipleChoice {
                            if draft.chosen.contains(option.optionNumber) {
                                draft.chosen.remove(option.optionNumber)
                            } else {
                                draft.chosen.insert(option.optionNumber)
                            }
                        } else {
                            submit(options: [option], freeText: nil)
                        }
                    }
                }
            }
            .disabled(draft.isBusy)
            if question.isMultipleChoice {
                Button {
                    submit(options: question.choices.filter { draft.chosen.contains($0.optionNumber) }, freeText: nil)
                } label: {
                    Text("Answer with these").frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .buttonBorderShape(.capsule)
                .controlSize(.large)
                .disabled(draft.chosen.isEmpty || draft.isBusy)
            }
            if question.options.contains(where: { $0.herdrOptionKind == "freeText" }) {
                TextField("Type an answer", text: $draft.text, axis: .vertical)
                    .lineLimit(1...4)
                    .disabled(draft.isBusy)
                    .padding(12)
                    .background(Color(.tertiarySystemFill), in: .rect(cornerRadius: 12, style: .continuous))
                Button {
                    submit(options: [], freeText: draft.text.trimmed)
                } label: {
                    Text("Answer").frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .buttonBorderShape(.capsule)
                .controlSize(.large)
                .disabled(draft.text.trimmed.isEmpty || draft.isBusy)
            }
        }
    }

    private func submit(options: [CodingQuestion.Option], freeText: String?) {
        draft.isBusy = true
        Task {
            await onAnswer(options, freeText)
            draft.isBusy = false
        }
    }
}

private struct CodingAttachmentMenuButton: View, Equatable {
    let sessionId: String
    let isDisabled: Bool
    let canUseCamera: Bool
    let hasPasteImages: Bool
    let onPhotos: () -> Void
    let onCamera: () -> Void
    let onFiles: () -> Void
    let onPaste: () -> Void

    nonisolated static func == (left: CodingAttachmentMenuButton, right: CodingAttachmentMenuButton) -> Bool {
        left.sessionId == right.sessionId && left.isDisabled == right.isDisabled
            && left.canUseCamera == right.canUseCamera && left.hasPasteImages == right.hasPasteImages
    }

    var body: some View {
        Menu {
            Button(action: onPhotos) { Label("Photo library", systemImage: "photo.on.rectangle") }
            if canUseCamera {
                Button(action: onCamera) { Label("Camera", systemImage: "camera") }
            }
            Button(action: onFiles) { Label("Files", systemImage: "folder") }
            if hasPasteImages {
                Button(action: onPaste) { Label("Paste picture", systemImage: "doc.on.clipboard") }
            }
        } label: {
            Image(systemName: "plus")
                .font(.body.weight(.medium))
                .foregroundStyle(.secondary)
                .frame(width: 36, height: 36)
                .background(Color(.tertiarySystemFill), in: .circle)
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(.rect)
        }
        .disabled(isDisabled)
        .accessibilityLabel("Add files")
    }
}

/// CodingComposer is where the person types into a session: one rounded field
/// with the words on top, adding files at the bottom left and sending at the
/// bottom right, as the conversation's is. It is off while the session asks,
/// since a typed line would answer the question by accident. The microphone
/// beside sending dictates into the field, as in a conversation, when the
/// server offers voice.
struct CodingComposer: View {
    let sessionId: String
    @Binding var draft: String
    @Binding var pendingFiles: [PendingFile]
    let isSending: Bool
    let isDisabled: Bool
    let isWorking: Bool
    let isInterrupting: Bool
    let connection: Connection
    /// What the coding agent suggests to say next; tapped, it stands in the field, to be changed or sent.
    var suggestedText = ""
    let onSend: () -> Void
    let onInterrupt: () -> Void
    @State private var dictation = Dictation()
    /// The rate the server's voice takes; nil while it is not known to offer voice, which hides the microphone.
    @State private var dictationSampleRate: Int?
    @State private var problemText: String?
    @Environment(\.scenePhase) private var scenePhase
    @State private var pickedItems: [PhotosPickerItem] = []
    @State private var isPickingPhotos = false
    @State private var isTakingPicture = false
    @State private var isPickingFiles = false
    @State private var hasPasteImages = UIPasteboard.general.hasImages
    @State private var loadingPictureCount = 0
    @FocusState private var isFocused: Bool

    private var canSend: Bool {
        !isDisabled && !isSending && (!draft.trimmed.isEmpty || !pendingFiles.isEmpty)
    }

    var body: some View {
        VStack(spacing: 8) {
            if !pendingFiles.isEmpty || loadingPictureCount > 0 {
                ScrollView(.horizontal) {
                    HStack {
                        ForEach(pendingFiles) { file in
                            PendingFileChip(file: file, isUploading: isSending, isUploaded: false) {
                                pendingFiles.removeAll { $0.id == file.id }
                            }
                        }
                        ForEach(0..<loadingPictureCount, id: \.self) { _ in
                            LoadingFileChip()
                        }
                    }
                }
                .scrollIndicators(.hidden)
            }
            if !suggestedText.isEmpty, draft.isEmpty, !isDisabled, !isSending {
                Button {
                    draft = suggestedText
                    isFocused = true
                } label: {
                    Text(verbatim: suggestedText)
                        .font(.subheadline)
                        .multilineTextAlignment(.leading)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 12)
                        .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .glassEffect(.regular.interactive(), in: .rect(cornerRadius: 20, style: .continuous))
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityHint("Puts it in the message field")
            }
            VStack(alignment: .leading, spacing: 4) {
                TextField(isDisabled ? String(localized: "Answer its question first") : String(localized: "Type an instruction for this session"), text: $draft, axis: .vertical)
                    .lineLimit(1...8)
                    .focused($isFocused)
                    .disabled(isDisabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 16)
                    .padding(.top, 14)
                // The words being heard, until they are final and join the field.
                if !dictation.captionText.isEmpty {
                    Text(dictation.captionText)
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, 16)
                }
                HStack(spacing: 4) {
                    CodingAttachmentMenuButton(
                        sessionId: sessionId,
                        isDisabled: isDisabled,
                        canUseCamera: UIImagePickerController.isSourceTypeAvailable(.camera),
                        hasPasteImages: hasPasteImages,
                        onPhotos: { isPickingPhotos = true },
                        onCamera: { isTakingPicture = true },
                        onFiles: { isPickingFiles = true },
                        onPaste: {
                            for image in UIPasteboard.general.images ?? [] {
                                if let file = PendingFile(picture: image, index: pendingFiles.count) {
                                    pendingFiles.append(file)
                                }
                            }
                        })
                    .equatable()
                    Spacer()
                    if let dictationSampleRate, !isDisabled {
                        DictationButton(dictation: dictation) {
                            dictation.toggle(into: $draft, place: .coding, connection: connection, sampleRate: dictationSampleRate)
                        }
                    }
                    if isWorking {
                        Button(action: onInterrupt) {
                            Group {
                                if isInterrupting { ProgressView().tint(.red) }
                                else { Image(systemName: "stop.fill").foregroundStyle(.red) }
                            }
                            .frame(width: 36, height: 36)
                            .background(Color.red.opacity(0.12), in: .circle)
                            .frame(minWidth: 44, minHeight: 44)
                        }
                        .disabled(isInterrupting)
                        .accessibilityLabel(isInterrupting ? Text("Stopping session…") : Text("Stop session"))
                        .help("Stop session")
                    }
                    Button(action: onSend) {
                        Group {
                            if isSending {
                                ProgressView().tint(.white)
                            } else {
                                Image(systemName: "arrow.up")
                                    .font(.body.weight(.semibold))
                                    .foregroundStyle(.white)
                            }
                        }
                        .frame(width: 36, height: 36)
                        .background(canSend || isSending ? AnyShapeStyle(.tint) : AnyShapeStyle(Color(.tertiaryLabel)), in: .circle)
                        .frame(minWidth: 44, minHeight: 44)
                    }
                    .disabled(!canSend)
                    // Return is a new line; Command-Return sends, from a
                    // keyboard on the iPad.
                    .keyboardShortcut(.return, modifiers: .command)
                    .accessibilityLabel(isSending ? Text("Sending…") : Text("Send"))
                }
                // The icons sit in circles of a fixed size; past this size
                // their glyphs would not fit in them.
                .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                .padding(.horizontal, 6)
                .padding(.bottom, 4)
            }
            .background {
                Color.clear
                    .contentShape(.rect(cornerRadius: 26, style: .continuous))
                    .onTapGesture { isFocused = true }
            }
            .glassEffect(.regular, in: .rect(cornerRadius: 26, style: .continuous))
        }
        .padding(.horizontal)
        .padding(.bottom, 8)
        .task {
            if let voice = try? await connection.voiceAvailability(), voice.isVoiceAvailable {
                dictationSampleRate = voice.sampleRate ?? 24000
            }
        }
        // Sending, a question arriving, leaving the app or the screen all end
        // dictating; the words already in the field stay.
        .onChange(of: isSending) { dictation.stop() }
        .onChange(of: isDisabled) { dictation.stop() }
        .onChange(of: scenePhase) { _, phase in
            if phase != .active { dictation.stop() }
            else { hasPasteImages = UIPasteboard.general.hasImages }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIPasteboard.changedNotification)) { _ in
            hasPasteImages = UIPasteboard.general.hasImages
        }
        .onDisappear { dictation.stop() }
        .onChange(of: dictation.problemText) { _, text in
            guard let text else { return }
            problemText = text
            dictation.problemText = nil
        }
        .toast(done: .constant(nil), problem: $problemText)
        .photosPicker(isPresented: $isPickingPhotos, selection: $pickedItems, maxSelectionCount: 8, matching: .images)
        .cameraPicker(isPresented: $isTakingPicture) { picture in
            if let file = PendingFile(picture: picture, index: pendingFiles.count) {
                pendingFiles.append(file)
            }
        }
        .fileImporter(isPresented: $isPickingFiles, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
            guard case .success(let addresses) = result else { return }
            for address in addresses {
                if let file = PendingFile(fileAt: address) {
                    pendingFiles.append(file)
                }
            }
        }
        .onChange(of: pickedItems) { _, items in
            guard !items.isEmpty else { return }
            pickedItems = []
            Task { await add(items) }
        }
    }

    private func add(_ items: [PhotosPickerItem]) async {
        loadingPictureCount += items.count
        for item in items {
            defer { loadingPictureCount -= 1 }
            guard let data = try? await item.loadTransferable(type: Data.self),
                let file = PendingFile(pictureData: data, index: pendingFiles.count)
            else { continue }
            pendingFiles.append(file)
        }
    }
}

/// CodingOpenSheet starts a coding agent in a new herdr pane, in a
/// directory on one of the person's computers. For a project the folders its
/// sessions work in are offered, so that none is typed.
struct CodingOpenSheet: View {
    let computerNames: [String]
    let connection: Connection
    var teamProject: CodingTeamProject?
    let onOpened: (HerdrSession) -> Void
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var computer = ""
    @State private var codingAgentKind = "claude"
    @State private var directory = ""
    /// The folder of the project, nil for the first, empty for another one.
    @State private var folderId: String?
    @State private var agentName = ""
    @State private var shouldSkipPermissions = false
    @State private var isOpening = false
    @State private var doneText: String?
    @State private var problemText: String?

    private var folders: [CodingProjectFolder] { teamProject?.projectFolders ?? [] }
    private var chosenFolder: CodingProjectFolder? { folderId == nil ? folders.first : folders.first { $0.id == folderId } }
    private var chosenComputer: String { chosenFolder?.computerName ?? (computer.isEmpty ? (computerNames.first ?? "") : computer) }
    private var chosenDirectory: String { chosenFolder?.workingDirectory ?? directory.trimmed }

    var body: some View {
        NavigationStack {
            Form {
                if !folders.isEmpty {
                    Section {
                        Picker("Folder", selection: Binding(get: { chosenFolder?.id ?? "" }, set: { folderId = $0 })) {
                            ForEach(folders) { folder in
                                VStack(alignment: .leading) {
                                    Text(verbatim: folder.workingDirectory)
                                    Text(verbatim: folder.computerName)
                                        .font(.footnote)
                                        .foregroundStyle(.secondary)
                                }
                                .tag(folder.id)
                            }
                            Text("Another folder").tag("")
                        }
                        .pickerStyle(.inline)
                        .labelsHidden()
                    } header: {
                        Text("Folder")
                    }
                }
                if chosenFolder == nil, computerNames.count > 1 {
                    Picker("Computer", selection: $computer) {
                        ForEach(computerNames, id: \.self) { name in
                            Text(verbatim: name).tag(name)
                        }
                    }
                }
                Section {
                    Picker("Coding agent", selection: $codingAgentKind) {
                        ForEach(CodingTeam.agentKinds, id: \.self) { kind in
                            Text(verbatim: CodingTeam.agentName(kind)).tag(kind)
                        }
                    }
                    if chosenFolder == nil {
                        TextField("Directory", text: $directory, prompt: Text(verbatim: "~/src/example"))
                            .monospaced()
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                    }
                    TextField("Name in herdr", text: $agentName)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                }
                Section {
                    Toggle(isOn: $shouldSkipPermissions) {
                        if codingAgentKind == "codex" {
                            Text("Skip approvals and the sandbox (--yolo)")
                        } else {
                            Text("Skip permission prompts (\(CodingTeam.skipPermissionsFlag(codingAgentKind)))")
                        }
                    }
                }
            }
            .navigationTitle("Open a coding session")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if isOpening {
                        ProgressView()
                    } else {
                        Button("Open") { Task { await open() } }
                            .disabled(chosenDirectory.isEmpty || chosenComputer.isEmpty)
                    }
                }
            }
            .toast(done: $doneText, problem: $problemText)
        }
        .onAppear {
            if computer.isEmpty { computer = computerNames.first ?? "" }
        }
        .interactiveDismissDisabled(isOpening)
    }

    private func open() async {
        isOpening = true
        defer { isOpening = false }
        do {
            let name = agentName.trimmed.isEmpty ? nil : agentName.trimmed
            let opened: HerdrSession
            if let teamProject {
                opened = try await connection.openCodingSession(
                    projectId: teamProject.id, computer: chosenComputer, directory: chosenDirectory, codingAgentKind: codingAgentKind, agentName: name,
                    shouldSkipPermissions: shouldSkipPermissions)
            } else {
                opened = try await connection.openHerdrSession(
                    computer: chosenComputer, directory: chosenDirectory, codingAgentKind: codingAgentKind, agentName: name,
                    shouldSkipPermissions: shouldSkipPermissions)
            }
            dismiss()
            onOpened(opened)
        } catch {
            problemText = app.describe(error)
        }
    }
}

#if DEBUG
    /// The demo's sessions, for the previews below.
    @MainActor
    private enum CodingPreviewData {
        static var sessions: [HerdrSession] {
            let body = DemoServer.herdrAnswer(query: "ListAgentHerdrSessions", body: nil) ?? ""
            struct Payload: Decodable { let ListAgentHerdrSessions: HerdrList }
            struct Answer: Decodable { let data: Payload }
            return (try? JSONDecoder().decode(Answer.self, from: Data(body.utf8)))?.data.ListAgentHerdrSessions.sessions ?? []
        }
    }

    #Preview("Asking, light") {
        if let asking = CodingPreviewData.sessions.first(where: \.isAsking), let question = asking.codingQuestion {
            CardSurface { CodingAnswerCard(question: question, draft: CodingQuestionReplyDraft()) { _, _ in } }
                .padding()
        }
    }

    #Preview("Asking, dark") {
        if let asking = CodingPreviewData.sessions.first(where: \.isAsking), let question = asking.codingQuestion {
            CardSurface { CodingAnswerCard(question: question, draft: CodingQuestionReplyDraft()) { _, _ in } }
                .padding()
                .preferredColorScheme(.dark)
        }
    }
#endif

extension Color {
    /// A terminal's ground and its text before any color is chosen.
    static let terminalBackground = Color(red: 30 / 255, green: 30 / 255, blue: 30 / 255)
    static let terminalText = Color(red: 212 / 255, green: 212 / 255, blue: 212 / 255)

    init(terminal color: TerminalColor) {
        self.init(red: Double(color.red) / 255, green: Double(color.green) / 255, blue: Double(color.blue) / 255)
    }
}
