import SwiftUI
import TeaNodeKit

@MainActor
@Observable
final class PhotoExport {
    let isSaving: Bool
    private(set) var fraction = 0.0
    @ObservationIgnored var task: Task<Void, Never>?
    @ObservationIgnored private var fractions: [Double]

    init(fileCount: Int, isSaving: Bool) {
        self.isSaving = isSaving
        fractions = Array(repeating: 0, count: fileCount)
    }

    func received(_ progress: Double, at index: Int) {
        guard progress > fractions[index] else { return }
        fractions[index] = progress
        fraction = fractions.reduce(0, +) / Double(fractions.count)
    }
}

extension PhotosModel {
    func cancelExport() {
        photoExport?.task?.cancel()
        photoExport = nil
    }

    func share(_ photos: [Photo], role: String? = nil) {
        export(photos.map { ($0, role) }, saving: nil)
    }

    func saveToPhotos(_ photo: Photo, saving choice: PhoneSave = .original) {
        switch choice {
        case .original: export([(photo, nil)], saving: choice)
        case .edited: export([(photo, "edited")], saving: choice)
        case .livePhoto: export([(photo, "original"), (photo, "liveVideo")], saving: choice)
        }
    }

    private func export(_ files: [(Photo, String?)], saving choice: PhoneSave?) {
        guard photoExport == nil, let first = files.first else { return }
        let transfer = PhotoExport(fileCount: files.count, isSaving: choice != nil)
        photoExport = transfer
        transfer.task = Task { [connection] in
            defer { if photoExport === transfer { photoExport = nil } }
            do {
                let downloads = try await withThrowingTaskGroup(of: (Int, PhotoDownload).self) { group in
                    for (index, file) in files.enumerated() {
                        group.addTask {
                            let download = try await connection.downloadPhotoFile(file.0, role: file.1) { fraction in
                                Task { @MainActor in transfer.received(fraction, at: index) }
                            }
                            return (index, download)
                        }
                    }
                    var ordered = [PhotoDownload?](repeating: nil, count: files.count)
                    for try await (index, download) in group { ordered[index] = download }
                    return ordered.compactMap { $0 }
                }
                try Task.checkCancellation()
                guard AppModel.shared.connection === connection, downloads.count == files.count else { return }
                defer { withExtendedLifetime(downloads) {} }
                switch choice {
                case nil:
                    if !(await ShareSheetPresenter.present(files: downloads)), !Task.isCancelled, AppModel.shared.connection === connection {
                        problemText = String(localized: "The share sheet could not open. Try again.")
                    }
                case .original, .edited:
                    try await PhotoLibrarySaver.save(fileURL: downloads[0].fileURL, isVideo: first.0.isVideo)
                    if choice == .edited {
                        doneText = String(localized: "Saved the edited version to the Photos app")
                    } else {
                        doneText = downloads[0].isOriginal ? String(localized: "Saved to the Photos app") : String(localized: "Saved a smaller copy to the Photos app")
                    }
                case .livePhoto:
                    try await PhotoLibrarySaver.saveLivePhoto(pictureURL: downloads[0].fileURL, videoURL: downloads[1].fileURL)
                    doneText = String(localized: "Saved the Live Photo to the Photos app")
                }
            } catch {
                guard !Task.isCancelled, AppModel.shared.connection === connection else { return }
                problemText = describe(error)
            }
        }
    }
}

struct PhotoShareButton: View {
    let photo: Photo
    let model: PhotosModel

    var body: some View {
        if photo.hasEditedFile || photo.hasLiveVideoFile {
            Menu {
                Button("Share original", systemImage: "square.and.arrow.up") { model.share([photo]) }
                if photo.hasEditedFile {
                    Button("Share edited version", systemImage: "slider.horizontal.3") { model.share([photo], role: "edited") }
                }
                if photo.hasLiveVideoFile {
                    Button("Share Live Photo video", systemImage: "livephoto") { model.share([photo], role: "liveVideo") }
                }
            } label: {
                Label("Share", systemImage: "square.and.arrow.up")
            }
        } else {
            Button("Share", systemImage: "square.and.arrow.up") { model.share([photo]) }
        }
    }
}

extension View {
    func photoExportInset(_ model: PhotosModel) -> some View {
        safeAreaInset(edge: .bottom, spacing: 0) {
            if let transfer = model.photoExport {
                PhotoExportProgress(transfer: transfer, cancel: model.cancelExport)
                    .padding(.horizontal)
                    .glassEffect()
                    .padding(.horizontal)
                    .padding(.bottom, 8)
            }
        }
    }
}

private struct PhotoExportProgress: View {
    let transfer: PhotoExport
    let cancel: () -> Void

    var body: some View {
        HStack {
            ProgressView(value: transfer.fraction)
                .accessibilityLabel(transfer.isSaving ? Text("Saving to the Photos app") : Text("Preparing to share"))
            Text(transfer.fraction, format: .percent.precision(.fractionLength(0)))
                .monospacedDigit()
                .contentTransition(.numericText())
                .fixedSize()
                .accessibilityHidden(true)
            Button("Cancel", systemImage: "xmark.circle.fill", action: cancel)
                .labelStyle(.iconOnly)
                .frame(minWidth: 44, minHeight: 44)
        }
    }
}

#if DEBUG
    #Preview("Share") {
        let transfer = PhotoExport(fileCount: 1, isSaving: false)
        transfer.received(0.42, at: 0)
        return PhotoExportProgress(transfer: transfer, cancel: {}).padding()
    }

    #Preview("Save") {
        let transfer = PhotoExport(fileCount: 1, isSaving: true)
        transfer.received(0.67, at: 0)
        return PhotoExportProgress(transfer: transfer, cancel: {}).padding().preferredColorScheme(.dark)
    }
#endif
