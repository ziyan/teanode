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
        case "move": suggestion.sessionNames.isEmpty ? nil : "Move work"
        default: nil
        }
    }

    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: 7) {
                if suggestion.isUrgent { Text("Urgent").foregroundStyle(.orange).bold() }
                if suggestion.suggestionKind == "none" {
                    Text("No changes suggested")
                } else {
                    Text(verbatim: [suggestion.accountLabel, suggestion.targetAccountLabel].filter { !$0.isEmpty }.joined(separator: " → "))
                        .font(.headline)
                }
                if !suggestion.sessionNames.isEmpty {
                    Text(verbatim: suggestion.sessionNames.joined(separator: ", "))
                }
                if !suggestion.waitingNames.isEmpty {
                    Text("Waiting: \(suggestion.waitingNames.joined(separator: ", "))").foregroundStyle(.orange)
                }
                if !suggestion.pausedNames.isEmpty {
                    Text("Paused until \(CodingWords.moment(suggestion.resetsAt)): \(suggestion.pausedNames.joined(separator: ", "))")
                }
                figures.font(.footnote).foregroundStyle(.secondary)
                if suggestion.isUsedUp, suggestion.suggestionKind == "move" {
                    Text("The account is used up. Work resumes without a handoff note.").foregroundStyle(.orange)
                }
            }
            if let commandTitle {
                Button(commandTitle) { choose(isDismissed: false) }
                    .disabled(isSending)
            }
            if suggestion.suggestionKind != "none" {
                Button("Dismiss suggestion") { choose(isDismissed: true) }
                    .disabled(isSending)
            }
        } header: {
            Text("Team suggestion")
        }
    }

    @ViewBuilder private var figures: some View {
        Text("\(suggestion.workingCount) working · \(suggestion.idleCount) idle · \(suggestion.openChangeCount) open · \(suggestion.waitingCount) waiting")
        if let reset = suggestion.resetsAt {
            if let projected = suggestion.projectedAt, !suggestion.isUsedUp, ServerTime.date(projected) != ServerTime.date(reset) {
                Text("Used up around \(CodingWords.moment(projected)), resets \(CodingWords.moment(reset))")
            }
            Text("\(Int(suggestion.usedPercent.rounded()))% used · resets \(CodingWords.moment(reset))")
        }
        if let targetReset = suggestion.targetResetsAt {
            Text("After moving: \(Int(suggestion.targetProjectedPercent.rounded()))% used by \(CodingWords.moment(targetReset))")
        }
        if !suggestion.computerName.isEmpty {
            Text(verbatim: [CodingTeam.agentName(suggestion.codingAgentKind), suggestion.computerName].filter { !$0.isEmpty }.joined(separator: " · "))
            Text("CPU \(Int(suggestion.cpuUsedPercent.rounded()))% · Memory \(Int(suggestion.memoryUsedPercent.rounded()))% · \(Int(suggestion.diskFreeGb)) GB free")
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
