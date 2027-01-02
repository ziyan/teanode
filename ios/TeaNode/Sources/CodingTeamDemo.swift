#if DEBUG
    import Foundation
    import TeaNodeKit

    private final class CodingProjectLookState: @unchecked Sendable {
        static let shared = CodingProjectLookState()
        private let lock = NSLock()
        private var hasLooked = false

        func markLooked() {
            lock.lock()
            hasLooked = true
            lock.unlock()
        }

        var isLooked: Bool {
            lock.lock()
            defer { lock.unlock() }
            return hasLooked
        }
    }

    // The invented team that the screenshots of the Coding tab photograph
    // (`-TeaNodeDemo -TeaNodeTab coding -TeaNodeScreen coding-team`). Changes
    // are answered, but nothing is kept: each read starts from these.

    extension CodingTeamRoute {
        /// The screen a screenshot asks for, nil when it is not one of these.
        static func demo(_ screen: String?) -> CodingTeamRoute? {
            switch screen {
            case "coding-project", "coding-suggestions", "coding-project-activity", "coding-project-activity-selected", "coding-project-lead", "coding-project-work", "coding-project-sessions", "coding-project-loading", "coding-project-return": .project("garden")
            case "coding-agents": .agents("garden")
            case "coding-waiting": .waiting
            case "coding-question", "coding-draft": .questions(.waiting, firstId: nil)
            case "coding-inbox": .leadMessages("garden")
            case "coding-forecast": .forecast("claude-laptop")
            case "coding-accounts": .accounts
            case "coding-computers": .computers
            case "coding-prompts": .prompts("garden")
            default: nil
            }
        }
    }

    extension CodingTeamSheet {
        static func demo(_ screen: String?, team: CodingTeam) -> CodingTeamSheet? {
            switch screen {
            case "coding-assign": .assign(CodingAssignStart())
            case "coding-handoff":
                .assign(
                    CodingAssignStart(
                        isHandoff: true, targetSessionId: team.sessions.first(where: \.isWorkStartAsked)?.id ?? "", account: team.visibleAccounts.first))
            case "coding-project-open": team.projects.first.map(CodingTeamSheet.open)
            case "coding-fresh-start": .freshStart("garden", "Claude Code can leave background commands running after /clear. Include how to find them in the note.", "claude")
            case "coding-project-settings": .project(team.projects.first?.project)
            case "coding-project-suggested": team.suggestedProjects.first.map(CodingTeamSheet.suggested)
            case "coding-order": .order
            case "coding-next": .next(team.assignments)
            default: nil
            }
        }
    }

    extension DemoServer {
        private static func ago(_ minutes: Int) -> String {
            ISO8601DateFormatter().string(from: Date().addingTimeInterval(Double(-minutes * 60)))
        }

        private static func teamSession(
            _ computerName: String, _ paneId: String, _ sessionName: String, paneName: String, kind: String = "claude", state: String,
            isLead: Bool = false, goal: String = "", reason: String = "", said: String = "", changes: [Int] = [], commands: Int = 0,
            agents: Int = 0, attention: String = "", progress: (Double, String)? = nil, question: [String: Any]? = nil
        ) -> [String: Any] {
            [
                "computerName": computerName, "paneId": paneId, "paneName": paneName, "codingAgentKind": kind, "herdrSessionState": state,
                "repositoryUrl": "https://github.com/example/\(isLead ? "website" : "notes")", "accountKey": "\(kind)-\(computerName)",
                "sessionName": sessionName, "isLead": isLead, "goalText": goal, "codingGoalState": goal.isEmpty ? "" : "active",
                "goalReason": reason, "lastAgentText": said, "lastAgentOpeningText": said.components(separatedBy: "\n\n").first ?? "", "lastAgentTextAt": ago(4),
                "changes": changes.map { ["changeLabel": "#\($0)", "changeUrl": "https://github.com/example/website/pull/\($0)"] },
                "runningCommandCount": commands, "oldestCommandAt": commands > 0 ? ago(12) as Any : NSNull(), "runningSubagentCount": agents,
                "teamAttention": attention, "progressFraction": progress?.0 ?? NSNull(), "progressText": progress?.1 ?? "", "retiringAssignmentId": sessionName == "Tag the notes" ? "assignment-2" : "",
                "question": question ?? NSNull(),
            ]
        }

        private static func teamProjectRecord(
            _ projectId: String, _ projectName: String, key: String, lead: (String, String)?, asker: String, shownMost: Int, facts: [(String, String)] = []
        ) -> [String: Any] {
            var record: [String: Any] = [
                "id": projectId, "projectName": projectName, "projectKey": key, "sessionMatches": ["github.com/example/\(projectId)"],
                "leadComputerName": lead?.0 ?? "", "leadPaneId": lead?.1 ?? "", "isLeadKeptRunning": lead != nil, "questionAsker": asker,
                "questionsShownMost": shownMost, "commonQuestions": ["What's left?", "What is in the next release?", "Does anything need me?"],
                "statusUpdateMinutes": 60, "commandPromptPolicy": "ask", "isAskingBeforeDelete": true, "isAskingBeforeSudoOrForcePush": true,
                "factRows": facts.map { ["factLabel": $0.0, "factValue": $0.1] },
            ]
            if projectId == "garden" {
                record["progressFraction"] = 0.6
                record["headlineText"] = "Paths are laid. The greenhouse is moving, and the gate waits for you."
                record["projectSteps"] = [
                    ["stepLabel": "Paths", "stepState": "done"], ["stepLabel": "Pond", "stepState": "done"],
                    ["stepLabel": "Gate", "stepState": "waiting_for_person"], ["stepLabel": "Greenhouse", "stepState": "in_progress"],
                    ["stepLabel": "Lights", "stepState": "not_started"],
                ]
                record["nextText"] = "the lights, about 2 h"
                record["pictureAttachmentId"] = "demo-garden-picture"
            } else if projectId == "workshop" {
                record["progressFraction"] = 0.72
                record["headlineText"] = "The second bench waits for a test."
                record["projectSteps"] = [
                    ["stepLabel": "First bench", "stepState": "done"], ["stepLabel": "Second bench", "stepState": "in_progress"],
                    ["stepLabel": "Saw", "stepState": "not_started"],
                ]
                record["nextText"] = "the second bench test"
            }
            return record
        }

        private static func teamQuestion(
            _ questionId: String, label: String, project: String, _ text: String, detail: String = "", suggested: String = "",
            options: [String] = [], isUrgent: Bool = false, asker: String, minutesAgo: Int
        ) -> [String: Any] {
            [
                "questionLabel": label, "projectName": project,
                "question": [
                    "id": questionId, "questionText": text, "questionDetail": detail, "suggestedAnswer": suggested, "answerOptions": options,
                    "isUrgent": isUrgent, "askerName": asker, "askerComputerName": "laptop", "createdAt": ago(minutesAgo),
                ] as [String: Any],
            ]
        }

        private static var teamProjects: [[String: Any]] {
            let form: [String: Any] = [
                "questionFingerprint": "fingerprint-style", "herdrQuestionKind": "question", "questionText": "Which style should the new footer link use?",
                "isMultipleChoice": false, "isFromTranscript": false,
                "options": [
                    ["optionNumber": 1, "optionLabel": "Plain text link", "optionDescription": "", "herdrOptionKind": "choice"] as [String: Any]
                ],
            ]
            // Values of their own: one literal takes the compiler too long.
            var sessions: [[String: Any]] = [
                teamSession(
                    "laptop", "p1", "Releases and reviews", paneName: "website, tab 1", state: "working", isLead: true,
                    said: "The next release carries [#214](https://github.com/example/website/pull/214) and [#216](https://github.com/example/website/pull/216). It goes out once the checks pass.",
                    changes: [214, 216], commands: 1, agents: 4, progress: (0.6, "Waiting for the checks")),
                teamSession(
                    "laptop", "p2", "Footer links", paneName: "website, tab 2", state: "asking", goal: "The footer lists the contact page",
                    changes: [219], attention: "asking", question: form),
                teamSession(
                    "laptop", "p3", "Price table", paneName: "website, tab 3", kind: "codex", state: "idle",
                    goal: "The price table sorts by month", reason: "the sort needs a column that is not there", attention: "goal_failed"),
            ]
            // Several at work at once, each with a row in the project's card.
            if screen == "coding-team-busy" {
                sessions += [
                    teamSession("laptop", "p6", "Seed list", paneName: "website, tab 4", state: "working", said: "Half of the seeds are listed."),
                    teamSession("laptop", "p7", "Watering plan", paneName: "website, tab 5", state: "working", said: "The plan covers May."),
                ]
            }
            let questions: [[String: Any]] = [
                teamQuestion(
                    "question-1", label: "GAR-12", project: "Garden", "Keep the old gate, or order a new one?",
                    detail: screen == "coding-reply-refresh" ? "Checked at \(Date.now.formatted(date: .omitted, time: .standard))" : "",
                    suggested: "Order a new one", options: ["Order a new one", "Keep it"], isUrgent: true,
                    asker: "Releases and reviews", minutesAgo: 25),
                teamQuestion(
                    "question-2", label: "GAR-13", project: "Garden", "Paint the fence green?",
                    suggested: "Yes", asker: "Releases and reviews", minutesAgo: 140),
            ]
            let garden: [String: Any] = [
                "project": teamProjectRecord(
                    "garden", "Garden", key: "GAR", lead: ("laptop", "p1"), asker: "lead", shownMost: 3,
                    facts: isLeadShot ? [] : [("Last release", "Tuesday, 14:10"), ("Test run", "3 min 20 s")]),
                "sessions": sessions,
                "projectFolders": [
                    ["computerName": "laptop", "workingDirectory": "~/src/website", "sessionCount": 3] as [String: Any],
                    ["computerName": "desk", "workingDirectory": "~/src/website", "sessionCount": 1],
                ],
                "isLeadMissing": false, "workingSessionCount": 1, "attentionCount": 2,
                "progressFraction": 0.6, "progressChange": 0.18, "changeSinceAt": ago(70), "isPaused": false, "pausedUntil": NSNull(),
                "changeCounts": ["mergedTodayCount": 4, "openCount": 2, "failingCount": 1],
                "pictureUrl": "/api/v1/feed/items/feed-project-status/media/m1",
                "shownQuestions": isLeadShot ? [] : questions,
                "laterQuestionCount": isLeadShot ? 0 : 4,
            ]
            let kitchen: [String: Any] = [
                "project": teamProjectRecord("kitchen", "Kitchen", key: "KIT", lead: nil, asker: "session", shownMost: 0),
                "sessions": [], "projectFolders": [], "isLeadMissing": false, "workingSessionCount": 0, "attentionCount": 0, "shownQuestions": [], "laterQuestionCount": 6,
                "progressFraction": NSNull(), "progressChange": NSNull(), "changeSinceAt": NSNull(), "isPaused": false, "pausedUntil": NSNull(),
                "changeCounts": NSNull(), "pictureUrl": "",
            ]
            let workshop: [String: Any] = [
                "project": teamProjectRecord("workshop", "Workshop", key: "WOR", lead: nil, asker: "session", shownMost: 0),
                "sessions": [], "projectFolders": [], "isLeadMissing": false, "workingSessionCount": 0, "attentionCount": 0, "shownQuestions": [], "laterQuestionCount": 0,
                "progressFraction": 0.72, "progressChange": NSNull(), "changeSinceAt": NSNull(), "isPaused": true, "pausedUntil": ago(-55),
                "changeCounts": ["mergedTodayCount": 0, "openCount": 2, "failingCount": 0], "pictureUrl": "",
            ]
            if screen == "coding-draft" { return [garden] }
            let route = ProcessInfo.processInfo.environment["QUESTION_ROUTE"]
            if screen == "coding-last-question" || route != nil {
                var project = garden
                if ["remaining", "project", "notification"].contains(route) {
                    project["shownQuestions"] = questions + [teamQuestion(
                        "question-3", label: "GAR-14", project: "Garden", "Plant more bulbs?",
                        suggested: "No", asker: "Releases and reviews", minutesAgo: 150)]
                } else if route == "later" || route == "asking" {
                    project["shownQuestions"] = questions
                } else {
                    project["shownQuestions"] = [questions[0]]
                }
                project["sessions"] = route == "asking" || route == "session" ? [sessions[0], sessions[1]] : [sessions[0]]
                project["laterQuestionCount"] = route == "later" ? 1 : 0
                return [project]
            }
            return [garden, kitchen, workshop]
        }

        private static func teamAccounts(shouldIncludeSamples: Bool) -> [[String: Any]] {
            func forecast(_ percent: Int, inMinutes: Int, isWarning: Bool) -> [String: Any] {
                var projection: [String: Any] = [
                    "observedAt": ago(2), "projectedAt": ago(-inMinutes), "projectedPercent": isWarning ? 100 : 68,
                    "isAverage": false, "isStale": false, "isWarning": isWarning, "isFirst": true,
                ]
                if shouldIncludeSamples {
                    projection["samples"] = [1, 8, 11, 26, 35, 57, 61, 66, 70, 77, 81, 96, 100].enumerated().map { index, fraction in
                        ["observedAt": ago((12 - index) * 400 + 2), "usedPercent": Double(percent * fraction) / 100] as [String: Any]
                    }
                }
                return projection
            }

            return [
                [
                    "accountKey": "grok-desk", "codingAgentKind": "grok", "accountEmail": "", "planName": "",
                    "computerNames": ["desk"], "sessionCount": 1, "usageWindows": [],
                    "isUsageLow": false, "isUsedUp": false, "usedUpUntil": NSNull(),
                ] as [String: Any],
                [
                    "accountKey": "claude-laptop", "codingAgentKind": "claude", "accountEmail": "robin@example.com", "planName": "Max",
                    "computerNames": ["laptop"], "sessionCount": 2,
                    "usageWindows": [
                        ["forecast": forecast(92, inMinutes: 630, isWarning: true), "windowMinutes": 10080, "usedPercent": 92, "resetsAt": ago(-2600), "hasReset": false] as [String: Any],
                        ["windowMinutes": 300, "usedPercent": 41, "resetsAt": ago(-110), "hasReset": false],
                    ], "isUsageLow": true, "isUsedUp": true, "usedUpUntil": ago(-110),
                ] as [String: Any],
                [
                    "accountKey": "codex-laptop", "codingAgentKind": "codex", "accountEmail": "robin@example.com", "planName": "Pro",
                    "computerNames": ["laptop", "desk"], "sessionCount": 1,
                    "usageWindows": [["forecast": forecast(35, inMinutes: 5200, isWarning: false), "windowMinutes": 10080, "usedPercent": 35, "resetsAt": ago(-5200), "hasReset": false] as [String: Any]],
                    "isUsageLow": false, "isUsedUp": false, "usedUpUntil": NSNull(),
                ],
                [
                    "accountKey": "claude-home", "codingAgentKind": "claude", "accountEmail": "home@example.com", "planName": "Home",
                    "computerNames": ["desk"], "sessionCount": 1,
                    "usageWindows": [
                        ["windowMinutes": 10080, "usedPercent": 26, "resetsAt": ago(-4200), "hasReset": false] as [String: Any],
                        ["windowMinutes": 300, "usedPercent": 38, "resetsAt": ago(-230), "hasReset": false],
                    ], "isUsageLow": false, "isUsedUp": false, "usedUpUntil": NSNull(),
                ],
                [
                    "accountKey": "codex-team", "codingAgentKind": "codex", "accountEmail": "team@example.com", "planName": "Pro",
                    "computerNames": ["tower"], "sessionCount": 1,
                    "usageWindows": [
                        ["windowMinutes": 10080, "usedPercent": 56, "resetsAt": ago(-3800), "hasReset": false] as [String: Any],
                        ["windowMinutes": 300, "usedPercent": 44, "resetsAt": ago(-170), "hasReset": false],
                    ], "isUsageLow": false, "isUsedUp": false, "usedUpUntil": NSNull(),
                ],
                [
                    "accountKey": "claude-lab", "codingAgentKind": "claude", "accountEmail": "lab@example.com", "planName": "Lab",
                    "computerNames": ["attic"], "sessionCount": 1,
                    "usageWindows": [
                        ["windowMinutes": 10080, "usedPercent": 7, "resetsAt": ago(-5400), "hasReset": false] as [String: Any],
                        ["windowMinutes": 300, "usedPercent": 20, "resetsAt": ago(-290), "hasReset": false],
                    ], "isUsageLow": false, "isUsedUp": false, "usedUpUntil": NSNull(),
                ],
            ]
        }

        private static var teamComputers: [[String: Any]] {
            [
                [
                    "computerName": "laptop", "sessionCount": 3, "isProgramTooOld": false, "isAnswering": true,
                    "computerHealth": [
                        "loadAverage": 3.4, "coreCount": 8, "cpuUsedPercent": 42, "memoryUsedBytes": 21_474_836_480, "memoryTotalBytes": 34_359_738_368,
                        "temperatureCelsius": 64,
                        "disks": [
                            ["mountPath": "/", "freeBytes": 96_636_764_160, "totalBytes": 536_870_912_000] as [String: Any],
                            ["mountPath": "/home", "freeBytes": 32_212_254_720, "totalBytes": 1_099_511_627_776],
                        ],
                    ] as [String: Any],
                    "computerSamples": (0..<30).map { index in
                        ["sampledAt": ago((29 - index) * 2), "cpuUsedPercent": 25 + (index % 6) * 7] as [String: Any]
                    },
                ] as [String: Any],
                ["computerName": "desk", "sessionCount": 1, "isProgramTooOld": false, "isAnswering": true,
                    "computerHealth": ["loadAverage": 1.1, "coreCount": 8, "cpuUsedPercent": 34, "memoryUsedBytes": 5_000_000_000,
                        "memoryTotalBytes": 16_000_000_000, "temperatureCelsius": 58, "disks": []],
                    "computerSamples": (0..<30).map { index in
                        ["sampledAt": ago((29 - index) * 2), "cpuUsedPercent": 20 + (index % 5) * 6] as [String: Any]
                    }],
                ["computerName": "attic", "sessionCount": 0, "isProgramTooOld": false, "isAnswering": true,
                    "computerHealth": ["loadAverage": 0.2, "coreCount": 4, "cpuUsedPercent": 9, "memoryUsedBytes": 4_000_000_000,
                        "memoryTotalBytes": 16_000_000_000, "temperatureCelsius": 41, "disks": []],
                    "computerSamples": (0..<30).map { index in
                        ["sampledAt": ago((29 - index) * 2), "cpuUsedPercent": 7 + (index % 4) * 2] as [String: Any]
                    }],
                ["computerName": "tower", "sessionCount": 0, "isProgramTooOld": false, "isAnswering": true,
                    "computerHealth": ["loadAverage": 5.2, "coreCount": 12, "cpuUsedPercent": 73, "memoryUsedBytes": 24_000_000_000,
                        "memoryTotalBytes": 32_000_000_000, "temperatureCelsius": 74, "disks": []],
                    "computerSamples": (0..<30).map { index in
                        ["sampledAt": ago((29 - index) * 2), "cpuUsedPercent": 68 + (index % 6) * 3] as [String: Any]
                    }],
                ["computerName": "shelf", "sessionCount": 0, "isProgramTooOld": false, "isAnswering": false,
                    "computerHealth": NSNull(), "computerSamples": []],
            ]
        }

        private static var teamAnswer: [String: Any] {
            [
                "observedAt": ago(0),
                "accounts": teamAccounts(shouldIncludeSamples: false),
                "computers": teamComputers,
                "projects": teamProjects,
                "otherSessions": [
                    teamSession("desk", "p4", "Sort the notes", paneName: "notes", state: "idle", said: "The notes are sorted by month."),
                    teamSession("desk", "p5", "Tag the notes", paneName: "notes, tab 2", state: "working", said: "Half of the notes have a tag."),
                ],
                "suggestedProjects": [["projectName": "notes", "repositoryMatch": "github.com/example/notes", "sessionCount": 2] as [String: Any]],
                "assignments": [
                    [
                        "id": "assignment-1", "computerName": "laptop", "paneId": "p3", "paneName": "Price table", "taskName": "Search on the shop page",
                        "goalText": "Let a visitor search the shop by name and by price, on the phone too.",
                        "instructionText": "Start with the search box at the top of the page, then the price range.", "sourcePaneName": "", "assignmentStatus": "waiting_for_idle", "failureText": "",
                    ]
                ],
            ]
        }

        private static func workItem(
            _ state: String, _ number: Int, _ title: String, isDraft: Bool = false, hasConflict: Bool = false, checks: String = "", session: String = "",
            changedMinutesAgo: Int = 95, proofText: String = ""
        ) -> [String: Any] {
            [
                "proofText": proofText, "readyCommit": proofText.isEmpty ? "" : String(repeating: "ab12", count: 10),
                "teamWorkState": state, "itemLabel": "#\(number)", "itemTitle": title,
                "itemUrl": "https://github.com/example/website/\(state == "not_started" ? "issues" : "pull")/\(number)", "isDraft": isDraft,
                "hasConflict": hasConflict, "changeChecksState": checks, "sessionName": session,
                "updatedAt": ago(changedMinutesAgo), "mergedAt": state == "merged" ? ago(changedMinutesAgo) as Any : NSNull(),
            ]
        }

        /// A project with little above its lead, so a screenshot reaches it.
        private static var isLeadShot: Bool { screen == "coding-project-lead" }

        static var demoProjectActivity: [String: Any] {
            let observations = [5, 5.5, 6, 6, 4.5, 4, 4, 4.5, 5, 5.5, 3, 2, 2, 3, 4, 5, 5.5, 5, 4.5, 4, 3, 1.5, 1, 1,
                                1.5, 3, 4.5, 5, 6, 6.5, 7, 6.5, 5.5, 5, 4.5, 5, 5.5, 6.5, 6, 5, 4, 4.5, 5.5, 6, 6.5, 6, 5.5, 6]
            let titles = ["Quieter pump", "Label the greenhouse beds", "Fix the gate latch", "Seed list for spring", "Keep the pond filter running at night"]
            let counts = [2, 3, 1, 2, 4, 1, 0, 2, 3, 1, 0, 0, 1, 2, 0, 3, 4, 2, 5, 2, 1, 3, 2, 1]
            var items: [[String: String]] = []
            for (hour, count) in counts.enumerated() {
                for index in 0..<count {
                    let number = items.count + 22
                    let time = demoTime(daysAgo: 1, hour: hour + 13, minute: 5 + 10 * index)
                    items.append(["itemLabel": "#\(number)", "itemTitle": titles[index],
                                  "itemUrl": "https://github.com/example/garden/pull/\(number)", "mergedAt": time])
                }
            }
            return ["activityStartsAt": demoTime(daysAgo: 1, hour: 13, minute: 0), "activityStepMinutes": 30,
                    "workingSessionCounts": observations, "mergedAts": items.compactMap { $0["mergedAt"] }, "mergedItems": items]
        }

        private static var teamProjectAnswer: [String: Any] {
            [
                "teamProject": teamProjects[0], "sinceAt": ago(190),
                "workItems": isLeadShot ? [] : [
                    workItem("merged", 211, "Show the opening hours in the visitor's own time zone"),
                    workItem("merging", 214, "Load the pictures of the shop page as they come into view", checks: "running", session: "Releases and reviews", changedMinutesAgo: 4),
                    workItem("open", 216, "Send a receipt by mail after a purchase", checks: "passed", proofText: "A second payment notification sends no duplicate receipt."),
                    workItem("open", 219, "Link the contact page from the footer", isDraft: true, hasConflict: true, checks: "failed", session: "Footer links"),
                    workItem("not_started", 205, "Let visitors filter the shop by color", changedMinutesAgo: 7200),
                ],
                "workFailures": [], "isWorkTruncated": false, "metGoalSessionNames": ["Opening hours"], "answeredPromptCount": isLeadShot ? 0 : 7,
                "allowedAccountKeys": ["claude-laptop", "claude-home"],
                "accountChoices": [
                    ["accountKey": "claude-laptop", "accountLabel": "Claude Code Max"],
                    ["accountKey": "claude-home", "accountLabel": "Claude Code Home"],
                    ["accountKey": "codex-laptop", "accountLabel": "Codex Pro"],
                ],
                "freshStartNotice": "Claude Code can leave background commands running after /clear. Include how to find them in the note.",
                "suggestions": [[
                    "suggestionId": "move", "suggestionKind": "move", "accountLabel": "Claude Code Max", "targetAccountLabel": "Claude Code Home",
                    "computerName": "desk", "codingAgentKind": "claude", "sessionNames": ["Footer links", "Releases and reviews"],
                    "waitingNames": ["Shop filters"], "pausedNames": ["Opening hours"], "isUrgent": true, "isUsedUp": false,
                    "projectedAt": ago(-180), "resetsAt": ago(-770), "targetResetsAt": ago(-1020), "targetProjectedPercent": 84,
                    "workingCount": 2, "idleCount": 1, "openChangeCount": 3, "waitingCount": 1,
                    "usedPercent": 96, "cpuUsedPercent": 27, "memoryUsedPercent": 46, "diskFreeGb": 123,
                ] as [String: Any]],
                "leadWaitingCount": 1, "leadMessages": [
                    ["id": "beds", "senderName": "Raised beds", "createdAt": ago(1), "isUrgent": false,
                     "messageText": "The plans now show how much soil each bed needs."],
                    ["id": "gate", "senderName": "Garden gate", "createdAt": ago(7), "isUrgent": true,
                     "messageText": "The latch test failed. I am checking the hinge.", "toldAt": ago(7)],
                    ["id": "pump", "senderName": "Pond pump", "createdAt": ago(18), "isUrgent": false,
                     "messageText": "The new timer passed the overnight test.", "toldAt": ago(15)],
                ] as [[String: Any]],
                "activity": demoProjectActivity,
            ]
        }

        /// The team and the changes to it; nil for any other query.
        static func codingTeamAnswer(query: String, body: Data?) -> String? {
            if query.contains("GetCodingAccount(") {
                let accountKey = requestVariables(body)["accountKey"] as? String
                guard let account = teamAccounts(shouldIncludeSamples: true).first(where: { $0["accountKey"] as? String == accountKey }),
                      let encoded = try? JSONSerialization.data(withJSONObject: ["data": ["GetCodingAccount": account]]) else { return nil }
                return String(decoding: encoded, as: UTF8.self)
            }
            if screen == "coding-draft", query.contains("AnswerCodingQuestion(") {
                let variables = requestVariables(body)
                guard variables["question"] as? String == "question-2", variables["answerText"] as? String == "Paint it blue" else {
                    return #"{"errors":[{"message":"Wrong question or answer"}]}"#
                }
            }
            if screen == "coding-project-return" {
                if query.contains("MarkCodingProjectLooked(") { CodingProjectLookState.shared.markLooked() }
                if query.contains("GetCodingProject("), CodingProjectLookState.shared.isLooked,
                   let body, let request = try? JSONSerialization.jsonObject(with: body) as? [String: Any],
                   let variables = request["variables"] as? [String: Any], variables["since"] == nil {
                    var emptyRead = teamProjectAnswer
                    emptyRead["workItems"] = [[String: Any]]()
                    guard let data = try? JSONSerialization.data(withJSONObject: ["data": ["GetCodingProject": emptyRead]]) else { return nil }
                    return String(decoding: data, as: UTF8.self)
                }
            }
            let answers: [(String, Any)] = [
                ("ApplyCodingSuggestion", true), ("FreshStartCodingLead", "The lead will start afresh when idle."),
                ("GetCodingTeam", teamAnswer), ("GetCodingProject", teamProjectAnswer),
                (
                    "ListCodingPrompts",
                    [
                        "totalCount": 2,
                        "prompts": [
                            ["computerName": "laptop", "paneName": "Footer links", "promptText": "npm test -- Footer", "createdAt": ago(18)],
                            ["computerName": "laptop", "paneName": "Price table", "promptText": "git fetch origin", "createdAt": ago(44)],
                        ],
                    ] as [String: Any]
                ),
                ("SaveCodingProject", teamProjects[0]["project"] ?? [:]), ("DeleteCodingProject", true), ("OrderCodingProjects", [[String: Any]]()),
                ("MarkCodingProjectLooked", true), ("AnswerCodingQuestion", ["deliveryText": "Releases and reviews has your answer"]),
                ("PostponeCodingQuestion", ["deliveryText": ""]), ("AssignCodingWork", (teamAnswer["assignments"] as? [Any])?.first ?? [:]),
                ("CancelCodingAssignment", ["id": "assignment-1"]), ("AskCodingLead", ["herdrSessionState": "working"]),
            ]
            for (name, answer) in answers where query.contains(name + "(") || query.contains(name + " {") {
                guard let data = try? JSONSerialization.data(withJSONObject: ["data": [name: answer]]) else { return nil }
                return String(decoding: data, as: UTF8.self)
            }
            return nil
        }
    }
#endif
