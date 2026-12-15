package com.teanode.kit.calls

import com.teanode.kit.Connection
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

// Where the time went in a spoken turn, from the moment the person stopped talking to the moment they heard the answer,
// as the phone measured it on a monotonic clock; and what the agent's voice settings say of the latest turns.

/**
 * VoiceTurnTimingMeasurement is the moments of one spoken turn that was sent as a new turn. Each moment is milliseconds
 * on the monotonic clock, and null until seen.
 */
class VoiceTurnTimingMeasurement(
    /** When the person stopped talking, as the provider said; null when it was not seen. */
    val speechStoppedAtMS: Long?,
    val transcriptFinalAtMS: Long,
) {
    var agentRunId: String? = null
    var askedAtMS: Long? = null
    var firstTextAtMS: Long? = null
    var firstAudioAtMS: Long? = null
    var firstCueAtMS: Long? = null

    /** Whether it has been sent. A turn's timing is sent once. */
    var isSent: Boolean = false

    fun asked(nowMS: Long) {
        if (askedAtMS == null) askedAtMS = nowMS
    }

    fun firstText(nowMS: Long) {
        if (firstTextAtMS == null) firstTextAtMS = nowMS
    }

    fun firstAudio(nowMS: Long) {
        if (firstAudioAtMS == null) firstAudioAtMS = nowMS
    }

    fun firstCue(nowMS: Long) {
        if (firstCueAtMS == null) firstCueAtMS = nowMS
    }

    private fun wait(fromAtMS: Long?, toAtMS: Long?): Int? {
        if (fromAtMS == null || toAtMS == null) return null
        return (toAtMS - fromAtMS).coerceIn(0L, Int.MAX_VALUE.toLong()).toInt()
    }

    val transcriptWaitMS: Int? get() = wait(speechStoppedAtMS, transcriptFinalAtMS)
    val sendWaitMS: Int? get() = wait(transcriptFinalAtMS, askedAtMS)
    val firstWordsWaitMS: Int? get() = wait(askedAtMS, firstTextAtMS)
    val speechWaitMS: Int? get() = wait(firstTextAtMS, firstAudioAtMS)
    val answerWaitMS: Int? get() = wait(speechStoppedAtMS, firstAudioAtMS)
    val cueWaitMS: Int? get() = wait(speechStoppedAtMS, firstCueAtMS)

    /** The `turnTiming` the voice socket takes; a wait whose two ends were not both seen is left out. */
    fun toJson(surface: String): JsonObject {
        val fields = mutableMapOf<String, kotlinx.serialization.json.JsonElement>()
        fields["agentRunId"] = JsonPrimitive(agentRunId.orEmpty())
        fields["surface"] = JsonPrimitive(surface)
        transcriptWaitMS?.let { value -> fields["transcriptWaitMS"] = JsonPrimitive(value) }
        sendWaitMS?.let { value -> fields["sendWaitMS"] = JsonPrimitive(value) }
        firstWordsWaitMS?.let { value -> fields["firstWordsWaitMS"] = JsonPrimitive(value) }
        speechWaitMS?.let { value -> fields["speechWaitMS"] = JsonPrimitive(value) }
        answerWaitMS?.let { value -> fields["answerWaitMS"] = JsonPrimitive(value) }
        cueWaitMS?.let { value -> fields["cueWaitMS"] = JsonPrimitive(value) }
        return JsonObject(fields)
    }

    companion object {
        /** The surface of a call from this app. */
        const val SURFACE = "android_voice"
    }
}

/** One wait over the latest spoken turns: how many saw it, the median, and the wait nine turns in ten were quicker than. */
@Serializable
data class VoiceWaitSummary(val sampleCount: Int = 0, val medianMS: Int? = null, val ninetiethPercentMS: Int? = null)

/** What the latest spoken turns' timings come to, over every surface. */
@Serializable
data class VoiceTurnTimingSummary(val turnCount: Int = 0, val answerWait: VoiceWaitSummary = VoiceWaitSummary())

@Serializable
data class VoiceTimings(val overall: VoiceTurnTimingSummary = VoiceTurnTimingSummary())

@Serializable
private class ReadAgentVoiceTimingsAnswer(val ReadAgentVoiceTimings: VoiceTimings)

private const val READ_AGENT_VOICE_TIMINGS = """
query { ReadAgentVoiceTimings { overall { turnCount answerWait { sampleCount medianMS ninetiethPercentMS } } } }
"""

/** Where the time went in the latest spoken turns of the person's agent. */
suspend fun Connection.voiceTimings(): VoiceTimings = execute<ReadAgentVoiceTimingsAnswer>(READ_AGENT_VOICE_TIMINGS.trim()).ReadAgentVoiceTimings

/** What the voice settings say of the timings, in numbers; the words are the app's resources. */
data class VoiceTimingsDigest(val medianSeconds: Double, val slowestTenthSeconds: Double, val turnCount: Int) {
    companion object {
        /** The digest of the timings, or null when there are none to show. */
        fun of(timings: VoiceTimings?): VoiceTimingsDigest? {
            val summary = timings?.overall ?: return null
            val median = summary.answerWait.medianMS ?: return null
            if (summary.turnCount <= 0 || summary.answerWait.sampleCount <= 0) return null
            val slowest = summary.answerWait.ninetiethPercentMS ?: median
            return VoiceTimingsDigest(median / 1000.0, slowest / 1000.0, summary.turnCount)
        }
    }
}
