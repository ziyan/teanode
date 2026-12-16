package com.teanode.app.calls

import android.annotation.SuppressLint
import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaRecorder
import android.media.audiofx.AcousticEchoCanceler
import android.os.SystemClock
import android.util.Base64
import com.teanode.kit.Connection
import com.teanode.kit.chats.AgentEvent
import com.teanode.kit.TeaNodeJson
import com.teanode.kit.calls.ChatCallAudioRoute
import com.teanode.kit.calls.InterruptedAnswer
import com.teanode.kit.calls.VoiceBackchannelTiming
import com.teanode.kit.calls.VoiceCueClips
import com.teanode.kit.calls.VoiceCueKind
import com.teanode.kit.calls.VoiceCuePolicy
import com.teanode.kit.calls.VoiceCueRotation
import com.teanode.kit.calls.VoiceCueSituation
import com.teanode.kit.calls.VoiceCueWords
import com.teanode.kit.calls.VoiceCues
import com.teanode.kit.calls.VoiceHangUpPlan
import com.teanode.kit.calls.VoiceStillWorkingPolicy
import com.teanode.kit.calls.VoiceTurnTimingMeasurement
import com.teanode.kit.calls.VoiceUtteranceLog
import com.teanode.kit.calls.VoiceAnswerQueue
import com.teanode.kit.calls.VoiceCallEvent
import com.teanode.kit.calls.VoiceCallSpeech
import com.teanode.kit.calls.VoiceCallState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString.Companion.toByteString
import java.util.UUID
import java.util.concurrent.TimeUnit
import kotlin.math.sqrt

/**
 * AgentVoiceCall is a call with the agent: what the person says is heard by the server and becomes a turn, and the
 * agent's answers are read back to them. It is the Android side of the iPhone app's `VoiceCall`.
 *
 * The microphone is sent to the server a tenth of a second at a time over its voice socket, as mono 16-bit sound at the
 * rate the server takes; the answers come back as sound at 24000 Hz and are played as they arrive. The phone's echo
 * cancelling is asked for, which is what lets the person talk over an answer to cut in. The call is kept alive with the
 * screen locked by the call service, which shows its ongoing notification (Mute, Hang up).
 *
 * The call also makes small sounds by itself, in the agent's voice (see `VoiceCues`): a greeting, an acknowledgement
 * when no answer has begun a moment after the person stopped, a "still on it" in long work, and "mm-hmm" while the
 * person talks at length. They are rendered once per call, kept in memory and played on a track of their own, so that
 * one can fade out when an answer starts. The decisions are the kit's; this class plays them.
 *
 * The turns themselves are the chats part's: [sendSpoken] asks the agent and returns the run's id, and [follow] is told
 * what the conversation's feed says of the turns this call started, so that the answers are read out.
 */
class AgentVoiceCall(
    private val context: Context,
    private val connection: Connection,
    private val sampleRate: Int,
    val agentName: String,
    /** Asks the agent what the person said, as a spoken turn; returns the run's id, or null when it could not. */
    private val sendSpoken: suspend (text: String, interruptedAnswer: InterruptedAnswer?) -> String?,
    /** The whole sentences of a text being spoken (`SpokenText.sentences`), and the words of an answer as they are read out (`SpokenText.of`). */
    private val sentencesOf: (text: String) -> List<String>,
    private val spokenTextOf: (markdown: String) -> String,
    private val audio: CallAudio = CallAudioRouter(context),
    private val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate),
    /** A monotonic clock in milliseconds, for the cues' timing and the turns' measurements. */
    private val clockMS: () -> Long = { SystemClock.elapsedRealtime() },
) {
    private val currentState = MutableStateFlow(VoiceCallState.Starting)

    /** What the call is doing. */
    val callState: StateFlow<VoiceCallState> = currentState.asStateFlow()

    private val caption = MutableStateFlow("")

    /** What the person is saying, as it is heard. */
    val captionText: StateFlow<String> = caption.asStateFlow()

    private val problem = MutableStateFlow<String?>(null)

    /** What went wrong, in words for the person. */
    val problemText: StateFlow<String?> = problem.asStateFlow()

    private val loudness = MutableStateFlow(0f)

    /** How loud the microphone is, for the meter: 0 to 1. */
    val level: StateFlow<Float> = loudness.asStateFlow()

    private val muted = MutableStateFlow(false)
    val isMuted: StateFlow<Boolean> = muted.asStateFlow()

    private var socket: WebSocket? = null
    private var recorder: AudioRecord? = null
    private var player: AudioTrack? = null
    private var echoCanceler: AcousticEchoCanceler? = null
    private var captureJob: Job? = null
    private var meterJob: Job? = null
    private var stillHereJob: Job? = null
    private val callName = UUID.randomUUID().toString()
    private val answers = VoiceAnswerQueue(callName)
    private val spokenRuns = mutableSetOf<String>()
    private var isVoiceProcessing = false
    private var framesWritten = 0L
    private val framesEndOfSegment = mutableMapOf<String, Long>()

    @Volatile
    private var isHoldingForAnswer = false

    @Volatile
    private var loudestLevel = 0f

    // The cues: what to say and what has been rendered, what is playing, and what the call knows of the person's speech.
    private var cues: VoiceCues? = null
    private val cueClips = VoiceCueClips()
    private var acknowledgementRotation = VoiceCueRotation(emptyList())
    private var busyAcknowledgementRotation = VoiceCueRotation(emptyList())
    private var stillWorkingRotation = VoiceCueRotation(emptyList())
    private var backchannelRotation = VoiceCueRotation(emptyList())
    private var playingCue: PlayingCue? = null
    private var acknowledgementJob: Job? = null
    private var isGreetingHandled = false
    private var hasPersonSpoken = false
    private var isPersonTalking = false
    private var hasAnswerAudioStarted = false
    private var quietSinceMS = 0L
    private val utteranceLog = VoiceUtteranceLog()
    private val backchannelTiming = VoiceBackchannelTiming()
    private val stillWorkingPolicy = VoiceStillWorkingPolicy()
    private val hangUpPlan = VoiceHangUpPlan()
    private var endCallRunId: String? = null

    // Followed turns whose latest event is a question or a confirmation: they wait on the person, they do not work.
    private val waitingRunIds = mutableSetOf<String>()

    // The timing of the latest spoken turn sent as a new turn, and the events that came before its run id did.
    private var measurement: VoiceTurnTimingMeasurement? = null
    private var sendCountInFlight = 0
    private val earlyEvents = mutableListOf<EarlyEvent>()

    @Volatile
    private var measuredRms = 0f

    /** A cue being played: its track, what it is for, its words and how many frames it has. */
    private class PlayingCue(val track: AudioTrack, val kind: VoiceCueKind, val text: String, val frameCount: Long, val startedAtMS: Long)

    /** An event of the feed that came before the call knew the run it belongs to. */
    private class EarlyEvent(val event: AgentEvent, val atMS: Long)

    // MARK: Starting and ending

    /** Starts the call: the audio first, then the socket. The person has been asked for the microphone. */
    @SuppressLint("MissingPermission")
    fun start() {
        if (com.teanode.app.recordings.RecordingCaptureService.state.value.isRecording) {
            end(context.getString(com.teanode.app.R.string.calls_voice_stop_recording_first))
            return
        }
        audio.start()
        // The call is heard on the speaker, as a speakerphone, unless something private to the person is connected.
        if (!audio.route.value.isPrivate) audio.choose(ChatCallAudioRoute.Speaker)
        try {
            startAudio()
        } catch (error: Exception) {
            end(context.getString(com.teanode.app.R.string.calls_voice_microphone_failed, error.message.orEmpty()))
            return
        }
        openSocket()
        meterJob = scope.launch {
            var listeningSince = 0L
            var answerHeardUntil = 0L
            while (isActive) {
                delay(METER_INTERVAL_MS)
                loudness.value = measuredLevel
                listeningSince = watchForSilence(listeningSince)
                playedSegments()
                // Out of the speaker or the earpiece, the answer and the call's own sounds reach the microphone, and the phone's echo cancelling leaves enough of them (most at the start of a call) to be transcribed as the person. Nothing is sent while they play, and for a moment after, for the room to go quiet; a tap still cuts in. In headphones nothing comes back, and the person can talk over the answer.
                val now = clockMS()
                finishCueIfPlayed(now)
                // A backchannel is made while the person talks, so the microphone is not held for it.
                if (answers.isSpeakingAnswer || playingCue?.kind?.let { kind -> kind != VoiceCueKind.Backchannel } == true) answerHeardUntil = now + ANSWER_ECHO_HOLD_MS
                isHoldingForAnswer = (!isVoiceProcessing || !audio.route.value.isPrivate) && now < answerHeardUntil
                if (hangUpIfDue(now)) return@launch
                playStillWorkingIfDue(now)
                playBackchannelIfDue(now)
            }
        }
        // While muted nothing is sent; the server is told every twenty seconds that the call is still there.
        stillHereJob = scope.launch {
            while (isActive) {
                delay(STILL_HERE_INTERVAL_MS)
                if (muted.value) sendEvent("stillHere")
            }
        }
    }

    /** Ends the call: hung up by the person, or by a problem. */
    fun hangUp() = end(null)

    private fun end(problemText: String?) {
        if (currentState.value == VoiceCallState.Ended) return
        if (problemText != null) problem.value = problemText
        currentState.value = VoiceCallState.Ended
        meterJob?.cancel()
        stillHereJob?.cancel()
        acknowledgementJob?.cancel()
        playingCue?.let { cue -> releaseCue(cue, clockMS()) }
        captureJob?.cancel()
        sendEvent("stop")
        socket?.close(NORMAL_CLOSE, null)
        socket = null
        runCatching { recorder?.stop() }
        recorder?.release()
        recorder = null
        echoCanceler?.release()
        echoCanceler = null
        runCatching { player?.stop() }
        player?.release()
        player = null
        audio.stop()
        scope.cancel()
    }

    /** Mutes or unmutes the microphone: nothing is sent while muted. */
    fun setMuted(isMuted: Boolean) {
        muted.value = isMuted
    }

    // MARK: The audio

    @SuppressLint("MissingPermission")
    private fun startAudio() {
        val minimum = AudioRecord.getMinBufferSize(sampleRate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
        val tenthOfASecondBytes = sampleRate / 10 * 2
        val record = AudioRecord(
            MediaRecorder.AudioSource.VOICE_COMMUNICATION, sampleRate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT,
            maxOf(minimum, tenthOfASecondBytes * 4),
        )
        check(record.state == AudioRecord.STATE_INITIALIZED) { "the microphone did not start" }
        recorder = record
        if (AcousticEchoCanceler.isAvailable()) {
            echoCanceler = AcousticEchoCanceler.create(record.audioSessionId)?.also { canceler -> canceler.enabled = true }
        }
        isVoiceProcessing = echoCanceler != null
        val track = AudioTrack.Builder()
            .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
            .setAudioFormat(AudioFormat.Builder().setSampleRate(ANSWER_SAMPLE_RATE).setChannelMask(AudioFormat.CHANNEL_OUT_MONO).setEncoding(AudioFormat.ENCODING_PCM_16BIT).build())
            .setBufferSizeInBytes(AudioTrack.getMinBufferSize(ANSWER_SAMPLE_RATE, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT) * 4)
            .setTransferMode(AudioTrack.MODE_STREAM)
            .build()
        player = track
        track.play()
        record.startRecording()
        captureJob = CoroutineScope(Dispatchers.IO).launch {
            val buffer = ByteArray(tenthOfASecondBytes)
            while (isActive) {
                val read = record.read(buffer, 0, buffer.size)
                if (read <= 0) continue
                measure(buffer, read)
                val target = socket
                if (target != null && !muted.value && !isHoldingForAnswer) target.send(buffer.toByteString(0, read))
            }
        }
    }

    private var measuredLevel = 0f

    /** How loud a tenth of a second was, for the meter, and how loud the microphone has been since it started. */
    private fun measure(buffer: ByteArray, length: Int) {
        var sum = 0.0
        var index = 0
        while (index + 1 < length) {
            val sample = (buffer[index].toInt() and 0xFF or (buffer[index + 1].toInt() shl 8)).toShort() / 32768.0
            sum += sample * sample
            index += 2
        }
        val rootMeanSquare = sqrt(sum / maxOf(1, length / 2)).toFloat()
        measuredRms = rootMeanSquare
        measuredLevel = minOf(1f, rootMeanSquare * 8)
        loudestLevel = maxOf(loudestLevel, rootMeanSquare)
    }

    /** A microphone that gives nothing for a long time once the server listens is told to the person. */
    private fun watchForSilence(listeningSince: Long): Long {
        if ((currentState.value != VoiceCallState.Listening && currentState.value != VoiceCallState.Hearing) || muted.value) return 0
        val since = if (listeningSince == 0L) System.currentTimeMillis() else listeningSince
        // A person who waits before speaking is not a dead microphone: only a long silence from the start of the call is.
        if (System.currentTimeMillis() - since > SILENCE_WAIT_MS && loudestLevel < SILENT_LEVEL && problem.value == null) {
            problem.value = context.getString(com.teanode.app.R.string.calls_voice_silent_microphone)
            return 0
        }
        return since
    }

    // MARK: The socket

    private fun openSocket() {
        scope.launch {
            try {
                val token = connection.accessToken()
                val address = connection.account.server.websocketEndpoint("/api/v1/agent/voice")
                val request = Request.Builder().url(address.replaceFirst("ws", "http")).build()
                val client = OkHttpClient.Builder().pingInterval(20, TimeUnit.SECONDS).build()
                socket = client.newWebSocket(request, object : WebSocketListener() {
                    override fun onOpen(webSocket: WebSocket, response: Response) {
                        val hello = JsonObject(
                            mapOf(
                                "voiceEvent" to JsonPrimitive("hello"),
                                "authorization" to JsonPrimitive("Bearer $token"),
                                "captureSettings" to JsonObject(
                                    mapOf(
                                        "echoCancellation" to JsonPrimitive(isVoiceProcessing),
                                        "noiseSuppression" to JsonPrimitive(isVoiceProcessing),
                                        "autoGainControl" to JsonPrimitive(isVoiceProcessing),
                                        "sampleRate" to JsonPrimitive(sampleRate),
                                    ),
                                ),
                            ),
                        )
                        webSocket.send(hello.toString())
                    }

                    override fun onMessage(webSocket: WebSocket, text: String) {
                        val event = runCatching { TeaNodeJson.decodeFromString(VoiceCallEvent.serializer(), text) }.getOrNull() ?: return
                        scope.launch { handle(event) }
                    }

                    override fun onFailure(webSocket: WebSocket, failure: Throwable, response: Response?) {
                        scope.launch { if (currentState.value != VoiceCallState.Ended) end(context.getString(com.teanode.app.R.string.calls_problem_lost_connection)) }
                    }

                    override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                        scope.launch { if (currentState.value != VoiceCallState.Ended) end(context.getString(com.teanode.app.R.string.calls_problem_lost_connection)) }
                    }
                })
            } catch (_: Exception) {
                if (currentState.value != VoiceCallState.Ended) end(context.getString(com.teanode.app.R.string.calls_problem_lost_connection))
            }
        }
    }

    private fun sendEvent(name: String, extra: Map<String, kotlinx.serialization.json.JsonElement> = emptyMap()) {
        socket?.send(JsonObject(mapOf("voiceEvent" to JsonPrimitive(name)) + extra).toString())
    }

    private suspend fun handle(event: VoiceCallEvent) {
        when (event.voiceEvent) {
            "ready" -> {
                currentState.value = VoiceCallState.Listening
                event.voiceCues?.let { voiceCues -> prepareCues(voiceCues) }
            }
            "speechStarted" -> {
                val now = clockMS()
                currentState.value = VoiceCallState.Hearing
                hasPersonSpoken = true
                isPersonTalking = true
                utteranceLog.speechStarted(now)
                backchannelTiming.speechStarted(now)
                // Heard talking while nothing plays that could be heard back: the agent's goodbye is not the last word.
                if (!answers.isSpeakingAnswer && playingCue == null) hangUpPlan.cancel()
                // Talking over an answer turns it down at once; the words that follow decide whether it stops.
                if (answers.isSpeakingAnswer) player?.setVolume(0.15f)
            }
            "speechStopped" -> {
                isPersonTalking = false
                utteranceLog.speechStopped(clockMS())
                backchannelTiming.speechStopped()
                if (currentState.value == VoiceCallState.Hearing) currentState.value = if (spokenRuns.isEmpty()) VoiceCallState.Listening else VoiceCallState.Working
            }
            "transcriptDelta" -> caption.value += event.transcriptText.orEmpty()
            "transcriptFinal" -> {
                val utterance = utteranceLog.take()
                var text = (event.transcriptText ?: caption.value).trim()
                caption.value = ""
                // A cue heard back by the microphone is not the person's words.
                if (utterance != null && utterance.overlappedCueTexts.isNotEmpty()) text = VoiceCueWords.without(text, utterance.overlappedCueTexts)
                if (text.isEmpty()) {
                    player?.setVolume(1f)
                } else {
                    send(text, utterance?.stoppedAtMS)
                }
            }
            "transcriptFailed" -> {
                utteranceLog.take()
                caption.value = ""
                player?.setVolume(1f)
            }
            "answerAudio" -> {
                val segmentId = event.answerSegmentId
                val audioText = event.answerAudio
                if (segmentId != null && audioText != null) {
                    if (cueClips.owns(segmentId)) acceptCueSound(audioText, segmentId) else play(audioText, segmentId)
                }
            }
            "answerAudioDone", "answerAudioFailed" -> {
                val segmentId = event.answerSegmentId
                if (segmentId != null && cueClips.owns(segmentId)) {
                    cueRendered(segmentId)
                } else {
                    answers.segmentDone(segmentId).forEach { request -> ask(request) }
                }
            }
            "problem" -> problem.value = event.errorMessage
            "refused", "error" -> end(event.errorMessage ?: context.getString(com.teanode.app.R.string.calls_problem_lost_connection))
        }
    }

    // MARK: Cues

    /** Asks for the sound of every distinct cue text, one after another: the server makes only a few pieces at once, and answers need most of them. */
    private fun prepareCues(voiceCues: VoiceCues) {
        cues = voiceCues
        acknowledgementRotation = VoiceCueRotation(voiceCues.acknowledgementTexts)
        busyAcknowledgementRotation = VoiceCueRotation(voiceCues.busyAcknowledgementTexts)
        stillWorkingRotation = VoiceCueRotation(voiceCues.stillWorkingTexts)
        backchannelRotation = VoiceCueRotation(voiceCues.backchannelTexts)
        cueClips.start(voiceCues.distinctTexts)?.let { request -> ask(request) }
    }

    private fun acceptCueSound(base64: String, segmentId: String) {
        val data = runCatching { Base64.decode(base64, Base64.DEFAULT) }.getOrNull() ?: return
        cueClips.accept(segmentId, data)
    }

    /** A cue's sound has all come (or could not be made): the next is asked for, and the greeting plays when it is the one. */
    private fun cueRendered(segmentId: String) {
        val finished = cueClips.finished(segmentId)
        finished.next?.let { request -> ask(request) }
        val text = finished.text ?: return
        val greetingText = cues?.greetingText?.trim().orEmpty()
        if (!isGreetingHandled && text == greetingText) {
            isGreetingHandled = true
            if (VoiceCuePolicy.shouldGreet(cueSituation(), hasPersonSpoken)) playCue(VoiceCueKind.Greeting, text)
        }
    }

    private fun isCueReady(text: String): Boolean = cueClips.clip(text) != null

    private fun cueSituation() = VoiceCueSituation(
        isAnswerBusy = answers.isBusy, isCuePlaying = playingCue != null, isMuted = muted.value, isPersonTalking = isPersonTalking,
        isWaitingOnPerson = spokenRuns.isNotEmpty() && spokenRuns.all { runId -> runId in waitingRunIds },
    )

    /** Plays a cue's sound on a track of its own, when there is one and no other cue plays. Returns whether it began. */
    private fun playCue(kind: VoiceCueKind, text: String): Boolean {
        val clip = cueClips.clip(text) ?: return false
        if (playingCue != null || currentState.value == VoiceCallState.Ended) return false
        val track = try {
            AudioTrack.Builder()
                .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
                .setAudioFormat(AudioFormat.Builder().setSampleRate(ANSWER_SAMPLE_RATE).setChannelMask(AudioFormat.CHANNEL_OUT_MONO).setEncoding(AudioFormat.ENCODING_PCM_16BIT).build())
                .setBufferSizeInBytes(clip.size)
                .setTransferMode(AudioTrack.MODE_STATIC)
                .build()
        } catch (_: Exception) {
            return false
        }
        track.write(clip, 0, clip.size)
        track.setVolume(kind.volume)
        track.play()
        val now = clockMS()
        playingCue = PlayingCue(track, kind, text, (clip.size / 2).toLong(), now)
        utteranceLog.cueStarted(text)
        quietSinceMS = now
        if (kind == VoiceCueKind.Acknowledgement || kind == VoiceCueKind.BusyAcknowledgement) measurement?.takeIf { timing -> !timing.isSent }?.firstCue(now)
        return true
    }

    /** A cue that has played to its end is let go. */
    private fun finishCueIfPlayed(now: Long) {
        val cue = playingCue ?: return
        val duration = cue.frameCount * 1000 / ANSWER_SAMPLE_RATE
        if (cue.track.playbackHeadPosition >= cue.frameCount || now - cue.startedAtMS > duration + CUE_GRACE_MS) releaseCue(cue, now)
    }

    private fun releaseCue(cue: PlayingCue, now: Long) {
        if (playingCue === cue) {
            playingCue = null
            utteranceLog.cueEnded(now)
            quietSinceMS = now
        }
        runCatching { cue.track.stop() }
        cue.track.release()
    }

    /** A cue gives way to an answer: it fades out in about 80 milliseconds while the answer begins. */
    private fun fadeOutCue() {
        val cue = playingCue ?: return
        playingCue = null
        utteranceLog.cueEnded(clockMS())
        scope.launch {
            try {
                for (step in 1..FADE_STEP_COUNT) {
                    cue.track.setVolume(cue.kind.volume * (1f - step.toFloat() / FADE_STEP_COUNT))
                    delay(FADE_MS / FADE_STEP_COUNT)
                }
            } finally {
                runCatching { cue.track.stop() }
                cue.track.release()
            }
        }
    }

    /** When an answer has not begun 700 ms after a new turn was sent, the next acknowledgement plays, if the moment is right. */
    private fun scheduleAcknowledgement(text: String) {
        acknowledgementJob?.cancel()
        hasAnswerAudioStarted = false
        val voiceCues = cues ?: return
        acknowledgementJob = scope.launch {
            delay(VoiceCuePolicy.ACKNOWLEDGEMENT_DELAY_MS)
            if (VoiceCuePolicy.shouldAcknowledge(cueSituation(), hasAnswerAudioStarted, text, voiceCues.noAcknowledgementPhrases)) {
                acknowledgementRotation.next(::isCueReady)?.let { cueText -> playCue(VoiceCueKind.Acknowledgement, cueText) }
            }
        }
    }

    /** What is said while a turn runs is acknowledged at once. */
    private fun acknowledgeBusy(text: String) {
        val voiceCues = cues ?: return
        if (VoiceCuePolicy.shouldAcknowledgeBusy(cueSituation(), text, voiceCues.noAcknowledgementPhrases)) {
            busyAcknowledgementRotation.next(::isCueReady)?.let { cueText -> playCue(VoiceCueKind.BusyAcknowledgement, cueText) }
        }
    }

    /** A followed turn that has been silent for a while gets a "still on it". */
    private fun playStillWorkingIfDue(now: Long) {
        if (spokenRuns.isEmpty() || cues == null) return
        if (!stillWorkingPolicy.shouldPlay(now, now - quietSinceMS, cueSituation())) return
        val cueText = stillWorkingRotation.next(::isCueReady) ?: return
        if (playCue(VoiceCueKind.StillWorking, cueText)) stillWorkingPolicy.played(now)
    }

    /**
     * "Mm-hmm" at a pause while the person talks at length, never over an answer or while muted. Only in headphones, with
     * the phone's echo cancelling: out of the speaker it would be heard back as their words, and holding the microphone
     * for it would cut theirs.
     */
    private fun playBackchannelIfDue(now: Long) {
        if (!isPersonTalking || cues?.backchannelTexts.isNullOrEmpty()) return
        if (!isVoiceProcessing || !audio.route.value.isPrivate) return
        val situation = cueSituation()
        if (situation.isAnswerBusy || situation.isCuePlaying || situation.isMuted) return
        if (backchannelTiming.isTime(now, measuredRms)) backchannelRotation.next(::isCueReady)?.let { cueText -> playCue(VoiceCueKind.Backchannel, cueText) }
    }

    /** The agent ended the call: hangs up once its turn is done and its goodbye has played, or after eight seconds. Returns whether it did. */
    private fun hangUpIfDue(now: Long): Boolean {
        if (!hangUpPlan.isPending) return false
        val isTurnDone = endCallRunId == null || endCallRunId !in spokenRuns
        if (!hangUpPlan.isDue(now, isTurnDone, !answers.isBusy && playingCue == null)) return false
        hangUp()
        return true
    }

    // MARK: Turns

    /** Sends what the person said as a turn. Said over an answer, the answer stops, and the agent is told how much of it was heard. */
    private suspend fun send(text: String, speechStoppedAtMS: Long?) {
        // The person is heard, so the agent's goodbye is not the end.
        hangUpPlan.cancel()
        val now = clockMS()
        // A turn is new when no followed spoken turn of the call is still running; otherwise it steers the running one.
        val isNewTurn = spokenRuns.isEmpty() && sendCountInFlight == 0
        var interrupted: InterruptedAnswer? = null
        if (answers.isBusy) {
            interrupted = answers.interruption()
            stopSpeaking()
        }
        player?.setVolume(1f)
        currentState.value = VoiceCallState.Working
        quietSinceMS = now
        val newMeasurement = if (isNewTurn) VoiceTurnTimingMeasurement(speechStoppedAtMS, now) else null
        if (newMeasurement != null) {
            sendTiming(measurement)
            measurement = newMeasurement
            stillWorkingPolicy.turnStarted()
            scheduleAcknowledgement(text)
        } else {
            acknowledgeBusy(text)
        }
        sendCountInFlight += 1
        val runId = try {
            sendSpoken(text, interrupted)
        } finally {
            sendCountInFlight -= 1
        }
        if (runId != null) {
            spokenRuns.add(runId)
            if (newMeasurement != null) {
                newMeasurement.agentRunId = runId
                // The turn's own `asked` event may not be seen; the run id coming back is when it began.
                newMeasurement.asked(clockMS())
            }
            val early = earlyEvents.filter { early -> early.event.runId == runId }
            earlyEvents.removeAll(early.toSet())
            early.forEach { found -> followAt(found.event, found.atMS) }
        } else if (newMeasurement != null && measurement === newMeasurement) {
            measurement = null
        }
        if (sendCountInFlight == 0) earlyEvents.clear()
    }

    /** What the conversation's feed says, for the turns this call started. */
    fun follow(event: AgentEvent) = followAt(event, clockMS())

    private fun followAt(event: AgentEvent, atMS: Long) {
        if (currentState.value == VoiceCallState.Ended) return
        val runId = event.runId
        if (runId !in spokenRuns) {
            // The feed can be ahead of the answer to the ask that started the turn.
            if (sendCountInFlight > 0 && runId.isNotEmpty() && earlyEvents.size < MOST_EARLY_EVENTS) earlyEvents.add(EarlyEvent(event, atMS))
            return
        }
        val timing = measurement?.takeIf { found -> found.agentRunId == runId }
        // Any event of the turn but a question or a confirmation says it is working again.
        if (event.kind == "question" || event.kind == "confirmation") waitingRunIds.add(runId) else waitingRunIds.remove(runId)
        when (event.kind) {
            "asked" -> timing?.let { found -> found.askedAtMS = found.askedAtMS?.let { first -> minOf(first, atMS) } ?: atMS }
            "text" -> timing?.firstText(atMS)
            "tool_call" -> if (event.tool == END_CALL_TOOL) {
                endCallRunId = runId
                hangUpPlan.requested(atMS)
            }
            "message" -> speak(spokenTextOf(event.text.orEmpty()))
            "question" -> speak(spokenTextOf(VoiceCallSpeech.questionText(event.note, event.text)))
            "confirmation" -> speak(context.getString(com.teanode.app.R.string.calls_voice_approval_on_screen, spokenTextOf(event.note.orEmpty())))
            "done", "error" -> {
                spokenRuns.remove(runId)
                waitingRunIds.remove(runId)
                sendTiming(timing)
                if (!answers.isBusy && currentState.value == VoiceCallState.Working) currentState.value = VoiceCallState.Listening
            }
        }
    }

    /** Sends where the time went in a turn, once: when its answer begins to play, or when it is done, whichever is first. */
    private fun sendTiming(timing: VoiceTurnTimingMeasurement?) {
        if (timing == null || timing.isSent || timing.agentRunId == null) return
        timing.isSent = true
        sendEvent("turnTiming", mapOf("turnTiming" to timing.toJson(VoiceTurnTimingMeasurement.SURFACE)))
    }

    // MARK: Speaking

    private fun speak(text: String) {
        answers.speak(sentencesOf(text + "\n")).forEach { request -> ask(request) }
    }

    private fun ask(request: VoiceAnswerQueue.SpeakRequest) {
        sendEvent("speakAnswer", mapOf("answerSegmentId" to JsonPrimitive(request.segmentId), "answerText" to JsonPrimitive(request.text)))
    }

    private fun play(base64: String, segmentId: String) {
        val data = runCatching { Base64.decode(base64, Base64.DEFAULT) }.getOrNull() ?: return
        if (data.size < 2 || !answers.isKnown(segmentId)) return
        currentState.value = VoiceCallState.Speaking
        val track = player ?: return
        // A cue gives way to the answer, which needs no acknowledgement now.
        if (!hasAnswerAudioStarted) {
            hasAnswerAudioStarted = true
            acknowledgementJob?.cancel()
            measurement?.takeIf { timing -> !timing.isSent }?.let { timing ->
                timing.firstAudio(clockMS())
                sendTiming(timing)
            }
        }
        fadeOutCue()
        quietSinceMS = clockMS()
        track.write(data, 0, data.size)
        framesWritten += data.size / 2
        framesEndOfSegment[segmentId] = framesWritten
    }

    /** A segment has played once the speaker has reached the end of its sound and the server has sent all of it. */
    private fun playedSegments() {
        val track = player ?: return
        val head = track.playbackHeadPosition.toLong()
        for ((segmentId, endFrame) in framesEndOfSegment.toList()) {
            if (head >= endFrame) {
                framesEndOfSegment.remove(segmentId)
                quietSinceMS = clockMS()
                if (answers.played(segmentId) && currentState.value != VoiceCallState.Ended) {
                    currentState.value = if (spokenRuns.isEmpty()) VoiceCallState.Listening else VoiceCallState.Working
                }
            }
        }
    }

    /** Cuts an answer short, as a tap on the dashboard's meter does. */
    fun cutAnswer() {
        if (!answers.isBusy) return
        stopSpeaking()
        player?.setVolume(1f)
        currentState.value = if (spokenRuns.isEmpty()) VoiceCallState.Listening else VoiceCallState.Working
    }

    private fun stopSpeaking() {
        val pending = answers.stop()
        if (pending.isNotEmpty()) sendEvent("cancelAnswer", mapOf("answerSegmentIds" to JsonArray(pending.map { id -> JsonPrimitive(id) })))
        framesEndOfSegment.clear()
        player?.let { track ->
            track.pause()
            track.flush()
            track.play()
        }
        framesWritten = 0
    }

    private companion object {
        const val ANSWER_SAMPLE_RATE = 24_000
        const val METER_INTERVAL_MS = 100L
        const val ANSWER_ECHO_HOLD_MS = 400L
        const val STILL_HERE_INTERVAL_MS = 20_000L
        const val SILENCE_WAIT_MS = 8_000L
        const val SILENT_LEVEL = 0.00001f
        const val NORMAL_CLOSE = 1000

        /** The tool with which the agent ends the call. */
        const val END_CALL_TOOL = "end_call"

        /** A cue fades out over this long when an answer begins. */
        const val FADE_MS = 80L
        const val FADE_STEP_COUNT = 4

        /** A cue's track is let go this long after its sound should have ended, if the speaker never reports it. */
        const val CUE_GRACE_MS = 500L

        /** The feed's events kept for a run whose id the call has not been told yet. */
        const val MOST_EARLY_EVENTS = 400
    }
}
