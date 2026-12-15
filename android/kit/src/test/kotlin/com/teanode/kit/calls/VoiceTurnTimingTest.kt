package com.teanode.kit.calls

import com.teanode.kit.TeaNodeJson
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

class VoiceTurnTimingTest {
    @Test
    fun everyWaitIsMeasuredFromTheMoments() {
        val measurement = VoiceTurnTimingMeasurement(speechStoppedAtMS = 1_000, transcriptFinalAtMS = 1_600)
        measurement.agentRunId = "run-1"
        measurement.asked(1_750)
        measurement.firstText(2_250)
        measurement.firstCue(1_700)
        measurement.firstAudio(2_900)
        val json = measurement.toJson("android_voice")
        assertEquals("run-1", json["agentRunId"]!!.jsonPrimitive.content)
        assertEquals("android_voice", json["surface"]!!.jsonPrimitive.content)
        assertEquals(600, json["transcriptWaitMS"]!!.jsonPrimitive.int)
        assertEquals(150, json["sendWaitMS"]!!.jsonPrimitive.int)
        assertEquals(500, json["firstWordsWaitMS"]!!.jsonPrimitive.int)
        assertEquals(650, json["speechWaitMS"]!!.jsonPrimitive.int)
        assertEquals(1_900, json["answerWaitMS"]!!.jsonPrimitive.int)
        assertEquals(700, json["cueWaitMS"]!!.jsonPrimitive.int)
    }

    @Test
    fun aWaitWhoseEndWasNotSeenIsLeftOut() {
        val measurement = VoiceTurnTimingMeasurement(speechStoppedAtMS = null, transcriptFinalAtMS = 1_600)
        measurement.agentRunId = "run-1"
        measurement.asked(1_750)
        measurement.firstAudio(2_900)
        val json: JsonObject = measurement.toJson("android_voice")
        assertFalse(json.containsKey("transcriptWaitMS"))
        assertFalse(json.containsKey("answerWaitMS"))
        assertFalse(json.containsKey("firstWordsWaitMS"))
        assertFalse(json.containsKey("speechWaitMS"))
        assertFalse(json.containsKey("cueWaitMS"))
        assertEquals(150, json["sendWaitMS"]!!.jsonPrimitive.int)
    }

    @Test
    fun aWaitIsNeverNegativeAndTheFirstMomentWins() {
        val measurement = VoiceTurnTimingMeasurement(speechStoppedAtMS = 2_000, transcriptFinalAtMS = 1_900)
        measurement.asked(2_100)
        measurement.asked(9_000)
        assertEquals(0, measurement.transcriptWaitMS)
        assertEquals(200, measurement.sendWaitMS)
        assertNull(measurement.cueWaitMS)
    }

    @Test
    fun theTimingIsASmallJsonObject() {
        val json = JsonObject(mapOf("voiceEvent" to JsonPrimitive("turnTiming"), "turnTiming" to VoiceTurnTimingMeasurement(0, 100).also { it.agentRunId = "r" }.toJson("android_voice")))
        assertEquals("""{"voiceEvent":"turnTiming","turnTiming":{"agentRunId":"r","surface":"android_voice","transcriptWaitMS":100}}""", json.toString())
    }

    @Test
    fun theTimingsAreSummarizedForTheSettingsLine() {
        val timings = TeaNodeJson.decodeFromString(
            VoiceTimings.serializer(),
            """{"overall":{"turnCount":37,"answerWait":{"sampleCount":30,"medianMS":1420,"ninetiethPercentMS":2600}}}""",
        )
        val digest = VoiceTimingsDigest.of(timings)
        assertNotNull(digest)
        assertEquals(1.42, digest!!.medianSeconds, 0.0001)
        assertEquals(2.6, digest.slowestTenthSeconds, 0.0001)
        assertEquals(37, digest.turnCount)
    }

    @Test
    fun noTimingsShowNothing() {
        assertNull(VoiceTimingsDigest.of(null))
        assertNull(VoiceTimingsDigest.of(VoiceTimings()))
        val none = TeaNodeJson.decodeFromString(VoiceTimings.serializer(), """{"overall":{"turnCount":4,"answerWait":{"sampleCount":0}}}""")
        assertNull(VoiceTimingsDigest.of(none))
    }
}
