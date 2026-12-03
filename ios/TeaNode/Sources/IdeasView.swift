import SwiftUI
import TeaNodeKit

extension IdeaList {
    /// Whether the Ideas section of the Goals screen has anything to show:
    /// an idea on offer, or one that was dismissed, finished or went stale.
    var isShownInGoals: Bool { !ideas.isEmpty }
}

/// IdeasSection is the Ideas section of the Goals screen: ideas found for the
/// person in their own mail and memory first, then the catalog's by category,
/// and a row at the end for what became of the rest. Trying one starts a
/// conversation of its own and sends the request it opens with; nothing starts
/// before that. It draws nothing when there is no idea at all.
struct IdeasSection: View {
    let connection: Connection
    let list: IdeaList?
    @Binding var doneText: String?
    @Binding var problemText: String?
    /// Reloads the ideas after one was dismissed.
    let reload: () async -> Void
    @Environment(AppModel.self) private var app
    @State private var isBusy = false

    private var language: String { DisplayLanguage.languageCode }

    var body: some View {
        if let list, list.isShownInGoals {
            Section {
                ForEach(list.forYou + list.byCategory.flatMap { $0.ideas }) { idea in row(idea) }
                if !list.history.isEmpty {
                    NavigationLink {
                        IdeaHistoryScreen(connection: connection, onChange: reload)
                    } label: {
                        Text("Past ideas (\(list.history.count))")
                    }
                }
            } header: {
                Text("Ideas")
            } footer: {
                Text("What your agent could take on for you.")
            }
            .disabled(isBusy)
        }
    }

    private func row(_ idea: IdeaEntry) -> some View {
        Button {
            Task { await start(idea) }
        } label: {
            // Colors named outright: in a button, primary and secondary are
            // shades of the tint, which turned every word green.
            HStack(alignment: .top, spacing: 12) {
                Text(idea.emoji ?? "💡").font(.title2)
                VStack(alignment: .leading, spacing: 3) {
                    Text(idea.headline).foregroundStyle(Color(.label))
                    if let body = idea.body, !body.isEmpty {
                        Text(body).font(.subheadline).foregroundStyle(Color(.secondaryLabel)).lineLimit(3)
                    }
                    if let reason = idea.suggestionReason, !reason.isEmpty {
                        Text(reason).font(.caption).foregroundStyle(Color(.tertiaryLabel)).lineLimit(2)
                    }
                }
                Spacer(minLength: 0)
                Image(systemName: "arrow.up.circle").foregroundStyle(.tint).accessibilityLabel("Try it")
            }
            .padding(.vertical, 2)
        }
        .swipeActions {
            Button("Dismiss", systemImage: "xmark") {
                Task { await dismiss(idea) }
            }
            .tint(.gray)
        }
    }

    private func dismiss(_ idea: IdeaEntry) async {
        do {
            try await connection.setIdeaStatus(idea.id, to: "dismissed")
            doneText = String(localized: "Dismissed. It is under Past ideas if you want it back.")
            await reload()
        } catch {
            problemText = error.localizedDescription
        }
    }

    /// Starts the idea in a conversation of its own and opens it, which
    /// sends the request the idea opens with.
    private func start(_ idea: IdeaEntry) async {
        isBusy = true
        defer { isBusy = false }
        do {
            let started = try await connection.startIdea(idea.id, in: nil, language: language)
            guard let conversationId = started.conversationId else { return }
            app.openingRequest = OpeningRequest(conversationId: conversationId, text: started.openingRequest)
            app.openedConversationId = conversationId
        } catch {
            problemText = error.localizedDescription
        }
    }
}

/// IdeaHistoryScreen is every idea that is no longer only on offer: started,
/// finished, dismissed or out of date, the latest first, reached from the
/// last row of the Ideas section. Any of them can be restored to the open
/// ideas.
struct IdeaHistoryScreen: View {
    let connection: Connection
    /// Tells the Goals screen that an idea came back or was finished.
    let onChange: () async -> Void
    @Environment(AppModel.self) private var app
    @State private var list: IdeaList?
    /// Why the ideas could not be read, while none have been.
    @State private var loadFailureText: String?
    @State private var doneText: String?
    @State private var problemText: String?

    private var language: String { DisplayLanguage.languageCode }

    var body: some View {
        List {
            if let list {
                ForEach(list.history) { idea in historyRow(idea) }
            }
        }
        .navigationTitle("Past ideas")
        .navigationBarTitleDisplayMode(.inline)
        .overlay {
            if list == nil, let loadFailureText {
                LoadFailedView(problemText: loadFailureText) { await load() }
            } else if list == nil {
                ProgressView()
            }
        }
        .refreshable { await load() }
        .task { await load() }
        .toast(done: $doneText, problem: $problemText)
    }

    /// What became of an idea; a tap opens the conversation that carried it
    /// out while it is still there, as the dashboard's history does. The
    /// server forgets the conversation when it is deleted.
    @ViewBuilder
    private func historyRow(_ idea: IdeaEntry) -> some View {
        let label = HStack(spacing: 12) {
            Text(idea.emoji ?? "💡")
            VStack(alignment: .leading, spacing: 2) {
                Text(idea.headline).foregroundStyle(Color(.label)).lineLimit(2)
                Text(IdeaWords.status(idea.ideaStatus)).font(.caption).foregroundStyle(Color(.secondaryLabel))
            }
        }
        Group {
            if let conversationId = idea.startedConversationId, !conversationId.isEmpty {
                Button {
                    app.openedConversationId = conversationId
                } label: {
                    HStack {
                        label
                        Spacer(minLength: 0)
                        Image(systemName: "chevron.right")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(.tertiary)
                            .accessibilityHidden(true)
                    }
                }
                .accessibilityHint("Opens its conversation")
            } else {
                label
            }
        }
        .swipeActions {
            if idea.ideaStatus == "started" {
                Button("Done", systemImage: "checkmark") {
                    Task { await setStatus(idea, "done", saying: String(localized: "Marked done.")) }
                }
                .tint(.green)
            }
            if idea.canRestore {
                Button("Restore", systemImage: "arrow.uturn.backward") {
                    Task { await setStatus(idea, "open", saying: String(localized: "It is back among the open ideas.")) }
                }
                .tint(.indigo)
            }
        }
    }

    private func load() async {
        do {
            list = try await connection.allIdeas(language: language)
            loadFailureText = nil
        } catch is CancellationError {
        } catch {
            if list != nil { problemText = error.localizedDescription } else { loadFailureText = error.localizedDescription }
        }
    }

    private func setStatus(_ idea: IdeaEntry, _ status: String, saying said: String) async {
        do {
            try await connection.setIdeaStatus(idea.id, to: status)
            doneText = said
            await load()
            await onChange()
        } catch {
            problemText = error.localizedDescription
        }
    }
}

/// OpeningRequest is the first message a conversation is opened to send.
struct OpeningRequest: Equatable {
    let conversationId: String
    let text: String
}

/// IdeaWords are an idea's category and status, as the dashboard says them.
enum IdeaWords {
    static func category(_ ideaCategory: String) -> String {
        switch ideaCategory {
        case "assistant": String(localized: "Getting more from your agent")
        case "family": String(localized: "Family")
        case "fun": String(localized: "Free time")
        case "health": String(localized: "Health")
        case "home": String(localized: "Home")
        case "mail": String(localized: "Mail")
        case "money": String(localized: "Money")
        case "paperwork": String(localized: "Paperwork")
        case "shopping": String(localized: "Shopping")
        case "travel": String(localized: "Travel")
        case "work": String(localized: "Work")
        default: ideaCategory
        }
    }

    static func status(_ ideaStatus: String) -> String {
        switch ideaStatus {
        case "done": String(localized: "Done")
        case "dismissed": String(localized: "Dismissed")
        case "started": String(localized: "Started")
        case "expired": String(localized: "Out of date")
        default: ideaStatus
        }
    }
}
