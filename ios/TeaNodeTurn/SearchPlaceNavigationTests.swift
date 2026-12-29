import XCTest

final class SearchPlaceNavigationTests: XCTestCase {
    @MainActor
    func testOpensAgentInstructionsFromSearchResult() {
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeTab", "search"]
        app.launch()

        let searchField = app.searchFields.firstMatch
        XCTAssertTrue(searchField.waitForExistence(timeout: 20))
        searchField.tap()
        searchField.typeText("Standing instructions")

        let place = app.buttons["Settings › Agent settings › Standing instructions"]
        XCTAssertTrue(place.waitForExistence(timeout: 10))
        place.tap()

        let instructions = app.descendants(matching: .any)
            .matching(NSPredicate(format: "label == %@ AND value CONTAINS %@", "Standing instructions", "Keep replies short"))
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
        XCTAssertTrue(searchField.waitForExistence(timeout: 20))
        searchField.tap()
        searchField.typeText("Domains")

        let place = app.buttons["Settings › Manage › Domains"]
        XCTAssertTrue(place.waitForExistence(timeout: 10))
        place.tap()

        XCTAssertTrue(app.staticTexts["example.com"].waitForExistence(timeout: 20))
    }
}
