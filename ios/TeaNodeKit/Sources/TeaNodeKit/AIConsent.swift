import Foundation

// MARK: - The person's agreement to the AI service

/// AIConsentProvider is one AI service the server's assistant sends to.
public struct AIConsentProvider: Codable, Hashable, Sendable {
    /// The service's own name, such as OpenAI.
    public let providerName: String
    /// Whether the service is a model at an address of the operator's own,
    /// which the screen words as such rather than by a company's name.
    public let isSelfHosted: Bool
    /// What this server uses it for, as codes: conversation, background,
    /// decisions, embeddings, transcription, voice.
    public let usedFor: [String]
    /// The privacy policy the operator configured on the service; empty for none.
    public let privacyUrl: String
    /// The identities of this service that the person agrees to, so that a
    /// service added later, or the same one at a new address, is asked about
    /// again.
    public let providerKeys: [String]

    public init(providerName: String, isSelfHosted: Bool = false, usedFor: [String] = [], privacyUrl: String = "", providerKeys: [String] = []) {
        self.providerName = providerName
        self.isSelfHosted = isSelfHosted
        self.usedFor = usedFor
        self.privacyUrl = privacyUrl
        self.providerKeys = providerKeys
    }

    /// Whether every identity of the service is among the ones agreed to.
    public func isAgreed(keys agreedKeys: Set<String>) -> Bool {
        Set(providerKeys).isSubset(of: agreedKeys)
    }
}

/// AIConsent is which AI services this server's assistant sends the person's
/// data to. Whether the person agreed is not on the server: each phone keeps
/// that itself, in AIConsentAgreement.
public struct AIConsent: Codable, Hashable, Sendable {
    /// Whether the person may have to be asked: the server uses at least one
    /// AI service, the person may use the assistant and theirs is on. It says
    /// nothing about whether they agreed.
    public let isConsentNeeded: Bool
    /// The services, each named once; empty when the operator set none up.
    public let providers: [AIConsentProvider]

    public init(isConsentNeeded: Bool, providers: [AIConsentProvider] = []) {
        self.isConsentNeeded = isConsentNeeded
        self.providers = providers
    }

    /// Every identity of every service, which is what Continue agrees to.
    public var allProviderKeys: Set<String> { Set(providers.flatMap(\.providerKeys)) }

    /// Whether some service is not covered by the agreement kept on this phone.
    public func hasUnagreedProvider(agreedKeys: Set<String>) -> Bool {
        providers.contains { !$0.isAgreed(keys: agreedKeys) }
    }
}

/// AIConsentAgreement is what the person agreed to on this phone: the
/// identities of the services and when they tapped Continue.
public struct AIConsentAgreement: Codable, Hashable, Sendable {
    public let providerKeys: Set<String>
    public let agreedAt: Date

    public init(providerKeys: Set<String>, agreedAt: Date) {
        self.providerKeys = providerKeys
        self.agreedAt = agreedAt
    }
}

/// AIConsentAgreementStore keeps the agreement on this phone for each signed-in
/// account, so the person is asked once for each sign-in, and again after
/// signing out.
public enum AIConsentAgreementStore {
    /// The defaults key of an account, with the account encoded so that no
    /// part of it can run into another.
    static func storageKey(accountKey: String) -> String {
        "aiConsent.account.\(Data(accountKey.utf8).base64EncodedString())"
    }

    public static func read(accountKey: String, in defaults: UserDefaults = .standard) -> AIConsentAgreement? {
        guard let data = defaults.data(forKey: storageKey(accountKey: accountKey)) else { return nil }
        return try? JSONDecoder().decode(AIConsentAgreement.self, from: data)
    }

    public static func write(_ agreement: AIConsentAgreement, accountKey: String, in defaults: UserDefaults = .standard) {
        guard let data = try? JSONEncoder().encode(agreement) else { return }
        defaults.set(data, forKey: storageKey(accountKey: accountKey))
    }

    /// Removes the agreement, for withdrawing and for signing out of the account.
    public static func forget(accountKey: String, in defaults: UserDefaults = .standard) {
        defaults.removeObject(forKey: storageKey(accountKey: accountKey))
    }
}

extension Documents {
    public static let readAIConsent = """
        query { ReadAIConsent { isConsentNeeded providers { providerName isSelfHosted usedFor privacyUrl providerKeys } } }
        """
}

extension Connection {
    /// Whether the person may have to be asked, and which AI services the
    /// server uses.
    public func aiConsent() async throws -> AIConsent {
        struct Answer: Decodable, Sendable { let ReadAIConsent: AIConsent }
        return try await execute(Documents.readAIConsent, as: Answer.self).ReadAIConsent
    }
}
