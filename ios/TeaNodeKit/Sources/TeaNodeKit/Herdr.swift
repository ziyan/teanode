import Foundation

/// The person's herdr sessions: the Claude Code and Codex sessions kept in
/// herdr's panes on each attached computer, which the agent works in beside
/// them. The same operations as the dashboard's Coding page and the agent's
/// herdr tool.

/// HerdrQuestionOption is one option of a question a session waits on.
public struct HerdrQuestionOption: Decodable, Hashable, Sendable {
    public let optionNumber: Int
    public let optionLabel: String
    public let optionDescription: String
    /// "choice", "freeText" (it takes typed text) or "chat".
    public let herdrOptionKind: String
}

/// HerdrQuestion is a question a session waits on.
public struct HerdrQuestion: Decodable, Hashable, Sendable {
    public let questionFingerprint: String
    /// "question", "toolApproval" or "planApproval".
    public let herdrQuestionKind: String
    public let questionText: String
    public let isMultipleChoice: Bool
    public let isFromTranscript: Bool
    public let options: [HerdrQuestionOption]

    /// The question of the session named, as the conversation's card holds it.
    func codingQuestion(computer: String, paneId: String, codingAgentKind: String, sessionName: String) -> CodingQuestion {
        CodingQuestion(
            computer: computer, paneId: paneId, questionFingerprint: questionFingerprint, codingAgentKind: codingAgentKind,
            sessionName: sessionName, questionText: questionText, isMultipleChoice: isMultipleChoice,
            options: options.map {
                CodingQuestion.Option(optionNumber: $0.optionNumber, optionLabel: $0.optionLabel, optionDescription: $0.optionDescription, herdrOptionKind: $0.herdrOptionKind)
            })
    }
}

/// HerdrSession is one coding session in one herdr pane.
public struct HerdrSession: Decodable, Hashable, Sendable, Identifiable {
    public let computer: String
    public let paneId: String
    /// The pane as the person finds it in herdr: workspace, tab, agent.
    public let paneName: String
    /// One of `CodingTeam.agentKinds`, or another herdr knows.
    public let codingAgentKind: String
    public let codingSessionId: String
    public let currentTurnId: String?
    /// "idle", "working", "asking" or "unknown".
    public let herdrSessionState: String
    public let herdrAgentStatus: String
    public let paneTitle: String
    public let workingDirectory: String
    public let transcriptPath: String
    public let isWatched: Bool
    public let workspaceId: String
    public let workspaceLabel: String
    public let workspaceNumber: Int
    public let tabId: String
    public let tabLabel: String
    public let tabNumber: Int
    /// herdr shows this session's tab on the computer's screen now.
    public let isTabFocused: Bool
    public let question: HerdrQuestion?
    /// What the coding agent suggests to say next, while it is idle.
    public let suggestedText: String?

    /// Two computers can each have a pane of the same id.
    public var id: String { "\(computer)/\(paneId)" }

    public var codingAgentName: String { CodingTeam.agentName(codingAgentKind) }

    public var isWorking: Bool { herdrSessionState == "working" }
    public var isAsking: Bool { herdrSessionState == "asking" && question != nil }

    /// What names the session in a list or a tab: its tab label, or the
    /// pane's name, or the directory it works in.
    public var tabTitle: String {
        if !tabLabel.isEmpty { return tabLabel }
        if !paneName.isEmpty { return paneName }
        let directoryName = (workingDirectory as NSString).lastPathComponent
        return directoryName.isEmpty ? paneId : directoryName
    }

    /// What the session is about: the title its coding agent gave its pane,
    /// unless that is only the shell's prompt (user@host: path), the
    /// workspace's name or the coding agent's, which say nothing of it.
    public var sessionTitle: String {
        let title = paneTitle.trimmingCharacters(in: .whitespaces)
        if title.isEmpty || title == workspaceLabel || title.lowercased() == codingAgentName.lowercased() { return "" }
        if title.range(of: #"^[^\s@]+@[^\s:]+:"#, options: .regularExpression) != nil { return "" }
        return title
    }

    /// A tab's words: herdr numbers unnamed tabs, and a bare number reads
    /// better as "tab 2".
    private var tabWords: String {
        if tabLabel.isEmpty { return workspaceId.isEmpty ? paneName : "" }
        return Int(tabLabel) != nil ? "tab \(tabLabel)" : tabLabel
    }

    /// The first line of the session's row: what it is about, or where it is.
    public var rowTitle: String {
        let title = sessionTitle
        if !title.isEmpty { return title }
        return tabWords.isEmpty ? codingAgentName : tabWords
    }

    /// The second line of the session's row: its tab and coding agent.
    public var rowDetail: String {
        if sessionTitle.isEmpty { return tabWords.isEmpty ? "" : codingAgentName }
        return [tabWords, codingAgentName].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// What names the workspace in a list or a bar.
    public var workspaceTitle: String {
        if !workspaceLabel.isEmpty { return workspaceLabel }
        let directoryName = (workingDirectory as NSString).lastPathComponent
        return directoryName.isEmpty ? computer : directoryName
    }

    /// The question as the conversation's card holds it, so one answering
    /// path serves both.
    public var codingQuestion: CodingQuestion? {
        question?.codingQuestion(computer: computer, paneId: paneId, codingAgentKind: codingAgentKind, sessionName: tabTitle)
    }
}

/// HerdrList is every session on every computer asked.
public struct HerdrList: Decodable, Hashable, Sendable {
    public let computerNames: [String]
    /// The computers that did not answer, whose sessions are not listed.
    public let failedComputerNames: [String]
    public let sessions: [HerdrSession]
    /// How many questions of the coding projects wait on the person besides
    /// those the sessions show on their screens.
    public let shownQuestionCount: Int

    public init(computerNames: [String], failedComputerNames: [String], sessions: [HerdrSession], shownQuestionCount: Int) {
        self.computerNames = computerNames
        self.failedComputerNames = failedComputerNames
        self.sessions = sessions
        self.shownQuestionCount = shownQuestionCount
    }

    /// What the badge counts: the sessions that ask and the questions shown.
    public var waitingCount: Int { sessions.filter(\.isAsking).count + shownQuestionCount }
}

/// HerdrTurn is one thing said or done in a session.
public struct HerdrTurn: Decodable, Hashable, Sendable {
    /// This turn's position in the transcript, stable as turns are appended.
    public let turnId: String?
    /// "person", "agent" or "tool".
    public let herdrTurnRole: String
    public let turnText: String
    public let turnAt: String?
    /// A tool call's whole input and what the tool answered; empty when
    /// the read did not ask for them.
    public let toolInputText: String?
    public let toolResultText: String?
    /// Whether the server said the tool call has an input or a result to
    /// show, which a read asking for the detail brings.
    let isToolDetailed: Bool?
    /// The pictures the turn holds and the files on its computer it named,
    /// without their bytes; nil from a server or a computer that predates
    /// them.
    public let turnFiles: [HerdrTurnFile]?
    /// Whether this is a prompt typed through TeaNode that the session has
    /// not taken yet.
    public let isQueued: Bool?

    enum CodingKeys: String, CodingKey {
        case turnId, herdrTurnRole, turnText, turnAt, toolInputText, toolResultText, turnFiles, isQueued
        case isToolDetailed = "hasToolDetail"
    }

    /// The turn's files, none when there are none.
    public var files: [HerdrTurnFile] { turnFiles ?? [] }

    /// Whether the tool call has an input or a result to show.
    public var hasToolDetail: Bool { isToolDetailed == true || isToolDetailLoaded }
    /// Whether this read brought the input or the result.
    public var isToolDetailLoaded: Bool { !(toolInputText ?? "").isEmpty || !(toolResultText ?? "").isEmpty }
}

/// HerdrTurnFile is a picture a turn holds or a file it names. fileUrl
/// reads it whole from its computer; thumbnailUrl, for a picture, a small
/// preview.
public struct HerdrTurnFile: Decodable, Hashable, Sendable, Identifiable {
    public let herdrFileReference: String
    public let fileName: String
    public let fileContentType: String
    public let fileByteCount: Int
    /// Where the file is on the computer; empty for a picture the history
    /// holds.
    public let filePath: String
    public let fileUrl: String
    public let thumbnailUrl: String
    public let fileCreatedAt: String?
    public let fileModifiedAt: String?

    public var id: String { herdrFileReference }
    /// Whether it is a picture, shown as its preview.
    public var isPicture: Bool { !thumbnailUrl.isEmpty }

    /// A stored artifact uses the same attachment viewer as an artifact in chat.
    public var artifact: AgentFile? {
        let prefix = "artifact:"
        guard herdrFileReference.hasPrefix(prefix) else { return nil }
        let attachmentId = String(herdrFileReference.dropFirst(prefix.count))
        guard attachmentId.utf8.count == 26, attachmentId.utf8.allSatisfy("0123456789abcdefghjkmnpqrstvwxyz".utf8.contains),
            fileUrl == "/api/v1/agent/attachments/\(attachmentId)"
        else { return nil }
        let artifactKind: String
        switch fileContentType.split(separator: ";").first {
        case "text/html": artifactKind = "html"
        case "image/svg+xml": artifactKind = "svg"
        case "text/markdown": artifactKind = "markdown"
        default: return nil
        }
        return AgentFile(
            attachmentId: attachmentId, name: fileName, contentType: fileContentType, size: fileByteCount,
            caption: "", artifactKind: artifactKind, photoId: nil)
    }
}

/// HerdrRead is a session's last turns.
public struct HerdrRead: Decodable, Hashable, Sendable {
    public let herdrSession: HerdrSession
    public let turns: [HerdrTurn]
    public let isTruncated: Bool
    public let nextOffset: Int?
}

/// HerdrSubagent is one agent a session started, or one an agent started.
public struct HerdrSubagent: Decodable, Hashable, Sendable, Identifiable {
    public let subagentId: String
    /// The agent that started this one; empty or nil when the session did.
    public let parentSubagentId: String?
    /// The kind of agent, such as "general-purpose" or "Explore".
    public let subagentType: String
    public let subagentName: String?
    /// The one-line task its parent gave it.
    public let taskText: String
    public let modelName: String
    /// "running", "done" or "stopped".
    public let subagentState: String
    /// 1 under the session, 2 under an agent, and so on.
    public let spawnDepth: Int
    public let startedAt: String?
    /// Nil while it runs.
    public let endedAt: String?
    /// The tools it used most, at most five.
    public let toolNames: [String]
    public let toolCallCount: Int

    public var id: String { subagentId }

    public var isRunning: Bool { subagentState == "running" }
    public var isStopped: Bool { subagentState == "stopped" }

    /// The agent that started this one, nil when the session did.
    public var parentId: String? {
        guard let parentSubagentId, !parentSubagentId.isEmpty else { return nil }
        return parentSubagentId
    }

    /// How long it ran, or has run so far, as of now; nil when it has no
    /// start time.
    public func duration(now: Date) -> TimeInterval? {
        guard let started = ServerTime.date(startedAt) else { return nil }
        let ended = ServerTime.date(endedAt) ?? now
        return max(0, ended.timeIntervalSince(started))
    }
}

/// HerdrSubagents is the agents a session started for its current request.
public struct HerdrSubagents: Decodable, Hashable, Sendable {
    public let herdrSession: HerdrSession
    public let sessionModelName: String
    public let requestStartedAt: String?
    public let isTruncated: Bool
    public let subagents: [HerdrSubagent]

    /// How many of the agents still run.
    public var runningCount: Int { subagents.filter(\.isRunning).count }

    /// The agents as a tree under the session.
    public var tree: [HerdrSubagentNode] { HerdrSubagentNode.tree(of: subagents) }
}

/// HerdrSubagentNode is one agent with the agents it started under it.
public struct HerdrSubagentNode: Hashable, Sendable, Identifiable {
    public let subagent: HerdrSubagent
    public let children: [HerdrSubagentNode]

    public var id: String { subagent.subagentId }

    /// Every agent in this node and under it.
    public var descendantCount: Int { children.reduce(children.count) { $0 + $1.descendantCount } }

    /// Turns the flat list into a tree, each level ordered by when its
    /// agents started (those without a start time last, in the order given).
    /// An agent whose parent is not in the list, or that names itself or
    /// one of its own descendants as parent, goes under the session, which
    /// is the top level of the result.
    public static func tree(of subagents: [HerdrSubagent]) -> [HerdrSubagentNode] {
        let ordered = subagents.enumerated().sorted { first, second in
            let firstDate = ServerTime.date(first.element.startedAt)
            let secondDate = ServerTime.date(second.element.startedAt)
            switch (firstDate, secondDate) {
            case let (firstDate?, secondDate?) where firstDate != secondDate: return firstDate < secondDate
            case (_?, nil): return true
            case (nil, _?): return false
            default: return first.offset < second.offset
            }
        }.map(\.element)
        let knownIds = Set(ordered.map(\.subagentId))
        var childrenByParent: [String: [HerdrSubagent]] = [:]
        var topLevel: [HerdrSubagent] = []
        for subagent in ordered {
            if let parentId = subagent.parentId, parentId != subagent.subagentId, knownIds.contains(parentId) {
                childrenByParent[parentId, default: []].append(subagent)
            } else {
                topLevel.append(subagent)
            }
        }
        var placedIds: Set<String> = []
        func node(_ subagent: HerdrSubagent) -> HerdrSubagentNode {
            placedIds.insert(subagent.subagentId)
            let children = (childrenByParent[subagent.subagentId] ?? []).filter { !placedIds.contains($0.subagentId) }.map(node)
            return HerdrSubagentNode(subagent: subagent, children: children)
        }
        var roots = topLevel.map(node)
        // Agents that name each other as parents are reached from no top
        // level agent: show them under the session rather than lose them.
        for subagent in ordered where !placedIds.contains(subagent.subagentId) {
            roots.append(node(subagent))
        }
        return roots
    }
}

/// HerdrScreen is a session's screen as it stands.
public struct HerdrScreen: Decodable, Hashable, Sendable {
    public let herdrSession: HerdrSession
    public let screenText: String
}

extension Documents {
    static let herdrSessionFields = """
        computer paneId paneName codingAgentKind codingSessionId currentTurnId herdrSessionState herdrAgentStatus paneTitle workingDirectory transcriptPath isWatched suggestedText
        workspaceId workspaceLabel workspaceNumber tabId tabLabel tabNumber isTabFocused
        question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript options { optionNumber optionLabel optionDescription herdrOptionKind } }
        """
    public static let listHerdrSessions = """
        query ($computer: String) {
          ListAgentHerdrSessions(computer: $computer) { computerNames failedComputerNames sessions { \(herdrSessionFields) } shownQuestionCount }
        }
        """
    public static let readHerdrSession = herdrSessionRead(shouldIncludeFileDates: false)
    static let readHerdrSessionFiles = herdrSessionRead(shouldIncludeFileDates: true)

    private static func herdrSessionRead(shouldIncludeFileDates: Bool) -> String {
        let fileDateFields = shouldIncludeFileDates ? "fileCreatedAt fileModifiedAt" : ""
        return """
        query ($computer: String, $paneId: String!, $turnCount: Int, $offset: Int, $beforeTurnId: String, $herdrTurnFilter: String, $shouldIncludeToolDetail: Boolean) {
          ReadAgentHerdrSession(computer: $computer, paneId: $paneId, turnCount: $turnCount, offset: $offset, beforeTurnId: $beforeTurnId, herdrTurnFilter: $herdrTurnFilter, shouldIncludeToolDetail: $shouldIncludeToolDetail) {
            herdrSession { \(herdrSessionFields) } turns { turnId herdrTurnRole turnText turnAt toolInputText toolResultText hasToolDetail isQueued turnFiles { herdrFileReference fileName fileContentType fileByteCount filePath fileUrl thumbnailUrl \(fileDateFields) } } isTruncated nextOffset
          }
        }
        """
    }
    public static let readHerdrScreen = """
        query ($computer: String, $paneId: String!, $shouldKeepColor: Boolean) {
          ReadAgentHerdrScreen(computer: $computer, paneId: $paneId, shouldKeepColor: $shouldKeepColor) {
            herdrSession { \(herdrSessionFields) } screenText
          }
        }
        """
    public static let readHerdrSubagents = """
        query ($computer: String!, $paneId: String!) {
          ReadAgentHerdrSubagents(computer: $computer, paneId: $paneId) {
            herdrSession { \(herdrSessionFields) } sessionModelName requestStartedAt isTruncated
            subagents { subagentId parentSubagentId subagentType subagentName taskText modelName subagentState spawnDepth startedAt endedAt toolNames toolCallCount }
          }
        }
        """
    public static let sendHerdrSession = """
        mutation ($computer: String, $paneId: String!, $text: String, $attachmentIds: [String!]) {
          SendAgentHerdrSession(computer: $computer, paneId: $paneId, text: $text, attachmentIds: $attachmentIds) { \(herdrSessionFields) }
        }
        """
    public static let interruptHerdrSession = """
        mutation ($computer: String, $paneId: String!, $expectedTurnId: String) {
          InterruptAgentHerdrSession(computer: $computer, paneId: $paneId, expectedTurnId: $expectedTurnId) { \(herdrSessionFields) }
        }
        """
    static let interruptHerdrSessionBeforeTurnID = """
        mutation ($computer: String, $paneId: String!) {
          InterruptAgentHerdrSession(computer: $computer, paneId: $paneId) { \(herdrSessionFields) }
        }
        """
    public static let pressHerdrKeys = """
        mutation ($computer: String, $paneId: String!, $keyNames: [String!]!, $shouldKeepColor: Boolean) {
          PressAgentHerdrKeys(computer: $computer, paneId: $paneId, keyNames: $keyNames, shouldKeepColor: $shouldKeepColor) {
            herdrSession { \(herdrSessionFields) } screenText
          }
        }
        """
    public static let focusHerdrSession = """
        mutation ($computer: String, $paneId: String!) {
          FocusAgentHerdrSession(computer: $computer, paneId: $paneId) { \(herdrSessionFields) }
        }
        """
    public static let watchHerdrSession = """
        mutation ($computer: String, $paneId: String!) {
          WatchAgentHerdrSession(computer: $computer, paneId: $paneId) { \(herdrSessionFields) }
        }
        """
    public static let openHerdrSession = """
        mutation ($computer: String, $directory: String, $codingAgentKind: String, $agentName: String, $shouldSkipPermissions: Boolean, $paneId: String) {
          OpenAgentHerdrSession(computer: $computer, directory: $directory, codingAgentKind: $codingAgentKind, agentName: $agentName, shouldSkipPermissions: $shouldSkipPermissions, paneId: $paneId) { \(herdrSessionFields) }
        }
        """
    public static let openCodingSession = """
        mutation ($project: String!, $computer: String, $directory: String, $codingAgentKind: String, $agentName: String, $shouldSkipPermissions: Boolean) {
          OpenCodingSession(project: $project, computer: $computer, directory: $directory, codingAgentKind: $codingAgentKind, agentName: $agentName, shouldSkipPermissions: $shouldSkipPermissions) { \(herdrSessionFields) }
        }
        """
    public static let closeHerdrSession = """
        mutation ($computer: String, $paneId: String!) {
          CloseAgentHerdrSession(computer: $computer, paneId: $paneId) { \(herdrSessionFields) }
        }
        """
}

extension Connection {
    private func executeHerdr<Answer: Decodable & Sendable>(
        _ document: String, variables: [String: JSONValue], as answer: Answer.Type
    ) async throws -> Answer {
        do {
            return try await execute(document, variables: variables, as: answer)
        } catch TeaNodeError.refused(let errorMessage)
            where errorMessage.contains("Cannot query field") && errorMessage.contains("currentTurnId")
        {
            return try await execute(
                document.replacingOccurrences(of: " currentTurnId", with: ""), variables: variables, as: answer)
        }
    }

    /// Every coding session on the person's computers, or on the one named.
    public func herdrSessions(computer: String? = nil) async throws -> HerdrList {
        struct Answer: Decodable, Sendable { let ListAgentHerdrSessions: HerdrList }
        var variables: [String: JSONValue] = [:]
        if let computer { variables["computer"] = .string(computer) }
        return try await executeHerdr(Documents.listHerdrSessions, variables: variables, as: Answer.self).ListAgentHerdrSessions
    }

    /// A page of the session's turns matching the optional filter, oldest first.
    /// beforeTurnId reads an older page behind a stable transcript position.
    public func readHerdrSession(
        computer: String, paneId: String, turnCount: Int, shouldIncludeToolDetail: Bool,
        offset: Int = 0, beforeTurnId: String? = nil, herdrTurnFilter: String? = nil
    ) async throws -> HerdrRead {
        struct Answer: Decodable, Sendable { let ReadAgentHerdrSession: HerdrRead }
        var variables: [String: JSONValue] = [
            "computer": .string(computer), "paneId": .string(paneId), "turnCount": .number(Double(turnCount)),
            "shouldIncludeToolDetail": .bool(shouldIncludeToolDetail),
        ]
        if offset > 0 { variables["offset"] = .number(Double(offset)) }
        if let beforeTurnId { variables["beforeTurnId"] = .string(beforeTurnId) }
        if let herdrTurnFilter { variables["herdrTurnFilter"] = .string(herdrTurnFilter) }
        let document = herdrTurnFilter == "files" ? Documents.readHerdrSessionFiles : Documents.readHerdrSession
        return try await executeHerdr(document, variables: variables, as: Answer.self).ReadAgentHerdrSession
    }

    /// A session's screen as it stands.
    public func readHerdrScreen(computer: String, paneId: String) async throws -> HerdrScreen {
        struct Answer: Decodable, Sendable { let ReadAgentHerdrScreen: HerdrScreen }
        return try await executeHerdr(
            Documents.readHerdrScreen, variables: ["computer": .string(computer), "paneId": .string(paneId), "shouldKeepColor": .bool(true)],
            as: Answer.self
        ).ReadAgentHerdrScreen
    }

    /// The agents a session started for its current request, as a flat
    /// list; HerdrSubagents.tree puts them under the agents that started
    /// them.
    public func readHerdrSubagents(computer: String, paneId: String) async throws -> HerdrSubagents {
        struct Answer: Decodable, Sendable { let ReadAgentHerdrSubagents: HerdrSubagents }
        return try await executeHerdr(
            Documents.readHerdrSubagents, variables: ["computer": .string(computer), "paneId": .string(paneId)], as: Answer.self
        ).ReadAgentHerdrSubagents
    }

    /// Types text into a session and presses enter, with files the person
    /// uploaded already (their ids) sent along.
    @discardableResult
    public func sendHerdrSession(computer: String, paneId: String, text: String, attachmentIds: [String] = []) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let SendAgentHerdrSession: HerdrSession }
        var variables: [String: JSONValue] = ["computer": .string(computer), "paneId": .string(paneId), "text": .string(text)]
        if !attachmentIds.isEmpty { variables["attachmentIds"] = .array(attachmentIds.map { .string($0) }) }
        return try await executeHerdr(Documents.sendHerdrSession, variables: variables, as: Answer.self).SendAgentHerdrSession
    }

    @discardableResult
    public func interruptHerdrSession(computer: String, paneId: String, expectedTurnId: String?) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let InterruptAgentHerdrSession: HerdrSession }
        var variables: [String: JSONValue] = ["computer": .string(computer), "paneId": .string(paneId)]
        if let expectedTurnId { variables["expectedTurnId"] = .string(expectedTurnId) }
        do {
            return try await executeHerdr(
                Documents.interruptHerdrSession, variables: variables, as: Answer.self
            ).InterruptAgentHerdrSession
        } catch TeaNodeError.refused(let errorMessage)
            where errorMessage.contains("expectedTurnId") &&
                (errorMessage.contains("Unknown argument") || errorMessage.contains("Unknown variable"))
        {
            variables.removeValue(forKey: "expectedTurnId")
            return try await executeHerdr(
                Documents.interruptHerdrSessionBeforeTurnID, variables: variables, as: Answer.self
            ).InterruptAgentHerdrSession
        }
    }

    public func pressHerdrKeys(computer: String, paneId: String, keyNames: [String]) async throws -> HerdrScreen {
        struct Answer: Decodable, Sendable { let PressAgentHerdrKeys: HerdrScreen }
        return try await executeHerdr(
            Documents.pressHerdrKeys,
            variables: ["computer": .string(computer), "paneId": .string(paneId), "keyNames": .array(keyNames.map { .string($0) }), "shouldKeepColor": .bool(true)],
            as: Answer.self
        ).PressAgentHerdrKeys
    }

    /// Brings a session's tab forward in herdr on its computer, so whoever
    /// sits there sees it.
    @discardableResult
    public func focusHerdrSession(computer: String, paneId: String) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let FocusAgentHerdrSession: HerdrSession }
        return try await executeHerdr(
            Documents.focusHerdrSession, variables: ["computer": .string(computer), "paneId": .string(paneId)], as: Answer.self
        ).FocusAgentHerdrSession
    }

    /// Wakes the person's main conversation when the session next finishes
    /// its turn.
    @discardableResult
    public func watchHerdrSession(computer: String, paneId: String) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let WatchAgentHerdrSession: HerdrSession }
        return try await executeHerdr(
            Documents.watchHerdrSession, variables: ["computer": .string(computer), "paneId": .string(paneId)], as: Answer.self
        ).WatchAgentHerdrSession
    }

    /// Starts a coding agent in a new pane. Given paneId it opens a new tab
    /// beside that pane, in its directory with its agent unless directory
    /// and codingAgentKind say otherwise; without it, directory and
    /// codingAgentKind say where and which.
    @discardableResult
    public func openHerdrSession(
        computer: String, paneId: String? = nil, directory: String? = nil, codingAgentKind: String? = nil, agentName: String? = nil,
        shouldSkipPermissions: Bool = false
    ) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let OpenAgentHerdrSession: HerdrSession }
        var variables: [String: JSONValue] = ["computer": .string(computer)]
        if let paneId { variables["paneId"] = .string(paneId) }
        if let directory { variables["directory"] = .string(directory) }
        if let codingAgentKind { variables["codingAgentKind"] = .string(codingAgentKind) }
        if let agentName { variables["agentName"] = .string(agentName) }
        if shouldSkipPermissions { variables["shouldSkipPermissions"] = .bool(true) }
        return try await executeHerdr(Documents.openHerdrSession, variables: variables, as: Answer.self).OpenAgentHerdrSession
    }

    /// Starts a coding agent for a project, beside its other sessions, and
    /// tells the project's lead.
    public func openCodingSession(
        projectId: String, computer: String, directory: String, codingAgentKind: String, agentName: String?, shouldSkipPermissions: Bool
    ) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let OpenCodingSession: HerdrSession }
        var variables: [String: JSONValue] = [
            "project": .string(projectId), "computer": .string(computer), "directory": .string(directory), "codingAgentKind": .string(codingAgentKind),
            "shouldSkipPermissions": .bool(shouldSkipPermissions),
        ]
        if let agentName { variables["agentName"] = .string(agentName) }
        return try await executeHerdr(Documents.openCodingSession, variables: variables, as: Answer.self).OpenCodingSession
    }

    /// Ends a session's coding agent and closes its pane; refused while it
    /// works.
    @discardableResult
    public func closeHerdrSession(computer: String, paneId: String) async throws -> HerdrSession {
        struct Answer: Decodable, Sendable { let CloseAgentHerdrSession: HerdrSession }
        return try await executeHerdr(
            Documents.closeHerdrSession, variables: ["computer": .string(computer), "paneId": .string(paneId)], as: Answer.self
        ).CloseAgentHerdrSession
    }
}
