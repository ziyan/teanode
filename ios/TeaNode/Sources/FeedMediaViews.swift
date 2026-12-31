import AVKit
import SwiftUI
import TeaNodeKit

// The pictures and videos of a feed card (docs/planning/agent-feed-execplan.md,
// "Pictures and videos"), the small line above a headline, and the header of a
// stack opened in place. Pictures come through the app's own signed-in loader
// (AppModel.picture); a video asks the server for a playable address, as the
// Photos viewer does.

// MARK: One picture

/// FeedMediaImage is a picture the server keeps, read with the person's
/// session. It fills the width it is given; the caller sets the shape with an
/// aspect ratio. Until it is read, and when it cannot be, it is an empty fill.
struct FeedMediaImage: View {
    let path: String
    @Environment(AppModel.self) private var app
    @State private var picture: UIImage?

    var body: some View {
        Color(.tertiarySystemFill)
            .overlay {
                if let picture {
                    Image(uiImage: picture)
                        .resizable()
                        .scaledToFill()
                }
            }
            .clipped()
            .task(id: path) {
                picture = await app.picture(path)
            }
    }
}

// MARK: One item

/// FeedMediaTile is one picture or video of a card, with its caption under it
/// in secondary text. A video shows a play button and plays in place; a
/// picture of a web page opens the page; a picture file opens the file the
/// way a conversation opens one; a photo of the library opens in Photos.
struct FeedMediaTile: View {
    let media: AgentFeedMedia
    /// Width over height the picture is cropped to.
    let aspectRatio: Double
    var cornerRadius: CGFloat = 0
    /// How far the caption is kept from the sides, for a picture that runs to
    /// the card's edges.
    var captionInset: CGFloat = 0
    @Environment(\.openURL) private var openURL
    @Environment(AppModel.self) private var app
    @Environment(\.messagePresenter) private var presenter
    @State private var isPlaying = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            stage
                .clipShape(.rect(cornerRadius: cornerRadius, style: .continuous))
            if !media.mediaCaption.isEmpty {
                Text(media.mediaCaption)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, captionInset)
            }
        }
    }

    /// Whether pressing the picture does something.
    private var canPress: Bool {
        switch media.mediaKind {
        case .video: media.videoPhotoId != nil
        case .picture: media.linkAddress != nil
        case .file: !media.fileUrl.isEmpty
        case .photo: media.photoId != nil && presenter != nil
        case .cameraStill: false
        }
    }

    @ViewBuilder
    private var stage: some View {
        if isPlaying {
            FeedInlineVideo(media: media, aspectRatio: aspectRatio)
        } else if canPress {
            Button {
                press()
            } label: {
                still
            }
            .buttonStyle(.plain)
            .accessibilityHint(pressHint)
        } else {
            still
        }
    }

    private var still: some View {
        ZStack {
            FeedMediaImage(path: media.imageUrl)
                .aspectRatio(CGFloat(aspectRatio), contentMode: .fit)
            if media.mediaKind == .video {
                Image(systemName: "play.fill")
                    .font(.title2)
                    .padding(16)
                    .glassEffect(.regular, in: .circle)
                    .accessibilityHidden(true)
            }
        }
        .contentShape(.rect)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(stillLabel))
        .accessibilityAddTraits(media.mediaKind == .video ? AccessibilityTraits.isButton : AccessibilityTraits.isImage)
    }

    /// The caption, else what the picture is.
    private var stillLabel: String {
        if !media.mediaCaption.isEmpty { return media.mediaCaption }
        switch media.mediaKind {
        case .video: return String(localized: "Video")
        case .photo: return String(localized: "Photo")
        case .picture: return String(localized: "Picture from the page")
        case .cameraStill: return String(localized: "Camera still")
        case .file: return media.fileName.isEmpty ? String(localized: "Photo") : media.fileName
        }
    }

    private var pressHint: Text {
        switch media.mediaKind {
        case .video: return Text("Plays the video")
        case .file: return Text("Opens the file")
        case .photo: return Text("Opens the photo")
        case .picture, .cameraStill: return Text("Opens the page")
        }
    }

    private func press() {
        if media.mediaKind == .video {
            isPlaying = true
        } else if media.mediaKind == .photo, let photoId = media.photoId {
            // The app's photo viewer, as for a photo the agent showed in a
            // conversation; the feed screen shows it (messagePresentations).
            presenter?.present(.agentPhoto(photoId: photoId))
        } else if media.mediaKind == .file {
            Task {
                if media.fileContentType.lowercased().hasPrefix("image/") {
                    await app.openPicture(media.fileUrl, name: media.fileName)
                } else {
                    await app.preview(media.fileUrl, name: media.fileName)
                }
            }
        } else if let address = media.linkAddress {
            openURL(address)
        }
    }
}

// MARK: Playing a video

/// FeedInlineVideo plays one of the person's own videos in place of its
/// poster. The player reads from a fresh address that opens without the app's
/// sign-in and serves byte ranges, as the Photos viewer's does.
struct FeedInlineVideo: View {
    let media: AgentFeedMedia
    let aspectRatio: Double
    @Environment(AppModel.self) private var app
    @State private var player: AVPlayer?
    @State private var isFailed = false

    var body: some View {
        ZStack {
            Color(.tertiarySystemFill)
            content
        }
        .aspectRatio(CGFloat(aspectRatio), contentMode: .fit)
        .task { await start() }
        .onDisappear { player?.pause() }
    }

    @ViewBuilder
    private var content: some View {
        if let player {
            VideoPlayer(player: player)
        } else if isFailed {
            Label("Cannot play this video", systemImage: "exclamationmark.circle")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .padding()
        } else {
            ProgressView()
        }
    }

    private func start() async {
        guard let photoId = media.videoPhotoId, let connection = app.connection else {
            isFailed = true
            return
        }
        do {
            let address = try await connection.photoPlaybackAddress(photoId, source: .preview("video"))
            guard !Task.isCancelled else { return }
            VideoAudioSession.followSilentSwitch()
            let readyPlayer = AVPlayer(url: address)
            player = readyPlayer
            readyPlayer.play()
        } catch {
            if !Task.isCancelled { isFailed = true }
        }
    }
}

// MARK: A card's pictures

/// FeedCardMedia is the pictures at the top of a card. One item runs the
/// card's whole width, 16:9 (4:5 for a portrait photo) and is cut to the
/// card's corners by the card. Two to four are a grid; more are a row that
/// scrolls sideways.
struct FeedCardMedia: View {
    let mediaItems: [AgentFeedMedia]

    var body: some View {
        if mediaItems.count == 1, let only = mediaItems.first {
            FeedMediaTile(media: only, aspectRatio: only.singleAspectRatio, captionInset: 14)
        } else if mediaItems.count > 1 {
            FeedMediaGroup(mediaItems: mediaItems)
                .padding([.horizontal, .top], 14)
        }
    }
}

/// FeedMediaGroup is several pictures of a card, side by side.
struct FeedMediaGroup: View {
    let mediaItems: [AgentFeedMedia]

    private static let gridSpacing: CGFloat = 6
    private static let scrolledTileWidth: CGFloat = 220

    var body: some View {
        if mediaItems.count <= 4 {
            grid
        } else {
            row
        }
    }

    private var grid: some View {
        LazyVGrid(
            columns: [GridItem(.flexible(), spacing: Self.gridSpacing), GridItem(.flexible(), spacing: Self.gridSpacing)],
            alignment: .leading, spacing: Self.gridSpacing
        ) {
            ForEach(mediaItems) { media in
                FeedMediaTile(media: media, aspectRatio: 1, cornerRadius: 10)
            }
        }
    }

    private var row: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: 8) {
                ForEach(mediaItems) { media in
                    FeedMediaTile(media: media, aspectRatio: 4.0 / 3.0, cornerRadius: 10)
                        .frame(width: Self.scrolledTileWidth)
                }
            }
        }
    }
}

// MARK: A camera still

/// FeedCameraStill is a still from one of the person's cameras at the top of a
/// card: the picture, its caption, "<camera> · 14:02:11" on the camera's own
/// clock (with its zone named when it is not the phone's), and why this camera
/// was chosen. A tap on the picture opens the recording of that moment, and a
/// Watch Live button opens the camera's live view; each only when the card
/// gives an address.
struct FeedCameraStill: View {
    let media: AgentFeedMedia
    @Environment(\.openURL) private var openURL

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            picture
            VStack(alignment: .leading, spacing: 4) {
                if !media.mediaCaption.isEmpty {
                    Text(media.mediaCaption)
                        .font(.subheadline)
                        .fixedSize(horizontal: false, vertical: true)
                }
                if !cameraLine.isEmpty {
                    Text(verbatim: cameraLine)
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                if !media.stillReason.isEmpty {
                    Text(media.stillReason)
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                liveButton
            }
            .padding(.horizontal, 16)
            .padding(.top, 4)
        }
    }

    @ViewBuilder
    private var picture: some View {
        if let playbackAddress = media.playbackAddress {
            Button {
                openURL(playbackAddress)
            } label: {
                still
            }
            .buttonStyle(.plain)
            .accessibilityHint(Text("Opens the recording of this moment"))
        } else {
            still
        }
    }

    private var still: some View {
        FeedMediaImage(path: media.imageUrl)
            .aspectRatio(CGFloat(media.singleAspectRatio), contentMode: .fit)
            .contentShape(.rect)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(stillLabel))
            .accessibilityAddTraits(media.playbackAddress == nil ? AccessibilityTraits.isImage : AccessibilityTraits.isButton)
    }

    @ViewBuilder
    private var liveButton: some View {
        if let liveAddress = media.liveAddress {
            Button {
                openURL(liveAddress)
            } label: {
                Label("Watch Live", systemImage: "video")
            }
            .buttonStyle(.bordered)
            .buttonBorderShape(.capsule)
            .controlSize(.regular)
            .padding(.top, 4)
        }
    }

    /// "Front door · 14:02:11", with the camera's zone after the time when it
    /// is not the phone's.
    private var cameraLine: String {
        let clock = media.capturedClockText
        let zone = media.capturedZoneText
        let clockText = zone.isEmpty ? clock : "\(clock) \(zone)"
        return [media.cameraName, clockText].filter { !$0.isEmpty }.joined(separator: " \u{00B7} ")
    }

    /// What VoiceOver says for the picture: the camera, the time and the caption.
    private var stillLabel: String {
        let words = [media.mediaCaption, cameraLine].filter { !$0.isEmpty }.joined(separator: ", ")
        return words.isEmpty ? String(localized: "Camera still") : words
    }
}

// MARK: A file

/// FeedFileRows are a card's files that are not pictures, one row each under
/// the card's words.
struct FeedFileRows: View {
    let fileItems: [AgentFeedMedia]

    var body: some View {
        VStack(spacing: 8) {
            ForEach(fileItems) { media in
                if media.isFilePlayable {
                    AttachmentPlayer(attachmentId: media.fileAttachmentId, name: media.fileName, isAudio: media.isFileAudio)
                } else {
                    FeedFileRow(media: media)
                }
            }
        }
    }
}

/// AttachmentPlayer plays a video or a sound in place, on a feed card and in
/// a conversation: from the file's shared address, which opens without the
/// app's sign-in and serves byte ranges. It is as tall from the start as with
/// the player in it, so that nothing around it moves when the file is ready.
struct AttachmentPlayer: View {
    let attachmentId: String
    let name: String
    let isAudio: Bool
    /// Waits until it is scrolled into view, for a list that builds all its rows at once.
    var startsWhenVisible = false
    @Environment(AppModel.self) private var app
    @State private var player: AVPlayer?
    @State private var isFailed = false
    @State private var hasBeenVisible = false

    var body: some View {
        ZStack {
            Color(.tertiarySystemFill)
            content
        }
        .frame(height: isAudio ? 60 : 220)
        .clipShape(.rect(cornerRadius: 12, style: .continuous))
        .accessibilityLabel(Text(verbatim: name))
        .onScrollVisibilityChange(threshold: 0.01) { isVisible in
            if isVisible { hasBeenVisible = true }
        }
        .task(id: hasBeenVisible) {
            if hasBeenVisible || !startsWhenVisible { await start() }
        }
        .onDisappear { player?.pause() }
    }

    @ViewBuilder
    private var content: some View {
        if let player {
            VideoPlayer(player: player)
        } else if isFailed {
            Label("Cannot play this video", systemImage: "exclamationmark.circle")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .padding()
        } else {
            ProgressView()
        }
    }

    private func start() async {
        guard player == nil else { return }
        guard !attachmentId.isEmpty, let connection = app.connection else {
            isFailed = true
            return
        }
        do {
            let address = try await connection.shareAddress(attachmentId: attachmentId)
            guard !Task.isCancelled else { return }
            VideoAudioSession.followSilentSwitch()
            player = AVPlayer(url: address)
        } catch {
            if !Task.isCancelled { isFailed = true }
        }
    }
}

/// FeedFileRow is one file on a card, in the system's row style: a symbol for
/// the kind of file, its name on one line cut in the middle so the extension
/// stays visible, its type and size under it, and a chevron. The whole row is
/// a button that opens the file as a conversation opens one it was sent
/// (Quick Look, after the app has read it).
struct FeedFileRow: View {
    let fileName: String
    let fileUrl: String
    let fileSymbolName: String
    /// "PDF, 1.2 MB": the kind of file and its size, whichever is known.
    let detailText: String
    private let onOpen: (@MainActor () async -> Void)?
    @Environment(AppModel.self) private var app
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    /// While the file is read to open, which a large one takes a while to.
    @State private var isOpening = false

    init(media: AgentFeedMedia) {
        var parts: [String] = []
        if !media.fileKindText.isEmpty { parts.append(media.fileKindText) }
        if let fileSize = media.fileSize, fileSize > 0 { parts.append(fileSize.formatted(.byteCount(style: .file))) }
        self.init(fileName: media.fileName, fileUrl: media.fileUrl, fileSymbolName: media.fileSymbolName, detailText: parts.joined(separator: ", "))
    }

    init(fileName: String, fileUrl: String, fileSymbolName: String, detailText: String, onOpen: (@MainActor () async -> Void)? = nil) {
        self.fileName = fileName
        self.fileUrl = fileUrl
        self.fileSymbolName = fileSymbolName
        self.detailText = detailText
        self.onOpen = onOpen
    }

    var body: some View {
        Button {
            guard !isOpening else { return }
            isOpening = true
            Task {
                if let onOpen { await onOpen() } else { await app.preview(fileUrl, name: fileName) }
                isOpening = false
            }
        } label: {
            // At the accessibility sizes the symbol goes above the words, so
            // the name has the row's whole width rather than a column a few
            // letters wide beside it.
            let layout = dynamicTypeSize.isAccessibilitySize
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
                : AnyLayout(HStackLayout(spacing: 12))
            layout {
                Image(systemName: fileSymbolName)
                    .font(.title2)
                    .symbolRenderingMode(.hierarchical)
                    .foregroundStyle(.primary)
                    .frame(minWidth: 28)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    // One line cut in the middle, so the extension stays in
                    // sight; at the accessibility sizes the name wraps
                    // instead, since one line holds only a few words.
                    Text(verbatim: fileName)
                        .font(.body)
                        .foregroundStyle(.primary)
                        .lineLimit(dynamicTypeSize.isAccessibilitySize ? 4 : 1)
                        .truncationMode(.middle)
                    if !detailText.isEmpty {
                        Text(verbatim: detailText)
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                if isOpening {
                    Spacer(minLength: 0)
                    ProgressView()
                } else if !dynamicTypeSize.isAccessibilitySize {
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.right")
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(.tertiary)
                        .accessibilityHidden(true)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .background(Color(.tertiarySystemFill), in: .rect(cornerRadius: 12, style: .continuous))
            .contentShape(.rect(cornerRadius: 12, style: .continuous))
        }
        .buttonStyle(.plain)
        .disabled(fileUrl.isEmpty)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: accessibilityText))
        .accessibilityAddTraits(.isButton)
        .accessibilityHint(Text("Opens the file"))
    }

    /// What VoiceOver says: the name, then the kind and size.
    private var accessibilityText: String {
        detailText.isEmpty ? fileName : "\(fileName), \(detailText)"
    }
}
