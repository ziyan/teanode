import XCTest

final class CodingSessionMenuTests: XCTestCase {
    /// The first start of a fresh install takes half a minute on a busy Mac.
    private static let firstScreenTimeout: TimeInterval = 60

    @MainActor
    func testLastAnswerFromWaiting() {
        answerLastQuestion(from: .waiting)
    }

    @MainActor
    func testLastAnswerFromProject() {
        answerLastQuestion(from: .project)
    }

    @MainActor
    func testLastAnswerFromNotification() {
        answerLastQuestion(from: .notification)
    }

    private enum QuestionOrigin { case waiting, project, notification }

    @MainActor
    private func answerLastQuestion(from origin: QuestionOrigin) {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-last-question"]
        if origin == .notification { app.launchArguments.append("-TeaNodeQuestionNotification") }
        app.launch()
        if origin != .notification {
            let label = origin == .waiting ? "1 waiting on you" : "Garden"
            let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", label)).firstMatch
            XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: Self.firstScreenTimeout))
            scroll(to: row, in: app)
            row.tap()
            let question = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Keep the old gate")).firstMatch
            XCTAssertTrue(app.navigationBars[origin == .waiting ? "Waiting on you" : "Garden"].waitForExistence(timeout: 10))
            scroll(to: question, in: app)
            question.tap()
        }
        let answer = app.buttons["Keep it"]
        XCTAssertTrue(app.navigationBars["1 to answer"].waitForExistence(timeout: Self.firstScreenTimeout))
        scroll(to: answer, in: app)
        answer.tap()
        let destination = app.navigationBars[origin == .project ? "Garden" : "Coding"]
        XCTAssertTrue(destination.waitForExistence(timeout: 1) && destination.isHittable)
        if origin == .project { destination.buttons["BackButton"].tap() }
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: 1) && app.navigationBars["Coding"].isHittable)
    }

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
        for _ in 0..<12 where !merged.exists { app.swipeUp() }
        XCTAssertTrue(merged.exists)

        // The pages underneath keep their own bars, so name the one to leave.
        app.navigationBars["Garden"].buttons["BackButton"].tap()
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: 10))
        let garden = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Garden")).firstMatch
        scroll(to: garden, in: app)
        garden.tap()
        XCTAssertTrue(content.waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 1)
        for _ in 0..<12 where !merged.exists { app.swipeUp() }
        XCTAssertTrue(merged.exists)
    }

    @MainActor
    func testReopenedSessionShowsItsQuestionAtTheEnd() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-waiting"]
        app.launch()
        let session = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Footer links")).firstMatch
        XCTAssertTrue(session.waitForExistence(timeout: Self.firstScreenTimeout))
        let lastChoice = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Underlined link")).firstMatch
        for visit in 1...2 {
            scroll(to: session, in: app)
            session.tap()
            // The question alone can appear before there are any turns above it.
            XCTAssertTrue(app.staticTexts["Add it to the header too."].waitForExistence(timeout: 15))
            XCTAssertTrue(lastChoice.wait(for: \.isHittable, toEqual: true, timeout: 3), "Visit \(visit)")
            app.navigationBars.buttons["BackButton"].firstMatch.tap()
            XCTAssertTrue(session.waitForExistence(timeout: 10))
        }
    }

    /// A press on a list row fires every link in it, so a card that is one row
    /// opened the project and each session on top of one another.
    @MainActor
    func testProjectCardOpensOneScreen() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-team-busy"]
        app.launch()
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: Self.firstScreenTimeout))

        for name in ["Garden", "Seed list", "Watering plan"] {
            let row = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
            scroll(to: row, in: app)
            row.tap()
            let back = app.navigationBars.buttons["BackButton"].firstMatch
            XCTAssertTrue(back.waitForExistence(timeout: 10))
            Thread.sleep(forTimeInterval: 1)
            back.tap()
            // A page left on top would cover the row.
            XCTAssertTrue(row.waitForExistence(timeout: 5) && isInReach(row, in: app), "\(name) opened more than one screen")
        }
    }

    @MainActor
    func testProjectCardMenu() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-team"]
        app.launch()

        let projectActions = app.buttons["Project actions"].firstMatch
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: Self.firstScreenTimeout))
        scroll(to: projectActions, in: app)
        projectActions.tap()
        XCTAssertTrue(app.buttons["Open a session"].waitForExistence(timeout: 5))
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "coding-project-menu"
        screenshot.lifetime = .keepAlways
        add(screenshot)
        Thread.sleep(forTimeInterval: 6)
        app.buttons["Open a session"].tap()
        XCTAssertTrue(app.navigationBars["Open a coding session"].waitForExistence(timeout: 5))
    }

    @MainActor
    func testProjectPageMenuOpensSettings() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-project-return"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["coding-project-content"].waitForExistence(timeout: Self.firstScreenTimeout))
        app.navigationBars["Garden"].buttons["Project actions"].tap()
        let settings = app.buttons["Project settings"]
        XCTAssertTrue(settings.waitForExistence(timeout: 5))
        Thread.sleep(forTimeInterval: 6)
        settings.tap()
        XCTAssertTrue(app.navigationBars["Project settings"].waitForExistence(timeout: 5))
    }

    @MainActor
    func testPastePictureFollowsSelectedCodingSession() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session-paste-switch"]
        app.launch()

        let actions = app.buttons["Actions"]
        let stop = app.buttons["Stop session"]
        let remove = app.buttons["Remove"]
        XCTAssertTrue(stop.waitForExistence(timeout: Self.firstScreenTimeout))

        func switchTab() {
            actions.tap()
            app.buttons["New tab"].tap()
            app.buttons["Claude Code"].tap()
        }

        switchTab()
        XCTAssertTrue(stop.waitForNonExistence(timeout: 10))
        app.buttons["Add files"].tap()
        let paste = app.buttons["Paste picture"]
        XCTAssertTrue(paste.waitForExistence(timeout: 5))
        paste.tap()
        XCTAssertTrue(remove.waitForExistence(timeout: 5))

        switchTab()
        XCTAssertTrue(stop.waitForExistence(timeout: 10))
        XCTAssertFalse(remove.exists)

        switchTab()
        XCTAssertTrue(stop.waitForNonExistence(timeout: 10))
        XCTAssertTrue(remove.waitForExistence(timeout: 5))
    }

    @MainActor
    func testHidesAndRestoresToolCallsWhileTheSessionWorks() {
        continueAfterFailure = false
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
        // Hold the menu across one read of the working session.
        Thread.sleep(forTimeInterval: 4)
        let openMenu = XCTAttachment(screenshot: app.screenshot())
        openMenu.name = "coding-session-menu-after-read"
        openMenu.lifetime = .keepAlways
        add(openMenu)
        hide.tap()
        XCTAssertTrue(toolCall.waitForNonExistence(timeout: 10))

        actions.tap()
        let show = app.buttons["Show tool calls"]
        XCTAssertTrue(show.waitForExistence(timeout: 5))
        XCTAssertTrue(show.isEnabled)
        show.tap()
        actions.tap()
        XCTAssertTrue(app.buttons["Hide tool calls"].waitForExistence(timeout: 5))
    }

    /// Whether a press on the middle of the element reaches it: the bars at the
    /// top and the bottom float over the list.
    @MainActor
    private func isInReach(_ element: XCUIElement, in app: XCUIApplication) -> Bool {
        let place = element.frame.midY / app.frame.height
        return place > 0.16 && place < 0.8 && element.isHittable
    }

    /// Drags by parts of a screen: a swipe can jump past a row, and at the
    /// largest text size a card is several screens long.
    @MainActor
    private func scroll(to element: XCUIElement, in app: XCUIApplication) {
        for _ in 0..<30 {
            let ends: (from: CGFloat, to: CGFloat)
            if !element.exists {
                ends = (0.78, 0.25)
            } else if isInReach(element, in: app) {
                return
            } else {
                ends = element.frame.midY > app.frame.midY ? (0.7, 0.45) : (0.45, 0.7)
            }
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: ends.from))
                .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: ends.to)))
        }
        XCTFail("\(element) cannot be scrolled to")
    }

    /// Looks up the transcript and then down it: once the calls are back, the
    /// place it was left at can be on either side of this one.
    @MainActor
    private func reveal(_ toolCall: XCUIElement, in app: XCUIApplication) {
        if toolCall.waitForExistence(timeout: 3) { return }
        let transcript = app.scrollViews.firstMatch
        for ends in [(from: 0.35, to: 0.65), (from: 0.65, to: 0.35)] {
            for _ in 0..<12 {
                transcript.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: ends.from))
                    .press(forDuration: 0.05, thenDragTo: transcript.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: ends.to)))
                if toolCall.exists { return }
            }
        }
        XCTFail("the tool call is not in the transcript")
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
