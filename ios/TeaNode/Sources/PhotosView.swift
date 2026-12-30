import SwiftUI
import TeaNodeKit
import UIKit

/// PhotoSection is what the Collections menu under the title chooses: four
/// lists of photos, the albums and the people. The name of the one on show is
/// the title.
enum PhotoSection: String, CaseIterable, Identifiable {
    case library, favorites, albums, people, documents, trash

    var id: String { rawValue }

    /// The name in the Collections menu and the title.
    var title: String {
        switch self {
        case .library: String(localized: "Library")
        case .favorites: String(localized: "Favorites")
        case .albums: String(localized: "Albums")
        case .people: String(localized: "photos.people", defaultValue: "People")
        case .documents: String(localized: "Documents")
        case .trash: String(localized: "Trash")
        }
    }

    /// The symbol next to the name in the Collections menu.
    var symbolName: String {
        switch self {
        case .library: "photo.on.rectangle"
        case .favorites: "heart"
        case .albums: "rectangle.stack"
        case .people: "person.crop.circle"
        case .documents: "doc.text.viewfinder"
        case .trash: "trash"
        }
    }

    /// The list of photos the section shows; nil for Albums and People, which
    /// show albums and people and open each on a list of its own.
    var collection: PhotoCollection? {
        switch self {
        case .library: .library
        case .favorites: .favorites
        case .documents: .documents
        case .trash: .trash
        case .albums, .people: nil
        }
    }
}

/// PhotoScale is how much of the library the switch at the bottom of the
/// screen takes in at once: a picture for each year, a picture for each month,
/// or every photo.
enum PhotoScale: String, CaseIterable, Identifiable {
    case years, months, all

    var id: String { rawValue }

    var title: String {
        switch self {
        case .years: String(localized: "photos.scaleYears", defaultValue: "Years")
        case .months: String(localized: "photos.scaleMonths", defaultValue: "Months")
        case .all: String(localized: "photos.scaleAll", defaultValue: "All")
        }
    }
}

/// PhotoListKey names one list of photos the model holds: a list of the
/// library, the photos of one album, the photos of one person (a group of
/// faces), or the photos that match the words typed in the library's search.
enum PhotoListKey: Hashable {
    case collection(PhotoCollection)
    /// A list of the library narrowed by kind or by days.
    case filtered(PhotoCollection, PhotoFilter)
    case album(String)
    case faceGroup(String)
    case search(String)

    static let library = PhotoListKey.collection(.library)
    static let favorites = PhotoListKey.collection(.favorites)
    static let trash = PhotoListKey.collection(.trash)

    /// The list of the library this is, narrowed or not; nil for the photos of
    /// an album or a person, and for a search.
    var photoCollection: PhotoCollection? {
        switch self {
        case .collection(let collection), .filtered(let collection, _): collection
        case .album, .faceGroup, .search: nil
        }
    }

    /// The album whose photos the list holds, if it is one.
    var albumId: String? {
        if case .album(let albumId) = self { return albumId }
        return nil
    }

    /// The group of faces whose photos the list holds, if it is one.
    var photoFaceGroupId: String? {
        if case .faceGroup(let photoFaceGroupId) = self { return photoFaceGroupId }
        return nil
    }

    /// Whether the list is the answer to a search, ranked by match.
    var isSearch: Bool {
        if case .search = self { return true }
        return false
    }

    /// The list as the server reads it by place; nil for a search, which is
    /// answered whole and ranked.
    var listQuery: PhotoListQuery? {
        switch self {
        case .collection(let collection): PhotoListQuery(collection: collection)
        case .filtered(let collection, let filter): PhotoListQuery(collection: collection, filter: filter)
        case .album(let albumId): PhotoListQuery(albumId: albumId)
        case .faceGroup(let photoFaceGroupId): PhotoListQuery(photoFaceGroupId: photoFaceGroupId)
        case .search: nil
        }
    }

    /// Whether the whole list is read at once and held: a search is ranked and
    /// the Trash is laid out in days, and both layouts need every photo. Every
    /// other list is read a page at a time as it is scrolled.
    var isReadWhole: Bool { isSearch || photoCollection == .trash }
}

/// PageRead is one page of one list, for telling the pages being read apart.
private struct PageRead: Hashable {
    let key: PhotoListKey
    let pageIndex: Int
}

/// PhotoMove is a photo whose date was changed, and the place in its list that
/// the new date gave it.
struct PhotoMove: Equatable {
    let listKey: PhotoListKey
    let photoId: String
    let place: Int
}

/// PhotoListing is one list of the library as far as it has been read: how many
/// photos it has, and the pages of them near what is on screen (see
/// PhotoWindow). A search and the Trash are read whole.
struct PhotoListing {
    private(set) var window: PhotoWindow
    /// Whether the photos are ranked by how well they match a search, and so
    /// are laid out in that order in one group, not in days.
    let isRanked: Bool
    /// Counts each change that moves photos to other places, so that a page
    /// read before the change is not put in after it.
    private(set) var changeCount = 0

    init(window: PhotoWindow, isRanked: Bool = false) {
        self.window = window
        self.isRanked = isRanked
    }

    /// A list of just these photos, all of it held.
    init(photos: [Photo], isRanked: Bool = false) {
        self.init(window: PhotoWindow(whole: photos), isRanked: isRanked)
    }

    var totalCount: Int { window.totalCount }
    var isEmpty: Bool { window.totalCount == 0 }

    /// The photos held, newest first: all of them for a list read whole, the
    /// ones on the pages near the screen for any other.
    var photos: [Photo] { window.heldPhotos }

    func photo(at place: Int) -> Photo? { window.photo(at: place) }

    mutating func setPage(_ photos: [Photo], at pageIndex: Int) { window.setPage(photos, at: pageIndex) }

    mutating func release(_ pageIndexes: [Int]) { window.release(pageIndexes) }

    mutating func markStale(_ pageIndexes: [Int]) { window.markStale(pageIndexes) }

    /// Takes the count the server gave, and says that what is held may be out
    /// of date.
    mutating func setTotalCount(_ count: Int) {
        window.setTotalCount(count)
        window.markAllStale()
        changeCount += 1
    }

    /// Puts a photo as the server now has it in place of the one held.
    mutating func replace(_ photo: Photo) { window.replace(photo) }

    /// Says that every page held may be out of date.
    mutating func markAllStale() { window.markAllStale() }

    mutating func remove(_ photoIds: Set<String>) {
        window.remove(photoIds)
        changeCount += 1
    }
}

/// PhotosModel is the person's photo library as the phone shows it: the
/// lists of photos, read a page at a time, the albums, and what can be done to
/// a photo.
@MainActor
@Observable
final class PhotosModel {
    let connection: Connection
    var section = PhotoSection.library
    private(set) var listings: [PhotoListKey: PhotoListing] = [:]
    private(set) var failureTexts: [PhotoListKey: String] = [:]
    private(set) var library: PhotoLibrary?
    private(set) var savingPhotoIds: Set<String> = []
    /// The albums, the one changed most recently first; nil until read.
    private(set) var albums: [PhotoAlbum]?
    private(set) var albumsFailureText: String?
    /// The trips and events found in photos that are in no album.
    private(set) var suggestions: [PhotoAlbumSuggestion] = []
    /// The sample photos of the suggestions, by id, for their pictures.
    private(set) var suggestionSamples: [String: Photo] = [:]
    private(set) var hasReadSuggestions = false
    /// The groups of faces, the ones the person hid left out unless
    /// isHiddenPeopleShown; nil until read. See PhotoPeople.swift.
    var faceGroups: [PhotoFaceGroup]?
    var faceGroupsFailureText: String?
    var isHiddenPeopleShown = false
    /// Whether the person has hidden at least one person, as the last read of
    /// the groups of faces found; the People screen offers to show hidden
    /// people only then. See PhotoPeople.swift.
    var hasHiddenPeople = false
    /// The kind and days the library, Favorites and Trash are narrowed to.
    var photoFilter = PhotoFilter()
    /// The circles the person is in, for making an album for one; empty until read.
    private(set) var circles: [PeopleCircle] = []
    var doneText: String?
    var problemText: String?
    /// What can be done next beside the words in doneText. The buttons belong
    /// to the words they were set with (see showDone): any other message put
    /// in doneText afterwards shows without them, so Change and Remove never
    /// sit beside a message that is about something else.
    var doneButtons: [ToastButton] {
        get { doneText != nil && doneText == doneButtonsText ? storedDoneButtons : [] }
        set {
            storedDoneButtons = newValue
            doneButtonsText = newValue.isEmpty ? nil : doneText
        }
    }
    private var storedDoneButtons: [ToastButton] = []
    private var doneButtonsText: String?
    /// The title being asked for, by an alert on whichever screen raised it.
    var albumTitleRequest: AlbumTitleRequest?
    /// The photo whose date was changed and the place in its list where the new
    /// date put it, for a viewer paging through that list to follow it. The
    /// viewer clears it once it has gone there.
    var movedPhoto: PhotoMove?
    /// Changes whenever what the Years and Months have read may be out of date,
    /// for them to read again.
    private(set) var overviewVersion = 0
    /// The place in each list that was last on screen, which the pages to read
    /// and to let go of are counted from.
    @ObservationIgnored private var focusPlaces: [PhotoListKey: Int] = [:]
    /// The pages being read now, so that no page is read twice at once.
    @ObservationIgnored private var pageReadsInFlight: Set<PageRead> = []
    /// The lists being counted again after a page came back with other photos
    /// than the count said.
    @ObservationIgnored private var recountingKeys: Set<PhotoListKey> = []
    /// The photos chosen in Select mode, by id: a chosen photo may be on a page
    /// that was let go of since, and the action still needs it.
    @ObservationIgnored private var chosenPhotos: [String: Photo] = [:]
    @ObservationIgnored private var overviewReaders: [PhotoListKey: PhotoOverviewReader] = [:]

    init(connection: Connection) {
        self.connection = connection
    }

    /// What to show for an error, as every other screen of the app says it:
    /// the Kit names what went wrong and the app writes the words.
    func describe(_ error: Error) -> String {
        AppModel.shared.describe(error)
    }

    /// Says what was done, with the buttons that go with these words.
    func showDone(_ text: String, buttons: [ToastButton]) {
        doneText = text
        doneButtons = buttons
    }

    /// Makes a list of just these photos, for a viewer opened on photos the
    /// lists were not read for, such as one the agent showed in a conversation.
    func hold(_ photos: [Photo], as key: PhotoListKey) {
        listings[key] = PhotoListing(photos: photos)
    }

    func listing(_ key: PhotoListKey) -> PhotoListing? { listings[key] }

    /// The album whose photos a list holds, if it is one and the albums have
    /// been read.
    func album(in key: PhotoListKey) -> PhotoAlbum? {
        guard let albumId = key.albumId else { return nil }
        return albums?.first { $0.id == albumId }
    }

    /// Whether the person may take this photo out of the album a list holds:
    /// their own photo when they may contribute to the album, somebody else's
    /// only when they manage it.
    func canRemove(_ photo: Photo, fromAlbumIn key: PhotoListKey) -> Bool {
        album(in: key)?.canCallerRemove(photo) ?? false
    }

    /// Shows the library narrowed to the photos of a person in the circles.
    func showPhotos(ofPerson person: OpenedPhotoPerson) {
        section = .library
        photoFilter = PhotoFilter(accountUserId: person.userId, accountName: person.name)
    }

    /// Shows the library narrowed to the photos taken near a place.
    func showPhotos(near photoNearFilter: PhotoNearFilter) {
        section = .library
        photoFilter = PhotoFilter(photoNearFilter: photoNearFilter)
    }

    /// Forgets a list that has been read, so that it is read again when it is
    /// next shown.
    func forgetListing(_ key: PhotoListKey) {
        listings[key] = nil
        forgetOverviews()
    }

    /// Forgets every list that has been read and matches.
    func forgetListings(where matches: (PhotoListKey) -> Bool) {
        let keys = listings.keys.filter(matches)
        for key in keys { listings[key] = nil }
        if !keys.isEmpty { forgetOverviews() }
    }

    /// The photos of a list that are held, newest first.
    func photos(in key: PhotoListKey) -> [Photo] { listings[key]?.photos ?? [] }
    func failureText(_ key: PhotoListKey) -> String? { failureTexts[key] }
    func hasWaitingPhotos(in key: PhotoListKey) -> Bool { listings[key]?.window.pageIndexesWithWaitingPhotos.isEmpty == false }

    /// Remembers a photo chosen in Select mode.
    func choose(_ photo: Photo) { chosenPhotos[photo.id] = photo }

    /// Lets go of the photos remembered when Select mode ends.
    func forgetChosenPhotos() { chosenPhotos = [:] }

    /// The photos with these ids: as the list holds them when it does, else as
    /// they were when chosen.
    func photos(withIds photoIds: Set<String>, in key: PhotoListKey) -> [Photo] {
        guard !photoIds.isEmpty else { return [] }
        var found = (listings[key]?.photos ?? []).filter { photoIds.contains($0.id) }
        let foundIds = Set(found.map(\.id))
        found += photoIds.subtracting(foundIds).compactMap { chosenPhotos[$0] }
        return found
    }

    func loadLibrary() async {
        library = try? await connection.photoLibrary()
        // A server that cannot find faces still has the people found before,
        // and People is offered if there are any.
        if library?.isFaceRecognitionAvailable == false, faceGroups == nil { await reloadFaceGroups(isQuiet: true) }
    }

    /// The collections the Collections menu lists: People only when faces can be
    /// found, or people were found before, or it is the one being looked at.
    var sections: [PhotoSection] {
        PhotoSection.allCases.filter { $0 != .people || isPeopleShown || section == .people }
    }

    var isPeopleShown: Bool {
        library?.isFaceRecognitionAvailable == true || !(faceGroups ?? []).isEmpty || hasHiddenPeople
    }

    // MARK: Reading a list

    /// The most photos the server gives in one page.
    private static let wholeListPageSize = 500

    /// Reads a list as far as the screen first needs: its count and its first
    /// page, or all of it for a list that is read whole.
    private func readListing(_ key: PhotoListKey) async throws -> PhotoListing {
        guard let query = key.listQuery else {
            // A search is answered whole, best match first.
            guard case .search(let words) = key else { return PhotoListing(photos: []) }
            return PhotoListing(photos: try await connection.photos(matching: words), isRanked: true)
        }
        if key.isReadWhole {
            let totalCount = try await connection.countPhotos(in: query)
            var photos: [Photo] = []
            while photos.count < totalCount {
                let page = try await connection.photos(in: query, offset: photos.count, pageSize: Self.wholeListPageSize)
                if page.isEmpty { break }
                photos += page
            }
            return PhotoListing(photos: photos)
        }
        async let totalCount = try await connection.countPhotos(in: query)
        async let firstPage = try await connection.photos(in: query, offset: 0, pageSize: PhotoPaging.pageSize)
        var window = PhotoWindow(totalCount: try await totalCount)
        window.setPage(try await firstPage, at: 0)
        return PhotoListing(window: window)
    }

    /// Reads the count and first page of a list, unless it has been read.
    func load(_ key: PhotoListKey) async {
        guard listings[key] == nil else { return }
        await readFresh(key)
    }

    /// Reads a list again. One that is shown keeps its place: the count is read
    /// again and the pages near the screen are read anew, the rest when they
    /// come near. A list read whole is read whole again.
    func reload(_ key: PhotoListKey) async {
        forgetOverviews()
        guard listings[key] != nil, !key.isReadWhole, let query = key.listQuery else {
            await readFresh(key)
            return
        }
        do {
            let totalCount = try await connection.countPhotos(in: query)
            listings[key]?.setTotalCount(totalCount)
            await readPagesNearFocus(of: key)
        } catch {
            guard !Task.isCancelled else { return }
            problemText = describe(error)
        }
    }

    private func readFresh(_ key: PhotoListKey) async {
        do {
            listings[key] = try await readListing(key)
            focusPlaces[key] = 0
            failureTexts[key] = nil
        } catch {
            guard !Task.isCancelled else { return }
            if listings[key] == nil { failureTexts[key] = describe(error) }
            problemText = describe(error)
        }
    }

    /// Says which place of a list is on screen, which reads the pages round it
    /// that are missing and lets go of the ones far from it. The grid calls it
    /// for each square that comes on screen, and the viewer for each photo.
    func showWindow(around place: Int, in key: PhotoListKey) {
        focusPlaces[key] = place
        guard let listing = listings[key], !key.isReadWhole else { return }
        let released = listing.window.pagesToRelease(around: place)
        if !released.isEmpty { listings[key]?.release(released) }
        for pageIndex in listing.window.missingPages(around: place) {
            Task { await readPage(pageIndex, in: key) }
        }
    }

    private func readPagesNearFocus(of key: PhotoListKey) async {
        guard let listing = listings[key] else { return }
        let pageIndexes = listing.window.missingPages(around: focusPlaces[key] ?? 0)
        await withTaskGroup(of: Void.self) { group in
            for pageIndex in pageIndexes { group.addTask { await self.readPage(pageIndex, in: key) } }
        }
    }

    /// Reads one page of a list, unless it is being read, and counts the list
    /// again when the page did not come as the count said it would.
    private func readPage(_ pageIndex: Int, in key: PhotoListKey) async {
        guard await readPageOnce(pageIndex, in: key), !recountingKeys.contains(key) else { return }
        recountingKeys.insert(key)
        await reload(key)
        recountingKeys.remove(key)
    }

    /// Reads one page, keeping it only when the screen is still near it and no
    /// photo moved to another place while it was on its way. True when the
    /// page held other photos than the count says the list has there, which
    /// means the list changed on the server.
    private func readPageOnce(_ pageIndex: Int, in key: PhotoListKey) async -> Bool {
        let read = PageRead(key: key, pageIndex: pageIndex)
        guard let query = key.listQuery, let listing = listings[key], !pageReadsInFlight.contains(read) else { return false }
        pageReadsInFlight.insert(read)
        defer { pageReadsInFlight.remove(read) }
        let pageSize = listing.window.pageSize
        let changeCount = listing.changeCount
        do {
            let page = try await connection.photos(in: query, offset: pageIndex * pageSize, pageSize: pageSize)
            guard let current = listings[key] else { return false }
            guard current.changeCount == changeCount else {
                // Photos moved while the page was on its way: it is read again.
                Task { showWindow(around: focusPlaces[key] ?? 0, in: key) }
                return false
            }
            let focusPageIndex = current.window.pageIndex(of: focusPlaces[key] ?? 0)
            guard abs(pageIndex - focusPageIndex) <= PhotoWindow.defaultKeep else { return false }
            listings[key]?.setPage(page, at: pageIndex)
            return page.count != min(pageSize, current.totalCount - pageIndex * pageSize)
        } catch {
            if !Task.isCancelled { problemText = describe(error) }
            return false
        }
    }

    /// While a photo of the list is still being made ready, reads the pages
    /// that have one again now and then, a little less often each time, so its
    /// picture appears without the person pulling to refresh.
    func followWaitingPhotos(in key: PhotoListKey) async {
        var attempt = 1
        while !Task.isCancelled, hasWaitingPhotos(in: key) {
            try? await Task.sleep(for: .seconds(min(30, 5 * attempt)))
            attempt += 1
            guard !Task.isCancelled, let held = listings[key] else { return }
            if key.isReadWhole {
                if let fresh = try? await readListing(key) {
                    for photo in fresh.photos { listings[key]?.replace(photo) }
                }
            } else {
                let pageIndexes = held.window.pageIndexesWithWaitingPhotos
                listings[key]?.markStale(pageIndexes)
                await withTaskGroup(of: Void.self) { group in
                    for pageIndex in pageIndexes { group.addTask { await self.readPage(pageIndex, in: key) } }
                }
            }
        }
    }

    /// Takes photos out of a list. Photos that are not held cannot be told to
    /// be in it, so the list is counted again, as it is when a page does not
    /// match its count.
    private func takeOut(_ photoIds: Set<String>, from key: PhotoListKey) {
        guard let listing = listings[key] else { return }
        let isAnyNotHeld = !photoIds.isSubset(of: listing.window.heldPhotoIds)
        listings[key]?.remove(photoIds)
        forgetOverviews()
        if isAnyNotHeld, !key.isReadWhole { Task { await reload(key) } }
    }

    // MARK: Years and Months

    /// What the Years and Months of a list have read, kept until the list
    /// changes. Nil for a list that has no Years and Months.
    func overviewReader(for key: PhotoListKey) -> PhotoOverviewReader? {
        if let reader = overviewReaders[key] { return reader }
        guard let query = key.listQuery else { return nil }
        let reader = PhotoOverviewReader(connection: connection, list: query)
        overviewReaders[key] = reader
        return reader
    }

    /// Drops what the Years and Months have read, since photos came, went or moved.
    private func forgetOverviews() {
        overviewReaders = [:]
        overviewVersion += 1
    }

    /// The place in a list of the newest photo of a period, counted from 0,
    /// which is how many photos of the list are newer than the period.
    func place(of period: PhotoPeriod, in key: PhotoListKey) async -> Int? {
        guard let query = key.listQuery else { return nil }
        do {
            return try await connection.countPhotos(in: query, newerThan: period)
        } catch {
            problemText = describe(error)
            return nil
        }
    }

    // MARK: Changing photos

    /// Marks photos favorites, or not. The Favorites list being looked at
    /// keeps a photo just un-favorited until it is left (see
    /// dropPhotosNoLongerFavorite); any other copy of that list is read anew.
    func setFavorite(_ photos: [Photo], isFavorite: Bool, in key: PhotoListKey) async {
        do {
            for photo in photos where photo.isFavorite != isFavorite {
                let updated = try await connection.setPhotoFavorite(photo.id, isFavorite: isFavorite)
                for listKey in Array(listings.keys) { listings[listKey]?.replace(updated) }
            }
            forgetListings { $0.photoCollection == .favorites && $0 != key }
        } catch {
            problemText = describe(error)
        }
    }

    func toggleFavorite(_ photo: Photo, in key: PhotoListKey) async {
        await setFavorite([photo], isFavorite: !photo.isFavorite, in: key)
    }

    /// Takes the photos that are no longer favorites out of the Favorites
    /// list, once the person has left them.
    func dropPhotosNoLongerFavorite() {
        for key in Array(listings.keys) where key.photoCollection == .favorites {
            guard let favorites = listings[key] else { continue }
            let dropped = Set(favorites.photos.filter { !$0.isFavorite }.map(\.id))
            if !dropped.isEmpty { takeOut(dropped, from: key) }
        }
    }

    /// Moves photos to the Trash; true when they went, so that a viewer leaves
    /// a photo only when it is gone.
    @discardableResult
    func moveToTrash(_ photos: [Photo]) async -> Bool {
        let photoIds = photos.map(\.id)
        do {
            try await connection.trashPhotos(photoIds)
            // A photo in the Trash is in no list but the Trash, and no album
            // counts it.
            for key in Array(listings.keys) where key.photoCollection != .trash { takeOut(Set(photoIds), from: key) }
            forgetListings { $0.photoCollection == .trash }
            library = nil
            doneText = String(localized: "Moved to Trash")
            await loadLibrary()
            if albums != nil { await albumsChanged() }
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    @discardableResult
    func moveToTrash(_ photo: Photo) async -> Bool {
        await moveToTrash([photo])
    }

    /// Takes photos out of the Trash; true when they came back.
    @discardableResult
    func restore(_ photos: [Photo]) async -> Bool {
        let photoIds = photos.map(\.id)
        do {
            try await connection.restorePhotos(photoIds)
            for key in Array(listings.keys) where key.photoCollection == .trash { takeOut(Set(photoIds), from: key) }
            forgetListings { $0.photoCollection != .trash }
            doneText = String(localized: "Restored to your library")
            await loadLibrary()
            if albums != nil { await albumsChanged() }
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    @discardableResult
    func restore(_ photo: Photo) async -> Bool {
        await restore([photo])
    }

    /// Deletes photos of the Trash for good; true when they went.
    @discardableResult
    func deleteForever(_ photos: [Photo]) async -> Bool {
        let photoIds = photos.map(\.id)
        do {
            try await connection.deletePhotos(photoIds)
            for key in Array(listings.keys) where key.photoCollection == .trash { takeOut(Set(photoIds), from: key) }
            doneText = String(localized: "Deleted forever")
            await loadLibrary()
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    @discardableResult
    func deleteForever(_ photo: Photo) async -> Bool {
        await deleteForever([photo])
    }

    func emptyTrash() async {
        do {
            try await connection.emptyPhotoTrash()
            forgetListings { $0.photoCollection == .trash && $0 != .trash }
            listings[.trash] = PhotoListing(photos: [])
            doneText = String(localized: "The Trash is empty")
            await loadLibrary()
        } catch {
            problemText = describe(error)
        }
    }

    /// Puts photos that failed back in the queue to have their previews made
    /// again, and reads them anew so the grid shows them waiting. True when
    /// the server took the request.
    @discardableResult
    func retryProcessing(_ photos: [Photo]) async -> Bool {
        do {
            try await connection.retryPhotoProcessing(photos.map(\.id))
            for photo in photos {
                if let fresh = try? await connection.photoDetail(photo.id).photo {
                    for key in Array(listings.keys) { listings[key]?.replace(fresh) }
                }
            }
            doneText = String(localized: "Trying again")
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    /// What of a photo is added to the phone's own Photos app: the original, the
    /// version edited on a phone, or the original with its video as a Live Photo.
    enum PhoneSave {
        case original, edited, livePhoto
    }

    /// Adds a photo to the phone's own Photos app: the original file, or the
    /// large preview when the server has no original for the person. A failed
    /// read is told, never answered with a smaller copy.
    func saveToPhotos(_ photo: Photo, saving phoneSave: PhoneSave = .original) async {
        guard !savingPhotoIds.contains(photo.id) else { return }
        savingPhotoIds.insert(photo.id)
        defer { savingPhotoIds.remove(photo.id) }
        do {
            switch phoneSave {
            case .original:
                let download = try await connection.downloadPhotoFile(photo)
                defer { try? FileManager.default.removeItem(at: download.fileURL.deletingLastPathComponent()) }
                try await PhotoLibrarySaver.save(fileURL: download.fileURL, isVideo: photo.isVideo)
                doneText = download.isOriginal ? String(localized: "Saved to the Photos app") : String(localized: "Saved a smaller copy to the Photos app")
            case .edited:
                let download = try await connection.downloadPhotoFile(photo, role: "edited")
                defer { try? FileManager.default.removeItem(at: download.fileURL.deletingLastPathComponent()) }
                try await PhotoLibrarySaver.save(fileURL: download.fileURL, isVideo: photo.isVideo)
                doneText = String(localized: "Saved the edited version to the Photos app")
            case .livePhoto:
                let picture = try await connection.downloadPhotoFile(photo, role: "original")
                defer { try? FileManager.default.removeItem(at: picture.fileURL.deletingLastPathComponent()) }
                let video = try await connection.downloadPhotoFile(photo, role: "liveVideo")
                defer { try? FileManager.default.removeItem(at: video.fileURL.deletingLastPathComponent()) }
                try await PhotoLibrarySaver.saveLivePhoto(pictureURL: picture.fileURL, videoURL: video.fileURL)
                doneText = String(localized: "Saved the Live Photo to the Photos app")
            }
        } catch {
            problemText = describe(error)
        }
    }

    // MARK: Photos that are somebody else's, and dates

    /// Keeps photos of a shared album as photos of the person's own. The
    /// library is read again where it is held, since it has more photos now.
    func saveToLibrary(_ photos: [Photo]) async {
        let others = photos.filter { !$0.isOwnedByCaller }
        guard !others.isEmpty else { return }
        savingPhotoIds.formUnion(others.map(\.id))
        defer { savingPhotoIds.subtract(others.map(\.id)) }
        do {
            for photo in others { _ = try await connection.savePhotoToLibrary(photo.id) }
            doneText = others.count == 1 ? String(localized: "Saved to your library") : String(localized: "Saved \(others.count) photos to your library")
            await loadLibrary()
            for key in Array(listings.keys) where key.photoCollection == .library || key.photoCollection == .favorites { await reload(key) }
        } catch {
            problemText = describe(error)
        }
    }

    /// Places a photo at another date. In the list the viewer is paging
    /// through, the pages held are read again and the photo is looked for
    /// where its new date puts it (see `movedPhoto`), so the viewer stays on
    /// the photo even when the new date puts it far from where it was; the
    /// other lists are forgotten and read again when next shown.
    func changeDate(of photo: Photo, to date: Date, in key: PhotoListKey) async -> Bool {
        do {
            let text = PhotoDateChange.takenAtText(for: date, photo: photo)
            let changed = try await connection.changePhotoDate(photo.id, takenAtText: text)
            listings[key]?.replace(changed)
            if let query = key.listQuery, !key.isReadWhole, let moment = PhotoTimeline.timelineMoment(of: changed) {
                await followMove(of: changed, to: moment, in: key, query: query)
            }
            for listKey in Array(listings.keys) where listKey != key { forgetListing(listKey) }
            if albums != nil { await reloadAlbums() }
            doneText = String(localized: "Changed the date")
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    /// Reads the pages round the place the new date of a photo puts it at, which
    /// is counted from the photos newer than it, and says where it is held.
    private func followMove(of photo: Photo, to moment: Date, in key: PhotoListKey, query: PhotoListQuery) async {
        let countedPlace = try? await connection.countPhotos(in: query, newerThanMoment: moment)
        listings[key]?.markAllStale()
        focusPlaces[key] = countedPlace ?? focusPlaces[key] ?? 0
        await readPagesNearFocus(of: key)
        if let place = listings[key]?.window.place(of: photo.id) {
            movedPhoto = PhotoMove(listKey: key, photoId: photo.id, place: place)
        }
    }

    /// Says where photos were taken, at a city the person picked. True when
    /// the server took it. The photos held in the lists are read anew, so that
    /// Info and the next change see the new place.
    func changeLocation(of photos: [Photo], to place: PhotoPlace) async -> Bool {
        do {
            try await connection.setPhotoLocation(photoIds: photos.map(\.id), latitude: place.latitude, longitude: place.longitude)
            await refreshHeldPhotos(changed: photos)
            doneText = String(localized: "Location changed")
            return true
        } catch {
            problemText = describe(error)
            // The photos go in batches of 500, and the batches before the
            // one that failed are already changed.
            await refreshHeldPhotos(changed: photos)
            return false
        }
    }

    /// Takes the place off photos, for good: it is not put back when the
    /// photo's file is read again. True when the server took it.
    func removeLocation(of photos: [Photo]) async -> Bool {
        do {
            try await connection.removePhotoLocation(photoIds: photos.map(\.id))
            await refreshHeldPhotos(changed: photos)
            doneText = String(localized: "Location removed")
            return true
        } catch {
            problemText = describe(error)
            // The photos go in batches of 500, and the batches before the
            // one that failed are already changed.
            await refreshHeldPhotos(changed: photos)
            return false
        }
    }

    /// Reads photos whose place changed anew into every list that holds them.
    /// A few are read one by one; for more, each list is read again, the pages
    /// near the screen now and the others when they come near. A list read whole
    /// keeps its photos, so a viewer open over it does not lose its place.
    private func refreshHeldPhotos(changed photos: [Photo]) async {
        if photos.count <= 20 {
            for photo in photos {
                if let fresh = try? await connection.photoDetail(photo.id).photo {
                    for key in Array(listings.keys) { listings[key]?.replace(fresh) }
                }
            }
        } else {
            for key in Array(listings.keys) {
                guard listings[key] != nil else { continue }
                if key.isReadWhole {
                    if let fresh = try? await readListing(key) {
                        for photo in fresh.photos { listings[key]?.replace(photo) }
                    }
                } else {
                    listings[key]?.markAllStale()
                    await readPagesNearFocus(of: key)
                }
            }
        }
        if hasReadSuggestions { await reloadSuggestions() }
    }

    /// Reads the circles the person is in, once, for the albums that can be
    /// made for one. A failure leaves the choice out.
    func loadCircles() async {
        guard circles.isEmpty, let found = try? await connection.circles() else { return }
        circles = found
    }

    // MARK: Albums

    /// Reads the albums, unless they have been read.
    func loadAlbums() async {
        guard albums == nil else { return }
        await reloadAlbums()
    }

    /// Reads the albums again.
    func reloadAlbums() async {
        do {
            albums = try await connection.photoAlbums()
            albumsFailureText = nil
        } catch {
            guard !Task.isCancelled else { return }
            if albums == nil { albumsFailureText = describe(error) }
            problemText = describe(error)
        }
    }

    /// Reads the suggestions again. They are a help, not the page: a failure
    /// to find them leaves the albums as they are.
    func reloadSuggestions() async {
        guard let found = try? await connection.photoAlbumSuggestions() else { return }
        suggestions = found
        hasReadSuggestions = true
        await loadSuggestionSamples()
    }

    /// What the Albums section needs on arriving: the albums and the
    /// suggestions, each read once.
    func loadAlbumsSection() async {
        await loadAlbums()
        if !hasReadSuggestions { await reloadSuggestions() }
    }

    /// Reads the albums and the suggestions anew, on a pull to refresh.
    func refreshAlbumsSection() async {
        await reloadAlbums()
        await reloadSuggestions()
    }

    /// After photos move in or out of albums: the albums, and the suggestions
    /// if they have been read, since photos in an album are no longer
    /// suggested.
    private func albumsChanged() async {
        await reloadAlbums()
        if hasReadSuggestions { await reloadSuggestions() }
    }

    /// The small pictures a suggestion is shown by, read once each.
    private func loadSuggestionSamples() async {
        let photoIds = suggestions.flatMap { Array($0.samplePhotoIds.prefix(PhotoAlbumSuggestion.shownSampleCount)) }.filter { suggestionSamples[$0] == nil }
        let connection = connection
        await withTaskGroup(of: Photo?.self) { group in
            for photoId in photoIds {
                group.addTask { try? await connection.photoDetail(photoId).photo }
            }
            for await photo in group {
                if let photo { suggestionSamples[photo.id] = photo }
            }
        }
    }

    /// Makes an album holding the photos, which may be none, from a title the
    /// person gave.
    func createAlbum(title: String, photos: [Photo], circle: PeopleCircle? = nil) async {
        do {
            let created = try await connection.createPhotoAlbum(title: title, photoIds: photos.map(\.id), circleId: circle?.id)
            doneText = String(localized: "Created “\(created.albumTitle)”")
            await albumsChanged()
        } catch {
            problemText = describe(error)
        }
    }

    /// Makes an album of the photos a suggestion covers.
    func createAlbum(title: String, from suggestion: PhotoAlbumSuggestion) async {
        do {
            let photoIds = try await connection.photoIds(of: suggestion)
            let created = try await connection.createPhotoAlbum(title: title, photoIds: photoIds)
            doneText = String(localized: "Created “\(created.albumTitle)”")
            await albumsChanged()
        } catch {
            problemText = describe(error)
        }
    }

    func add(_ photos: [Photo], to album: PhotoAlbum) async {
        do {
            let addedCount = try await connection.addPhotos(photos.map(\.id), toAlbum: album.id)
            listings[.album(album.id)] = nil
            doneText = addedCount == 0 ? String(localized: "Already in “\(album.albumTitle)”") : String(localized: "Added to “\(album.albumTitle)”")
            await albumsChanged()
        } catch {
            problemText = describe(error)
        }
    }

    /// Takes photos out of an album, which leaves them in the library; true
    /// when they came out, so that a viewer leaves a photo only when it is gone.
    @discardableResult
    func remove(_ photos: [Photo], fromAlbum albumId: String) async -> Bool {
        do {
            try await connection.removePhotos(photos.map(\.id), fromAlbum: albumId)
            takeOut(Set(photos.map(\.id)), from: .album(albumId))
            doneText = String(localized: "Removed from the album")
            await albumsChanged()
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    func rename(_ album: PhotoAlbum, to title: String) async {
        do {
            let renamed = try await connection.renamePhotoAlbum(album.id, title: title)
            albums = albums?.map { $0.id == renamed.id ? renamed : $0 }
            await reloadAlbums()
        } catch {
            problemText = describe(error)
        }
    }

    /// Deletes an album; true when it is gone. Its photos stay in the library.
    func delete(_ album: PhotoAlbum) async -> Bool {
        do {
            try await connection.deletePhotoAlbum(album.id)
            albums?.removeAll { $0.id == album.id }
            listings[.album(album.id)] = nil
            doneText = String(localized: "Deleted the album")
            return true
        } catch {
            problemText = describe(error)
            return false
        }
    }

    func setCover(of album: PhotoAlbum, to photo: Photo) async {
        do {
            let changed = try await connection.setPhotoAlbumCover(album.id, photoId: photo.id)
            albums = albums?.map { $0.id == changed.id ? changed : $0 }
            doneText = String(localized: "Album cover changed")
        } catch {
            problemText = describe(error)
        }
    }

    /// Asks for an album's title on the screen that raised the request.
    func requestAlbumTitle(_ purpose: AlbumTitleRequest.Purpose, scope: AlbumTitleRequest.Scope) {
        albumTitleRequest = AlbumTitleRequest(purpose: purpose, scope: scope)
    }

    /// What the title the person gave is used for.
    func submit(_ request: AlbumTitleRequest, title: String) async {
        switch request.purpose {
        case .new: await createAlbum(title: title, photos: [])
        case .newForCircle(let circle): await createAlbum(title: title, photos: [], circle: circle)
        case .newWith(let photos): await createAlbum(title: title, photos: photos)
        case .suggestion(let suggestion): await createAlbum(title: title, from: suggestion)
        case .rename(let album): await rename(album, to: title)
        }
    }
}

/// PhotoLoadID is what the screen loads for: the section, and the list it shows,
/// which a kind, a date or a place filter changes without the section changing.
/// Loading is started again whenever either changes.
private struct PhotoLoadID: Equatable {
    let section: PhotoSection
    let key: PhotoListKey?
}

/// PhotoFollowID is what a screen follows waiting photos for: the list, and
/// whether any photo of it is still being made ready.
private struct PhotoFollowID: Equatable {
    let key: PhotoListKey?
    let hasWaitingPhotos: Bool
}

extension PhotosModel {
    /// The model the app shell holds for the Photos part. In a debug build a
    /// screenshot launch argument can start it on another collection or with a filter.
    static func start(connection: Connection) -> PhotosModel {
        let model = PhotosModel(connection: connection)
        #if DEBUG
            // `-TeaNodeScreen photos-trash` opens on the Trash, and
            // `photos-albums` on the Albums.
            if DemoServer.isRequested, DemoServer.screen == "photos-trash" || DemoServer.screen == "photos-trash-select" { model.section = .trash }
            if DemoServer.isRequested, DemoServer.screen == "photos-albums" || DemoServer.screen == "photos-album" { model.section = .albums }
            if DemoServer.isRequested, DemoServer.screen == "photos-people" || DemoServer.screen == "photos-person" { model.section = .people }
            // `photos-documents` is the Documents collection, and `photos-document-viewer` a kept document's Info.
            if DemoServer.isRequested, DemoServer.screen == "photos-documents" || DemoServer.screen == "photos-document-viewer" { model.section = .documents }
            if DemoServer.isRequested, ["photos-shared-albums", "photos-share", "photos-share-stop", "photos-shared-album", "photos-shared-viewer", "photos-shared-info", "photos-new-circle-album"]
                .contains(DemoServer.screen ?? "")
            {
                model.section = .albums
            }
            // `photos-near` is the library narrowed to the photos taken near the place of the first photo.
            if DemoServer.isRequested, DemoServer.screen == "photos-near" {
                model.photoFilter = PhotoFilter(photoNearFilter: PhotoNearFilter(latitudeDegrees: DemoServer.demoRiversideLatitude, longitudeDegrees: DemoServer.demoRiversideLongitude, placeName: "Riverside Park"))
            }
            // `photos-filter` is the library narrowed to videos, and `photos-filter-dates` has the days to choose over it.
            if DemoServer.isRequested, DemoServer.screen == "photos-filter" || DemoServer.screen == "photos-filter-dates" {
                model.photoFilter = PhotoFilter(photoKindFilter: .video)
            }
        #endif
        return model
    }
}

/// OpenedPhoto is the photo the viewer was opened on.
struct OpenedPhoto: Identifiable {
    let id: String
}

/// PhotosScreen is the person's photo library: a title with the days of
/// the photos on screen under it, an edge to edge grid (or a picture for each
/// month or year), a Select mode, Years, Months and All with Search floating at
/// the bottom, and a viewer for one photo. The collections are in the menu under
/// the title; Photo backup is in the More menu of the bar.
struct PhotosScreen: View {
    /// Owned by the app shell, which also opens the library on a filter or a person.
    @Bindable var model: PhotosModel
    /// Whether the photo backup screen is pushed; the More menu's Photo backup item sets it. It is
    /// pushed on the collection that was open, so the back button returns there.
    @State private var isShowingBackup = false
    @State private var opened: OpenedPhoto?
    @State private var isConfirmingEmptyTrash = false
    @State private var isSelecting = false
    @State private var selectedPhotoIds: Set<String> = []
    @State private var isConfirmingTrashOfSelection = false
    @State private var isConfirmingDeleteOfSelection = false
    /// What is typed in the library's search field.
    @State private var searchText = ""
    /// Whether the search field is out: the Search button at the bottom brings it up.
    @State private var isSearchPresented = false
    @State private var isChoosingDates = false
    /// The days the photos on screen were taken on, as "Oct 3 to 6, 2026": kept up
    /// as the grid scrolls. Empty until the grid has said what is on screen.
    @State private var dateRangeText = ""
    /// The place in the list the grid is to scroll to once it is on screen: where
    /// the month or year that was pressed in Months or Years begins.
    @State private var pendingJumpPlace: Int?
    @Environment(AppModel.self) private var app
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    /// The person (group of faces) pushed on People, so Back lands there.
    @State private var openedPersonFaceGroupId: String?
    #if DEBUG
        @State private var isDemoViewerOpened = false
        @State private var isDemoAlbumOpened = false
        @State private var isDemoPersonOpened = false
    #endif

    init(model: PhotosModel) {
        self.model = model
        #if DEBUG
            // `-TeaNodeScreen photos-select` starts in Select mode with two photos chosen.
            if DemoServer.isRequested, DemoServer.screen == "photos-select" {
                _isSelecting = State(initialValue: true)
                _selectedPhotoIds = State(initialValue: ["demo-02", "demo-05"])
            }
            // `photos-trash-select` is the same in the Trash, with its own actions,
            // and `photos-search` has the words typed in the library's search.
            if DemoServer.isRequested, DemoServer.screen == "photos-trash-select" {
                _isSelecting = State(initialValue: true)
                _selectedPhotoIds = State(initialValue: ["demo-t1"])
            }
            if DemoServer.isRequested, DemoServer.screen == "photos-search" {
                _searchText = State(initialValue: "harbor")
                _isSearchPresented = State(initialValue: true)
            }
            if DemoServer.isRequested, DemoServer.screen == "photos-filter-dates" { _isChoosingDates = State(initialValue: true) }
        #endif
    }

    /// The words searched for: only the library is searched.
    private var searchWords: String? { model.section == .library ? PhotoSearch.words(from: searchText) : nil }

    /// The list of photos on show; nil under Albums and People.
    private var key: PhotoListKey? {
        if let searchWords { return .search(searchWords) }
        guard let collection = model.section.collection else { return nil }
        return model.photoFilter.isActive ? .filtered(collection, model.photoFilter) : .collection(collection)
    }
    private var listing: PhotoListing? { key.flatMap { model.listing($0) } }
    private var isListEmpty: Bool { listing?.isEmpty ?? true }
    private var selectedPhotos: [Photo] { key.map { model.photos(withIds: selectedPhotoIds, in: $0) } ?? [] }
    private var canSelect: Bool { (model.section == .library || model.section == .favorites || model.section == .trash) && !isListEmpty }

    /// Whether the switch of Years, Months and All is offered: for the library
    /// and the favorites, not while words are searched for or photos are chosen.
    private var isScaleOffered: Bool {
        (model.section == .library || model.section == .favorites) && searchWords == nil && !isSelecting
    }

    /// How much of the library the switch at the bottom shows. The app holds
    /// it, as the tab bar draws the switch on a phone.
    private var scale: PhotoScale {
        get { app.photoScale }
        nonmutating set { app.photoScale = newValue }
    }

    /// How much of the list is shown: every photo wherever the switch is not offered.
    private var activeScale: PhotoScale { isScaleOffered ? scale : .all }

    /// What the bar at the bottom floats over the list: the switch, and under
    /// the library the Search button. It gives way to the search field and to the
    /// bar of Select mode.
    private var isBottomBarShown: Bool { isScaleOffered && !isSearchPresented }

    /// Whether the tab bar holds the switch rather than the screen: on a phone,
    /// where the bar can collapse and take it in beside its tabs.
    private var isScaleInTabBar: Bool { PhotoScaleAccessory.isUsed(horizontalSizeClass: horizontalSizeClass) }

    /// How many photos from the top are read for the date range before the grid
    /// has said which are on screen.
    private static let firstScreenPhotoCount = 15

    /// The days of the photos on screen, under the title. The Trash is listed by
    /// when photos were moved there, and a search by match, so neither has one.
    private var subtitleText: String {
        guard activeScale == .all, !isSelecting, searchWords == nil, model.section != .trash, key != nil else { return "" }
        if !dateRangeText.isEmpty { return dateRangeText }
        return PhotoOverview.dateRangeText(of: Array((listing?.photos ?? []).prefix(Self.firstScreenPhotoCount))) ?? ""
    }

    /// Keeps the range under the title to the photos the grid has on screen.
    private func updateDateRange(visiblePlaces: [Int]) {
        guard activeScale == .all, let listing else { return }
        let visiblePhotos = visiblePlaces.compactMap { listing.photo(at: $0) }
        guard !visiblePhotos.isEmpty, let text = PhotoOverview.dateRangeText(of: visiblePhotos), text != dateRangeText else { return }
        dateRangeText = text
    }

    var body: some View {
        NavigationStack {
            content
                .modifier(LibrarySearch(isActive: model.section == .library, text: $searchText, isPresented: $isSearchPresented))
                // The title is the collection on show, with the days of the photos on screen under
                // it; tapping the title opens the menu of the other collections.
                .navigationTitle(isSelecting ? selectionTitle : model.section.title)
                .navigationSubtitle(subtitleText)
                // Select mode has a bar of its own at the bottom.
                .toolbarVisibility(isSelecting ? .hidden : .automatic, for: .tabBar)
                .titleMenu {
                    if !isSelecting {
                        Picker("Collections", selection: $model.section) {
                            ForEach(model.sections) { collection in
                                Label(collection.title, systemImage: collection.symbolName).tag(collection)
                            }
                        }
                    }
                }
                .safeAreaInset(edge: .top, spacing: 0) {
                    // One column, so the visit window's chip sits under the others rather than over them.
                    VStack(spacing: 0) {
                        // A search lists by its words alone, so the filters' chips are put away while it does.
                        if model.section.collection != nil, searchWords == nil,
                            model.photoFilter.photoNearFilter != nil || !(model.photoFilter.accountUserId ?? "").isEmpty
                        {
                            VStack(spacing: 8) {
                                if let photoNearFilter = model.photoFilter.photoNearFilter {
                                    PhotoNearChip(photoNearFilter: photoNearFilter) {
                                        model.photoFilter.photoNearFilter = nil
                                    }
                                }
                                if !(model.photoFilter.accountUserId ?? "").isEmpty {
                                    PhotoPersonChip(personName: model.photoFilter.accountName) {
                                        model.photoFilter.accountUserId = nil
                                        model.photoFilter.accountName = ""
                                    }
                                }
                            }
                            .padding(.horizontal)
                            .padding(.bottom, 8)
                        }
                        if model.photoFilter.takenAfter != nil || model.photoFilter.takenBefore != nil, model.section.collection != nil {
                            PhotoWindowChip(takenAfter: model.photoFilter.takenAfter, takenBefore: model.photoFilter.takenBefore) {
                                model.photoFilter.takenAfter = nil
                                model.photoFilter.takenBefore = nil
                            }
                            .padding(.horizontal)
                            .padding(.bottom, 8)
                        }
                    }
                }
                .safeAreaInset(edge: .bottom, spacing: 0) {
                    if isBottomBarShown, !isScaleInTabBar {
                        PhotoScaleBar(scale: Bindable(app).photoScale)
                        .padding(.horizontal)
                        .padding(.bottom, 8)
                    }
                }
                .toolbar { toolbarContent }
                .refreshable {
                    if let key {
                        await model.reload(key)
                    } else if model.section == .people {
                        await model.reloadFaceGroups()
                    } else {
                        await model.refreshAlbumsSection()
                    }
                }
                // The words are asked of the server a moment after the typing
                // stops; an answer to words no longer typed is forgotten.
                .task(id: searchWords) {
                    guard let searchWords else {
                        model.forgetListings { $0.isSearch }
                        return
                    }
                    try? await Task.sleep(for: .milliseconds(350))
                    guard !Task.isCancelled else { return }
                    model.forgetListings { $0.isSearch && $0 != .search(searchWords) }
                    await model.load(.search(searchWords))
                }
                // Reads the list on show, and again when a filter changes which list
                // that is: the section alone would leave a narrowed list unread.
                .task(id: PhotoLoadID(section: model.section, key: key)) {
                    if let key {
                        // A search is asked for by the task above, after a pause.
                        if !key.isSearch { await model.load(key) }
                    } else if model.section == .people {
                        await model.loadFaceGroups()
                    } else {
                        await model.loadAlbumsSection()
                    }
                }
                .task(id: PhotoFollowID(key: key, hasWaitingPhotos: key.map { model.hasWaitingPhotos(in: $0) } ?? false)) {
                    if let key, model.hasWaitingPhotos(in: key) { await model.followWaitingPhotos(in: key) }
                }
                .onChange(of: key) { _, _ in dateRangeText = "" }
                .onChange(of: scale) { _, _ in dateRangeText = "" }
                // The tab bar shows the switch while the library is on screen
                // and offers it.
                .onChange(of: isBottomBarShown, initial: true) { _, isShown in app.isPhotoScaleOffered = isShown }
                .onAppear { app.isPhotoScaleOffered = isBottomBarShown }
                .onDisappear { app.isPhotoScaleOffered = false }
                .navigationDestination(isPresented: $isShowingBackup) { PhotoBackupView(connection: model.connection) }
                .navigationDestination(item: $openedPersonFaceGroupId) { photoFaceGroupId in
                    PhotoPersonScreen(model: model, photoFaceGroupId: photoFaceGroupId)
                }
                // Typing in the search field changes the list under the chosen photos.
                .onChange(of: searchWords) { _, _ in endSelection() }
                .onChange(of: model.photoFilter) { _, _ in endSelection() }
                // "Photos taken near here" shows the library, so words typed in its search are put away.
                .onChange(of: model.photoFilter.photoNearFilter) { _, photoNearFilter in
                    if photoNearFilter != nil { searchText = "" }
                }
                // Photos of a person show the library, so words typed in its search are put away.
                .onChange(of: model.photoFilter.accountUserId) { _, accountUserId in
                    if accountUserId != nil { searchText = "" }
                }
                // Photos opened from a visit show the visit's photos, so old search words are put away.
                .onChange(of: model.photoFilter.takenAfter) { _, takenAfter in
                    if takenAfter != nil { searchText = "" }
                }
                .onAppear {
                    if model.photoFilter.takenAfter != nil { searchText = "" }
                }
                .sheet(isPresented: $isChoosingDates) { PhotoDateFilterSheet(model: model) }
                .albumTitleAlert(model: model, scope: .library, isActive: opened == nil)
                #if DEBUG
                    .navigationDestination(isPresented: $isDemoAlbumOpened) {
                        if let demoAlbum { PhotoAlbumScreen(model: model, albumId: demoAlbum.id) }
                    }
                    .navigationDestination(isPresented: $isDemoPersonOpened) {
                        if let first = model.faceGroups?.first { PhotoPersonScreen(model: model, photoFaceGroupId: first.id) }
                    }
                #endif
        }
        // A collection chosen in the Collections menu opens on its own first page: an album
        // or a person opened in the collection before is not left on top of it.
        .id(model.section)
        .onChange(of: model.section) { _, _ in
            endSelection()
            isSearchPresented = false
            // The rebuilt stack does not see the list change, so the days of the
            // last collection's photos are cleared here.
            dateRangeText = ""
            // A collection can be chosen while Photo backup is shown; it must not
            // leave the backup screen on top of it.
            isShowingBackup = false
            openedPersonFaceGroupId = nil
        }
        // Initially too: the section is drawn after the request was made.
        .onChange(of: app.openedPhotoPerson, initial: true) { _, person in
            guard let person else { return }
            app.openedPhotoPerson = nil
            searchText = ""
            isSearchPresented = false
            model.showPhotos(ofPerson: person)
        }
        // The words the Search tab's Show all in Photos carries.
        .onChange(of: app.openedPartSearch, initial: true) { _, search in
            guard let search, search.area == .photos else { return }
            app.openedPartSearch = nil
            model.section = .library
            searchText = search.words
            isSearchPresented = true
        }
        // A photo the Search tab found: the library searched for the words, and the viewer on the photo.
        .onChange(of: app.openedSearchedPhoto, initial: true) { _, searchedPhoto in
            guard let searchedPhoto else { return }
            app.openedSearchedPhoto = nil
            model.section = .library
            searchText = searchedPhoto.words
            isSearchPresented = true
            Task {
                await model.load(.search(PhotoSearch.words(from: searchedPhoto.words) ?? searchedPhoto.words))
                opened = OpenedPhoto(id: searchedPhoto.photoId)
            }
        }
        // Read once for the whole screen, not again for each collection.
        .task { await model.loadLibrary() }
        // The albums the Add to Album menus list, and the circles an album can be for.
        .task { await model.loadAlbums() }
        .task { await model.loadCircles() }
        .fullScreenCover(item: $opened) { opened in
            PhotoViewer(model: model, listKey: key ?? .library, openedPhotoId: opened.id)
        }
        .toast(done: $model.doneText, problem: $model.problemText, buttons: $model.doneButtons)
        #if DEBUG
            // `-TeaNodeScreen photos-album` opens the first album, `photos-share` the same with its
            // share sheet over it (`photos-share-stop` with the question before a share is stopped), and
            // `photos-shared-album`, `photos-shared-viewer` and `photos-shared-info` the first album
            // another person shared (the viewer over its first photo, and Info over that).
            .task(id: model.albums?.map(\.id)) {
                if DemoServer.isRequested, ["photos-album", "photos-share", "photos-share-stop", "photos-shared-album", "photos-shared-viewer", "photos-shared-info"].contains(DemoServer.screen ?? ""),
                    demoAlbum != nil
                {
                    isDemoAlbumOpened = true
                }
            }
            // `-TeaNodeScreen photos-new-circle-album` asks for the title of an album for the first circle.
            .task(id: model.circles.map(\.id)) {
                if DemoServer.isRequested, DemoServer.screen == "photos-new-circle-album", let circle = model.circles.first {
                    model.requestAlbumTitle(.newForCircle(circle), scope: .library)
                }
            }
            // `-TeaNodeScreen photos-person` opens the first person.
            .task(id: model.faceGroups?.first?.id) {
                if DemoServer.isRequested, DemoServer.screen == "photos-person", model.faceGroups?.first != nil { isDemoPersonOpened = true }
            }
            // `-TeaNodeScreen photos-viewer` opens the viewer on the first photo,
            // `photos-viewer-described` and `photos-viewer-info` open it with Info over it,
            // `photos-viewer-hidden` opens it with the bars hidden,
            // `photos-video-viewer` opens it on a video, and
            // `photos-viewer-failed` opens Info over a photo that could not be made ready.
            .task(id: [model.photos(in: .library).first?.id, model.photos(in: .collection(.documents)).first?.id]) {
                let screen = DemoServer.screen
                guard DemoServer.isRequested, ["photos-viewer", "photos-viewer-described", "photos-viewer-info", "photos-viewer-hidden", "photos-video-viewer", "photos-viewer-failed", "photos-change-date", "photos-location", "photos-document-viewer"].contains(screen ?? ""), !isDemoViewerOpened else { return }
                let photoId: String?
                switch screen {
                case "photos-viewer-failed": photoId = model.photos(in: .library).first(where: \.isFailed)?.id
                case "photos-video-viewer": photoId = model.photos(in: .library).first(where: \.isVideo)?.id
                case "photos-document-viewer": photoId = model.photos(in: .collection(.documents)).first?.id
                default: photoId = model.photos(in: .library).first?.id
                }
                if let photoId {
                    isDemoViewerOpened = true
                    opened = OpenedPhoto(id: photoId)
                }
            }
        #endif
    }

    #if DEBUG
        /// The album the demo screens open on: another person's for the shared ones.
        private var demoAlbum: PhotoAlbum? {
            if ["photos-shared-album", "photos-shared-viewer", "photos-shared-info"].contains(DemoServer.screen ?? "") { return model.albums?.first { !$0.isOwnedByCaller } }
            return model.albums?.first
        }
    #endif

    private var selectionTitle: String {
        selectedPhotoIds.isEmpty ? String(localized: "Select photos") : String(localized: "\(selectedPhotoIds.count) Selected")
    }

    private func endSelection() {
        isSelecting = false
        selectedPhotoIds = []
        model.forgetChosenPhotos()
    }

    @ToolbarContentBuilder
    private var toolbarContent: some ToolbarContent {
        if isSelecting {
            ToolbarItem(placement: .primaryAction) {
                Button("Done") { endSelection() }
            }
            if model.section == .trash {
                PhotoTrashSelectionToolbar(model: model, selectedPhotos: selectedPhotos, isConfirmingDelete: $isConfirmingDeleteOfSelection, onEnd: endSelection)
            } else if let key {
                PhotoSelectionToolbar(
                    model: model, selectedPhotos: selectedPhotos, listKey: key, scope: .library, isConfirmingTrash: $isConfirmingTrashOfSelection,
                    onEnd: endSelection)
            }
        } else {
            MoreBackButton()
            // The collections are in the menu under the title; the bar has the filter, Select and what is
            // particular to a collection.
            if model.section == .albums {
                ToolbarItem(placement: .primaryAction) {
                    NewAlbumMenu(model: model)
                }
            } else if model.section != .people {
                if searchWords == nil {
                    ToolbarItem(placement: .primaryAction) {
                        PhotoFilterMenu(model: model, isChoosingDates: $isChoosingDates)
                    }
                }
                // The filter and Select share one glass capsule, as at the top of
                // the Photos app.
                if canSelect {
                    ToolbarItem(placement: .primaryAction) {
                        // An icon like the others in the bar, the circled check
                        // the size of the circled filter beside it.
                        Button("Select", systemImage: "checkmark.circle") {
                            scale = .all
                            isSelecting = true
                        }
                    }
                }
            }
            // One More button on every collection, in the capsule of the buttons beside it. It holds
            // what is particular to the collection first and Photo backup last.
            ToolbarItem(placement: .primaryAction) {
                moreMenu
            }
        }
    }

    /// The More menu of the bar: the collection's own items, then Photo backup, which pushes its screen
    /// on top of the collection so that the back button returns to it.
    private var moreMenu: some View {
        Menu {
            if model.section == .people, model.hasHiddenPeople || model.isHiddenPeopleShown {
                // With nobody hidden there is nothing to switch, so the item is left out; it stays
                // while the switch is on, so that it can be turned off again.
                Toggle("Show hidden", systemImage: "eye.slash", isOn: Bindable(model).isHiddenPeopleShown)
            }
            if model.section == .trash, !isListEmpty {
                Button("Empty Trash", systemImage: "trash", role: .destructive) { isConfirmingEmptyTrash = true }
                    .tint(.red)
            }
            if hasOwnMoreItems {
                Divider()
            }
            Button("Photo backup", systemImage: "icloud.and.arrow.up") { isShowingBackup = true }
        } label: {
            Label("More", systemImage: "ellipsis")
        }
        .confirmationDialog("Empty the Trash?", isPresented: $isConfirmingEmptyTrash, titleVisibility: .visible) {
            Button("Delete forever", role: .destructive) { Task { await model.emptyTrash() } }
        } message: {
            Text("These photos will be deleted forever. This cannot be undone.")
        }
    }

    /// Whether the collection has items of its own in the More menu, which Photo backup is then
    /// separated from.
    private var hasOwnMoreItems: Bool {
        switch model.section {
        case .people: model.hasHiddenPeople || model.isHiddenPeopleShown
        case .trash: !isListEmpty
        default: false
        }
    }

    @ViewBuilder
    private var content: some View {
        if let key {
            if let listing = model.listing(key) {
                if listing.isEmpty {
                    ScrollView {
                        if let searchWords {
                            ContentUnavailableView.search(text: searchWords)
                                .containerRelativeFrame(.vertical)
                        } else if model.photoFilter.isActive {
                            ContentUnavailableView {
                                Label("No photos match your filters", systemImage: "line.3.horizontal.decrease.circle")
                            } actions: {
                                Button("Clear filters") { model.photoFilter = PhotoFilter() }
                                    .buttonStyle(.borderedProminent)
                            }
                            .containerRelativeFrame(.vertical)
                        } else {
                            PhotosEmptyView(
                                collection: model.section.collection ?? .library, trashRetentionDays: model.library?.trashRetentionDays,
                                backupConnection: model.connection
                            )
                            .containerRelativeFrame(.vertical)
                        }
                    }
                } else {
                    photosScroll(listing: listing, key: key)
                }
            } else if let failureText = model.failureText(key) {
                ScrollView {
                    PhotosFailedView(failureText: failureText) {
                        Task { await model.reload(key) }
                    }
                    .containerRelativeFrame(.vertical)
                }
            } else {
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        } else if model.section == .people {
            PhotoPeopleView(model: model)
        } else {
            PhotoAlbumsView(model: model)
        }
    }
}

extension PhotosScreen {
    /// The photos of a list, as the grid of every photo or as a picture for each
    /// month or year. A press on a month or a year goes to the grid, scrolled to
    /// where it begins.
    @ViewBuilder
    fileprivate func photosScroll(listing: PhotoListing, key: PhotoListKey) -> some View {
        ScrollViewReader { proxy in
            ScrollView {
                if model.section == .trash, let retentionDays = model.library?.trashRetentionDays, retentionDays > 0 {
                    Text("Photos in the Trash are deleted forever after \(retentionDays) days.")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal)
                        .padding(.bottom, 4)
                }
                switch activeScale {
                case .all:
                    PhotoGrid(
                        listing: listing, listKey: key, model: model, scope: .library, isSelecting: isSelecting, selectedPhotoIds: $selectedPhotoIds,
                        trashRetentionDays: model.library?.trashRetentionDays
                    ) { photo in
                        opened = OpenedPhoto(id: photo.id)
                    }
                    .onAppear {
                        // Coming from a month or a year: scroll to where it begins.
                        guard let place = pendingJumpPlace else { return }
                        pendingJumpPlace = nil
                        model.showWindow(around: place, in: key)
                        proxy.scrollTo(place, anchor: .top)
                    }
                case .months:
                    PhotoOverviewList(kind: .months, listKey: key, model: model) { period in
                        jump(to: period, in: key)
                    }
                case .years:
                    PhotoOverviewList(kind: .years, listKey: key, model: model) { period in
                        jump(to: period, in: key)
                    }
                }
                // What the library holds, under the last photo, as the dashboard counts it.
                if model.section == .library, searchWords == nil, !model.photoFilter.isActive, let library = model.library {
                    PhotoLibrarySummary(library: library)
                }
            }
            // The grid says which squares are on screen; the first and last photos of them are the days under the title.
            .onScrollTargetVisibilityChange(idType: Int.self, threshold: 0.4) { visiblePlaces in
                updateDateRange(visiblePlaces: visiblePlaces)
            }
        }
    }

    /// Shows the grid of every photo, scrolled to where a month or a year begins:
    /// the place of its newest photo is how many photos of the list are newer.
    fileprivate func jump(to period: PhotoPeriod, in key: PhotoListKey) {
        Task {
            guard let place = await model.place(of: period, in: key) else { return }
            pendingJumpPlace = place
            scale = .all
        }
    }
}

/// LibrarySearch puts the search field on the library: the same words as the
/// dashboard's field, over the same search. It is applied only where it
/// searches (not under Favorites, Albums, People or Trash, and not while
/// choosing photos).
private struct LibrarySearch: ViewModifier {
    let isActive: Bool
    @Binding var text: String
    /// Whether the field is out. The Search tab's Search Photos brings it up
    /// with the words; until then there is no field.
    @Binding var isPresented: Bool

    func body(content: Content) -> some View {
        // Only while it is out or holds a search: attached all the time, the
        // system shows the field above the grid, a second way to what the
        // Search tab does.
        if isActive && (isPresented || !text.isEmpty) {
            // The field is narrow: it says "Search photos", as the dashboard's
            // does, and VoiceOver reads what it looks through.
            content.searchable(
                text: $text, isPresented: $isPresented, placement: .navigationBarDrawer(displayMode: .automatic),
                prompt: Text("Search photos").accessibilityLabel(Text("Search places, files, cameras, descriptions")))
        } else {
            content
        }
    }
}

/// PhotoTrashSelectionToolbar is the bar under the Trash in Select mode: what
/// can be done to the photos chosen, which is to bring them back or to delete
/// them forever (after asking). The chosen stay chosen when the server refuses.
struct PhotoTrashSelectionToolbar: ToolbarContent {
    let model: PhotosModel
    let selectedPhotos: [Photo]
    @Binding var isConfirmingDelete: Bool
    let onEnd: () -> Void

    private var isEmpty: Bool { selectedPhotos.isEmpty }

    var body: some ToolbarContent {
        ToolbarItem(placement: .bottomBar) {
            Button("Restore", systemImage: "arrow.uturn.backward") {
                let chosen = selectedPhotos
                Task { if await model.restore(chosen) { onEnd() } }
            }
            .disabled(isEmpty)
        }
        ToolbarSpacer(.flexible, placement: .bottomBar)
        ToolbarItem(placement: .bottomBar) {
            Button("Delete forever", systemImage: "trash", role: .destructive) { isConfirmingDelete = true }
                .tint(.red)
                .disabled(isEmpty)
                .confirmationDialog("Delete these photos forever?", isPresented: $isConfirmingDelete, titleVisibility: .visible) {
                    Button("Delete forever", role: .destructive) {
                        let chosen = selectedPhotos
                        Task { if await model.deleteForever(chosen) { onEnd() } }
                    }
                } message: {
                    Text("This cannot be undone.")
                }
        }
    }
}

/// PhotoGrid is the photos of a list as squares. It is the library's
/// grid and an album's: both open a photo with a tap, and in Select mode a tap
/// chooses it instead.
struct PhotoGrid: View {
    let listing: PhotoListing
    let listKey: PhotoListKey
    let model: PhotosModel
    let scope: AlbumTitleRequest.Scope
    let isSelecting: Bool
    @Binding var selectedPhotoIds: Set<String>
    /// Whether a touch and hold on a photo opens its menu. A picker that only
    /// chooses leaves it out.
    var isMenuAvailable = true
    /// How long the server keeps a photo in the Trash, for the Trash's groups to
    /// say when each goes; nil or zero when it does not say.
    var trashRetentionDays: Int?
    let onOpen: (Photo) -> Void
    /// Which of the square sizes is shown, kept for the next time. A pinch
    /// steps it, as in the Photos app.
    @AppStorage("photos.gridSizeIndex") private var sizeIndex = PhotoGrid.firstSizeIndex
    /// The pinch's size when the squares last changed, so one long pinch can
    /// step more than once.
    @State private var steppedMagnification: CGFloat = 1
    @Environment(\.accessibilityReduceMotion) private var isReduceMotionEnabled

    /// The narrowest a square may be at each size: two across on a phone held
    /// upright, three (the Photos app's own), five and seven, and more of each
    /// on a wider screen.
    static let squareMinimumWidths: [CGFloat] = [190, 120, 72, 52]
    static let firstSizeIndex = 1
    /// How far a pinch goes before the squares change size.
    private static let stepMagnification: CGFloat = 1.3

    private var squareMinimumWidth: CGFloat {
        Self.squareMinimumWidths[min(max(sizeIndex, 0), Self.squareMinimumWidths.count - 1)]
    }

    /// Bigger squares for a step of minus one, smaller for plus one.
    private func stepSize(by step: Int) {
        let stepped = min(max(sizeIndex + step, 0), Self.squareMinimumWidths.count - 1)
        guard stepped != sizeIndex else { return }
        withAnimation(isReduceMotionEnabled ? nil : .snappy) { sizeIndex = stepped }
    }

    private var pinch: some Gesture {
        MagnifyGesture()
            .onChanged { value in
                let change = value.magnification / steppedMagnification
                if change > Self.stepMagnification {
                    stepSize(by: -1)
                    steppedMagnification = value.magnification
                } else if change < 1 / Self.stepMagnification {
                    stepSize(by: 1)
                    steppedMagnification = value.magnification
                }
            }
            .onEnded { _ in steppedMagnification = 1 }
    }

    var body: some View {
        // Squares with a hairline between them, edge to edge: three across on a phone held
        // upright, as the Photos app shows them, and more on a wider screen. Pinched, fewer
        // and bigger or more and smaller.
        LazyVGrid(columns: [GridItem(.adaptive(minimum: squareMinimumWidth), spacing: 1)], spacing: 1) {
            if listKey.photoCollection == .trash {
                // The Trash is listed by when photos were moved there, so its
                // groups are the days they were moved on, each with when it goes.
                ForEach(PhotoTimeline.trashDays(listing.photos, retentionDays: trashRetentionDays ?? 0)) { day in
                    Section {
                        ForEach(day.photos) { photo in
                            cell(of: photo)
                                .id(photo.id)
                        }
                    } header: {
                        PhotoTrashDayHeader(day: day)
                    }
                }
            } else {
                // One square for every place in the list, newest first, with no heading for each
                // day: the days under the title say what is on screen. A place whose page is not
                // held shows a plain square, and coming on screen reads the pages round it. A
                // search lists the best match first.
                ForEach(0..<listing.totalCount, id: \.self) { place in
                    Group {
                        if let photo = listing.photo(at: place) {
                            cell(of: photo)
                        } else {
                            PhotoPlaceholderCell()
                        }
                    }
                    .onAppear { model.showWindow(around: place, in: listKey) }
                }
            }
        }
        // The squares are what the screen asks which of them are on show.
        .scrollTargetLayout()
        // Beside the scroll, not instead of it: two fingers pinch, one scrolls.
        .simultaneousGesture(pinch)
        .accessibilityZoomAction { action in
            switch action.direction {
            case .zoomIn: stepSize(by: -1)
            case .zoomOut: stepSize(by: 1)
            @unknown default: break
            }
        }
    }

    private func cell(of photo: Photo) -> some View {
        PhotoCell(
            photo: photo, model: model, listKey: listKey, scope: scope, isSelecting: isSelecting, isSelected: selectedPhotoIds.contains(photo.id),
            isMenuAvailable: isMenuAvailable
        ) {
            if isSelecting {
                if selectedPhotoIds.contains(photo.id) {
                    selectedPhotoIds.remove(photo.id)
                } else {
                    selectedPhotoIds.insert(photo.id)
                    model.choose(photo)
                }
            } else {
                onOpen(photo)
            }
        }
    }
}

/// PhotoPlaceholderCell is the square of a place in a list whose photo has not
/// been read yet: the same size as a photo's, with nothing in it.
struct PhotoPlaceholderCell: View {
    var body: some View {
        Color(.secondarySystemBackground)
            .aspectRatio(1, contentMode: .fit)
            .accessibilityHidden(true)
    }
}

/// PhotoTrashDayHeader is above the photos moved to the Trash on one day: the
/// day, and when they are deleted forever, as the dashboard says it.
struct PhotoTrashDayHeader: View {
    let day: PhotoTrashDay

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            if let dayText {
                Text("Moved to the Trash on \(dayText)")
                    .font(.headline)
            }
            if let daysLeftText {
                Text(daysLeftText)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12)
        .padding(.top, 14)
        .padding(.bottom, 6)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }

    /// The day on the phone's clock, with the year only when it is not this year.
    private var dayText: String? {
        guard let trashedAt = day.trashedAt else { return nil }
        var style = Date.FormatStyle().weekday(.abbreviated).month(.abbreviated).day()
        if Calendar.current.component(.year, from: trashedAt) != Calendar.current.component(.year, from: Date()) { style = style.year() }
        return trashedAt.formatted(style)
    }

    private var daysLeftText: String? {
        guard let daysLeft = day.daysLeft else { return nil }
        return daysLeft == 0 ? String(localized: "Deleted forever today") : String(localized: "Deleted forever in \(daysLeft) days")
    }
}

/// PhotoCell is one photo in the grid: its small preview in a square, with its
/// length if it is a video, a heart if it is a favorite, and a mark while it is
/// being made ready or if that failed. In Select mode it has a circle that a
/// tap fills.
struct PhotoCell: View {
    let photo: Photo
    let model: PhotosModel
    let listKey: PhotoListKey
    let scope: AlbumTitleRequest.Scope
    let isSelecting: Bool
    let isSelected: Bool
    let isMenuAvailable: Bool
    let onTap: () -> Void
    @State private var picture: UIImage?
    @State private var isConfirmingTrash = false
    @State private var isConfirmingDelete = false

    init(
        photo: Photo, model: PhotosModel, listKey: PhotoListKey, scope: AlbumTitleRequest.Scope, isSelecting: Bool, isSelected: Bool, isMenuAvailable: Bool = true,
        onTap: @escaping () -> Void
    ) {
        self.photo = photo
        self.model = model
        self.listKey = listKey
        self.scope = scope
        self.isSelecting = isSelecting
        self.isSelected = isSelected
        self.isMenuAvailable = isMenuAvailable
        self.onTap = onTap
        _picture = State(initialValue: photo.gridPreviewPath.flatMap { PhotoImages.cachedPicture(path: $0, accountKey: model.connection.accountKey) })
    }

    var body: some View {
        Button(action: onTap) {
            // A square that the picture fills and is cut to; the color holds
            // the place until the picture is read.
            Color(.secondarySystemBackground)
                .aspectRatio(1, contentMode: .fit)
                .overlay { cellContent }
                .overlay(alignment: .bottomTrailing) {
                    if photo.isVideo { durationBadge }
                }
                .overlay(alignment: .bottomLeading) {
                    if photo.isFavorite { favoriteBadge }
                }
                .overlay {
                    if isSelected { Color.accentColor.opacity(0.25) }
                }
                .overlay(alignment: .topTrailing) {
                    if isSelecting { selectionMark }
                }
                .clipped()
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(accessibilityText)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
        .contextMenu { if isMenuAvailable { menu } }
        .confirmationDialog("Move this photo to the Trash?", isPresented: $isConfirmingTrash, titleVisibility: .visible) {
            Button("Move to Trash", role: .destructive) { Task { await model.moveToTrash(photo) } }
        }
        .confirmationDialog("Delete this photo forever?", isPresented: $isConfirmingDelete, titleVisibility: .visible) {
            Button("Delete forever", role: .destructive) { Task { await model.deleteForever(photo) } }
        } message: {
            Text("This cannot be undone.")
        }
        .task(id: photo.gridPreviewPath) {
            guard let path = photo.gridPreviewPath else {
                picture = nil
                return
            }
            if let loaded = await PhotoImages.picture(path: path, connection: model.connection) { picture = loaded }
        }
    }

    @ViewBuilder
    private var cellContent: some View {
        if let picture {
            Image(uiImage: picture)
                .resizable()
                .scaledToFill()
        } else if photo.isFailed {
            Image(systemName: "exclamationmark.circle")
                .font(.title2)
                .foregroundStyle(.secondary)
                .accessibilityLabel("This photo could not be read")
        } else {
            ProgressView()
                .accessibilityLabel("Getting this photo ready")
        }
    }

    // The circle is white over a dark shadow, whatever the picture under it
    // is, and filled with the accent once chosen.
    private var selectionMark: some View {
        Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
            .symbolRenderingMode(isSelected ? .palette : .monochrome)
            .foregroundStyle(.white, Color.accentColor)
            .font(.title3)
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            .shadow(color: .black.opacity(0.4), radius: 2)
            .padding(6)
            .accessibilityHidden(true)
    }

    // The length at the bottom right, light with a shadow whatever the picture under it is.
    private var durationBadge: some View {
        Text(PhotoTimeline.durationText(milliseconds: photo.durationMS))
            .font(.caption2.weight(.semibold))
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            .foregroundStyle(.white)
            .shadow(color: .black.opacity(0.6), radius: 2)
            .padding(4)
    }

    private var favoriteBadge: some View {
        Image(systemName: "heart.fill")
            .font(.caption2)
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            .foregroundStyle(.white)
            .padding(5)
            .background(.black.opacity(0.5), in: .circle)
            .padding(4)
    }

    private var accessibilityText: String {
        var parts = [PhotoWords.kind(of: photo)]
        if photo.isVideo { parts.append(PhotoTimeline.durationText(milliseconds: photo.durationMS)) }
        if let taken = PhotoTimeline.takenText(of: photo) { parts.append(taken) }
        if photo.isFavorite { parts.append(String(localized: "Favorite")) }
        if !photo.isOwnedByCaller, !photo.ownerName.isEmpty { parts.append(String(localized: "From \(photo.ownerName)")) }
        if photo.isWaiting { parts.append(String(localized: "Getting this photo ready")) }
        if photo.isFailed { parts.append(String(localized: "This photo could not be read")) }
        return parts.joined(separator: ", ")
    }

    @ViewBuilder
    private var menu: some View {
        if photo.isTrashed {
            Button("Restore", systemImage: "arrow.uturn.backward") { Task { await model.restore(photo) } }
            Button("Delete forever", systemImage: "trash", role: .destructive) { isConfirmingDelete = true }
                .tint(.red)
        } else if !photo.isOwnedByCaller {
            // Somebody else's photo, seen through an album: keep it, save it to
            // the phone, or share it; the rest is its owner's to do.
            Button("Save to my library", systemImage: "photo.badge.plus") { Task { await model.saveToLibrary([photo]) } }
            Button("Save to the Photos app", systemImage: "square.and.arrow.down") { Task { await model.saveToPhotos(photo) } }
            PhotoShareLink(photo: photo, connection: model.connection)
            // Another person's photo comes out of an album only for whoever manages it.
            if let albumId = listKey.albumId, model.canRemove(photo, fromAlbumIn: listKey) {
                Button("Remove from album", systemImage: "rectangle.stack.badge.minus") {
                    Task { await model.remove([photo], fromAlbum: albumId) }
                }
            }
        } else {
            if photo.isFailed {
                Button("Try again", systemImage: "arrow.clockwise") { Task { await model.retryProcessing([photo]) } }
            }
            Button(
                photo.isFavorite ? LocalizedStringKey("Remove from Favorites") : LocalizedStringKey("Add to Favorites"),
                systemImage: photo.isFavorite ? "heart.slash" : "heart"
            ) {
                Task { await model.toggleFavorite(photo, in: listKey) }
            }
            AddToAlbumMenu(model: model, photos: [photo], scope: scope, hiddenAlbumId: listKey.albumId)
            // The person's own photo comes out of an album they may contribute to.
            if let albumId = listKey.albumId, model.canRemove(photo, fromAlbumIn: listKey) {
                Button("Remove from album", systemImage: "rectangle.stack.badge.minus") {
                    Task { await model.remove([photo], fromAlbum: albumId) }
                }
            }
            Button("Save to the Photos app", systemImage: "square.and.arrow.down") { Task { await model.saveToPhotos(photo) } }
            PhotoShareLink(photo: photo, connection: model.connection)
            Button("Move to Trash", systemImage: "trash", role: .destructive) { isConfirmingTrash = true }
                .tint(.red)
        }
    }
}

/// PhotosEmptyView is what a list says while it holds no photos.
struct PhotosEmptyView: View {
    let collection: PhotoCollection
    var trashRetentionDays: Int?
    /// Where the empty library offers to back this iPhone up; nil leaves the offer out.
    var backupConnection: Connection?

    var body: some View {
        switch collection {
        case .library:
            ContentUnavailableView {
                Label("No photos yet", systemImage: "photo.on.rectangle")
            } description: {
                Text("Turn on photo backup to copy this iPhone's photos here, or add photos on the dashboard.")
            } actions: {
                if let backupConnection {
                    NavigationLink("Turn on photo backup") {
                        PhotoBackupView(connection: backupConnection)
                    }
                    .buttonStyle(.borderedProminent)
                }
            }
        case .favorites:
            ContentUnavailableView {
                Label("No favorites", systemImage: "heart")
            } description: {
                Text("Photos you mark with a heart are kept here.")
            }
        case .documents:
            ContentUnavailableView {
                Label("No documents yet", systemImage: "doc.text.viewfinder")
            } description: {
                Text("Photos of a whiteboard, handwritten notes or a paper document are read and kept here, with their words.")
            }
        case .trash:
            ContentUnavailableView {
                Label("The Trash is empty", systemImage: "trash")
            } description: {
                if let trashRetentionDays, trashRetentionDays > 0 {
                    Text("Photos you move to the Trash stay here for \(trashRetentionDays) days.")
                } else {
                    Text("Photos you move to the Trash stay here for a while before they are deleted forever.")
                }
            }
        }
    }
}

/// PhotosFailedView is what the library says when its first page could not be
/// read.
struct PhotosFailedView: View {
    let failureText: String
    let onRetry: () -> Void

    var body: some View {
        ContentUnavailableView {
            Label("Cannot load photos", systemImage: "wifi.exclamationmark")
        } description: {
            Text(failureText)
        } actions: {
            Button("Try again", action: onRetry)
                .buttonStyle(.borderedProminent)
        }
    }
}

/// PhotoImages reads the pictures of photos: through the disk cache, which
/// fetches with the app's sign-in, and then decoded once and kept in memory.
@MainActor
enum PhotoImages {
    /// The previews on disk, for every account of the app.
    static let cache = PhotoPreviewCache()

    private static let decoded: NSCache<NSString, UIImage> = {
        let cache = NSCache<NSString, UIImage>()
        cache.totalCostLimit = 150 * 1024 * 1024
        return cache
    }()

    private static func key(path: String, accountKey: String) -> NSString {
        "\(accountKey)\n\(path)" as NSString
    }

    /// The picture if it has been read already in this launch.
    static func cachedPicture(path: String, accountKey: String) -> UIImage? {
        decoded.object(forKey: key(path: path, accountKey: accountKey))
    }

    /// Forgets every preview of an account that was signed out of or removed:
    /// the files on disk and the pictures held in memory. The pictures in
    /// memory are not told apart by account, so all of them are let go; the
    /// other accounts' pictures are read again from their files.
    static func forget(accountKey: String) async {
        decoded.removeAllObjects()
        await cache.removeAccount(accountKey: accountKey)
    }

    /// The picture at an address on the server; nil if it cannot be read.
    static func picture(path: String, connection: Connection) async -> UIImage? {
        let key = key(path: path, accountKey: connection.accountKey)
        if let known = decoded.object(forKey: key) { return known }
        guard let data = try? await cache.data(for: path, using: connection), let read = UIImage(data: data) else { return nil }
        // A picture made from bytes is unpacked the first time it is drawn, on the
        // main thread, which made the grid stutter while scrolling; it is unpacked
        // here instead, away from the main thread.
        let picture = await read.byPreparingForDisplay() ?? read
        let cost = Int(picture.size.width * picture.scale * picture.size.height * picture.scale * 4)
        decoded.setObject(picture, forKey: key, cost: cost)
        return picture
    }
}

#if DEBUG
    #Preview("Library empty, light") {
        PhotosEmptyView(collection: .library).preferredColorScheme(.light)
    }
    #Preview("Library empty, dark") {
        PhotosEmptyView(collection: .library).preferredColorScheme(.dark)
    }
    #Preview("Favorites empty, light") {
        PhotosEmptyView(collection: .favorites).preferredColorScheme(.light)
    }
    #Preview("Trash empty, dark") {
        PhotosEmptyView(collection: .trash, trashRetentionDays: 30).preferredColorScheme(.dark)
    }
    #Preview("Failed, light") {
        PhotosFailedView(failureText: "The server could not be reached.") {}.preferredColorScheme(.light)
    }
#endif
