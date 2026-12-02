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
    /// Whether the person has not agreed to it: it was added after they did, or
    /// they have not agreed at all.
    public let isNew: Bool

    public init(providerName: String, isSelfHosted: Bool = false, usedFor: [String] = [], privacyUrl: String = "", isNew: Bool = false) {
        self.providerName = providerName
        self.isSelfHosted = isSelfHosted
        self.usedFor = usedFor
        self.privacyUrl = privacyUrl
        self.isNew = isNew
    }
}

/// AIConsent is whether the person agreed that their assistant may send what
/// it works with to the AI services this server uses. The server keeps it on
/// the account, so the dashboard and the apps ask once between them, and the
/// server refuses every turn until it is given.
public struct AIConsent: Codable, Hashable, Sendable {
    public let isConsentGiven: Bool
    /// Whether the person has to be asked: the server uses an AI service they
    /// have not agreed to. False while it uses none, and then nobody is asked.
    public let isConsentNeeded: Bool
    /// When they agreed, as the server writes it; nil until they do.
    public let consentedAt: String?
    /// The services, each named once; empty when the operator set none up.
    public let providers: [AIConsentProvider]

    public init(isConsentGiven: Bool, isConsentNeeded: Bool? = nil, consentedAt: String? = nil, providers: [AIConsentProvider] = []) {
        self.isConsentGiven = isConsentGiven
        self.isConsentNeeded = isConsentNeeded ?? (!isConsentGiven && !providers.isEmpty)
        self.consentedAt = consentedAt
        self.providers = providers
    }

    /// When they agreed; nil when they have not.
    public var consentedDate: Date? { ServerTime.date(consentedAt) }
}

extension TeaNodeError {
    /// What a refused turn's message begins with: the server says it before
    /// any model is asked, because the person has not agreed.
    public static let aiConsentRequiredToken = "ai_consent_required"

    /// Whether the server refused because the person has not agreed to the
    /// AI service yet, which is answered by asking them rather than by an
    /// error on the screen.
    public var isAIConsentRequired: Bool {
        guard case .refused(let reason) = self else { return false }
        return reason.contains(Self.aiConsentRequiredToken)
    }
}

extension Error {
    /// Whether this is the server's refusal for want of the person's
    /// agreement to the AI service.
    public var isAIConsentRefusal: Bool { (self as? TeaNodeError)?.isAIConsentRequired ?? false }
}

extension Documents {
    static let aiConsentFields = """
        isConsentGiven isConsentNeeded consentedAt providers { providerName isSelfHosted usedFor privacyUrl isNew }
        """
    public static let readAIConsent = """
        query { ReadAIConsent { \(aiConsentFields) } }
        """
    public static let giveAIConsent = """
        mutation { GiveAIConsent { \(aiConsentFields) } }
        """
    public static let withdrawAIConsent = """
        mutation { WithdrawAIConsent { \(aiConsentFields) } }
        """
}

extension Connection {
    /// Whether the person agreed, when, and which AI services the server
    /// uses.
    public func aiConsent() async throws -> AIConsent {
        struct Answer: Decodable, Sendable { let ReadAIConsent: AIConsent }
        return try await execute(Documents.readAIConsent, as: Answer.self).ReadAIConsent
    }

    /// Records that the person agrees. Their own word: the server refuses it
    /// to anything but a tap on a screen.
    public func giveAIConsent() async throws -> AIConsent {
        struct Answer: Decodable, Sendable { let GiveAIConsent: AIConsent }
        return try await execute(Documents.giveAIConsent, as: Answer.self).GiveAIConsent
    }

    /// Takes the agreement back, which turns their agent off.
    public func withdrawAIConsent() async throws -> AIConsent {
        struct Answer: Decodable, Sendable { let WithdrawAIConsent: AIConsent }
        return try await execute(Documents.withdrawAIConsent, as: Answer.self).WithdrawAIConsent
    }
}
