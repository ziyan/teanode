import Observation
import SwiftUI
import TeaNodeKit

/// AIConsentModel is whether the person agreed that their assistant may send
/// what it works with to the AI service this server uses, and the asking. The
/// server keeps the answer on the account, so the dashboard and the apps ask
/// once between them, and the server refuses every turn until it is given.
@MainActor
@Observable
final class AIConsentModel {
    /// What the server said last; nil until it has been read.
    private(set) var consent: AIConsent?
    /// Whether the sheet that asks is up.
    var isAsking = false
    /// Whether a change is being sent.
    private(set) var isSaving = false
    /// Whether the person said "Not now" since the app opened: the assistant
    /// is not asked about again on every conversation they open, only when a
    /// turn is actually refused.
    private var isDeclined = false

    /// Reads the agreement.
    func refresh(connection: Connection) async {
        if let read = try? await connection.aiConsent() { consent = read }
    }

    /// The assistant is about to be used: asks once, unless they agreed
    /// already or said "Not now" since the app opened.
    func askIfNeeded(connection: Connection) async {
        if consent == nil { await refresh(connection: connection) }
        guard let consent, !consent.isConsentGiven, !isDeclined else { return }
        isAsking = true
    }

    /// A turn was refused for want of the agreement: asks, whatever was said
    /// before, because the person has just tried to use the assistant.
    func askAfterRefusal() {
        if consent?.isConsentGiven != true { isAsking = true }
    }

    /// Records the agreement and closes the sheet. Throws what the server
    /// refused with, for the screen that asked to say.
    func allow(connection: Connection) async throws {
        isSaving = true
        defer { isSaving = false }
        consent = try await connection.giveAIConsent()
        isAsking = false
    }

    /// Takes the agreement back, which turns the agent off. Throws what the
    /// server refused with.
    func withdraw(connection: Connection) async throws {
        isSaving = true
        defer { isSaving = false }
        consent = try await connection.withdrawAIConsent()
    }

    /// "Not now": closes the sheet and leaves everything as it was.
    func decline() {
        isDeclined = true
        isAsking = false
    }

    /// What the account in use said is not true of the next one.
    func reset() {
        consent = nil
        isAsking = false
        isDeclined = false
    }
}

extension AIConsent {
    /// The services as a list in a sentence: a model the operator runs is
    /// said so rather than by a company's name.
    var providersText: String {
        let names = providers.map { $0.isSelfHosted ? String(localized: "a model run by this server's operator") : $0.providerName }
        return ListFormatter.localizedString(byJoining: names)
    }
}

/// AIConsentSheet asks once whether the assistant may send the person's data
/// to the AI service: which services, what is sent, that none of it is for
/// advertising, and two answers, Allow first.
struct AIConsentSheet: View {
    let connection: Connection
    @Environment(AppModel.self) private var app
    /// Why Allow did not go, for the toast.
    @State private var problemText: String?

    var body: some View {
        let model = app.aiConsent
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    Image(systemName: "sparkles")
                        .font(.largeTitle)
                        .foregroundStyle(.tint)
                        .accessibilityHidden(true)
                    Text("Allow your assistant to use an AI service?")
                        .font(.title2.bold())
                        .fixedSize(horizontal: false, vertical: true)
                    if let consent = model.consent {
                        AIConsentWords(consent: consent)
                    } else {
                        ProgressView()
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding()
            }
            .safeAreaInset(edge: .bottom) {
                VStack(spacing: 10) {
                    Button {
                        Task {
                            do { try await model.allow(connection: connection) } catch { problemText = app.describe(error) }
                        }
                    } label: {
                        Text("Allow").frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .disabled(model.isSaving || model.consent == nil)
                    Button {
                        model.decline()
                    } label: {
                        Text("Not now").frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.large)
                    .disabled(model.isSaving)
                }
                .padding()
                .background(.bar)
            }
            .navigationBarTitleDisplayMode(.inline)
            .toast(done: .constant(nil), problem: $problemText)
        }
        .interactiveDismissDisabled(model.isSaving)
        .task { if model.consent == nil { await model.refresh(connection: connection) } }
        .presentationDetents([.large])
    }
}

/// AIConsentWords is what the person is asked to agree to, in plain words.
struct AIConsentWords: View {
    let consent: AIConsent

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if consent.providers.isEmpty {
                Text("Your assistant works by sending data to an AI service. This server's operator has not set one up yet, and when they do it will be the one your data goes to.")
            } else {
                Text("Your assistant works by sending data to an AI service. This server sends it to \(consent.providersText).")
            }
            Text("What is sent: what you type, the files and photos you attach, and what your assistant reads to answer a request or do its work: your mail, calendar, contacts, notes, documents, photos, finance records, location visits, health records, and recordings it transcribes.")
            Text("Nothing is sent for advertising. You can withdraw at any time in Settings, which also turns your assistant off.")
        }
        .font(.body)
        .fixedSize(horizontal: false, vertical: true)
    }
}

/// AIConsentSettingsSection is the row in the agent's settings: what was
/// agreed and when, and the one button that undoes it. Withdrawing turns the
/// assistant off, which the confirmation says before it does.
struct AIConsentSettingsSection: View {
    let connection: Connection
    /// What to do after withdrawing, which turns the agent off: read it
    /// again and say so.
    var didWithdraw: () async -> Void = {}
    /// Said when the server refused the change.
    var didFail: (String) -> Void = { _ in }
    @Environment(AppModel.self) private var app
    @State private var isConfirmingWithdraw = false

    var body: some View {
        let model = app.aiConsent
        Section {
            if let consent = model.consent {
                LabeledContent {
                    if consent.isConsentGiven, let date = consent.consentedDate {
                        Text(date, format: .dateTime.year().month().day())
                    } else {
                        Text("Not allowed")
                    }
                } label: {
                    Label("AI service", systemImage: "sparkles")
                        .labelStyle(.pageRow)
                }
                if consent.isConsentGiven {
                    Button("Withdraw", role: .destructive) { isConfirmingWithdraw = true }
                        .confirmationDialog("Withdraw your agreement?", isPresented: $isConfirmingWithdraw, titleVisibility: .visible) {
                            Button("Withdraw", role: .destructive) {
                                Task {
                                    do {
                                        try await model.withdraw(connection: connection)
                                        await didWithdraw()
                                    } catch {
                                        didFail(app.describe(error))
                                    }
                                }
                            }
                        } message: {
                            Text("Your assistant is turned off and what it had queued is cancelled. What it learned is kept. You can allow it again later and turn the assistant back on.")
                        }
                } else {
                    Button("Allow") { model.isAsking = true }
                }
            }
        } footer: {
            if let consent = model.consent {
                let providers = consent.providers.isEmpty ? String(localized: "the AI service of this server") : consent.providersText
                if consent.isConsentGiven {
                    Text("Your assistant sends your data to \(providers).")
                } else {
                    Text("Nothing of yours is sent to \(providers), so your assistant cannot work.")
                }
            }
        }
    }
}
