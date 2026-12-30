import XCTest

final class ConversationTests: XCTestCase {
    @MainActor
    func testChatRowsAtOpening() {
        continueAfterFailure = false
        for screen in ["chat-group", "chat-mention", "chat-link"] {
            let app = XCUIApplication()
            let isLink = screen == "chat-link"
            let size = isLink ? "UICTContentSizeCategoryL" : "UICTContentSizeCategoryAccessibilityXXXL"
            app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                                   "-UIPreferredContentSizeCategoryName", size,
                                   "-TeaNodeDemo", "-TeaNodeScreen", screen, "-TeaNodeRowFrames"]
            app.launch()
            let expected = isLink ? ["c07", "c08", "c09"] : ["g05", "g06"]
            let rows = expected.map { app.descendants(matching: .any)["row-\($0)"] }
            XCTAssertTrue(rows.last!.waitForExistence(timeout: 60), screen)
            for row in rows {
                XCTAssertTrue(row.exists && row.frame.intersects(app.frame), "\(screen) \(row)")
            }
            for (above, below) in zip(rows, rows.dropFirst()) {
                XCTAssertEqual(below.frame.minY - above.frame.maxY, 10, accuracy: 1, screen)
            }
            app.terminate()
        }
    }

    @MainActor
    func testLastToolStaysExpandedAfterSending() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US", "-showToolCalls", "YES",
                               "-TeaNodeDemo", "-TeaNodeScreen", "conversation-tool"]
        app.launch()
        let tool = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Checking the garden schedule")).firstMatch
        XCTAssertTrue(tool.waitForExistence(timeout: 60))
        tool.tap()
        let output = app.staticTexts["Water the seedlings"]
        XCTAssertTrue(output.waitForExistence(timeout: 5))
        app.buttons["Send"].tap()
        XCTAssertTrue(app.staticTexts["Check again"].waitForExistence(timeout: 10))
        XCTAssertTrue(output.exists)
    }
}
