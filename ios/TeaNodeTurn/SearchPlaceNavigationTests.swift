import XCTest

final class SearchPlaceNavigationTests: XCTestCase {
    @MainActor
    func testOpensAgentInstructionsFromSearchResult() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "search"]
        app.launch()

        let searchField = app.searchFields.firstMatch
        if !searchField.exists { app.swipeDown() }
        XCTAssertTrue(searchField.waitForExistence(timeout: 20))
        searchField.tap()
        searchField.typeText("Standing instructions")

        let place = app.buttons["Settings › Agent settings › Standing instructions"]
        XCTAssertTrue(place.waitForExistence(timeout: 10))
        place.tap()

        let destinationScreenshot = XCTAttachment(screenshot: app.screenshot())
        destinationScreenshot.name = "Agent instructions opened from Search"
        destinationScreenshot.lifetime = .keepAlways
        add(destinationScreenshot)

        XCTAssertTrue(app.navigationBars["Standing instructions"].waitForExistence(timeout: 20))
        let instructions = app.descendants(matching: .any)
            .matching(NSPredicate(format: "value CONTAINS %@", "Keep replies short"))
            .firstMatch
        XCTAssertTrue(instructions.waitForExistence(timeout: 20))
    }

    @MainActor
    func testOpensManageDomainsFromSearchResult() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "search"]
        app.launch()

        let searchField = app.searchFields.firstMatch
        if !searchField.exists { app.swipeDown() }
        XCTAssertTrue(searchField.waitForExistence(timeout: 20))
        searchField.tap()
        searchField.typeText("Domains")

        let place = app.buttons["Settings › Manage › Domains"]
        XCTAssertTrue(place.waitForExistence(timeout: 10))
        place.tap()

        XCTAssertTrue(app.staticTexts["example.com"].waitForExistence(timeout: 20))
    }
}
