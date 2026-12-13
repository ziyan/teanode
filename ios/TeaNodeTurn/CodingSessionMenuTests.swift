import XCTest

final class CodingSessionMenuTests: XCTestCase {
    @MainActor
    func testHidesAndRestoresToolCallsWhileTheSessionWorks() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session-working"]
        app.launch()

        let actions = app.buttons["Actions"]
        XCTAssertTrue(actions.waitForExistence(timeout: 20))
        let toolCall = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@", "npm run screenshot -- footer")).firstMatch
        let queuedTurn = app.staticTexts["Add it to the header too."]
        XCTAssertTrue(queuedTurn.waitForExistence(timeout: 10))
        reveal(toolCall, in: app)

        actions.tap()
        let hide = app.buttons["Hide tool calls"]
        XCTAssertTrue(hide.waitForExistence(timeout: 5))
        XCTAssertTrue(hide.isEnabled)
        hide.tap()
        XCTAssertTrue(queuedTurn.waitForExistence(timeout: 10))
        XCTAssertTrue(toolCall.waitForNonExistence(timeout: 10))

        actions.tap()
        let show = app.buttons["Show tool calls"]
        XCTAssertTrue(show.waitForExistence(timeout: 5))
        XCTAssertTrue(show.isEnabled)
        show.tap()
        XCTAssertTrue(queuedTurn.waitForExistence(timeout: 10))
        reveal(toolCall, in: app)
    }

    @MainActor
    private func reveal(_ toolCall: XCUIElement, in app: XCUIApplication) {
        for _ in 0..<4 where !toolCall.exists {
            app.scrollViews.firstMatch.swipeDown()
        }
        XCTAssertTrue(toolCall.exists)
    }

    @MainActor
    func testShowsDatesInFiles() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session-files"]
        app.launch()

        let dates = app.buttons.matching(NSPredicate(format: "label CONTAINS %@ AND label CONTAINS %@", "Created", "Updated"))
        XCTAssertTrue(dates.firstMatch.waitForExistence(timeout: 20))
    }
}
