import ActivityKit
import AVFoundation
import CallKit
import Foundation
import Observation
import TeaNodeKit

/// VoiceCall is a call with the agent: what the person says is heard by the
/// server and becomes a turn, and the agent's answers are read back to them.
///
/// It is a CallKit call, so iOS treats it as one: it keeps the microphone
/// with the screen locked, shows on the lock screen, goes to AirPods and the
/// car, and gives way to a phone call. The audio runs through the system's
/// voice processing, which cancels the answer's own sound from the
/// microphone, so the person can talk over an answer to cut in.
@MainActor
@Observable
final class VoiceCall: NSObject {
    enum CallState: Equatable {
        case starting, listening, hearing, working, speaking, ended
    }

    private(set) var callState: CallState = .starting
    private(set) var captionText = ""
    private(set) var problemText: String?
    /// How loud the microphone is, for the meter: 0 to 1.
    private(set) var level: Float = 0
    var isMuted = false {
        didSet {
            capture.isMuted = isMuted
            // A muted microphone hears nothing, so no end of speech will come.
            if isMuted {
                isPersonTalking = false
                backchannel.speechStopped()
            }
            if let callActivityId {
                let isMuted = isMuted
                Task { await CallActivities.update(callActivityId, isMuted: isMuted) }
            }
        }
    }

    /// The call's Live Activity: the lock screen's mute and hang up, and
    /// how long the call has run.
    private var callActivityId: String?

    private let connection: Connection
    private let model: ConversationModel
    private let sampleRate: Double
    private let agentName: String

    private var socket: URLSessionWebSocketTask?
    private let engine = AVAudioEngine()
    private let player = AVAudioPlayerNode()
    /// The system's voice processing cancels the answer's sound from the
    /// microphone; on a phone where it gives only silence, the call goes on
    /// without it.
    private var isVoiceProcessing = true
    /// Whether the call plays only into the person's ears (headphones,
    /// AirPods), so nothing it says reaches the microphone.
    private var isEchoFreeRoute = false
    private var isSilenceRetried = false
    private var configurationObserver: (any NSObjectProtocol)?
    /// Watches headphones and AirPods come and go, to move the sound.
    private var routeObserver: (any NSObjectProtocol)?
    private var isTapInstalled = false
    private var engineStartedAt = Date.distantPast
    /// Answers arrive as mono 16-bit PCM at 24000 Hz.
    private let answerFormat = AVAudioFormat(commonFormat: .pcmFormatFloat32, sampleRate: 24000, channels: 1, interleaved: false)!
    private let capture = CaptureSender()

    private let callUUID = UUID()
    private let callController = CXCallController()
    private var provider: CXProvider?
    private var isAudioRunning = false

    /// The turns this call started, whose answers are read out.
    private var spokenRuns: Set<String> = []
    /// Sentences waiting to be spoken, and those asked for or playing.
    private var waitingSentences: [String] = []
    private var segments: [Segment] = []
    private var segmentCount = 0
    private var meterTask: Task<Void, Never>?
    private var stillHereTask: Task<Void, Never>?

    // MARK: Cues

    /// The words the call says by itself, from the server's ready; nil from
    /// a server that has none, and then the call is as it was.
    private var cueTexts: VoiceCueTexts?
    /// The audio of each cue text, once it has been made.
    private var cueClips: [String: AVAudioPCMBuffer] = [:]
    /// The texts still to be asked for, and the one being made. Only one at
    /// a time is asked for: the server makes at most four pieces at once and
    /// an answer needs three of them.
    private var cueTextsToRequest: [String] = []
    private var cueTextBeingMade: (segmentId: String, text: String)?
    private var cueAudioBeingMade = Data()
    private var cueRequestCount = 0
    private var cueRotation = VoiceCueRotation()
    /// Cues play on a player of their own, so that an answer's player is
    /// never taken for a cue's and a cue can be faded without touching it.
    private let cuePlayer = AVAudioPlayerNode()
    private var playingCue: (kind: VoiceCueKind, text: String)?
    /// Changes whenever the cue player is stopped, so that the end of an
    /// old cue is not taken for the end of the one playing now.
    private var cueGeneration = 0
    private var cueFadeTask: Task<Void, Never>?
    /// When each cue last stopped, to tell a cue heard back from the person.
    private var cueEndedAtMS: [String: Int] = [:]
    /// The cues the microphone may have heard since the last transcript.
    private var overlappedCueTexts: Set<String> = []
    private var isGreetingPending = false
    private var hasPersonSpoken = false
    private var isPersonTalking = false
    private var acknowledgementTask: Task<Void, Never>?
    private var stillWorkingPlanner = StillWorkingPlanner()
    private var backchannel = BackchannelTiming()
    private var hangUpPlan = VoiceHangUpPlan()

    // MARK: Turns and timings

    /// Turns sent whose run is not known yet.
    private var pendingSendCount = 0
    /// Followed turns whose latest event is a question or a confirmation: they
    /// wait on the person and are not working.
    private var runsWaitingOnPerson: Set<String> = []
    /// What the feed said of runs this call has not yet been told it started.
    private var unclaimedEvents: [(event: AgentEvent, atMS: Int)] = []
    private var lastSpeechStoppedAtMS: Int?
    private var hasAnswerAudioStartedSinceSend = false
    /// The latest turn sent as a new turn, until it has been reported.
    private var measurement: VoiceTurnMeasurement?
    /// How many buffers of answer audio are scheduled and not yet played.
    private var answerBufferCount = 0
    private var answerGeneration = 0

    /// A monotonic clock in milliseconds.
    private static func nowMS() -> Int {
        Int(ProcessInfo.processInfo.systemUptime * 1000)
    }

    /// How many sentences are asked for ahead of the one playing.
    static let ahead = 3

    struct Segment {
        let segmentId: String
        let text: String
        var isDone = false
        var isPlayed = false
        /// How many of its buffers are scheduled and not yet played.
        var bufferCount = 0
    }

    init(connection: Connection, model: ConversationModel, sampleRate: Int, agentName: String) {
        self.connection = connection
        self.model = model
        self.sampleRate = Double(sampleRate)
        self.agentName = agentName
        super.init()
    }

    // MARK: Starting and ending

    /// Starts the call: CallKit first, and the audio once CallKit has the
    /// audio session ready; without CallKit, the audio at once.
    func start() {
        guard !MeetingRecorder.shared.hasSession else {
            end(problemText: String(localized: "Stop the current recording before starting a live call."))
            return
        }
        Task {
            guard await AVAudioApplication.requestRecordPermission() else {
                end(problemText: String(localized: "TeaNode may not use the microphone. Allow it in Settings, then call again."))
                return
            }
            guard !MeetingRecorder.shared.hasSession else {
                end(problemText: String(localized: "Stop the current recording before starting a live call."))
                return
            }
            startWithCallKit()
        }
    }

    private func startWithCallKit() {
        let configuration = CXProviderConfiguration()
        configuration.supportsVideo = false
        configuration.maximumCallGroups = 1
        configuration.maximumCallsPerCallGroup = 1
        configuration.supportedHandleTypes = [.generic]
        configuration.includesCallsInRecents = false
        let provider = CXProvider(configuration: configuration)
        provider.setDelegate(self, queue: nil)
        self.provider = provider
        let handle = CXHandle(type: .generic, value: agentName)
        let action = CXStartCallAction(call: callUUID, handle: handle)
        action.isVideo = false
        // CallKit answers on a queue of its own: the closures handed to it,
        // to the audio engine and to the socket are Sendable, so none of them
        // claims the main actor on a thread that is not the main one, which
        // Swift checks at run time and stops the app over.
        callController.request(CXTransaction(action: action)) { @Sendable error in
            if error != nil {
                Task { @MainActor in self.startWithoutCallKit() }
            }
        }
    }

    private func startWithoutCallKit() {
        provider = nil
        do {
            try configureAudioSession()
            try AVAudioSession.sharedInstance().setActive(true)
            startAudio()
        } catch {
            end(problemText: String(localized: "The microphone could not be started: \(error.localizedDescription)"))
        }
    }

    /// Ends the call: hung up by the person, by CallKit, or by a problem.
    func hangUp() {
        if provider != nil {
            callController.request(CXTransaction(action: CXEndCallAction(call: callUUID))) { @Sendable _ in }
        }
        end(problemText: nil)
    }

    private func end(problemText: String?) {
        guard callState != .ended else { return }
        if let problemText { self.problemText = problemText }
        callState = .ended
        meterTask?.cancel()
        stillHereTask?.cancel()
        acknowledgementTask?.cancel()
        cueFadeTask?.cancel()
        hangUpPlan.cancel()
        if let socket {
            socket.send(.string(#"{"voiceEvent":"stop"}"#)) { @Sendable _ in }
            socket.cancel(with: .goingAway, reason: nil)
        }
        socket = nil
        capture.socket = nil
        stopEngine()
        if let configurationObserver {
            NotificationCenter.default.removeObserver(configurationObserver)
            self.configurationObserver = nil
        }
        if let routeObserver {
            NotificationCenter.default.removeObserver(routeObserver)
            self.routeObserver = nil
        }
        callActivityId = nil
        Task { await CallActivities.endAll() }
        if provider == nil {
            try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        } else {
            provider?.reportCall(with: callUUID, endedAt: Date(), reason: problemText == nil ? .remoteEnded : .failed)
        }
        model.call = nil
    }

    private func configureAudioSession() throws {
        let session = AVAudioSession.sharedInstance()
        try session.setCategory(.playAndRecord, mode: .voiceChat, options: [.defaultToSpeaker, .allowBluetoothHFP])
    }

    private func showCallActivity() {
        guard callActivityId == nil, ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        let activity = try? Activity.request(
            attributes: CallActivityAttributes(agentTitle: agentName, startedAt: Date()),
            content: ActivityContent(state: CallActivityAttributes.ContentState(isMuted: isMuted), staleDate: nil), pushType: nil)
        callActivityId = activity?.id
    }

    /// The call is heard on the speaker, as a speakerphone, unless something
    /// private to the person is connected: headphones, AirPods or other
    /// Bluetooth, or a car. A call starts on the earpiece otherwise, which
    /// is hard to hear held away from the ear.
    private func routeSound() {
        let session = AVAudioSession.sharedInstance()
        let privatePorts: Set<AVAudioSession.Port> = [.headphones, .bluetoothA2DP, .bluetoothHFP, .bluetoothLE, .carAudio, .airPlay, .usbAudio]
        let outputs = session.currentRoute.outputs
        let earPorts: Set<AVAudioSession.Port> = [.headphones, .bluetoothA2DP, .bluetoothHFP, .bluetoothLE]
        isEchoFreeRoute = !outputs.isEmpty && outputs.allSatisfy { earPorts.contains($0.portType) }
        // Connecting headphones ends an override by itself; only the move
        // to the speaker is made here, and only when it is not there, so
        // the route change it causes does not ask again.
        guard !outputs.contains(where: { privatePorts.contains($0.portType) }), !outputs.contains(where: { $0.portType == .builtInSpeaker }) else { return }
        try? session.overrideOutputAudioPort(.speaker)
    }

    // MARK: Audio and the socket

    private func startAudio() {
        // CallKit can say the audio is active after the call has ended (the
        // recorder taking the microphone back, a late activation): an ended
        // call starts nothing, least of all a Live Activity no one ends.
        guard callState != .ended, !isAudioRunning else { return }
        guard startEngine() else { return }
        routeSound()
        showCallActivity()
        if routeObserver == nil {
            routeObserver = NotificationCenter.default.addObserver(
                forName: AVAudioSession.routeChangeNotification, object: nil, queue: .main
            ) { [weak self] _ in
                MainActor.assumeIsolated { self?.routeSound() }
            }
        }
        openSocket()
        meterTask = Task { [weak self] in
            var listeningSince: Date?
            var answerHeardUntil = Date.distantPast
            while !Task.isCancelled {
                try? await Task.sleep(for: .milliseconds(100))
                guard let self else { return }
                self.level = self.capture.level
                self.watchForSilence(&listeningSince)
                self.watchCues()
                // Out of the speaker or the earpiece, the answer and the
                // call's own sounds reach the microphone, and the phone's
                // echo cancelling leaves enough of them (most at the start
                // of a call) to be transcribed as the person: a greeting by
                // their name came back as words they never said. Nothing is
                // sent while they play, and for a moment after, for the room
                // to go quiet; a tap still cuts in. In headphones nothing
                // comes back, and the person can talk over the answer.
                if self.isSpeakingAnswer || self.playingCue != nil { answerHeardUntil = Date().addingTimeInterval(0.4) }
                self.capture.isHoldingForAnswer = (!self.isVoiceProcessing || !self.isEchoFreeRoute) && Date() < answerHeardUntil
            }
        }
        // While muted nothing is sent; the server is told every twenty
        // seconds that the call is still there.
        stillHereTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(20))
                guard let self else { return }
                if self.isMuted {
                    self.socket?.send(.string(#"{"voiceEvent":"stillHere"}"#)) { @Sendable _ in }
                }
            }
        }
    }

    /// A microphone that gives nothing for three seconds once the server
    /// listens (no buffers, or buffers of exact zeros, which a quiet room
    /// never is) is started again without voice processing; if that is
    /// silent too, the person is told.
    private func watchForSilence(_ listeningSince: inout Date?) {
        guard callState == .listening || callState == .hearing, !isMuted else {
            listeningSince = nil
            return
        }
        let since = listeningSince ?? Date()
        listeningSince = since
        // The phone's voice processing gives exact silence until somebody
        // speaks, so a person who waits before speaking is not a dead
        // microphone: only a long silence from the start of the call is.
        guard Date().timeIntervalSince(since) > 8, capture.loudestLevel < 0.00001 else { return }
        listeningSince = nil
        if !isSilenceRetried {
            isSilenceRetried = true
            isVoiceProcessing = false
            restartEngine()
        } else if problemText == nil {
            problemText = String(localized: "The microphone gives no sound. Check that nothing else is using it, or try AirPods or the speaker.")
        }
    }

    /// Starts the audio again, as iOS asks after the route changes: to
    /// AirPods, the speaker or a car. The same engine is used: a second one
    /// would contend for the voice processing the first still holds.
    private func restartEngine() {
        guard callState != .ended else { return }
        // Turning voice processing on reports a change of its own just as
        // the engine starts; that one needs nothing.
        guard Date().timeIntervalSince(engineStartedAt) > 1 else { return }
        stopEngine()
        // The new route may not take voice processing as the old one did:
        // without it, the call goes on rather than ending.
        if !startEngine(isLastTry: !isVoiceProcessing) {
            isVoiceProcessing = false
            stopEngine()
            _ = startEngine()
        }
    }

    /// Tries again in a moment, while the route is still settling.
    private func restartSoon() {
        Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(500))
            self?.restartEngine()
        }
    }

    private func stopEngine() {
        let engine = engine
        let player = player
        if isTapInstalled {
            try? AudioExceptions.run { engine.inputNode.removeTap(onBus: 0) }
            isTapInstalled = false
        }
        guard isAudioRunning else { return }
        let cuePlayer = cuePlayer
        try? AudioExceptions.run {
            player.stop()
            cuePlayer.stop()
            engine.stop()
        }
        isAudioRunning = false
        // What was scheduled will not play: nothing counts it any more.
        answerGeneration += 1
        answerBufferCount = 0
        cueGeneration += 1
        playingCue = nil
    }

    /// Starts the engine and the microphone's tap. Failing, it ends the call
    /// unless another try follows.
    private func startEngine(isLastTry: Bool = true) -> Bool {
        capture.resetLoudest()
        do {
            let input = engine.inputNode
            if input.isVoiceProcessingEnabled != isVoiceProcessing {
                let isWanted = isVoiceProcessing
                try AudioExceptions.run { try input.setVoiceProcessingEnabled(isWanted) }
            }
            if player.engine == nil {
                let player = player
                let cuePlayer = cuePlayer
                let engine = engine
                let answerFormat = answerFormat
                try AudioExceptions.run {
                    engine.attach(player)
                    engine.connect(player, to: engine.mainMixerNode, format: answerFormat)
                    engine.attach(cuePlayer)
                    engine.connect(cuePlayer, to: engine.mainMixerNode, format: answerFormat)
                }
            }
            let inputFormat = input.outputFormat(forBus: 0)
            // Between routes the microphone can report no format at all; a
            // tap installed then would stop the app.
            guard inputFormat.sampleRate > 0, inputFormat.channelCount > 0 else {
                restartSoon()
                return true
            }
            guard let sendFormat = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: sampleRate, channels: 1, interleaved: true),
                let converter = AVAudioConverter(from: inputFormat, to: sendFormat)
            else {
                throw TeaNodeError.refused(String(localized: "The microphone's format cannot be sent."))
            }
            capture.converter = converter
            capture.sendFormat = sendFormat
            // A tenth of a second at a time, as the dashboard sends it.
            let frames = AVAudioFrameCount(inputFormat.sampleRate / 10)
            let sender = capture
            try AudioExceptions.run {
                input.installTap(onBus: 0, bufferSize: frames, format: inputFormat) { @Sendable buffer, _ in
                    sender.send(buffer)
                }
            }
            isTapInstalled = true
            let engine = engine
            let player = player
            let cuePlayer = cuePlayer
            try AudioExceptions.run {
                try engine.start()
                player.play()
                cuePlayer.play()
            }
            isAudioRunning = true
            engineStartedAt = Date()
        } catch {
            if isLastTry {
                end(problemText: String(localized: "The microphone could not be started: \(error.localizedDescription)"))
            }
            return false
        }
        if configurationObserver == nil {
            configurationObserver = NotificationCenter.default.addObserver(
                forName: .AVAudioEngineConfigurationChange, object: engine, queue: .main
            ) { [weak self] _ in
                MainActor.assumeIsolated { self?.restartEngine() }
            }
        }
        return true
    }

    private func openSocket() {
        Task {
            do {
                let token = try await connection.accessToken()
                let server = await connection.account.server
                var components = URLComponents(url: server.endpoint("/api/v1/agent/voice"), resolvingAgainstBaseURL: false)!
                components.scheme = components.scheme == "http" ? "ws" : "wss"
                let socket = URLSession.shared.webSocketTask(with: components.url!)
                self.socket = socket
                socket.resume()
                let hello: [String: Any] = [
                    "voiceEvent": "hello", "authorization": "Bearer \(token)",
                    "captureSettings": [
                        "echoCancellation": isVoiceProcessing, "noiseSuppression": isVoiceProcessing, "autoGainControl": isVoiceProcessing,
                        "sampleRate": Int(sampleRate),
                    ],
                ]
                let data = try JSONSerialization.data(withJSONObject: hello)
                try await socket.send(.string(String(decoding: data, as: UTF8.self)))
                while callState != .ended {
                    let message = try await socket.receive()
                    if case .string(let text) = message, let event = try? JSONDecoder().decode(VoiceEvent.self, from: Data(text.utf8)) {
                        handle(event)
                    }
                }
            } catch {
                if callState != .ended {
                    end(problemText: String(localized: "The call lost its connection."))
                }
            }
        }
    }

    private func handle(_ event: VoiceEvent) {
        switch event.voiceEvent {
        case "ready":
            capture.socket = socket
            callState = .listening
            if let voiceCues = event.voiceCues { requestCues(voiceCues) }
        case "speechStarted":
            callState = .hearing
            hasPersonSpoken = true
            isPersonTalking = true
            backchannel.speechStarted(atMS: Self.nowMS())
            noteCuesHeardDuringSpeech()
            // Heard talking, and not a cue heard back: no goodbye after all.
            if overlappedCueTexts.isEmpty { hangUpPlan.cancel() }
            // Talking over an answer turns it down at once; the words that
            // follow decide whether it stops.
            if isSpeakingAnswer { player.volume = 0.15 }
        case "speechStopped":
            isPersonTalking = false
            backchannel.speechStopped()
            lastSpeechStoppedAtMS = Self.nowMS()
            if callState == .hearing { callState = spokenRuns.isEmpty ? .listening : .working }
        case "transcriptDelta":
            captionText += event.transcriptText ?? ""
        case "transcriptFinal":
            let transcriptAtMS = Self.nowMS()
            let heardText = (event.transcriptText ?? captionText).trimmingCharacters(in: .whitespacesAndNewlines)
            captionText = ""
            // A cue the microphone heard back is not the person's words.
            let text = overlappedCueTexts.isEmpty ? heardText : VoiceCueEcho.removing(Array(overlappedCueTexts), from: heardText)
            overlappedCueTexts = []
            guard !text.isEmpty else {
                player.volume = 1
                return
            }
            hangUpPlan.cancel()
            send(text, transcriptAtMS: transcriptAtMS)
        case "transcriptFailed":
            captionText = ""
            overlappedCueTexts = []
            player.volume = 1
        case "answerAudio":
            if let segmentId = event.answerSegmentId, let audio = event.answerAudio {
                if segmentId.hasPrefix(VoiceCueTexts.segmentIdPrefix) {
                    acceptCueAudio(audio, segmentId: segmentId)
                } else {
                    play(audio, segmentId: segmentId)
                }
            }
        case "answerAudioDone", "answerAudioFailed":
            if let segmentId = event.answerSegmentId, segmentId.hasPrefix(VoiceCueTexts.segmentIdPrefix) {
                finishCue(segmentId: segmentId, isDone: event.voiceEvent == "answerAudioDone")
                return
            }
            if let index = segments.firstIndex(where: { $0.segmentId == event.answerSegmentId }) {
                segments[index].isDone = true
                // Everything of it has played already, or none ever will.
                if segments[index].bufferCount <= 0 { segments[index].isPlayed = true }
            }
            requestSentences()
            settleAfterPlayback()
        case "problem":
            problemText = event.errorMessage
        case "refused", "error":
            end(problemText: event.errorMessage ?? String(localized: "The call lost its connection."))
        default:
            break
        }
    }

    // MARK: Turns
    // MARK: Turns

    /// Sends what the person said as a turn. Said over an answer, the
    /// answer stops, and the agent is told how much of it was heard. Said
    /// while an earlier turn still runs, it is acknowledged at once; said as
    /// a new turn, it is acknowledged if no answer has started a moment
    /// later.
    private func send(_ text: String, transcriptAtMS: Int) {
        var interrupted: (heardText: String, unheardText: String)?
        if isSpeakingAnswer || !waitingSentences.isEmpty {
            let heard = segments.filter(\.isPlayed).map(\.text).joined(separator: " ")
            let unheard = (segments.filter { !$0.isPlayed }.map(\.text) + waitingSentences).joined(separator: " ")
            interrupted = (heard, unheard)
            stopSpeaking()
        }
        player.volume = 1
        callState = .working
        // Said over an answer, it is a new turn as far as the cues go.
        let isNewTurn = interrupted != nil || (spokenRuns.isEmpty && pendingSendCount == 0)
        pendingSendCount += 1
        if isNewTurn {
            reportMeasurement()
            measurement = VoiceTurnMeasurement(speechStoppedAtMS: lastSpeechStoppedAtMS, transcriptFinalAtMS: transcriptAtMS)
            lastSpeechStoppedAtMS = nil
            hasAnswerAudioStartedSinceSend = false
            stillWorkingPlanner.turnStarted(atMS: transcriptAtMS)
            scheduleAcknowledgement(for: text)
        } else {
            playBusyAcknowledgement()
        }
        Task {
            let runId = await model.sendSpoken(text, interruptedAnswer: interrupted)
            pendingSendCount -= 1
            if let runId {
                claim(runId: runId, isNewTurn: isNewTurn)
            }
            if pendingSendCount == 0 { unclaimedEvents = [] }
        }
    }

    /// Takes a run the call started: what the feed said of it before its id
    /// came back is told now, as of when it was said.
    private func claim(runId: String, isNewTurn: Bool) {
        guard callState != .ended else { return }
        spokenRuns.insert(runId)
        if isNewTurn { measurement?.agentRunId = runId }
        let earlier = unclaimedEvents.filter { $0.event.runId == runId }
        unclaimedEvents.removeAll { $0.event.runId == runId }
        for item in earlier {
            follow(item.event, atMS: item.atMS)
        }
        // The id coming back is when the turn began, if the feed did not
        // say so itself.
        if isNewTurn { measurement?.markAsked(atMS: Self.nowMS()) }
    }

    /// What the conversation's feed says, for the turns this call started.
    func follow(_ event: AgentEvent) {
        follow(event, atMS: Self.nowMS())
    }

    private func follow(_ event: AgentEvent, atMS eventAtMS: Int) {
        guard callState != .ended else { return }
        guard spokenRuns.contains(event.runId) else {
            // The turn may be one whose id has not come back yet.
            if pendingSendCount > 0 {
                unclaimedEvents.append((event, eventAtMS))
                if unclaimedEvents.count > 64 { unclaimedEvents.removeFirst() }
            }
            return
        }
        let isMeasured = measurement?.agentRunId == event.runId
        if event.kind == "question" || event.kind == "confirmation" {
            runsWaitingOnPerson.insert(event.runId)
        } else {
            runsWaitingOnPerson.remove(event.runId)
        }
        switch event.kind {
        case "asked":
            if isMeasured { measurement?.markAsked(atMS: eventAtMS) }
        case "text":
            if isMeasured { measurement?.markFirstText(atMS: eventAtMS) }
        case "tool_call":
            if event.tool == "end_call" { hangUpPlan.asked(runId: event.runId, atMS: eventAtMS) }
        case "message":
            speak(SpokenText.of(event.text ?? ""))
        case "question":
            let choices = (event.text ?? "").split(separator: "\n").joined(separator: ", ")
            speak(SpokenText.of([event.note ?? "", choices].filter { !$0.isEmpty }.joined(separator: " ")))
        case "confirmation":
            speak(String(localized: "I need your approval on screen: \(SpokenText.of(event.note ?? ""))"))
        case "done", "error":
            spokenRuns.remove(event.runId)
            runsWaitingOnPerson.remove(event.runId)
            if isMeasured { reportMeasurement() }
            if !isSpeakingAnswer, waitingSentences.isEmpty, callState == .working { callState = .listening }
        default:
            break
        }
    }

    /// Tells the server where the time went in the latest new turn, once.
    private func reportMeasurement() {
        guard let current = measurement, !current.isReported, let message = current.message(surface: Surface.voice) else { return }
        measurement?.markReported()
        socket?.send(.string(message)) { @Sendable _ in }
    }

    // MARK: Cues

    private var cueSituation: VoiceCueSituation {
        VoiceCueSituation(
            isMuted: isMuted, isPersonTalking: isPersonTalking && !isMuted, isCuePlaying: playingCue != nil,
            isAnswerAudioPlaying: answerBufferCount > 0, isAnswerAudioQueued: isSpeakingAnswer || !waitingSentences.isEmpty)
    }

    /// Asks for the audio of every cue text, one at a time.
    private func requestCues(_ voiceCues: VoiceCueTexts) {
        cueTexts = voiceCues
        cueTextsToRequest = voiceCues.distinctTexts
        isGreetingPending = !voiceCues.texts(for: .greeting).isEmpty
        requestNextCue()
    }

    private func requestNextCue() {
        guard cueTextBeingMade == nil, !cueTextsToRequest.isEmpty, callState != .ended else { return }
        let text = cueTextsToRequest.removeFirst()
        let segmentId = "\(VoiceCueTexts.segmentIdPrefix)\(cueRequestCount)"
        cueRequestCount += 1
        cueTextBeingMade = (segmentId, text)
        cueAudioBeingMade = Data()
        let request: [String: Any] = ["voiceEvent": "speakAnswer", "answerSegmentId": segmentId, "answerText": text]
        if let data = try? JSONSerialization.data(withJSONObject: request) {
            socket?.send(.string(String(decoding: data, as: UTF8.self))) { @Sendable _ in }
        }
    }

    /// Some of a cue's audio: kept, and never given to the answer's player.
    private func acceptCueAudio(_ base64: String, segmentId: String) {
        guard cueTextBeingMade?.segmentId == segmentId, let data = Data(base64Encoded: base64) else { return }
        cueAudioBeingMade.append(data)
    }

    private func finishCue(segmentId: String, isDone: Bool) {
        guard let making = cueTextBeingMade, making.segmentId == segmentId else { return }
        cueTextBeingMade = nil
        if isDone, let clip = buffer(from: cueAudioBeingMade) {
            cueClips[making.text] = clip
        }
        cueAudioBeingMade = Data()
        if isGreetingPending, making.text == cueTexts?.texts(for: .greeting).first {
            isGreetingPending = false
            playGreeting(text: making.text)
        }
        requestNextCue()
    }

    private func playGreeting(text: String) {
        guard cueClips[text] != nil,
            VoiceCuePolicy.mayPlayGreeting(hasPersonSpoken: hasPersonSpoken, situation: cueSituation)
        else { return }
        startCue(.greeting, text: text, gain: VoiceCuePolicy.cueGain)
    }

    /// Plays the next acknowledgement for a new turn once its delay has
    /// passed without an answer starting.
    private func scheduleAcknowledgement(for transcript: String) {
        acknowledgementTask?.cancel()
        guard let cueTexts, !cueTexts.isAcknowledgementSkipped(for: transcript) else { return }
        acknowledgementTask = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(VoiceCuePolicy.acknowledgementDelayMS))
            guard !Task.isCancelled, let self, self.callState != .ended else { return }
            // The turn may have ended without a word in the meantime.
            guard !self.spokenRuns.isEmpty || self.pendingSendCount > 0 else { return }
            guard
                VoiceCuePolicy.mayPlayAcknowledgement(
                    hasAnswerAudioStarted: self.hasAnswerAudioStartedSinceSend, situation: self.cueSituation)
            else { return }
            self.playNextCue(.acknowledgement)
        }
    }

    /// Says the person was heard when they spoke while a turn still runs.
    private func playBusyAcknowledgement() {
        guard VoiceCuePolicy.mayPlayBusyAcknowledgement(situation: cueSituation) else { return }
        playNextCue(.busyAcknowledgement)
    }

    /// Plays the next cue of a kind whose audio is ready; nothing when none is.
    @discardableResult
    private func playNextCue(_ kind: VoiceCueKind, gain: Float = VoiceCuePolicy.cueGain) -> Bool {
        guard let cueTexts, playingCue == nil else { return false }
        let clips = cueClips
        guard let text = cueRotation.next(for: kind, from: cueTexts.texts(for: kind), isAvailable: { clips[$0] != nil }) else { return false }
        return startCue(kind, text: text, gain: gain)
    }

    @discardableResult
    private func startCue(_ kind: VoiceCueKind, text: String, gain: Float) -> Bool {
        guard isAudioRunning, playingCue == nil, let clip = cueClips[text] else { return false }
        cueFadeTask?.cancel()
        cueFadeTask = nil
        cueGeneration += 1
        let generation = cueGeneration
        playingCue = (kind, text)
        cuePlayer.volume = gain
        cuePlayer.scheduleBuffer(clip, completionCallbackType: .dataPlayedBack) { @Sendable [weak self] _ in
            Task { @MainActor in self?.cueEnded(generation: generation) }
        }
        let nowMS = Self.nowMS()
        stillWorkingPlanner.soundHeard(atMS: nowMS)
        if kind == .acknowledgement { measurement?.markFirstCue(atMS: nowMS) }
        // A cue played while the person talks may be heard back.
        if isPersonTalking { overlappedCueTexts.insert(text) }
        return true
    }

    private func cueEnded(generation: Int) {
        guard generation == cueGeneration, let ended = playingCue else { return }
        playingCue = nil
        let nowMS = Self.nowMS()
        cueEndedAtMS[ended.text] = nowMS
        stillWorkingPlanner.soundHeard(atMS: nowMS)
    }

    /// A cue that is playing when an answer starts gives way: it fades out in
    /// a few steps, about eighty milliseconds, and stops.
    private func fadeOutCue() {
        guard let fading = playingCue else { return }
        let nowMS = Self.nowMS()
        cueEndedAtMS[fading.text] = nowMS
        // The cue no longer counts as playing, and its end is not awaited.
        playingCue = nil
        cueGeneration += 1
        let startingVolume = cuePlayer.volume
        cueFadeTask?.cancel()
        cueFadeTask = Task { [weak self] in
            let steps = 4
            for step in 1...steps {
                try? await Task.sleep(for: .milliseconds(VoiceCuePolicy.cueFadeMS / steps))
                guard let self, !Task.isCancelled else { return }
                self.cuePlayer.volume = startingVolume * Float(steps - step) / Float(steps)
            }
            guard let self, !Task.isCancelled, self.playingCue == nil else { return }
            self.cuePlayer.stop()
            self.cuePlayer.play()
        }
    }

    /// The person began to talk: cues playing now, or only just ended, may
    /// be heard back through the microphone.
    private func noteCuesHeardDuringSpeech() {
        let nowMS = Self.nowMS()
        if let playingCue { overlappedCueTexts.insert(playingCue.text) }
        for (text, endedAtMS) in cueEndedAtMS where nowMS - endedAtMS < 500 {
            overlappedCueTexts.insert(text)
        }
    }

    /// An answer's audio began: the turn is answered, and nothing has been
    /// silent since.
    private func noteAnswerAudioStarted() {
        let nowMS = Self.nowMS()
        hasAnswerAudioStartedSinceSend = true
        acknowledgementTask?.cancel()
        stillWorkingPlanner.soundHeard(atMS: nowMS)
        if let current = measurement, !current.isReported {
            measurement?.markFirstAnswerAudio(atMS: nowMS)
            reportMeasurement()
        }
    }

    /// What the call does on its own, a tenth of a second at a time: the
    /// small sounds while the person talks, the cue for a long wait, and the
    /// hang-up the agent asked for.
    private func watchCues() {
        guard callState != .ended else { return }
        let nowMS = Self.nowMS()
        let situation = cueSituation
        // A sound made while the person talks reaches the microphone out of
        // the speaker and would be heard back as their words, and holding
        // the microphone for it would cut theirs: it is made only in
        // headphones, with the phone's echo cancelling.
        let canBackchannel = isVoiceProcessing && isEchoFreeRoute && cueTexts.map { hasCue(.backchannel, in: $0) } == true
        if backchannel.isTime(
            atMS: nowMS, rootMeanSquare: capture.rootMeanSquare,
            isAllowed: canBackchannel && VoiceCuePolicy.mayPlayBackchannel(situation: situation))
        {
            playNextCue(.backchannel, gain: VoiceCuePolicy.backchannelGain)
        }
        if let cueTexts, hasCue(.stillWorking, in: cueTexts),
            stillWorkingPlanner.isTime(atMS: nowMS, isTurnRunning: spokenRuns.contains { !runsWaitingOnPerson.contains($0) }, situation: situation)
        {
            playNextCue(.stillWorking)
        }
        if let hangUpRunId = hangUpPlan.runId {
            let isAnswerFinished = !isSpeakingAnswer && waitingSentences.isEmpty && playingCue == nil
            if hangUpPlan.isDue(atMS: nowMS, isTurnDone: !spokenRuns.contains(hangUpRunId), isAnswerFinished: isAnswerFinished) {
                hangUpPlan.cancel()
                hangUp()
            }
        }
    }

    private func hasCue(_ kind: VoiceCueKind, in texts: VoiceCueTexts) -> Bool {
        texts.texts(for: kind).contains { cueClips[$0] != nil }
    }

    // MARK: Speaking

    private var isSpeakingAnswer: Bool {
        segments.contains { !$0.isPlayed }
    }

    private func speak(_ text: String) {
        let split = SpokenText.sentences(in: text + "\n")
        waitingSentences += split.sentences
        requestSentences()
    }

    /// Asks the server to say the next sentences, a few ahead of the one
    /// playing.
    private func requestSentences() {
        while !waitingSentences.isEmpty, segments.filter({ !$0.isDone }).count < Self.ahead {
            let text = waitingSentences.removeFirst()
            segmentCount += 1
            let segmentId = "\(callUUID.uuidString)-\(segmentCount)"
            segments.append(Segment(segmentId: segmentId, text: text))
            let request: [String: Any] = ["voiceEvent": "speakAnswer", "answerSegmentId": segmentId, "answerText": text]
            if let data = try? JSONSerialization.data(withJSONObject: request) {
                socket?.send(.string(String(decoding: data, as: UTF8.self))) { @Sendable _ in }
            }
        }
    }

    /// The audio of a piece of speech, as sent: mono 16-bit PCM.
    private func buffer(from data: Data) -> AVAudioPCMBuffer? {
        guard data.count >= 2 else { return nil }
        let count = data.count / 2
        guard let buffer = AVAudioPCMBuffer(pcmFormat: answerFormat, frameCapacity: AVAudioFrameCount(count)),
            let channel = buffer.floatChannelData?[0]
        else { return nil }
        buffer.frameLength = AVAudioFrameCount(count)
        data.withUnsafeBytes { raw in
            let samples = raw.bindMemory(to: Int16.self)
            for index in 0..<count {
                channel[index] = Float(Int16(littleEndian: samples[index])) / Float(Int16.max)
            }
        }
        return buffer
    }

    private func play(_ base64: String, segmentId: String) {
        // A piece that was cut short may still have audio on its way.
        guard let data = Data(base64Encoded: base64), let buffer = buffer(from: data),
            let index = segments.firstIndex(where: { $0.segmentId == segmentId })
        else { return }
        // An answer starting gives way to a cue.
        fadeOutCue()
        noteAnswerAudioStarted()
        callState = .speaking
        segments[index].bufferCount += 1
        answerBufferCount += 1
        let generation = answerGeneration
        player.scheduleBuffer(buffer) { @Sendable [weak self] in
            Task { @MainActor in self?.played(segmentId, generation: generation) }
        }
    }

    private func played(_ segmentId: String, generation: Int) {
        guard generation == answerGeneration else { return }
        answerBufferCount = max(0, answerBufferCount - 1)
        stillWorkingPlanner.soundHeard(atMS: Self.nowMS())
        guard let index = segments.firstIndex(where: { $0.segmentId == segmentId }) else { return }
        segments[index].bufferCount -= 1
        // A segment has played once it is done arriving and every buffer of
        // it has.
        if segments[index].isDone, segments[index].bufferCount <= 0 {
            segments[index].isPlayed = true
            segments.removeAll { $0.isPlayed && $0.segmentId != segmentId }
        }
        settleAfterPlayback()
    }

    private func settleAfterPlayback() {
        if !isSpeakingAnswer, waitingSentences.isEmpty {
            callState = spokenRuns.isEmpty ? .listening : .working
        }
    }

    /// Cuts an answer short, as a tap on the dashboard's meter does.
    func cutAnswer() {
        guard isSpeakingAnswer || !waitingSentences.isEmpty else { return }
        stopSpeaking()
        player.volume = 1
        callState = spokenRuns.isEmpty ? .listening : .working
    }

    private func stopSpeaking() {
        let pending = segments.filter { !$0.isPlayed }.map(\.segmentId)
        if !pending.isEmpty, let data = try? JSONSerialization.data(withJSONObject: ["voiceEvent": "cancelAnswer", "answerSegmentIds": pending]) {
            socket?.send(.string(String(decoding: data, as: UTF8.self))) { @Sendable _ in }
        }
        player.stop()
        player.play()
        // Whatever was scheduled is not counted when it is stopped.
        answerGeneration += 1
        answerBufferCount = 0
        segments = []
        waitingSentences = []
    }
}

extension VoiceCall: @preconcurrency CXProviderDelegate {
    func providerDidReset(_ provider: CXProvider) {
        end(problemText: nil)
    }

    func provider(_ provider: CXProvider, perform action: CXStartCallAction) {
        do {
            try configureAudioSession()
            action.fulfill()
            provider.reportOutgoingCall(with: callUUID, startedConnectingAt: Date())
            provider.reportOutgoingCall(with: callUUID, connectedAt: Date())
        } catch {
            action.fail()
        }
    }

    func provider(_ provider: CXProvider, perform action: CXEndCallAction) {
        action.fulfill()
        end(problemText: nil)
    }

    func provider(_ provider: CXProvider, perform action: CXSetMutedCallAction) {
        isMuted = action.isMuted
        action.fulfill()
    }

    func provider(_ provider: CXProvider, didActivate audioSession: AVAudioSession) {
        startAudio()
    }

    func provider(_ provider: CXProvider, didDeactivate audioSession: AVAudioSession) {}
}

/// CaptureSender takes the microphone's buffers on the audio thread,
/// converts them to what the server takes, and sends them; it keeps how
/// loud they were for the meter.
final class CaptureSender: @unchecked Sendable {
    private let lock = NSLock()
    private var _socket: URLSessionWebSocketTask?
    private var _isMuted = false
    private var _level: Float = 0
    var converter: AVAudioConverter?
    var sendFormat: AVAudioFormat?

    var socket: URLSessionWebSocketTask? {
        get { lock.withLock { _socket } }
        set { lock.withLock { _socket = newValue } }
    }

    var isMuted: Bool {
        get { lock.withLock { _isMuted } }
        set { lock.withLock { _isMuted = newValue } }
    }

    private var _isHoldingForAnswer = false
    /// Nothing is sent while an answer or a cue plays out of the speaker,
    /// so it is not heard back as the person.
    var isHoldingForAnswer: Bool {
        get { lock.withLock { _isHoldingForAnswer } }
        set { lock.withLock { _isHoldingForAnswer = newValue } }
    }

    var level: Float { lock.withLock { _level } }

    private var _rootMeanSquare: Float = 0
    /// How loud the microphone was in its latest buffer, as it is, for
    /// telling a pause in speech from speech.
    var rootMeanSquare: Float { lock.withLock { _rootMeanSquare } }

    private var _loudestLevel: Float = 0
    /// The loudest the microphone has been since the engine started; zero
    /// means it has given nothing at all.
    var loudestLevel: Float { lock.withLock { _loudestLevel } }

    func resetLoudest() {
        lock.withLock { _loudestLevel = 0 }
    }

    func send(_ buffer: AVAudioPCMBuffer) {
        if let channel = buffer.floatChannelData?[0], buffer.frameLength > 0 {
            var sum: Float = 0
            for index in 0..<Int(buffer.frameLength) { sum += channel[index] * channel[index] }
            let rootMeanSquare = (sum / Float(buffer.frameLength)).squareRoot()
            lock.withLock {
                _level = min(1, rootMeanSquare * 8)
                _rootMeanSquare = rootMeanSquare
                _loudestLevel = max(_loudestLevel, rootMeanSquare)
            }
        }
        guard let socket, !isMuted, !isHoldingForAnswer, let converter, let sendFormat else { return }
        let ratio = sendFormat.sampleRate / buffer.format.sampleRate
        let capacity = AVAudioFrameCount(Double(buffer.frameLength) * ratio) + 16
        guard let converted = AVAudioPCMBuffer(pcmFormat: sendFormat, frameCapacity: capacity) else { return }
        var isGiven = false
        var error: NSError?
        converter.convert(to: converted, error: &error) { _, status in
            if isGiven {
                status.pointee = .noDataNow
                return nil
            }
            isGiven = true
            status.pointee = .haveData
            return buffer
        }
        guard error == nil, converted.frameLength > 0, let samples = converted.int16ChannelData?[0] else { return }
        let data = Data(bytes: samples, count: Int(converted.frameLength) * 2)
        socket.send(.data(data)) { @Sendable _ in }
    }
}

/// AudioExceptions runs AVFAudio work that may raise an Objective-C
/// exception, and throws it as an error: uncaught, it would end the app.
enum AudioExceptions {
    static func run(_ work: () throws -> Void) throws {
        var thrown: Error?
        try ExceptionCatcher.catchException {
            do {
                try work()
            } catch {
                thrown = error
            }
        }
        if let thrown { throw thrown }
    }
}
