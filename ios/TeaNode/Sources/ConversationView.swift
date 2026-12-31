import PhotosUI
import QuickLook
import SwiftUI
import TeaNodeKit

/// The switches that choose how much of a conversation shows, kept on the
/// phone as the dashboard keeps them in the browser.
enum TranscriptPreference {
    static let showToolCalls = "showToolCalls"
    static let showUsage = "showUsage"
    static let showWorkingNotes = "showWorkingNotes"

    /// Notes about how the agent works rather than what it did, shown only
    /// with the working notes.
    static let workingNoteKinds: Set<String> = ["depth", "call_unreadable"]
}

/// ConversationView is one conversation, laid out like a messaging app: the
/// person's messages on the right, the agent's on the left, and the composer
/// floating over them.
struct ConversationView: View {
    @State var model: ConversationModel
    @Environment(AppModel.self) private var app
    @Environment(\.scenePhase) private var scenePhase
    @AppStorage(TranscriptPreference.showToolCalls) private var isShowingToolCalls = false
    @AppStorage(TranscriptPreference.showUsage) private var isShowingUsage = false
    @AppStorage(TranscriptPreference.showWorkingNotes) private var isShowingWorkingNotes = false
    @State private var transcriptSplit: TranscriptSplit?
    @State private var isAtEnd = true
    /// Where the transcript is scrolled: jumping to its bottom edge works
    /// however far up it is, where scrolling to the last line needs that
    /// line built, which a long lazy list has not done.
    @State private var scrollPosition = ScrollPosition(edge: .bottom)
    /// The jumps to the end while a transcript just opened settles (settleAtEnd).
    @State private var settlingAtEnd: Task<Void, Never>?
    /// When the person last moved the conversation themselves, and the pending second look for its end after a card folds.
    @State private var lastScrolledAt = Date.distantPast
    @State private var refindEnd: Task<Void, Never>?
    /// Whether a finger is on the transcript. Earlier messages are pulled for
    /// and new ones are followed only by what the list does on its own, so
    /// neither is judged while the person is moving it.
    @State private var isFingerOnList = false
    /// How far the transcript is pulled down past its top, in whole points,
    /// while a finger is on it.
    @State private var pullDistancePoints = 0
    /// Whether the pull has gone far enough that letting go reads the page.
    @State private var isPullArmed = false
    /// Whether a page of earlier messages is being read and the person's place
    /// in the transcript put back. The list does not keep its bottom in place
    /// meanwhile, or it would fight the scroll back to the reading place.
    @State private var isRestoringReadingPlace = false
    /// The id of the newest line when the transcript was last at its end, to
    /// tell whether anything has come in since the person scrolled up.
    @State private var lastLineIdWhenAtEnd: String?

    /// The pull that arms reading earlier messages, and the shorter one below
    /// which it disarms again, so it does not flicker at the edge.
    private static let pullArmDistancePoints = 72
    private static let pullDisarmDistancePoints = 56
    /// Where the first message shown before the page lands when put back:
    /// a little below the top, with the end of the new page above it.
    private static let readingPlaceAnchor = UnitPoint(x: 0.5, y: 0.15)

    /// Whether the list keeps its bottom edge in place as it grows, which is
    /// how it follows new messages: only while a finger is off it and no page
    /// of earlier messages is being put in place. Where the person has
    /// scrolled up it does not move what they are reading.
    private var sizeChangeAnchor: UnitPoint? {
        isFingerOnList || isRestoringReadingPlace ? nil : .bottom
    }

    /// Whether lines have come in while the person was reading further up.
    private var hasNewMessages: Bool {
        !isAtEnd && model.transcript.lines.last?.id != lastLineIdWhenAtEnd
    }
    @State private var status = StatusModel()
    @State private var isShowingStatus = false
    /// The sheet that chooses who a call in a group rings.
    @State private var isChoosingCallPeople = false

    private static let endId = "end"

    var body: some View {
        framed
            .modifier(ConversationFollowing(model: model, status: status))
            .modifier(ConversationAlerts(model: model))
            .onDisappear { model.reader.stop() }
            #if DEBUG
                .task {
                    guard DemoServer.isRequested, ProcessInfo.processInfo.arguments.contains("-TeaNodeFastChatRead") else { return }
                    while !Task.isCancelled {
                        do {
                            try await model.load()
                            DemoServer.recordFastChatRead()
                        } catch {}
                        do { try await Task.sleep(for: .milliseconds(600)) } catch { return }
                    }
                }
            #endif
    }

    /// The conversation with its bars, title and status.
    private var framed: some View {
        transcript
            .safeAreaInset(edge: .top, spacing: 0) {
                ConversationBanners(model: model)
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                bottomBar
            }
            .overlay { loading }
            .navigationTitle(model.title)
            .navigationBarTitleDisplayMode(.inline)
            // The bar is see-through: the messages run under it, and only
            // its buttons and the name float above them.
            .toolbarBackgroundVisibility(.hidden, for: .navigationBar)
            // The composer is the conversation's own bar at the bottom, so a tab bar there gives way to it.
            .tabBarHiddenWhenAtBottom()
            .toolbar {
                ToolbarItem(placement: .principal) {
                    titleCapsule
                }
                ToolbarItemGroup(placement: .topBarTrailing) {
                    // What the agent is doing is no part of a chat of people;
                    // a chat of people can be called.
                    if model.isChat {
                        ChatCallButton(model: model) { isChoosingCallPeople = true }
                        ChatMenu(model: model)
                    } else {
                        StatusButton(status: status) { isShowingStatus = true }
                    }
                }
            }
            .sheet(isPresented: $isChoosingCallPeople) {
                ChatCallPeopleSheet(model: model)
            }
            #if DEBUG
                // `-TeaNodeScreen chat-call-choose`: choosing who to call in the group.
                .task {
                    guard DemoServer.isRequested, DemoServer.screen == "chat-call-choose" else { return }
                    await DemoScreenshot.pause(for: .seconds(1))
                    isChoosingCallPeople = true
                }
            #endif
            .sheet(isPresented: $isShowingStatus) {
                if let connection = app.connection {
                    StatusSheet(status: status, connection: connection)
                }
            }
            .sheet(item: Binding(get: { model.selectingText.map(SelectingText.init) }, set: { model.selectingText = $0?.text })) { selecting in
                SelectTextSheet(text: selecting.text)
            }
            .sheet(item: Binding(get: { model.readingText.map(SelectingText.init) }, set: { model.readingText = $0?.text })) { reading in
                SelectTextSheet(text: reading.text, title: "The whole message")
            }
            .sheet(item: Binding(get: { model.editingLine }, set: { model.editingLine = $0 })) { line in
                EditMessageSheet(line: line, model: model)
            }
    }

    /// The name in the bar, with the people's pictures. In a chat with one
    /// other person it opens that person's card.
    @ViewBuilder
    private var titleCapsule: some View {
        if let userId = directChatPersonUserId {
            Button {
                app.openedPerson = .account(userId: userId)
            } label: {
                titleLabel
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens their card")
        } else {
            titleLabel
        }
    }

    private var titleLabel: some View {
        HStack(spacing: 8) {
            if let chat = model.chat {
                ChatAvatarsView(chat: chat, ownUserId: model.ownUserId, size: 22)
            }
            Text(model.title)
                .font(.headline)
                .lineLimit(1)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 6)
        .glassEffect(in: .capsule)
    }

    /// The other person of a direct chat, when they have an account.
    private var directChatPersonUserId: String? {
        guard let chat = model.chat, !chat.isGroup else { return nil }
        let userId = chat.otherMembers(ownUserId: model.ownUserId).first?.userId ?? ""
        return userId.isEmpty ? nil : userId
    }

    /// The messages, scrolling, with the jump to the end.
    private var transcript: some View {
        ScrollViewReader { scroller in
            ScrollView {
                messages(scroller)
                    // Lines of a width that reads well on a wide screen; the
                    // scroll view itself still runs from edge to edge.
                    .readableWidth()
                    .padding(.horizontal)
                    .padding(.vertical, 12)
            }
            .scrollPosition($scrollPosition)
            // The jump to the end is offered only when the end is well out
            // of sight, judged from where the scroll is rather than from a
            // last line, which a new conversation may not have laid out.
            .onScrollGeometryChange(for: Bool.self) { geometry in
                geometry.contentSize.height - geometry.visibleRect.maxY < 160
            } action: { _, isNearEnd in
                isAtEnd = isNearEnd
            }
            // How far the top is pulled down, for the row that offers earlier messages.
            .onScrollGeometryChange(for: Int.self) { geometry in
                Int(max(0, -(geometry.contentOffset.y + geometry.contentInsets.top)).rounded())
            } action: { _, pullPoints in
                guard isFingerOnList else {
                    pullDistancePoints = 0
                    return
                }
                pullDistancePoints = pullPoints
                if pullPoints >= Self.pullArmDistancePoints, !isPullArmed {
                    isPullArmed = true
                } else if pullPoints < Self.pullDisarmDistancePoints, isPullArmed {
                    isPullArmed = false
                }
            }
            // Earlier messages are read only by pulling the list down past its
            // top and letting go. Reaching the top by scrolling reads nothing,
            // which loaded pages by accident and moved what was being read.
            .onScrollPhaseChange { oldPhase, phase in
                let isFingerDown = phase == .tracking || phase == .interacting
                if isFingerDown != isFingerOnList { isFingerOnList = isFingerDown }
                if phase == .interacting { lastScrolledAt = .now }
                if !isFingerDown {
                    let wasArmed = isPullArmed
                    isPullArmed = false
                    pullDistancePoints = 0
                    if wasArmed, oldPhase == .interacting { loadEarlier(scroller) }
                }
            }
            .sensoryFeedback(.impact(weight: .light), trigger: isPullArmed) { _, isArmed in isArmed }
            .defaultScrollAnchor(.bottom, for: .initialOffset)
            .defaultScrollAnchor(.bottom, for: .alignment)
            .defaultScrollAnchor(sizeChangeAnchor, for: .sizeChanges)
            .scrollDismissesKeyboard(.immediately)
            .onChange(of: isAtEnd) { _, isNowAtEnd in
                if isNowAtEnd { lastLineIdWhenAtEnd = model.transcript.lines.last?.id }
            }
            .onChange(of: model.transcript.lines.last?.id) { _, newestId in
                if isAtEnd { lastLineIdWhenAtEnd = newestId }
                // A burst can grow the measured stack faster than the geometry
                // reports the new end. Keep following until the person scrolls.
                if newestId != nil, isAtEnd || scrollPosition.edge == .bottom, !isFingerOnList, !isRestoringReadingPlace {
                    scroller.scrollTo(Self.endId, anchor: .bottom)
                }
            }
            .overlay(alignment: hasNewMessages ? .bottom : .bottomTrailing) {
                if !isAtEnd {
                    Button {
                        withAnimation { scrollPosition.scrollTo(edge: .bottom) }
                    } label: {
                        if hasNewMessages {
                            Label("New messages", systemImage: "arrow.down")
                                .font(.subheadline.weight(.semibold))
                                .padding(.horizontal, 16)
                                .frame(minHeight: 44)
                        } else {
                            Image(systemName: "arrow.down")
                                .font(.headline)
                                .frame(minWidth: 44, minHeight: 44)
                        }
                    }
                    // Mostly solid, so the words under it are not read through it.
                    .background(Color(.systemBackground).opacity(0.85), in: .capsule)
                    .glassEffect(.regular.interactive(), in: .capsule)
                    .accessibilityLabel(hasNewMessages ? Text("New messages") : Text("Jump to the end"))
                    .padding()
                }
            }
            .onChange(of: model.sentCount) {
                withAnimation { scrollPosition.scrollTo(edge: .bottom) }
            }
            // A card that folds when answered shrinks the list under the
            // scroll: the end is found again once the smaller card has been
            // laid out, or the view is left past the content, blank. Not when
            // the person has scrolled since; a newer fold replaces it.
            .onChange(of: model.cardSettledCount) {
                let foldedAt = Date.now
                scrollPosition.scrollTo(edge: .bottom)
                refindEnd?.cancel()
                refindEnd = Task { @MainActor in
                    try? await Task.sleep(for: .milliseconds(150))
                    guard !Task.isCancelled, lastScrolledAt < foldedAt else { return }
                    scrollPosition.scrollTo(edge: .bottom)
                }
            }
            // Read, or read again on coming back: opened at its end, where
            // the newest message is, whatever the lazy list measured first.
            .onChange(of: model.isLoaded) { _, isLoaded in
                if isLoaded { settleAtEnd(scroller) }
            }
            .onChange(of: model.conversationId) { previousId, _ in
                if previousId != nil, model.isLoaded { settleAtEnd(scroller) }
            }
            .onAppear {
                if model.isLoaded { settleAtEnd(scroller) }
            }
            // The cards of the messages read so far, asked for before the lazy
            // list draws them (LinkPreviewBelow).
            .task(id: LinkPreviewsAhead(conversationId: model.conversationId, lineCount: model.transcript.lines.count)) {
                await readLinkPreviewsAhead()
            }
            #if DEBUG
                .task(id: model.isLoaded) {
                    // `-TeaNodeScreen conversation-long-message`: scrolled back to where the long message starts, its
                    // first line at the top (the row that says what is above sits just out of sight);
                    // `conversation-long-message-read`: the whole of it open.
                    guard DemoServer.isRequested, let screen = DemoServer.screen, screen.hasPrefix("conversation-long-message"), model.isLoaded
                    else { return }
                    await DemoScreenshot.pause(for: .seconds(2))
                    // Again once the lazy list has measured the long message:
                    // it is drawn at an estimated height first, and the bottom
                    // anchor for size changes pulls the view back down by the
                    // difference, which left its first line out of sight.
                    for _ in 0..<3 {
                        if let firstId = ConversationItem.items(of: shownLines).first?.id {
                            scroller.scrollTo(firstId, anchor: .top)
                        } else {
                            scrollPosition.scrollTo(edge: .top)
                        }
                        await DemoScreenshot.pause(for: .milliseconds(500))
                    }
                    if screen == "conversation-long-message-read" {
                        model.readingText = model.transcript.lines.first(where: { $0.kind == .person })?.text
                    }
                    // `conversation-long-message-reading`: being read aloud, with its
                    // banner; `conversation-long-message-menu`: the actions of a message.
                    if let line = model.transcript.lines.first(where: { $0.kind == .person }) {
                        if screen == "conversation-long-message-reading" { model.reader.showReading(line) }
                        if screen == "conversation-long-message-menu" {
                            MessageActionsPresenter.present(line: line, model: model, app: app)
                        }
                    }
                }
            #endif
        }
    }

    /// Asks for the cards of the messages read so far, the newest first, so
    /// that each is there when its message is first drawn.
    private func readLinkPreviewsAhead() async {
        guard let conversationId = model.conversationId else { return }
        let links = LinkPreview.linksAhead(of: model.transcript.lines)
        guard !links.isEmpty else { return }
        let askedAt = Date.now
        let wasAtEnd = isAtEnd
        let app = app
        await withTaskGroup(of: Void.self) { group in
            for link in links {
                group.addTask { _ = await app.linkPreview(for: link, inConversation: conversationId) }
            }
        }
        // The cards of the newest messages, drawn now, made the list taller
        // under a conversation just opened at its end: the end is found again
        // once they are laid out, as after a card folds. Not when the person
        // has scrolled since.
        guard wasAtEnd, !Task.isCancelled else { return }
        try? await Task.sleep(for: .milliseconds(150))
        guard !Task.isCancelled, lastScrolledAt < askedAt else { return }
        scrollPosition.scrollTo(edge: .bottom)
    }

    /// Opens the transcript at its end and keeps it there while the rows
    /// settle. The first jump to the edge is made from heights the lazy list
    /// guessed for rows it had not drawn; when the newest rows came out taller
    /// (a table, a card, a quoted reply), the view was left well above the
    /// end, with the newest messages below it. The last row is asked for by
    /// its id a few times as the layout settles, which draws it, and the edge
    /// after it. Not once the person has scrolled.
    private func settleAtEnd(_ scroller: ScrollViewProxy) {
        transcriptSplit = TranscriptSplit(openingIds: ConversationItem.items(of: shownLines).map(\.id))
        let openedAt = Date.now
        scrollPosition.scrollTo(edge: .bottom)
        settlingAtEnd?.cancel()
        settlingAtEnd = Task { @MainActor in
            for waitMilliseconds in [80, 250, 600, 1200] {
                try? await Task.sleep(for: .milliseconds(waitMilliseconds))
                guard !Task.isCancelled, lastScrolledAt < openedAt, !isFingerOnList else { return }
                if let lastId = ConversationItem.items(of: shownLines).last?.id {
                    scroller.scrollTo(lastId, anchor: .bottom)
                }
                scrollPosition.scrollTo(edge: .bottom)
            }
        }
    }

    private func messages(_ scroller: ScrollViewProxy) -> some View {
        let items = ConversationItem.items(of: shownLines)
        let readers = model.chat.map { model.transcript.readers(of: $0.members, ownUserId: model.ownUserId) } ?? [:]
        func row(at position: Int, item: ConversationItem) -> some View {
            ConversationItemView(
                item: item, previous: position > 0 ? items[position - 1] : nil, readers: readers, model: model,
                isShowingUsage: isShowingUsage, isShowingToolCalls: isShowingToolCalls || model.conversation?.jobKind == "mcp")
                #if DEBUG
                    .background {
                        if DemoServer.isRequested, ProcessInfo.processInfo.arguments.contains("-TeaNodeRowFrames") {
                            Color.clear.accessibilityElement().accessibilityIdentifier("row-\(item.id)")
                        }
                    }
                #endif
                .id(item.id)
        }
        return VStack(alignment: .leading, spacing: 10) {
            if !items.isEmpty {
                let indexed = Array(items.enumerated())
                let lazyCount = transcriptSplit?.lazyCount(in: items.map(\.id)) ?? max(0, items.count - TranscriptSplit.measuredRowCount)
                LazyVStack(alignment: .leading, spacing: 10) {
                    if model.isLoaded, !model.transcript.lines.isEmpty {
                        EarlierMessagesRow(
                            situation: earlierRowState, pullDistancePoints: pullDistancePoints, onLoad: { loadEarlier(scroller) })
                    }
                    ForEach(indexed.prefix(lazyCount), id: \.element.id) { position, item in
                        row(at: position, item: item)
                    }
                }
                // A tall offscreen reply can draw past the lazy stack's estimated end.
                .clipped()
                ForEach(indexed.dropFirst(lazyCount), id: \.element.id) { position, item in
                    row(at: position, item: item)
                }
            }
            if model.isChat {
                ChatTypingLine(names: model.typing.names(), agentNames: model.typing.agentSpeakers(ownedWords: ChatWords.agentOf))
            }
            if model.runningRunId != nil, model.transcript.lines.last?.isStreaming != true {
                TypingBubble()
            }
            if model.runningRunId == nil, !model.transcript.offeredSuggestions.isEmpty {
                SuggestionsRow(suggestions: model.transcript.offeredSuggestions) { suggestion in
                    Task { await model.sendSuggestion(suggestion) }
                }
            }
            if model.isLoaded, model.transcript.lines.isEmpty {
                if model.isChat {
                    Text("Nothing has been said here yet. Say hello.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .padding(.top, 40)
                } else {
                    EmptyConversation(model: model)
                }
            }
            Color.clear.frame(height: 1).id(Self.endId)
        }
    }

    /// Whether the agent's steps show: while a turn works through them, and
    /// after it while any is left.
    private var isShowingTodos: Bool {
        !model.todos.isEmpty && (model.runningRunId != nil || model.todos.contains(where: { !$0.isDone }))
    }

    /// The message replied to, the agent's steps tucked behind the composer,
    /// and the composer.
    private var bottomBar: some View {
        VStack(spacing: 8) {
            ForEach(model.references, id: \.self) { reference in
                let drop = { model.references.removeAll { $0 == reference } }
                if let subject = reference.subject {
                    ReferenceBar(subject: subject, from: reference.from ?? "", onCancel: drop)
                } else if let path = reference.path {
                    ReferenceStrip(systemImage: "brain", title: reference.name ?? path, detail: path, onCancel: drop)
                } else if reference.recordingId != nil {
                    ReferenceStrip(systemImage: "waveform", title: reference.label, detail: "", onCancel: drop)
                } else if reference.photoId != nil {
                    ReferenceStrip(
                        systemImage: "photo", title: reference.label.isEmpty ? String(localized: "Photo") : reference.label, detail: "",
                        onCancel: drop)
                } else if reference.feedItemId != nil {
                    ReferenceStrip(systemImage: "newspaper", title: String(localized: "Card: \(reference.label)"), detail: "", onCancel: drop)
                } else if reference.financeTransactionId != nil {
                    ReferenceStrip(
                        systemImage: "creditcard", title: reference.merchantName.flatMap { $0.isEmpty ? nil : $0 } ?? reference.description ?? "",
                        detail: [FinanceMoney.shown(reference.amount, currencyCode: reference.currencyCode), reference.postedOn ?? ""].filter { !$0.isEmpty }.joined(separator: " · "),
                        onCancel: drop)
                } else {
                    ReplyBar(reply: reference, authorName: model.replyAuthorName(of: reference), onCancel: drop)
                }
            }
            // The agents an @ in the box offers, above the composer.
            if !model.mentionSuggestions.isEmpty {
                MentionMenu(choices: model.mentionSuggestions) { choice in model.choose(mention: choice) }
            }
            // The steps sit behind the composer and stick out above it,
            // sliding up from behind it when a turn makes a list and back
            // down when the turn ends with nothing left.
            VStack(spacing: -TodoPanel.tuckedUnder) {
                if isShowingTodos {
                    TodoPanel(todos: model.todos)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                        .zIndex(0)
                }
                Group {
                    if model.isObserved {
                        ObservedNote(ownerName: model.actingAs)
                    } else if let call = model.call {
                        CallBar(call: call)
                    } else {
                        Composer(model: model)
                    }
                }
                .zIndex(1)
            }
            .animation(.spring(duration: 0.4, bounce: 0.15), value: isShowingTodos)
        }
        // As wide as the messages above it, not the whole window.
        .readableWidth()
    }

    @ViewBuilder
    private var loading: some View {
        if !model.isLoaded {
            if let problemText = model.loadProblemText {
                ContentUnavailableView("Cannot reach your agent", systemImage: "wifi.exclamationmark", description: Text(problemText))
            } else {
                ProgressView()
            }
        }
    }

    /// What the row at the top of the transcript says.
    private var earlierRowState: EarlierMessagesRow.Situation {
        if model.isLoadingEarlier { return .loading }
        if let problemText = model.earlierProblemText { return .failed(problemText) }
        if model.earlierCount == 0 { return .atStart }
        return isPullArmed ? .armed : .pulling
    }

    /// Reads the page before the first message shown, then puts that message
    /// back where it was read: a little below the top, with the end of the new
    /// page above it. Put back again once pictures and cards have settled.
    private func loadEarlier(_ scroller: ScrollViewProxy) {
        guard model.isLoaded, !model.isLoadingEarlier, model.earlierCount > 0 else { return }
        let firstId = ConversationItem.items(of: shownLines).first?.id
        isRestoringReadingPlace = true
        Task {
            await model.loadEarlier()
            if let firstId {
                // Once the new page has been laid out.
                try? await Task.sleep(for: .milliseconds(50))
                scroller.scrollTo(firstId, anchor: Self.readingPlaceAnchor)
                try? await Task.sleep(for: .milliseconds(400))
                scroller.scrollTo(firstId, anchor: Self.readingPlaceAnchor)
            }
            isRestoringReadingPlace = false
        }
    }

    /// The lines the switches leave on screen.
    private var shownLines: [TranscriptLine] {
        let isMCPRecord = model.conversation?.jobKind == "mcp"
        return model.transcript.lines.filter { line in
            switch line.kind {
            case .tool:
                return isShowingToolCalls || isMCPRecord || !AgentFile.of(toolResult: line.text).isEmpty
            case .checkIn:
                return isShowingWorkingNotes || line.detail == CheckInOrigin.goalNeedsYou.rawValue || line.detail == CheckInOrigin.goalDone.rawValue
            case .note:
                return isShowingWorkingNotes || !TranscriptPreference.workingNoteKinds.contains(line.detail)
            default:
                return true
            }
        }
    }
}

/// ConversationFollowing keeps a conversation and its head up to date while
/// the app is in front: iOS closes the feed in the background, and coming
/// back opens it again at once.
struct ConversationFollowing: ViewModifier {
    let model: ConversationModel
    let status: StatusModel
    @Environment(AppModel.self) private var app
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content
            .task(id: scenePhase == .active) {
                if scenePhase == .active, let connection = app.connection {
                    await status.follow(connection: connection) { model.conversationId }
                }
            }
            .task(id: scenePhase == .active) {
                if scenePhase == .active {
                    await model.follow()
                }
            }
            .environment(\.openURL, OpenURLAction { address in app.route(address) })
            .environment(\.pictureConversationId, model.conversationId)
            // What a message's card opens is shown here, not by the card, which the
            // list of messages lets go of once it is far from the screen.
            .messagePresentations()
            .onChange(of: app.askingAbout, initial: true) { _, reference in
                // A mail asked about elsewhere becomes what the next message
                // refers to.
                guard let reference else { return }
                model.refer(to: reference)
                app.askingAbout = nil
            }
            // A chat of people shows a banner when a call is going in it: read
            // when the chat opens, and kept up to date by ChatCallEvents after.
            .task(id: "\(model.conversationId ?? "")-\(model.isChat)") {
                guard model.isChat, let conversationId = model.conversationId, let connection = app.connection else { return }
                await ChatCallManager.shared.readGoingCall(inConversation: conversationId, connection: connection)
            }
            .onChange(of: app.isCallRequested, initial: true) { startRequestedCall() }
            .onChange(of: app.openingRequest, initial: true) { _, opening in
                guard let opening, opening.conversationId == model.conversationId else { return }
                app.openingRequest = nil
                // An idea that started a goal has no opening request.
                if opening.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { return }
                Task { await model.sendSuggestion(opening.text) }
            }
            .onChange(of: scenePhase) { _, phase in
                // A turn left running shows on the lock screen until it ends;
                // a call shows there already, through CallKit.
                if phase == .background, let runId = model.runningRunId, model.call == nil {
                    TurnActivities.start(runId: runId, agentTitle: app.agentTitle, connection: model.connection)
                } else if phase == .active {
                    TurnActivities.endAll()
                    if model.call == nil { Task { await CallActivities.endAll() } }
                }
            }
            .onChange(of: model.canCall) { startRequestedCall() }
    }

    /// Starts the call Siri asked for, once the server has said calls work.
    private func startRequestedCall() {
        guard app.isCallRequested, model.canCall else { return }
        app.isCallRequested = false
        model.startCall()
    }
}

/// ConversationAlerts are what a conversation says when something goes
/// wrong, and the haptics of sending. Files it opens are shown by
/// FilePreviewPresenter, at the root.
struct ConversationAlerts: ViewModifier {
    @Bindable var model: ConversationModel

    func body(content: Content) -> some View {
        content
            .sensoryFeedback(.success, trigger: model.sentCount)
            .toast(done: .constant(nil), problem: $model.voiceProblemText, buttons: $model.voiceToastButtons)
            .alert("Something went wrong", isPresented: $model.isShowingSendProblem, presenting: model.sendProblemText) { _ in
                Button("OK", role: .cancel) {}
            } message: { text in
                Text(text)
            }
            .alert(
                "Delete this message?", isPresented: Binding(get: { model.deletingLine != nil }, set: { if !$0 { model.deletingLine = nil } }),
                presenting: model.deletingLine
            ) { line in
                Button("Delete", role: .destructive) { Task { await model.delete(line) } }
                Button("Cancel", role: .cancel) {}
            } message: { _ in
                Text("Everybody in the chat will see “Message deleted” in its place.")
            }
    }
}

/// ConversationBanners say what kind of conversation this is when it is not
/// an ordinary one: somebody else's agent, a record of what the agent did on
/// its own, a goal waiting for the person.
struct ConversationBanners: View {
    let model: ConversationModel
    @Environment(AppModel.self) private var app

    var body: some View {
        VStack(spacing: 6) {
            if model.reader.isReading {
                Banner(systemImage: "speaker.wave.2", text: String(localized: "Reading aloud. Tap to stop.")) {
                    model.reader.stop()
                }
            }
            if let actingAs = model.actingAs, !model.isObserved {
                Banner(systemImage: "person.badge.key", text: String(localized: "This is \(actingAs)'s agent. What you say here reaches it as \(actingAs), and the server log says you did."))
            }
            if model.conversation?.kind == "run" {
                Banner(systemImage: "clock.arrow.circlepath", text: String(localized: "What your agent did on its own, as it happened. Ask about it here, or go back to the main chat.")) {
                    app.openedConversationId = ""
                }
            }
            if let conversation = model.conversation, conversation.kind == "goal", let goal = conversation.goal, !goal.isEmpty {
                GoalHeader(conversation: conversation, goal: goal)
            }
            // A chat with a call going: how many are on it, and Join.
            if model.isChat {
                ChatCallBanner(model: model)
            }
            if model.isChat, !model.canWrite {
                if model.chat?.isRemoved == true {
                    Banner(systemImage: "person.fill.xmark", text: String(localized: "You are not in this chat any more. You can read it, but not write to it."))
                } else {
                    Banner(systemImage: "person.fill.xmark", text: String(localized: "You no longer share a circle with this person, so you cannot write to them."))
                }
            }
        }
        .padding(.horizontal)
    }
}

/// ObservedNote takes the composer's place in a conversation the reader is
/// observing: plain footer text, as a system list's footer reads, because
/// nothing can be typed here.
struct ObservedNote: View {
    /// Whose conversation it is; nil when the server did not say.
    let ownerName: String?

    var body: some View {
        Text(text)
            .font(.footnote)
            .foregroundStyle(.secondary)
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 24)
            .padding(.vertical, 12)
            .accessibilityElement(children: .combine)
    }

    private var text: String {
        if let ownerName, !ownerName.isEmpty {
            return String(localized: "This is \(ownerName)'s conversation. You are observing it and cannot write here.")
        }
        return String(localized: "This is another person's conversation. You are observing it and cannot write here.")
    }
}

/// Banner is one line of what kind of conversation this is.
struct Banner: View {
    let systemImage: String
    let text: String
    var action: (() -> Void)?

    var body: some View {
        Group {
            if let action {
                Button(action: action) { label }
                    .buttonStyle(.plain)
            } else {
                label
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        // A thick blur, not see-through glass: the messages scroll under
        // it, and through glass their words ran into the banner's.
        .background(.regularMaterial, in: .rect(cornerRadius: 14, style: .continuous))
    }

    private var label: some View {
        Label(text, systemImage: systemImage)
            .font(.footnote)
            .foregroundStyle(.secondary)
    }
}

/// GoalHeader is a goal's conversation's one line at the top: where the
/// goal stands and the start of what it is. The whole of it, and what it
/// waits on, open in a sheet: pinned whole over the messages, a long goal
/// covered half the screen.
struct GoalHeader: View {
    let conversation: AgentConversation
    let goal: String
    @State private var isShowingGoal = false
    @Environment(AppModel.self) private var app

    var body: some View {
        Button {
            isShowingGoal = true
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "target")
                    .foregroundStyle(Color(.secondaryLabel))
                Text(GoalWords.state(conversation.goalState))
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(conversation.goalState == "waiting" ? Color.orange : Color(.secondaryLabel))
                    .fixedSize()
                Text(GoalWords.firstSentence(of: goal))
                    .font(.footnote)
                    .foregroundStyle(Color(.label))
                    .lineLimit(1)
                Spacer(minLength: 0)
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(Color(.tertiaryLabel))
            }
            .padding(.horizontal, 14)
            .frame(minHeight: 44)
            .background(.regularMaterial, in: .capsule)
            .contentShape(.capsule)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Text(GoalWords.summary(of: conversation)))
        .accessibilityHint(Text("Shows the whole goal"))
        .sheet(isPresented: $isShowingGoal) {
            NavigationStack {
                Form {
                    Section {
                        Text(goal).textSelection(.enabled)
                    } header: {
                        Text("Goal")
                    } footer: {
                        Text(GoalWords.state(conversation.goalState))
                    }
                    if conversation.goalState == "waiting", let note = conversation.goalNote, !note.isEmpty {
                        Section("Waiting for you") {
                            Text(note).textSelection(.enabled)
                        }
                    }
                    Section {
                        Button("Open Goals", systemImage: "target") {
                            isShowingGoal = false
                            app.openedSection = .goals
                        }
                        .actionColor()
                    }
                }
                .navigationTitle(conversation.title ?? String(localized: "Goal"))
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Done") { isShowingGoal = false }
                    }
                }
            }
            .presentationDetents([.medium, .large])
        }
    }
}

/// GoalWords say where a goal stands, in the dashboard's words.
enum GoalWords {
    static func state(_ goalState: String?) -> String {
        switch goalState {
        case "working": String(localized: "working")
        case "waiting": String(localized: "waiting for you")
        case "paused": String(localized: "paused")
        case "met": String(localized: "met")
        case "dropped": String(localized: "dropped")
        default: goalState ?? ""
        }
    }

    static func summary(of conversation: AgentConversation) -> String {
        "\(state(conversation.goalState)) · \(conversation.goal ?? "")"
    }

    /// The goal's first sentence, for the one line at the top.
    static func firstSentence(of goal: String) -> String {
        let flat = goal.split(whereSeparator: \.isNewline).first.map(String.init) ?? goal
        if let end = flat.range(of: ". ") {
            return String(flat[..<end.lowerBound])
        }
        return flat
    }
}

/// ConversationItem is one thing on the screen: a line of the transcript,
/// or the day between two lines on different days.
enum ConversationItem: Identifiable {
    case line(TranscriptLine)
    case day(Date)

    var id: String {
        switch self {
        case .line(let line): line.id
        case .day(let date): "day-\(date.timeIntervalSince1970)"
        }
    }

    /// The line, when this is one.
    var line: TranscriptLine? {
        if case .line(let line) = self { return line }
        return nil
    }

    static func items(of lines: [TranscriptLine]) -> [ConversationItem] {
        var items: [ConversationItem] = []
        var lastDay: Date?
        for line in lines {
            if let date = ServerTime.date(line.at) {
                let day = Calendar.current.startOfDay(for: date)
                if day != lastDay {
                    items.append(.day(day))
                    lastDay = day
                }
            }
            items.append(.line(line))
        }
        return items
    }
}

struct ConversationItemView: View {
    let item: ConversationItem
    /// The item before this one, which says whether a chat message begins a
    /// run of its author's: a day between two ends one.
    var previous: ConversationItem?
    /// For a chat, who has read as far as which message.
    var readers: [String: [ChatMember]] = [:]
    let model: ConversationModel
    let isShowingUsage: Bool
    let isShowingToolCalls: Bool
    @Environment(AppModel.self) private var app

    var body: some View {
        switch item {
        case .day(let date):
            Text(Self.dayText(date))
                .font(.caption)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity)
                .padding(.top, 6)
        case .line(let line):
            switch line.kind {
            case .person where line.isCallLine:
                // A call's line, drawn from the call and not as words.
                ChatCallLineCard(line: line, model: model)
            case .person:
                if let author = line.author {
                    ChatLineFrame(
                        line: line, author: author, isRunStart: line.beginsRun(after: previous?.line),
                        readers: line.messageId.flatMap { readers[$0] } ?? []
                    ) {
                        PersonBubble(line: line, mentions: model.mentionWords(of: line), onTranscribe: { await model.transcribe(line) }) {
                            model.readingText = line.text
                        }
                            .onLongPressGesture(minimumDuration: 0.35) {
                                if line.messageId != nil { MessageActionsPresenter.present(line: line, model: model, app: app) }
                            }
                            .linkPreviewBelow(
                                conversationId: model.conversationId, text: line.text, isMarkdown: false,
                                alignment: author.isOwnWords ? .trailing : .leading, isReady: !line.isBeingSent && !line.isDeleted)
                    }
                } else {
                    PersonBubble(line: line) { model.readingText = line.text }
                        .onLongPressGesture(minimumDuration: 0.35) {
                            MessageActionsPresenter.present(line: line, model: model, app: app)
                        }
                        .linkPreviewBelow(
                            conversationId: model.conversationId, text: line.text, isMarkdown: false, alignment: .trailing,
                            isReady: !line.isBeingSent)
                }
            case .answer where line.author != nil:
                // An agent's words said in a chat: under its name, in front of
                // the people in it.
                if let author = line.author {
                    ChatLineFrame(
                        line: line, author: author, isRunStart: line.beginsRun(after: previous?.line),
                        readers: line.messageId.flatMap { readers[$0] } ?? []
                    ) {
                        if line.isDeleted {
                            DeletedMessageBubble()
                        } else {
                            AgentBubble(reactions: line.reactions) {
                                MarkdownView(text: line.text, isSelectable: false, mentions: model.mentionWords(of: line))
                            }
                            .onLongPressGesture(minimumDuration: 0.35) {
                                MessageActionsPresenter.present(line: line, model: model, app: app)
                            }
                            .linkPreviewBelow(
                                conversationId: model.conversationId, text: line.text, isMarkdown: true, alignment: .leading,
                                isReady: !line.isStreaming)
                        }
                    }
                }
            case .answer:
                VStack(alignment: .leading, spacing: 4) {
                    AgentBubble(reactions: line.reactions) {
                        MarkdownView(text: SharedCitations.linking(line.text, usernames: model.sharedOwnerUsernames), isSelectable: false)
                    }
                    .onLongPressGesture(minimumDuration: 0.35) {
                        MessageActionsPresenter.present(line: line, model: model, app: app)
                    }
                    .linkPreviewBelow(
                        conversationId: model.conversationId, text: line.text, isMarkdown: true, alignment: .leading,
                        isReady: !line.isStreaming)
                    if isShowingUsage, let usage = line.usage {
                        Text(UsageWords.turn(usage))
                            .font(.caption2)
                            .foregroundStyle(.tertiary)
                            .padding(.leading, 8)
                    }
                }
            case .tool:
                VStack(alignment: .leading, spacing: 6) {
                    if isShowingToolCalls {
                        ToolLine(line: line)
                    }
                    ToolFiles(line: line)
                }
            case .checkIn:
                CheckInLine(line: line)
            case .note:
                if line.detail == "skill_share_call_waiting" {
                    // A call of a skill the person shared that waits for
                    // their word: the card reads the call for how it stands.
                    SkillShareCallWaitingCard(connection: model.connection, noteDetail: line.text)
                } else {
                    NoteLine(line: line)
                }
            case .approval, .question:
                CardSurface {
                    CardView(line: line, model: model)
                }
            case .codingQuestion:
                CardSurface(paddingPoints: line.isDone ? 12 : 16) {
                    CodingQuestionCard(line: line, model: model)
                }
            }
        }
    }

    static func dayText(_ date: Date) -> String {
        if Calendar.current.isDateInToday(date) { return String(localized: "Today") }
        if Calendar.current.isDateInYesterday(date) { return String(localized: "Yesterday") }
        return date.formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day())
    }
}

/// MessageActionsPresenter opens a message's actions over the whole screen,
/// as Messages does on a long press: everything else dims and blurs, the
/// message stays readable, and what can be done with it sits under it. It is
/// shown from the top of the window so it covers the bars and the composer.
@MainActor
enum MessageActionsPresenter {
    /// The app model is passed on: a view hosted from UIKit does not carry
    /// the screen's environment, and a message's picture reads it.
    static func present(line: TranscriptLine, model: ConversationModel, app: AppModel) {
        guard let top = TopViewController.find() else { return }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        weak var shown: UIViewController?
        let controller = UIHostingController(
            rootView: MessageActionsView(line: line, model: model) { then in
                shown?.dismiss(animated: true) { then?() }
            }
            .environment(app)
            // A link in the message opens in the app's browser, as anywhere
            // else: this view is hosted from UIKit and has not the screen's
            // environment.
            .environment(\.openURL, OpenURLAction { address in app.followLink(address) }))
        controller.modalPresentationStyle = .overFullScreen
        controller.modalTransitionStyle = .crossDissolve
        controller.view.backgroundColor = .clear
        shown = controller
        top.present(controller, animated: true)
    }
}

/// MessageActionsView is a message held: the message itself, on its own
/// side, its whole text scrolling when it is long, and its actions below as
/// full rows.
struct MessageActionsView: View {
    let line: TranscriptLine
    let model: ConversationModel
    /// Closes the view, then does what was chosen, if anything.
    let onClose: (((() -> Void)?) -> Void)
    @State private var isShown = false
    /// Whether the emoji keyboard is open to choose a reaction that is not in
    /// the bar. The bar gives way to a line saying so, and the actions below
    /// leave the keyboard room.
    @State private var isChoosingEmoji = false

    /// Whose side it is on: the person's own words are on the right. In a
    /// chat that is the person's own, and not another person's.
    private var isPerson: Bool { line.author.map(\.isOwnWords) ?? (line.kind == .person) }

    var body: some View {
        ZStack {
            Rectangle()
                .fill(.ultraThinMaterial)
                .ignoresSafeArea()
                .onTapGesture { onClose(nil) }
                .accessibilityLabel("Close")
                .accessibilityAddTraits(.isButton)
            VStack(alignment: isPerson ? .trailing : .leading, spacing: 12) {
                // Each side reacts to what the other said: the person to the
                // agent's answers, not to their own messages. In a chat, to
                // anybody's.
                if line.messageId != nil, line.kind == .answer || line.author != nil {
                    if isChoosingEmoji {
                        emojiChooser
                    } else {
                        reactionBar
                    }
                }
                ScrollView {
                    bubble
                        .frame(maxWidth: .infinity, alignment: isPerson ? .trailing : .leading)
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(maxHeight: 420)
                .fixedSize(horizontal: false, vertical: true)
                if !isChoosingEmoji {
                    actions
                }
            }
            // In the chat's column on a wide screen, so the message stays
            // near where it was rather than at the window's edge.
            .readableWidth()
            .padding(.horizontal)
            .scaleEffect(isShown ? 1 : 0.94, anchor: isPerson ? .trailing : .leading)
            .opacity(isShown ? 1 : 0)
        }
        .onAppear {
            withAnimation(.spring(duration: 0.3, bounce: 0.2)) { isShown = true }
        }
        .accessibilityAction(.escape) { onClose(nil) }
    }

    /// The quick reactions, then a button for any other emoji. The person's
    /// current one is marked, and shown at the end when it is not one of the
    /// quick ones; choosing it again takes it away. Each emoji keeps a full
    /// 44 point target, so on a phone too narrow for all of them the bar
    /// scrolls sideways instead of squeezing them.
    private var reactionBar: some View {
        ViewThatFits(in: .horizontal) {
            reactionButtons
            ScrollView(.horizontal) {
                reactionButtons
            }
            .scrollIndicators(.hidden)
        }
        .glassEffect(.regular, in: .capsule)
    }

    private var reactionButtons: some View {
        let current = line.reaction(of: "person", userId: model.ownUserId)
        var choices = ConversationModel.quickReactions
        if let current, !choices.contains(current) { choices.append(current) }
        return HStack(spacing: 2) {
            ForEach(choices, id: \.self) { emoji in
                Button {
                    onClose { Task { await model.react(to: line, with: emoji) } }
                } label: {
                    Text(verbatim: emoji)
                        .font(.title2)
                        .frame(width: 44, height: 44)
                        .background(current == emoji ? Color.accentColor.opacity(0.3) : .clear, in: .circle)
                }
                .buttonStyle(.plain)
                .accessibilityLabel(current == emoji ? Text("Take away \(emoji)") : Text("React \(emoji)"))
            }
            Button {
                isChoosingEmoji = true
            } label: {
                Image(systemName: "plus")
                    .font(.body.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: 32, height: 32)
                    .background(Color(.tertiarySystemFill), in: .circle)
                    .frame(width: 44, height: 44)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("More emoji")
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 4)
    }

    /// What the bar becomes while the emoji keyboard is open: a line saying
    /// to choose, and a way back. The field that takes the keyboard's emoji
    /// is behind it, one point across and drawn with nothing.
    private var emojiChooser: some View {
        HStack(spacing: 8) {
            Image(systemName: "face.smiling")
                .foregroundStyle(.secondary)
            Text("Choose any emoji")
                .font(.callout)
            Button {
                isChoosingEmoji = false
            } label: {
                Image(systemName: "xmark.circle.fill")
                    .symbolRenderingMode(.hierarchical)
                    .font(.title3)
                    .foregroundStyle(.secondary)
                    .frame(width: 44, height: 44)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Cancel")
        }
        .padding(.leading, 14)
        .padding(.trailing, 2)
        .glassEffect(.regular, in: .capsule)
        .background {
            EmojiKeyboardField { emoji in
                onClose { Task { await model.react(to: line, with: emoji) } }
            }
            .frame(width: 1, height: 1)
            .allowsHitTesting(false)
            .accessibilityHidden(true)
        }
    }

    /// What the held message says: for a voice message its words, or what it
    /// is while it has none.
    private var shownText: String {
        guard line.isVoiceMessage else { return line.text }
        return line.transcriptText.isEmpty ? String(localized: "Voice message") : line.transcriptText
    }

    /// Whether there are words to copy, select or share: a voice message has
    /// them only once they are made.
    private var hasWords: Bool { !line.isVoiceMessage || !line.transcriptText.isEmpty }

    @ViewBuilder
    private var bubble: some View {
        if isPerson {
            Text(shownText)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(Color.accentColor.opacity(0.2), in: .rect(cornerRadius: 20, style: .continuous))
        } else if line.kind == .person {
            // Another person's words in a chat are shown as typed.
            Text(shownText)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 20, style: .continuous))
        } else {
            MarkdownView(text: line.text)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 20, style: .continuous))
        }
    }

    private var actions: some View {
        VStack(spacing: 0) {
            if line.messageId != nil {
                actionRow("Reply", systemImage: "arrowshape.turn.up.left") {
                    onClose { model.reply(to: line) }
                }
                if hasWords || model.canDelete(line) { Divider() }
            }
            if model.canEdit(line) {
                actionRow("Edit", systemImage: "pencil") {
                    onClose { model.editingLine = line }
                }
                Divider()
            }
            if hasWords {
                actionRow("Copy", systemImage: "doc.on.doc") {
                    UIPasteboard.general.string = line.readableText
                    onClose(nil)
                }
                Divider()
                if model.reader.isReading(line) {
                    actionRow("Stop reading", systemImage: "stop.circle") {
                        model.reader.stop()
                        onClose(nil)
                    }
                } else {
                    actionRow("Read aloud", systemImage: "speaker.wave.2") {
                        onClose { model.readAloud(line) }
                    }
                }
                Divider()
                actionRow("Select", systemImage: "selection.pin.in.out") {
                    let text = line.readableText
                    onClose { model.selectingText = text }
                }
                Divider()
                ShareLink(item: line.readableText) {
                    actionLabel("Share", systemImage: "square.and.arrow.up")
                }
                .buttonStyle(.plain)
            }
            if model.canDelete(line) {
                if hasWords { Divider() }
                Button {
                    onClose { model.deletingLine = line }
                } label: {
                    HStack(spacing: 14) {
                        Image(systemName: "trash")
                            .frame(width: 24)
                        Text("Delete")
                        Spacer()
                    }
                    .font(.body)
                    .foregroundStyle(.red)
                    .padding(.horizontal, 18)
                    .frame(minHeight: 50)
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
            }
        }
        .frame(width: 250)
        .glassEffect(.regular, in: .rect(cornerRadius: 22, style: .continuous))
    }

    private func actionRow(_ title: LocalizedStringKey, systemImage: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            actionLabel(title, systemImage: systemImage)
        }
        .buttonStyle(.plain)
    }

    private func actionLabel(_ title: LocalizedStringKey, systemImage: String) -> some View {
        HStack(spacing: 14) {
            Image(systemName: systemImage)
                .frame(width: 24)
            Text(title)
            Spacer()
        }
        .font(.body)
        .foregroundStyle(Color(.label))
        .padding(.horizontal, 18)
        .frame(minHeight: 50)
        .contentShape(.rect)
    }
}

/// SelectingText is a message opened to select from.
struct SelectingText: Identifiable {
    let text: String
    var id: String { text }
}

/// SelectTextSheet shows a message's words to select part of them, which a
/// bubble's long press cannot: it opens the menu.
struct SelectTextSheet: View {
    let text: String
    var title: LocalizedStringKey = "Select text"
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            SelectableText(text: text)
                .navigationTitle(title)
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .confirmationAction) {
                        Button("Done") { dismiss() }
                    }
                }
        }
        .presentationDetents([.medium, .large])
    }
}

/// SelectableText is text to select but not change. SwiftUI's text
/// selection takes a whole Text at once, so a UITextView does it.
struct SelectableText: UIViewRepresentable {
    let text: String

    func makeUIView(context: Context) -> UITextView {
        let view = UITextView()
        view.isEditable = false
        view.isSelectable = true
        view.font = .preferredFont(forTextStyle: .body)
        view.adjustsFontForContentSizeCategory = true
        view.textColor = .label
        view.backgroundColor = .clear
        view.textContainerInset = UIEdgeInsets(top: 16, left: 16, bottom: 16, right: 16)
        return view
    }

    func updateUIView(_ view: UITextView, context: Context) {
        if view.text != text { view.text = text }
    }
}

/// EmojiTextField is a text field that opens on the emoji keyboard, which the
/// system has no call to open, by answering which input mode it takes. A
/// person with no emoji keyboard gets the ordinary one, and anything typed on
/// it that is not an emoji is ignored. It takes the keyboard as soon as it is
/// on screen.
final class EmojiTextField: UITextField {
    override var textInputMode: UITextInputMode? {
        UITextInputMode.activeInputModes.first { $0.primaryLanguage == "emoji" } ?? super.textInputMode
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil { becomeFirstResponder() }
    }
}

/// EmojiKeyboardField is the emoji keyboard for choosing one emoji: an
/// invisible field takes it, and the first emoji typed is handed to
/// `onEmoji`, once. SwiftUI has no way to open that keyboard, so a UIKit
/// text field does it.
struct EmojiKeyboardField: UIViewRepresentable {
    let onEmoji: (String) -> Void

    func makeUIView(context: Context) -> EmojiTextField {
        let field = EmojiTextField()
        field.delegate = context.coordinator
        field.addTarget(context.coordinator, action: #selector(Coordinator.textChanged(_:)), for: .editingChanged)
        field.autocorrectionType = .no
        field.spellCheckingType = .no
        field.autocapitalizationType = .none
        field.textColor = .clear
        field.tintColor = .clear
        field.backgroundColor = .clear
        field.inputAssistantItem.leadingBarButtonGroups = []
        field.inputAssistantItem.trailingBarButtonGroups = []
        return field
    }

    func updateUIView(_ field: EmojiTextField, context: Context) {
        context.coordinator.onEmoji = onEmoji
    }

    func makeCoordinator() -> Coordinator {
        Coordinator(onEmoji: onEmoji)
    }

    @MainActor
    final class Coordinator: NSObject, UITextFieldDelegate {
        var onEmoji: (String) -> Void
        private var hasChosen = false

        init(onEmoji: @escaping (String) -> Void) {
            self.onEmoji = onEmoji
        }

        @objc func textChanged(_ field: UITextField) {
            guard !hasChosen, let emoji = EmojiReaction.firstEmoji(in: field.text ?? "") else { return }
            hasChosen = true
            field.text = ""
            onEmoji(emoji)
        }
    }
}

/// UsageWords say what a turn cost: tokens in and out, and the money.
@MainActor
enum UsageWords {
    /// The currency the agent's budget is kept in, as the head last read it.
    static var currency = "USD"

    static func count(_ count: Int) -> String {
        count.formatted(.number.notation(.compactName))
    }

    static func money(_ cost: Double) -> String {
        cost.formatted(.currency(code: currency).precision(.fractionLength(cost < 0.01 ? 4 : 2)))
    }

    static func turn(_ usage: AgentUsage) -> String {
        String(localized: "\(count(usage.promptTokens)) in, \(count(usage.completionTokens)) out · \(money(usage.cost))")
    }
}

/// DeletedMessageBubble is what stands where a message of a chat was taken
/// back, whether a person or an agent said it.
struct DeletedMessageBubble: View {
    var body: some View {
        Text("Message deleted")
            .italic()
            .foregroundStyle(.secondary)
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .overlay {
                RoundedRectangle(cornerRadius: 20, style: .continuous).strokeBorder(Color(.separator), lineWidth: 1)
            }
    }
}

/// PersonBubble is what the person said: on the right, in the accent color,
/// with what it replies to above it.
struct PersonBubble: View {
    @Environment(AppModel.self) private var app
    let line: TranscriptLine
    /// The words a message of a chat mentions people by, marked in it.
    var mentions: [ChatMentionWord] = []
    /// Asks for the words of a voice message that has none, where that can
    /// be asked.
    var onTranscribe: (() async -> Void)? = nil
    /// Opens the whole of a message too long to show in the bubble.
    var onShowAll: () -> Void = {}

    /// The most of a message the bubble shows. One many screens tall, such
    /// as the instruction an activity conversation starts with, is not drawn
    /// whole: a text view that tall leaves the list blank or its first lines
    /// out of reach, so it opens in a sheet that scrolls any length.
    private static let shownLineCount = 30
    private static let shownCharacterCount = 3000

    /// The color of a link in the bubble: the accent on the gray of
    /// somebody else's, the words' own color on the person's, whose accent
    /// tint would make an accent link too faint to read.
    private var linkColor: Color { isOthers ? Color.accentColor : Color.primary }

    /// The bubble's words with their links followable; on the person's own
    /// side a link is underlined too, as it is in the words' own color.
    static func bubbleText(_ text: String, isOwn: Bool) -> AttributedString {
        var linked = LinkText.linked(plain: text)
        guard isOwn else { return linked }
        let linkRanges = linked.runs.filter { run in run.link != nil }.map(\.range)
        for linkRange in linkRanges {
            linked[linkRange][AttributeScopes.SwiftUIAttributes.UnderlineStyleAttribute.self] = Text.LineStyle.single
        }
        return linked
    }

    private var isTooLong: Bool {
        line.text.count > Self.shownCharacterCount || line.text.split(separator: "\n", omittingEmptySubsequences: false).count > Self.shownLineCount
    }

    /// Another person's words in a chat: on the left, in the gray the agent's
    /// are in, since the accent is the person's own.
    private var isOthers: Bool {
        guard let author = line.author else { return false }
        return !author.isOwnWords
    }

    var body: some View {
        HStack {
            if !isOthers { Spacer(minLength: 56) }
            VStack(alignment: isOthers ? .leading : .trailing, spacing: 4) {
                if line.isDeleted {
                    DeletedMessageBubble()
                } else {
                    content
                }
            }
            if isOthers { Spacer(minLength: 40) }
        }
    }

    @ViewBuilder
    private var content: some View {
        VStack(alignment: isOthers ? .leading : .trailing, spacing: 4) {
            if !line.quotedText.isEmpty {
                Text(PlainText.of(line.quotedText))
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .lineLimit(3)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .overlay(alignment: .leading) {
                        Capsule().fill(.tertiary).frame(width: 3)
                    }
            }
            ForEach(line.references, id: \.self) { reference in
                let label = Label(
                    reference.feedItemId != nil
                        ? String(localized: "Card: \(reference.label)")
                        : reference.label.isEmpty && reference.photoId != nil ? String(localized: "Photo") : reference.label,
                    systemImage: reference.recordingId != nil ? "waveform" : reference.photoId != nil ? "photo" : reference.merchantName != nil ? "creditcard" : reference.path != nil ? "brain" : reference.feedItemId != nil ? "newspaper" : "envelope"
                )
                .font(.footnote)
                .foregroundStyle(.secondary)
                // What the message asked about opens where the app keeps it.
                if AppModel.canOpen(reference) {
                    Button {
                        app.open(reference)
                    } label: {
                        // Taller than its words, so a finger finds it.
                        label.padding(.vertical, 4).contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                } else {
                    label
                }
            }
            if let recording = line.voiceAttachment, recording.isRemoved != true {
                VoiceMessageBubble(line: line, recording: recording, isOthers: isOthers, onTranscribe: onTranscribe)
            } else {
                ForEach(line.attachments, id: \.id) { attachment in
                    AttachmentView(attachment: attachment)
                }
            }
            if !line.text.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    if isTooLong {
                        Text(String(line.text.prefix(Self.shownCharacterCount)))
                            .lineLimit(Self.shownLineCount)
                        Button("Show all", action: onShowAll)
                            .buttonStyle(.bordered)
                            .buttonBorderShape(.capsule)
                    } else {
                        Text(MentionMarks.marked(Self.bubbleText(line.text, isOwn: !isOthers), with: mentions))
                            .tint(linkColor)
                    }
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                // The person's side in the accent's tint, the agent's in
                // gray, so whose each bubble is shows at a glance.
                .background(
                    isOthers ? AnyShapeStyle(Color(.secondarySystemBackground)) : AnyShapeStyle(Color.accentColor.opacity(0.2)),
                    in: .rect(cornerRadius: 20, style: .continuous)
                )
                .modifier(BubbleReactions(reactions: line.reactions, isOthers: isOthers))
            }
            if line.editedAt != nil {
                Text("Edited")
                    .font(.caption2)
                    .foregroundStyle(.tertiary)
                    .padding(.horizontal, 6)
            }
        }
        // A message of a chat on its way is quieter until the chat has it.
        .opacity(line.author != nil && line.isBeingSent ? 0.6 : 1)
    }
}

/// AgentBubble is something from the agent, in a bubble on the left as a
/// person's reply sits in Messages: the conversation reads as talking to
/// someone, with a bubble on each side.
struct AgentBubble<Content: View>: View {
    /// The reactions on it, drawn at its lower corner.
    var reactions: [AgentMessageReaction] = []
    @ViewBuilder let content: Content

    init(reactions: [AgentMessageReaction] = [], @ViewBuilder content: () -> Content) {
        self.reactions = reactions
        self.content = content()
    }

    var body: some View {
        HStack {
            content
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 20, style: .continuous))
                .modifier(BubbleReactions(reactions: reactions, isOthers: true))
            Spacer(minLength: 40)
        }
    }
}

struct BubbleReactions: ViewModifier {
    let reactions: [AgentMessageReaction]
    let isOthers: Bool
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    func body(content: Content) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            // The emoji grow with the text and can cover the last line.
            VStack(alignment: isOthers ? .trailing : .leading, spacing: 2) {
                content
                ReactionBadges(reactions: reactions)
            }
        } else {
            content
                .overlay(alignment: isOthers ? .bottomTrailing : .bottomLeading) {
                    ReactionBadges(reactions: reactions)
                        .offset(x: isOthers ? 10 : -10, y: 18)
                }
                .padding(.bottom, reactions.isEmpty ? 0 : 18)
        }
    }
}

/// ReactionBadges are the emoji on a message, the person's and the
/// agent's, in a small capsule at the bubble's corner as Messages draws a
/// tapback. One just put there pops in.
struct ReactionBadges: View {
    let reactions: [AgentMessageReaction]

    var body: some View {
        if !reactions.isEmpty {
            HStack(spacing: 2) {
                ForEach(reactions) { reaction in
                    ReactionBadge(reaction: reaction)
                        .id(reaction.emoji)
                }
            }
            .padding(.horizontal, 6)
            .padding(.vertical, 3)
            .background(.regularMaterial, in: .capsule)
            .overlay(Capsule().strokeBorder(Color(.separator).opacity(0.6), lineWidth: 0.5))
            .accessibilityElement(children: .combine)
        }
    }
}

/// ReactionBadge is one emoji. A reaction made a moment ago, by the person
/// here or by the agent through the feed, springs in; one read back with
/// the conversation is simply there, so scrolling does not set every badge
/// bouncing. The haptics are the model's, felt once per reaction rather
/// than once per badge drawn.
struct ReactionBadge: View {
    let reaction: AgentMessageReaction
    @State private var scale: CGFloat = 1
    @Environment(\.accessibilityReduceMotion) private var isReducingMotion

    var body: some View {
        Text(verbatim: reaction.emoji)
            .font(.body)
            .scaleEffect(scale)
            .accessibilityLabel(label)
            .onAppear {
                guard isFresh, !isReducingMotion else { return }
                scale = 0.1
                withAnimation(.spring(response: 0.4, dampingFraction: 0.45)) { scale = 1 }
            }
    }

    /// Who reacted, in words: by name where the server says whose it is, as in
    /// a chat, where several people can.
    private var label: Text {
        if reaction.reactorKind == "agent" { return Text("The agent reacted \(reaction.emoji)") }
        if let name = reaction.reactorName, !name.isEmpty { return Text("\(name) reacted \(reaction.emoji)") }
        return Text("You reacted \(reaction.emoji)")
    }

    /// Put there in the last few seconds: one this app has just made has no
    /// time from the server yet.
    private var isFresh: Bool {
        guard let reactedAt = ServerTime.date(reaction.reactedAt) else { return true }
        return Date().timeIntervalSince(reactedAt) < 10
    }
}

/// CardSurface is something that waits for the person, or a file: one quiet
/// surface with a hairline edge, the same for every card.
struct CardSurface<Content: View>: View {
    /// The room around what the card says: less for a card that is only a
    /// record of something already answered.
    var paddingPoints: CGFloat = 16
    @ViewBuilder let content: Content

    var body: some View {
        content
            .padding(paddingPoints)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 18, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 18, style: .continuous).strokeBorder(Color(.separator).opacity(0.5), lineWidth: 0.5)
            }
    }
}

/// TypingBubble says the agent is working on an answer: three dots rising in
/// turn inside a bubble, as a person typing shows in Messages, so the wait
/// reads as someone answering. The answer takes its place, in a bubble of
/// the same look, once its first words arrive.
struct TypingBubble: View {
    /// What a screen reader says in place of the dots.
    var label = Text("Thinking…")
    @Environment(\.accessibilityReduceMotion) private var isReducingMotion

    var body: some View {
        HStack {
            TimelineView(.animation(paused: isReducingMotion)) { timeline in
                let seconds = timeline.date.timeIntervalSinceReferenceDate
                HStack(spacing: 5) {
                    ForEach(0..<3, id: \.self) { index in
                        // Each dot peaks a third of a beat after the one
                        // before it, and the beat is 1.2 seconds.
                        let phase = isReducingMotion ? 0 : max(0, sin((seconds / 1.2 - Double(index) / 6) * 2 * .pi))
                        Circle()
                            .fill(.secondary)
                            .frame(width: 8, height: 8)
                            .opacity(0.4 + 0.6 * phase)
                            .offset(y: -3 * phase)
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
            .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 20, style: .continuous))
            Spacer(minLength: 56)
        }
        .accessibilityElement()
        .accessibilityLabel(label)
    }
}

/// SuggestionsRow is the replies the last answer offers, each sent as it is
/// with a tap.
struct SuggestionsRow: View {
    let suggestions: [String]
    let onChoose: (String) -> Void

    var body: some View {
        ScrollView(.horizontal) {
            HStack {
                ForEach(suggestions, id: \.self) { suggestion in
                    Button(suggestion) { onChoose(suggestion) }
                        .buttonStyle(.bordered)
                        .buttonBorderShape(.capsule)
                        .font(.subheadline)
                }
            }
        }
        .scrollIndicators(.hidden)
    }
}

/// EmptyConversation is what a conversation with nothing in it offers: what
/// to ask, and a few of the agent's ideas.
struct EmptyConversation: View {
    let model: ConversationModel

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Ask about your mail, or ask for something to be done.")
                .font(.subheadline)
                .foregroundStyle(.secondary)
            if !model.ideas.isEmpty, model.draft.isEmpty {
                Text("Or start with one of these")
                    .font(.footnote)
                    .foregroundStyle(.tertiary)
                    .padding(.top, 6)
                ForEach(model.ideas) { idea in
                    Button {
                        Task { await model.start(idea) }
                    } label: {
                        HStack(alignment: .top, spacing: 12) {
                            Text(idea.emoji ?? "💡")
                                .font(.title3)
                                .accessibilityHidden(true)
                            VStack(alignment: .leading, spacing: 4) {
                                Text(idea.headline)
                                    .font(.subheadline.weight(.semibold))
                                    .foregroundStyle(.primary)
                                if let body = idea.body, !body.isEmpty {
                                    Text(body)
                                        .font(.footnote)
                                        .foregroundStyle(.secondary)
                                        .lineLimit(3)
                                }
                            }
                            .multilineTextAlignment(.leading)
                            Spacer(minLength: 0)
                        }
                        .padding(14)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 18, style: .continuous))
                        .contentShape(.rect(cornerRadius: 18))
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.top, 40)
    }
}

/// TodoPanel is the agent's own list of steps for this conversation, while
/// it works through them: a card behind the composer, as wide as the cards
/// above it, its foot under the composer's top.
struct TodoPanel: View {
    let todos: [AgentTodo]
    /// The most the card shows before it scrolls, growing with the text size
    /// so a few wrapped steps are not squeezed into a strip.
    @ScaledMetric(relativeTo: .footnote) private var shownHeightPoints: CGFloat = 120

    /// How far the card reaches under the composer.
    static let tuckedUnder: CGFloat = 20

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 6) {
                ForEach(todos) { todo in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Image(systemName: todo.isDone ? "checkmark.circle.fill" : "circle")
                            .foregroundStyle(todo.isDone ? Color.accentColor : Color.secondary)
                            .accessibilityLabel(todo.isDone ? Text("Done") : Text("Still to do"))
                        // A step is shown whole, wrapping onto more lines, as a
                        // step cut short cannot be read at a large text size.
                        Text(todo.text)
                            .strikethrough(todo.isDone)
                            .foregroundStyle(todo.isDone ? .secondary : .primary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .font(.footnote)
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 12)
            .padding(.bottom, 12 + Self.tuckedUnder)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .frame(maxHeight: shownHeightPoints + Self.tuckedUnder)
        .fixedSize(horizontal: false, vertical: true)
        .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 18, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 18, style: .continuous).strokeBorder(Color(.separator).opacity(0.4), lineWidth: 0.5)
        }
        .padding(.horizontal)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("The agent's steps")
    }
}

/// ReplyBar is the message being replied to, above the composer.
struct ReplyBar: View {
    let reply: AgentReference
    /// Who wrote it, in a chat: a person or somebody's agent, not the
    /// person's own agent. Nil in a conversation with the agent.
    var authorName: String? = nil
    let onCancel: () -> Void
    @Environment(AppModel.self) private var app

    var body: some View {
        ReferenceStrip(systemImage: "arrowshape.turn.up.left", title: title, detail: PlainText.of(reply.quotedText ?? ""), onCancel: onCancel)
    }

    private var title: String {
        if reply.quotedRole == "user" { return String(localized: "Replying to your own message") }
        return String(localized: "Replying to \(authorName ?? app.agentTitle)")
    }
}

/// ReferenceBar is a mail the next message asks about.
struct ReferenceBar: View {
    let subject: String
    let from: String
    let onCancel: () -> Void

    var body: some View {
        ReferenceStrip(
            systemImage: "envelope", title: subject.isEmpty ? String(localized: "(no subject)") : subject, detail: from, onCancel: onCancel)
    }
}

/// ReferenceStrip is what the next message refers to, above the composer:
/// a small symbol, a line and a line under it, and a quiet way to drop it.
struct ReferenceStrip: View {
    let systemImage: String
    let title: String
    let detail: String
    let onCancel: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: systemImage)
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .frame(width: 20)
            VStack(alignment: .leading, spacing: 1) {
                Text(title)
                    .font(.subheadline.weight(.medium))
                    .lineLimit(1)
                if !detail.isEmpty {
                    Text(detail)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            Spacer(minLength: 4)
            Button(action: onCancel) {
                Image(systemName: "xmark")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .frame(width: 26, height: 26)
                    .background(Color(.tertiarySystemFill), in: .circle)
                    .frame(width: 44, height: 44)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Cancel")
        }
        .padding(.leading, 14)
        .padding(.trailing, 2)
        .padding(.vertical, 2)
        .glassEffect(in: .rect(cornerRadius: 20, style: .continuous))
        .padding(.horizontal)
    }
}

/// MarkdownView draws an answer's Markdown: its blocks, each with its
/// inline styles. Headings are no larger than a headline.
struct MarkdownView: View {
    let text: String
    /// Whether its words can be selected by pressing on them. In a chat
    /// bubble they cannot: a long press there opens the message's reactions
    /// and actions, and its Select action selects.
    var isSelectable = true
    /// The words a message of a chat mentions people by, marked in it.
    var mentions: [ChatMentionWord] = []

    /// The inline text of a block, with the message's mentions marked.
    private func marked(_ text: String) -> AttributedString {
        MentionMarks.marked(Self.inline(text), with: mentions)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(Array(MarkdownBlock.parse(text).enumerated()), id: \.offset) { _, block in
                switch block {
                case .paragraph(let text):
                    Text(marked(text))
                        .fixedSize(horizontal: false, vertical: true)
                        .selectable(isSelectable)
                case .heading(let text):
                    Text(marked(text)).font(.headline)
                case .quote(let text):
                    HStack(spacing: 8) {
                        Capsule().fill(.tertiary).frame(width: 3)
                        Text(marked(text)).foregroundStyle(.secondary)
                    }
                    .fixedSize(horizontal: false, vertical: true)
                case .list(let items):
                    VStack(alignment: .leading, spacing: 4) {
                        ForEach(Array(items.enumerated()), id: \.offset) { _, item in
                            HStack(alignment: .firstTextBaseline, spacing: 6) {
                                Text(item.marker).monospacedDigit().foregroundStyle(.secondary)
                                Text(marked(item.text))
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                case .code(let text):
                    CodeBlock(text: text)
                case .table(let header, let rows):
                    ScrollView(.horizontal) {
                        Grid(alignment: .leading, horizontalSpacing: 14, verticalSpacing: 6) {
                            GridRow {
                                ForEach(Array(header.enumerated()), id: \.offset) { _, cell in
                                    Text(marked(cell)).font(.subheadline.bold())
                                }
                            }
                            Divider()
                            ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
                                GridRow {
                                    ForEach(Array(row.enumerated()), id: \.offset) { _, cell in
                                        Text(marked(cell)).font(.subheadline)
                                    }
                                }
                            }
                        }
                    }
                case .rule:
                    Divider()
                case .image(let alt, let address, let link):
                    AnswerPicture(alt: alt, address: address, link: link)
                }
            }
        }
    }

    /// The inline styles of the text as the platform reads them, with its links
    /// made followable: a bare address shown short, every address opened
    /// without its tracking, code left as it is.
    static func inline(_ text: String) -> AttributedString {
        let styled =
            (try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace)))
            ?? AttributedString(text)
        return LinkText.linked(styled) { covered in
            covered.runs.contains(where: { run in run.inlinePresentationIntent?.contains(.code) ?? false })
        }
    }
}

/// CodeBlock is code or a tool's JSON: monospaced, scrolling when long, and
/// copied with a tap.
struct CodeBlock: View {
    let text: String
    var maxHeight: CGFloat = 400
    @State private var isCopied = false

    var body: some View {
        ZStack(alignment: .topTrailing) {
            ScrollView([.horizontal, .vertical]) {
                Text(text)
                    .font(.caption.monospaced())
                    .textSelection(.enabled)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .frame(maxHeight: maxHeight)
            .fixedSize(horizontal: false, vertical: true)
            Button {
                UIPasteboard.general.string = text
                isCopied = true
                Task {
                    try? await Task.sleep(for: .milliseconds(900))
                    isCopied = false
                }
            } label: {
                Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                    .font(.caption)
                    .contentTransition(.symbolEffect(.replace))
                    .frame(minWidth: 32, minHeight: 32)
            }
            .sensoryFeedback(.success, trigger: isCopied) { _, isNow in isNow }
            .accessibilityLabel(isCopied ? Text("Copied") : Text("Copy"))
        }
        .background(Color(.tertiarySystemFill), in: .rect(cornerRadius: 10, style: .continuous))
    }

    /// A tool's arguments or result made readable: the untrusted-data fence
    /// a result is wrapped in taken off, and JSON indented.
    static func tidy(_ text: String) -> String {
        var trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("<untrusted-data>"), trimmed.hasSuffix("</untrusted-data>") {
            trimmed = String(trimmed.dropFirst("<untrusted-data>".count).dropLast("</untrusted-data>".count))
                .trimmingCharacters(in: .whitespacesAndNewlines)
        }
        if let data = trimmed.data(using: .utf8), let object = try? JSONSerialization.jsonObject(with: data, options: [.fragmentsAllowed]),
            !(object is String),
            let pretty = try? JSONSerialization.data(withJSONObject: object, options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes])
        {
            return String(decoding: pretty, as: UTF8.self)
        }
        return trimmed
    }
}

/// ToolLine is a tool the agent called: its name and how it ended on one
/// line, what it was given and what came back on a tap.
struct ToolLine: View {
    let line: TranscriptLine
    @State private var isExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button {
                withAnimation { isExpanded.toggle() }
            } label: {
                HStack(spacing: 6) {
                    if line.isDone {
                        Image(systemName: "checkmark.circle")
                    } else {
                        ProgressView().controlSize(.mini)
                    }
                    // Two lines: the agent's words for a call are a sentence,
                    // where a tool's name was a word or two, and one line
                    // held only a few of them at the larger text sizes.
                    Text(line.resolution.isEmpty ? ToolWords.line(line) : "\(ToolWords.line(line)) · \(line.resolution)")
                        .lineLimit(2)
                    Image(systemName: "chevron.right")
                        .rotationEffect(.degrees(isExpanded ? 90 : 0))
                }
                .font(.caption)
                .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
            if isExpanded {
                if !line.arguments.isEmpty {
                    CodeBlock(text: CodeBlock.tidy(line.arguments), maxHeight: 240)
                }
                CodeBlock(text: line.text.isEmpty ? String(localized: "Nothing came back yet.") : CodeBlock.tidy(line.text), maxHeight: 240)
            }
        }
        .padding(.leading, 4)
    }
}

enum ToolWords {
    /// A tool's name as words: "mail_draft" is "Mail draft", and a skill's
    /// or a server's tool is named by its own last part.
    static func name(_ tool: String) -> String {
        let last = tool.components(separatedBy: "__").last ?? tool
        let words = last.replacingOccurrences(of: "_", with: " ").replacingOccurrences(of: "-", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }

    /// What a tool line says: the agent's own words for what the call
    /// does, or the tool's name where it gave none.
    static func line(_ line: TranscriptLine) -> String {
        let intention = line.intention.trimmingCharacters(in: .whitespacesAndNewlines)
        return intention.isEmpty ? name(line.detail) : intention
    }
}

/// CheckInLine is a turn the agent took on its own, shown as where it came
/// from; a tap shows what started it.
struct CheckInLine: View {
    let line: TranscriptLine
    @State private var isExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button {
                withAnimation { isExpanded.toggle() }
            } label: {
                Label(Self.label(of: line.detail), systemImage: Self.symbol(of: line.detail))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
            if isExpanded {
                CodeBlock(text: line.text, maxHeight: 240)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.top, 4)
    }

    static func label(of marker: String) -> String {
        switch CheckInOrigin(rawValue: marker) {
        case .goal: String(localized: "Goal check-in")
        case .goalNeedsYou: String(localized: "A goal needs you")
        case .goalDone: String(localized: "A goal is done")
        case .background: String(localized: "Background command ended")
        case .backgroundWork: String(localized: "Background work finished")
        case .schedule: String(localized: "Scheduled turn")
        case .speakFirst: String(localized: "Started by the agent")
        case .alert: String(localized: "Alert from your mail")
        case .fileSent: String(localized: "A file sent to you")
        case .herdrQuestion: String(localized: "A coding session asks you")
        case .herdrSession: String(localized: "A coding session finished")
        case .restartResume: String(localized: "Carrying on after a restart")
        case .approved: String(localized: "Approved after the turn ended")
        case .declined: String(localized: "Declined after the turn ended")
        case nil: marker
        }
    }

    static func symbol(of marker: String) -> String {
        switch CheckInOrigin(rawValue: marker) {
        case .goal, .goalNeedsYou, .goalDone: "target"
        case .background, .herdrSession: "terminal"
        case .herdrQuestion, .alert: "exclamationmark.triangle"
        case .backgroundWork: "list.bullet"
        case .schedule: "calendar"
        case .speakFirst: "sparkles"
        case .fileSent: "paperclip"
        case .restartResume: "arrow.clockwise"
        case .approved: "checkmark"
        case .declined: "xmark"
        case nil: "bell"
        }
    }
}

/// NoteLine is something that happened, in the dashboard's words; the note
/// the earlier chat was folded into opens on a tap.
struct NoteLine: View {
    let line: TranscriptLine
    @State private var isExpanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            if line.detail == "compacted", !line.text.isEmpty {
                Button {
                    withAnimation { isExpanded.toggle() }
                } label: {
                    Label(Self.words(of: line), systemImage: isExpanded ? "chevron.down" : "chevron.right")
                }
                .buttonStyle(.plain)
                if isExpanded {
                    AgentBubble { MarkdownView(text: line.text) }
                }
            } else {
                HStack(spacing: 6) {
                    if line.isPending { ProgressView().controlSize(.mini) }
                    Text(Self.words(of: line))
                }
            }
        }
        .font(.caption)
        .foregroundStyle(.secondary)
        .multilineTextAlignment(.leading)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    static func words(of line: TranscriptLine) -> String {
        let detail = line.text.trimmingCharacters(in: .whitespacesAndNewlines)
        switch line.detail {
        case "queued": return String(localized: "Waiting for the turn before it…")
        case "stopped": return detail.isEmpty ? String(localized: "Stopped.") : String(localized: "Stopped: \(detail)")
        case "failed": return detail.isEmpty ? String(localized: "The turn failed.") : String(localized: "The turn failed: \(detail)")
        case "call_unreadable": return String(localized: "A tool call could not be read, so it was asked for again.")
        case "repeated_failure": return String(localized: "Stopped: the same call failed three times.")
        case "round_limit": return String(localized: "Stopped after the most rounds a turn may take.")
        case "compacting": return String(localized: "Folding the earlier chat into a note…")
        case "compacted": return String(localized: "The earlier chat was folded into a note.")
        case "depth": return detail.isEmpty ? String(localized: "Looking into this carefully.") : String(localized: "Looking into this carefully: \(detail)")
        case "goal_set": return String(localized: "Goal set: \(detail)")
        case "goal_set_again": return String(localized: "Goal set again: \(detail)")
        case "goal_changed": return String(localized: "Goal changed: \(detail)")
        case "goal_cleared": return String(localized: "Goal cleared: \(detail)")
        case "goal_met": return String(localized: "Goal met: \(detail)")
        case "goal_stalled": return String(localized: "Goal stalled: \(detail) turns since you last wrote and it is not met. Write to keep going, or clear or change it.")
        // What a person is told when they addressed an agent in a chat and no
        // turn of it started. The detail is the agent's and its owner's names
        // as JSON; one written before the owner was named is the agent's name.
        case "chat_agent_owner_only":
            if let data = detail.data(using: .utf8), let note = try? JSONDecoder().decode(ChatAgentNote.self, from: data), !note.ownerName.isEmpty {
                let agentName = note.agentName.trimmingCharacters(in: .whitespacesAndNewlines)
                return agentName.isEmpty || agentName == AgentSpeaker.defaultName
                    ? String(localized: "Only \(note.ownerName) can ask \(note.ownerName)'s agent in this chat.")
                    : String(localized: "Only \(note.ownerName) can ask \(agentName), \(note.ownerName)'s agent, in this chat.")
            }
            return detail.isEmpty
                ? String(localized: "Only its owner can ask that agent in this chat.") : String(localized: "Only \(detail)'s owner can ask it in this chat.")
        case "chat_agent_off":
            return detail.isEmpty ? String(localized: "That agent is switched off.") : String(localized: "\(detail) is switched off.")
        case "chat_agent_absent":
            return detail.isEmpty
                ? String(localized: "That agent's owner is not in this chat.") : String(localized: "\(detail)'s owner is not in this chat.")
        case "circle_invited":
            // Two names travel as JSON, since one plain detail cannot hold
            // both; a detail that is not JSON is shown as the server wrote it.
            guard let data = detail.data(using: .utf8),
                let invitation = try? JSONDecoder().decode(CircleInvitationNote.self, from: data), !invitation.circleName.isEmpty
            else { return detail }
            return String(localized: "\(invitation.invitedByName) invited you to \(invitation.circleName). Answer it under Circles in Settings.")
        // The name of the account an operator put in and the circle's travel
        // as JSON for the same reason.
        case "circle_member_added":
            guard let data = detail.data(using: .utf8),
                let note = try? JSONDecoder().decode(CircleMemberAddedNote.self, from: data), !note.circleName.isEmpty
            else { return detail }
            return String(localized: "An operator of this server put \(note.addedName) in \(note.circleName), which you administer.")
        // Who said it and what they are to the person travel as JSON, so the
        // word is made here in the app's language; a detail that is not JSON
        // is shown as the server wrote it.
        case "relationship_set":
            guard let data = detail.data(using: .utf8),
                let note = try? JSONDecoder().decode(RelationshipNote.self, from: data), !note.personName.isEmpty
            else { return detail }
            let word = RelationshipWords.word(kindName: note.relationshipKind, genderName: note.termGender, englishWord: note.relationshipWord)
            return String(localized: "\(note.personName) set how you are related: \(note.personName) is your \(word).")
        case "relationship_removed":
            guard let data = detail.data(using: .utf8),
                let note = try? JSONDecoder().decode(RelationshipNote.self, from: data), !note.personName.isEmpty
            else { return detail }
            return String(localized: "\(note.personName) removed how you are related.")
        // Who shared what with the person, and who joined a circle the person's
        // shares reach, travel as JSON and are worded in SharingWords; a detail
        // that is not JSON is shown as the server wrote it.
        case "share_received": return SharingWords.shareReceivedNote(detail) ?? detail
        case "share_reached": return SharingWords.shareReachedNote(detail) ?? detail
        default: return detail
        }
    }
}

/// CircleInvitationNote is the detail of a circle_invited note: who invited
/// the person, and to which circle.
private struct CircleInvitationNote: Decodable {
    var invitedByName: String = ""
    var circleName: String = ""
}

/// CircleMemberAddedNote is the detail of a circle_member_added note: the
/// account an operator put in, and the circle.
private struct CircleMemberAddedNote: Decodable {
    var addedName: String = ""
    var circleName: String = ""
}

/// RelationshipNote is the detail of a relationship_set or relationship_removed
/// note: who said it, and what they are (or were) to the person who reads it.
private struct RelationshipNote: Decodable {
    var personName: String = ""
    var relationshipKind: String?
    var termGender: String?
    var relationshipWord: String?
}

/// ChatAgentNote is the detail of a chat_agent_owner_only note: the agent
/// that was addressed and whose it is.
private struct ChatAgentNote: Decodable {
    var agentName: String = ""
    var ownerName: String = ""
}

/// CardView is something waiting for the person: a tool call to approve, or
/// the agent's question.
struct CardView: View {
    let line: TranscriptLine
    let model: ConversationModel
    /// The answer picked, sent only with Send, as the dashboard's card asks:
    /// one stray tap sends nothing.
    @State private var chosen: String?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// The card's two buttons side by side, or one above the other once the
    /// text is too large for both words to fit on a line.
    private var buttonLayout: AnyLayout {
        dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(spacing: 10)) : AnyLayout(HStackLayout(spacing: 10))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if line.kind == .approval {
                CardHeader(
                    systemImage: line.risk == "destructive" ? "exclamationmark.triangle" : "hand.raised",
                    title: line.detail.isEmpty ? String(localized: "Approve?") : ToolWords.name(line.detail))
            } else {
                CardHeader(systemImage: "questionmark.bubble", title: String(localized: "Your agent asks"))
            }
            MarkdownView(text: line.text)
            if line.isDone {
                Label(resolutionText, systemImage: "checkmark.circle")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            } else if line.kind == .approval {
                buttonLayout {
                    Button(role: line.risk == "destructive" ? .destructive : nil) {
                        Task { await model.approve(line, isApproved: true) }
                    } label: {
                        Text("Do it").frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(line.risk == "destructive" ? .red : .accentColor)
                    Button {
                        Task { await model.approve(line, isApproved: false) }
                    } label: {
                        Text("Don’t").frame(maxWidth: .infinity).foregroundStyle(.primary)
                    }
                    .buttonStyle(.bordered)
                }
                .buttonBorderShape(.capsule)
                .controlSize(.large)
            } else {
                VStack(spacing: 0) {
                    ForEach(Array(line.choices.enumerated()), id: \.offset) { index, choice in
                        if index > 0 { Divider() }
                        ChoiceRow(title: choice, detail: "", isChosen: chosen == choice, isMultiple: false) {
                            chosen = chosen == choice ? nil : choice
                        }
                    }
                }
                buttonLayout {
                    if !line.choices.isEmpty {
                        Button {
                            guard let chosen else { return }
                            Task { await model.answer(line, with: chosen) }
                        } label: {
                            Text("Send").frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.borderedProminent)
                        .disabled(chosen == nil)
                    }
                    Button {
                        Task { await model.answer(line, with: ConversationModel.chatAboutIt) }
                    } label: {
                        Text("Chat about it").frame(maxWidth: line.choices.isEmpty ? nil : .infinity).foregroundStyle(.primary)
                    }
                    .buttonStyle(.bordered)
                }
                .buttonBorderShape(.capsule)
                .controlSize(.large)
                Text("Or type your answer below.")
                    .font(.footnote)
                    .foregroundStyle(.tertiary)
            }
        }
    }

    private var resolutionText: String {
        switch line.resolution {
        case "approved": String(localized: "Approved")
        case "declined": String(localized: "Declined")
        default: line.resolution
        }
    }
}

/// CodingQuestionCard is a question one of the person's coding sessions
/// asked, with its options as buttons: one press answers, or with several
/// allowed, the chosen ones are sent together.
struct CodingQuestionCard: View {
    let line: TranscriptLine
    let model: ConversationModel
    @State private var chosen: Set<Int> = []
    /// The whole question is kept until the person opens it: a tool's
    /// approval carries its command, its warnings and its countdown, which
    /// filled the screen, and the line that says what it asks is enough to
    /// answer most of them.
    @State private var isShowingDetails = false

    /// Which agent, which session and on which computer, as the dashboard's
    /// card names them: one person may have sessions of the same name on
    /// several machines.
    private func sessionTitle(_ question: CodingQuestion) -> String {
        [question.codingAgentName, question.sessionName, question.computer].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// An answered question is a record, so it takes two lines: the session,
    /// then what it asked with what was answered. A tap opens the rest.
    @ViewBuilder
    private func answered(_ question: CodingQuestion) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Button {
                withAnimation { isShowingDetails.toggle() }
            } label: {
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 6) {
                        Image(systemName: "terminal")
                        Text(verbatim: sessionTitle(question)).lineLimit(1).truncationMode(.middle)
                        Spacer(minLength: 4)
                        Image(systemName: isShowingDetails ? "chevron.up" : "chevron.down").imageScale(.small)
                    }
                    .font(.footnote.weight(.semibold))
                    HStack(spacing: 6) {
                        Image(systemName: "checkmark.circle")
                        Text(verbatim: question.headline).lineLimit(1)
                        Spacer(minLength: 4)
                        Text(line.resolution.isEmpty ? String(localized: "Answered") : line.resolution).lineLimit(1)
                    }
                    .font(.subheadline)
                }
                .foregroundStyle(.secondary)
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint(isShowingDetails ? Text("Hides the details") : Text("Shows the details"))
            if isShowingDetails {
                CodingQuestionDetails(text: question.shownText)
            }
        }
    }

    var body: some View {
        if let question = line.codingQuestion, line.isDone {
            answered(question)
        } else if let question = line.codingQuestion {
            VStack(alignment: .leading, spacing: 12) {
                // The session, with the details beside it rather than on a
                // row of their own.
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    CardHeader(systemImage: "terminal", title: sessionTitle(question))
                        .lineLimit(1)
                        .truncationMode(.middle)
                    Spacer(minLength: 4)
                    Button(isShowingDetails ? "Hide details" : "Details") {
                        withAnimation { isShowingDetails.toggle() }
                    }
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                }
                Text(verbatim: question.headline)
                    .lineLimit(3)
                if isShowingDetails {
                    CodingQuestionDetails(text: question.shownText)
                }
                VStack(spacing: 0) {
                    ForEach(Array(question.choices.enumerated()), id: \.element.optionNumber) { index, option in
                        if index > 0 { Divider() }
                        ChoiceRow(
                            title: option.optionLabel, detail: option.optionDescription, isChosen: chosen.contains(option.optionNumber),
                            isMultiple: question.isMultipleChoice
                        ) {
                            if question.isMultipleChoice {
                                if chosen.contains(option.optionNumber) {
                                    chosen.remove(option.optionNumber)
                                } else {
                                    chosen.insert(option.optionNumber)
                                }
                            } else {
                                Task { await model.answerCodingQuestion(line, options: [option], freeText: nil) }
                            }
                        }
                    }
                }
                if question.isMultipleChoice {
                    Button {
                        let options = question.choices.filter { chosen.contains($0.optionNumber) }
                        Task { await model.answerCodingQuestion(line, options: options, freeText: nil) }
                    } label: {
                        Text("Send").frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .buttonBorderShape(.capsule)
                    .controlSize(.large)
                    .disabled(chosen.isEmpty)
                }
                if question.options.contains(where: { $0.herdrOptionKind != "choice" }) {
                    Text("Or type your answer below.")
                        .font(.footnote)
                        .foregroundStyle(.tertiary)
                }
            }
        }
    }
}

/// CodingQuestionDetails is the whole of a coding session's question as the session wrote it: a command, a script, a
/// diff. Read as Markdown, a script's comments became headings and its quotes and line breaks were taken apart, so it
/// is shown as it is, in a fixed-width face, in a box that scrolls and whose text can be selected.
struct CodingQuestionDetails: View {
    let text: String

    var body: some View {
        ScrollView {
            Text(verbatim: text)
                .font(.footnote.monospaced())
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(10)
        }
        .frame(maxHeight: 280)
        .background(Color(.tertiarySystemFill), in: .rect(cornerRadius: 10, style: .continuous))
    }
}

/// CardHeader is what a card is, small and quiet above what it says.
struct CardHeader: View {
    let systemImage: String
    let title: String

    var body: some View {
        Label {
            Text(verbatim: title)
        } icon: {
            Image(systemName: systemImage)
        }
        .font(.footnote.weight(.semibold))
        .foregroundStyle(.secondary)
    }
}

/// ChoiceRow is one answer a card offers: a row with a radio or a check, as
/// a list row is, rather than a button of its own.
struct ChoiceRow: View {
    let title: String
    let detail: String
    let isChosen: Bool
    let isMultiple: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 12) {
                Image(systemName: isMultiple ? (isChosen ? "checkmark.square.fill" : "square") : (isChosen ? "largecircle.fill.circle" : "circle"))
                    .font(.title3)
                    .foregroundStyle(isChosen ? AnyShapeStyle(.tint) : AnyShapeStyle(.tertiary))
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).multilineTextAlignment(.leading)
                    if !detail.isEmpty {
                        Text(detail).font(.footnote).foregroundStyle(.secondary).multilineTextAlignment(.leading)
                    }
                }
                Spacer(minLength: 0)
            }
            .padding(.vertical, 10)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(isChosen ? .isSelected : [])
    }
}

/// EarlierMessagesRow is the first row of a transcript. It always says what is
/// above: that pulling down reads earlier messages, that letting go will, that
/// they are being read, that they could not be, or that there are none.
struct EarlierMessagesRow: View {
    enum Situation {
        case pulling
        case armed
        case loading
        case failed(String)
        case atStart
    }

    let situation: Situation
    /// How far the list is pulled down, in points, for the arrow's opacity.
    let pullDistancePoints: Int
    /// Reads the page, for VoiceOver where a pull cannot be made.
    let onLoad: () -> Void

    private var arrowOpacity: Double {
        0.6 + 0.4 * min(1, Double(pullDistancePoints) / 72)
    }

    var body: some View {
        content
            .font(.footnote)
            .foregroundStyle(.secondary)
            .frame(maxWidth: .infinity, minHeight: 44)
            .animation(.easeOut(duration: 0.15), value: isArmed)
    }

    private var isArmed: Bool {
        if case .armed = situation { return true }
        return false
    }

    @ViewBuilder
    private var content: some View {
        switch situation {
        case .pulling, .armed:
            HStack(spacing: 6) {
                Image(systemName: "arrow.down")
                    .opacity(arrowOpacity)
                    .rotationEffect(.degrees(isArmed ? 180 : 0))
                if isArmed {
                    Text("Release to load earlier messages")
                } else {
                    Text("Pull down for earlier messages")
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isButton)
            .accessibilityLabel("Load earlier messages")
            .accessibilityAction { onLoad() }
        case .loading:
            HStack(spacing: 8) {
                ProgressView()
                Text("Loading earlier messages…")
            }
            .accessibilityElement(children: .combine)
        case .failed(let problemText):
            VStack(spacing: 4) {
                Text(problemText)
                    .multilineTextAlignment(.center)
                Button("Try again", action: onLoad)
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                    .controlSize(.small)
            }
            .padding(.vertical, 4)
        case .atStart:
            Text("Start of the conversation")
                .foregroundStyle(.tertiary)
        }
    }
}

/// ComposerPart says which control of the composer a view is, so its layout
/// can place each one in either shape without depending on their order.
private enum ComposerPart {
    case add, field, dictate, send
}

private struct ComposerPartKey: LayoutValueKey {
    static let defaultValue = ComposerPart.field
}

extension View {
    fileprivate func composerPart(_ part: ComposerPart) -> some View {
        layoutValue(key: ComposerPartKey.self, value: part)
    }

    /// The one bordered shape of the composer: a rounded box with its
    /// buttons inside, mostly solid so the messages behind it do not show
    /// through as blurred words, with the glass giving it the edge and light.
    fileprivate func composerBox() -> some View {
        padding(ComposerBoxLayout.insetPoints)
            .background(Color(.systemBackground).opacity(0.85), in: .rect(cornerRadius: 24, style: .continuous))
            .glassEffect(.regular, in: .rect(cornerRadius: 24, style: .continuous))
    }
}

/// ComposerBoxLayout arranges the composer in one of two shapes with the same
/// views, so the text field keeps its focus and caret when the shape changes:
/// a pill (add, field, dictate, send on one row), or a card (the field across
/// the full width, with add on the left and dictate and send on the right
/// under it).
private struct ComposerBoxLayout: Layout {
    let isCard: Bool
    /// The width and height of each button's touch target.
    let slotPoints: CGFloat

    /// Space between the box's edge and its content. The round buttons sit in
    /// a larger touch target than their circle, which makes up the rest of the
    /// space the circle is inset by.
    static let insetPoints: CGFloat = 4

    private func frames(width: CGFloat, subviews: Subviews) -> (frames: [CGRect], height: CGFloat) {
        var frames = Array(repeating: CGRect.zero, count: subviews.count)
        let indexByPart = Dictionary(subviews.indices.map { (subviews[$0][ComposerPartKey.self], $0) }, uniquingKeysWith: { first, _ in first })
        guard let fieldIndex = indexByPart[.field] else { return (frames, 0) }
        let hasAdd = indexByPart[.add] != nil
        let hasDictate = indexByPart[.dictate] != nil
        let hasSend = indexByPart[.send] != nil
        let trailingCount = (hasDictate ? 1 : 0) + (hasSend ? 1 : 0)
        func place(_ part: ComposerPart, x: CGFloat, y: CGFloat) {
            guard let index = indexByPart[part] else { return }
            frames[index] = CGRect(x: x, y: y, width: slotPoints, height: slotPoints)
        }
        if isCard {
            let fieldSize = subviews[fieldIndex].sizeThatFits(ProposedViewSize(width: width, height: nil))
            frames[fieldIndex] = CGRect(x: 0, y: 0, width: width, height: fieldSize.height)
            let rowY = fieldSize.height
            place(.add, x: 0, y: rowY)
            place(.send, x: width - slotPoints, y: rowY)
            place(.dictate, x: width - slotPoints * CGFloat(trailingCount), y: rowY)
            let hasButtonRow = hasAdd || trailingCount > 0
            return (frames, fieldSize.height + (hasButtonRow ? slotPoints : 0))
        }
        let leadingWidth = hasAdd ? slotPoints : 0
        let fieldWidth = max(0, width - leadingWidth - slotPoints * CGFloat(trailingCount))
        let fieldSize = subviews[fieldIndex].sizeThatFits(ProposedViewSize(width: fieldWidth, height: nil))
        let rowHeight = max(slotPoints, fieldSize.height)
        // Buttons stay at the bottom of the row, as the field grows a line.
        let buttonY = rowHeight - slotPoints
        frames[fieldIndex] = CGRect(x: leadingWidth, y: rowHeight - fieldSize.height, width: fieldWidth, height: fieldSize.height)
        place(.add, x: 0, y: buttonY)
        place(.send, x: width - slotPoints, y: buttonY)
        place(.dictate, x: width - slotPoints * CGFloat(trailingCount), y: buttonY)
        return (frames, rowHeight)
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? 320
        return CGSize(width: width, height: frames(width: width, subviews: subviews).height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let plan = frames(width: bounds.width, subviews: subviews)
        for index in subviews.indices {
            let frame = plan.frames[index]
            subviews[index].place(
                at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY), anchor: .topLeading,
                proposal: ProposedViewSize(width: frame.width, height: frame.height))
        }
    }
}

/// ComposerCircle is the round button of the composer: a circle that grows
/// with the text size inside a touch target of at least 44 points.
private struct ComposerCircle<Content: View>: View {
    let diameterPoints: CGFloat
    let fill: AnyShapeStyle
    @ViewBuilder let content: Content

    var body: some View {
        content
            .frame(width: diameterPoints, height: diameterPoints)
            .background(fill, in: .circle)
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(.rect)
    }
}

/// Composer is where the person writes: a glass box floating over the
/// conversation, with files to add and a button to send, or to stop the
/// turn that is running.
struct Composer: View {
    @Bindable var model: ConversationModel
    @Environment(AppModel.self) private var app
    @State private var pickedItems: [PhotosPickerItem] = []
    @State private var isPickingPhotos = false
    @State private var isTakingPicture = false
    @State private var isPickingFiles = false
    /// Pictures picked and still being read from the library.
    @State private var loadingPictureCount = 0
    @FocusState private var isFocused: Bool
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.scenePhase) private var scenePhase
    /// What the person says goes into the box as they speak, from the microphone button.
    @State private var dictation = Dictation()
    /// How a chat's box is written in: "keyboard", or "voice" to hold a button to talk. Kept on the device, for every chat.
    @AppStorage("chatComposerMode") private var composerMode = "keyboard"
    /// The width and height of each round button, growing with the text size
    /// so its symbol is never larger than the circle that holds it.
    @ScaledMetric(relativeTo: .body) private var scaledButtonDiameterPoints: CGFloat = 36
    /// The width of the field while the box is a pill, once measured. Only
    /// measured while it is a pill: in the card the field is wider, and
    /// measuring that would make the box flip back and forth.
    @State private var measuredPillFieldWidthPoints: CGFloat?

    /// The most the box grows in width on a wide screen.
    private static let maxWidthPoints: CGFloat = 752
    /// The space on each side of the field's words.
    private static let fieldHorizontalPaddingPoints: CGFloat = 8

    /// The scaled size, held at what the buttons' symbols reach at the
    /// largest size they follow (see the cap on the buttons).
    private var buttonDiameterPoints: CGFloat { min(scaledButtonDiameterPoints, 60) }

    private var slotPoints: CGFloat { max(44, buttonDiameterPoints) }

    /// Whether the box is a button to hold: in a chat, once the person chose it, while the server takes voice messages and
    /// nothing else (a file) is waiting to go with the words.
    private var isVoiceMode: Bool {
        model.isChat && model.isVoiceMessageAvailable && model.canWrite && composerMode == "voice" && model.pendingFiles.isEmpty
    }

    private var isDictationOffered: Bool {
        model.canDictate && model.conversation?.kind != "run"
    }

    private var hasAttachments: Bool {
        !model.pendingFiles.isEmpty || loadingPictureCount > 0
    }

    /// The field's width as a pill, before it has been measured: the screen
    /// less the box's margins and its round buttons, so a saved draft opens in
    /// the shape it will keep rather than as a pill that then jumps to a card.
    private var estimatedPillFieldWidthPoints: CGFloat {
        let boxWidthPoints = min(UIScreen.main.bounds.width - 24, Self.maxWidthPoints)
        let buttonCount: CGFloat = isDictationOffered ? 3 : 2
        return boxWidthPoints - ComposerBoxLayout.insetPoints * 2 - slotPoints * buttonCount
    }

    /// Whether the draft would not fit one line of the pill's field.
    private var doesDraftWrap: Bool {
        let draft = model.draft
        guard !draft.isEmpty else { return false }
        if draft.contains("\n") { return true }
        let fieldWidthPoints = (measuredPillFieldWidthPoints ?? estimatedPillFieldWidthPoints) - Self.fieldHorizontalPaddingPoints * 2
        let font = UIFont.preferredFont(forTextStyle: .body)
        let bounds = (draft as NSString).boundingRect(
            with: CGSize(width: max(1, fieldWidthPoints), height: .greatestFiniteMagnitude),
            options: [.usesLineFragmentOrigin, .usesFontLeading], attributes: [.font: font], context: nil)
        return bounds.height > font.lineHeight * 1.5
    }

    /// Whether the box is the card, with the words across its full width: the
    /// draft wraps, or files are waiting to go.
    private var isCard: Bool {
        hasAttachments || doesDraftWrap
    }

    var body: some View {
        VStack(spacing: 8) {
            if let failedRecording = model.failedRecording {
                FailedRecordingStrip(
                    recording: failedRecording, onRetry: { Task { await model.retryVoiceMessage() } },
                    onDiscard: { model.discardFailedRecording() })
            }
            if isVoiceMode {
                voicePanel
            } else {
                textPanel
            }
        }
        .frame(maxWidth: Self.maxWidthPoints)
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 12)
        .padding(.bottom, 8)
        .photosPicker(isPresented: $isPickingPhotos, selection: $pickedItems, maxSelectionCount: 8, matching: .images)
        .cameraPicker(isPresented: $isTakingPicture) { picture in
            if let file = PendingFile(picture: picture, index: model.pendingFiles.count) {
                model.pendingFiles.append(file)
            }
        }
        .fileImporter(isPresented: $isPickingFiles, allowedContentTypes: [.item], allowsMultipleSelection: true) { result in
            guard case .success(let addresses) = result else { return }
            for address in addresses {
                if let file = PendingFile(fileAt: address) {
                    model.pendingFiles.append(file)
                }
            }
        }
        .onChange(of: pickedItems) { _, items in
            guard !items.isEmpty else { return }
            pickedItems = []
            Task { await add(items) }
        }
        .animation(.default, value: model.voiceRecorder.isRecording)
        .onChange(of: dynamicTypeSize) { measuredPillFieldWidthPoints = nil }
        .onChange(of: dictation.problemText) { _, text in
            guard let text else { return }
            model.voiceProblemText = text
            dictation.problemText = nil
        }
        .onChange(of: model.sentCount) { dictation.stop() }
        .onChange(of: scenePhase) { _, phase in
            if phase != .active { dictation.stop() }
        }
        .onChange(of: isVoiceMode) { dictation.stop() }
        .onDisappear {
            dictation.stop()
            model.voiceRecorder.cancel()
        }
    }

    /// Starts dictating into the box, or stops.
    private func toggleDictation() {
        dictation.toggle(
            into: $model.draft, place: model.isChat ? .chat : .agent, connection: model.connection, sampleRate: model.voiceSampleRate ?? 24000)
    }

    /// The box in voice mode, the size of the text box: a button for the
    /// keyboard, a thin separator, and the area held to talk.
    private var voicePanel: some View {
        HStack(spacing: 0) {
            Button {
                withAnimation { composerMode = "keyboard" }
                Task {
                    try? await Task.sleep(for: .milliseconds(150))
                    isFocused = true
                }
            } label: {
                ComposerCircle(diameterPoints: buttonDiameterPoints, fill: AnyShapeStyle(Color(.tertiarySystemFill))) {
                    Image(systemName: "keyboard")
                        .font(.body.weight(.medium))
                        .foregroundStyle(.secondary)
                }
            }
            .buttonStyle(.plain)
            .dynamicTypeSize(...DynamicTypeSize.accessibility1)
            .accessibilityLabel("Use the keyboard")
            Rectangle()
                .fill(Color(.separator))
                .frame(width: 1, height: buttonDiameterPoints * 0.7)
                .padding(.trailing, 4)
                .accessibilityHidden(true)
            HoldToTalkButton(
                recorder: model.voiceRecorder,
                onStart: { model.beginVoiceMessage() }, onEnd: { isCancelled in model.endVoiceMessage(isCancelled: isCancelled) })
        }
        .composerBox()
    }

    /// The files waiting to go with the words.
    private var attachmentStrip: some View {
        ScrollView(.horizontal) {
            HStack {
                ForEach(model.pendingFiles) { file in
                    PendingFileChip(
                        file: file, isUploading: model.uploadingFileIds.contains(file.id),
                        isUploaded: model.uploadedFileIds.contains(file.id)
                    ) {
                        model.pendingFiles.removeAll { $0.id == file.id }
                    }
                }
                ForEach(0..<loadingPictureCount, id: \.self) { _ in
                    LoadingFileChip()
                }
            }
            .padding(.horizontal, 4)
        }
        .scrollIndicators(.hidden)
        .padding(.bottom, 4)
    }

    /// The menu behind the plus: files to add, and the two ways of speaking
    /// where the screen offers them.
    private var addMenu: some View {
        Menu {
            Button {
                isPickingPhotos = true
            } label: {
                Label("Photo library", systemImage: "photo.on.rectangle")
            }
            if UIImagePickerController.isSourceTypeAvailable(.camera) {
                Button {
                    isTakingPicture = true
                } label: {
                    Label("Camera", systemImage: "camera")
                }
            }
            Button {
                isPickingFiles = true
            } label: {
                Label("Files", systemImage: "folder")
            }
            // A screenshot just taken, pasted as the dashboard
            // takes one pasted into its box.
            if UIPasteboard.general.hasImages {
                Button {
                    if let picture = UIPasteboard.general.image,
                        let file = PendingFile(picture: picture, index: model.pendingFiles.count)
                    {
                        model.pendingFiles.append(file)
                    }
                } label: {
                    Label("Paste picture", systemImage: "doc.on.clipboard")
                }
            }
            if model.canCall, model.draft.isEmpty, model.pendingFiles.isEmpty, model.conversation?.kind != "run" {
                Button {
                    dictation.stop()
                    model.startCall()
                } label: {
                    Label("Talk", systemImage: "waveform")
                }
            }
            // In a chat this turns the box into a button to hold, not a call.
            if model.isChat, model.isVoiceMessageAvailable, model.canWrite, model.draft.isEmpty, model.pendingFiles.isEmpty {
                Button {
                    dictation.stop()
                    withAnimation { composerMode = "voice" }
                } label: {
                    Label("Voice message", systemImage: "mic")
                }
            }
        } label: {
            ComposerCircle(diameterPoints: buttonDiameterPoints, fill: AnyShapeStyle(Color(.tertiarySystemFill))) {
                Image(systemName: "plus")
                    .font(.body.weight(.medium))
                    .foregroundStyle(.secondary)
            }
        }
        .accessibilityLabel("Add files")
    }

    /// The microphone that dictates into the box: a tonal circle, tinted
    /// while it listens.
    private var dictateButton: some View {
        Button {
            toggleDictation()
        } label: {
            ComposerCircle(
                diameterPoints: buttonDiameterPoints,
                fill: dictation.isDictating ? AnyShapeStyle(Color.accentColor.opacity(0.18)) : AnyShapeStyle(Color(.tertiarySystemFill))
            ) {
                Image(systemName: dictation.isDictating ? "mic.fill" : "mic")
                    .font(.body.weight(.medium))
                    .foregroundStyle(dictation.isDictating ? AnyShapeStyle(.tint) : AnyShapeStyle(.secondary))
                    .symbolEffect(.pulse, isActive: dictation.dictationState == .hearing && !isMotionReduced)
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(dictation.isDictating ? Text("Stop dictating") : Text("Dictate"))
    }

    @Environment(\.accessibilityReduceMotion) private var isMotionReduced

    /// Stop while a turn runs and nothing is written, otherwise send.
    @ViewBuilder
    private var sendButton: some View {
        if model.runningRunId != nil, model.draft.isEmpty, model.pendingFiles.isEmpty {
            Button {
                Task { await model.stop() }
            } label: {
                ComposerCircle(diameterPoints: buttonDiameterPoints, fill: AnyShapeStyle(Color.primary)) {
                    Image(systemName: "stop.fill")
                        .font(.footnote)
                        .foregroundStyle(Color(.systemBackground))
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Stop")
        } else {
            Button {
                dictation.stop()
                Task { await model.send() }
            } label: {
                ComposerCircle(
                    diameterPoints: buttonDiameterPoints,
                    fill: model.canSend || model.isSending ? AnyShapeStyle(.tint) : AnyShapeStyle(Color(.tertiaryLabel))
                ) {
                    if model.isSending {
                        ProgressView().tint(.white)
                    } else {
                        Image(systemName: "arrow.up")
                            .font(.body.weight(.semibold))
                            .foregroundStyle(.white)
                    }
                }
            }
            .buttonStyle(.plain)
            .disabled(!model.canSend)
            // Return is a new line; Command-Return sends, from a
            // keyboard on the iPad.
            .keyboardShortcut(.return, modifiers: .command)
            .accessibilityLabel(model.isSending ? Text("Sending…") : Text("Send"))
        }
    }

    /// The words. The placeholder is drawn by hand so that it stays on one
    /// line, cut off with an ellipsis, and never makes the box taller.
    private var field: some View {
        TextField("", text: $model.draft, axis: .vertical)
            .lineLimit(1...8)
            .focused($isFocused)
            .disabled(!model.canWrite)
            .accessibilityLabel(placeholder)
            .overlay(alignment: .leading) {
                if model.draft.isEmpty {
                    Text(placeholder)
                        .foregroundStyle(Color(.placeholderText))
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .allowsHitTesting(false)
                        .accessibilityHidden(true)
                }
            }
            .padding(.horizontal, Self.fieldHorizontalPaddingPoints)
            .padding(.vertical, 10)
            .frame(minHeight: 44, alignment: .leading)
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.width
            } action: { widthPoints in
                guard !isCard else { return }
                // Changes under a point are layout noise, and acting on them
                // could flip the shape back and forth.
                if let measured = measuredPillFieldWidthPoints, abs(measured - widthPoints) < 1 { return }
                measuredPillFieldWidthPoints = widthPoints
            }
    }

    // One box with its buttons inside it. At rest a pill: add, the words,
    // dictating and sending on one row. When the words would wrap, or files
    // wait to go, a card: the words on top, adding files at the bottom left,
    // dictating and sending at the bottom right.
    private var textPanel: some View {
        VStack(alignment: .leading, spacing: 0) {
            if hasAttachments {
                attachmentStrip
            }
            // The words being heard, until they are final and join the box.
            if !dictation.captionText.isEmpty {
                Text(dictation.captionText)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, Self.fieldHorizontalPaddingPoints)
            }
            ComposerBoxLayout(isCard: isCard, slotPoints: slotPoints) {
                addMenu
                    .dynamicTypeSize(...DynamicTypeSize.accessibility1)
                    .composerPart(.add)
                field
                    .composerPart(.field)
                if isDictationOffered {
                    dictateButton
                        .dynamicTypeSize(...DynamicTypeSize.accessibility1)
                        .composerPart(.dictate)
                }
                sendButton
                    .dynamicTypeSize(...DynamicTypeSize.accessibility1)
                    .composerPart(.send)
            }
        }
        // A tap anywhere on the box outside its buttons starts typing, not
        // only a tap on the words of the placeholder. The tap is caught
        // behind the buttons, so it never takes theirs; and the glass is not
        // interactive, as that is for a control and it took touches meant for
        // the add menu.
        .background {
            Color.clear
                .contentShape(.rect(cornerRadius: 24, style: .continuous))
                .onTapGesture { isFocused = true }
        }
        .composerBox()
        .animation(.easeOut(duration: 0.15), value: isCard)
    }

    private var placeholder: String {
        // The longer prompts do not fit the width left at the accessibility
        // sizes and were cut off in the middle of a word.
        if dynamicTypeSize.isAccessibilitySize, model.freshQuestion == nil { return String(localized: "Message…") }
        if model.isChat {
            // Where an agent can be asked, the box says how.
            if !model.addressableAgents.isEmpty { return String(localized: "Message, or @ to ask an agent") }
            return String(localized: "Message…")
        }
        if model.freshQuestion != nil { return String(localized: "Your answer") }
        return app.agentName.isEmpty ? String(localized: "Ask your agent…") : String(localized: "Ask \(app.agentName)…")
    }

    private func add(_ items: [PhotosPickerItem]) async {
        loadingPictureCount += items.count
        for item in items {
            defer { loadingPictureCount -= 1 }
            guard let data = try? await item.loadTransferable(type: Data.self),
                let file = PendingFile(pictureData: data, index: model.pendingFiles.count)
            else { continue }
            model.pendingFiles.append(file)
        }
    }
}

extension View {
    /// Text that can be selected, or not, as asked.
    @ViewBuilder
    func selectable(_ isSelectable: Bool) -> some View {
        if isSelectable {
            textSelection(.enabled)
        } else {
            textSelection(.disabled)
        }
    }
}

/// LinkPreviewsAhead is what the cards are asked for again on: another
/// conversation, or more of its lines read.
private struct LinkPreviewsAhead: Equatable {
    let conversationId: String?
    let lineCount: Int
}

#if DEBUG
/// The screen `-TeaNodeScreen tool-lines` photographs: tool lines as a
/// conversation shows them with tool calls on, one that said what it was
/// doing, one shown by the tool's name, one still running, and one whose
/// words are longer than the line.
struct ToolLinesDemoScreen: View {
    private var lines: [TranscriptLine] {
        var said = TranscriptLine(id: "t1", kind: .tool, text: "3 messages", detail: "mail_search", isDone: true)
        said.intention = "Looking for the boiler invoice"
        let named = TranscriptLine(id: "t2", kind: .tool, text: "2 events", detail: "calendar", isDone: true)
        var running = TranscriptLine(id: "t3", kind: .tool, text: "", detail: "web_search")
        running.intention = "Checking tomorrow's weather"
        var long = TranscriptLine(id: "t4", kind: .tool, text: "done", detail: "mail_draft", isDone: true, resolution: "drafted")
        long.intention = "Drafting a reply that says Thursday at nine works for the visit"
        return [said, named, running, long]
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                ForEach(lines) { line in ToolLine(line: line) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding()
        }
        .navigationTitle(Text(verbatim: "Tool calls"))
    }
}
#endif
