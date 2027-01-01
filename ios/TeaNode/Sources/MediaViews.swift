import AVKit
import QuickLook
import SwiftUI
import TeaNodeKit
import UIKit
import WebKit

extension EnvironmentValues {
    /// The conversation an answer belongs to, through which the pictures it
    /// shows are read.
    @Entry var pictureConversationId: String?
}

/// RemotePicture is a picture the server keeps, read with the app's sign-in;
/// tapping it opens it full screen, to zoom and share, unless the card around
/// it says what a tap does instead.
struct RemotePicture: View {
    let path: String
    var name = "picture.jpg"
    var maxHeight: CGFloat = 360
    /// What a tap does in place of the full-screen view: a card whose picture
    /// opens somewhere better than the lightbox (a photo in the library).
    var onOpen: (() -> Void)?
    /// The path of the file this picture is, when it is a file the person can
    /// share: the full-screen view then shares that file as it is, under its
    /// name, in place of the re-encoded copy of the picture. Nil leaves the
    /// full-screen view sharing the picture it shows.
    var originalFilePath: String?
    /// Optional, so a picture drawn where the app's environment does not
    /// reach shows as missing instead of stopping the app.
    @Environment(AppModel.self) private var app: AppModel?
    @State private var picture: UIImage?
    @State private var isMissing = false

    /// Reads the original file for the share sheet. The full-screen view is
    /// presented from UIKit, outside this view's environment, so the model is
    /// captured here.
    private var originalFileAction: (@MainActor () async -> URL?)? {
        guard let originalFilePath, let app else { return nil }
        let name = name
        return { await app.downloadedFile(originalFilePath, name: name) }
    }

    var body: some View {
        Group {
            if let picture {
                Button {
                    if let onOpen {
                        onOpen()
                    } else {
                        LightboxPresenter.present(picture, name: name, prepareOriginal: originalFileAction)
                    }
                } label: {
                    Image(uiImage: picture)
                        .resizable()
                        .scaledToFit()
                        .frame(maxHeight: maxHeight)
                        .clipShape(.rect(cornerRadius: 12, style: .continuous))
                }
                // Borderless, not plain: in a list a plain button takes the
                // whole row's taps, and a row with other buttons beside the
                // picture opened the picture whatever was tapped.
                .buttonStyle(.borderless)
                .accessibilityLabel(name)
            } else if isMissing {
                Label(name, systemImage: "photo")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            } else {
                ProgressView()
                    .frame(width: 120, height: 90)
            }
        }
        .task(id: path) {
            picture = await app?.picture(path)
            isMissing = picture == nil
        }
    }
}

/// TopViewController finds the view controller that anything shown over the
/// app has to be presented from: the last one of the key window's chain of
/// presented controllers, so that a sheet or cover already open is not
/// presented from underneath, where UIKit would refuse.
@MainActor
enum TopViewController {
    static func find() -> UIViewController? {
        let window = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
            .first(where: \.isKeyWindow)
        var top = window?.rootViewController
        while let presented = top?.presentedViewController, !presented.isBeingDismissed {
            top = presented
        }
        return top
    }
}

/// FilePreviewPresenter shows the file the app model was asked to open
/// (`AppModel.preview`), or why it could not be read. It sits once at the
/// root and presents from the top of the window, as the lightbox does, so
/// every screen that opens a file through the model shows it, a sheet
/// included, with nothing of its own to attach.
struct FilePreviewPresenter: ViewModifier {
    @Environment(AppModel.self) private var app

    func body(content: Content) -> some View {
        content
            .onChange(of: app.previewAddress) { _, address in
                guard let address else { return }
                app.previewAddress = nil
                QuickLookPresenter.present(address)
            }
            .onChange(of: app.previewProblemText) { _, text in
                guard let text else { return }
                app.previewProblemText = nil
                QuickLookPresenter.presentProblem(text)
            }
    }
}

@MainActor
enum QuickLookPresenter {
    /// Opens a file the app has written in Quick Look over whatever is on
    /// screen.
    @MainActor
    static func present(_ address: URL) {
        guard let top = TopViewController.find() else { return }
        top.present(FilePreviewController(address: address), animated: true)
    }

    /// Says why a file could not be opened, over whatever is on screen.
    static func presentProblem(_ text: String) {
        guard let top = TopViewController.find() else { return }
        let alert = UIAlertController(title: String(localized: "Cannot open the file"), message: text, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: String(localized: "OK"), style: .cancel))
        top.present(alert, animated: true)
    }
}

/// FilePreviewController is Quick Look showing one file. It is its own data
/// source, since Quick Look holds the data source weakly.
final class FilePreviewController: QLPreviewController, QLPreviewControllerDataSource {
    private let address: URL

    init(address: URL) {
        self.address = address
        super.init(nibName: nil, bundle: nil)
        dataSource = self
    }

    required init?(coder: NSCoder) {
        nil
    }

    nonisolated func numberOfPreviewItems(in controller: QLPreviewController) -> Int {
        1
    }

    nonisolated func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> QLPreviewItem {
        address as NSURL
    }
}

/// LightboxPresenter shows a picture full screen over whatever is on
/// screen, a sheet included, as Photos does: from the top of the window
/// rather than from the view that was tapped, which inside a list or a
/// sheet had nothing to present from.
@MainActor
enum LightboxPresenter {
    static func present(_ picture: UIImage, name: String, prepareOriginal: (@MainActor () async -> URL?)? = nil) {
        guard let top = TopViewController.find() else { return }
        weak var shown: UIViewController?
        let controller = UIHostingController(
            rootView: PictureLightbox(picture: picture, name: name, prepareOriginal: prepareOriginal) {
                shown?.dismiss(animated: true)
            })
        controller.modalPresentationStyle = .overFullScreen
        controller.modalTransitionStyle = .crossDissolve
        controller.view.backgroundColor = .clear
        shown = controller
        top.present(controller, animated: true)
    }
}

/// PictureLightbox is one picture on black: pinch or double-tap to zoom,
/// drag down or the close button to go back, and share.
struct PictureLightbox: View {
    let picture: UIImage
    let name: String
    /// Reads the original file to share, for a picture that is a file the
    /// server keeps; nil shares the picture on screen.
    var prepareOriginal: (@MainActor () async -> URL?)?
    let onClose: () -> Void
    @State private var isZoomed = false
    @State private var isPreparingShare = false
    @State private var isShareFailed = false
    @State private var draggedDown: CGFloat = 0

    var body: some View {
        ZStack {
            Color.black
                .opacity(1 - min(0.6, Double(abs(draggedDown)) / 400))
                .ignoresSafeArea()
            ZoomablePicture(picture: picture, isZoomed: $isZoomed)
                .ignoresSafeArea()
                .offset(y: draggedDown)
                .gesture(
                    // Down to close, only when not zoomed in: zoomed, a drag
                    // moves around the picture.
                    DragGesture(minimumDistance: 12)
                        .onChanged { value in
                            guard !isZoomed, abs(value.translation.height) > abs(value.translation.width) else { return }
                            draggedDown = value.translation.height
                        }
                        .onEnded { value in
                            guard !isZoomed else { return }
                            if abs(value.predictedEndTranslation.height) > 200 {
                                onClose()
                            } else {
                                withAnimation(.spring(duration: 0.25)) { draggedDown = 0 }
                            }
                        },
                    isEnabled: !isZoomed)
        }
        .overlay(alignment: .top) {
            HStack {
                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.title3.weight(.semibold))
                        .frame(width: 44, height: 44)
                }
                .buttonStyle(.glass)
                .accessibilityLabel("Close")
                Spacer()
                shareControl
            }
            .padding(.horizontal)
            .opacity(draggedDown == 0 ? 1 : 0)
        }
        .statusBarHidden()
        .accessibilityAction(.escape, onClose)
        // The conversation's own alert for a file that cannot be read sits under
        // this full-screen view, so this one says it here.
        .alert("Cannot share the file", isPresented: $isShareFailed) {
            Button("OK", role: .cancel) {}
        } message: {
            Text("The file could not be read. Try again in a moment.")
        }
    }

    private var shareSymbol: some View {
        Image(systemName: "square.and.arrow.up")
            .font(.title3.weight(.semibold))
            .frame(width: 44, height: 44)
    }

    /// Share sends the original file under its own name when the picture is a
    /// file the server keeps, and the picture on screen otherwise.
    @ViewBuilder
    private var shareControl: some View {
        if let prepareOriginal {
            Button {
                Task {
                    isPreparingShare = true
                    let address = await prepareOriginal()
                    isPreparingShare = false
                    if let address {
                        isShareFailed = !(await ShareSheetPresenter.present(address))
                    } else {
                        isShareFailed = true
                    }
                }
            } label: {
                shareSymbol
            }
            .buttonStyle(.glass)
            .disabled(isPreparingShare)
            .accessibilityLabel("Share")
        } else {
            ShareLink(item: Image(uiImage: picture), preview: SharePreview(name, image: Image(uiImage: picture))) {
                shareSymbol
            }
            .buttonStyle(.glass)
            .accessibilityLabel("Share")
        }
    }
}

/// ZoomablePicture is a picture in UIKit's zooming scroll view: pinch and
/// double-tap zoom, and a drag pans while zoomed. SwiftUI has no zooming
/// container of its own.
struct ZoomablePicture: UIViewRepresentable {
    let picture: UIImage
    @Binding var isZoomed: Bool
    /// Whether this picture is the one on screen. A picture that stops being it
    /// (the person paged to another) goes back to its whole size, so that it is
    /// not still zoomed when it is paged back to.
    var isCurrent = true
    /// What a single tap does, such as hiding the bars around the picture. A
    /// double tap zooms instead, and does not count as one.
    var onSingleTap: (() -> Void)?

    func makeUIView(context: Context) -> UIScrollView {
        let scrollView = UIScrollView()
        scrollView.delegate = context.coordinator
        scrollView.minimumZoomScale = 1
        scrollView.maximumZoomScale = 5
        scrollView.showsHorizontalScrollIndicator = false
        scrollView.showsVerticalScrollIndicator = false
        scrollView.contentInsetAdjustmentBehavior = .never
        scrollView.backgroundColor = .clear
        let imageView = UIImageView(image: picture)
        imageView.contentMode = .scaleAspectFit
        imageView.isUserInteractionEnabled = true
        imageView.translatesAutoresizingMaskIntoConstraints = false
        scrollView.addSubview(imageView)
        NSLayoutConstraint.activate([
            imageView.widthAnchor.constraint(equalTo: scrollView.frameLayoutGuide.widthAnchor),
            imageView.heightAnchor.constraint(equalTo: scrollView.frameLayoutGuide.heightAnchor),
            imageView.leadingAnchor.constraint(equalTo: scrollView.contentLayoutGuide.leadingAnchor),
            imageView.trailingAnchor.constraint(equalTo: scrollView.contentLayoutGuide.trailingAnchor),
            imageView.topAnchor.constraint(equalTo: scrollView.contentLayoutGuide.topAnchor),
            imageView.bottomAnchor.constraint(equalTo: scrollView.contentLayoutGuide.bottomAnchor),
        ])
        context.coordinator.imageView = imageView
        let doubleTap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.zoomOnDoubleTap(_:)))
        doubleTap.numberOfTapsRequired = 2
        scrollView.addGestureRecognizer(doubleTap)
        let singleTap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.tapOnce(_:)))
        singleTap.numberOfTapsRequired = 1
        singleTap.require(toFail: doubleTap)
        scrollView.addGestureRecognizer(singleTap)
        return scrollView
    }

    func updateUIView(_ scrollView: UIScrollView, context: Context) {
        // The coordinator was made with the binding of the first update. A page
        // built while it was not the current one was given a binding that does
        // nothing, and would keep it: a zoomed photo then pages instead of
        // panning. Every update hands it the binding as it is now.
        context.coordinator.isZoomed = $isZoomed
        context.coordinator.onSingleTap = onSingleTap
        if !isCurrent, scrollView.zoomScale > 1 {
            scrollView.setZoomScale(1, animated: false)
        }
    }

    func makeCoordinator() -> Coordinator {
        Coordinator(isZoomed: $isZoomed, onSingleTap: onSingleTap)
    }

    @MainActor
    final class Coordinator: NSObject, UIScrollViewDelegate {
        var isZoomed: Binding<Bool>
        var onSingleTap: (() -> Void)?
        weak var imageView: UIImageView?

        init(isZoomed: Binding<Bool>, onSingleTap: (() -> Void)?) {
            self.isZoomed = isZoomed
            self.onSingleTap = onSingleTap
        }

        @objc func tapOnce(_ recognizer: UITapGestureRecognizer) {
            onSingleTap?()
        }

        func viewForZooming(in scrollView: UIScrollView) -> UIView? { imageView }

        func scrollViewDidZoom(_ scrollView: UIScrollView) {
            let isNowZoomed = scrollView.zoomScale > 1.01
            if isZoomed.wrappedValue != isNowZoomed { isZoomed.wrappedValue = isNowZoomed }
        }

        @objc func zoomOnDoubleTap(_ recognizer: UITapGestureRecognizer) {
            guard let scrollView = recognizer.view as? UIScrollView, let imageView else { return }
            if scrollView.zoomScale > 1.01 {
                scrollView.setZoomScale(1, animated: true)
            } else {
                let point = recognizer.location(in: imageView)
                let size = CGSize(width: scrollView.bounds.width / 2.5, height: scrollView.bounds.height / 2.5)
                scrollView.zoom(to: CGRect(origin: CGPoint(x: point.x - size.width / 2, y: point.y - size.height / 2), size: size), animated: true)
            }
        }
    }
}

/// AttachmentView is a file the person sent with a message: a picture as a
/// thumbnail, anything else as its name and size; a tap opens it.
struct AttachmentView: View {
    let attachment: AgentAttachment
    @Environment(AppModel.self) private var app
    @Environment(\.messagePresenter) private var presenter

    private var path: String { "/api/v1/agent/attachments/\(attachment.id)" }

    private var openButton: some View {
        Button {
            Task { await app.preview(path, name: attachment.name) }
        } label: {
            Label("Open", systemImage: "arrow.up.forward.app")
        }
    }

    /// Offered for a sound or a video when the person has recordings.
    @ViewBuilder
    private var saveAsRecordingButton: some View {
        if app.account?.cachedRecordingUserId != nil,
            attachment.contentType.hasPrefix("audio/") || attachment.contentType.hasPrefix("video/")
        {
            Button { presenter?.present(.recordingImport(attachment)) } label: { Label("Save as recording", systemImage: "waveform") }
        }
    }

    var body: some View {
        if attachment.isRemoved == true {
            // The message is kept and its file went with the account.
            Label("A file that was removed with the account", systemImage: "paperclip")
                .font(.footnote)
                .foregroundStyle(.secondary)
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(Color(.tertiarySystemFill), in: .capsule)
        } else if attachment.contentType.hasPrefix("image/") {
            RemotePicture(path: path, name: attachment.name, maxHeight: 160)
                .frame(maxWidth: 200)
        } else {
            Button {
                Task { await app.preview(path, name: attachment.name) }
            } label: {
                Label {
                    Text(verbatim: "\(attachment.name) · \(attachment.size.formatted(.byteCount(style: .file)))")
                } icon: {
                    Image(systemName: "paperclip")
                }
                .font(.footnote)
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(Color(.tertiarySystemFill), in: .capsule)
            }
            .buttonStyle(.plain)
            .contextMenu {
                openButton
                saveAsRecordingButton
            }
            .accessibilityActions {
                saveAsRecordingButton
            }
        }
    }
}

/// FileCard is a file the agent handed over: a picture, a video or a sound to
/// play, or any other file to open. The card is the file's name and size, the
/// file and its caption, and no buttons: a tap on the picture (or on the card
/// of a file with nothing to look at) opens it, and everything else it offers
/// is in the long-press menu, which VoiceOver reaches as the header's actions.
struct FileCard: View {
    let file: AgentFile
    @Environment(AppModel.self) private var app
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.messagePresenter) private var presenter
    /// The photo made of this file once the person kept it in their library.
    @State private var savedPhotoId: String?
    @State private var isSavingToLibrary = false
    /// The picture, once read, which is what Copy hands on and what the menu's
    /// preview shows. The picture inside the card asks the app for the same
    /// one, and the app downloads it once for both.
    @State private var loadedPicture: UIImage?

    /// The photo this file is: the one the photo tool showed, or the copy the
    /// person just kept.
    private var photoId: String? { file.photoId ?? savedPhotoId }

    /// Whether the file is a picture or video that can be kept as a photo.
    private var canBeKept: Bool { photoId == nil && (file.isImage || file.isVideo) && !file.isArtifact && app.isPhotosOffered }

    /// Whether a tap anywhere on the card opens the file: when there is no
    /// picture to tap and no player whose controls the tap would take.
    private var isCardOpenedByTap: Bool { !file.isImage && !file.isVideo && !file.isAudio }

    /// The file's name, and its size when the server says it. The name is cut in the middle when
    /// it does not fit, so that the extension stays visible; it is never wrapped, since a name
    /// is broken at its own hyphens and dots into pieces that read as separate words. At the
    /// accessibility sizes the size goes on a line of its own, so that it does not take the
    /// name's width.
    private var header: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 6))
        let sizeText = file.size.formatted(.byteCount(style: .file))
        return layout {
            CardHeader(systemImage: "paperclip", title: file.name)
                .lineLimit(1)
                .truncationMode(.middle)
            if file.size > 0 {
                Text(verbatim: dynamicTypeSize.isAccessibilitySize ? sizeText : "· \(sizeText)")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .fixedSize()
            }
            if isCardOpenedByTap, !dynamicTypeSize.isAccessibilitySize {
                // A card that is a button as a whole says so, as a row that opens something does.
                Spacer(minLength: 0)
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.tertiary)
                    .accessibilityHidden(true)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityActions { menuItems }
    }

    /// What a tap on the picture does. A picture that is not in the library opens in
    /// the full-screen view at once, from the bytes already read (nil leaves that to
    /// the picture); the menu's Open is the one that reads the file again for Quick
    /// Look. A photo opens in the photo viewer.
    private var pictureOpenAction: (() -> Void)? {
        guard photoId != nil else { return nil }
        return { openMainFile() }
    }

    /// What a tap on the picture, or on a card with nothing else to tap, does.
    private func openMainFile() {
        if let photoId {
            // A photo the agent showed opens in the app's photo viewer, where
            // it can be favorited, saved or shared.
            presenter?.present(.agentPhoto(photoId: photoId))
        } else {
            Task { await app.preview(file.path, name: file.name) }
        }
    }

    /// The main action, which is the first row of the menu.
    private var openButton: some View {
        Button(action: openMainFile) {
            if photoId != nil {
                Label("Open in Photos", systemImage: "photo.on.rectangle")
            } else {
                Label("Open", systemImage: "arrow.up.forward.app")
            }
        }
    }

    /// Keeps the picture or video as a photo in TeaNode's library, when that is offered.
    @ViewBuilder
    private var keepButton: some View {
        if canBeKept {
            Button {
                Task { await keepInLibrary() }
            } label: {
                Label("Save to my library", systemImage: "photo.badge.plus")
            }
            .disabled(isSavingToLibrary)
        }
    }

    /// Shares the file itself under its own name, whatever kind of file it is.
    /// A ShareLink given the picture would send a re-encoded copy with no
    /// name, and one given the file's address would need the file read on
    /// every appearance of the card, so the file is read when Share is chosen
    /// and the share sheet is opened then. The same button serves the menu and
    /// VoiceOver.
    private var shareButton: some View {
        Button {
            Task {
                if let address = await app.downloadedFile(file.path, name: file.name) {
                    if !(await ShareSheetPresenter.present(address)) {
                        app.previewProblemText = String(localized: "The share sheet could not open. Try again.")
                    }
                }
            }
        } label: {
            Label("Share", systemImage: "square.and.arrow.up")
        }
    }

    @ViewBuilder
    private var copyButton: some View {
        if let loadedPicture {
            Button {
                UIPasteboard.general.image = loadedPicture
            } label: {
                Label("Copy", systemImage: "doc.on.doc")
            }
        }
    }

    /// The long-press menu, the main action first. VoiceOver gets the same
    /// list as its actions, since it cannot long press a menu open.
    @ViewBuilder
    private var menuItems: some View {
        openButton
        keepButton
        shareButton
        copyButton
    }

    private var card: some View {
        // The cards' shared surface, as wide as the other cards in the conversation.
        CardSurface {
            VStack(alignment: .leading, spacing: 12) {
                header
                if file.isImage {
                    RemotePicture(path: file.path, name: file.name, onOpen: pictureOpenAction, originalFilePath: file.path)
                } else if file.isVideo || file.isAudio {
                    AttachmentPlayer(attachmentId: file.attachmentId, name: file.name, isAudio: file.isAudio, startsWhenVisible: true)
                }
                if !file.caption.isEmpty {
                    Text(file.caption)
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .overlay(alignment: .topTrailing) {
            if isSavingToLibrary {
                ProgressView().padding(16)
            }
        }
    }

    /// The card, a button as a whole when it has nothing else to tap.
    @ViewBuilder
    private var tappableCard: some View {
        if isCardOpenedByTap {
            Button(action: openMainFile) { card }
                .buttonStyle(.plain)
        } else {
            card
        }
    }

    /// The card with its long-press menu; a picture's menu shows the picture
    /// itself as its preview.
    @ViewBuilder
    private var cardWithMenu: some View {
        if file.isImage {
            tappableCard.contextMenu {
                menuItems
            } preview: {
                if let loadedPicture {
                    Image(uiImage: loadedPicture)
                        .resizable()
                        .scaledToFit()
                } else {
                    ProgressView().padding()
                }
            }
        } else {
            tappableCard.contextMenu { menuItems }
        }
    }

    var body: some View {
        cardWithMenu
            .sensoryFeedback(.success, trigger: savedPhotoId)
            .task(id: file.attachmentId) {
                if file.isImage {
                    loadedPicture = await app.picture(file.path)
                }
            }
    }
}

/// ShareSheetPresenter opens the system's share sheet from the top of the
/// window, for the places where an accessibility action has to share and a
/// ShareLink cannot be run from code.
@MainActor
enum ShareSheetPresenter {
    static func present(_ item: Any) async -> Bool {
        await present(items: [item], keeping: [])
    }

    static func present(files: [PhotoDownload]) async -> Bool {
        await present(items: files.map(\.fileURL), keeping: files)
    }

    private static func present(items: [Any], keeping files: [PhotoDownload]) async -> Bool {
        let connection = AppModel.shared.connection
        let deadline = ContinuousClock.now + .seconds(1)
        // A cached file can be ready while the menu that requested it is still closing.
        while TopViewController.find()?.presentedViewController?.isBeingDismissed == true, ContinuousClock.now < deadline {
            do { try await Task.sleep(for: .milliseconds(20)) } catch { return false }
        }
        guard let top = TopViewController.find(), top.presentedViewController == nil,
              connection === AppModel.shared.connection, !Task.isCancelled else { return false }
        let controller = UIActivityViewController(activityItems: items, applicationActivities: nil)
        controller.completionWithItemsHandler = { _, _, _, _ in withExtendedLifetime(files) {} }
        // An iPad shows the sheet as a popover, which needs somewhere to point.
        controller.popoverPresentationController?.sourceView = top.view
        controller.popoverPresentationController?.sourceRect = CGRect(x: top.view.bounds.midX, y: top.view.bounds.midY, width: 0, height: 0)
        // No arrow: the point is the middle of the window, not a control.
        controller.popoverPresentationController?.permittedArrowDirections = []
        top.present(controller, animated: true)
        // UIKit can attach the activity controller on the next run loop.
        if top.presentedViewController == nil { try? await Task.sleep(for: .milliseconds(100)) }
        return top.presentedViewController != nil
    }
}

extension FileCard {
    /// Keeps the file as a photo of the person's own library.
    fileprivate func keepInLibrary() async {
        guard let connection = app.connection else { return }
        isSavingToLibrary = true
        defer { isSavingToLibrary = false }
        do {
            savedPhotoId = try await connection.savePhotoFromAttachment(file.attachmentId).id
        } catch {
            presenter?.present(.savingProblem(app.describe(error)))
        }
    }
}

/// AgentPhotoViewer opens one photo the agent showed in a conversation in the
/// app's photo viewer. The photo is not in any list the Photos screens have
/// read, so it has a model of its own holding just that photo.
struct AgentPhotoViewer: View {
    let photoId: String
    @State private var model: PhotosModel
    @State private var readiness = Readiness.reading
    @Environment(\.dismiss) private var dismiss

    private enum Readiness { case reading, ready, failed(String) }

    init(photoId: String, connection: Connection) {
        self.photoId = photoId
        _model = State(initialValue: PhotosModel(connection: connection))
    }

    var body: some View {
        switch readiness {
        case .ready:
            PhotoViewer(model: model, listKey: .library, openedPhotoId: photoId, canShowNearby: false)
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

    private func read() async {
        do {
            let detail = try await model.connection.photoDetail(photoId)
            model.hold([detail.photo], as: .library)
            readiness = .ready
        } catch {
            readiness = .failed(error.localizedDescription)
        }
    }
}

/// ArtifactCard is something the agent made: a page, a picture drawn in SVG,
/// or a Markdown document, shown in place. Its name opens it whole on a tap,
/// and so does a document shown in place; a page that is running keeps its
/// taps for itself. That and what else it offers are in the long-press menu
/// too, which VoiceOver reaches as the name's actions. A long press on a page
/// that is running is the page's own, so the name is where the menu is sure
/// to open.
struct ArtifactCard: View {
    let file: AgentFile
    @Environment(AppModel.self) private var app
    @Environment(\.colorScheme) private var colorScheme
    @State private var address: URL?
    @State private var markdown: String?
    @Environment(\.messagePresenter) private var presenter

    /// Opens the artifact: the conversation shows it (MessagePresentations).
    private func open() {
        presenter?.present(.artifact(name: file.name, markdown: markdown, address: address))
    }

    private var isReady: Bool { address != nil || markdown != nil }

    private var openButton: some View {
        Button {
            open()
        } label: {
            Label("Open", systemImage: "arrow.up.forward.app")
        }
        .disabled(!isReady)
    }

    /// Copy and Share are for a document, whose words can go elsewhere; a
    /// page or a drawing has no text to hand on.
    @ViewBuilder
    private var copyButton: some View {
        if let markdown {
            Button {
                UIPasteboard.general.string = markdown
            } label: {
                Label("Copy", systemImage: "doc.on.doc")
            }
        }
    }

    var body: some View {
        AgentBubble {
            VStack(alignment: .leading, spacing: 8) {
                Button {
                    open()
                } label: {
                    HStack(spacing: 6) {
                        Label(file.name.isEmpty ? String(localized: "Untitled") : file.name, systemImage: "sparkles")
                            .font(.subheadline.bold())
                            .lineLimit(1)
                        Spacer(minLength: 8)
                        Image(systemName: "chevron.right")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(.tertiary)
                            .accessibilityHidden(true)
                    }
                    .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .disabled(!isReady)
                .accessibilityActions {
                    openButton
                    if let markdown {
                        Button {
                            Task { _ = await ShareSheetPresenter.present(markdown) }
                        } label: {
                            Label("Share", systemImage: "square.and.arrow.up")
                        }
                    }
                    copyButton
                }
                Group {
                    if let markdown {
                        // A document has nothing else to tap, so a tap on it opens it like the
                        // name does. A page or drawing below is not given this: it runs, and a
                        // tap on it belongs to the page (its buttons and links).
                        ScrollView { MarkdownView(text: markdown) }
                            .onTapGesture { open() }
                    } else if let address {
                        ArtifactWebView(address: address)
                    } else {
                        ProgressView().frame(maxWidth: .infinity)
                    }
                }
                .frame(height: 320)
                .clipShape(.rect(cornerRadius: 12, style: .continuous))
            }
        }
        .contextMenu {
            openButton
            if let markdown {
                ShareLink(item: markdown) {
                    Label("Share", systemImage: "square.and.arrow.up")
                }
            }
            copyButton
        }
        .task(id: "\(file.attachmentId)-\(colorScheme == .dark)") {
            guard let connection = app.connection else { return }
            if file.artifactKind == "markdown" {
                if let data = try? await connection.download(file.path) {
                    markdown = String(decoding: data, as: UTF8.self)
                }
                return
            }
            // The page runs in a web view that has no sign-in: it is given an
            // address that opens without one, and the theme to draw in.
            if let shared = try? await connection.shareAddress(attachmentId: file.attachmentId),
                var components = URLComponents(url: shared, resolvingAgainstBaseURL: false)
            {
                components.fragment = "theme=\(colorScheme == .dark ? "dark" : "light")"
                address = components.url
            }
        }
    }
}

/// ToolFiles are the files and artifacts a tool line handed over, shown
/// whether or not tool calls are.
struct ToolFiles: View {
    let line: TranscriptLine

    var body: some View {
        ForEach(AgentFile.of(toolResult: line.text, tool: line.detail), id: \.attachmentId) { file in
            if file.isArtifact {
                ArtifactCard(file: file)
            } else {
                FileCard(file: file)
            }
        }
    }
}

/// PendingFileChip is a file waiting in the composer: the picture, or the
/// file's name, with a way to take it back out.
struct PendingFileChip: View {
    let file: PendingFile
    /// On its way to the server, with the message being sent.
    var isUploading = false
    /// On the server, while the rest of the message's files are sent.
    var isUploaded = false
    let onRemove: () -> Void

    var body: some View {
        Group {
            if let preview = file.preview {
                Image(uiImage: preview)
                    .resizable()
                    .scaledToFill()
                    .frame(width: 56, height: 56)
                    .clipShape(.rect(cornerRadius: 10, style: .continuous))
            } else {
                Label(file.name, systemImage: "paperclip")
                    .font(.caption)
                    .lineLimit(1)
                    .frame(maxWidth: 160, minHeight: 56)
                    .padding(.horizontal, 8)
                    .background(Color(.tertiarySystemFill), in: .rect(cornerRadius: 10, style: .continuous))
            }
        }
        .overlay {
            if isUploading {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(.black.opacity(isUploaded ? 0.15 : 0.35))
                Group {
                    if isUploaded {
                        Image(systemName: "checkmark.circle.fill")
                            .font(.title3)
                            .foregroundStyle(.white)
                            .accessibilityLabel("Sent")
                    } else {
                        ProgressView()
                            .tint(.white)
                            .accessibilityLabel("Sending…")
                    }
                }
            }
        }
        .overlay(alignment: .topTrailing) {
            if !isUploading {
                Button(action: onRemove) {
                    Image(systemName: "xmark.circle.fill")
                        .symbolRenderingMode(.hierarchical)
                }
                .accessibilityLabel("Remove")
            }
        }
        .animation(.default, value: isUploaded)
    }
}

/// LoadingFileChip holds a picture's place while it is read from the photo
/// library, which can take a while for one kept in iCloud.
struct LoadingFileChip: View {
    var body: some View {
        RoundedRectangle(cornerRadius: 10, style: .continuous)
            .fill(Color(.tertiarySystemFill))
            .frame(width: 56, height: 56)
            .overlay { ProgressView() }
            .accessibilityLabel("Adding a picture…")
    }
}

/// CameraPicker takes a picture with the camera when isPresented turns true,
/// asking for the camera first, and saying how to allow it when it was
/// refused. SwiftUI has no camera of its own, so UIKit's is presented from
/// the top of the window: a SwiftUI cover asked for from a menu's button,
/// while the menu was still closing, did not open.
struct CameraPicker: ViewModifier {
    @Binding var isPresented: Bool
    let onPicture: (UIImage) -> Void
    @State private var isShowingNoAccess = false
    @Environment(\.openURL) private var openURL

    func body(content: Content) -> some View {
        content
            .onChange(of: isPresented) { _, isAsked in
                guard isAsked else { return }
                isPresented = false
                Task { await open() }
            }
            .alert("TeaNode cannot use the camera", isPresented: $isShowingNoAccess) {
                Button("Open Settings") {
                    if let address = URL(string: UIApplication.openSettingsURLString) { openURL(address) }
                }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Allow the camera for TeaNode in Settings to take a picture.")
            }
    }

    private func open() async {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized:
            break
        case .notDetermined:
            guard await AVCaptureDevice.requestAccess(for: .video) else { return }
        default:
            isShowingNoAccess = true
            return
        }
        // The menu that asked closes first; a presentation started while it
        // closes is dropped.
        try? await Task.sleep(for: .milliseconds(350))
        CameraPresenter.present(onPicture: onPicture)
    }
}

extension View {
    /// Takes a picture with the camera when isPresented turns true.
    func cameraPicker(isPresented: Binding<Bool>, onPicture: @escaping (UIImage) -> Void) -> some View {
        modifier(CameraPicker(isPresented: isPresented, onPicture: onPicture))
    }
}

/// CameraPresenter shows UIKit's camera over whatever is on screen, and keeps
/// its delegate while it is open.
@MainActor
enum CameraPresenter {
    private static var delegate: Delegate?

    static func present(onPicture: @escaping (UIImage) -> Void) {
        guard UIImagePickerController.isSourceTypeAvailable(.camera), let top = TopViewController.find() else { return }
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.modalPresentationStyle = .fullScreen
        let delegate = Delegate(onPicture: onPicture)
        Self.delegate = delegate
        picker.delegate = delegate
        top.present(picker, animated: true)
    }

    @MainActor
    final class Delegate: NSObject, @preconcurrency UIImagePickerControllerDelegate, @preconcurrency UINavigationControllerDelegate {
        let onPicture: (UIImage) -> Void

        init(onPicture: @escaping (UIImage) -> Void) {
            self.onPicture = onPicture
        }

        func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            if let picture = info[.originalImage] as? UIImage {
                onPicture(picture)
            }
            picker.dismiss(animated: true)
            CameraPresenter.delegate = nil
        }

        func imagePickerControllerDidCancel(_ picker: UIImagePickerController) {
            picker.dismiss(animated: true)
            CameraPresenter.delegate = nil
        }
    }
}

/// ArtifactWebView shows a page the agent made. Its scripts run, as on the
/// dashboard, but it stays on its own page: anything it tries to load in
/// its place is refused, as the dashboard's frame rules refuse it, and a
/// link the person taps opens in Safari. A page written from a mail it read
/// could otherwise send itself, and what it shows, somewhere else.
struct ArtifactWebView: UIViewRepresentable {
    let address: URL

    func makeCoordinator() -> Coordinator { Coordinator(address: address) }

    func makeUIView(context: Context) -> WKWebView {
        let view = WKWebView(frame: .zero, configuration: WKWebViewConfiguration())
        view.navigationDelegate = context.coordinator
        view.load(URLRequest(url: address))
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {}

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate {
        let address: URL

        init(address: URL) {
            self.address = address
        }

        func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction) async -> WKNavigationActionPolicy {
            guard let target = navigationAction.request.url else { return .cancel }
            // The page itself, and frames inside it from the same server.
            if isSamePage(target) { return .allow }
            if navigationAction.targetFrame?.isMainFrame == false, target.host() == address.host(), target.scheme == address.scheme {
                return .allow
            }
            if navigationAction.navigationType == .linkActivated, let scheme = target.scheme?.lowercased(), scheme == "https" || scheme == "http" {
                await UIApplication.shared.open(target)
            }
            return .cancel
        }

        private func isSamePage(_ target: URL) -> Bool {
            var asked = URLComponents(url: target, resolvingAgainstBaseURL: false)
            var shown = URLComponents(url: address, resolvingAgainstBaseURL: false)
            asked?.fragment = nil
            shown?.fragment = nil
            return asked?.url == shown?.url
        }
    }
}

/// AnswerPicture is a picture an answer shows. It is read through the
/// server, which fetches only what a tool showed the agent in this
/// conversation; one that cannot be read is shown as its link.
struct AnswerPicture: View {
    let alt: String
    let address: String
    let link: String?
    @Environment(\.pictureConversationId) private var conversationId
    @Environment(\.openURL) private var openURL

    var body: some View {
        if let conversationId, address.lowercased().hasPrefix("http") {
            VStack(alignment: .leading, spacing: 4) {
                RemotePicture(path: Connection.picturePath(conversationId: conversationId, address: address), name: alt.isEmpty ? "picture" : alt, maxHeight: 240)
                if let link, let target = URL(string: link) {
                    Button(alt.isEmpty ? link : alt) { openURL(target) }
                        .font(.footnote)
                        .buttonStyle(.borderless)
                }
            }
        } else if let target = URL(string: link ?? address) {
            Button(alt.isEmpty ? address : alt) { openURL(target) }
                .buttonStyle(.borderless)
        }
    }
}
