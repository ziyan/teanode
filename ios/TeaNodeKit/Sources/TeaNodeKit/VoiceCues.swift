import Foundation

/// VoiceCueTexts are the few words a call says by itself, in the agent's
/// voice and language, without asking the model: the server sends them on
/// the call's `ready` event (`voiceCues`). A server that does not know them
/// sends none, and the call goes on as it always did.
public struct VoiceCueTexts: Decodable, Sendable, Equatable {
    /// Said when the call connects.
    public let greetingText: String
    /// Said when nothing of the answer is heard a moment after the person
    /// finished.
    public let acknowledgementTexts: [String]
    /// Said at once when the person speaks while the agent is still working
    /// on what they said before.
    public let busyAcknowledgementTexts: [String]
    /// Said when a turn has worked a while and nothing was heard.
    public let stillWorkingTexts: [String]
    /// The small sounds made while the person talks at length.
    public let backchannelTexts: [String]
    /// Lowercase words that a turn contains when an acknowledgement before
    /// its answer would sound wrong ("thanks", "goodbye").
    public let noAcknowledgementPhrases: [String]

    public init(
        greetingText: String = "", acknowledgementTexts: [String] = [], busyAcknowledgementTexts: [String] = [], stillWorkingTexts: [String] = [],
        backchannelTexts: [String] = [], noAcknowledgementPhrases: [String] = []
    ) {
        self.greetingText = greetingText
        self.acknowledgementTexts = acknowledgementTexts
        self.busyAcknowledgementTexts = busyAcknowledgementTexts
        self.stillWorkingTexts = stillWorkingTexts
        self.backchannelTexts = backchannelTexts
        self.noAcknowledgementPhrases = noAcknowledgementPhrases
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        greetingText = try container.decodeIfPresent(String.self, forKey: .greetingText) ?? ""
        acknowledgementTexts = try container.decodeIfPresent([String].self, forKey: .acknowledgementTexts) ?? []
        busyAcknowledgementTexts = try container.decodeIfPresent([String].self, forKey: .busyAcknowledgementTexts) ?? []
        stillWorkingTexts = try container.decodeIfPresent([String].self, forKey: .stillWorkingTexts) ?? []
        backchannelTexts = try container.decodeIfPresent([String].self, forKey: .backchannelTexts) ?? []
        noAcknowledgementPhrases = try container.decodeIfPresent([String].self, forKey: .noAcknowledgementPhrases) ?? []
    }

    private enum CodingKeys: String, CodingKey {
        case greetingText, acknowledgementTexts, busyAcknowledgementTexts, stillWorkingTexts, backchannelTexts, noAcknowledgementPhrases
    }

    /// The prefix of the answer segment id each cue is asked for under:
    /// `cue-0`, `cue-1` and so on.
    public static let segmentIdPrefix = "cue-"

    /// The texts of one kind of cue, without empty ones.
    public func texts(for kind: VoiceCueKind) -> [String] {
        let texts: [String]
        switch kind {
        case .greeting: texts = [greetingText]
        case .acknowledgement: texts = acknowledgementTexts
        case .busyAcknowledgement: texts = busyAcknowledgementTexts
        case .stillWorking: texts = stillWorkingTexts
        case .backchannel: texts = backchannelTexts
        }
        return texts.map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
    }

    /// Every distinct text of every kind, in the order they are asked for:
    /// the greeting first, so that it is heard first.
    public var distinctTexts: [String] {
        var seen = Set<String>()
        var distinct: [String] = []
        for kind in VoiceCueKind.allCases {
            for text in texts(for: kind) where seen.insert(text).inserted {
                distinct.append(text)
            }
        }
        return distinct
    }

    /// Whether what the person said is a thanks or a goodbye, which an
    /// acknowledgement before the answer would not fit.
    public func isAcknowledgementSkipped(for transcript: String) -> Bool {
        let lowercased = transcript.lowercased()
        return noAcknowledgementPhrases.contains { phrase in
            let lowercasedPhrase = phrase.lowercased().trimmingCharacters(in: .whitespacesAndNewlines)
            return !lowercasedPhrase.isEmpty && lowercased.contains(lowercasedPhrase)
        }
    }
}

/// VoiceCueKind is why a cue is played.
public enum VoiceCueKind: CaseIterable, Sendable {
    case greeting, acknowledgement, busyAcknowledgement, stillWorking, backchannel
}

/// VoiceCueRotation chooses the next cue of a kind, going round its list so
/// that the same one never plays twice in a row.
public struct VoiceCueRotation: Sendable {
    private var lastTexts: [VoiceCueKind: String] = [:]

    public init() {}

    /// The next of `texts` for `kind` whose audio `isAvailable`, or nil when
    /// none is.
    public mutating func next(for kind: VoiceCueKind, from texts: [String], isAvailable: (String) -> Bool = { _ in true }) -> String? {
        let candidates = texts.filter(isAvailable)
        guard !candidates.isEmpty else { return nil }
        var chosen = candidates[0]
        if let lastText = lastTexts[kind], let index = candidates.firstIndex(of: lastText) {
            chosen = candidates[(index + 1) % candidates.count]
        }
        lastTexts[kind] = chosen
        return chosen
    }
}

/// VoiceCueSituation is what a call is doing when a cue might play.
public struct VoiceCueSituation: Sendable, Equatable {
    public var isMuted: Bool
    /// A speechStarted has come without its speechStopped.
    public var isPersonTalking: Bool
    public var isCuePlaying: Bool
    /// Answer audio is playing.
    public var isAnswerAudioPlaying: Bool
    /// Answer audio is asked for or waiting, and not yet playing.
    public var isAnswerAudioQueued: Bool

    public init(
        isMuted: Bool = false, isPersonTalking: Bool = false, isCuePlaying: Bool = false, isAnswerAudioPlaying: Bool = false,
        isAnswerAudioQueued: Bool = false
    ) {
        self.isMuted = isMuted
        self.isPersonTalking = isPersonTalking
        self.isCuePlaying = isCuePlaying
        self.isAnswerAudioPlaying = isAnswerAudioPlaying
        self.isAnswerAudioQueued = isAnswerAudioQueued
    }
}

/// VoiceCuePolicy holds when a cue may play. Nothing plays while the
/// microphone is muted, there is never more than one cue at a time, and a
/// cue never starts over answer audio.
public enum VoiceCuePolicy {
    /// How long after a new turn was sent an acknowledgement waits for the
    /// answer to start.
    public static let acknowledgementDelayMS = 700
    /// How long nothing is heard before the call says it is still working.
    public static let stillWorkingAfterMS = 7000
    /// The least time between two still-working cues.
    public static let stillWorkingBetweenMS = 20000
    /// The most still-working cues in one turn.
    public static let stillWorkingPerTurn = 2
    /// How long a cue takes to fade out when an answer starts.
    public static let cueFadeMS = 80
    /// How loud a cue plays against an answer.
    public static let cueGain: Float = 1
    /// How loud a backchannel plays against an answer.
    public static let backchannelGain: Float = 0.4
    /// The longest a hang-up waits for the turn's answer, after the agent
    /// asked for it.
    public static let hangUpDeadlineMS = 8000

    private static func isQuiet(_ situation: VoiceCueSituation) -> Bool {
        !situation.isMuted && !situation.isPersonTalking && !situation.isCuePlaying && !situation.isAnswerAudioPlaying
    }

    /// The greeting plays unless the person has begun to talk or an answer
    /// is playing.
    public static func mayPlayGreeting(hasPersonSpoken: Bool, situation: VoiceCueSituation) -> Bool {
        !hasPersonSpoken && isQuiet(situation) && !situation.isAnswerAudioQueued
    }

    /// An acknowledgement, once its delay has passed.
    public static func mayPlayAcknowledgement(hasAnswerAudioStarted: Bool, situation: VoiceCueSituation) -> Bool {
        !hasAnswerAudioStarted && isQuiet(situation)
    }

    public static func mayPlayBusyAcknowledgement(situation: VoiceCueSituation) -> Bool {
        isQuiet(situation)
    }

    /// A backchannel is made while the person talks, so only the others
    /// that make a sound stop it.
    public static func mayPlayBackchannel(situation: VoiceCueSituation) -> Bool {
        !situation.isMuted && !situation.isCuePlaying && !situation.isAnswerAudioPlaying && !situation.isAnswerAudioQueued
    }
}

/// StillWorkingPlanner decides when a turn that works and says nothing gets
/// a "still working" cue: after seven seconds of nothing heard, at most once
/// in twenty seconds and twice in a turn.
public struct StillWorkingPlanner: Sendable {
    private var lastSoundAtMS = 0
    private var lastCueAtMS: Int?
    private var cueCount = 0

    public init() {}

    /// A new turn began.
    public mutating func turnStarted(atMS nowMS: Int) {
        lastSoundAtMS = nowMS
        cueCount = 0
    }

    /// Something (an answer, a cue) played or stopped playing.
    public mutating func soundHeard(atMS nowMS: Int) {
        lastSoundAtMS = nowMS
    }

    /// Whether to play the cue now; when it says yes it counts it played.
    public mutating func isTime(atMS nowMS: Int, isTurnRunning: Bool, situation: VoiceCueSituation) -> Bool {
        guard isTurnRunning, cueCount < VoiceCuePolicy.stillWorkingPerTurn else { return false }
        guard !situation.isMuted, !situation.isPersonTalking, !situation.isCuePlaying, !situation.isAnswerAudioPlaying, !situation.isAnswerAudioQueued
        else { return false }
        guard nowMS - lastSoundAtMS >= VoiceCuePolicy.stillWorkingAfterMS else { return false }
        if let lastCueAtMS, nowMS - lastCueAtMS < VoiceCuePolicy.stillWorkingBetweenMS { return false }
        lastCueAtMS = nowMS
        lastSoundAtMS = nowMS
        cueCount += 1
        return true
    }
}

/// BackchannelTiming decides when a "mm-hmm" fits: well into a long stretch
/// of speech, at a pause, not too often. It is the dashboard's, kept apart
/// from the audio so that it can be told the time.
public struct BackchannelTiming: Sendable {
    /// How long the person has to have been talking before the first sound.
    public static let talkingBeforeMS = 4000
    /// The least time between two sounds.
    public static let betweenSoundsMS = 6000
    /// How long a pause in their speech must last for a sound to fit in it.
    public static let pauseMS = 250
    /// How quiet, against how loud they have been talking, a pause is.
    public static let pauseShare: Float = 0.25

    private var talkingSinceMS: Int?
    private var quietSinceMS: Int?
    private var lastSoundAtMS = Int.min / 2
    private var loudestRootMeanSquare: Float = 0

    public init() {}

    public mutating func speechStarted(atMS nowMS: Int) {
        if talkingSinceMS == nil { talkingSinceMS = nowMS }
        quietSinceMS = nil
    }

    public mutating func speechStopped() {
        talkingSinceMS = nil
        quietSinceMS = nil
        loudestRootMeanSquare = 0
    }

    /// Takes how loud the microphone is now and says whether to make a
    /// sound now. `isAllowed` is false while something else forbids a sound
    /// (an answer, a mute); the pause is then not used up.
    public mutating func isTime(atMS nowMS: Int, rootMeanSquare: Float, isAllowed: Bool = true) -> Bool {
        guard let talkingSinceMS else { return false }
        // How loud they talk, slowly forgotten.
        loudestRootMeanSquare = max(rootMeanSquare, loudestRootMeanSquare * 0.995)
        let isQuiet = loudestRootMeanSquare > 0 && rootMeanSquare < loudestRootMeanSquare * Self.pauseShare
        guard isQuiet else {
            quietSinceMS = nil
            return false
        }
        if quietSinceMS == nil { quietSinceMS = nowMS }
        guard isAllowed else { return false }
        guard nowMS - talkingSinceMS >= Self.talkingBeforeMS else { return false }
        guard nowMS - lastSoundAtMS >= Self.betweenSoundsMS else { return false }
        guard let quietSinceMS, nowMS - quietSinceMS >= Self.pauseMS else { return false }
        lastSoundAtMS = nowMS
        self.quietSinceMS = nil
        return true
    }
}

/// VoiceCueEcho takes out of what the person said the cues the microphone
/// heard back: when an utterance overlapped a cue, the cue's words are not
/// the person's.
public enum VoiceCueEcho {
    private struct Word {
        let text: String
        let range: Range<String.Index>
    }

    /// The words of a text: runs of letters and digits, and each character
    /// of Chinese or Japanese on its own, lowercased.
    private static func words(of text: String) -> [Word] {
        var words: [Word] = []
        var runStart: String.Index?
        var index = text.startIndex
        func closeRun(at end: String.Index) {
            if let start = runStart {
                words.append(Word(text: text[start..<end].lowercased(), range: start..<end))
                runStart = nil
            }
        }
        while index < text.endIndex {
            let character = text[index]
            let next = text.index(after: index)
            if isCJK(character) {
                closeRun(at: index)
                words.append(Word(text: String(character), range: index..<next))
            } else if character.isLetter || character.isNumber {
                if runStart == nil { runStart = index }
            } else {
                closeRun(at: index)
            }
            index = next
        }
        closeRun(at: text.endIndex)
        return words
    }

    private static func isCJK(_ character: Character) -> Bool {
        character.unicodeScalars.contains { scalar in
            (0x3040...0x30FF).contains(scalar.value) || (0x3400...0x9FFF).contains(scalar.value) || (0xF900...0xFAFF).contains(scalar.value)
        }
    }

    /// `transcript` without the words of each of `cueTexts`, whole words,
    /// whatever the case or the punctuation. What is left is empty when
    /// nothing but a cue was heard.
    public static func removing(_ cueTexts: [String], from transcript: String) -> String {
        // Longer cues first, so that "Mm, okay." goes before "Okay.".
        let cueWords = cueTexts.map { words(of: $0).map(\.text) }.filter { !$0.isEmpty }.sorted { $0.count > $1.count }
        var remaining = transcript
        for cue in cueWords {
            let heard = words(of: remaining)
            var removed: [Range<String.Index>] = []
            var index = 0
            while index + cue.count <= heard.count {
                if (0..<cue.count).allSatisfy({ heard[index + $0].text == cue[$0] }) {
                    let start = heard[index].range.lowerBound
                    var end = heard[index + cue.count - 1].range.upperBound
                    // The punctuation that closed the cue goes with it.
                    while end < remaining.endIndex, ".,!?;:、。，！？".contains(remaining[end]) {
                        end = remaining.index(after: end)
                    }
                    removed.append(start..<end)
                    index += cue.count
                } else {
                    index += 1
                }
            }
            for range in removed.reversed() {
                remaining.removeSubrange(range)
            }
        }
        let leadingSeparators = CharacterSet.whitespacesAndNewlines.union(CharacterSet(charactersIn: ".,!?;:、。，！？-"))
        let trailingSeparators = CharacterSet.whitespacesAndNewlines.union(CharacterSet(charactersIn: ",;:、，-"))
        var cleaned = remaining.replacingOccurrences(of: #"\s+"#, with: " ", options: .regularExpression)
        while let first = cleaned.unicodeScalars.first, leadingSeparators.contains(first) {
            cleaned.unicodeScalars.removeFirst()
        }
        while let last = cleaned.unicodeScalars.last, trailingSeparators.contains(last) {
            cleaned.unicodeScalars.removeLast()
        }
        return words(of: cleaned).isEmpty ? "" : cleaned
    }
}

/// VoiceHangUpPlan is a hang-up the agent asked for (its `end_call`): it
/// happens once the turn is done and its answer has played, or at the
/// latest eight seconds after, and is cancelled if the person is heard
/// talking before.
public struct VoiceHangUpPlan: Sendable {
    public private(set) var runId: String?
    private var askedAtMS = 0

    public init() {}

    public var isPending: Bool { runId != nil }

    public mutating func asked(runId: String, atMS nowMS: Int) {
        guard self.runId == nil else { return }
        self.runId = runId
        askedAtMS = nowMS
    }

    public mutating func cancel() {
        runId = nil
    }

    public func isDue(atMS nowMS: Int, isTurnDone: Bool, isAnswerFinished: Bool) -> Bool {
        guard isPending else { return false }
        return (isTurnDone && isAnswerFinished) || nowMS - askedAtMS >= VoiceCuePolicy.hangUpDeadlineMS
    }
}
