import Foundation
import XCTest

@testable import TeaNodeKit

final class VoiceCueTests: XCTestCase {
    private let cues = VoiceCueTexts(
        greetingText: "Hi, Sam.", acknowledgementTexts: ["Okay.", "Sure.", "Mm, okay."], busyAcknowledgementTexts: ["Got it."],
        stillWorkingTexts: ["Still on it."], backchannelTexts: ["Mm-hmm.", "Uh-huh."], noAcknowledgementPhrases: ["thank", "bye"])

    func testTheReadyEventCarriesTheCuesAndAnOlderServerCarriesNone() throws {
        let ready = #"{"voiceEvent":"ready","voiceCues":{"greetingText":"Hi.","acknowledgementTexts":["Okay."],"noAcknowledgementPhrases":["bye"]}}"#
        let event = try JSONDecoder().decode(VoiceEvent.self, from: Data(ready.utf8))
        XCTAssertEqual(event.voiceCues?.greetingText, "Hi.")
        XCTAssertEqual(event.voiceCues?.acknowledgementTexts, ["Okay."])
        XCTAssertEqual(event.voiceCues?.backchannelTexts, [])
        let older = try JSONDecoder().decode(VoiceEvent.self, from: Data(#"{"voiceEvent":"ready"}"#.utf8))
        XCTAssertNil(older.voiceCues)
    }

    func testEveryDistinctTextIsAskedForOnceAndTheGreetingFirst() {
        let repeated = VoiceCueTexts(
            greetingText: "Hi.", acknowledgementTexts: ["Okay.", "Sure."], busyAcknowledgementTexts: ["Okay.", "Got it."], stillWorkingTexts: [],
            backchannelTexts: ["Mm-hmm."], noAcknowledgementPhrases: [])
        XCTAssertEqual(repeated.distinctTexts, ["Hi.", "Okay.", "Sure.", "Got it.", "Mm-hmm."])
    }

    func testAThanksOrAGoodbyeGetsNoAcknowledgement() {
        XCTAssertTrue(cues.isAcknowledgementSkipped(for: "Thanks, that's all"))
        XCTAssertTrue(cues.isAcknowledgementSkipped(for: "OK BYE"))
        XCTAssertFalse(cues.isAcknowledgementSkipped(for: "What is on my calendar tomorrow"))
        XCTAssertFalse(VoiceCueTexts(noAcknowledgementPhrases: [""]).isAcknowledgementSkipped(for: "anything"))
    }

    func testTheRotationGoesRoundAndNeverRepeatsTheLastOne() {
        var rotation = VoiceCueRotation()
        let texts = cues.acknowledgementTexts
        var played: [String] = []
        for _ in 0..<7 { played.append(rotation.next(for: .acknowledgement, from: texts)!) }
        XCTAssertEqual(played, ["Okay.", "Sure.", "Mm, okay.", "Okay.", "Sure.", "Mm, okay.", "Okay."])
        for index in 1..<played.count { XCTAssertNotEqual(played[index], played[index - 1]) }
    }

    func testTheRotationSkipsACueWhoseAudioIsNotThereAndKeepsKindsApart() {
        var rotation = VoiceCueRotation()
        XCTAssertEqual(rotation.next(for: .acknowledgement, from: ["Okay.", "Sure."], isAvailable: { $0 == "Sure." }), "Sure.")
        XCTAssertEqual(rotation.next(for: .busyAcknowledgement, from: ["Okay.", "Sure."]), "Okay.")
        XCTAssertNil(rotation.next(for: .stillWorking, from: ["Still on it."], isAvailable: { _ in false }))
    }

    func testAcknowledgementNeedsQuietAndNoAnswerStarted() {
        XCTAssertTrue(VoiceCuePolicy.mayPlayAcknowledgement(hasAnswerAudioStarted: false, situation: VoiceCueSituation()))
        XCTAssertFalse(VoiceCuePolicy.mayPlayAcknowledgement(hasAnswerAudioStarted: true, situation: VoiceCueSituation()))
        XCTAssertFalse(VoiceCuePolicy.mayPlayAcknowledgement(hasAnswerAudioStarted: false, situation: VoiceCueSituation(isMuted: true)))
        XCTAssertFalse(VoiceCuePolicy.mayPlayAcknowledgement(hasAnswerAudioStarted: false, situation: VoiceCueSituation(isPersonTalking: true)))
        XCTAssertFalse(VoiceCuePolicy.mayPlayAcknowledgement(hasAnswerAudioStarted: false, situation: VoiceCueSituation(isCuePlaying: true)))
        XCTAssertFalse(VoiceCuePolicy.mayPlayAcknowledgement(hasAnswerAudioStarted: false, situation: VoiceCueSituation(isAnswerAudioPlaying: true)))
    }

    func testTheGreetingWaitsForNobodyButNeverPlaysOverTalkOrAnAnswer() {
        XCTAssertTrue(VoiceCuePolicy.mayPlayGreeting(hasPersonSpoken: false, situation: VoiceCueSituation()))
        XCTAssertFalse(VoiceCuePolicy.mayPlayGreeting(hasPersonSpoken: true, situation: VoiceCueSituation()))
        XCTAssertFalse(VoiceCuePolicy.mayPlayGreeting(hasPersonSpoken: false, situation: VoiceCueSituation(isAnswerAudioPlaying: true)))
    }

    func testBusyAcknowledgementNeverPlaysOverAnAnswer() {
        XCTAssertTrue(VoiceCuePolicy.mayPlayBusyAcknowledgement(situation: VoiceCueSituation()))
        XCTAssertFalse(VoiceCuePolicy.mayPlayBusyAcknowledgement(situation: VoiceCueSituation(isAnswerAudioPlaying: true)))
        XCTAssertFalse(VoiceCuePolicy.mayPlayBusyAcknowledgement(situation: VoiceCueSituation(isMuted: true)))
    }

    func testStillWorkingWaitsSevenSecondsAndPlaysTwiceAtMostTwentySecondsApart() {
        var planner = StillWorkingPlanner()
        let quiet = VoiceCueSituation()
        planner.turnStarted(atMS: 1000)
        XCTAssertFalse(planner.isTime(atMS: 7999, isTurnRunning: true, situation: quiet))
        XCTAssertTrue(planner.isTime(atMS: 8000, isTurnRunning: true, situation: quiet))
        // Nothing was heard for seven seconds again, but not twenty since the last.
        XCTAssertFalse(planner.isTime(atMS: 15500, isTurnRunning: true, situation: quiet))
        XCTAssertFalse(planner.isTime(atMS: 27999, isTurnRunning: true, situation: quiet))
        XCTAssertTrue(planner.isTime(atMS: 28000, isTurnRunning: true, situation: quiet))
        // Twice in a turn.
        XCTAssertFalse(planner.isTime(atMS: 60000, isTurnRunning: true, situation: quiet))
        planner.turnStarted(atMS: 100000)
        XCTAssertTrue(planner.isTime(atMS: 107000, isTurnRunning: true, situation: quiet))
    }

    func testStillWorkingHoldsBackForSoundsAnswersTalkAndMute() {
        var planner = StillWorkingPlanner()
        planner.turnStarted(atMS: 0)
        planner.soundHeard(atMS: 5000)
        XCTAssertFalse(planner.isTime(atMS: 9000, isTurnRunning: true, situation: VoiceCueSituation()))
        XCTAssertFalse(planner.isTime(atMS: 12000, isTurnRunning: false, situation: VoiceCueSituation()))
        XCTAssertFalse(planner.isTime(atMS: 12000, isTurnRunning: true, situation: VoiceCueSituation(isAnswerAudioQueued: true)))
        XCTAssertFalse(planner.isTime(atMS: 12000, isTurnRunning: true, situation: VoiceCueSituation(isMuted: true)))
        XCTAssertFalse(planner.isTime(atMS: 12000, isTurnRunning: true, situation: VoiceCueSituation(isPersonTalking: true)))
        XCTAssertTrue(planner.isTime(atMS: 12000, isTurnRunning: true, situation: VoiceCueSituation()))
    }

    func testBackchannelWaitsForALongStretchAtAPauseAndNotTooOften() {
        var timing = BackchannelTiming()
        timing.speechStarted(atMS: 0)
        var now = 0
        // Loud speech for five seconds: no sound while they talk on.
        while now < 5000 {
            XCTAssertFalse(timing.isTime(atMS: now, rootMeanSquare: 0.2))
            now += 100
        }
        // A pause: not yet 250 ms, then it fits.
        XCTAssertFalse(timing.isTime(atMS: 5000, rootMeanSquare: 0.01))
        XCTAssertFalse(timing.isTime(atMS: 5200, rootMeanSquare: 0.01))
        XCTAssertTrue(timing.isTime(atMS: 5300, rootMeanSquare: 0.01))
        // Not again within six seconds.
        XCTAssertFalse(timing.isTime(atMS: 5400, rootMeanSquare: 0.2))
        XCTAssertFalse(timing.isTime(atMS: 6000, rootMeanSquare: 0.01))
        XCTAssertFalse(timing.isTime(atMS: 6400, rootMeanSquare: 0.01))
        XCTAssertFalse(timing.isTime(atMS: 11000, rootMeanSquare: 0.2))
        XCTAssertFalse(timing.isTime(atMS: 11100, rootMeanSquare: 0.01))
        XCTAssertTrue(timing.isTime(atMS: 11400, rootMeanSquare: 0.01))
    }

    func testBackchannelNeedsFourSecondsOfTalkingAndNoSoundWhenForbidden() {
        var early = BackchannelTiming()
        early.speechStarted(atMS: 0)
        _ = early.isTime(atMS: 0, rootMeanSquare: 0.2)
        XCTAssertFalse(early.isTime(atMS: 3000, rootMeanSquare: 0.01))
        XCTAssertFalse(early.isTime(atMS: 3400, rootMeanSquare: 0.01))

        var forbidden = BackchannelTiming()
        forbidden.speechStarted(atMS: 0)
        _ = forbidden.isTime(atMS: 0, rootMeanSquare: 0.2)
        XCTAssertFalse(forbidden.isTime(atMS: 5000, rootMeanSquare: 0.01, isAllowed: false))
        XCTAssertFalse(forbidden.isTime(atMS: 5400, rootMeanSquare: 0.01, isAllowed: false))
        // Allowed again, the pause that has lasted is used at once.
        XCTAssertTrue(forbidden.isTime(atMS: 5500, rootMeanSquare: 0.01, isAllowed: true))

        var stopped = BackchannelTiming()
        stopped.speechStarted(atMS: 0)
        stopped.speechStopped()
        XCTAssertFalse(stopped.isTime(atMS: 9000, rootMeanSquare: 0.01))
    }

    func testACueHeardBackIsTakenOutOfTheWordsWholeWordsOnly() {
        XCTAssertEqual(VoiceCueEcho.removing(["Okay."], from: "okay what time is it"), "what time is it")
        XCTAssertEqual(VoiceCueEcho.removing(["Okay."], from: "What time is it? Okay."), "What time is it?")
        XCTAssertEqual(VoiceCueEcho.removing(["Okay."], from: "Let's go to Tokyo and be okay"), "Let's go to Tokyo and be")
        XCTAssertEqual(VoiceCueEcho.removing(["Okay."], from: "That is okayish"), "That is okayish")
        XCTAssertEqual(VoiceCueEcho.removing(["Mm-hmm."], from: "I think mm hmm we should go"), "I think we should go")
        XCTAssertEqual(VoiceCueEcho.removing(["Mm-hmm.", "Uh-huh."], from: "Mm-hmm. Uh-huh."), "")
    }

    func testAnUtteranceThatWasOnlyACueIsEmpty() {
        XCTAssertEqual(VoiceCueEcho.removing(["Sure."], from: "Sure!"), "")
        XCTAssertEqual(VoiceCueEcho.removing(["Okay.", "Mm, okay."], from: "Mm, okay."), "")
        XCTAssertEqual(VoiceCueEcho.removing(["Okay."], from: "Hello there"), "Hello there")
    }

    func testCueWordsInChineseAndJapaneseAreRemovedToo() {
        XCTAssertEqual(VoiceCueEcho.removing(["好的。"], from: "好的。明天几点开会"), "明天几点开会")
        XCTAssertEqual(VoiceCueEcho.removing(["はい。"], from: "はい"), "")
        XCTAssertEqual(VoiceCueEcho.removing(["はい。"], from: "明日の予定を教えて"), "明日の予定を教えて")
    }

    func testAHangUpWaitsForTheTurnAndItsAnswerButNotPastEightSeconds() {
        var plan = VoiceHangUpPlan()
        XCTAssertFalse(plan.isDue(atMS: 99999, isTurnDone: true, isAnswerFinished: true))
        plan.asked(runId: "run-1", atMS: 1000)
        XCTAssertTrue(plan.isPending)
        XCTAssertFalse(plan.isDue(atMS: 2000, isTurnDone: false, isAnswerFinished: true))
        XCTAssertFalse(plan.isDue(atMS: 2000, isTurnDone: true, isAnswerFinished: false))
        XCTAssertTrue(plan.isDue(atMS: 2000, isTurnDone: true, isAnswerFinished: true))
        XCTAssertFalse(plan.isDue(atMS: 8999, isTurnDone: false, isAnswerFinished: false))
        XCTAssertTrue(plan.isDue(atMS: 9000, isTurnDone: false, isAnswerFinished: false))
    }

    func testAHangUpIsCancelledWhenThePersonSpeaks() {
        var plan = VoiceHangUpPlan()
        plan.asked(runId: "run-1", atMS: 0)
        plan.cancel()
        XCTAssertFalse(plan.isPending)
        XCTAssertFalse(plan.isDue(atMS: 20000, isTurnDone: true, isAnswerFinished: true))
    }

    func testTheTurnMeasurementReportsEveryWaitInWholeMilliseconds() throws {
        var measurement = VoiceTurnMeasurement(speechStoppedAtMS: 10_000, transcriptFinalAtMS: 10_400)
        measurement.agentRunId = "run-7"
        measurement.markAsked(atMS: 10_450)
        measurement.markFirstCue(atMS: 10_900)
        measurement.markFirstText(atMS: 11_300)
        measurement.markFirstText(atMS: 12_000)
        measurement.markFirstAnswerAudio(atMS: 11_800)
        let message = try XCTUnwrap(measurement.message(surface: "ios_voice"))
        let root = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(message.utf8)) as? [String: Any])
        XCTAssertEqual(root["voiceEvent"] as? String, "turnTiming")
        let timing = try XCTUnwrap(root["turnTiming"] as? [String: Any])
        XCTAssertEqual(timing["agentRunId"] as? String, "run-7")
        XCTAssertEqual(timing["surface"] as? String, "ios_voice")
        XCTAssertEqual(timing["transcriptWaitMS"] as? Int, 400)
        XCTAssertEqual(timing["sendWaitMS"] as? Int, 50)
        XCTAssertEqual(timing["firstWordsWaitMS"] as? Int, 850)
        XCTAssertEqual(timing["speechWaitMS"] as? Int, 500)
        XCTAssertEqual(timing["answerWaitMS"] as? Int, 1800)
        XCTAssertEqual(timing["cueWaitMS"] as? Int, 900)
    }

    func testAWaitWhoseEndsWereNotBothSeenIsLeftOutAndNoneIsNegative() throws {
        var measurement = VoiceTurnMeasurement(speechStoppedAtMS: nil, transcriptFinalAtMS: 5000)
        measurement.agentRunId = "run-8"
        measurement.markAsked(atMS: 4990)
        let message = try XCTUnwrap(measurement.message(surface: "ios_voice"))
        let timing = try XCTUnwrap(
            (JSONSerialization.jsonObject(with: Data(message.utf8)) as? [String: Any])?["turnTiming"] as? [String: Any])
        XCTAssertNil(timing["transcriptWaitMS"])
        XCTAssertNil(timing["answerWaitMS"])
        XCTAssertNil(timing["cueWaitMS"])
        XCTAssertNil(timing["firstWordsWaitMS"])
        XCTAssertEqual(timing["sendWaitMS"] as? Int, 0)
    }

    func testATurnWithoutARunIsNotReported() {
        let measurement = VoiceTurnMeasurement(speechStoppedAtMS: 0, transcriptFinalAtMS: 100)
        XCTAssertNil(measurement.message(surface: "ios_voice"))
    }

    func testTheTimingsLineSaysSecondsAndTurns() throws {
        let answer = #"{"overall":{"turnCount":37,"answerWait":{"sampleCount":37,"medianMS":1400,"ninetiethPercentMS":2600}}}"#
        let timings = try JSONDecoder().decode(VoiceTimings.self, from: Data(answer.utf8))
        let summary = try XCTUnwrap(timings.summary(locale: Locale(identifier: "en_US")))
        XCTAssertEqual(summary.medianSecondsText, "1.4")
        XCTAssertEqual(summary.slowestSecondsText, "2.6")
        XCTAssertEqual(summary.turnCount, 37)
    }

    func testNoTimingsShowNothing() throws {
        for answer in [
            #"{"overall":null}"#, #"{"overall":{"turnCount":0,"answerWait":{"sampleCount":0}}}"#,
            #"{"overall":{"turnCount":3,"answerWait":{"sampleCount":0,"medianMS":null,"ninetiethPercentMS":null}}}"#,
        ] {
            let timings = try JSONDecoder().decode(VoiceTimings.self, from: Data(answer.utf8))
            XCTAssertNil(timings.summary(locale: Locale(identifier: "en_US")), answer)
        }
    }

    func testTheEagernessIsSavedWithTheSilenceInTheSameChange() throws {
        let voice = try JSONDecoder().decode(
            AgentServerSettings.Voice.self,
            from: Data(
                #"{"enabled":true,"provider":"","transcriptionModel":"","silenceMS":600,"speechModel":"","speechVoice":"","askModel":"","eagerness":"high"}"#.utf8))
        var draft = AgentServerVoiceDraft(voice)
        XCTAssertEqual(draft.eagerness, "high")
        draft.eagerness = ""
        guard case .object(let parameters)? = draft.agentParameters["voice"] else { return XCTFail("no voice") }
        XCTAssertEqual(parameters["eagerness"], .string(""))
        XCTAssertEqual(parameters["silenceMS"], .number(600))
        let older = try JSONDecoder().decode(
            AgentServerSettings.Voice.self,
            from: Data(#"{"enabled":true,"provider":"","transcriptionModel":"","silenceMS":0,"speechModel":"","speechVoice":"","askModel":""}"#.utf8))
        XCTAssertEqual(AgentServerVoiceDraft(older).eagerness, "")
    }
}
