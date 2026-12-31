import XCTest

/// Turns the simulator on its side, for CI's photographs of the iPad held
/// sideways. Nothing but XCTest can turn a simulator, and it stays turned
/// once the test is done, so the screens after it are taken sideways.
final class TurnSideways: XCTestCase {
    @MainActor
    func testTurnsTheDeviceSideways() async throws {
        let app = XCUIApplication()
        let started = ContinuousClock.now
        print("Requesting landscapeLeft")
        XCUIDevice.shared.orientation = .landscapeLeft
        // The interface can still be upright after the device has turned.
        let deadline = ContinuousClock.now + .seconds(30)
        repeat {
            let orientation = XCUIDevice.shared.orientation
            let frame = app.frame
            if orientation == .landscapeLeft && frame.width > frame.height {
                print("Landscape frame \(frame) after \(started.duration(to: .now))")
                return
            }
            if ContinuousClock.now >= deadline {
                XCTFail("Expected landscapeLeft, got \(orientation) with app frame \(frame)")
                return
            }
            try await Task.sleep(for: .milliseconds(200))
        } while true
    }
}
