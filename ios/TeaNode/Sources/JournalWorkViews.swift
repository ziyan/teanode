import SwiftUI
import TeaNodeKit

// What the day's work looks like: a row for each project, and the photos of
// the day in the app's own viewer.

/// JournalWorkProjectRow is one project of the day as one row: its name, how
/// long it took and when, what the agent wrote was done from what was said in
/// its sessions, the sessions' names, and the requests that were sent for
/// review, each opening in the browser.
struct JournalWorkProjectRow: View {
    let project: JournalWorkProject
    @Environment(\.openURL) private var openURL

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: project.name)
                .font(.headline)
            if !timeText.isEmpty {
                Text(verbatim: timeText)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
            }
            if !project.summary.isEmpty {
                Text(verbatim: project.summary)
                    .fontDesign(.serif)
            }
            topicLines
            requestLines
        }
        .padding(.vertical, 2)
    }

    private var timeText: String { JournalText.projectTimeText(project) }

    /// The sessions' names, as one quiet line: labels kept for weeks, not
    /// what was done that day, which the summary above says.
    @ViewBuilder
    private var topicLines: some View {
        let listed = project.shownTopics()
        if !listed.shown.isEmpty {
            let more = listed.hiddenCount > 0 ? " " + String(localized: "and \(listed.hiddenCount) more") : ""
            Text("Sessions: \(listed.shown.joined(separator: ", ") + more)")
                .font(.subheadline)
                .foregroundStyle(.secondary)
        }
    }

    @ViewBuilder
    private var requestLines: some View {
        if !project.shipped.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                ForEach(project.shipped) { request in
                    requestLine(request)
                }
            }
        }
    }

    @ViewBuilder
    private func requestLine(_ request: JournalShipped) -> some View {
        if let address = request.webAddress {
            Button {
                openURL(address)
            } label: {
                requestLabel(request, isLink: true)
            }
            .buttonStyle(.borderless)
        } else {
            requestLabel(request, isLink: false)
        }
    }

    private func requestLabel(_ request: JournalShipped, isLink: Bool) -> some View {
        HStack(spacing: 8) {
            Text(verbatim: request.title)
                .multilineTextAlignment(.leading)
            if request.isDraft {
                Text("Draft")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 1)
                    .background(Color(.tertiarySystemFill), in: Capsule())
            }
            Spacer(minLength: 0)
            if isLink {
                Image(systemName: "arrow.up.right")
                    .font(.footnote.weight(.semibold))
                    .accessibilityHidden(true)
            }
        }
        .frame(minHeight: 36)
        .contentShape(Rectangle())
    }
}

/// JournalOpenedPhoto is a photo of the day that was tapped, to open in the
/// viewer over the day.
struct JournalOpenedPhoto: Identifiable, Hashable {
    let photoId: String
    var id: String { photoId }
}

/// JournalPhotoViewer opens a photo of the day in the app's photo viewer,
/// over the day, with the day's other photos a swipe away. The photos are not
/// in any list the Photos screens have read, so it has a model of its own.
///
/// The day's photos are read together before the viewer opens, so the tapped
/// one is in its place in the day from the start. The viewer keeps its photo
/// by its place in the list: a list that began with the tapped photo alone
/// and was filled in as the others arrived left the viewer on the tapped
/// photo while the strip under it marked the day's first.
struct JournalPhotoViewer: View {
    let photoIds: [String]
    let openedPhotoId: String
    @State private var model: PhotosModel
    @State private var readiness = Readiness.reading
    @Environment(\.dismiss) private var dismiss

    private enum Readiness { case reading, ready, failed(String) }

    /// How many of the day's photos are read at once.
    private static let readsAtOnce = 6

    init(photoIds: [String], openedPhotoId: String, connection: Connection) {
        self.photoIds = photoIds
        self.openedPhotoId = openedPhotoId
        _model = State(initialValue: PhotosModel(connection: connection))
    }

    var body: some View {
        switch readiness {
        case .ready:
            PhotoViewer(model: model, listKey: .library, openedPhotoId: openedPhotoId, canShowNearby: false)
        case .reading:
            ProgressView()
                .task { await read() }
        case .failed(let problemText):
            NavigationStack {
                ContentUnavailableView {
                    Label("Cannot show this photo", systemImage: "exclamationmark.circle")
                } description: {
                    Text(problemText.asReasonSentence)
                }
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Close", systemImage: "xmark") { dismiss() }
                    }
                }
            }
        }
    }

    /// Reads the tapped photo and the day's others at once and holds them in
    /// the order the day lists them. One of the others that cannot be read is
    /// left out; the tapped one that cannot be read says why.
    private func read() async {
        let connection = model.connection
        let otherIds = photoIds.filter { $0 != openedPhotoId }
        async let opened = connection.photoDetail(openedPhotoId)
        // A few at a time: a day of dozens of photos would otherwise ask for
        // all of them at once.
        let others = await withTaskGroup(of: Photo?.self) { group in
            var waiting = otherIds[...]
            for _ in 0..<min(Self.readsAtOnce, waiting.count) {
                let photoId = waiting.removeFirst()
                group.addTask { try? await connection.photoDetail(photoId).photo }
            }
            var found: [Photo] = []
            for await photo in group {
                if let photo { found.append(photo) }
                if let photoId = waiting.popFirst() {
                    group.addTask { try? await connection.photoDetail(photoId).photo }
                }
            }
            return found
        }
        do {
            let openedPhoto = try await opened.photo
            var found = Dictionary(others.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
            found[openedPhoto.id] = openedPhoto
            let ordered = photoIds.contains(openedPhotoId) ? photoIds.compactMap { found[$0] } : [openedPhoto]
            model.hold(ordered, as: .library)
            readiness = .ready
        } catch {
            readiness = .failed(error.localizedDescription)
        }
    }
}
