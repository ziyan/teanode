import Foundation
import XCTest

@testable import TeaNodeKit

#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif

/// AIConsentTests cover reading which AI services the server uses, and the
/// agreement each phone keeps for each account.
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

    private func isolatedDefaults() -> UserDefaults {
        let name = "AIConsentTests.\(UUID().uuidString)"
        // The teardown opens the suite again by its name: the defaults
        // object itself is not safe to hand to another actor.
        addTeardownBlock { UserDefaults(suiteName: name)?.removePersistentDomain(forName: name) }
        return UserDefaults(suiteName: name)!
    }

    func testReadsWhichServicesTheServerUses() async throws {
        let (connection, fake) = connection(
            answering: #"{"data":{"ReadAIConsent":{"isConsentNeeded":true,"providers":[{"providerName":"OpenAI","isSelfHosted":false,"usedFor":["conversation","background"],"privacyUrl":"https://openai.com/policies/privacy-policy","providerKeys":["a1","a2"]},{"providerName":"OpenAI","isSelfHosted":true,"usedFor":["embeddings"],"privacyUrl":"","providerKeys":["b1"]}]}}}"#
        )
        let consent = try await connection.aiConsent()
        XCTAssertTrue(consent.isConsentNeeded)
        XCTAssertEqual(consent.providers.map(\.isSelfHosted), [false, true])
        XCTAssertEqual(consent.providers[0].usedFor, ["conversation", "background"])
        XCTAssertEqual(consent.providers[0].privacyUrl, "https://openai.com/policies/privacy-policy")
        XCTAssertEqual(consent.allProviderKeys, ["a1", "a2", "b1"])
        let query = try sentQuery(fake)
        XCTAssertTrue(query.contains("ReadAIConsent"))
        XCTAssertTrue(query.contains("providerKeys"))
        XCTAssertFalse(query.contains("mutation"))
    }

    func testAServiceAddedLaterIsNotCoveredByTheAgreement() {
        let consent = AIConsent(
            isConsentNeeded: true,
            providers: [
                AIConsentProvider(providerName: "First", providerKeys: ["a1"]),
                AIConsentProvider(providerName: "Second", providerKeys: ["b1", "b2"]),
            ])
        XCTAssertTrue(consent.hasUnagreedProvider(agreedKeys: []))
        XCTAssertTrue(consent.hasUnagreedProvider(agreedKeys: ["a1", "b1"]), "every identity of a service has to be agreed to")
        XCTAssertFalse(consent.hasUnagreedProvider(agreedKeys: ["a1", "b1", "b2", "c1"]))
    }

    func testTheAgreementIsKeptForEachAccountAndForgotten() {
        let defaults = isolatedDefaults()
        let agreedAt = Date(timeIntervalSince1970: 1_900_000_000)
        XCTAssertNil(AIConsentAgreementStore.read(accountKey: "mail.example.com|robin", in: defaults))
        AIConsentAgreementStore.write(
            AIConsentAgreement(providerKeys: ["a1"], agreedAt: agreedAt), accountKey: "mail.example.com|robin", in: defaults)
        let read = AIConsentAgreementStore.read(accountKey: "mail.example.com|robin", in: defaults)
        XCTAssertEqual(read?.providerKeys, ["a1"])
        XCTAssertEqual(read?.agreedAt, agreedAt)
        XCTAssertNil(AIConsentAgreementStore.read(accountKey: "mail.example.com|sam", in: defaults))
        AIConsentAgreementStore.forget(accountKey: "mail.example.com|robin", in: defaults)
        XCTAssertNil(AIConsentAgreementStore.read(accountKey: "mail.example.com|robin", in: defaults))
    }
}
