import XCTest

final class CodingSessionMenuTests: XCTestCase {
    /// The first start of a fresh install takes half a minute on a busy Mac.
    private static let firstScreenTimeout: TimeInterval = 60

    private enum BackRoute: String {
        case remaining, later, asking, session, project, notification
    }

    @MainActor func testBackAfterTwoAnswers() { checkBack(.remaining) }
    @MainActor func testLastWithLater() { checkBack(.later) }
    @MainActor func testLastWithAskingSession() { checkBack(.asking) }
    @MainActor func testBackAfterSessionAnswer() { checkBack(.session) }
    @MainActor func testBackAfterProjectAnswer() { checkBack(.project) }
    @MainActor func testBackAfterNotificationAnswer() { checkBack(.notification) }

    @MainActor
    private func checkBack(_ route: BackRoute) {
        continueAfterFailure = false
        let app = XCUIApplication()
        let screen = switch route {
        case .project: "coding-project"
        case .notification: "coding-last-question"
        default: "coding-waiting"
        }
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", screen]
        app.launchEnvironment["QUESTION_ROUTE"] = route.rawValue
        if route == .notification { app.launchArguments.append("-TeaNodeQuestionNotification") }
        app.launch()
        let coding = app.navigationBars["Coding"]
        func button(_ words: String) -> XCUIElement {
            app.buttons.matching(NSPredicate(format: "label CONTAINS %@", words)).firstMatch
        }
        func open(_ words: String) {
            let row = button(words)
            scroll(to: row, in: app)
            row.tap()
        }
        func goBack(swipe: Bool) {
            let back = app.navigationBars.buttons["BackButton"].firstMatch
            XCTAssertEqual(back.label, route == .project ? "Garden" : "Coding")
            if swipe {
                app.coordinate(withNormalizedOffset: CGVector(dx: 0, dy: 0.5))
                    .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.5)))
            } else {
                back.tap()
            }
            let destination = route == .project ? app.navigationBars["Garden"] : coding
            if !destination.waitForExistence(timeout: 5) {
                let screen = XCTAttachment(screenshot: app.screenshot())
                screen.name = "Back \(route) swipe \(swipe)"
                add(screen)
                let bars = app.navigationBars.allElementsBoundByIndex.map(\.identifier)
                let buttons = app.buttons.allElementsBoundByIndex.map(\.label)
                let tree = XCTAttachment(string: app.debugDescription)
                tree.name = "Back elements \(route) swipe \(swipe)"
                add(tree)
                XCTFail("After \(route), swipe \(swipe), bars \(bars), buttons \(buttons)")
            }
        }

        if route != .notification {
            let parent = route == .project ? "Garden" : "Waiting on you"
            XCTAssertTrue(app.navigationBars[parent].waitForExistence(timeout: Self.firstScreenTimeout))
        }
        if route == .session {
            for swipe in [true, false] {
                if !swipe { open("waiting on you") }
                open("Footer links")
                let option = button("Underlined link")
                XCTAssertTrue(option.waitForExistence(timeout: 20))
                let expanded = app.buttons["Hide details"].firstMatch
                if !expanded.exists {
                    let details = app.buttons["Details"].firstMatch
                    scroll(to: details, in: app)
                    details.tap()
                    XCTAssertTrue(expanded.waitForExistence(timeout: 5))
                }
                scroll(to: option, in: app, isLastRow: true)
                let before = option.frame
                option.tap()
                XCTAssertTrue(option.wait(for: \.isEnabled, toEqual: true, timeout: 10))
                XCTAssertTrue(expanded.exists)
                XCTAssertEqual(option.frame.midY, before.midY, accuracy: 2)
                goBack(swipe: swipe)
            }
            return
        }

        if route != .notification { open("Keep the old gate") }
        let answer = button("Keep it")
        XCTAssertTrue(answer.waitForExistence(timeout: Self.firstScreenTimeout))
        answer.tap()
        if route == .remaining {
            XCTAssertTrue(app.navigationBars["2 to answer"].waitForExistence(timeout: 10))
            goBack(swipe: false)
            open("2 waiting on you")
            open("Paint the fence")
        }
        if route != .later && route != .asking {
            let next = button("Yes")
            XCTAssertTrue(next.waitForExistence(timeout: 10))
            next.tap()
        }
        XCTAssertTrue(app.navigationBars["1 to answer"].waitForExistence(timeout: 10))
        goBack(swipe: true)
        if route == .remaining {
            scroll(to: button("waiting on you"), in: app)
            XCTAssertTrue(button("1 waiting on you").waitForExistence(timeout: 5))
        }
        if route == .later || route == .asking {
            open("waiting on you")
            open("Paint the fence")
            XCTAssertTrue(app.navigationBars["1 to answer"].waitForExistence(timeout: 10))
            let last = button(route == .later ? "Ask me later" : "Yes")
            scroll(to: last, in: app, isLastRow: route == .later)
            last.tap()
            XCTAssertTrue(coding.waitForExistence(timeout: 2), "The last answer should return directly to Coding")
        }
    }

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
    func testPostponedQuestionKeepsOnlyItsOwnDraft() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-draft"]
        app.launch()
        let field = app.textFields.firstMatch
        XCTAssertTrue(app.navigationBars["2 to answer"].waitForExistence(timeout: Self.firstScreenTimeout))
        scroll(to: field, in: app)
        field.tap()
        field.typeText("Repair the gate")
        // Start above the keyboard and outside the field at the largest text size.
        func tapBelowField(_ button: XCUIElement) {
            for _ in 0..<5 {
                if button.exists && button.isHittable { break }
                app.coordinate(withNormalizedOffset: CGVector(dx: 0.03, dy: 0.5))
                    .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.03, dy: 0.16)))
            }
            button.tap()
        }
        tapBelowField(app.buttons["Ask me later"])
        XCTAssertTrue(app.navigationBars["1 to answer"].waitForExistence(timeout: 10))
        scroll(to: field, in: app)
        XCTAssertEqual(field.value as? String, field.placeholderValue)
        field.tap()
        field.typeText("Paint it blue")
        tapBelowField(app.buttons["Send answer"])
        XCTAssertTrue(app.staticTexts["Keep the old gate, or order a new one?"].waitForExistence(timeout: 10))
        scroll(to: field, in: app)
        XCTAssertEqual(field.value as? String, "Repair the gate")
    }

    @MainActor
    func testProjectReplyKeepsItsCursorAcrossTeamReads() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-reply-refresh"]
        app.launch()
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: Self.firstScreenTimeout))
        let reply = app.buttons["Reply"].firstMatch
        scroll(to: reply, in: app)
        reply.tap()
        let field = app.textFields.firstMatch
        scroll(to: field, in: app)
        field.tap()
        field.typeText("gates")
        field.coordinate(withNormalizedOffset: CGVector(dx: 0, dy: 0.5)).withOffset(CGVector(dx: 2, dy: 0)).tap()
        let checked = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "Checked at ")).firstMatch
        let previous = checked.label
        XCTAssertTrue(previous.hasPrefix("Checked at "))
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@ AND label != %@", "Checked at ", previous))
            .firstMatch.waitForExistence(timeout: 15))
        XCTAssertEqual(field.value as? String, "gates")
        field.typeText("2 ")
        XCTAssertEqual(field.value as? String, "2 gates")
    }

    @MainActor
    func testFeedDraftFollowsTheQuestionIntoCoding() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "feed", "-TeaNodeScreen", "feed-project-status"]
        app.launch()
        let openProject = app.buttons["Open project"].firstMatch
        XCTAssertTrue(openProject.waitForExistence(timeout: Self.firstScreenTimeout))
        let reply = app.buttons["Reply"].firstMatch
        scroll(to: reply, in: app)
        reply.tap()
        let field = app.textFields.firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("Repair the gate")
        openProject.tap()
        XCTAssertTrue(app.navigationBars["Garden"].waitForExistence(timeout: 10))
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Keep the old gate")).firstMatch
        scroll(to: row, in: app)
        row.tap()
        XCTAssertTrue(app.staticTexts["Keep the old gate, or order a new one?"].waitForExistence(timeout: 10))
        scroll(to: field, in: app)
        XCTAssertEqual(field.value as? String, "Repair the gate")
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
    func testProjectActivityByHour() {
        continueAfterFailure = false
        let app = XCUIApplication()
        let latestTitle = "Keep the pond filter running at night"
        for tab in ["feed", "coding"] {
            app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                                   "-TeaNodeDemo", "-TeaNodeTab", tab, "-TeaNodeScreen", "\(tab)-project-activity"]
            app.launch()
            let hour = app.buttons.matching(NSPredicate(format: "label ENDSWITH %@", "merged: 5")).firstMatch
            XCTAssertTrue(hour.waitForExistence(timeout: Self.firstScreenTimeout))
            hour.tap()
            XCTAssertTrue(hour.wait(for: \.isSelected, toEqual: true, timeout: 5))
            let latest = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", latestTitle)).firstMatch
            if tab == "coding" {
                let start = hour.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: -100, dy: 0)))
                let other = app.buttons.matching(NSPredicate(format: "label CONTAINS 'merged:' AND selected == YES")).firstMatch
                XCTAssertTrue(other.waitForExistence(timeout: 5))
                XCTAssertFalse(hour.isSelected)
                hour.tap()
                for _ in 0..<3 where !latest.exists { app.swipeUp() }
                XCTAssertTrue(latest.exists)
                let graphY = visibleHourCenter(hour, in: app).y
                let edge = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: 1, dy: graphY))
                edge.press(forDuration: 0.05, thenDragTo: edge.withOffset(CGVector(dx: app.frame.width * 0.85, dy: 0)))
                XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: 5))
            } else {
                XCTAssertFalse(latest.exists)
                hour.tap()
                XCTAssertTrue(hour.wait(for: \.isSelected, toEqual: false, timeout: 5))
                let title = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '24 hours until'")).firstMatch
                XCTAssertTrue(title.exists)
                let start = hour.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: -80, dy: 0)),
                            withVelocity: .slow, thenHoldForDuration: 0.3)
                XCTAssertTrue(title.exists)
                let before = hour.frame.midY
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -140)))
                XCTAssertTrue(!hour.exists || hour.frame.midY < before - 40)
                let center = visibleHourCenter(hour, in: app)
                let dismissal = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: center.x, dy: center.y))
                dismissal.press(forDuration: 0.05, thenDragTo: dismissal.withOffset(CGVector(dx: -app.frame.width * 0.55, dy: 0)))
                XCTAssertTrue(hour.waitForNonExistence(timeout: 5))
                app.terminate()
            }
        }
    }

    @MainActor
    private func visibleHourCenter(_ hour: XCUIElement, in app: XCUIApplication) -> CGPoint {
        // A sliver can be hittable while the center is behind the navigation bar.
        let height = app.frame.height
        if !hour.exists || hour.frame.midY < height * 0.3 { app.swipeDown() }
        let frame = hour.frame
        XCTAssertTrue(hour.isHittable && frame.midY > height * 0.2 && frame.midY < height * 0.8, "Hour frame \(frame)")
        return CGPoint(x: frame.midX, y: frame.midY)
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
            if visit == 1 {
                let details = app.buttons["Details"].firstMatch
                scroll(to: details, in: app)
                details.tap()
            }
            XCTAssertTrue(app.buttons["Hide details"].waitForExistence(timeout: 5))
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
    private func scroll(to element: XCUIElement, in app: XCUIApplication, isLastRow: Bool = false) {
        for _ in 0..<30 {
            let ends: (from: CGFloat, to: CGFloat)
            if !element.exists {
                ends = (0.78, 0.25)
            } else if isLastRow ? element.isHittable : isInReach(element, in: app) {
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
