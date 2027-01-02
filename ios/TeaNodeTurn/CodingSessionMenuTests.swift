import XCTest

@_silgen_name("notify_register_check")
private func registerFastReadNotification(_ name: UnsafePointer<CChar>, _ token: UnsafeMutablePointer<Int32>) -> UInt32
@_silgen_name("notify_get_state")
private func getFastReadNotificationState(_ token: Int32, _ state: UnsafeMutablePointer<UInt64>) -> UInt32
@_silgen_name("notify_cancel")
private func cancelFastReadNotification(_ token: Int32) -> UInt32

final class FastDemoReadEvents: @unchecked Sendable {
    private var token: Int32 = 0

    init(name: String = "com.teanode.tests.fast-herdr-read") {
        name.withCString { pointer in
            _ = registerFastReadNotification(pointer, &token)
        }
    }

    deinit { _ = cancelFastReadNotification(token) }

    func count() -> UInt64 {
        var state: UInt64 = 0
        _ = getFastReadNotificationState(token, &state)
        return state
    }
}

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
            let destination = route == .project ? app.navigationBars["Garden"] : coding
            func shownBars() -> [String] { app.navigationBars.allElementsBoundByIndex.map(\.identifier) }
            func swipeBack() {
                app.coordinate(withNormalizedOffset: CGVector(dx: 0, dy: 0.5))
                    .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.5)))
            }
            if swipe {
                let barsBefore = shownBars()
                swipeBack()
                // A simulator just started may lose a swipe. Only a page that did not
                // move is swiped again: one that went to the wrong page still fails.
                if !destination.waitForExistence(timeout: 5), shownBars() == barsBefore {
                    XCTContext.runActivity(named: "The swipe was lost, once more") { _ in swipeBack() }
                }
            } else {
                back.tap()
            }
            if !destination.waitForExistence(timeout: 5) {
                let screen = XCTAttachment(screenshot: app.screenshot())
                screen.name = "Back \(route) swipe \(swipe)"
                add(screen)
                let bars = shownBars()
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
    func testFeedPicturesScrollWithoutDismissingTheCard() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "feed", "-TeaNodeScreen", "feed-gallery"]
        app.launch()
        let first = app.images["Platform 1"]
        let second = app.images["Platform 2"]
        XCTAssertTrue(first.waitForExistence(timeout: Self.firstScreenTimeout))
        XCTAssertTrue(first.wait(for: \.isHittable, toEqual: true, timeout: 5))
        let card = app.staticTexts["Open-source maps add indoor floors"]
        XCTAssertTrue(card.exists)
        XCTAssertTrue(second.exists)
        let cardX = card.frame.minX
        let stripY = first.frame.midY
        // The strip scrolls freely, so measure movement relative to the card.
        for distance in [-220.0, 220.0] {
            let before = second.frame.minX - card.frame.minX
            let start = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: app.frame.midX - distance / 2, dy: stripY))
            start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: distance, dy: 0)),
                        withVelocity: .slow, thenHoldForDuration: 0.3)
            XCTAssertTrue(card.exists)
            XCTAssertFalse(app.buttons["Undo"].exists)
            XCTAssertTrue(second.exists)
            let currentCardX = card.frame.minX
            XCTAssertEqual(currentCardX, cardX, accuracy: 2)
            let movement = second.frame.minX - currentCardX - before
            XCTAssertGreaterThan(distance < 0 ? -movement : movement, 20)
        }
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
                let original = hour.frame
                let start = hour.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: -80, dy: 0)),
                            withVelocity: .slow, thenHoldForDuration: 0.3)
                XCTAssertTrue(hour.wait(for: \.frame, toEqual: original, timeout: 5))
                XCTAssertTrue(app.buttons["Open project"].isEnabled)
                XCTAssertTrue(title.exists)
                // Cross the card's drag threshold in the first movement, as a busy phone can.
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 0, dy: -140)),
                            withVelocity: XCUIGestureVelocity(3200), thenHoldForDuration: 0.3)
                XCTAssertTrue(!hour.exists || hour.frame.midY < original.midY - 40)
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
        for _ in 0..<4 {
            let centerY = hour.exists ? hour.frame.midY : -1
            if centerY > height * 0.2 && centerY < height * 0.8 { break }
            let ends: (from: CGFloat, to: CGFloat) = centerY < height * 0.2 ? (0.35, 0.6) : (0.65, 0.4)
            let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: ends.from))
            let end = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: ends.to))
            start.press(forDuration: 0.05, thenDragTo: end, withVelocity: .slow, thenHoldForDuration: 0.3)
        }
        guard hour.exists else { XCTFail("Hour is not visible after four drags"); return .zero }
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
        func checkMergedWork() {
            let merged = app.staticTexts["1 merged"]
            // At the largest text size the lead and suggestions span several screens.
            for _ in 0..<24 {
                if merged.exists { return }
                app.swipeUp()
            }
            XCTAssertTrue(merged.exists)
        }
        checkMergedWork()

        // The pages underneath keep their own bars, so name the one to leave.
        app.navigationBars["Garden"].buttons["BackButton"].tap()
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: 10))
        let garden = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Garden")).firstMatch
        scroll(to: garden, in: app)
        garden.tap()
        XCTAssertTrue(content.waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 1)
        checkMergedWork()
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
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-team"]
        app.launch()

        let projectActions = app.buttons["Project actions"].firstMatch
        XCTAssertTrue(app.navigationBars["Coding"].waitForExistence(timeout: Self.firstScreenTimeout))
        scroll(to: projectActions, in: app)
        projectActions.tap()
        let openSession = app.collectionViews.buttons["Open a session"].firstMatch
        XCTAssertTrue(openSession.waitForExistence(timeout: 5))
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "coding-project-menu"
        screenshot.lifetime = .keepAlways
        add(screenshot)
        Thread.sleep(forTimeInterval: 6)
        openSession.tap()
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

    @MainActor
    func testCloseSessionConfirmationPointsAtActions() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session"]
        app.launch()

        let actions = app.buttons["Actions"]
        XCTAssertTrue(actions.waitForExistence(timeout: Self.firstScreenTimeout))
        actions.tap()
        let close = app.buttons["Close tab"].firstMatch
        XCTAssertTrue(close.waitForExistence(timeout: 5))
        close.tap()
        XCTAssertTrue(app.staticTexts["Close this coding session?"].waitForExistence(timeout: 5))
        let picture = XCTAttachment(screenshot: app.screenshot())
        picture.name = "coding-session-close-confirmation"
        picture.lifetime = .keepAlways
        add(picture)
    }

    @MainActor
    func testMenuActionsReachTheSessionDuringFastReads() {
        continueAfterFailure = false
        let reads = FastDemoReadEvents()
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session-working",
                               "-TeaNodeFastHerdrRead"]
        app.launch()

        let actions = app.buttons["Actions"]
        let toolCall = app.staticTexts.matching(NSPredicate(
            format: "label BEGINSWITH %@", "Bash: npm run screenshot -- footer")).firstMatch
        XCTAssertTrue(actions.waitForExistence(timeout: Self.firstScreenTimeout))
        reveal(toolCall, in: app)
        XCTAssertTrue(toolCall.waitForExistence(timeout: 10))

        var misses = 0
        var pressesAcrossReads = 0
        for attempt in 0..<16 {
            let wasVisible = toolCall.exists
            let isMenuOpen = app.buttons["Hide tool calls"].exists || app.buttons["Show tool calls"].exists
            if !isMenuOpen { actions.tap() }
            let item = app.buttons[wasVisible ? "Hide tool calls" : "Show tool calls"]
            guard item.waitForExistence(timeout: 3) else {
                misses += 1
                continue
            }
            let itemFrame = item.frame
            guard itemFrame.width.isFinite, itemFrame.height.isFinite,
                  itemFrame.width > 0, itemFrame.height > 0 else {
                misses += 1
                continue
            }
            let readsBeforePress = reads.count()
            item.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            let readsDuringPress = reads.count() - readsBeforePress
            if readsDuringPress > 0 { pressesAcrossReads += 1 }
            let changed = wasVisible ? toolCall.waitForNonExistence(timeout: 3)
                                     : toolCall.waitForExistence(timeout: 3)
            if !changed { misses += 1 }
            print("MENU_PRESS attempt=\(attempt) readsDuringPress=\(readsDuringPress) changed=\(changed)")
        }
        print("MENU_STRESS misses=\(misses) pressesAcrossReads=\(pressesAcrossReads)")
        XCTAssertGreaterThanOrEqual(pressesAcrossReads, 12)
        XCTAssertEqual(misses, 0, "A menu action was missed during fast session reads")
    }

    @MainActor
    func testNewTabSubmenuStaysOpenAcrossSessionReads() {
        continueAfterFailure = false
        let reads = FastDemoReadEvents()
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "coding", "-TeaNodeScreen", "coding-session-working",
                               "-TeaNodeFastHerdrRead"]
        app.launch()

        let actions = app.buttons["Actions"]
        XCTAssertTrue(actions.waitForExistence(timeout: Self.firstScreenTimeout))
        let toolCall = app.staticTexts.matching(NSPredicate(
            format: "label BEGINSWITH %@", "Bash: npm run screenshot -- footer")).firstMatch
        reveal(toolCall, in: app)
        XCTAssertTrue(toolCall.waitForExistence(timeout: 10))
        actions.tap()
        let newTab = app.buttons["New tab"]
        XCTAssertTrue(newTab.waitForExistence(timeout: 5))
        newTab.tap()
        let choice = app.buttons["Claude Code"]
        XCTAssertTrue(choice.waitForExistence(timeout: 5))
        let readCountBefore = reads.count()
        Thread.sleep(forTimeInterval: 10)
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "coding-new-tab-submenu-after-reads"
        screenshot.lifetime = .keepAlways
        add(screenshot)
        XCTAssertGreaterThanOrEqual(reads.count() - readCountBefore, 5)
        XCTAssertTrue(choice.exists && choice.isHittable, "A session read closed the open submenu")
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
