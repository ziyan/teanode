import Foundation
import XCTest

@testable import TeaNodeKit

#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif

/// AIConsentTests cover reading, giving and withdrawing the person's
/// agreement to the AI service, and telling the server's refusal for want of
/// it from every other refusal.
final class AIConsentTests: XCTestCase {
    let server = try! ServerAddress(parsing: "mail.example.com")

    private func connection(answering body: String) -> (Connection, FakeServer) {
        let fake = FakeServer { _ in (200, body) }
        let account = Account(
            server: server, clientId: "a-client", accessToken: "tnt_a", refreshToken: "", expiresAt: Date().addingTimeInterval(30 * 86400),
            username: "robin")
        return (Connection(account: account, transport: fake), fake)
    }

    private func sentQuery(_ fake: FakeServer) throws -> String {
        try JSONDecoder().decode([String: JSONValue].self, from: fake.sent[0].httpBody ?? Data())["query"]?.stringValue ?? ""
    }

    func testReadsWhoseServicesAndThatThePersonHasNotAgreed() async throws {
        let (connection, fake) = connection(
            answering: #"{"data":{"ReadAIConsent":{"isConsentGiven":false,"isConsentNeeded":true,"consentedAt":null,"providers":[{"providerName":"OpenAI","isSelfHosted":false,"usedFor":["conversation","background"],"privacyUrl":"https://openai.com/policies/privacy-policy","isNew":true},{"providerName":"OpenAI","isSelfHosted":true,"usedFor":["embeddings"],"privacyUrl":"","isNew":true}]}}}"#
        )
        let consent = try await connection.aiConsent()
        XCTAssertFalse(consent.isConsentGiven)
        XCTAssertNil(consent.consentedDate)
        XCTAssertEqual(consent.providers.map(\.isSelfHosted), [false, true])
        XCTAssertTrue(consent.isConsentNeeded)
        XCTAssertEqual(consent.providers[0].usedFor, ["conversation", "background"])
        XCTAssertEqual(consent.providers[0].privacyUrl, "https://openai.com/policies/privacy-policy")
        let query = try sentQuery(fake)
        XCTAssertTrue(query.contains("ReadAIConsent"))
        XCTAssertFalse(query.contains("mutation"))
    }

    func testGivingSendsTheMutationAndReadsWhenTheyAgreed() async throws {
        let (connection, fake) = connection(
            answering: #"{"data":{"GiveAIConsent":{"isConsentGiven":true,"isConsentNeeded":false,"consentedAt":"2030-01-02T03:04:05.123456789Z","providers":[]}}}"#)
        let consent = try await connection.giveAIConsent()
        XCTAssertTrue(consent.isConsentGiven)
        XCTAssertFalse(consent.isConsentNeeded, "a server that uses no service asks nobody")
        XCTAssertNotNil(consent.consentedDate)
        let query = try sentQuery(fake)
        XCTAssertTrue(query.hasPrefix("mutation"))
        XCTAssertTrue(query.contains("GiveAIConsent"))
    }

    func testWithdrawingSendsItsOwnMutation() async throws {
        let (connection, fake) = connection(
            answering: #"{"data":{"WithdrawAIConsent":{"isConsentGiven":false,"isConsentNeeded":false,"consentedAt":null,"providers":[]}}}"#)
        let consent = try await connection.withdrawAIConsent()
        XCTAssertFalse(consent.isConsentGiven)
        XCTAssertTrue(try sentQuery(fake).contains("WithdrawAIConsent"))
    }

    func testOnlyTheMissingAgreementIsToldApartFromOtherRefusals() {
        let required: Error = TeaNodeError.refused("ai_consent_required: allow the assistant to send your data to its AI provider first, in Settings")
        XCTAssertTrue(required.isAIConsentRefusal)
        XCTAssertFalse(TeaNodeError.refused("agent: unavailable").isAIConsentRequired)
        XCTAssertFalse(TeaNodeError.signedOut.isAIConsentRequired)
        XCTAssertFalse((URLError(.notConnectedToInternet) as Error).isAIConsentRefusal)
    }
}
