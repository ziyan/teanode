import XCTest

@testable import TeaNodeKit

final class CodingActivityHourTests: XCTestCase {
    func testLatestReadingLooksBackOnlyOneHalfHour() {
        func reading(_ counts: [Double?]) -> Double? {
            CodingProjectActivity(activityStartsAt: "2024-01-01T00:00:00Z", activityStepMinutes: 30,
                                  workingSessionCounts: counts, mergedAts: [], mergedItems: nil).latestReading
        }
        XCTAssertEqual(reading([3, nil]), 3)
        XCTAssertEqual(reading([3, 0]), 0)
        XCTAssertNil(reading([3, nil, nil]))
        XCTAssertNil(reading([]))
    }

    func testPartialHoursAndClockBoundaryInHalfHourZone() throws {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = try XCTUnwrap(TimeZone(identifier: "Asia/Kolkata"))
        let boundary = "2024-01-01T00:30:00Z"
        let later = "2024-01-01T01:03:00Z"
        let current = "2024-01-01T02:30:00Z"
        let activity = CodingProjectActivity(
            activityStartsAt: "2024-01-01T00:00:00Z", activityStepMinutes: 30,
            workingSessionCounts: [nil, 2, 4, nil, 0, 3], mergedAts: [boundary, boundary, later, current],
            mergedItems: [
                .init(itemLabel: "#1", itemTitle: "First", itemUrl: "https://example.org/1", mergedAt: boundary),
                .init(itemLabel: "#2", itemTitle: "Second", itemUrl: "https://example.org/2", mergedAt: later),
            ])
        let hours = activity.hours(calendar: calendar)
        XCTAssertEqual(hours.map(\.average), [nil, 3, 0, 3])
        XCTAssertEqual(hours.map(\.mergedCount), [0, 3, 0, 1])
        XCTAssertEqual(hours.filter(\.isTimeLabel).map(\.id), [try XCTUnwrap(ServerTime.date(boundary))])
        XCTAssertEqual(hours.flatMap(\.items).map(\.itemLabel), ["#2", "#1"])
        XCTAssertEqual(hours.first?.span, 0.0..<(1.0 / 6))
        XCTAssertEqual(hours.last?.span, (5.0 / 6)..<1.0)
    }

    func testBothPartialHalfHoursInTheLastDay() throws {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = try XCTUnwrap(TimeZone(secondsFromGMT: 0))
        let activity = CodingProjectActivity(
            activityStartsAt: "2024-01-01T00:30:00Z", activityStepMinutes: 30,
            workingSessionCounts: [1] + Array(repeating: nil, count: 47) + [4],
            mergedAts: ["2024-01-01T00:58:00Z", "2024-01-02T00:20:00Z"], mergedItems: nil)
        let hours = activity.hours(calendar: calendar)
        XCTAssertEqual(hours.count, 25)
        XCTAssertEqual(hours.compactMap(\.average), [1, 4])
        XCTAssertEqual(hours.first?.mergedCount, 1)
        XCTAssertEqual(hours.last?.mergedCount, 1)
        XCTAssertEqual(hours.last?.span, (47.0 / 49)..<1.0)
    }

    func testRepeatedHourWithAndWithoutMerges() throws {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = try XCTUnwrap(TimeZone(identifier: "America/New_York"))
        for mergeCount in [0, 100] {
            let timestamps = Array(repeating: "2024-11-03T06:00:00Z", count: mergeCount)
            let activity = CodingProjectActivity(
                activityStartsAt: "2024-11-03T04:00:00Z", activityStepMinutes: 30,
                workingSessionCounts: Array(repeating: 2, count: 48), mergedAts: timestamps, mergedItems: nil)
            let hours = activity.hours(calendar: calendar)
            XCTAssertEqual(hours.count, 24)
            XCTAssertEqual(hours.prefix(4).map { calendar.component(.hour, from: $0.id) }, [0, 1, 1, 2])
            XCTAssertEqual(hours.prefix(4).map(\.mergedCount), [0, 0, mergeCount, 0])
            XCTAssertTrue(hours.flatMap(\.items).isEmpty)
        }
    }

    func testOlderServerKeepsTimesWithoutItems() throws {
        XCTAssertTrue(Documents.getCodingProject.contains("mergedItems { itemLabel itemTitle itemUrl mergedAt }"))
        XCTAssertFalse(Documents.getCodingProjectBeforeMergedItems.contains("mergedItems"))
        XCTAssertTrue(Documents.getCodingProjectBeforeMergedItems.contains("mergedAts"))
        XCTAssertFalse(Documents.getCodingProjectBeforeStatus.contains("mergedAts"))
        let json = #"{"activityStartsAt":"2024-01-01T00:00:00Z","activityStepMinutes":30,"workingSessionCounts":[1],"mergedAts":[]}"#
        XCTAssertNil(try JSONDecoder().decode(CodingProjectActivity.self, from: Data(json.utf8)).mergedItems)
    }
}
