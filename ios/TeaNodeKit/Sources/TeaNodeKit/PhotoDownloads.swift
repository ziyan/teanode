import Foundation

/// One per signed-in connection. Each caller owns its wait, even when the network task is shared.
actor PhotoDownloads {
    struct Key: Hashable, Sendable {
        let photoId: String
        let role: String
        let version: String
    }

    typealias Progress = @Sendable (Double) -> Void
    typealias Fetch = @Sendable (@escaping Progress) async throws -> PhotoDownload

    private struct Caller {
        let continuation: CheckedContinuation<PhotoDownload, Error>
        let progress: Progress
    }

    private struct Request {
        let id = UUID()
        let fetch: Fetch
        var callers: [UUID: Caller] = [:]
        var task: Task<Void, Never>?
        var fraction = 0.0
    }

    private struct Cached {
        let download: PhotoDownload
        let expires: ContinuousClock.Instant
    }

    private let lifetime: Duration
    private var completed: [Key: Cached] = [:]
    private var requests: [Key: Request] = [:]
    private var queue: [Key] = []
    private var activeCount = 0
    private var isSignedOut = false

    init(lifetime: Duration = .seconds(PhotoTemporaryFiles.shareGraceSeconds)) {
        self.lifetime = lifetime
    }

    func file(_ key: Key, progress: @escaping Progress, fetch: @escaping Fetch) async throws -> PhotoDownload {
        try Task.checkCancellation()
        guard !isSignedOut else { throw TeaNodeError.signedOut }
        if let kept = completed[key], kept.expires > .now, FileManager.default.fileExists(atPath: kept.download.fileURL.path) {
            progress(1)
            return kept.download
        }
        completed[key] = nil
        let callerId = UUID()
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { continuation in
                if requests[key] == nil {
                    requests[key] = Request(fetch: fetch)
                    queue.append(key)
                }
                requests[key]?.callers[callerId] = Caller(continuation: continuation, progress: progress)
                progress(requests[key]?.fraction ?? 0)
                startWaiting()
            }
        } onCancel: {
            Task { await self.cancel(key, callerId: callerId) }
        }
    }

    private func startWaiting() {
        while activeCount < 2, !queue.isEmpty {
            let key = queue.removeFirst()
            guard let request = requests[key], request.task == nil else { continue }
            activeCount += 1
            let requestId = request.id
            requests[key]?.task = Task { [fetch = request.fetch] in
                do {
                    try Task.checkCancellation()
                    let download = try await fetch { fraction in
                        Task { await self.report(key, requestId: requestId, fraction: fraction) }
                    }
                    finish(key, requestId: requestId, outcome: .success(download))
                } catch {
                    finish(key, requestId: requestId, outcome: .failure(error))
                }
            }
        }
    }

    private func report(_ key: Key, requestId: UUID, fraction: Double) {
        guard let request = requests[key], request.id == requestId, fraction > request.fraction else { return }
        requests[key]?.fraction = fraction
        for caller in request.callers.values { caller.progress(fraction) }
    }

    private func finish(_ key: Key, requestId: UUID, outcome: Result<PhotoDownload, Error>) {
        activeCount -= 1
        defer { startWaiting() }
        guard let request = requests[key], request.id == requestId else {
            if case .success(let file) = outcome { file.remove() }
            return
        }
        requests[key] = nil
        if case .success(let file) = outcome {
            let expires = ContinuousClock.now + lifetime
            completed[key] = Cached(download: file, expires: expires)
            Task { [weak self] in
                try? await Task.sleep(until: expires, clock: .continuous)
                await self?.expire(key, expires: expires)
            }
        }
        for caller in request.callers.values {
            if case .success = outcome { caller.progress(1) }
            caller.continuation.resume(with: outcome)
        }
    }

    private func expire(_ key: Key, expires: ContinuousClock.Instant) {
        if completed[key]?.expires == expires { completed[key] = nil }
    }

    private func cancel(_ key: Key, callerId: UUID) {
        guard let caller = requests[key]?.callers.removeValue(forKey: callerId) else { return }
        caller.continuation.resume(throwing: CancellationError())
        if requests[key]?.callers.isEmpty == true {
            requests.removeValue(forKey: key)?.task?.cancel()
            queue.removeAll { $0 == key }
        }
    }

    func signOut() {
        isSignedOut = true
        for request in requests.values {
            request.task?.cancel()
            for caller in request.callers.values { caller.continuation.resume(throwing: TeaNodeError.signedOut) }
        }
        requests.removeAll()
        queue.removeAll()
        for kept in completed.values { kept.download.remove() }
        completed.removeAll()
    }
}
