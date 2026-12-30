import Foundation

public struct CodingActivityHour: Identifiable, Sendable {
    public let id: Date
    public let end: Date
    public let span: Range<Double>
    public let isTimeLabel: Bool
    public let average: Double?
    public let mergedCount: Int
    public let items: [CodingProjectActivity.MergedItem]
}

extension CodingProjectActivity {
    /// The current half hour may have just begun. Do not reach across a longer gap.
    public var latestReading: Double? {
        workingSessionCounts.suffix(2).compactMap { $0 }.last
    }

    /// Each local hour occupies its share of the plot, including partial hours at either end.
    public func hours(calendar: Calendar = .current) -> [CodingActivityHour] {
        guard let start = ServerTime.date(activityStartsAt), activityStepMinutes > 0, !workingSessionCounts.isEmpty else { return [] }
        let step = Double(activityStepMinutes) * 60
        let duration = step * Double(workingSessionCounts.count)
        guard duration <= 25 * 3600 else { return [] }
        let end = start.addingTimeInterval(duration)
        let merges = mergedAts.compactMap { ServerTime.date($0) }
        let items = (mergedItems ?? []).compactMap { item in ServerTime.date(item.mergedAt).map { ($0, item) } }
        var hours: [CodingActivityHour] = []
        var cursor = start
        while cursor < end, let hour = calendar.dateInterval(of: .hour, for: cursor), hour.end > cursor {
            let limit = min(hour.end, end)
            let interval = cursor..<limit
            let span = (cursor.timeIntervalSince(start) / duration)..<(limit.timeIntervalSince(start) / duration)
            let observations = workingSessionCounts.enumerated().compactMap { index, sessions in
                interval.contains(start.addingTimeInterval((Double(index) + 0.5) * step)) ? sessions : nil
            }
            let changes = items.filter { interval.contains($0.0) }.sorted { $0.0 > $1.0 }
            hours.append(CodingActivityHour(
                id: hour.start, end: hour.end, span: span,
                isTimeLabel: cursor == hour.start && calendar.component(.hour, from: cursor).isMultiple(of: 6),
                average: observations.isEmpty ? nil : observations.reduce(0, +) / Double(observations.count),
                mergedCount: merges.filter { interval.contains($0) }.count, items: changes.map { $0.1 }))
            cursor = limit
        }
        return hours
    }
}
