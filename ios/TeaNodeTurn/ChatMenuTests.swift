import XCTest

final class ChatMenuTests: XCTestCase {
    @MainActor
    func testNotificationSubmenuStaysOpenAcrossChatReads() {
        continueAfterFailure = false
        let reads = FastDemoReadEvents(name: "com.teanode.tests.fast-chat-read")
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(en)", "-AppleLocale", "en_US",
                               "-TeaNodeDemo", "-TeaNodeScreen", "chat-group", "-TeaNodeFastChatRead"]
        app.launch()

        let options = app.buttons["Chat options"]
        XCTAssertTrue(options.waitForExistence(timeout: 60))
        options.tap()
        let notifications = app.buttons["Notifications"]
        XCTAssertTrue(notifications.waitForExistence(timeout: 5))
        notifications.tap()
        let level = app.buttons["Only mentions"]
        XCTAssertTrue(level.waitForExistence(timeout: 5))
        let readCountBefore = reads.count()
        Thread.sleep(forTimeInterval: 10)
        let readCountAfter = reads.count()
        print("CHAT_MENU reads=\(readCountAfter - readCountBefore)")
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "chat-notification-submenu-after-reads"
        screenshot.lifetime = .keepAlways
        add(screenshot)
        XCTAssertGreaterThanOrEqual(readCountAfter - readCountBefore, 5)
        XCTAssertTrue(level.exists, "A chat read closed the notification submenu")
    }
}
