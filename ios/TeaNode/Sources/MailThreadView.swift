import SwiftUI
import TeaNodeKit
import WebKit

/// MailThreadScreen is one conversation: its messages newest first, the
/// unread and newest open, the agent's summary and held reply above them,
/// and the toolbar acting on the conversation in the folder it was opened
/// from.
struct MailThreadScreen: View {
    let mail: MailModel
    let opened: OpenedThread
    @Binding var composing: ComposeStart?
    @Environment(\.dismiss) private var dismiss
    @Environment(AppModel.self) private var app
    @State private var thread: MailThreadView?
    // The message the screen is about: the one opened, or the conversation's
    // newest when it was moved since and its item id is gone.
    @State private var shownItemId: String?
    @State private var problemText: String?
    @State private var expanded = Set<String>()
    // Closed at first and remembered, as the dashboard keeps it.
    @State private var isSorting = false
    @State private var memory = InMemoryModel()

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 12) {
                if let thread {
                    Text(thread.subject.isEmpty ? String(localized: "(no subject)") : thread.subject)
                        .font(.title3.weight(.semibold))
                        .textSelection(.enabled)
                    if thread.entries.count > 1 {
                        Text(thread.truncated ? String(localized: "Only the newest \(thread.entries.count) messages are shown") : String(localized: "\(thread.entries.count) messages"))
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                    if let reply = thread.heldReply, reply.status == "held" {
                        HeldReplyBanner(mail: mail, reply: reply, composing: $composing) { Task { await load() } }
                    }
                    if let summary = thread.summary, !summary.summary.isEmpty || summary.pending {
                        SummaryStrip(summary: summary)
                    }
                    ForEach(thread.entries, id: \.item?.id) { entry in
                        if let item = entry.item {
                            MessageCard(
                                mail: mail, entry: entry, item: item, isOpen: expanded.contains(item.id),
                                isOtherFolder: opened.folderId != nil && entry.folderId != opened.folderId
                            ) {
                                toggle(item)
                            }
                        }
                    }
                    // The pages of memory the message that was opened is linked to.
                    InMemoryCard(model: memory)
                } else if let problemText {
                    ContentUnavailableView("This conversation could not be read", systemImage: "envelope.badge", description: Text(problemText.asReasonSentence))
                } else {
                    ProgressView().frame(maxWidth: .infinity, minHeight: 200)
                }
            }
            .readableWidth()
            .padding()
        }
        .navigationBarTitleDisplayMode(.inline)
        .toolbar { toolbar }
        // The bar at the bottom is this screen's own, so the tab bar gives way to it.
        .toolbarVisibility(.hidden, for: .tabBar)
        .inMemory(memory, recordKind: "mail", recordId: shownItemId ?? opened.itemId)
        .task { await load() }
        .task(id: thread?.summary?.pending) {
            // A summary being written is read again every five seconds, six
            // times at most.
            guard thread?.summary?.pending == true else { return }
            for _ in 0..<6 {
                try? await Task.sleep(for: .seconds(5))
                guard !Task.isCancelled else { return }
                if let read = try? await mail.connection.mailThread(itemId: opened.itemId, threadId: opened.threadId) {
                    thread = read
                    if read.summary?.pending != true { return }
                }
            }
        }
        .sheet(isPresented: $isSorting) {
            SortSheet(mail: mail, count: targetItems.count) { category, priority, needsReply in
                Task {
                    let itemIds = targetItems.map(\.id)
                    _ = await mail.act(saying: String(localized: "Sorted")) {
                        try await mail.connection.sortMail(itemIds, category: category, priority: priority, needsReply: needsReply)
                    }
                    await load()
                }
            }
        }
    }

    // MARK: Loading

    private func load() async {
        do {
            let read = try await mail.connection.mailThread(itemId: opened.itemId, threadId: opened.threadId)
            let isFirst = thread == nil
            let items = read.entries.compactMap(\.item)
            shownItemId = items.contains { $0.id == opened.itemId } ? opened.itemId : items.first?.id
            thread = read
            if isFirst { openFirst(read) }
        } catch {
            problemText = error.localizedDescription
        }
    }

    /// The message the screen opened on: the one asked for, or the newest of
    /// the conversation when the one asked for has been moved.
    private var openedItemId: String { shownItemId ?? opened.itemId }

    /// Opens the newest message that is not a draft, every unread one and
    /// the one tapped, and marks those read: the ones in the folder being
    /// read, or the one tapped.
    private func openFirst(_ read: MailThreadView) {
        let items = read.entries.compactMap(\.item)
        var open = Set(items.filter { !$0.seen }.map(\.id))
        if let newest = items.first(where: { !$0.draft }) { open.insert(newest.id) }
        open.insert(openedItemId)
        expanded = open
        let marking = read.entries.filter { entry in
            guard let item = entry.item, open.contains(item.id), !item.seen, !item.draft else { return false }
            return item.id == openedItemId || opened.folderId == nil || entry.folderId == opened.folderId
        }.compactMap(\.item?.id)
        guard !marking.isEmpty else { return }
        Task {
            try? await mail.connection.setMailFlags(marking, isSeen: true)
            await mail.load()
        }
        if openedItemId == items.first?.id, items.first?.draft == true {
            composing = ComposeStart(kind: .draft, itemId: openedItemId)
        }
    }

    private func toggle(_ item: MailItem) {
        if item.draft {
            composing = ComposeStart(kind: .draft, itemId: item.id)
            return
        }
        if expanded.contains(item.id) {
            expanded.remove(item.id)
        } else {
            expanded.insert(item.id)
            if !item.seen {
                Task { try? await mail.connection.setMailFlags([item.id], isSeen: true) }
            }
        }
    }

    // MARK: Toolbar

    /// What the toolbar acts on: the conversation's messages in the folder
    /// it was opened in, or the one message opened.
    private var targetItems: [MailItem] {
        let entries = thread?.entries ?? []
        let inFolder = entries.filter { opened.folderId != nil && $0.folderId == opened.folderId }.compactMap(\.item)
        if !inFolder.isEmpty { return inFolder }
        return entries.compactMap(\.item).filter { $0.id == openedItemId }
    }

    private var newest: MailItem? { thread?.entries.compactMap(\.item).first }

    private var currentFolder: MailFolder? { opened.folderId.flatMap { mail.folder($0) } }

    @ToolbarContentBuilder
    private var toolbar: some ToolbarContent {
        let items = targetItems
        let isAnyUnread = items.contains { !$0.seen }
        let isAnyUnstarred = items.contains { !$0.flagged }
        ToolbarItem(placement: .topBarTrailing) {
            Button {
                Task {
                    let itemIds = items.map(\.id)
                    _ = await mail.act(saying: isAnyUnstarred ? String(localized: "Starred") : String(localized: "Unstarred")) {
                        try await mail.connection.setMailFlags(itemIds, isFlagged: isAnyUnstarred)
                    }
                    await load()
                }
            } label: {
                Label(isAnyUnstarred ? LocalizedStringKey("Star") : "Unstar", systemImage: isAnyUnstarred ? "star" : "star.fill")
            }
            .disabled(items.isEmpty)
        }
        ToolbarItem(placement: .topBarTrailing) {
            Menu {
                Button(isAnyUnread ? LocalizedStringKey("Mark read") : "Mark unread", systemImage: isAnyUnread ? "envelope.open" : "envelope.badge") {
                    Task {
                        let itemIds = items.map(\.id)
                        _ = await mail.act(saying: isAnyUnread ? String(localized: "Marked read") : String(localized: "Marked unread")) {
                            try await mail.connection.setMailFlags(itemIds, isSeen: isAnyUnread)
                        }
                        await load()
                    }
                }
                Button("Ask \(app.agentTitle)", systemImage: "bubble.left.and.text.bubble.right") {
                    askAgent()
                }
                if mail.mailbox?.agent?.isSorting == true {
                    Button("Sort as…", systemImage: "tag") { isSorting = true }
                }
                if currentFolder?.kind == "junk" {
                    Button("Not junk", systemImage: "hand.thumbsup") { junk(isNotJunk: true) }
                } else {
                    Button("Report junk", systemImage: "xmark.bin") { junk(isNotJunk: false) }
                }
            } label: {
                Label("More", systemImage: "ellipsis.circle")
            }
            .disabled(items.isEmpty)
        }
        ToolbarItemGroup(placement: .bottomBar) {
            if let archive = mail.folder(kind: "archive"), currentFolder?.id != archive.id {
                Button {
                    move(to: archive, saying: String(localized: "Conversation archived"))
                } label: {
                    Label("Archive", systemImage: "archivebox")
                }
            }
            Spacer()
            Menu {
                ForEach(MailFolders.rows(mail.folders).filter { $0.folder.id != currentFolder?.id }, id: \.folder.id) { row in
                    Button(String(repeating: "  ", count: row.depth) + MailNames.folder(row.folder)) {
                        move(to: row.folder, saying: String(localized: "Moved to \(MailNames.folder(row.folder))"))
                    }
                }
            } label: {
                Label("Move to…", systemImage: "folder")
            }
            Spacer()
            Button(role: .destructive) {
                delete()
            } label: {
                Label(currentFolder?.kind == "trash" ? LocalizedStringKey("Delete forever") : "Delete", systemImage: "trash")
            }
            .tint(.red)
            Spacer()
            if let newest, !newest.draft {
                Menu {
                    Button("Reply", systemImage: "arrowshape.turn.up.left") {
                        composing = ComposeStart(kind: .reply, itemId: newest.id)
                    }
                    Button("Reply all", systemImage: "arrowshape.turn.up.left.2") {
                        composing = ComposeStart(kind: .replyAll, itemId: newest.id)
                    }
                    Button("Forward", systemImage: "arrowshape.turn.up.right") {
                        composing = ComposeStart(kind: .forward, itemId: newest.id)
                    }
                } label: {
                    Label("Reply", systemImage: "arrowshape.turn.up.left")
                } primaryAction: {
                    composing = ComposeStart(kind: .reply, itemId: newest.id)
                }
            }
        }
    }

    private func move(to folder: MailFolder, saying said: String) {
        let target = MailTarget(items: targetItems)
        Task {
            if await mail.move(target, to: folder.id, saying: said) { dismiss() }
        }
    }

    private func delete() {
        let target = MailTarget(items: targetItems)
        let isForever = currentFolder?.kind == "trash"
        Task {
            let said = isForever ? String(localized: "Deleted for good") : String(localized: "Moved to Trash")
            if await mail.delete(target, isForever: isForever, saying: said) { dismiss() }
        }
    }

    private func junk(isNotJunk: Bool) {
        let target = MailTarget(items: targetItems)
        Task {
            let said = isNotJunk ? String(localized: "Said this is not junk") : String(localized: "Reported as junk")
            if await mail.reportJunk(target, isNotJunk: isNotJunk, saying: said) { dismiss() }
        }
    }

    /// Opens the agent with this conversation quoted, as the dashboard's
    /// Ask agent does.
    private func askAgent() {
        guard let newest, let message = newest.mail else { return }
        app.askingAbout = AgentReference(itemId: newest.id, threadId: thread?.threadId, subject: message.subject, from: message.shownSender)
    }
}

/// HeldReplyBanner is a reply the agent is holding to send: what it says,
/// and editing or cancelling it.
struct HeldReplyBanner: View {
    let mail: MailModel
    let reply: MailThreadView.HeldReply
    @Binding var composing: ComposeStart?
    let onChange: () -> Void
    @State private var isShowingText = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label {
                if let sendAfter = ServerTime.date(reply.sendAfter) {
                    Text("Your agent will reply to \(reply.to) at \(sendAfter.formatted(date: .omitted, time: .shortened))")
                } else {
                    Text("Your agent will reply to \(reply.to)")
                }
            } icon: {
                Image(systemName: "clock.arrow.circlepath")
            }
            .font(.callout)
            if isShowingText {
                Text(reply.text).font(.footnote).textSelection(.enabled)
            }
            // Full-size buttons, each the width of the card: three small ones
            // side by side were hard to hit.
            VStack(spacing: 8) {
                Button(isShowingText ? LocalizedStringKey("Hide the reply") : "Show the reply", systemImage: isShowingText ? "eye.slash" : "eye") {
                    isShowingText.toggle()
                }
                if !reply.draftItemId.isEmpty {
                    Button("Edit the reply", systemImage: "pencil") { composing = ComposeStart(kind: .draft, itemId: reply.draftItemId) }
                }
                Button("Cancel reply", systemImage: "xmark", role: .destructive) {
                    Task {
                        _ = await mail.act(saying: String(localized: "The agent's reply was cancelled")) {
                            try await mail.connection.cancelAgentReply(reply.id)
                        }
                        onChange()
                    }
                }
                .tint(.red)
            }
            .buttonStyle(.bordered)
            .controlSize(.large)
            .frame(maxWidth: .infinity)
        }
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 12))
    }
}

/// SummaryStrip is the agent's summary of the conversation.
struct SummaryStrip: View {
    let summary: MailThreadView.Summary

    var body: some View {
        // Shown whole, not folded: it is short, and it is why the strip
        // is there.
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Label("Summary", systemImage: "text.alignleft")
                    .font(.headline)
                if summary.pending {
                    Text(summary.summary.isEmpty ? LocalizedStringKey("writing…") : "catching up…").foregroundStyle(.secondary)
                } else if summary.stale {
                    Text("from before the newest message").foregroundStyle(.secondary)
                }
            }
            if !summary.summary.isEmpty {
                Text(summary.summary)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .padding()
        .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 12))
    }
}

/// MessageCard is one message: a line with who and when while folded, and
/// open, its details, invitation, attachments and content.
struct MessageCard: View {
    let mail: MailModel
    let entry: MailThreadView.Entry
    let item: MailItem
    let isOpen: Bool
    let isOtherFolder: Bool
    let onToggle: () -> Void
    @Environment(AppModel.self) private var app
    @State private var content: MailContent?
    @State private var problemText: String?
    @State private var isShowingDetails = false
    @State private var isShowingHeaders = false
    @State private var isLoadingPictures = false
    @State private var isOriginalLook = false
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let message = item.mail
        VStack(alignment: .leading, spacing: 10) {
            Button(action: onToggle) {
                HStack(alignment: .top, spacing: 10) {
                    SenderLogo(domain: message?.logoDomain ?? "", name: message?.shownSender ?? "")
                    VStack(alignment: .leading, spacing: 2) {
                        // At the largest text sizes the name has the line to
                        // itself and the time goes under it, where side by
                        // side left the name a letter and the time a syllable.
                        if dynamicTypeSize.isAccessibilitySize {
                            senderName(message).lineLimit(2)
                            HStack {
                                VerdictShield(results: message?.authenticationResults)
                                receivedTime(message)
                            }
                        } else {
                            HStack {
                                senderName(message).lineLimit(1)
                                Spacer()
                                VerdictShield(results: message?.authenticationResults)
                                receivedTime(message)
                            }
                        }
                        if isOtherFolder {
                            Text(entry.folderName).font(.caption).foregroundStyle(.secondary)
                        }
                        if !isOpen {
                            Text(item.insight?.summary.isEmpty == false ? item.insight?.summary ?? "" : message?.subject ?? "")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                                .lineLimit(2)
                        } else if let to = message?.recipients, !to.isEmpty, !isShowingDetails {
                            // The details say who it went to, one to a line.
                            Text("To \(to.joined(separator: ", "))")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                    }
                }
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            if isOpen {
                opened(message)
            }
        }
        .padding()
        .background(Color(.secondarySystemBackground), in: .rect(cornerRadius: 14))
        #if DEBUG
            // `-TeaNodeScreen mail-message-details`: the letter with its details and headers showing.
            .onAppear {
                if DemoServer.isRequested, DemoServer.screen == "mail-message-details" {
                    isShowingDetails = true
                    isShowingHeaders = true
                }
            }
        #endif
        .task(id: isOpen) {
            guard isOpen, content == nil, let mailId = message?.id else { return }
            do {
                content = try await mail.connection.mailContent(mailId: mailId)
            } catch {
                problemText = error.localizedDescription
            }
        }
    }

    private func senderName(_ message: MailMessage?) -> some View {
        HStack(spacing: 6) {
            Text(message?.shownSender ?? String(localized: "Unknown sender"))
                .font(.headline.weight(item.seen ? .regular : .semibold))
            if item.draft {
                Text("Draft").font(.caption.weight(.semibold)).foregroundStyle(.red)
            }
        }
    }

    private func receivedTime(_ message: MailMessage?) -> some View {
        Text(MailTime.short(message?.receivedAt ?? item.addedAt))
            .font(.caption)
            .foregroundStyle(.secondary)
            .lineLimit(1)
            .fixedSize()
    }

    @ViewBuilder
    private func opened(_ message: MailMessage?) -> some View {
        HStack {
            Spacer()
            Menu {
                Button(isShowingDetails ? LocalizedStringKey("Hide details") : "Show details", systemImage: "info.circle") { isShowingDetails.toggle() }
                Button(isShowingHeaders ? LocalizedStringKey("Hide headers") : "Show headers", systemImage: "list.bullet.rectangle") { isShowingHeaders.toggle() }
                    .disabled((content?.rawHeaders ?? "").isEmpty)
                if let message {
                    Button("Save sender to contacts", systemImage: "person.crop.circle.badge.plus") {
                        Task { await saveSender(message) }
                    }
                    Button("Read as a receipt", systemImage: "receipt") {
                        let itemId = item.id
                        Task {
                            _ = await mail.act(saying: String(localized: "Reading it as a receipt")) {
                                try await mail.connection.readReceipt(mailboxItemId: itemId)
                            }
                        }
                    }
                    Button("Read as tax document", systemImage: "doc.text") {
                        let itemId = item.id
                        Task {
                            _ = await mail.act(saying: String(localized: "Reading it as a tax document")) {
                                _ = try await mail.connection.readTaxDocument(mailboxItemId: itemId)
                            }
                        }
                    }
                    Button("Download original", systemImage: "arrow.down.doc") {
                        Task { await app.preview("/api/v1/mail/\(message.id)/raw", name: "\(message.id).eml") }
                    }
                }
                Button(isOriginalLook ? LocalizedStringKey("Show dark") : "Show original look", systemImage: "circle.lefthalf.filled") { isOriginalLook.toggle() }
            } label: {
                Label("Message actions", systemImage: "ellipsis")
                    .labelStyle(.iconOnly)
                    .frame(minWidth: 44, minHeight: 32)
            }
        }
        if isShowingDetails, let message {
            MessageDetails(message: message, insight: item.insight)
        }
        if isShowingHeaders, let raw = content?.rawHeaders, !raw.isEmpty {
            RawHeadersList(rawHeaders: raw)
        }
        InvitationCard(mail: mail, itemId: item.id)
        let offers = (item.insight?.proposals ?? []).enumerated().filter { $0.element.status.isEmpty && entry.folderKind != "junk" && entry.folderKind != "trash" }
        ForEach(offers, id: \.offset) { index, proposal in
            ProposalCard(mail: mail, itemId: item.id, index: index, proposal: proposal)
        }
        if let content {
            if !content.available {
                Label("This message is no longer stored.", systemImage: "exclamationmark.triangle")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
            let files = content.presentAttachments.filter { !$0.inline || !content.html.contains("/attachment/\($0.index)") }
            ForEach(files, id: \.index) { file in
                Button {
                    Task { await app.preview("/api/v1/mail/\(content.mailId)/attachment/\(file.index)", name: file.filename) }
                } label: {
                    Label {
                        Text("\(file.filename.isEmpty ? String(localized: "Attachment") : file.filename) · \(ByteCountFormatter.string(fromByteCount: Int64(file.size), countStyle: .file))")
                    } icon: {
                        Image(systemName: "paperclip")
                    }
                    .font(.footnote)
                }
            }
            if content.hasRemoteContent == true, content.imagesAllowed != true, !isLoadingPictures {
                VStack(alignment: .leading, spacing: 8) {
                    Label("Pictures from the sender are held back.", systemImage: "photo.badge.exclamationmark")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                    Button("Load the pictures", systemImage: "photo") {
                        isLoadingPictures = true
                        Task { try? await mail.connection.showMailImages([item.id]) }
                    }
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                }
            }
            if !content.html.isEmpty {
                MailBody(
                    html: content.html, mailId: content.mailId,
                    isShowingPictures: isLoadingPictures || content.imagesAllowed == true, isOriginalLook: isOriginalLook)
            } else {
                Text(content.text)
                    .font(.body)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        } else if let problemText {
            Text(problemText.asReasonSentence).font(.footnote).foregroundStyle(.red)
        } else {
            ProgressView().frame(maxWidth: .infinity)
        }
    }
}

extension MessageCard {
    /// Saves who the message is from, as the dashboard's Save sender does: an
    /// address already in the address book is left as it is.
    func saveSender(_ message: MailMessage) async {
        let address = MailWords.bareAddress(message.from.isEmpty ? message.sender : message.from)
        guard !address.isEmpty else { return }
        do {
            guard let book = try await mail.connection.addressBooks().first else { return }
            let known = try await mail.connection.contacts(addressBookId: book.id, matching: address, first: 20)
            if known.contains(where: { ($0.emails ?? []).contains { $0.lowercased() == address.lowercased() } }) {
                mail.doneText = String(localized: "Already in your contacts")
                return
            }
            let name = message.fromName.isEmpty ? address : message.fromName
            _ = await mail.act(saying: String(localized: "Saved to contacts")) {
                try await mail.connection.saveContact(
                    addressBookId: book.id, id: nil, name: name, organization: "", emails: [address], phones: [], note: "", addresses: [])
            }
        } catch {
            mail.problemText = error.localizedDescription
        }
    }
}

/// ProposalCard is an event or a contact the agent found in a message,
/// offered to add, as the dashboard's suggestion cards are.
struct ProposalCard: View {
    let mail: MailModel
    let itemId: String
    let index: Int
    let proposal: MailProposal
    @State private var isDone = false

    var body: some View {
        if !isDone {
            CardSurface {
                VStack(alignment: .leading, spacing: 10) {
                    CardHeader(
                        systemImage: proposal.kind == "event" ? "calendar.badge.plus" : "person.crop.circle.badge.plus",
                        title: proposal.kind == "event" ? String(localized: "Add to your calendar?") : String(localized: "Save to your contacts?"))
                    if proposal.kind == "event" {
                        Text(proposal.summary).font(.headline)
                        Text(when).font(.subheadline).foregroundStyle(.secondary)
                        if !proposal.location.isEmpty {
                            Text(proposal.location).font(.subheadline).foregroundStyle(.secondary)
                        }
                    } else {
                        Text(proposal.name).font(.headline)
                        let details = [proposal.organization] + proposal.emails + proposal.phones
                        Text(details.filter { !$0.isEmpty }.joined(separator: " · ")).font(.subheadline).foregroundStyle(.secondary)
                    }
                    if !proposal.because.isEmpty {
                        Text("“\(proposal.because)”").font(.footnote).foregroundStyle(.tertiary).lineLimit(3)
                    }
                    HStack(spacing: 10) {
                        Button {
                            Task { await accept() }
                        } label: {
                            Text(proposal.kind == "event" ? LocalizedStringKey("Add") : "Save").frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.borderedProminent)
                        Button {
                            Task { await settle("dismissed", saying: String(localized: "Dismissed")) }
                        } label: {
                            Text("Dismiss").frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)
                    }
                    .buttonBorderShape(.capsule)
                }
            }
        }
    }

    private var when: String {
        guard let start = ServerTime.date(proposal.starts) else { return proposal.starts }
        if proposal.allDay { return start.formatted(date: .complete, time: .omitted) }
        let end = ServerTime.date(proposal.ends)
        return end.map { "\(start.formatted(date: .abbreviated, time: .shortened)) – \($0.formatted(date: .omitted, time: .shortened))" }
            ?? start.formatted(date: .abbreviated, time: .shortened)
    }

    private func accept() async {
        do {
            if proposal.kind == "event" {
                guard let calendar = try await mail.connection.calendars().first(where: { $0.calendarKind == "events" && $0.isOwn }) else { return }
                let change = CalendarChange(operation: "save", summary: proposal.summary, variables: [
                    "calendarId": .string(calendar.id), "summary": .string(proposal.summary), "location": .string(proposal.location),
                    "startsAt": .string(proposal.starts), "endsAt": .string(proposal.ends.isEmpty ? proposal.starts : proposal.ends),
                    "allDay": .bool(proposal.allDay), "timezone": .string(proposal.allDay ? "" : (calendar.timezone ?? "")),
                ])
                try await mail.connection.perform(change, isRetry: false)
            } else {
                guard let book = try await mail.connection.addressBooks().first else { return }
                try await mail.connection.saveContact(
                    addressBookId: book.id, id: nil, name: proposal.name, organization: proposal.organization, emails: proposal.emails,
                    phones: proposal.phones, note: proposal.note, addresses: [])
            }
            await settle("accepted", saying: proposal.kind == "event" ? String(localized: "Added to your calendar") : String(localized: "Saved to contacts"))
        } catch {
            mail.problemText = error.localizedDescription
        }
    }

    private func settle(_ status: String, saying said: String) async {
        let isSettled = await mail.act(saying: said) {
            try await mail.connection.setProposalStatus(itemId: itemId, index: index, status: status)
        }
        if isSettled { isDone = true }
    }
}

/// MessageDetails are who it is from and to, when it came, whether the
/// sender is who they say, and what the agent made of it, in a card under the
/// message's first line: the names on the left in one column, every value
/// starting on one line beside them, an address kept to one line with its
/// middle left out, and the agent's marks as the chips the list shows.
struct MessageDetails: View {
    let message: MailMessage
    let insight: MailInsight?

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 8) {
                LabeledContent("From") {
                    VStack(alignment: .leading, spacing: 1) {
                        if !message.fromName.isEmpty {
                            Text(verbatim: message.fromName)
                        }
                        Text(verbatim: message.from)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                if !message.recipients.isEmpty {
                    LabeledContent("To") {
                        VStack(alignment: .leading, spacing: 1) {
                            ForEach(Array(message.recipients.enumerated()), id: \.offset) { _, recipient in
                                Text(verbatim: recipient)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                    }
                }
                if let received = ServerTime.date(message.receivedAt) {
                    LabeledContent("Received") {
                        Text(received.formatted(date: .long, time: .shortened))
                    }
                }
            }
            .labeledContentStyle(MessageDetailStyle())
            SenderCheckLine(results: message.authenticationResults)
            if let insight {
                Divider()
                InsightDetails(insight: insight)
            }
        }
        .font(.subheadline)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(Color(.tertiarySystemBackground), in: .rect(cornerRadius: 12))
        .textSelection(.enabled)
    }
}

/// MessageDetailStyle puts a detail's name in a column of its own on the
/// left, every value starting on one line beside it; at the largest text
/// sizes the name goes above its value, where a column would leave the
/// value a word a line.
struct MessageDetailStyle: LabeledContentStyle {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .subheadline) private var nameWidth: CGFloat = 76

    func makeBody(configuration: Configuration) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            VStack(alignment: .leading, spacing: 2) {
                configuration.label.foregroundStyle(.secondary)
                configuration.content
            }
        } else {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                configuration.label
                    .foregroundStyle(.secondary)
                    .frame(width: nameWidth, alignment: .leading)
                configuration.content
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
}

/// SenderCheckLine is whether the message is from who it says, in words,
/// with the checks it rests on under them: "Sender checked" over "SPF pass ·
/// DKIM pass · DMARC pass · spam 0.4".
struct SenderCheckLine: View {
    let results: MailMessage.Verdicts?

    var body: some View {
        let detail = MailVerdict.detail(results)
        if !detail.isEmpty {
            let verdict = MailVerdict.of(results)
            Label {
                VStack(alignment: .leading, spacing: 1) {
                    Text(Self.words(verdict))
                    Text(verbatim: detail)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            } icon: {
                Image(systemName: Self.symbol(verdict))
                    .foregroundStyle(Self.color(verdict))
            }
        }
    }

    static func words(_ verdict: MailVerdict) -> String {
        switch verdict {
        case .good: String(localized: "Sender checked")
        case .warn: String(localized: "Looks like spam")
        case .bad: String(localized: "Sender not verified")
        case .unknown: String(localized: "Sender could not be confirmed")
        }
    }

    static func symbol(_ verdict: MailVerdict) -> String {
        switch verdict {
        case .good: "checkmark.shield"
        case .warn: "exclamationmark.shield"
        case .bad: "xmark.shield"
        case .unknown: "shield"
        }
    }

    static func color(_ verdict: MailVerdict) -> Color {
        switch verdict {
        case .good: .green
        case .warn: .orange
        case .bad: .red
        case .unknown: .secondary
        }
    }
}

/// InsightDetails is what the agent made of a message: its summary first,
/// then its marks as chips (the category, a priority that is not normal,
/// and that it needs a reply), what to do about it, and any notes.
struct InsightDetails: View {
    let insight: MailInsight

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !insight.summary.isEmpty {
                Text(verbatim: insight.summary)
            }
            let chips = chipWords
            if !chips.isEmpty {
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 6) { chipViews(chips) }
                    VStack(alignment: .leading, spacing: 4) { chipViews(chips) }
                }
            }
            ForEach(insight.actionItems, id: \.self) { action in
                Label {
                    Text(verbatim: action)
                } icon: {
                    Image(systemName: "checkmark.circle").foregroundStyle(.secondary)
                }
            }
            if let notes = insight.notes, !notes.isEmpty {
                Text(verbatim: notes).foregroundStyle(.secondary)
            }
        }
    }

    /// The chips' words, with whether each is an alert (high priority).
    private var chipWords: [(text: String, isAlert: Bool)] {
        var chips: [(text: String, isAlert: Bool)] = []
        if !insight.category.isEmpty, insight.category != "other" {
            chips.append((insight.category, false))
        }
        switch insight.priority {
        case "high": chips.append((String(localized: "High priority"), true))
        case "low": chips.append((String(localized: "Low priority"), false))
        default: break
        }
        if insight.needsReply {
            chips.append((String(localized: "Needs reply"), false))
        }
        return chips
    }

    @ViewBuilder
    private func chipViews(_ chips: [(text: String, isAlert: Bool)]) -> some View {
        ForEach(Array(chips.enumerated()), id: \.offset) { _, chip in
            Chip(text: chip.text, isAlert: chip.isAlert)
        }
    }
}

/// RawHeadersList is a message's headers as it was received, one header to
/// a row: its name small above its value, which wraps, with a button that
/// copies the whole block as it came.
struct RawHeadersList: View {
    let rawHeaders: String
    @State private var isCopied = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text("Headers")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.secondary)
                Spacer()
                Button(isCopied ? LocalizedStringKey("Copied") : "Copy", systemImage: isCopied ? "checkmark" : "doc.on.doc") {
                    UIPasteboard.general.string = rawHeaders
                    isCopied = true
                    Task {
                        try? await Task.sleep(for: .seconds(2))
                        isCopied = false
                    }
                }
                .font(.footnote)
            }
            ForEach(Array(MailHeaderLine.lines(of: rawHeaders).enumerated()), id: \.offset) { _, header in
                VStack(alignment: .leading, spacing: 1) {
                    if !header.name.isEmpty {
                        Text(verbatim: header.name)
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(.secondary)
                    }
                    Text(verbatim: header.value)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(Color(.tertiarySystemBackground), in: .rect(cornerRadius: 12))
    }
}

/// InvitationCard is a calendar invitation a message carries: what, when,
/// where, who, and answering it, once, even if the answer's reply is lost.
struct InvitationCard: View {
    let mail: MailModel
    let itemId: String
    @State private var invitation: MailInvitation?
    @State private var isAnswering = false

    var body: some View {
        Group {
            if let invitation {
                if invitation.method != "REQUEST" {
                    Label(invitation.cancelled ? String(localized: "“\(invitation.summary)” was cancelled") : String(localized: "“\(invitation.summary)” was answered"), systemImage: "calendar")
                        .font(.footnote)
                } else {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Label(invitation.summary, systemImage: "calendar").font(.headline)
                            if invitation.cancelled {
                                Text("Cancelled").font(.caption).foregroundStyle(.red)
                            }
                        }
                        Text(when(invitation)).font(.callout)
                        if !invitation.location.isEmpty {
                            Label(invitation.location, systemImage: "mappin").font(.footnote)
                        }
                        if !invitation.organizer.isEmpty {
                            Text("Organized by \(invitation.organizer)").font(.footnote).foregroundStyle(.secondary)
                        }
                        if !invitation.cancelled {
                            HStack {
                                answerButton("ACCEPTED", title: String(localized: "Accept"))
                                answerButton("TENTATIVE", title: String(localized: "Maybe"))
                                answerButton("DECLINED", title: String(localized: "Decline"))
                            }
                            .disabled(isAnswering)
                        }
                    }
                    .padding()
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(.tertiarySystemBackground), in: .rect(cornerRadius: 12))
                }
            }
        }
        .task {
            invitation = try? await mail.connection.mailInvitation(itemId: itemId)
        }
    }

    private func answerButton(_ answer: String, title: String) -> some View {
        Button(title) {
            Task { await send(answer) }
        }
        .buttonStyle(invitation?.participation.uppercased() == answer ? AnyPrimitiveButtonStyle(BorderedProminentButtonStyle()) : AnyPrimitiveButtonStyle(BorderedButtonStyle()))
    }

    /// Sends the answer with an id kept on the phone first, so a retry asks
    /// whether the first one landed instead of answering twice.
    private func send(_ answer: String) async {
        let key = "invitation-answer.\(itemId)"
        let isRetry = UserDefaults.standard.string(forKey: key) != nil
        let requestId = UserDefaults.standard.string(forKey: key)
            ?? (0..<16).map { _ in String(format: "%02x", UInt8.random(in: 0...255)) }.joined()
        UserDefaults.standard.set(requestId, forKey: key)
        isAnswering = true
        defer { isAnswering = false }
        let isAnswered = await mail.act(saying: String(localized: "Answer sent")) {
            try await mail.connection.answerInvitation(itemId: itemId, answer: answer, requestId: requestId, isRetry: isRetry)
        }
        if isAnswered {
            UserDefaults.standard.removeObject(forKey: key)
            invitation = try? await mail.connection.mailInvitation(itemId: itemId)
        }
    }

    private func when(_ invitation: MailInvitation) -> String {
        if invitation.allDay, let day = CalendarDates.day(ofAllDay: invitation.startsAt), let date = Calendar.current.date(from: day) {
            return date.formatted(date: .complete, time: .omitted)
        }
        guard let start = ServerTime.date(invitation.startsAt) else { return "" }
        let end = ServerTime.date(invitation.endsAt) ?? start
        return "\(start.formatted(date: .abbreviated, time: .shortened)) – \(end.formatted(date: .omitted, time: .shortened))"
    }
}

/// AnyPrimitiveButtonStyle lets a button's style be chosen at run time.
struct AnyPrimitiveButtonStyle: PrimitiveButtonStyle {
    private let make: (Configuration) -> AnyView

    init<Style: PrimitiveButtonStyle>(_ style: Style) {
        make = { AnyView(style.makeBody(configuration: $0)) }
    }

    func makeBody(configuration: Configuration) -> some View {
        make(configuration)
    }
}

/// MailBody is a message's cleaned HTML in a web view with scripts off. It
/// may load only from this server, through the app with its token; links
/// open outside it; it is as tall as what it holds.
struct MailBody: View {
    let html: String
    let mailId: String
    let isShowingPictures: Bool
    let isOriginalLook: Bool
    @Environment(\.colorScheme) private var colorScheme
    @Environment(AppModel.self) private var app
    @State private var height: CGFloat = 60

    var body: some View {
        MailWebView(document: document, connection: app.connection, height: $height)
            .frame(height: height)
    }

    private var document: String {
        let shown = isShowingPictures ? MailWords.showingRemoteImages(html, mailId: mailId) : html
        // Dark mode turns the message's colors around, and its pictures back,
        // unless the person asks for the original look.
        let isDarkened = colorScheme == .dark && !isOriginalLook
        let darkening = isDarkened
            ? "html{filter:invert(1) hue-rotate(180deg)} img,video,picture,[style*=\"background-image\"]{filter:invert(1) hue-rotate(180deg)}"
            : ""
        return """
            <!doctype html><html><head><meta charset="utf-8">
            <meta name="viewport" content="width=device-width, initial-scale=1">
            <meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data: teanode-mail:; style-src 'unsafe-inline'; font-src data:">
            <style>
            html,body{margin:0;padding:0;background:#fff;color:#111}
            #teanode-content{font:-apple-system-body;font-family:-apple-system,sans-serif;line-height:1.45;word-wrap:break-word;overflow-x:auto}
            img{max-width:100%;height:auto} table{max-width:100%} pre{white-space:pre-wrap}
            \(darkening)
            </style></head><body><div id="teanode-content">\(shown)</div></body></html>
            """
    }
}

/// MailWebView is the WKWebView behind MailBody.
struct MailWebView: UIViewRepresentable {
    let document: String
    let connection: Connection?
    @Binding var height: CGFloat

    static let scheme = "teanode-mail"

    func makeCoordinator() -> Coordinator {
        Coordinator(height: $height)
    }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.defaultWebpagePreferences.allowsContentJavaScript = false
        configuration.websiteDataStore = .nonPersistent()
        configuration.setURLSchemeHandler(context.coordinator.loader, forURLScheme: Self.scheme)
        context.coordinator.loader.connection = connection
        let webView = WKWebView(frame: .zero, configuration: configuration)
        webView.navigationDelegate = context.coordinator
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.backgroundColor = .clear
        webView.scrollView.alwaysBounceVertical = false
        webView.scrollView.bounces = false
        context.coordinator.watch(webView)
        return webView
    }

    func updateUIView(_ webView: WKWebView, context: Context) {
        guard context.coordinator.document != document else { return }
        context.coordinator.document = document
        webView.loadHTMLString(document, baseURL: URL(string: "\(Self.scheme)://mail/"))
    }

    @MainActor
    final class Coordinator: NSObject, @preconcurrency WKNavigationDelegate {
        let loader = MailLoader()
        var document = ""
        private var height: Binding<CGFloat>
        private var watching: NSKeyValueObservation?

        init(height: Binding<CGFloat>) {
            self.height = height
        }

        /// Follows the content's height, so the view is as tall as the
        /// message and only scrolls sideways.
        func watch(_ webView: WKWebView) {
            watching = webView.scrollView.observe(\.contentSize, options: [.new]) { [weak self] _, change in
                guard let tall = change.newValue?.height, tall > 0 else { return }
                // UIKit reports a view's size on the main thread.
                MainActor.assumeIsolated {
                    guard let self, abs(self.height.wrappedValue - tall) > 1 else { return }
                    self.height.wrappedValue = tall
                }
            }
        }

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            guard action.navigationType == .linkActivated, let address = action.request.url else {
                return action.request.url?.scheme == MailWebView.scheme || action.request.url?.scheme == "about" ? .allow : .cancel
            }
            if ["http", "https", "mailto", "tel"].contains(address.scheme?.lowercased() ?? "") {
                // A web page opens in the app's own browser, over the message.
                InAppBrowser.open(address)
            }
            return .cancel
        }
    }
}

/// MailLoader answers the message's requests for this server's addresses
/// (its attachments, and the pictures proxy) with the phone's token; any
/// other address is refused.
@MainActor
final class MailLoader: NSObject, @preconcurrency WKURLSchemeHandler {
    var connection: Connection?
    private var stopped = Set<ObjectIdentifier>()

    func webView(_ webView: WKWebView, start task: any WKURLSchemeTask) {
        guard let address = task.request.url, let connection, address.path.hasPrefix("/api/v1/") else {
            task.didFailWithError(URLError(.unsupportedURL))
            return
        }
        let path = address.path + (address.query.map { "?\($0)" } ?? "")
        let id = ObjectIdentifier(task)
        Task {
            do {
                let data = try await connection.download(path)
                guard !stopped.contains(id) else { return }
                task.didReceive(URLResponse(url: address, mimeType: nil, expectedContentLength: data.count, textEncodingName: nil))
                task.didReceive(data)
                task.didFinish()
            } catch {
                guard !stopped.contains(id) else { return }
                task.didFailWithError(error)
            }
            stopped.remove(id)
        }
    }

    func webView(_ webView: WKWebView, stop task: any WKURLSchemeTask) {
        stopped.insert(ObjectIdentifier(task))
    }
}
