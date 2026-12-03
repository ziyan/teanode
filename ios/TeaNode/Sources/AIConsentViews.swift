import Observation
import SwiftUI
import TeaNodeKit

/// AIConsentModel is whether the person agreed that their assistant may send
/// what it works with to the AI services this server uses, and the asking.
/// The server only says which services it uses; the agreement is kept on this
/// phone for each signed-in account, so the person is asked once for each
/// sign-in, and again when a service is added.
@MainActor
@Observable
final class AIConsentModel {
    /// What the server said last; nil until it has been read.
    private(set) var consent: AIConsent?
    /// What the person agreed to on this phone, for the account in use; nil
    /// until they tap Continue.
    private(set) var agreement: AIConsentAgreement?
    /// Whether the sheet that asks is up.
    var isAsking = false

    /// Reads which services the server uses, and what this phone remembers.
    func refresh(connection: Connection) async {
        agreement = AIConsentAgreementStore.read(accountKey: connection.accountKey)
        if let read = try? await connection.aiConsent() { consent = read }
    }

    /// The app opened on the account: asks, unless the server uses nothing
    /// they have to agree to, or they agreed to every service already.
    func askIfNeeded(connection: Connection) async {
        await refresh(connection: connection)
        guard let consent, consent.isConsentNeeded else { return }
        if consent.hasUnagreedProvider(agreedKeys: agreement?.providerKeys ?? []) { isAsking = true }
    }

    /// Whether a service was added after the person agreed, so the sheet
    /// marks it as new and asks again.
    func isNew(_ provider: AIConsentProvider) -> Bool {
        guard let agreement, !agreement.providerKeys.isEmpty else { return false }
        return !provider.isAgreed(keys: agreement.providerKeys)
    }

    /// Whether the person agreed before, so the sheet asks again rather than
    /// for the first time.
    var isAskedAgain: Bool { agreement.map { !$0.providerKeys.isEmpty } ?? false }

    /// Remembers the agreement to every service the server uses, and closes
    /// the sheet. Nothing is sent to the server.
    func allow(connection: Connection) {
        guard let consent else { return }
        let stored = AIConsentAgreement(providerKeys: (agreement?.providerKeys ?? []).union(consent.allProviderKeys), agreedAt: Date())
        AIConsentAgreementStore.write(stored, accountKey: connection.accountKey)
        agreement = stored
        isAsking = false
    }

    /// What the account in use said is not true of the next one.
    func reset() {
        consent = nil
        agreement = nil
        isAsking = false
    }
}

/// AIConsentSheet is the screen over the whole app that asks once whether
/// the assistant may send the person's data to the AI services, in the form
/// of the system's own welcome screens: a title, one row for each service,
/// what is sent in small print, and Continue. It has no other way out: the
/// assistant is most of the app, and a person who does not agree closes it.
/// There is no withdrawing in Settings: signing out forgets the answer, and
/// the next sign-in asks again.
struct AIConsentSheet: View {
    let connection: Connection
    @Environment(AppModel.self) private var app
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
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
                model.allow(connection: connection)
            } label: {
                Text("Continue").frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            .disabled(model.consent == nil)
            .padding(.horizontal, 32)
            .padding(.bottom, 8)
        }
        .interactiveDismissDisabled()
        .task { if model.consent == nil { await model.refresh(connection: connection) } }
    }

    private func content(model: AIConsentModel, isProvidersScrolled: Bool) -> some View {
        VStack(alignment: .leading, spacing: 28) {
            AIConsentTitle(isAskedAgain: model.isAskedAgain)
                .padding(.top, isProvidersScrolled ? 48 : 24)
            if let consent = model.consent {
                if isProvidersScrolled {
                    ScrollView { AIConsentProviderList(consent: consent, model: model) }
                        .scrollBounceBehavior(.basedOnSize)
                        .scrollIndicatorsFlash(onAppear: true)
                } else {
                    AIConsentProviderList(consent: consent, model: model)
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
                Text("Your assistant now uses").foregroundStyle(.tint)
                Text("a new AI service")
            } else {
                Text("Your assistant uses").foregroundStyle(.tint)
                Text("AI services")
            }
        }
        .font(.title.bold())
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
    let model: AIConsentModel

    var body: some View {
        VStack(alignment: .leading, spacing: 24) {
            ForEach(Array(consent.providers.enumerated()), id: \.offset) { _, provider in
                AIConsentProviderRow(provider: provider, isNew: model.isNew(provider))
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
            Text("Nothing is sent for advertising. Continue allows your assistant to send this to the services above.")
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
    /// Whether the person agreed to some services before and this one was
    /// added since, so it is marked as new.
    let isNew: Bool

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
                    if isNew {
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

