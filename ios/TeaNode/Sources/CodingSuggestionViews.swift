import SwiftUI
import TeaNodeKit

struct CodingSuggestionSection: View {
    let suggestion: CodingSuggestion
    let onChoose: (Bool) async -> Void
    @State private var isSending = false

    private var commandTitle: LocalizedStringKey? {
        switch suggestion.suggestionKind {
        case "open": "Open a session"
        case "retire": "Retire session"
        case "move": suggestion.targetAccountLabel.isEmpty || suggestion.sessionNames.isEmpty ? nil : "Move work"
        default: nil
        }
    }

    private var headline: String {
        switch suggestion.suggestionKind {
        case "move" where suggestion.targetAccountLabel.isEmpty:
            String(localized: "No account has room for work from \(suggestion.accountLabel)")
        case "move":
            String(localized: "Move work from \(suggestion.accountLabel) to \(suggestion.targetAccountLabel) on \(suggestion.computerName)")
        case "open":
            String(localized: "Open \(CodingTeam.agentName(suggestion.codingAgentKind)) on \(suggestion.computerName) with \(suggestion.accountLabel)")
        case "retire":
            String(localized: "Retire \(suggestion.sessionNames.joined(separator: ", ")) on \(suggestion.computerName)")
        default:
            suggestion.suggestionKind
        }
    }

    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: 5) {
                Text(verbatim: headline).font(.headline)
                if suggestion.suggestionKind == "move" { moveDetails.font(.subheadline) }
            }
            DisclosureGroup("Why") {
                figures.font(.footnote).foregroundStyle(.secondary)
            }
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 20) { actions }.fixedSize(horizontal: true, vertical: false)
                VStack(alignment: .leading, spacing: 12) { actions }
            }
            .buttonStyle(.borderless)
            .disabled(isSending)
        } header: {
            HStack {
                Text("Team suggestion")
                if suggestion.isUrgent { Text("Urgent").foregroundStyle(.orange).bold() }
            }
        }
    }

    @ViewBuilder private var actions: some View {
        if let commandTitle { Button(commandTitle) { choose(isDismissed: false) } }
        Button("Dismiss") { choose(isDismissed: true) }
    }

    @ViewBuilder private var moveDetails: some View {
        if suggestion.isUsedUp {
            Text("The account is used up. Work resumes without a handoff note.").foregroundStyle(.orange)
            if let reset = suggestion.resetsAt { Text("resets \(CodingWords.moment(reset))") }
        } else if let projected = suggestion.projectedAt, let reset = suggestion.resetsAt {
            Text("Used up around \(CodingWords.moment(projected)), resets \(CodingWords.moment(reset))")
                .font(.footnote)
                .minimumScaleFactor(0.9)
        }
        if !suggestion.sessionNames.isEmpty {
            Text("Moving · \(suggestion.sessionNames.joined(separator: ", "))")
        }
        if !suggestion.waitingNames.isEmpty {
            Text("Waiting for room · \(suggestion.waitingNames.joined(separator: ", "))").foregroundStyle(.orange)
        }
        if !suggestion.pausedNames.isEmpty {
            Text("Paused until reset · \(suggestion.pausedNames.joined(separator: ", "))")
        }
        if !suggestion.targetAccountLabel.isEmpty, let targetReset = suggestion.targetResetsAt {
            if suggestion.targetProjectedPercent > 100 {
                Text("\(suggestion.targetAccountLabel) may run out before \(CodingWords.moment(targetReset)) after this move.").foregroundStyle(.orange)
            } else {
                Text("After moving: \(Int(suggestion.targetProjectedPercent.rounded()))% used by \(CodingWords.moment(targetReset))")
            }
        }
    }

    @ViewBuilder private var figures: some View {
        Text("\(suggestion.workingCount) working · \(suggestion.idleCount) idle · \(suggestion.openChangeCount) open · \(suggestion.waitingCount) waiting")
        if !suggestion.accountLabel.isEmpty, suggestion.suggestionKind != "retire" {
            Text("\(suggestion.accountLabel) · \(Int(suggestion.usedPercent.rounded()))% used")
            if suggestion.suggestionKind == "open", let reset = suggestion.resetsAt {
                Text("resets \(CodingWords.moment(reset))")
            }
        }
        if !suggestion.computerName.isEmpty {
            Text("CPU \(Int(suggestion.cpuUsedPercent.rounded()))% · Memory \(Int(suggestion.memoryUsedPercent.rounded()))% · \(Int(suggestion.diskFreeGb.rounded())) GB free")
        }
    }

    private func choose(isDismissed: Bool) {
        guard !isSending else { return }
        isSending = true
        Task {
            await onChoose(isDismissed)
            isSending = false
        }
    }
}

struct CodingFreshStartSheet: View {
    let projectId: String
    let notice: String
    let codingAgentKind: String
    let model: CodingTeamModel
    @Binding var doneText: String?
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var noteText = ""
    @State private var isSending = false
    @State private var problemText: String?
    @State private var unusedText: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Text("When the lead is idle, its conversation will be cleared. The note starts its new conversation.")
                    if !notice.isEmpty { Text(verbatim: toolNotice(notice)).foregroundStyle(.secondary) }
                }
                Section("Handoff note") {
                    TextField("What should the lead remember?", text: $noteText, axis: .vertical)
                        .lineLimit(5...14)
                }
                Button("Start afresh", role: .destructive) { Task { await submit() } }
                    .tint(.red)
                    .disabled(noteText.trimmed.isEmpty || isSending)
            }
            .navigationTitle("Start the lead afresh")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }.disabled(isSending)
                }
            }
            .toast(done: $unusedText, problem: $problemText)
        }
        .interactiveDismissDisabled(isSending)
    }

    private func toolNotice(_ serverText: String) -> String {
        guard ["ja", "zh"].contains(DisplayLanguage.languageCode) else { return serverText }
        switch codingAgentKind {
        case "claude":
            return String(localized: "Claude Code can leave background commands running after /clear. Include how to find them in the note.")
        case "codex":
            return String(localized: "Codex starts a new thread. Its managed terminals can stop. Detach work you need before clearing.")
        default:
            return String(localized: "\(CodingTeam.agentName(codingAgentKind)) does not guarantee that background commands survive /clear. Record how to resume them.")
        }
    }

    private func submit() async {
        guard !isSending else { return }
        isSending = true
        defer { isSending = false }
        do {
            let answer = try await model.connection.freshStartCodingLead(projectId: projectId, noteText: noteText)
            doneText = [String(localized: "New conversation queued"), toolNotice(answer)].joined(separator: " · ")
            dismiss()
            await model.load()
        } catch {
            problemText = app.describe(error)
        }
    }
}
