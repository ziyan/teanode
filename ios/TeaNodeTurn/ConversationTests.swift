import XCTest

final class ConversationTests: XCTestCase {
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
