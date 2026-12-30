import Foundation
import XCTest

@testable import TeaNodeKit

final class KnowledgeSearchTests: XCTestCase {
    private func connection(transport: FakeServer) throws -> Connection {
        let account = Account(server: try ServerAddress(parsing: "assistant.example.com"), clientId: "test-client",
                              accessToken: "tnt_test", refreshToken: "", expiresAt: Date().addingTimeInterval(3600), username: "test-owner")
        return Connection(account: account, transport: transport)
    }

    func testSearchReadsThePartialField() async throws {
        let fake = FakeServer { _ in
            (200, #"{"data":{"SearchAgentDocuments":{"passages":[],"definitions":[],"directories":[],"meaningful":false,"moreCount":0,"isMoreCountLowerBound":false,"isSearchPartial":true,"nextOffset":0}}}"#)
        }
        let found = try await connection(transport: fake).searchDocuments("seed tray", sourceId: nil, directory: nil)
        XCTAssertEqual(found.isSearchPartial, true)
        XCTAssertEqual(fake.sent.count, 1)
    }

    func testSearchRetriesWithoutTheFieldOnAnOlderServer() async throws {
        let fake = FakeServer { request in
            let document = String(decoding: request.httpBody ?? Data(), as: UTF8.self)
            if document.contains("isSearchPartial") {
                return (200, #"{"errors":[{"message":"Cannot query field \"isSearchPartial\" on type \"AgentDocumentSearch\"."}]}"#)
            }
            return (200, #"{"data":{"SearchAgentDocuments":{"passages":[],"definitions":[],"directories":[],"meaningful":false,"moreCount":0,"isMoreCountLowerBound":false,"nextOffset":0}}}"#)
        }
        let found = try await connection(transport: fake).searchDocuments("seed tray", sourceId: nil, directory: nil)
        XCTAssertNil(found.isSearchPartial)
        XCTAssertEqual(fake.sent.count, 2)
    }

    func testSearchDoesNotRetryAnUnrelatedRefusal() async throws {
        let fake = FakeServer { _ in (200, #"{"errors":[{"message":"api: not found"}]}"#) }
        do {
            _ = try await connection(transport: fake).searchDocuments("seed tray", sourceId: nil, directory: nil)
            XCTFail("the refusal was ignored")
        } catch TeaNodeError.refused(let errorMessage) {
            XCTAssertEqual(errorMessage, "api: not found")
            XCTAssertEqual(fake.sent.count, 1)
        }
    }
}
