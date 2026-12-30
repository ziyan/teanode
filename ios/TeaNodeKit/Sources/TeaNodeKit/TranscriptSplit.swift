/// Keep each row in its original stack so an incoming line does not reset
/// an open tool result or a choice the person is still making.
public struct TranscriptSplit: Sendable {
    private let firstMeasuredId: String?
    private let earlierIds: Set<String>

    public init(openingIds: [String]) {
        firstMeasuredId = openingIds.last
        earlierIds = Set(openingIds.dropLast())
    }

    public func lazyCount(in ids: [String]) -> Int {
        if let firstMeasuredId, let position = ids.firstIndex(of: firstMeasuredId) { return position }
        // A deleted or confirmed local line can lose its id. Keep its replacement
        // and any newer lines after the nearest surviving earlier row.
        guard let previous = ids.lastIndex(where: earlierIds.contains) else { return 0 }
        return previous + 1
    }
}
