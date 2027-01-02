import Foundation
#if canImport(SwiftUI)
    import Observation
#endif

/// The person's coding sessions as a team: the accounts they run on, the
/// computers, the projects with a lead, and the questions that wait. The same
/// operations as the dashboard's Coding page and the agent's team tool.

public struct CodingUsageSample: Decodable, Hashable, Sendable {
    public let observedAt: String
    public let usedPercent: Double
}

public struct CodingForecast: Decodable, Hashable, Sendable {
    public let observedAt: String
    public let projectedAt: String
    public let projectedPercent: Double
    public let isAverage: Bool
    public let isStale: Bool
    public let isWarning: Bool
    public let isFirst: Bool
    public let samples: [CodingUsageSample]?
}

public struct CodingLeadMessage: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let senderName: String
    public let messageText: String
    public let createdAt: String
    public let toldAt: String?
    public let isUrgent: Bool
}

/// CodingUsageWindow is how much of an account's allowance is used in one of
/// its windows, the week or some hours.
public struct CodingUsageWindow: Decodable, Hashable, Sendable {
    public let windowMinutes: Int
    public let usedPercent: Double
    public let resetsAt: String?
    /// The window began again since its use was last seen.
    public let hasReset: Bool
    public let forecast: CodingForecast?

    public var leftPercent: Int { Int((100 - usedPercent).rounded()) }
    public var isLong: Bool { windowMinutes >= 2 * 24 * 60 }
}

public struct CodingAccount: Decodable, Hashable, Sendable, Identifiable {
    public let accountKey: String
    public let codingAgentKind: String
    public let accountEmail: String
    public let organizationName: String?
    /// The plan exactly as its tool names it.
    public let planName: String
    public let computerNames: [String]
    public let sessionCount: Int
    public let usageWindows: [CodingUsageWindow]
    public let isUsageLow: Bool
    public let isUsedUp: Bool?
    public let usedUpUntil: String?

    public var id: String { accountKey }
    public var name: String { [CodingTeam.agentName(codingAgentKind), planName].filter { !$0.isEmpty }.joined(separator: " ") }

    public var recoveryAt: String? {
        let week = usageWindows.first(where: \.isLong)
        let short = usageWindows.first(where: { !$0.isLong })
        if isUsedUp == true, let usedUpUntil { return usedUpUntil }
        if let week, let short, !week.hasReset, !short.hasReset,
           week.usedPercent >= 100, short.usedPercent >= 100
        {
            guard let weekResetAt = week.resetsAt, let shortResetAt = short.resetsAt else {
                return week.resetsAt ?? short.resetsAt
            }
            return (ServerTime.date(weekResetAt) ?? .distantPast) >= (ServerTime.date(shortResetAt) ?? .distantPast)
                ? weekResetAt : shortResetAt
        }
        let isWeekLow = week.map { !$0.hasReset && $0.usedPercent >= 80 } ?? false
        let isShortLow = short.map { !$0.hasReset && $0.usedPercent >= 80 } ?? false
        if isWeekLow, !isShortLow || (week?.usedPercent ?? 0) > (short?.usedPercent ?? 0) { return week?.resetsAt }
        if isShortLow { return short?.resetsAt }
        return usedUpUntil ?? short?.resetsAt ?? week?.resetsAt
    }
}

public struct CodingDisk: Decodable, Hashable, Sendable {
    public let mountPath: String
    public let freeBytes: Double
    public let totalBytes: Double

    public var usedPercent: Int { Int((100 - 100 * freeBytes / max(1, totalBytes)).rounded()) }
}

public struct CodingComputerHealth: Decodable, Hashable, Sendable {
    public let loadAverage: Double?
    public let coreCount: Int
    public let cpuUsedPercent: Double?
    public let memoryUsedBytes: Double?
    public let memoryTotalBytes: Double?
    public let temperatureCelsius: Double?
    public let disks: [CodingDisk]
}

public struct CodingTeamComputer: Decodable, Hashable, Sendable, Identifiable {
    public let computerName: String
    public let sessionCount: Int
    public let isProgramTooOld: Bool
    public let isAnswering: Bool
    public let computerHealth: CodingComputerHealth?
    public let computerSamples: [CodingComputerSample]?

    public var id: String { computerName }
}

public struct CodingComputerSample: Decodable, Hashable, Sendable {
    public let sampledAt: String
    public let cpuUsedPercent: Double
}

/// CodingChange is a pull request or merge request a session named.
public struct CodingChange: Decodable, Hashable, Sendable {
    public let changeLabel: String
    public let changeUrl: String
}

/// CodingTeamSession is one session as the team shows it.
public struct CodingTeamSession: Decodable, Hashable, Sendable, Identifiable {
    public let computerName: String
    public let paneId: String
    public let paneName: String
    public let codingAgentKind: String
    /// "idle", "working", "asking" or "unknown".
    public let herdrSessionState: String
    public let repositoryUrl: String
    public let accountKey: String
    public let sessionName: String
    public let isLead: Bool
    public let goalText: String
    /// "active" while it works on its goal.
    public let codingGoalState: String
    public let goalReason: String
    public let lastAgentText: String
    public let lastAgentOpeningText: String?
    public let lastAgentTextAt: String?
    public let changes: [CodingChange]
    public let runningCommandCount: Int
    public let oldestCommandAt: String?
    public let runningSubagentCount: Int
    /// Why the session needs a look; empty when it does not.
    public let teamAttention: String
    /// How far it says it is with its work, from 0 to 1; nil when it has not
    /// said. `progressText` is where that is, in a few words.
    public let progressFraction: Double?
    public let progressText: String?
    /// Set while it retires: it is closed once it is done.
    public let retiringAssignmentId: String
    public let question: HerdrQuestion?

    public var id: String { "\(computerName)/\(paneId)" }
    public var codingAgentName: String { CodingTeam.agentName(codingAgentKind) }
    /// What its screen asks, in one line; empty when it asks nothing.
    public var questionHeadline: String {
        question?.codingQuestion(computer: computerName, paneId: paneId, codingAgentKind: codingAgentKind, sessionName: sessionName).headline ?? ""
    }
    /// Whether new work with a goal of its own would take the place of one.
    public var hasActiveGoal: Bool { codingGoalState == "active" && !goalText.isEmpty }
    /// Whether work has to say if it builds on what the session did before. A
    /// lead always keeps what it knows of its project.
    public var isWorkStartAsked: Bool { !isLead && !lastAgentText.isEmpty }
    public var openingText: String {
        if let lastAgentOpeningText, !lastAgentOpeningText.isEmpty { return lastAgentOpeningText }
        return lastAgentText.components(separatedBy: "\n\n").first ?? ""
    }
    /// Whether its goal is over, which the person can clear.
    public var isGoalToClear: Bool { ["goal_failed", "changes_merged"].contains(teamAttention) }
}

/// CodingFact is a figure the project's lead published, such as how long its
/// last test round took.
public struct CodingFact: Decodable, Hashable, Sendable {
    public let factLabel: String
    public let factValue: String
}

public struct CodingProject: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let projectName: String
    public let projectKey: String
    public let sessionMatches: [String]
    public let leadComputerName: String
    public let leadPaneId: String
    public let isLeadKeptRunning: Bool
    /// "lead", "session" or "nobody".
    public let questionAsker: String
    public let questionsShownMost: Int
    public let commonQuestions: [String]
    public let statusUpdateMinutes: Int
    public let leadMessageMinutes: Int?
    /// "ask" or "always_yes".
    public let commandPromptPolicy: String
    public let isAskingBeforeDelete: Bool
    public let isAskingBeforeSudoOrForcePush: Bool
    public let factRows: [CodingFact]
    public let progressFraction: Double?
    public let headlineText: String?
    public let projectSteps: [CodingProjectStep]?
    public let nextText: String?
    public let pictureAttachmentId: String?
    public let reportedAt: String?
}

public struct CodingProjectStep: Decodable, Hashable, Sendable {
    public let stepLabel: String
    public let stepState: String
}

public struct CodingChangeCounts: Decodable, Hashable, Sendable {
    public let mergedTodayCount: Int
    public let openCount: Int
    public let failingCount: Int
}

public struct CodingProjectActivity: Decodable, Hashable, Sendable {
    public let activityStartsAt: String
    public let activityStepMinutes: Int
    public let workingSessionCounts: [Double?]
    public let mergedAts: [String]
    public let mergedItems: [MergedItem]?

    public struct MergedItem: Decodable, Hashable, Sendable {
        public let itemLabel: String
        public let itemTitle: String
        public let itemUrl: String
        public let mergedAt: String
    }
}

public struct CodingProjectQuestion: Decodable, Hashable, Sendable, Identifiable {
    public struct Question: Decodable, Hashable, Sendable {
        public let id: String
        public let questionText: String
        public let questionDetail: String
        public let suggestedAnswer: String
        public let answerOptions: [String]
        public let isUrgent: Bool
        public let askerName: String
        public let askerComputerName: String
        public let createdAt: String
    }

    public let questionLabel: String
    public let projectName: String
    public let question: Question

    public var id: String { question.id }
    /// The answers offered: its options, or the one it suggests.
    public var answers: [String] {
        guard !question.suggestedAnswer.isEmpty else { return question.answerOptions }
        if question.answerOptions.contains(question.suggestedAnswer) { return question.answerOptions }
        return [question.suggestedAnswer] + question.answerOptions
    }
}

/// A notification puts a project under the question without a visit to that project.
public enum CodingQuestionRoute: Hashable, Sendable {
    case waiting
    case project(String)
    case notification(String)

    public var projectId: String? {
        switch self {
        case .waiting: nil
        case .project(let id), .notification(let id): id
        }
    }

    public enum AfterAnswer: Sendable {
        case stay, skipParent, close, returnToCoding
    }

    public func afterAnswer(isCurrent: Bool, hasMoreQuestions: Bool) -> AfterAnswer {
        guard isCurrent else { return .stay }
        switch self {
        case .project: return hasMoreQuestions ? .stay : .close
        case .waiting, .notification: return hasMoreQuestions ? .skipParent : .returnToCoding
        }
    }
}

#if canImport(SwiftUI)
    @Observable
#endif
@MainActor
public final class CodingQuestionReplyDraft {
    public var text = ""
    public var chosen: Set<Int> = []
    public var isShowingDetails = false
    public var isWriting = false
    public var isBusy = false

    public init() {}

    public func answered() {
        text = ""
        chosen = []
        isShowingDetails = false
        isWriting = false
    }
}

@MainActor
public final class CodingQuestionDrafts {
    public enum Key: Hashable {
        case project(String)
        case session(computer: String, paneId: String, fingerprint: String)
    }

    private var drafts: [Key: CodingQuestionReplyDraft] = [:]

    public init() {}

    public subscript(key: Key) -> CodingQuestionReplyDraft {
        if let draft = drafts[key] { return draft }
        let draft = CodingQuestionReplyDraft()
        drafts[key] = draft
        return draft
    }
}

public struct CodingQuestionPostponement: Sendable {
    private var deadlines: [String: Date] = [:]

    public init() {}

    public mutating func postpone(id: String, now: Date = .now) {
        deadlines[id] = now.addingTimeInterval(4 * 60 * 60)
    }

    public func isPostponed(id: String, now: Date = .now) -> Bool {
        (deadlines[id] ?? .distantPast) > now
    }
}

/// CodingProjectFolder is where sessions of a project work, on one computer.
public struct CodingProjectFolder: Decodable, Hashable, Sendable, Identifiable {
    public let computerName: String
    public let workingDirectory: String
    public let sessionCount: Int

    public var id: String { "\(computerName)/\(workingDirectory)" }
}

public struct CodingTeamProject: Decodable, Hashable, Sendable, Identifiable {
    public let project: CodingProject
    public let sessions: [CodingTeamSession]
    public let projectFolders: [CodingProjectFolder]
    public let isLeadMissing: Bool
    public let workingSessionCount: Int
    public let attentionCount: Int
    public let shownQuestions: [CodingProjectQuestion]
    public let laterQuestionCount: Int
    public let progressFraction: Double?
    public let progressChange: Double?
    public let changeSinceAt: String?
    public let isPaused: Bool?
    public let pausedUntil: String?
    public let changeCounts: CodingChangeCounts?
    public let pictureUrl: String?

    public var id: String { project.id }
    public var lead: CodingTeamSession? { sessions.first(where: \.isLead) }
    public var askingSessions: [CodingTeamSession] { sessions.filter { $0.question != nil } }
}

public struct CodingAssignment: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let computerName: String
    public let paneId: String
    public let paneName: String
    public let taskName: String
    public let goalText: String
    public let instructionText: String
    public let sourcePaneName: String
    /// "waiting_for_handoff", "waiting_for_idle", "sent", "failed", "canceled",
    /// "waiting_to_retire", "retired" or "retire_failed".
    public let assignmentStatus: String
    public let failureText: String

    public var sessionId: String { "\(computerName)/\(paneId)" }
    /// Whether it is not typed in yet, or could not be.
    public var isOpen: Bool { ["waiting_for_handoff", "waiting_for_idle", "failed", "retire_failed"].contains(assignmentStatus) }
    public var isFailed: Bool { ["failed", "retire_failed"].contains(assignmentStatus) }
    /// What the work is. A name alone does not say it.
    public var workText: String { [goalText, instructionText, taskName].first { !$0.isEmpty } ?? paneName }
}

/// CodingSuggestedProject is a repository several sessions of no project work on.
public struct CodingSuggestedProject: Decodable, Hashable, Sendable, Identifiable {
    public let projectName: String
    /// What puts its sessions in a project: one of its session matches.
    public let repositoryMatch: String
    public let sessionCount: Int

    public var id: String { repositoryMatch }
}

public struct CodingTeam: Decodable, Hashable, Sendable {
    public let observedAt: String
    public let accounts: [CodingAccount]
    public let computers: [CodingTeamComputer]
    public let projects: [CodingTeamProject]
    public let otherSessions: [CodingTeamSession]
    public let suggestedProjects: [CodingSuggestedProject]
    public let assignments: [CodingAssignment]

    public var visibleAccounts: [CodingAccount] {
        accounts.filter { !$0.usageWindows.isEmpty || $0.isUsedUp == true || $0.usedUpUntil != nil }
    }

    /// Every session, those of a project first.
    public var sessions: [CodingTeamSession] { projects.flatMap(\.sessions) + otherSessions }
    public var askingSessions: [CodingTeamSession] { sessions.filter { $0.question != nil } }
    public var shownQuestions: [CodingProjectQuestion] { projects.flatMap(\.shownQuestions) }
    public var laterQuestionCount: Int { projects.reduce(0) { $0 + $1.laterQuestionCount } }
    /// What the badge counts: the forms on screens and the questions shown.
    public var waitingCount: Int { askingSessions.count + shownQuestions.count }

    /// The coding agents TeaNode opens, in the order they are offered.
    public static let agentKinds = ["claude", "codex", "agy", "grok"]

    /// What a coding agent is called. One the app does not know keeps the name herdr has for it.
    public static func agentName(_ codingAgentKind: String) -> String {
        switch codingAgentKind {
        case "claude": "Claude Code"
        case "codex": "Codex"
        case "agy": "Antigravity"
        case "grok": "Grok"
        default: codingAgentKind
        }
    }

    /// The flag that starts a coding agent without asking before it acts.
    public static func skipPermissionsFlag(_ codingAgentKind: String) -> String {
        switch codingAgentKind {
        case "codex": "--yolo"
        case "grok": "--always-approve"
        default: "--dangerously-skip-permissions"
        }
    }
}

/// CodingWorkItem is one pull request, merge request or issue of a project.
public struct CodingWorkItem: Decodable, Hashable, Sendable, Identifiable {
    public let readyCommit: String?
    public let proofText: String?
    public var isReady: Bool { readyCommit?.isEmpty == false }
    public var shortReadyCommit: String { String((readyCommit ?? "").prefix(9)) }
    /// "merging", "open", "in_work", "not_started" or "merged".
    public let teamWorkState: String
    public let itemLabel: String
    public let itemTitle: String
    public let itemUrl: String
    public let isDraft: Bool
    public let hasConflict: Bool
    /// "passed", "failed", "running" or empty.
    public let changeChecksState: String
    public let updatedAt: String?
    public let mergedAt: String?
    public let sessionName: String

    public var id: String { itemUrl }

    /// When it was merged, or last changed while it is not.
    public var changedAt: String? { teamWorkState == "merged" ? mergedAt : updatedAt }
}

public struct CodingAccountChoice: Decodable, Hashable, Sendable {
    public let accountKey: String
    public let accountLabel: String
}

public struct CodingSuggestion: Decodable, Hashable, Sendable {
    public let suggestionId: String
    public let suggestionKind: String
    public let accountLabel: String
    public let targetAccountLabel: String
    public let computerName: String
    public let codingAgentKind: String
    public let sessionNames: [String]
    public let waitingNames: [String]
    public let pausedNames: [String]
    public let isUrgent: Bool
    public let isUsedUp: Bool
    public let projectedAt: String?
    public let resetsAt: String?
    public let targetResetsAt: String?
    public let workingCount: Int
    public let idleCount: Int
    public let openChangeCount: Int
    public let waitingCount: Int
    public let usedPercent: Double
    public let targetProjectedPercent: Double
    public let cpuUsedPercent: Double
    public let memoryUsedPercent: Double
    public let diskFreeGb: Double
}

public struct CodingProjectRead: Decodable, Hashable, Sendable {
    public let suggestions: [CodingSuggestion]?
    public let accountChoices: [CodingAccountChoice]?
    public let allowedAccountKeys: [String]?
    public let freshStartNotice: String?
    public var visibleSuggestions: [CodingSuggestion] {
        (suggestions ?? []).filter { $0.suggestionKind != "none" }
    }

    public func items(in group: String) -> [CodingWorkItem] {
        workItems.filter { $0.isReady ? group == "ready" : $0.teamWorkState == group }
    }

    public let teamProject: CodingTeamProject
    public let sinceAt: String
    public let workItems: [CodingWorkItem]
    public let workFailures: [String]
    public let isWorkTruncated: Bool
    public let metGoalSessionNames: [String]
    public let answeredPromptCount: Int
    public let leadWaitingCount: Int?
    public let activity: CodingProjectActivity?
}

public struct CodingPrompt: Decodable, Hashable, Sendable {
    public let computerName: String
    public let paneName: String
    public let promptText: String
    public let createdAt: String
}

public struct CodingPromptPage: Decodable, Hashable, Sendable {
    public let totalCount: Int
    public let prompts: [CodingPrompt]
}

/// CodingProjectChange is what of a project is saved: only what is set.
public struct CodingProjectChange: Hashable, Sendable {
    public var projectName: String?
    public var projectKey: String?
    public var sessionMatches: [String]?
    public var leadComputerName: String?
    public var leadPaneId: String?
    public var isLeadKeptRunning: Bool?
    public var questionAsker: String?
    public var questionsShownMost: Int?
    public var commonQuestions: [String]?
    public var statusUpdateMinutes: Int?
    public var allowedAccountKeys: [String]?
    public var leadMessageMinutes: Int?
    public var commandPromptPolicy: String?
    public var isAskingBeforeDelete: Bool?
    public var isAskingBeforeSudoOrForcePush: Bool?

    public init() {}

    /// The variables of a save of the project named, or of a new one.
    func variables(projectId: String?) -> [String: JSONValue] {
        var variables: [String: JSONValue] = [:]
        variables["project"] = projectId.map { .string($0) }
        variables["projectName"] = projectName.map { .string($0) }
        variables["projectKey"] = projectKey.map { .string($0) }
        variables["sessionMatches"] = sessionMatches.map { .array($0.map { .string($0) }) }
        variables["leadComputer"] = leadComputerName.map { .string($0) }
        variables["leadPane"] = leadPaneId.map { .string($0) }
        variables["isLeadKeptRunning"] = isLeadKeptRunning.map { .bool($0) }
        variables["questionAsker"] = questionAsker.map { .string($0) }
        variables["questionsShownMost"] = questionsShownMost.map { .number(Double($0)) }
        variables["commonQuestions"] = commonQuestions.map { .array($0.map { .string($0) }) }
        variables["allowedAccountKeys"] = allowedAccountKeys.map { .array($0.map { .string($0) }) }
        variables["leadMessageMinutes"] = leadMessageMinutes.map { .number(Double($0)) }
        variables["statusUpdateMinutes"] = statusUpdateMinutes.map { .number(Double($0)) }
        variables["commandPromptPolicy"] = commandPromptPolicy.map { .string($0) }
        variables["isAskingBeforeDelete"] = isAskingBeforeDelete.map { .bool($0) }
        variables["isAskingBeforeSudoOrForcePush"] = isAskingBeforeSudoOrForcePush.map { .bool($0) }
        return variables
    }
}

/// CodingWorkStart is how a session begins on work, after what it did before.
public enum CodingWorkStart: String, Hashable, Sendable {
    /// Its conversation is cleared first, and it remembers nothing.
    case fresh
    /// The work builds on what it just did.
    case `continue`
}

/// CodingWork is work given to a session: its name, its goal, what to do, and
/// the session it is taken over from.
public struct CodingWork: Hashable, Sendable {
    public var taskName = ""
    public var goalText = ""
    public var instructionText = ""
    public var isGoalCleared = false
    public var shouldReplaceGoal = false
    /// Nil for a session that had done nothing yet.
    public var codingWorkStart: CodingWorkStart?
    public var sourceComputerName = ""
    public var sourcePaneId = ""

    public init() {}

    func variables(computerName: String, paneId: String) -> [String: JSONValue] {
        var variables: [String: JSONValue] = ["computer": .string(computerName), "pane": .string(paneId)]
        if !taskName.isEmpty { variables["taskName"] = .string(taskName) }
        if !goalText.isEmpty { variables["goalText"] = .string(goalText) }
        if !instructionText.isEmpty { variables["instructionText"] = .string(instructionText) }
        if isGoalCleared { variables["isGoalCleared"] = .bool(true) }
        if shouldReplaceGoal { variables["shouldReplaceGoal"] = .bool(true) }
        if let codingWorkStart { variables["codingWorkStart"] = .string(codingWorkStart.rawValue) }
        if !sourcePaneId.isEmpty {
            variables["fromComputer"] = .string(sourceComputerName)
            variables["fromPane"] = .string(sourcePaneId)
        }
        return variables
    }
}

extension Documents {
    private static let codingProjectFields = """
        id projectName projectKey sessionMatches leadComputerName leadPaneId isLeadKeptRunning questionAsker questionsShownMost commonQuestions
        statusUpdateMinutes leadMessageMinutes commandPromptPolicy isAskingBeforeDelete isAskingBeforeSudoOrForcePush factRows { factLabel factValue }
        progressFraction headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt
        """
    private static let codingTeamSessionFields = """
        computerName paneId paneName codingAgentKind herdrSessionState repositoryUrl accountKey sessionName isLead goalText codingGoalState goalReason lastAgentText lastAgentOpeningText lastAgentTextAt
        changes { changeLabel changeUrl } runningCommandCount oldestCommandAt runningSubagentCount teamAttention progressFraction progressText retiringAssignmentId
        question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript options { optionNumber optionLabel optionDescription herdrOptionKind } }
        """
    private static let codingQuestionFields = """
        questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent askerName askerComputerName createdAt }
        """
    private static let codingTeamProjectFields = """
        project { \(codingProjectFields) } sessions { \(codingTeamSessionFields) } projectFolders { computerName workingDirectory sessionCount } isLeadMissing workingSessionCount attentionCount
        shownQuestions { \(codingQuestionFields) } laterQuestionCount
        progressFraction progressChange changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl
        """
    private static let codingAssignmentFields = """
        id computerName paneId paneName taskName goalText instructionText sourcePaneName assignmentStatus failureText
        """
    public static let getCodingAccount = """
        query ($accountKey: String!) {
          GetCodingAccount(accountKey: $accountKey) {
            accountKey codingAgentKind accountEmail organizationName planName computerNames sessionCount usageWindows { windowMinutes usedPercent resetsAt hasReset forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst samples { observedAt usedPercent } } } isUsageLow isUsedUp usedUpUntil
          }
        }
        """
    public static let getCodingTeam = """
        query {
          GetCodingTeam {
            observedAt
            accounts { accountKey codingAgentKind accountEmail organizationName planName computerNames sessionCount usageWindows { windowMinutes usedPercent resetsAt hasReset forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst } } isUsageLow isUsedUp usedUpUntil }
            computers { computerName sessionCount isProgramTooOld isAnswering computerHealth { loadAverage coreCount cpuUsedPercent memoryUsedBytes memoryTotalBytes temperatureCelsius disks { mountPath freeBytes totalBytes } } computerSamples { sampledAt cpuUsedPercent } }
            projects { \(codingTeamProjectFields) } otherSessions { \(codingTeamSessionFields) }
            suggestedProjects { projectName repositoryMatch sessionCount } assignments { \(codingAssignmentFields) }
          }
        }
        """
    public static let applyCodingSuggestion = """
        mutation ($project: String!, $suggestionId: String!, $isDismissed: Boolean!) {
          ApplyCodingSuggestion(project: $project, suggestionId: $suggestionId, isDismissed: $isDismissed)
        }
        """
    public static let freshStartCodingLead = """
        mutation ($project: String!, $noteText: String!) {
          FreshStartCodingLead(project: $project, noteText: $noteText)
        }
        """
    public static let getCodingProject = """
        query ($project: String!, $since: DateTime, $isKeptWorkEnough: Boolean) {
          GetCodingProject(project: $project, since: $since, isKeptWorkEnough: $isKeptWorkEnough) {
            teamProject { \(codingTeamProjectFields) } sinceAt
            workItems { readyCommit proofText teamWorkState itemLabel itemTitle itemUrl isDraft hasConflict changeChecksState updatedAt mergedAt sessionName }
            workFailures isWorkTruncated metGoalSessionNames answeredPromptCount leadWaitingCount accountChoices { accountKey accountLabel } allowedAccountKeys freshStartNotice suggestions { suggestionId suggestionKind accountLabel targetAccountLabel computerName codingAgentKind sessionNames waitingNames pausedNames isUrgent isUsedUp projectedAt resetsAt targetResetsAt workingCount idleCount openChangeCount waitingCount usedPercent targetProjectedPercent cpuUsedPercent memoryUsedPercent diskFreeGb }
            activity { activityStartsAt activityStepMinutes workingSessionCounts mergedAts mergedItems { itemLabel itemTitle itemUrl mergedAt } }
          }
        }
        """
    private static func withoutProjectStatusFields(_ document: String) -> String {
        document
            .replacingOccurrences(of: ", $isKeptWorkEnough: Boolean", with: "")
            .replacingOccurrences(of: ", isKeptWorkEnough: $isKeptWorkEnough", with: "")
            .replacingOccurrences(of: " forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst }", with: "")
            .replacingOccurrences(of: " accountChoices { accountKey accountLabel } allowedAccountKeys freshStartNotice suggestions { suggestionId suggestionKind accountLabel targetAccountLabel computerName codingAgentKind sessionNames waitingNames pausedNames isUrgent isUsedUp projectedAt resetsAt targetResetsAt workingCount idleCount openChangeCount waitingCount usedPercent targetProjectedPercent cpuUsedPercent memoryUsedPercent diskFreeGb }", with: "")
            .replacingOccurrences(of: " readyCommit proofText", with: "")
            .replacingOccurrences(of: " leadWaitingCount", with: "")
            .replacingOccurrences(of: " leadMessageMinutes", with: "")
            .replacingOccurrences(of: " lastAgentOpeningText", with: "")
            .replacingOccurrences(of: "progressFraction headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt", with: "")
            .replacingOccurrences(of: "progressFraction progressChange changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl", with: "")
            .replacingOccurrences(of: " isUsedUp usedUpUntil", with: "")
            .replacingOccurrences(of: " organizationName", with: "")
            .replacingOccurrences(of: " computerSamples { sampledAt cpuUsedPercent }", with: "")
            .replacingOccurrences(of: "activity { activityStartsAt activityStepMinutes workingSessionCounts mergedAts }", with: "")
    }
    public static let getCodingTeamBeforeStatus = withoutProjectStatusFields(getCodingTeam)
    public static let getCodingProjectBeforeMergedItems = getCodingProject.replacingOccurrences(of: " mergedItems { itemLabel itemTitle itemUrl mergedAt }", with: "")
    public static let getCodingProjectBeforeStatus = withoutProjectStatusFields(getCodingProjectBeforeMergedItems)
    public static let codingLeadMessages = """
        query ($project: String!) {
          GetCodingProject(project: $project, isKeptWorkEnough: true) {
            leadMessages { id senderName messageText createdAt toldAt isUrgent }
          }
        }
        """
    public static let listCodingPrompts = """
        query ($project: String!, $limit: Int, $offset: Int) {
          ListCodingPrompts(project: $project, limit: $limit, offset: $offset) { totalCount prompts { computerName paneName promptText createdAt } }
        }
        """
    public static let saveCodingProject = """
        mutation ($project: String, $projectName: String, $projectKey: String, $sessionMatches: [String!], $leadComputer: String, $leadPane: String, $isLeadKeptRunning: Boolean, $questionAsker: String, $questionsShownMost: Int, $commonQuestions: [String!], $statusUpdateMinutes: Int, $leadMessageMinutes: Int, $allowedAccountKeys: [String!], $commandPromptPolicy: String, $isAskingBeforeDelete: Boolean, $isAskingBeforeSudoOrForcePush: Boolean) {
          SaveCodingProject(project: $project, projectName: $projectName, projectKey: $projectKey, sessionMatches: $sessionMatches, leadComputer: $leadComputer, leadPane: $leadPane, isLeadKeptRunning: $isLeadKeptRunning, questionAsker: $questionAsker, questionsShownMost: $questionsShownMost, commonQuestions: $commonQuestions, statusUpdateMinutes: $statusUpdateMinutes, leadMessageMinutes: $leadMessageMinutes, allowedAccountKeys: $allowedAccountKeys, commandPromptPolicy: $commandPromptPolicy, isAskingBeforeDelete: $isAskingBeforeDelete, isAskingBeforeSudoOrForcePush: $isAskingBeforeSudoOrForcePush) { \(codingProjectFields) }
        }
        """
    public static let deleteCodingProject = "mutation ($project: String!) { DeleteCodingProject(project: $project) }"
    public static let orderCodingProjects = "mutation ($projects: [String!]!) { OrderCodingProjects(projects: $projects) { id } }"
    public static let markCodingProjectLooked = "mutation ($project: String!) { MarkCodingProjectLooked(project: $project) }"
    public static let answerCodingProjectQuestion = """
        mutation ($question: String!, $answerText: String!) { AnswerCodingQuestion(question: $question, answerText: $answerText) { deliveryText } }
        """
    public static let postponeCodingQuestion = """
        mutation ($question: String!) { PostponeCodingQuestion(question: $question) { deliveryText } }
        """
    public static let assignCodingWork = """
        mutation ($computer: String, $pane: String!, $taskName: String, $goalText: String, $instructionText: String, $isGoalCleared: Boolean, $shouldReplaceGoal: Boolean, $codingWorkStart: String, $fromComputer: String, $fromPane: String) {
          AssignCodingWork(computer: $computer, pane: $pane, taskName: $taskName, goalText: $goalText, instructionText: $instructionText, isGoalCleared: $isGoalCleared, shouldReplaceGoal: $shouldReplaceGoal, codingWorkStart: $codingWorkStart, fromComputer: $fromComputer, fromPane: $fromPane) { \(codingAssignmentFields) }
        }
        """
    public static let assignCodingWorkBeforeWorkStart =
        assignCodingWork
        .replacingOccurrences(of: ", $codingWorkStart: String", with: "")
        .replacingOccurrences(of: ", codingWorkStart: $codingWorkStart", with: "")
    public static let retireCodingSession = """
        mutation ($computer: String, $pane: String!) { RetireCodingSession(computer: $computer, pane: $pane) { id } }
        """
    public static let cancelCodingAssignment = """
        mutation ($assignmentId: String!) { CancelCodingAssignment(assignmentId: $assignmentId) { id } }
        """
    public static let askCodingLead = """
        mutation ($project: String!, $text: String!) { AskCodingLead(project: $project, text: $text) { herdrSessionState } }
        """
}

extension Connection {
    public func codingAccount(accountKey: String) async throws -> CodingAccount {
        struct Answer: Decodable, Sendable { let GetCodingAccount: CodingAccount }
        return try await execute(Documents.getCodingAccount, variables: ["accountKey": .string(accountKey)], as: Answer.self).GetCodingAccount
    }

    public func codingTeam() async throws -> CodingTeam {
        struct Answer: Decodable, Sendable { let GetCodingTeam: CodingTeam }
        do {
            return try await execute(Documents.getCodingTeam, variables: [:], as: Answer.self).GetCodingTeam
        } catch TeaNodeError.refused(let errorMessage) where errorMessage.contains("Cannot query field") {
            return try await execute(Documents.getCodingTeamBeforeStatus, variables: [:], as: Answer.self).GetCodingTeam
        }
    }

    public func applyCodingSuggestion(projectId: String, suggestionId: String, isDismissed: Bool) async throws -> Bool {
        struct Answer: Decodable, Sendable { let ApplyCodingSuggestion: Bool }
        return try await execute(Documents.applyCodingSuggestion, variables: [
            "project": .string(projectId), "suggestionId": .string(suggestionId), "isDismissed": .bool(isDismissed),
        ], as: Answer.self).ApplyCodingSuggestion
    }

    public func freshStartCodingLead(projectId: String, noteText: String) async throws -> String {
        struct Answer: Decodable, Sendable { let FreshStartCodingLead: String }
        return try await execute(Documents.freshStartCodingLead, variables: [
            "project": .string(projectId), "noteText": .string(noteText),
        ], as: Answer.self).FreshStartCodingLead
    }

    /// A project with what happened since the moment given, or without one
    /// since the person last looked.
    public func codingProject(id: String, since: String?, isKeptWorkEnough: Bool = false) async throws -> CodingProjectRead {
        struct Answer: Decodable, Sendable { let GetCodingProject: CodingProjectRead }
        var variables: [String: JSONValue] = ["project": .string(id)]
        if let since { variables["since"] = .string(since) }
        variables["isKeptWorkEnough"] = .bool(isKeptWorkEnough)
        do {
            return try await execute(Documents.getCodingProject, variables: variables, as: Answer.self).GetCodingProject
        } catch TeaNodeError.refused(let errorMessage) where errorMessage.contains("Cannot query field") || errorMessage.contains("Unknown argument") {
            if errorMessage.contains("mergedItems") {
                return try await execute(Documents.getCodingProjectBeforeMergedItems, variables: variables, as: Answer.self).GetCodingProject
            }
            variables.removeValue(forKey: "isKeptWorkEnough")
            return try await execute(Documents.getCodingProjectBeforeStatus, variables: variables, as: Answer.self).GetCodingProject
        }
    }

    public func codingLeadMessages(projectId: String) async throws -> [CodingLeadMessage] {
        struct Inbox: Decodable, Sendable { let leadMessages: [CodingLeadMessage] }
        struct Answer: Decodable, Sendable { let GetCodingProject: Inbox }
        return try await execute(Documents.codingLeadMessages, variables: ["project": .string(projectId)], as: Answer.self).GetCodingProject.leadMessages
    }

    public func markCodingProjectLooked(id: String) async throws {
        struct Answer: Decodable, Sendable { let MarkCodingProjectLooked: Bool }
        _ = try await execute(Documents.markCodingProjectLooked, variables: ["project": .string(id)], as: Answer.self)
    }

    /// The commands TeaNode allowed by itself in a project, newest first.
    public func codingPrompts(projectId: String, limit: Int, offset: Int) async throws -> CodingPromptPage {
        struct Answer: Decodable, Sendable { let ListCodingPrompts: CodingPromptPage }
        return try await execute(
            Documents.listCodingPrompts,
            variables: ["project": .string(projectId), "limit": .number(Double(limit)), "offset": .number(Double(offset))], as: Answer.self
        ).ListCodingPrompts
    }

    /// Saves what the change sets of the project named, or a new project.
    @discardableResult
    public func saveCodingProject(id: String?, change: CodingProjectChange) async throws -> CodingProject {
        struct Answer: Decodable, Sendable { let SaveCodingProject: CodingProject }
        return try await execute(Documents.saveCodingProject, variables: change.variables(projectId: id), as: Answer.self).SaveCodingProject
    }

    public func deleteCodingProject(id: String) async throws {
        struct Answer: Decodable, Sendable { let DeleteCodingProject: Bool }
        _ = try await execute(Documents.deleteCodingProject, variables: ["project": .string(id)], as: Answer.self)
    }

    public func orderCodingProjects(ids: [String]) async throws {
        struct Ordered: Decodable, Sendable { let id: String }
        struct Answer: Decodable, Sendable { let OrderCodingProjects: [Ordered] }
        _ = try await execute(Documents.orderCodingProjects, variables: ["projects": .array(ids.map { .string($0) })], as: Answer.self)
    }

    /// Answers a project's question, and says how the answer reached who asked.
    public func answerCodingProjectQuestion(id: String, answerText: String) async throws -> String {
        struct Result: Decodable, Sendable { let deliveryText: String }
        struct Answer: Decodable, Sendable { let AnswerCodingQuestion: Result }
        return try await execute(
            Documents.answerCodingProjectQuestion, variables: ["question": .string(id), "answerText": .string(answerText)], as: Answer.self
        ).AnswerCodingQuestion.deliveryText
    }

    public func postponeCodingQuestion(id: String) async throws {
        struct Result: Decodable, Sendable { let deliveryText: String }
        struct Answer: Decodable, Sendable { let PostponeCodingQuestion: Result }
        _ = try await execute(Documents.postponeCodingQuestion, variables: ["question": .string(id)], as: Answer.self)
    }

    @discardableResult
    public func assignCodingWork(computerName: String, paneId: String, work: CodingWork) async throws -> CodingAssignment {
        struct Answer: Decodable, Sendable { let AssignCodingWork: CodingAssignment }
        var variables = work.variables(computerName: computerName, paneId: paneId)
        do {
            return try await execute(Documents.assignCodingWork, variables: variables, as: Answer.self).AssignCodingWork
        } catch TeaNodeError.refused(let errorMessage) where errorMessage.contains("Unknown argument") && work.codingWorkStart != .fresh {
            // An older server always goes on with the conversation.
            variables.removeValue(forKey: "codingWorkStart")
            return try await execute(Documents.assignCodingWorkBeforeWorkStart, variables: variables, as: Answer.self).AssignCodingWork
        }
    }

    /// Closes a session once it is done with what it does.
    public func retireCodingSession(computerName: String, paneId: String) async throws {
        struct Retiring: Decodable, Sendable { let id: String }
        struct Answer: Decodable, Sendable { let RetireCodingSession: Retiring }
        _ = try await execute(Documents.retireCodingSession, variables: ["computer": .string(computerName), "pane": .string(paneId)], as: Answer.self)
    }

    public func cancelCodingAssignment(id: String) async throws {
        struct Canceled: Decodable, Sendable { let id: String }
        struct Answer: Decodable, Sendable { let CancelCodingAssignment: Canceled }
        _ = try await execute(Documents.cancelCodingAssignment, variables: ["assignmentId": .string(id)], as: Answer.self)
    }

    /// Types a question into the project's lead, and says what it was doing.
    public func askCodingLead(projectId: String, text: String) async throws -> String {
        struct Result: Decodable, Sendable { let herdrSessionState: String }
        struct Answer: Decodable, Sendable { let AskCodingLead: Result }
        return try await execute(
            Documents.askCodingLead, variables: ["project": .string(projectId), "text": .string(text)], as: Answer.self
        ).AskCodingLead.herdrSessionState
    }
}
