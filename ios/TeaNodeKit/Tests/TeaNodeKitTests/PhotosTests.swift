import Foundation
#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif
import XCTest

@testable import TeaNodeKit

final class PhotosTests: XCTestCase {
    private func photoJSON(
        id: String, kind: String = "picture", takenAt: String? = nil, offsetMinutes: Int? = nil, createdAt: String = "2026-03-01T00:00:00Z",
        durationMS: Int = 0, smallPreviewUrl: String = "", largePreviewUrl: String = "", placeName: String = "", trashedAt: String? = nil
    ) -> String {
        let trashedAt = trashedAt.map { #""\#($0)""# } ?? "null"
        let takenAt = takenAt.map { #""\#($0)""# } ?? "null"
        let offset = offsetMinutes.map { String($0) } ?? "null"
        return #"{"id":"\#(id)","createdAt":"\#(createdAt)","photoKind":"\#(kind)","takenAt":\#(takenAt),"takenAtOffsetMinutes":\#(offset),"widthPixels":3024,"heightPixels":4032,"durationMS":\#(durationMS),"latitude":null,"longitude":null,"placeName":"\#(placeName)","cameraMake":"","cameraModel":"","originalFilename":"IMG_0001.HEIC","isFavorite":false,"isScreenshot":false,"photoProcessingState":"ready","trashedAt":\#(trashedAt),"smallPreviewUrl":"\#(smallPreviewUrl)","largePreviewUrl":"\#(largePreviewUrl)","videoPreviewUrl":""}"#
    }

    private func photo(
        _ id: String, kind: String = "picture", takenAt: String? = nil, offsetMinutes: Int? = nil, createdAt: String = "2026-03-01T00:00:00Z",
        placeName: String = "", trashedAt: String? = nil
    ) throws -> Photo {
        try JSONDecoder().decode(
            Photo.self,
            from: Data(
                photoJSON(id: id, kind: kind, takenAt: takenAt, offsetMinutes: offsetMinutes, createdAt: createdAt, placeName: placeName, trashedAt: trashedAt).utf8))
    }

    private let losAngeles = TimeZone(identifier: "America/Los_Angeles")!
    private let tokyo = TimeZone(identifier: "Asia/Tokyo")!

    private func connection(answering body: String) throws -> (Connection, FakeServer) {
        let fake = FakeServer { _ in (200, body) }
        let account = Account(server: try ServerAddress(parsing: "assistant.example.com"), clientId: "test-client", accessToken: "tnt_test", refreshToken: "", expiresAt: Date().addingTimeInterval(3600), username: "test-owner")
        return (Connection(account: account, transport: fake), fake)
    }

    func testAListAnswerIsDecoded() async throws {
        let answer =
            #"{"data":{"ListPhotos":["# + photoJSON(id: "p1", kind: "video", takenAt: "2026-03-10T08:00:00.123456789Z", offsetMinutes: 540, durationMS: 83_000, smallPreviewUrl: "/api/v1/photos/p1/previews/small?v=1") + "]}}"
        let (connection, fake) = try connection(answering: answer)
        let photos = try await connection.photos(in: PhotoListQuery(collection: .favorites), offset: 200)
        XCTAssertEqual(photos.map(\.id), ["p1"])
        XCTAssertTrue(photos[0].isVideo)
        XCTAssertEqual(photos[0].durationMS, 83_000)
        XCTAssertEqual(photos[0].takenAtOffsetMinutes, 540)
        XCTAssertNil(photos[0].latitude)
        XCTAssertEqual(photos[0].gridPreviewPath, "/api/v1/photos/p1/previews/small?v=1")
        // Only the small preview is made so far, so the viewer starts from it.
        XCTAssertEqual(photos[0].viewerPreviewPath, "/api/v1/photos/p1/previews/small?v=1")
        let body = try XCTUnwrap(fake.sent.first?.httpBody)
        let sent = try XCTUnwrap(JSONSerialization.jsonObject(with: body) as? [String: Any])
        let variables = try XCTUnwrap(sent["variables"] as? [String: Any])
        XCTAssertEqual(variables["offset"] as? Int, 200)
        XCTAssertNil(variables["beforePhotoId"])
        XCTAssertEqual(variables["isFavorite"] as? Bool, true)
        XCTAssertEqual(variables["pageSize"] as? Int, PhotoPaging.pageSize)
        XCTAssertNil(variables["isTrashed"])
    }

    func testTheTrashAsksForTrashedPhotosOnly() async throws {
        let (connection, fake) = try connection(answering: #"{"data":{"ListPhotos":[]}}"#)
        _ = try await connection.photos(in: PhotoListQuery(collection: .trash), offset: 0)
        _ = try await connection.photos(in: PhotoListQuery(), offset: 0)
        let variables = try fake.sent.map { request -> [String: Any] in
            let sent = try XCTUnwrap(JSONSerialization.jsonObject(with: try XCTUnwrap(request.httpBody)) as? [String: Any])
            return try XCTUnwrap(sent["variables"] as? [String: Any])
        }
        XCTAssertEqual(variables[0]["isTrashed"] as? Bool, true)
        XCTAssertNil(variables[0]["isFavorite"])
        XCTAssertNil(variables[1]["isTrashed"])
        XCTAssertNil(variables[1]["isFavorite"])
    }

    func testTheDocumentsListAsksForKeptDocumentsOnly() async throws {
        let (connection, fake) = try connection(answering: #"{"data":{"ListPhotos":[]}}"#)
        _ = try await connection.photos(in: PhotoListQuery(collection: .documents), offset: 0)
        _ = try await connection.photos(in: PhotoListQuery(), offset: 0)
        let variables = try fake.sent.map { request -> [String: Any] in
            let sent = try XCTUnwrap(JSONSerialization.jsonObject(with: try XCTUnwrap(request.httpBody)) as? [String: Any])
            return try XCTUnwrap(sent["variables"] as? [String: Any])
        }
        XCTAssertEqual(variables[0]["isDocument"] as? Bool, true)
        XCTAssertNil(variables[0]["isTrashed"])
        XCTAssertNil(variables[0]["isFavorite"])
        XCTAssertNil(variables[1]["isDocument"])
        XCTAssertTrue(Documents.listPhotos.contains("isDocument: $isDocument"))
        XCTAssertTrue(Documents.countPhotos.contains("isDocument: $isDocument"))
    }

    func testADetailAnswerIsDecoded() throws {
        let json =
            #"{"photo":"# + photoJSON(id: "p1")
            + #","photoFiles":[{"photoFileRole":"original","contentType":"image/heic","fileSizeBytes":2345678,"originalFilename":"IMG_0001.HEIC","fileUrl":"/api/v1/photos/p1/files/original"}],"photoPreviews":[{"photoPreviewSize":"large","contentType":"image/jpeg","previewSizeBytes":300000,"previewUrl":"/api/v1/photos/p1/previews/large?v=1"}]}"#
        let detail = try JSONDecoder().decode(PhotoDetail.self, from: Data(json.utf8))
        XCTAssertEqual(detail.originalFile?.fileSizeBytes, 2_345_678)
        XCTAssertEqual(detail.originalFile?.fileUrl, "/api/v1/photos/p1/files/original")
        XCTAssertEqual(detail.photoPreviews.first?.photoPreviewSize, "large")
    }

    func testAPhotoTakenAbroadIsPlacedByTheWallClockThere() throws {
        // 23:30 UTC on March 10th. In Tokyo (UTC+9) that is 08:30 on the 11th;
        // in Los Angeles (UTC-8 at the time of year the photo says) 15:30 on the 10th.
        let inTokyo = try photo("tokyo", takenAt: "2026-03-10T23:30:00Z", offsetMinutes: 540)
        let inLosAngeles = try photo("la", takenAt: "2026-03-10T23:30:00Z", offsetMinutes: -480)
        let moment = try XCTUnwrap(PhotoTimeline.moment(of: inTokyo, phoneTimeZone: losAngeles))
        XCTAssertTrue(moment.isTimeZoneOfPhoto)
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = moment.timeZone
        XCTAssertEqual(calendar.dateComponents([.month, .day, .hour, .minute], from: moment.date), DateComponents(month: 3, day: 11, hour: 8, minute: 30))
        // The phone's own zone does not matter to either: both stay on the
        // day of the place they were taken, whichever zone the phone is in.
        for phoneTimeZone in [losAngeles, tokyo] {
            let days = PhotoTimeline.days([inTokyo, inLosAngeles], phoneTimeZone: phoneTimeZone)
            XCTAssertEqual(days.map(\.id), ["2026-03-11", "2026-03-10"])
            XCTAssertEqual(days.map { $0.photos.map(\.id) }, [["tokyo"], ["la"]])
        }
    }

    func testTheChipOfAPhotoNamesItByPlaceAndDayThenByFileName() throws {
        // The day is the one on the wall where it was taken: 08:30 on the 11th
        // in Tokyo, whichever zone the phone is in.
        let inTokyo = try photo("tokyo", takenAt: "2026-03-10T23:30:00Z", offsetMinutes: 540)
        XCTAssertEqual(PhotoTimeline.referenceTitle(of: inTokyo, phoneTimeZone: losAngeles), "2026-03-11")
        let atTheHarbor = try photo("harbor", takenAt: "2026-03-10T23:30:00Z", offsetMinutes: 540, placeName: "Harbor Town")
        XCTAssertEqual(PhotoTimeline.referenceTitle(of: atTheHarbor, phoneTimeZone: losAngeles), "Harbor Town \u{00B7} 2026-03-11")
        let placeOnly = try photo("place", placeName: "Harbor Town")
        XCTAssertEqual(PhotoTimeline.referenceTitle(of: placeOnly), "Harbor Town")
        // Nothing but a date the upload arrived on is no date taken: the file name.
        let undated = try photo("undated")
        XCTAssertEqual(PhotoTimeline.referenceTitle(of: undated), "IMG_0001.HEIC")
    }

    func testAPhotoReferenceIsSentByItsIdAndNamedByItsTitle() throws {
        let reference = AgentReference(photoId: "photo-1", photoTitle: "Harbor Town \u{00B7} 2026-03-11")
        XCTAssertEqual(reference.label, "Harbor Town \u{00B7} 2026-03-11")
        XCTAssertFalse(reference.isReply)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(reference)) as? [String: Any])
        XCTAssertEqual(object["photoId"] as? String, "photo-1")
        XCTAssertEqual(object["photoTitle"] as? String, "Harbor Town \u{00B7} 2026-03-11")
        XCTAssertNil(object["recordingId"])
        XCTAssertEqual(AgentReference(photoId: "photo-1", photoTitle: "").label, "")
    }

    func testAPhotoWithoutAnOffsetFollowsThePhonesZone() throws {
        // The same instant, 23:30 UTC, falls on two different days for a phone
        // in Los Angeles (16:30 on the 10th) and one in Tokyo (08:30 on the 11th).
        let unplaced = try photo("a", takenAt: "2026-03-10T23:30:00Z")
        XCTAssertEqual(PhotoTimeline.days([unplaced], phoneTimeZone: losAngeles).map(\.id), ["2026-03-10"])
        XCTAssertEqual(PhotoTimeline.days([unplaced], phoneTimeZone: tokyo).map(\.id), ["2026-03-11"])
        XCTAssertEqual(try XCTUnwrap(PhotoTimeline.moment(of: unplaced, phoneTimeZone: tokyo)).isTimeZoneOfPhoto, false)
    }

    func testTheTrashIsGroupedByTheDayPhotosWereMovedThereInTheOrderOfTheList() throws {
        // Listed newest trashed first, as the server does. The photos were taken on other days, which the Trash does not group by.
        let now = try XCTUnwrap(ServerTime.date("2026-03-13T05:00:00Z"))
        let photos = [
            try photo("a", takenAt: "2020-01-01T00:00:00Z", trashedAt: "2026-03-12T09:00:00Z"),
            try photo("b", takenAt: "2026-03-10T00:00:00Z", trashedAt: "2026-03-12T01:00:00Z"),
            try photo("c", takenAt: "2026-03-11T00:00:00Z", trashedAt: "2026-03-09T20:00:00Z"),
        ]
        let days = PhotoTimeline.trashDays(photos, retentionDays: 30, now: now, phoneTimeZone: TimeZone(secondsFromGMT: 0)!)
        XCTAssertEqual(days.map(\.id), ["2026-03-12", "2026-03-09"])
        XCTAssertEqual(days.map { $0.photos.map(\.id) }, [["a", "b"], ["c"]])
        // The days left are the oldest photo's, which goes first: 1 whole day since 01:00 on the 12th
        // (not the 0 since 09:00), and 3 since 20:00 on the 9th.
        XCTAssertEqual(days.map(\.daysLeft), [29, 27])
        XCTAssertEqual(days[0].trashedAt, ServerTime.date("2026-03-12T09:00:00Z"))
    }

    func testTheDayAPhotoWasMovedToTheTrashIsTheDayOnThePhonesClock() throws {
        let photos = [try photo("a", trashedAt: "2026-03-10T23:30:00Z")]
        XCTAssertEqual(PhotoTimeline.trashDays(photos, retentionDays: 30, phoneTimeZone: losAngeles).map(\.id), ["2026-03-10"])
        XCTAssertEqual(PhotoTimeline.trashDays(photos, retentionDays: 30, phoneTimeZone: tokyo).map(\.id), ["2026-03-11"])
    }

    func testAPhotoInTheTrashLeavesOnTheLastDayAndNeverWhenTheServerSetsNoTime() throws {
        let trashed = try XCTUnwrap(ServerTime.date("2026-03-01T12:00:00Z"))
        func daysLeft(_ days: Double, retention: Int) -> Int? {
            PhotoTimeline.trashDaysLeft(trashedAt: trashed, retentionDays: retention, now: trashed.addingTimeInterval(days * 86_400))
        }
        XCTAssertEqual(daysLeft(0, retention: 30), 30)
        XCTAssertEqual(daysLeft(0.9, retention: 30), 30)
        XCTAssertEqual(daysLeft(1, retention: 30), 29)
        XCTAssertEqual(daysLeft(29.5, retention: 30), 1)
        XCTAssertEqual(daysLeft(30, retention: 30), 0)
        XCTAssertEqual(daysLeft(45, retention: 30), 0)
        XCTAssertNil(daysLeft(1, retention: 0))
        XCTAssertNil(PhotoTimeline.trashDaysLeft(trashedAt: nil, retentionDays: 30, now: trashed))
    }

    func testPhotosThatDoNotSayWhenTheyWereTrashedAreOneGroupWithNoTimeLeft() throws {
        let days = PhotoTimeline.trashDays([try photo("a"), try photo("b")], retentionDays: 30)
        XCTAssertEqual(days.map(\.id), ["unknown"])
        XCTAssertNil(days[0].trashedAt)
        XCTAssertNil(days[0].daysLeft)
        XCTAssertEqual(PhotoTimeline.trashDays([], retentionDays: 30).count, 0)
    }

    func testAPhotoWithoutADateIsPlacedByWhenItArrived() throws {
        let arrived = try photo("arrived", createdAt: "2026-03-10T23:30:00Z")
        XCTAssertEqual(PhotoTimeline.days([arrived], phoneTimeZone: tokyo).map(\.id), ["2026-03-11"])
        XCTAssertEqual(PhotoTimeline.days([arrived], phoneTimeZone: losAngeles).map(\.id), ["2026-03-10"])
        // An offset on a photo that has no takenAt means nothing.
        let withOffsetOnly = try photo("odd", offsetMinutes: -660, createdAt: "2026-03-10T23:30:00Z")
        XCTAssertEqual(PhotoTimeline.days([withOffsetOnly], phoneTimeZone: tokyo).map(\.id), ["2026-03-11"])
    }

    func testPhotosAcrossMidnightAreSplitIntoDaysInOrder() throws {
        // Newest first, as the server lists them, in one zone (UTC+9).
        let photos = try [
            photo("late", takenAt: "2026-03-10T15:10:00Z", offsetMinutes: 540),  // 00:10 on the 11th
            photo("evening", takenAt: "2026-03-10T14:50:00Z", offsetMinutes: 540),  // 23:50 on the 10th
            photo("noon", takenAt: "2026-03-10T03:00:00Z", offsetMinutes: 540),  // 12:00 on the 10th
            photo("morning", takenAt: "2026-03-09T21:30:00Z", offsetMinutes: 540),  // 06:30 on the 10th
        ]
        let days = PhotoTimeline.days(photos, phoneTimeZone: losAngeles)
        XCTAssertEqual(days.map(\.id), ["2026-03-11", "2026-03-10"])
        XCTAssertEqual(days[1].photos.map(\.id), ["evening", "noon", "morning"])
        XCTAssertEqual(days[0].day, 11)
        let noon = try XCTUnwrap(days[0].noonUTC)
        XCTAssertEqual(noon, ServerTime.date("2026-03-11T12:00:00Z"))
        XCTAssertTrue(PhotoTimeline.days([]).isEmpty)
    }

    func testAPhotoWithNoDateAtAllHasADayOfItsOwn() throws {
        let nothing = try photo("none", createdAt: "not a time")
        let days = PhotoTimeline.days([nothing])
        XCTAssertEqual(days.map(\.id), ["unknown"])
        XCTAssertNil(days[0].noonUTC)
        XCTAssertNil(PhotoTimeline.takenText(of: nothing))
    }

    func testTheTimeShownInInfoIsReadWhereThePhotoWasTaken() throws {
        let inTokyo = try photo("tokyo", takenAt: "2026-03-10T23:30:00Z", offsetMinutes: 540)
        let text = try XCTUnwrap(PhotoTimeline.takenText(of: inTokyo, phoneTimeZone: losAngeles, locale: Locale(identifier: "en_US")))
        XCTAssertTrue(text.contains("March 11, 2026"), text)
        XCTAssertTrue(text.contains("8:30"), text)
    }

    func testDurationsAreMinutesAndSeconds() {
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: 0), "0:00")
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: 7_400), "0:07")
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: 83_000), "1:23")
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: 59_600), "1:00")
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: 3_600_000), "1:00:00")
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: 3_725_000), "1:02:05")
        XCTAssertEqual(PhotoTimeline.durationText(milliseconds: -5), "0:00")
    }
}

final class PhotoDownloadTests: XCTestCase {
    private let photoJSON =
        #"{"id":"p1","createdAt":"2026-03-01T00:00:00Z","photoKind":"picture","takenAt":null,"takenAtOffsetMinutes":null,"widthPixels":10,"heightPixels":10,"durationMS":0,"latitude":null,"longitude":null,"placeName":"","cameraMake":"","cameraModel":"","originalFilename":"IMG_0001.HEIC","isFavorite":false,"isScreenshot":false,"photoProcessingState":"ready","trashedAt":null,"smallPreviewUrl":"/api/v1/photos/p1/previews/small?v=1","largePreviewUrl":"/api/v1/photos/p1/previews/large?v=1","videoPreviewUrl":""}"#

    /// The details of the photo as the server sends them; a reader of a shared album without places gets no files, only previews.
    private func detailAnswer(hasOriginalFile: Bool = true) -> String {
        let files =
            hasOriginalFile
            ? #"[{"photoFileRole":"original","contentType":"image/heic","fileSizeBytes":9,"originalFilename":"IMG_0001.HEIC","fileUrl":"/api/v1/photos/p1/files/original"}]"# : "[]"
        return #"{"data":{"ReadPhoto":{"photo":"# + photoJSON
            + #","photoFiles":"# + files + #","photoPreviews":[{"photoPreviewSize":"large","contentType":"image/jpeg","previewSizeBytes":5,"previewUrl":"/api/v1/photos/p1/previews/large?v=1"}]}}}"#
    }

    private func connection(isOriginalReadable: Bool, hasOriginalFile: Bool = true) throws -> (Connection, FakeServer) {
        let detail = detailAnswer(hasOriginalFile: hasOriginalFile)
        let fake = FakeServer { request in
            let path = request.url?.path ?? ""
            if path.hasSuffix("/graphql") {
                let body = String(decoding: request.httpBody ?? Data(), as: UTF8.self)
                if body.contains("PhotoPlaybackAddress") {
                    if body.contains(#""photoFileRole":"original""#) {
                        return (200, #"{"data":{"PhotoPlaybackAddress":"/api/v1/photos/playback/p1/files/original?owner=o1&signature=s1"}}"#)
                    }
                    return (200, #"{"data":{"PhotoPlaybackAddress":"/api/v1/photos/playback/p1/previews/large?owner=o1&signature=s2"}}"#)
                }
                return (200, detail)
            }
            if path.hasSuffix("/files/original") { return isOriginalReadable ? (200, "original") : (404, "gone") }
            return (200, "preview")
        }
        let account = Account(server: try ServerAddress(parsing: "assistant.example.com"), clientId: "test-client", accessToken: "tnt_test", refreshToken: "", expiresAt: Date().addingTimeInterval(3600), username: "test-owner")
        return (Connection(account: account, transport: fake), fake)
    }

    private func decodedPhoto() throws -> Photo {
        try JSONDecoder().decode(PhotoDetail.self, from: Data(#"{"photo":"#.utf8) + Data(photoJSON.utf8) + Data(#","photoFiles":[],"photoPreviews":[]}"#.utf8)).photo
    }

    func testTheOriginalFileIsWhatIsSavedAndGoesStraightToAFile() async throws {
        let (connection, fake) = try connection(isOriginalReadable: true)
        let download = try await connection.downloadPhotoFile(decodedPhoto())
        defer { try? FileManager.default.removeItem(at: download.fileURL.deletingLastPathComponent()) }
        XCTAssertTrue(download.isOriginal)
        XCTAssertEqual(try String(contentsOf: download.fileURL, encoding: .utf8), "original")
        XCTAssertEqual(download.filename, "IMG_0001.HEIC")
        XCTAssertEqual(download.fileURL.lastPathComponent, "IMG_0001.HEIC")
        // It was read from the signed address, which needs no sign-in, not through the token.
        let fileRequest = try XCTUnwrap(fake.sent.first { $0.url?.path.hasSuffix("/files/original") == true })
        XCTAssertEqual(fileRequest.url?.absoluteString, "https://assistant.example.com/api/v1/photos/playback/p1/files/original?owner=o1&signature=s1")
        XCTAssertNil(fileRequest.value(forHTTPHeaderField: "Authorization"))
    }

    func testTheLargePreviewStandsInWhenTheOriginalCannotBeRead() async throws {
        let (connection, _) = try connection(isOriginalReadable: false)
        let download = try await connection.downloadPhotoFile(decodedPhoto())
        defer { try? FileManager.default.removeItem(at: download.fileURL.deletingLastPathComponent()) }
        XCTAssertFalse(download.isOriginal)
        XCTAssertEqual(try String(contentsOf: download.fileURL, encoding: .utf8), "preview")
        XCTAssertEqual(download.filename, "IMG_0001.jpg")
    }

    func testAPhotoWithNoFileForTheReaderIsSavedAsASmallerCopyAndSaysSo() async throws {
        let (connection, fake) = try connection(isOriginalReadable: true, hasOriginalFile: false)
        let download = try await connection.downloadPhotoFile(decodedPhoto())
        defer { try? FileManager.default.removeItem(at: download.fileURL.deletingLastPathComponent()) }
        XCTAssertFalse(download.isOriginal, "a preview standing in for the original says it is not the original")
        XCTAssertEqual(try String(contentsOf: download.fileURL, encoding: .utf8), "preview")
        XCTAssertNil(fake.sent.first { $0.url?.path.hasSuffix("/files/original") == true }, "no original is asked for when the photo has none for this reader")
    }

    /// The variables of the last document sent, which is where an argument left out is seen to be left out.
    private func sentVariables(of fake: FakeServer) throws -> [String: String] {
        let body = try XCTUnwrap(fake.sent.last?.httpBody)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: body) as? [String: Any])
        return try XCTUnwrap(object["variables"] as? [String: String])
    }

    func testAPlaybackAddressIsAFullAddressAskedForOneSource() async throws {
        let (connection, fake) = try connection(isOriginalReadable: true)
        let address = try await connection.photoPlaybackAddress("p1", source: .preview("large"))
        XCTAssertEqual(address.absoluteString, "https://assistant.example.com/api/v1/photos/playback/p1/previews/large?owner=o1&signature=s2")
        XCTAssertEqual(try sentVariables(of: fake), ["photoId": "p1", "photoPreviewSize": "large"])
        _ = try await connection.photoPlaybackAddress("p1", source: .file("original"))
        XCTAssertEqual(try sentVariables(of: fake), ["photoId": "p1", "photoFileRole": "original"])
        XCTAssertTrue(Documents.photoPlaybackAddress.contains("PhotoPlaybackAddress(photoId: $photoId, photoPreviewSize: $photoPreviewSize, photoFileRole: $photoFileRole)"))
    }

    func testFileExtensionsFollowTheContentType() {
        XCTAssertEqual(PhotoDownload.fileExtension(forContentType: "image/jpeg; charset=binary"), "jpg")
        XCTAssertEqual(PhotoDownload.fileExtension(forContentType: "VIDEO/MP4"), "mp4")
        XCTAssertNil(PhotoDownload.fileExtension(forContentType: "application/octet-stream"))
    }
}

// A suspended file response lets both callers register before either can finish.
private actor PhotoExportServer: HTTPTransport {
    private let detail: String
    private var revision = "first"
    private var fileCount = 0
    private var shouldFail = false
    private var suspended: [CheckedContinuation<Void, Never>] = []
    private var shouldPause = false
    private var activeCount = 0
    private var peakCount = 0

    init(detail: String) { self.detail = detail }

    func pause() { shouldPause = true }
    func resume() {
        shouldPause = false
        for waiter in suspended { waiter.resume() }
        suspended.removeAll()
    }
    func failNext() { shouldFail = true }
    func edit() { revision = "second" }
    func requests() -> Int { fileCount }
    func peak() -> Int { peakCount }

    func send(_ request: URLRequest) async throws -> (Data, HTTPURLResponse) {
        let url = try XCTUnwrap(request.url)
        let body: String
        if url.path.hasSuffix("/graphql") {
            let query = String(decoding: request.httpBody ?? Data(), as: UTF8.self)
            if query.contains("PhotoPlaybackAddress") {
                body = #"{"data":{"PhotoPlaybackAddress":"/example/file"}}"#
            } else {
                let editedFile = #",{"photoFileRole":"edited","blobSha256":"\#(revision)","contentType":"image/heic","fileSizeBytes":9,"originalFilename":"sample.heic","fileUrl":"/example/edited"}"#
                body = detail.replacingOccurrences(of: #"],"photoPreviews""#, with: editedFile + #"],"photoPreviews""#)
            }
        } else {
            fileCount += 1
            activeCount += 1
            peakCount = max(peakCount, activeCount)
            defer { activeCount -= 1 }
            if shouldPause { await withCheckedContinuation { suspended.append($0) } }
            try Task.checkCancellation()
            if shouldFail {
                shouldFail = false
                throw URLError(.networkConnectionLost)
            }
            body = revision
        }
        return (Data(body.utf8), HTTPURLResponse(url: url, statusCode: 200, httpVersion: nil, headerFields: nil)!)
    }
}

extension PhotoDownloadTests {
    private func client(_ server: PhotoExportServer, username: String = "first") throws -> Connection {
        let account = Account(server: try ServerAddress(parsing: "assistant.example.com"), clientId: "test-client",
            accessToken: "test", refreshToken: "", expiresAt: Date().addingTimeInterval(3600), username: username)
        return Connection(account: account, transport: server)
    }

    func testCancellingOnePhotoWaiterKeepsTheOtherAndReusesTheResult() async throws {
        let server = PhotoExportServer(detail: detailAnswer())
        let connection = try client(server)
        let photo = try decodedPhoto()
        await server.pause()
        let first = Task { try await connection.downloadPhotoFile(photo) }
        for _ in 0..<1000 {
            if await server.requests() > 0 { break }
            try await Task.sleep(for: .milliseconds(1))
        }
        let joined = expectation(description: "second caller joined")
        joined.assertForOverFulfill = false
        let second = Task { try await connection.downloadPhotoFile(photo) { _ in joined.fulfill() } }
        await fulfillment(of: [joined], timeout: 2)
        first.cancel()
        do {
            _ = try await first.value
            XCTFail("The cancelled share must stop waiting")
        } catch is CancellationError {}
        await server.resume()
        let shared = try await second.value
        let saved = try await connection.downloadPhotoFile(photo, role: "original")
        XCTAssertEqual(shared.fileURL, saved.fileURL)
        let requestCount = await server.requests()
        XCTAssertEqual(requestCount, 1)
        XCTAssertEqual(try String(contentsOf: saved.fileURL, encoding: .utf8), "first")
    }

    func testFailedPhotoDownloadCanBeRetried() async throws {
        let server = PhotoExportServer(detail: detailAnswer())
        let connection = try client(server)
        let photo = try decodedPhoto()
        await server.failNext()
        do {
            _ = try await connection.downloadPhotoFile(photo)
            XCTFail("A network error must reach the caller")
        } catch let failure as URLError {
            XCTAssertEqual(failure.code, .networkConnectionLost)
        }
        _ = try await connection.downloadPhotoFile(photo)
        let requestCount = await server.requests()
        XCTAssertEqual(requestCount, 2)
    }

    func testPhotoExportsBelongToOneSignIn() async throws {
        let server = PhotoExportServer(detail: detailAnswer())
        let first = try client(server)
        let second = try client(server, username: "second")
        let photo = try decodedPhoto()
        let old = try await first.downloadPhotoFile(photo)
        let current = try await second.downloadPhotoFile(photo)
        XCTAssertNotEqual(old.fileURL, current.fileURL)
        await first.endPhotoDownloads()
        XCTAssertFalse(FileManager.default.fileExists(atPath: old.fileURL.path))
        XCTAssertTrue(FileManager.default.fileExists(atPath: current.fileURL.path))
        do {
            _ = try await first.downloadPhotoFile(photo)
            XCTFail("A signed-out connection cannot export")
        } catch TeaNodeError.signedOut {}
        let requestCount = await server.requests()
        XCTAssertEqual(requestCount, 2)
    }

    func testEditedPhotoUsesItsCurrentRevisionEvenWhenSizeAndNameMatch() async throws {
        let server = PhotoExportServer(detail: detailAnswer())
        let connection = try client(server)
        let photo = try decodedPhoto()
        let first = try await connection.downloadPhotoFile(photo, role: "edited")
        let repeated = try await connection.downloadPhotoFile(photo, role: "edited")
        XCTAssertEqual(first.fileURL, repeated.fileURL)
        await server.edit()
        let updated = try await connection.downloadPhotoFile(photo, role: "edited")
        XCTAssertNotEqual(first.fileURL, updated.fileURL)
        XCTAssertEqual(try String(contentsOf: updated.fileURL, encoding: .utf8), "second")
        let requestCount = await server.requests()
        XCTAssertEqual(requestCount, 2)
    }

    func testExpiredPhotoIsDownloadedAgainWithoutRemovingAnActiveReadersFile() async throws {
        let downloads = PhotoDownloads(lifetime: .zero)
        let key = PhotoDownloads.Key(photoId: "sample", role: "original", version: "first")
        let fetch: PhotoDownloads.Fetch = { _ in
            let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            let file = folder.appendingPathComponent("sample.mov")
            try Data("sample".utf8).write(to: file)
            return PhotoDownload(fileURL: file, filename: "sample.mov", isOriginal: true)
        }
        let first = try await downloads.file(key, progress: { _ in }, fetch: fetch)
        let next = try await downloads.file(key, progress: { _ in }, fetch: fetch)
        XCTAssertNotEqual(first.fileURL, next.fileURL)
        XCTAssertTrue(FileManager.default.fileExists(atPath: first.fileURL.path))
    }
}

extension PhotoDownloadTests {
    func testAtMostTwoSimultaneousPhotoDownloads() async throws {
        let server = PhotoExportServer(detail: detailAnswer())
        let connection = try client(server)
        await server.pause()
        let photos = try (1...5).map { index in
            try JSONDecoder().decode(Photo.self, from: Data(photoJSON.replacingOccurrences(of: "p1", with: "photo\(index)").utf8))
        }
        let tasks = photos.map { photo in Task { try await connection.downloadPhotoFile(photo) } }
        for _ in 0..<1000 {
            if await server.requests() >= 2 { break }
            try await Task.sleep(for: .milliseconds(1))
        }
        await server.resume()
        for task in tasks { _ = try await task.value }
        let peak = await server.peak()
        let total = await server.requests()
        XCTAssertEqual(peak, 2)
        XCTAssertEqual(total, photos.count)
    }
}

#if canImport(Darwin)
    private final class PhotoFileProtocol: URLProtocol, @unchecked Sendable {
        override class func canInit(with request: URLRequest) -> Bool { true }
        override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
        override func startLoading() {
            let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil, headerFields: ["Content-Length": "8192"])!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: Data(repeating: 1, count: 4096))
            // Separate the chunks so URLSession does not coalesce the progress notifications.
            Thread.sleep(forTimeInterval: 0.5)
            client?.urlProtocol(self, didLoad: Data(repeating: 2, count: 4096))
            client?.urlProtocolDidFinishLoading(self)
        }
        override func stopLoading() {}
    }

    extension PhotoDownloadTests {
        func testDownloadReportsBytesBeforeCompletion() async throws {
            let configuration = URLSessionConfiguration.ephemeral
            configuration.protocolClasses = [PhotoFileProtocol.self]
            let transport = URLSessionTransport(session: URLSession(configuration: configuration))
            let halfway = expectation(description: "halfway")
            halfway.assertForOverFulfill = false
            let url = try XCTUnwrap(URL(string: "https://example.com/photo"))
            let (file, _) = try await transport.download(URLRequest(url: url)) { received, expected in
                if received == 4096, expected == 8192 { halfway.fulfill() }
            }
            defer { try? FileManager.default.removeItem(at: file) }
            XCTAssertEqual(try Data(contentsOf: file).count, 8192)
            await fulfillment(of: [halfway], timeout: 2)
        }
    }
#endif
