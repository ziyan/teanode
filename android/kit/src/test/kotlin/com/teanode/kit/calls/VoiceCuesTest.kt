package com.teanode.kit.calls

import com.teanode.kit.TeaNodeJson
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class VoiceCuesTest {
    private val quiet = VoiceCueSituation(isAnswerBusy = false, isCuePlaying = false, isMuted = false, isPersonTalking = false)
    private val phrases = listOf("thank", "bye")

    @Test
    fun readyCarriesTheCues() {
        val event = TeaNodeJson.decodeFromString(
            VoiceCallEvent.serializer(),
            """{"voiceEvent":"ready","voiceCues":{"greetingText":"Hi.","acknowledgementTexts":["Okay.","Sure."],"busyAcknowledgementTexts":["Got it."],"stillWorkingTexts":["Still on it."],"backchannelTexts":["Mm-hmm."],"noAcknowledgementPhrases":["bye"]}}""",
        )
        val cues = event.voiceCues
        assertNotNull(cues)
        assertEquals("Hi.", cues!!.greetingText)
        assertEquals(listOf("bye"), cues.noAcknowledgementPhrases)
        assertNull(TeaNodeJson.decodeFromString(VoiceCallEvent.serializer(), """{"voiceEvent":"ready"}""").voiceCues)
    }

    @Test
    fun everyDistinctTextIsRenderedOnceAndOneAfterAnother() {
        val cues = VoiceCues("Hi.", listOf("Okay.", "Sure."), listOf("Okay.", "Got it."), listOf("Still on it."), listOf("Mm-hmm."))
        assertEquals(listOf("Hi.", "Okay.", "Sure.", "Got it.", "Still on it.", "Mm-hmm."), cues.distinctTexts)
        val clips = VoiceCueClips()
        val first = clips.start(cues.distinctTexts)!!
        assertEquals("cue-1", first.segmentId)
        assertEquals("Hi.", first.text)
        assertTrue(clips.owns("cue-1"))
        assertFalse(clips.owns("cue-2"))
        assertFalse(clips.owns("call-1"))
        clips.accept("cue-1", byteArrayOf(1, 0))
        val finished = clips.finished("cue-1")
        assertEquals("Hi.", finished.text)
        assertEquals("cue-2", finished.next!!.segmentId)
        assertEquals("Okay.", finished.next!!.text)
    }

    @Test
    fun aClipIsKeptWhenAllItsSoundHasCome() {
        val clips = VoiceCueClips()
        clips.start(listOf("Okay."))
        clips.accept("cue-1", byteArrayOf(1, 0, 2, 0))
        clips.accept("cue-1", byteArrayOf(3, 0))
        assertNull(clips.clip("Okay."))
        val finished = clips.finished("cue-1")
        assertEquals("Okay.", finished.text)
        assertNull(finished.next)
        assertEquals(6, clips.clip("Okay.")!!.size)
    }

    @Test
    fun aCueThatCouldNotBeMadeStillLetsTheNextBeAskedFor() {
        val clips = VoiceCueClips()
        clips.start(listOf("Okay.", "Sure."))
        val finished = clips.finished("cue-1")
        assertNull(finished.text)
        assertEquals("Sure.", finished.next!!.text)
        assertNull(clips.clip("Okay."))
    }

    @Test
    fun theSameCueNeverPlaysTwiceInARow() {
        val rotation = VoiceCueRotation(listOf("Okay.", "Sure.", "Right."))
        val played = (1..7).map { rotation.next() }
        assertEquals(listOf("Okay.", "Sure.", "Right.", "Okay.", "Sure.", "Right.", "Okay."), played)
        played.zipWithNext().forEach { (before, after) -> assertTrue(before != after) }
        assertNull(VoiceCueRotation(emptyList()).next())
    }

    @Test
    fun aTextWhoseSoundHasNotArrivedIsPassedOver() {
        val rotation = VoiceCueRotation(listOf("Okay.", "Sure.", "Right."))
        val ready = setOf("Sure.", "Right.")
        assertEquals("Sure.", rotation.next { text -> text in ready })
        assertEquals("Right.", rotation.next { text -> text in ready })
        assertEquals("Sure.", rotation.next { text -> text in ready })
        assertNull(rotation.next { false })
    }

    @Test
    fun anAcknowledgementPlaysOnlyWhenNothingIsHappening() {
        assertTrue(VoiceCuePolicy.shouldAcknowledge(quiet, false, "what is on my calendar", phrases))
        assertFalse(VoiceCuePolicy.shouldAcknowledge(quiet, true, "what is on my calendar", phrases))
        assertFalse(VoiceCuePolicy.shouldAcknowledge(quiet.copy(isAnswerBusy = true), false, "what is on my calendar", phrases))
        assertFalse(VoiceCuePolicy.shouldAcknowledge(quiet.copy(isCuePlaying = true), false, "what is on my calendar", phrases))
        assertFalse(VoiceCuePolicy.shouldAcknowledge(quiet.copy(isMuted = true), false, "what is on my calendar", phrases))
        assertFalse(VoiceCuePolicy.shouldAcknowledge(quiet.copy(isPersonTalking = true), false, "what is on my calendar", phrases))
        assertEquals(700L, VoiceCuePolicy.ACKNOWLEDGEMENT_DELAY_MS)
    }

    @Test
    fun aThanksOrAGoodbyeGetsNoAcknowledgement() {
        assertFalse(VoiceCuePolicy.shouldAcknowledge(quiet, false, "Thanks, Bye!", phrases))
        assertFalse(VoiceCuePolicy.shouldAcknowledgeBusy(quiet, "ok thank you", phrases))
        assertTrue(VoiceCuePolicy.shouldAcknowledgeBusy(quiet, "also check the mail", phrases))
    }

    @Test
    fun theGreetingGivesWayToTheOneWhoSpokeFirst() {
        assertTrue(VoiceCuePolicy.shouldGreet(quiet, hasPersonSpoken = false))
        assertFalse(VoiceCuePolicy.shouldGreet(quiet, hasPersonSpoken = true))
        assertFalse(VoiceCuePolicy.shouldGreet(quiet.copy(isAnswerBusy = true), hasPersonSpoken = false))
    }

    @Test
    fun stillWorkingWaitsSevenSecondsAndIsRationed() {
        val policy = VoiceStillWorkingPolicy()
        assertFalse(policy.shouldPlay(6_900, 6_900, quiet))
        assertTrue(policy.shouldPlay(7_000, 7_000, quiet))
        assertFalse(policy.shouldPlay(7_000, 7_000, quiet.copy(isAnswerBusy = true)))
        assertFalse(policy.shouldPlay(7_000, 7_000, quiet.copy(isMuted = true)))
        assertFalse(policy.shouldPlay(7_000, 7_000, quiet.copy(isPersonTalking = true)))
        policy.played(7_000)
        // Quiet again for seven seconds, but not twenty since the last.
        assertFalse(policy.shouldPlay(15_000, 8_000, quiet))
        assertTrue(policy.shouldPlay(27_000, 8_000, quiet))
        policy.played(27_000)
        // Twice a turn at most.
        assertFalse(policy.shouldPlay(60_000, 30_000, quiet))
        policy.turnStarted()
        assertTrue(policy.shouldPlay(60_000, 30_000, quiet))
    }

    @Test
    fun aTurnWaitingOnThePersonIsNotStillWorking() {
        val policy = VoiceStillWorkingPolicy()
        assertFalse(policy.shouldPlay(30_000, 30_000, quiet.copy(isWaitingOnPerson = true)))
        assertTrue(policy.shouldPlay(30_000, 30_000, quiet))
    }

    @Test
    fun aHangUpWaitsForTheAnswerButNotLongerThanEightSeconds() {
        val plan = VoiceHangUpPlan()
        assertFalse(plan.isDue(1_000, true, true))
        plan.requested(1_000)
        assertTrue(plan.isPending)
        assertFalse(plan.isDue(2_000, isTurnDone = false, isAnswerFinished = true))
        assertFalse(plan.isDue(2_000, isTurnDone = true, isAnswerFinished = false))
        assertTrue(plan.isDue(2_000, isTurnDone = true, isAnswerFinished = true))
        assertTrue(plan.isDue(9_000, isTurnDone = false, isAnswerFinished = false))
        // A second request does not push the deadline back.
        plan.requested(8_000)
        assertTrue(plan.isDue(9_000, isTurnDone = false, isAnswerFinished = false))
    }

    @Test
    fun aPersonHeardTalkingCancelsTheHangUp() {
        val plan = VoiceHangUpPlan()
        plan.requested(0)
        plan.cancel()
        assertFalse(plan.isPending)
        assertFalse(plan.isDue(20_000, true, true))
    }

    @Test
    fun theBackchannelWaitsFourSecondsOfTalkingAndAPause() {
        val timing = VoiceBackchannelTiming()
        timing.speechStarted(0)
        var now = 0L
        // Talking loudly for 4.5 seconds: no sound, there is no pause.
        while (now < 4_500) {
            assertFalse(timing.isTime(now, 0.2f))
            now += 100
        }
        // A pause begins; 250 ms of it must pass.
        assertFalse(timing.isTime(now, 0.01f))
        now += 100
        assertFalse(timing.isTime(now, 0.01f))
        now += 100
        assertFalse(timing.isTime(now, 0.01f))
        now += 100
        assertTrue(timing.isTime(now, 0.01f))
        // Not again within six seconds, not even at another pause.
        timing.speechStarted(now)
        now += 100
        assertFalse(timing.isTime(now, 0.2f))
        repeat(5) {
            now += 100
            assertFalse(timing.isTime(now, 0.01f))
        }
    }

    @Test
    fun theBackchannelNeverSoundsBeforeFourSeconds() {
        val timing = VoiceBackchannelTiming()
        timing.speechStarted(0)
        var now = 0L
        repeat(30) {
            assertFalse(timing.isTime(now, if (it % 2 == 0) 0.2f else 0.001f))
            now += 100
        }
    }

    @Test
    fun theBackchannelStopsWithTheSpeech() {
        val timing = VoiceBackchannelTiming()
        timing.speechStarted(0)
        timing.isTime(100, 0.2f)
        timing.speechStopped()
        assertFalse(timing.isTime(10_000, 0.001f))
    }

    @Test
    fun aBackchannelIsQuieterThanTheAnswer() {
        assertEquals(0.4f, VoiceCueKind.Backchannel.volume)
        assertEquals(1f, VoiceCueKind.Acknowledgement.volume)
    }

    @Test
    fun theWordsOfACueAreTakenOutOfWhatWasHeard() {
        assertEquals("What is next", VoiceCueWords.without("Okay. What is next", listOf("Okay.")))
        assertEquals("What is next?", VoiceCueWords.without("What is next? okay", listOf("Okay.")))
        assertEquals("", VoiceCueWords.without("Mm, let me see.", listOf("Mm, let me see.")))
        assertEquals("", VoiceCueWords.without("mm let me see", listOf("Mm, let me see.")))
        assertEquals("", VoiceCueWords.without("Okay, okay.", listOf("Okay.")))
        assertEquals("", VoiceCueWords.without("Mm-hmm", listOf("Mm-hmm.")))
        assertEquals("", VoiceCueWords.without("mmhmm.", listOf("Mm-hmm.")))
    }

    @Test
    fun onlyWholeWordsAreTakenOut() {
        assertEquals("okayama is a city", VoiceCueWords.without("okayama is a city", listOf("Okay.")))
        assertEquals("an unsure thing", VoiceCueWords.without("an unsure thing", listOf("Sure thing.")))
        assertEquals("the", VoiceCueWords.without("the sure thing", listOf("Sure thing.")))
        assertEquals("I'm sure", VoiceCueWords.without("I'm sure", listOf("Sure thing.")))
    }

    @Test
    fun theLongerCueGoesWholeBeforeAShorterOne() {
        assertEquals("", VoiceCueWords.without("Mm, let me see.", listOf("Mm.", "Mm, let me see.")))
    }

    @Test
    fun cuesInChineseAndJapaneseAreTakenOutToo() {
        assertEquals("我知道了", VoiceCueWords.without("好的。我知道了", listOf("好的。")))
        assertEquals("", VoiceCueWords.without("好的", listOf("好的。")))
        assertEquals("我知道了", VoiceCueWords.without("。好的。我知道了", listOf("好的。")))
        assertEquals("次は何", VoiceCueWords.without("はい。次は何", listOf("はい。")))
    }

    @Test
    fun anUtteranceThatOverlappedACueRemembersIt() {
        val log = VoiceUtteranceLog()
        log.cueStarted("Okay.")
        log.speechStarted(1_000)
        log.cueEnded(1_200)
        log.speechStopped(2_000)
        val utterance = log.take()
        assertEquals(listOf("Okay."), utterance!!.overlappedCueTexts)
        assertEquals(2_000, utterance.stoppedAtMS)
        assertNull(log.take())
    }

    @Test
    fun aCueStartedWhileTheyTalkOverlapsToo() {
        val log = VoiceUtteranceLog()
        log.speechStarted(0)
        log.cueStarted("Mm-hmm.")
        log.cueEnded(900)
        log.speechStopped(5_000)
        assertEquals(listOf("Mm-hmm."), log.take()!!.overlappedCueTexts)
    }

    @Test
    fun aCueJustEndedMayStillBeHeardBack() {
        val log = VoiceUtteranceLog()
        log.cueStarted("Okay.")
        log.cueEnded(1_000)
        log.speechStarted(1_300)
        log.speechStopped(2_000)
        assertEquals(listOf("Okay."), log.take()!!.overlappedCueTexts)
        log.cueStarted("Sure.")
        log.cueEnded(3_000)
        log.speechStarted(5_000)
        log.speechStopped(6_000)
        assertTrue(log.take()!!.overlappedCueTexts.isEmpty())
    }

    @Test
    fun utterancesAreTakenInTheOrderTheyStopped() {
        val log = VoiceUtteranceLog()
        log.speechStarted(0)
        log.speechStopped(100)
        log.speechStarted(200)
        log.speechStopped(300)
        assertEquals(100, log.take()!!.stoppedAtMS)
        assertEquals(300, log.take()!!.stoppedAtMS)
    }
}
