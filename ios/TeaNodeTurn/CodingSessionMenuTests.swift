import XCTest

final class CodingSessionMenuTests: XCTestCase {
    /// The first start of a fresh install takes half a minute on a busy Mac.
    private static let firstScreenTimeout: TimeInterval = 60

    @MainActor
    func testProjectPageWaitsForFirstReadAndUsesKeptRead() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-project-loading"]
        app.launch()
        let placeholder = app.descendants(matching: .any)["coding-project-placeholder"]
        let content = app.descendants(matching: .any)["coding-project-content"]
        XCTAssertTrue(placeholder.waitForExistence(timeout: Self.firstScreenTimeout))
        XCTAssertFalse(content.exists)
        XCTAssertTrue(content.waitForExistence(timeout: 30))

        app.terminate()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-project-cached"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["coding-project-content"].waitForExistence(timeout: Self.firstScreenTimeout))
        XCTAssertFalse(app.descendants(matching: .any)["coding-project-placeholder"].exists)
    }

    @MainActor
    func testReturningToProjectKeepsMergedWorkSinceFirstLook() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-project-return"]
        app.launch()
        let content = app.descendants(matching: .any)["coding-project-content"]
        XCTAssertTrue(content.waitForExistence(timeout: Self.firstScreenTimeout))
        let merged = app.staticTexts["1 merged"]
        for _ in 0..<5 where !merged.exists { app.swipeUp() }
        XCTAssertTrue(merged.exists)

        // The pages underneath keep their own bars, so name the one to leave.
        app.navigationBars["Garden"].buttons["BackButton"].tap()
        XCTAssertTrue(app.buttons["All accounts"].waitForExistence(timeout: 10))
        let garden = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Garden")).firstMatch
        scroll(to: garden, in: app)
        garden.tap()
        XCTAssertTrue(content.waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 1)
        for _ in 0..<5 where !merged.exists { app.swipeUp() }
        XCTAssertTrue(merged.exists)
    }

    /// A press on a list row fires every link in it, so a card that is one row
    /// opened the project and each session on top of one another.
    @MainActor
    func testProjectCardOpensOneScreen() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-team-busy"]
        app.launch()
        XCTAssertTrue(app.buttons["All accounts"].waitForExistence(timeout: Self.firstScreenTimeout))

        for name in ["Garden", "Seed list", "Watering plan"] {
            let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
            scroll(to: row, in: app)
            row.tap()
            let back = app.navigationBars.buttons["BackButton"].firstMatch
            XCTAssertTrue(back.waitForExistence(timeout: 10))
            Thread.sleep(forTimeInterval: 1)
            back.tap()
            XCTAssertTrue(app.buttons["Project actions"].firstMatch.waitForExistence(timeout: 5), "\(name) opened more than one screen")
        }
    }

    @MainActor
    func testProjectCardMenu() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-team"]
        app.launch()

        let projectActions = app.buttons["Project actions"].firstMatch
        XCTAssertTrue(app.buttons["All accounts"].waitForExistence(timeout: Self.firstScreenTimeout))
        scroll(to: projectActions, in: app)
        projectActions.tap()
        XCTAssertTrue(app.buttons["Open a session"].waitForExistence(timeout: 5))
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "coding-project-menu"
        screenshot.lifetime = .keepAlways
        add(screenshot)
    }

    @MainActor
    func testHidesAndRestoresToolCallsWhileTheSessionWorks() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session-working"]
        app.launch()

        let actions = app.buttons["Actions"]
        XCTAssertTrue(actions.waitForExistence(timeout: Self.firstScreenTimeout))
        let toolCall = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label CONTAINS %@", "npm run screenshot -- footer")).firstMatch
        reveal(toolCall, in: app)

        actions.tap()
        let hide = app.buttons["Hide tool calls"]
        XCTAssertTrue(hide.waitForExistence(timeout: 5))
        XCTAssertTrue(hide.isEnabled)
        hide.tap()
        XCTAssertTrue(toolCall.waitForNonExistence(timeout: 10))

        actions.tap()
        let show = app.buttons["Show tool calls"]
        XCTAssertTrue(show.waitForExistence(timeout: 5))
        XCTAssertTrue(show.isEnabled)
        show.tap()
        reveal(toolCall, in: app)
    }

    /// Scrolls a third of the screen at a time: a swipe can jump past a row.
    @MainActor
    private func scroll(to element: XCUIElement, in app: XCUIApplication) {
        for _ in 0..<12 where !element.isHittable {
            let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7))
            start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.4)))
        }
        XCTAssertTrue(element.isHittable)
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
        XCTAssertTrue(dates.firstMatch.waitForExistence(timeout: Self.firstScreenTimeout))
    }
}
