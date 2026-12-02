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
    /// Whether the person said "Not now" since the app opened: they are not
    /// asked again until it opens next, or a turn is actually refused.
    private var isDeclined = false

    /// Reads the agreement.
    func refresh(connection: Connection) async {
        if let read = try? await connection.aiConsent() { consent = read }
    }

    /// The app opened on the account: asks once, unless they agreed already,
    /// have no assistant, or said "Not now" since the app opened.
    func askIfNeeded(connection: Connection) async {
        if consent == nil { await refresh(connection: connection) }
        guard let consent, consent.isConsentNeeded, !isDeclined else { return }
        isAsking = true
    }

    /// A turn was refused for want of the agreement: asks, whatever was said
    /// before, because the person has just tried to use the assistant.
    func askAfterRefusal() {
        if consent?.isConsentNeeded != false { isAsking = true }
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
    /// The services as a list in a sentence.
    var providersText: String { ListFormatter.localizedString(byJoining: providers.map(\.displayName)) }
}

/// AIConsentSheet asks once whether the assistant may send the person's data
/// to the AI service: which services, what is sent, that none of it is for
/// advertising, and two answers, Allow first.
struct AIConsentSheet: View {
    let connection: Connection
    @Environment(AppModel.self) private var app
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    /// Why Allow did not go, for the toast.
    @State private var problemText: String?

    var body: some View {
        let model = app.aiConsent
        NavigationStack {
            Group {
                // At the largest text sizes the words alone are taller than
                // the screen, so the whole sheet scrolls; otherwise only the
                // services do, and the words and answers stay in view.
                if dynamicTypeSize.isAccessibilitySize {
                    ScrollView { content(model: model, isProvidersScrolled: false) }
                } else {
                    content(model: model, isProvidersScrolled: true)
                }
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

    private func content(model: AIConsentModel, isProvidersScrolled: Bool) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            Image(systemName: "sparkles")
                .font(.largeTitle)
                .foregroundStyle(.tint)
                .accessibilityHidden(true)
            Text("Allow your assistant to use an AI service?")
                .font(.title2.bold())
                .fixedSize(horizontal: false, vertical: true)
            if let consent = model.consent {
                AIConsentWords(consent: consent, isProvidersScrolled: isProvidersScrolled)
            } else {
                ProgressView()
            }
        }
        .frame(maxWidth: .infinity, maxHeight: isProvidersScrolled ? .infinity : nil, alignment: .topLeading)
        .padding()
    }
}

/// AIConsentWords is what the person is asked to agree to, in plain words:
/// which services and what each is used for, what is sent, and that none of
/// it is for advertising. With isProvidersScrolled the services are a box of
/// their own that scrolls once they are more than the room left for them.
struct AIConsentWords: View {
    let consent: AIConsent
    var isProvidersScrolled = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Group {
                if consent.isConsentGiven {
                    Text("This server now uses an AI service you have not agreed to. It uses these, and sends them your data for the purposes listed:")
                } else {
                    Text("Your assistant works by sending data to AI services. This server uses these, and sends them your data for the purposes listed:")
                }
            }
            .fixedSize(horizontal: false, vertical: true)
            if isProvidersScrolled {
                // As tall as the services while they fit, and a box that
                // scrolls once they do not.
                ViewThatFits(in: .vertical) {
                    providerList
                    // The bar flashes as the sheet opens, so that the
                    // services past the bottom of the box are seen to be
                    // there.
                    ScrollView { providerList }
                        .scrollBounceBehavior(.basedOnSize)
                        .scrollIndicators(.visible)
                        .scrollIndicatorsFlash(onAppear: true)
                }
                .background(Color(.secondarySystemBackground), in: RoundedRectangle(cornerRadius: 12))
            } else {
                providerList
            }
            Text("What is sent: what you type, the files and photos you attach, and what your assistant reads to answer a request or do its work: your mail, calendar, contacts, notes, documents, photos, finance records, location visits, health records, and recordings it transcribes.")
                .fixedSize(horizontal: false, vertical: true)
            Text("Nothing is sent for advertising. You can withdraw at any time in Settings, which also turns your assistant off.")
                .fixedSize(horizontal: false, vertical: true)
        }
        .font(.body)
    }

    private var providerList: some View {
        VStack(alignment: .leading, spacing: 12) {
            ForEach(Array(consent.providers.enumerated()), id: \.offset) { _, provider in
                AIConsentProviderRow(provider: provider, isAgreedBefore: consent.isConsentGiven)
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .padding(isProvidersScrolled ? 12 : 0)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// AIConsentProviderRow is one service: its name, what it is used for and,
/// where there is one, a link to its privacy policy.
struct AIConsentProviderRow: View {
    let provider: AIConsentProvider
    /// Whether the person agreed to some services before, so that a new one is
    /// marked as such.
    let isAgreedBefore: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 6) {
                Text(provider.displayName).fontWeight(.semibold)
                if provider.isNew && isAgreedBefore {
                    Text("new").font(.footnote).foregroundStyle(.secondary)
                }
            }
            Text(provider.usedForText).font(.subheadline).foregroundStyle(.secondary)
            if let address = URL(string: provider.privacyUrl), !provider.privacyUrl.isEmpty {
                Link("Privacy policy", destination: address).font(.subheadline)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

extension AIConsentProvider {
    /// The company's name, or that it is a model the operator runs.
    var displayName: String { isSelfHosted ? String(localized: "a model run by this server's operator") : providerName }

    /// What it is used for, as a list in a sentence.
    var usedForText: String {
        ListFormatter.localizedString(byJoining: usedFor.map { code in
            switch code {
            case "conversation": String(localized: "conversations")
            case "background": String(localized: "background work such as sorting and summaries")
            case "decisions": String(localized: "classifying")
            case "embeddings": String(localized: "search by meaning")
            case "transcription": String(localized: "transcribing recordings")
            case "voice": String(localized: "voice")
            default: code
            }
        })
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
        // A server that uses no AI service has nothing to agree to or withdraw.
        Section {
            if let consent = model.consent, !consent.providers.isEmpty {
                LabeledContent {
                    if consent.isConsentGiven, !consent.isConsentNeeded, let date = consent.consentedDate {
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
                }
                if consent.isConsentNeeded {
                    Button("Allow") { model.isAsking = true }
                }
            }
        } footer: {
            if let consent = model.consent, !consent.providers.isEmpty {
                let providers = consent.providersText
                if consent.isConsentGiven, !consent.isConsentNeeded {
                    Text("Your assistant sends your data to \(providers).")
                } else if consent.isConsentGiven {
                    Text("Asked again: this server now uses a service you have not agreed to. Nothing is sent to \(providers) until you allow it.")
                } else {
                    Text("Nothing of yours is sent to \(providers), so your assistant cannot work.")
                }
            }
        }
    }
}
