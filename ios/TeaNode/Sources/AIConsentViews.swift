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

    /// Reads the agreement.
    func refresh(connection: Connection) async {
        if let read = try? await connection.aiConsent() { consent = read }
    }

    /// The app opened on the account: asks, unless they agreed already or
    /// have no assistant that is on.
    func askIfNeeded(connection: Connection) async {
        if consent == nil { await refresh(connection: connection) }
        guard let consent, consent.isConsentNeeded else { return }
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

    /// What the account in use said is not true of the next one.
    func reset() {
        consent = nil
        isAsking = false
    }
}

extension AIConsent {
    /// The services as a list in a sentence.
    var providersText: String { ListFormatter.localizedString(byJoining: providers.map(\.displayName)) }
}

/// AIConsentSheet is the screen over the whole app that asks once whether
/// the assistant may send the person's data to the AI services, in the form
/// of the system's own welcome screens: a title, one row for each service,
/// what is sent in small print, and Continue. It has no other way out: the
/// assistant is most of the app, and a person who does not agree closes it
/// or withdraws later in Settings, which turns the assistant off.
struct AIConsentSheet: View {
    let connection: Connection
    @Environment(AppModel.self) private var app
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    /// Why Continue did not go, for the toast.
    @State private var problemText: String?

    var body: some View {
        let model = app.aiConsent
        Group {
            // At the largest text sizes the words alone are taller than the
            // screen, so all of it scrolls; otherwise only the services do,
            // and the title, the small print and Continue stay in view.
            if dynamicTypeSize.isAccessibilitySize {
                ScrollView { content(model: model, isProvidersScrolled: false) }
            } else {
                content(model: model, isProvidersScrolled: true)
            }
        }
        .safeAreaInset(edge: .bottom) {
            Button {
                Task {
                    do { try await model.allow(connection: connection) } catch { problemText = app.describe(error) }
                }
            } label: {
                Text("Continue").frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            .disabled(model.isSaving || model.consent == nil)
            .padding(.horizontal, 32)
            .padding(.bottom, 8)
        }
        .toast(done: .constant(nil), problem: $problemText)
        .interactiveDismissDisabled()
        .task { if model.consent == nil { await model.refresh(connection: connection) } }
    }

    private func content(model: AIConsentModel, isProvidersScrolled: Bool) -> some View {
        VStack(alignment: .leading, spacing: 28) {
            AIConsentTitle(isAskedAgain: model.consent?.isConsentGiven == true)
                .padding(.top, isProvidersScrolled ? 48 : 24)
            if let consent = model.consent {
                if isProvidersScrolled {
                    ScrollView { AIConsentProviderList(consent: consent) }
                        .scrollBounceBehavior(.basedOnSize)
                        .scrollIndicatorsFlash(onAppear: true)
                } else {
                    AIConsentProviderList(consent: consent)
                }
                AIConsentSmallPrint()
            } else {
                ProgressView().frame(maxWidth: .infinity, maxHeight: isProvidersScrolled ? .infinity : nil)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: isProvidersScrolled ? .infinity : nil, alignment: .topLeading)
        .padding(.horizontal, 32)
        .padding(.bottom, 16)
    }
}

/// AIConsentTitle is the screen's title in two lines, the first in the
/// app's color, as the system's welcome screens set theirs.
struct AIConsentTitle: View {
    /// Whether the person agreed before and the server has added a service.
    let isAskedAgain: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if isAskedAgain {
                Text("Your assistant now works with").foregroundStyle(.tint)
                Text("a new AI service")
            } else {
                Text("Your assistant works with").foregroundStyle(.tint)
                Text("AI services")
            }
        }
        .font(.largeTitle.bold())
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }
}

/// AIConsentProviderList is one row for each service: its symbol, its name,
/// what this server uses it for and, where one is configured, its privacy
/// policy.
struct AIConsentProviderList: View {
    let consent: AIConsent

    var body: some View {
        VStack(alignment: .leading, spacing: 24) {
            ForEach(Array(consent.providers.enumerated()), id: \.offset) { _, provider in
                AIConsentProviderRow(provider: provider, isAgreedBefore: consent.isConsentGiven)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// AIConsentSmallPrint is what is sent and what Continue means, in the small
/// print the system's welcome screens end with, under a symbol for privacy.
struct AIConsentSmallPrint: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Image(systemName: "hand.raised.fill")
                .font(.title2)
                .foregroundStyle(.tint)
                .accessibilityHidden(true)
            Text("What is sent: what you type, the files and photos you attach, and what your assistant reads to answer a request or do its work: your mail, calendar, contacts, notes, documents, photos, finance records, location visits, health records, and recordings it transcribes.")
            Text("Nothing is sent for advertising. You can withdraw at any time in Settings, which also turns your assistant off. Continue allows your assistant to send this to the services above.")
        }
        .font(.footnote)
        .foregroundStyle(.secondary)
        .fixedSize(horizontal: false, vertical: true)
    }
}

/// AIConsentProviderRow is one service, as a row of the system's welcome
/// screens: a large symbol, the name in bold, what it is used for and, where
/// there is one, a link to its privacy policy.
struct AIConsentProviderRow: View {
    let provider: AIConsentProvider
    /// Whether the person agreed to some services before, so that a new one is
    /// marked as such.
    let isAgreedBefore: Bool

    var body: some View {
        HStack(alignment: .top, spacing: 16) {
            Image(systemName: provider.isSelfHosted ? "server.rack" : "cloud.fill")
                .font(.title)
                .foregroundStyle(.tint)
                .frame(width: 44)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(provider.displayName).font(.headline)
                    if provider.isNew && isAgreedBefore {
                        Text("new").font(.footnote).foregroundStyle(.secondary)
                    }
                }
                Text(provider.usedForText).foregroundStyle(.secondary)
                if let address = URL(string: provider.privacyUrl), !provider.privacyUrl.isEmpty {
                    Link("Privacy policy", destination: address).font(.subheadline)
                }
            }
            .fixedSize(horizontal: false, vertical: true)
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
