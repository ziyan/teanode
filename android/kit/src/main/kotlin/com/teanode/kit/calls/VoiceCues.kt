package com.teanode.kit.calls

import kotlinx.serialization.Serializable

// The small sounds a call makes by itself, in the agent's voice: a greeting when the call connects, an acknowledgement
// when the person has asked for something and no answer has started, a "still on it" during long work, and the
// backchannel ("mm-hmm") while the person talks at length. The server sends their words on `ready` (`voiceCues`); the
// app asks for each once through `speakAnswer`, keeps the sound and plays it. This file is the decisions, with no audio
// and no clock of its own, so that the rules can be tested by telling them the time.

/** VoiceCues are the words a call says by itself, in the agent's language. Every list may be empty. */
@Serializable
data class VoiceCues(
    val greetingText: String = "",
    val acknowledgementTexts: List<String> = emptyList(),
    val busyAcknowledgementTexts: List<String> = emptyList(),
    val stillWorkingTexts: List<String> = emptyList(),
    val backchannelTexts: List<String> = emptyList(),
    /** Lowercase; a turn whose words contain one of them gets no acknowledgement. */
    val noAcknowledgementPhrases: List<String> = emptyList(),
) {
    /** Every distinct text to render, the greeting first. */
    val distinctTexts: List<String>
        get() = (listOf(greetingText) + acknowledgementTexts + busyAcknowledgementTexts + stillWorkingTexts + backchannelTexts)
            .map { text -> text.trim() }
            .filter { text -> text.isNotEmpty() }
            .distinct()
}

/** VoiceCueKind is what a cue is for. */
enum class VoiceCueKind {
    Greeting,
    Acknowledgement,
    BusyAcknowledgement,
    StillWorking,
    Backchannel,
    ;

    /** How loud a cue plays against the answer: backchannels are quieter. */
    val volume: Float get() = if (this == Backchannel) BACKCHANNEL_VOLUME else 1f

    companion object {
        /** Backchannels play at this share of the answer's volume. */
        const val BACKCHANNEL_VOLUME = 0.4f
    }
}

/** VoiceCueRotation hands out the texts of one kind in turn, so that the same one never plays twice in a row. */
class VoiceCueRotation(private val texts: List<String>) {
    private var nextIndex = 0

    /**
     * The next text that [isAvailable] (its sound has arrived), passing over the ones that are not; null when there is
     * none. A single text can only repeat.
     */
    fun next(isAvailable: (String) -> Boolean = { true }): String? {
        for (offset in texts.indices) {
            val index = (nextIndex + offset) % texts.size
            if (isAvailable(texts[index])) {
                nextIndex = (index + 1) % texts.size
                return texts[index]
            }
        }
        return null
    }
}

/**
 * VoiceCueClips are the rendered sound of each cue text: the call asks for each distinct text once (`cue-<n>`), and the
 * pieces of sound come back by that id. A clip is mono 16-bit PCM at 24000 Hz. The server makes only a few pieces at a
 * time, and answers need most of them, so the cues are asked for one after another.
 */
class VoiceCueClips {
    private val textsBySegmentId = mutableMapOf<String, String>()
    private val chunksBySegmentId = mutableMapOf<String, MutableList<ByteArray>>()
    private val clipsByText = mutableMapOf<String, ByteArray>()
    private val waitingTexts = ArrayDeque<String>()
    private var segmentCount = 0

    /** Starts rendering the texts; returns the first request to make. */
    fun start(texts: List<String>): VoiceAnswerQueue.SpeakRequest? {
        waitingTexts.addAll(texts)
        return nextRequest()
    }

    private fun nextRequest(): VoiceAnswerQueue.SpeakRequest? {
        val text = waitingTexts.removeFirstOrNull() ?: return null
        segmentCount += 1
        val segmentId = "$SEGMENT_PREFIX$segmentCount"
        textsBySegmentId[segmentId] = text
        chunksBySegmentId[segmentId] = mutableListOf()
        return VoiceAnswerQueue.SpeakRequest(segmentId, text)
    }

    /** Whether a segment is one of the cues, which are never routed to the answer player. */
    fun owns(segmentId: String?): Boolean = segmentId != null && segmentId.startsWith(SEGMENT_PREFIX) && textsBySegmentId.containsKey(segmentId)

    /** Some of a cue's sound. */
    fun accept(segmentId: String, pcm: ByteArray) {
        chunksBySegmentId[segmentId]?.add(pcm)
    }

    /** The result of the server finishing a cue (or failing to make it). */
    data class Finished(val text: String?, val next: VoiceAnswerQueue.SpeakRequest?)

    /** The server has sent all of a cue's sound, or could not make it: its text when it has sound, and the next cue to ask for. */
    fun finished(segmentId: String): Finished {
        val text = textsBySegmentId[segmentId] ?: return Finished(null, null)
        val chunks = chunksBySegmentId.remove(segmentId) ?: return Finished(null, null)
        val sound = ByteArray(chunks.sumOf { chunk -> chunk.size })
        var offset = 0
        for (chunk in chunks) {
            chunk.copyInto(sound, offset)
            offset += chunk.size
        }
        val hasSound = sound.size >= 2
        if (hasSound) clipsByText[text] = sound
        return Finished(if (hasSound) text else null, nextRequest())
    }

    /** The sound of a cue text, once it has arrived. */
    fun clip(text: String): ByteArray? = clipsByText[text]

    companion object {
        const val SEGMENT_PREFIX = "cue-"
    }
}

/** What is going on in the call at the moment a cue might play. */
data class VoiceCueSituation(
    /** Whether any answer audio is queued or playing. */
    val isAnswerBusy: Boolean,
    /** Whether a cue is playing. */
    val isCuePlaying: Boolean,
    val isMuted: Boolean,
    /** Whether the provider said the person started talking and has not said they stopped. */
    val isPersonTalking: Boolean,
    /** Whether the running turn's latest event is a question or a confirmation: it waits on the person and is not working. */
    val isWaitingOnPerson: Boolean = false,
)

/** The decisions on acknowledgements, in the rules' own words. */
object VoiceCuePolicy {
    /** An acknowledgement waits this long for an answer to begin by itself. */
    const val ACKNOWLEDGEMENT_DELAY_MS = 700L

    /** Whether the words, lowercased, contain none of the phrases that make an acknowledgement wrong ("thanks", "bye"). */
    fun isAcknowledgementFitting(transcriptText: String, noAcknowledgementPhrases: List<String>): Boolean {
        val lowered = transcriptText.lowercase()
        return noAcknowledgementPhrases.none { phrase -> phrase.isNotEmpty() && lowered.contains(phrase.lowercase()) }
    }

    /**
     * Whether, when the timer of a new turn fires, the acknowledgement plays: no answer audio has started for that turn,
     * nothing else is playing, the microphone is not muted, the person is not talking, and the words are fitting.
     */
    fun shouldAcknowledge(situation: VoiceCueSituation, hasAnswerAudioStarted: Boolean, transcriptText: String, noAcknowledgementPhrases: List<String>): Boolean =
        !hasAnswerAudioStarted && isQuiet(situation) && isAcknowledgementFitting(transcriptText, noAcknowledgementPhrases)

    /** Whether the busy acknowledgement of a turn said while another runs plays at once: the same conditions, without the timer. */
    fun shouldAcknowledgeBusy(situation: VoiceCueSituation, transcriptText: String, noAcknowledgementPhrases: List<String>): Boolean =
        isQuiet(situation) && isAcknowledgementFitting(transcriptText, noAcknowledgementPhrases)

    /** Whether the greeting plays once its sound has arrived: not once the person has begun to talk, and not over an answer. */
    fun shouldGreet(situation: VoiceCueSituation, hasPersonSpoken: Boolean): Boolean = !hasPersonSpoken && isQuiet(situation)

    private fun isQuiet(situation: VoiceCueSituation): Boolean =
        !situation.isAnswerBusy && !situation.isCuePlaying && !situation.isMuted && !situation.isPersonTalking
}

/** StillWorkingPolicy decides when a long turn gets its "still on it": quiet for seven seconds, at most once in twenty and twice a turn. */
class VoiceStillWorkingPolicy {
    private var lastPlayedAtMS: Long? = null
    private var playedInTurnCount = 0

    /** A new turn begins: its two "still on it" are counted afresh. */
    fun turnStarted() {
        playedInTurnCount = 0
    }

    /**
     * Whether to play one now. quietForMS is how long nothing, answer or cue, has played, counted from when the turn
     * began if nothing has.
     */
    fun shouldPlay(nowMS: Long, quietForMS: Long, situation: VoiceCueSituation): Boolean {
        if (situation.isWaitingOnPerson) return false
        if (quietForMS < QUIET_BEFORE_MS) return false
        if (playedInTurnCount >= MOST_PER_TURN) return false
        lastPlayedAtMS?.let { lastAtMS -> if (nowMS - lastAtMS < BETWEEN_MS) return false }
        return !situation.isAnswerBusy && !situation.isCuePlaying && !situation.isMuted && !situation.isPersonTalking
    }

    /** One was played. */
    fun played(nowMS: Long) {
        lastPlayedAtMS = nowMS
        playedInTurnCount += 1
    }

    companion object {
        const val QUIET_BEFORE_MS = 7_000L
        const val BETWEEN_MS = 20_000L
        const val MOST_PER_TURN = 2
    }
}

/**
 * VoiceHangUpPlan is the agent's `end_call`: the call is hung up once the turn is done and its answer has finished
 * playing, or at the latest [MOST_WAIT_MS] after the agent called it, unless the person is heard talking first.
 */
class VoiceHangUpPlan {
    private var requestedAtMS: Long? = null

    /** Whether a hang-up is waiting. */
    val isPending: Boolean get() = requestedAtMS != null

    /** The agent called `end_call`. A second call does not push the deadline back. */
    fun requested(nowMS: Long) {
        if (requestedAtMS == null) requestedAtMS = nowMS
    }

    /** The person was heard talking: the call goes on. */
    fun cancel() {
        requestedAtMS = null
    }

    /** Whether to hang up now. */
    fun isDue(nowMS: Long, isTurnDone: Boolean, isAnswerFinished: Boolean): Boolean {
        val since = requestedAtMS ?: return false
        return (isTurnDone && isAnswerFinished) || nowMS - since >= MOST_WAIT_MS
    }

    companion object {
        const val MOST_WAIT_MS = 8_000L
    }
}

/**
 * VoiceBackchannelTiming decides when "mm-hmm" fits: well into a long stretch of speech, at a pause, not too often. It
 * is the dashboard's `BackchannelTiming`, told the time.
 */
class VoiceBackchannelTiming {
    private var talkingSinceMS: Long? = null
    private var quietSinceMS: Long? = null
    private var lastSoundAtMS = Long.MIN_VALUE / 2
    private var loudestLevel = 0f

    /** The provider said the person started talking. */
    fun speechStarted(nowMS: Long) {
        if (talkingSinceMS == null) talkingSinceMS = nowMS
        quietSinceMS = null
    }

    /** The provider said the person stopped. */
    fun speechStopped() {
        talkingSinceMS = null
        quietSinceMS = null
        loudestLevel = 0f
    }

    /** Whether to make a sound now, given how loud the microphone is now (root mean square, 0 to 1). */
    fun isTime(nowMS: Long, microphoneLevel: Float): Boolean {
        val talkingSince = talkingSinceMS ?: return false
        // How loud they talk, slowly forgotten.
        loudestLevel = maxOf(microphoneLevel, loudestLevel * LOUDNESS_FORGETTING)
        val isQuiet = loudestLevel > 0f && microphoneLevel < loudestLevel * PAUSE_SHARE
        if (!isQuiet) {
            quietSinceMS = null
            return false
        }
        if (quietSinceMS == null) quietSinceMS = nowMS
        if (nowMS - talkingSince < TALKING_BEFORE_MS) return false
        if (nowMS - lastSoundAtMS < BETWEEN_SOUNDS_MS) return false
        if (nowMS - (quietSinceMS ?: nowMS) < PAUSE_MS) return false
        lastSoundAtMS = nowMS
        quietSinceMS = null
        return true
    }

    companion object {
        /** How long the person has to have been talking before the first sound. */
        const val TALKING_BEFORE_MS = 4_000L

        /** The least time between two sounds. */
        const val BETWEEN_SOUNDS_MS = 6_000L

        /** How long a pause in their speech must last for a sound to fit in it. */
        const val PAUSE_MS = 250L

        /** How quiet, against how loud they have been talking, a pause is. */
        const val PAUSE_SHARE = 0.25f

        private const val LOUDNESS_FORGETTING = 0.995f
    }
}

/**
 * What the call knows of one utterance by the time its words arrive: when the person stopped talking, and which cues
 * sounded while they did (the microphone may have heard them back).
 */
data class VoiceUtterance(val stoppedAtMS: Long, val overlappedCueTexts: List<String>)

/**
 * VoiceUtteranceLog follows the person's utterances and the cues that sounded during them. The provider says when an
 * utterance started and stopped, and its words come later and in order, so the log keeps each stopped utterance until
 * its words (or their failure) are taken.
 */
class VoiceUtteranceLog {
    private var startedAtMS: Long? = null
    private var cueTexts = mutableListOf<String>()
    private var playingCueText: String? = null
    private var cueEndedAtMS: Long? = null
    private var lastCueText: String? = null
    private val stopped = ArrayDeque<VoiceUtterance>()

    /** A cue started to play. */
    fun cueStarted(text: String) {
        playingCueText = text
        lastCueText = text
        if (startedAtMS != null) noteCue(text)
    }

    /** A cue ended, or was faded out. */
    fun cueEnded(nowMS: Long) {
        playingCueText = null
        cueEndedAtMS = nowMS
    }

    /** The person started talking: a cue playing now, or just ended and still ringing in the room, overlaps. */
    fun speechStarted(nowMS: Long) {
        if (startedAtMS != null) return
        startedAtMS = nowMS
        cueTexts = mutableListOf()
        playingCueText?.let { text -> noteCue(text) }
        val endedAtMS = cueEndedAtMS
        val text = lastCueText
        if (playingCueText == null && endedAtMS != null && text != null && nowMS - endedAtMS <= ECHO_TAIL_MS) noteCue(text)
    }

    /** The person stopped talking. */
    fun speechStopped(nowMS: Long) {
        if (startedAtMS == null) return
        startedAtMS = null
        stopped.addLast(VoiceUtterance(nowMS, cueTexts.toList()))
        cueTexts = mutableListOf()
    }

    /** The words (or failure) of the oldest stopped utterance have come: its record, or null when none is known. */
    fun take(): VoiceUtterance? = stopped.removeFirstOrNull()

    private fun noteCue(text: String) {
        if (text !in cueTexts) cueTexts.add(text)
    }

    companion object {
        /** A cue that ended this recently may still be heard back. */
        const val ECHO_TAIL_MS = 500L
    }
}

/** VoiceCueWords takes the words of cues out of what a microphone heard. */
object VoiceCueWords {
    // Scripts written without spaces: a cue in them may stand against other words without a gap.
    private fun isUnspaced(character: Char): Boolean {
        val script = Character.UnicodeScript.of(character.code)
        return script == Character.UnicodeScript.HAN || script == Character.UnicodeScript.HIRAGANA || script == Character.UnicodeScript.KATAKANA
    }

    private fun isWordCharacter(character: Char): Boolean = character.isLetterOrDigit()

    private fun patternOf(cueText: String): Regex? {
        val words = Regex("""[\p{L}\p{N}]+""").findAll(cueText).map { match -> match.value }.toList()
        if (words.isEmpty()) return null
        val separator = """[^\p{L}\p{N}]*"""
        val body = words.joinToString(separator) { word -> Regex.escape(word) }
        val before = if (isUnspaced(words.first().first())) "" else """(?<![\p{L}\p{N}])"""
        val after = if (isUnspaced(words.last().last())) "" else """(?![\p{L}\p{N}])"""
        // The punctuation that closed the cue goes with it.
        return Regex(before + body + after + """[.,!?;:…。、，！？]*""", RegexOption.IGNORE_CASE)
    }

    /**
     * What was heard without the words of the cues, case and punctuation aside and whole words only. What is left
     * has its spaces tidied; when nothing but punctuation is left, it is empty.
     */
    fun without(transcriptText: String, cueTexts: List<String>): String {
        var result = transcriptText
        // The longest first, so that "mm, let me see" goes whole rather than leaving "let me see" behind a shorter match.
        for (cueText in cueTexts.sortedByDescending { text -> text.length }) {
            val pattern = patternOf(cueText) ?: continue
            result = pattern.replace(result, " ")
        }
        // What a removed cue leaves at the start (a full stop) goes with it.
        result = result.replace(Regex("""^[\s\p{P}]+"""), "").replace(Regex("""\s+"""), " ").trim()
        return if (result.any { character -> isWordCharacter(character) }) result else ""
    }
}
