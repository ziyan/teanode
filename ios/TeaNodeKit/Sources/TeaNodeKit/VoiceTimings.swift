import Foundation

/// VoiceTurnMeasurement is where the time went in one spoken turn, from the
/// moment the person stopped talking to the moment they heard the answer. It
/// is told when each thing happened, on a monotonic clock in milliseconds,
/// and reports the waits between them to the server (`turnTiming` on the
/// voice socket), once.
public struct VoiceTurnMeasurement: Sendable, Equatable {
    public var agentRunId: String?
    public private(set) var speechStoppedAtMS: Int?
    public private(set) var transcriptFinalAtMS: Int?
    public private(set) var askedAtMS: Int?
    public private(set) var firstTextAtMS: Int?
    public private(set) var firstAnswerAudioAtMS: Int?
    public private(set) var firstCueAtMS: Int?
    public private(set) var isReported = false

    public init(speechStoppedAtMS: Int?, transcriptFinalAtMS: Int) {
        self.speechStoppedAtMS = speechStoppedAtMS
        self.transcriptFinalAtMS = transcriptFinalAtMS
    }

    /// Each of these keeps the first time it is told.
    public mutating func markAsked(atMS nowMS: Int) { askedAtMS = askedAtMS ?? nowMS }
    public mutating func markFirstText(atMS nowMS: Int) { firstTextAtMS = firstTextAtMS ?? nowMS }
    public mutating func markFirstAnswerAudio(atMS nowMS: Int) { firstAnswerAudioAtMS = firstAnswerAudioAtMS ?? nowMS }
    public mutating func markFirstCue(atMS nowMS: Int) { firstCueAtMS = firstCueAtMS ?? nowMS }

    /// The measurement has been sent; it is not sent again.
    public mutating func markReported() { isReported = true }

    private static func wait(from start: Int?, to end: Int?) -> Int? {
        guard let start, let end else { return nil }
        return max(0, end - start)
    }

    public var transcriptWaitMS: Int? { Self.wait(from: speechStoppedAtMS, to: transcriptFinalAtMS) }
    public var sendWaitMS: Int? { Self.wait(from: transcriptFinalAtMS, to: askedAtMS) }
    public var firstWordsWaitMS: Int? { Self.wait(from: askedAtMS, to: firstTextAtMS) }
    public var speechWaitMS: Int? { Self.wait(from: firstTextAtMS, to: firstAnswerAudioAtMS) }
    public var answerWaitMS: Int? { Self.wait(from: speechStoppedAtMS, to: firstAnswerAudioAtMS) }
    public var cueWaitMS: Int? { Self.wait(from: speechStoppedAtMS, to: firstCueAtMS) }

    /// The socket message that reports this turn, or nil when the turn's
    /// run is not known. A wait whose two ends were not both seen is left
    /// out.
    public func message(surface: String) -> String? {
        guard let agentRunId, !agentRunId.isEmpty else { return nil }
        var timing: [String: Any] = ["agentRunId": agentRunId, "surface": surface]
        let waits: [(String, Int?)] = [
            ("transcriptWaitMS", transcriptWaitMS), ("sendWaitMS", sendWaitMS), ("firstWordsWaitMS", firstWordsWaitMS),
            ("speechWaitMS", speechWaitMS), ("answerWaitMS", answerWaitMS), ("cueWaitMS", cueWaitMS),
        ]
        for (name, value) in waits {
            if let value { timing[name] = value }
        }
        let message: [String: Any] = ["voiceEvent": "turnTiming", "turnTiming": timing]
        guard let data = try? JSONSerialization.data(withJSONObject: message, options: [.sortedKeys]) else { return nil }
        return String(decoding: data, as: UTF8.self)
    }
}

/// VoiceTimings is what the server has kept of how long calls take to
/// answer (`ReadAgentVoiceTimings`).
public struct VoiceTimings: Decodable, Sendable, Equatable {
    public struct Overall: Decodable, Sendable, Equatable {
        public let turnCount: Int
        public let answerWait: Wait
    }

    public struct Wait: Decodable, Sendable, Equatable {
        public let sampleCount: Int
        public let medianMS: Int?
        public let ninetiethPercentMS: Int?
    }

    public let overall: Overall?

    /// The figures of the line the voice settings show: the median wait and
    /// the wait of the slowest tenth in seconds, and how many turns, or nil
    /// when there are no timings.
    public func summary(locale: Locale = .current) -> (medianSecondsText: String, slowestSecondsText: String, turnCount: Int)? {
        guard let overall, overall.turnCount > 0, let medianMS = overall.answerWait.medianMS else { return nil }
        let slowestMS = max(medianMS, overall.answerWait.ninetiethPercentMS ?? medianMS)
        return (Self.secondsText(milliseconds: medianMS, locale: locale), Self.secondsText(milliseconds: slowestMS, locale: locale), overall.turnCount)
    }

    /// Seconds with one decimal: 1400 is "1.4".
    public static func secondsText(milliseconds: Int, locale: Locale = .current) -> String {
        let formatter = NumberFormatter()
        formatter.locale = locale
        formatter.numberStyle = .decimal
        formatter.minimumFractionDigits = 1
        formatter.maximumFractionDigits = 1
        return formatter.string(from: NSNumber(value: Double(milliseconds) / 1000)) ?? String(milliseconds / 1000)
    }
}

extension Documents {
    public static let voiceTimings = """
        query { ReadAgentVoiceTimings { overall { turnCount answerWait { sampleCount medianMS ninetiethPercentMS } } } }
        """
}

extension Connection {
    public func voiceTimings() async throws -> VoiceTimings {
        struct Answer: Decodable, Sendable { let ReadAgentVoiceTimings: VoiceTimings }
        return try await execute(Documents.voiceTimings, as: Answer.self).ReadAgentVoiceTimings
    }
}
