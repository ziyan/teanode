import Foundation
import XCTest

@testable import TeaNodeKit

#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif

/// AgentFeedTests cover the agent's feed: what the server's cards decode to,
/// what each call sends, and that the documents name the server's operations.
/// Every card here is invented.
final class AgentFeedTests: XCTestCase {
    let server = try! ServerAddress(parsing: "mail.example.com")

    private func connection(answering body: String) -> (Connection, FakeServer) {
        let fake = FakeServer { _ in (200, body) }
        let account = Account(
            server: server, clientId: "a-client", accessToken: "tnt_a", refreshToken: "", expiresAt: Date().addingTimeInterval(30 * 86400),
            username: "robin")
        return (Connection(account: account, transport: fake), fake)
    }

    private func sentVariables(_ request: URLRequest) throws -> [String: JSONValue] {
        let body = try JSONDecoder().decode([String: JSONValue].self, from: request.httpBody ?? Data())
        guard case .object(let variables) = body["variables"] else {
            XCTFail("no variables")
            return [:]
        }
        return variables
    }

    private let pageJSON = #"""
        {"data":{"ListAgentFeed":{"unreadCount":2,"nextCursor":"cursor-2","feedItems":[
          {"feedItemId":"card-1","feedItemKind":"update","feedSourceKind":"schedule","feedSourceId":"schedule-1","feedSourceTitle":"Morning weather",
           "runConversationId":"run-1","title":"Sunny and mild","body":"Highs near **21 degrees**. See [the forecast](https://weather.example.com/town).",
           "pictureSymbol":"cloud.sun",
           "factRows":[{"factLabel":"High","factValue":"21 degrees"},{"factLabel":"Rain","factValue":"10 percent"}],
           "sourceLinks":[{"sourceTitle":"Town forecast","sourceUrl":"https://weather.example.com/town"}],
           "choices":[],"chosenChoiceKey":null,"chosenAt":null,"outcomeText":"","isOutcomePending":false,"feedUrgency":"whenever",
           "isLiked":true,"isRead":false,"isDismissed":false,"postedAt":"2030-03-01T07:00:00Z","updatedAt":"2030-03-01T08:30:00.123456789Z"},
          {"feedItemId":"card-2","feedItemKind":"decision","feedSourceKind":"alert","feedSourceId":"alert-9","feedSourceTitle":"",
           "runConversationId":"run-2","title":"New sign-in on a laptop","body":"A laptop signed in at 06:12.","pictureSymbol":"lock.shield",
           "factRows":null,"sourceLinks":null,
           "choices":[{"choiceKey":"mine","choiceLabel":"That's me","choiceRole":"dismiss"},
                      {"choiceKey":"secure","choiceLabel":"Secure my account","choiceRole":"action"}],
           "chosenChoiceKey":"secure","chosenAt":"2030-03-01T06:20:00Z","outcomeText":"Signed out the other session.","isOutcomePending":true,
           "feedUrgency":"now","isLiked":false,"isRead":true,"isDismissed":false,"postedAt":"2030-03-01T06:13:00Z","updatedAt":"2030-03-01T06:20:00Z"},
          null
        ]}}}
        """#

    // MARK: The documents

    func testTheDocumentsNameTheServersOperations() {
        let operations: [String: String] = [
            "agentFeed": "ListAgentFeed", "agentFeedStack": "ListAgentFeedStack", "chooseAgentFeedItem": "ChooseAgentFeedItem", "likeAgentFeedItem": "LikeAgentFeedItem",
            "showLessLikeAgentFeedItem": "ShowLessLikeAgentFeedItem", "dismissAgentFeedItems": "DismissAgentFeedItems", "restoreAgentFeedItems": "RestoreAgentFeedItems",
            "markAgentFeedRead": "MarkAgentFeedRead", "discussAgentFeedItem": "DiscussAgentFeedItem", "agentFeedEvents": "AgentFeedChanged",
            "resolveAgentFeedItem": "ResolveAgentFeedItem", "unresolveAgentFeedItem": "UnresolveAgentFeedItem",
        ]
        XCTAssertEqual(Set(Documents.agentFeedDocuments.keys), Set(operations.keys))
        for (name, operation) in operations {
            XCTAssertTrue(Documents.agentFeedDocuments[name]?.contains(operation) == true, "\(name) does not call \(operation)")
        }
        XCTAssertTrue(Documents.agentFeedEvents.hasPrefix("subscription"))
        XCTAssertTrue(Documents.markAgentFeedRead.contains("[String!]!"))
    }

    // MARK: Decoding

    func testAPageDecodesItsCardsAndCounts() async throws {
        let (connection, fake) = connection(answering: pageJSON)
        let page = try await connection.agentFeed()
        XCTAssertEqual(page.unreadCount, 2)
        XCTAssertEqual(page.nextCursor, "cursor-2")
        // The null card is left out.
        XCTAssertEqual(page.feedItems.map(\.feedItemId), ["card-1", "card-2"])
        let variables = try sentVariables(fake.sent[0])
        XCTAssertEqual(variables["first"], .number(30))
        XCTAssertNil(variables["after"])
        XCTAssertNil(variables["includeDismissed"])
    }

    func testAWeatherCardKeepsItsFactsAndSources() async throws {
        let (connection, _) = connection(answering: pageJSON)
        let card = try await connection.agentFeed().feedItems[0]
        XCTAssertEqual(card.title, "Sunny and mild")
        XCTAssertEqual(card.factRows, [AgentFeedFact(factLabel: "High", factValue: "21 degrees"), AgentFeedFact(factLabel: "Rain", factValue: "10 percent")])
        XCTAssertEqual(card.sourceLinks.map(\.sourceUrl), ["https://weather.example.com/town"])
        XCTAssertEqual(card.feedSourceTitle, "Morning weather")
        XCTAssertTrue(card.isLiked)
        XCTAssertFalse(card.isRead)
        XCTAssertFalse(card.isChosen)
        XCTAssertFalse(card.isWaitingForAnswer)
        // The date shown is when it was last replaced, fractions dropped.
        XCTAssertEqual(card.shownAt, ServerTime.date("2030-03-01T08:30:00Z"))
    }

    func testADecisionCardKnowsWhatWasChosen() async throws {
        let (connection, _) = connection(answering: pageJSON)
        let card = try await connection.agentFeed().feedItems[1]
        XCTAssertEqual(card.choices.map(\.choiceRole), [.dismiss, .action])
        XCTAssertEqual(card.chosenChoice?.choiceLabel, "Secure my account")
        XCTAssertEqual(card.outcomeText, "Signed out the other session.")
        XCTAssertTrue(card.isOutcomePending)
        XCTAssertTrue(card.isChosen)
        // Null lists are empty ones.
        XCTAssertEqual(card.factRows, [])
        XCTAssertEqual(card.sourceLinks, [])
        XCTAssertFalse(card.isWaitingForAnswer)
    }

    func testACardWithMissingFieldsStillDecodes() throws {
        let json = #"{"feedItemId":"card-3","title":"Bare card"}"#
        let card = try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
        XCTAssertEqual(card.title, "Bare card")
        XCTAssertEqual(card.body, "")
        XCTAssertEqual(card.feedUrgency, "whenever")
        XCTAssertEqual(card.choices, [])
        XCTAssertFalse(card.isDismissed)
        XCTAssertNil(card.shownAt)
    }

    func testAnUnansweredQuestionIsWaiting() throws {
        let json = #"""
            {"feedItemId":"card-4","title":"Which style?","choices":[{"choiceKey":"option:1","choiceLabel":"Plain","choiceRole":"action"},
             {"choiceKey":"future","choiceLabel":"Later","choiceRole":"snooze"}]}
            """#
        let card = try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
        XCTAssertTrue(card.isWaitingForAnswer)
        // A role this app does not know answers the agent, as an action does.
        XCTAssertEqual(card.choices[1].choiceRole, .action)
    }

    func testACodingSessionCardNamesItsSession() throws {
        let json = #"{"feedItemId":"card-5","title":"Claude Code on laptop asks","feedSourceKind":"coding_session","feedSourceId":"laptop/p2"}"#
        let card = try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
        XCTAssertEqual(card.codingSessionLocation?.computer, "laptop")
        XCTAssertEqual(card.codingSessionLocation?.paneId, "p2")
        let other = AgentFeedItem(feedItemId: "card-6", feedSourceKind: "goal", feedSourceId: "goal-1/x", title: "Not a session")
        XCTAssertNil(other.codingSessionLocation)
    }

    func testAPictureIsASymbolAnEmojiOrTheNewspaper() {
        XCTAssertEqual(AgentFeedPictureKind.kind(of: "cloud.sun"), .symbol("cloud.sun"))
        XCTAssertEqual(AgentFeedPictureKind.kind(of: " chart.line.uptrend.xyaxis "), .symbol("chart.line.uptrend.xyaxis"))
        XCTAssertEqual(AgentFeedPictureKind.kind(of: "\u{1F324}"), .emoji("\u{1F324}"))
        XCTAssertEqual(AgentFeedPictureKind.kind(of: ""), .fallback)
        XCTAssertEqual(AgentFeedPictureKind.kind(of: "a picture of a cloud"), .fallback)
    }

    func testAnEventDecodes() throws {
        let json = #"{"feedItemId":"card-1","feedChange":"settled","unreadCount":3}"#
        let event = try JSONDecoder().decode(AgentFeedEvent.self, from: Data(json.utf8))
        XCTAssertEqual(event.feedChange, "settled")
        XCTAssertEqual(event.unreadCount, 3)
    }

    func testAStackTopDecodesItsCounts() throws {
        let json = #"{"feedItemId":"card-7","title":"Robots","feedStackKey":"goal:goal-1","stackItemCount":3,"stackUnreadCount":2}"#
        let card = try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
        XCTAssertTrue(card.isStack)
        XCTAssertEqual(card.stackMoreCount, 2)
        XCTAssertEqual(card.stackUnreadCount, 2)
        // A card without the fields stands alone.
        let alone = try JSONDecoder().decode(AgentFeedItem.self, from: Data(#"{"feedItemId":"card-8","title":"Alone"}"#.utf8))
        XCTAssertFalse(alone.isStack)
        XCTAssertEqual(alone.stackItemCount, 1)
        XCTAssertEqual(alone.stackUnreadCount, 0)
        XCTAssertEqual(alone.feedStackKey, "")
        XCTAssertEqual(alone.feedStackTitle, "")
        XCTAssertNil(alone.stackPosition)
        XCTAssertEqual(alone.stackDisplayTitle, "")
    }

    func testAnOrderedTitledStackCardKnowsItsPlace() throws {
        let json = #"""
            {"feedItemId":"card-9","title":"Weather","feedSourceTitle":"Daily brief","feedStackKey":"brief:1","stackItemCount":5,
             "feedStackTitle":"Morning brief, Wed Nov 19","stackPosition":1}
            """#
        let card = try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
        XCTAssertEqual(card.stackPosition, 1)
        XCTAssertEqual(card.stackDisplayTitle, "Morning brief, Wed Nov 19")
        // Without a title of its own, the source names the stack.
        let untitled = AgentFeedItem(feedItemId: "card-10", feedSourceTitle: "Daily brief", title: "x")
        XCTAssertEqual(untitled.stackDisplayTitle, "Daily brief")
    }

    func testReadingAStackSendsItsKeyAndCursor() async throws {
        let (connection, fake) = connection(answering: pageJSON.replacingOccurrences(of: "ListAgentFeed", with: "ListAgentFeedStack"))
        let page = try await connection.agentFeedStack("goal:goal-1", after: "cursor-1", pageSize: 20)
        XCTAssertEqual(page.feedItems.count, 2)
        let variables = try sentVariables(fake.sent[0])
        XCTAssertEqual(variables["feedStackKey"], .string("goal:goal-1"))
        XCTAssertEqual(variables["first"], .number(20))
        XCTAssertEqual(variables["after"], .string("cursor-1"))
    }

    // MARK: Layouts

    private func layoutCard(_ layout: String, _ content: String) throws -> AgentFeedItem {
        let escaped = String(decoding: try JSONEncoder().encode(content), as: UTF8.self)
        let json = #"{"feedItemId":"card-11","title":"Brief","feedCardLayout":"\#(layout)","layoutContent":\#(escaped)}"#
        return try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
    }

    func testAListLayoutDecodesItsRows() throws {
        let card = try layoutCard(
            "list",
            #"{"listRows":[{"rowTitle":"A story","rowMeta":"Example News","rowSymbol":"newspaper","rowUrl":"https://news.example.com/a"},{"rowTitle":"A mail","rowRecordReference":{"itemId":"mail-1","subject":"Hello"}},{"rowTitle":"Odd","rowUrl":"javascript:alert(1)"}]}"#)
        guard case .list(let rows) = card.layout else { return XCTFail("not a list") }
        XCTAssertEqual(rows.map(\.rowTitle), ["A story", "A mail", "Odd"])
        XCTAssertEqual(rows[0].url?.absoluteString, "https://news.example.com/a")
        XCTAssertEqual(rows[1].rowRecordReference?.itemId, "mail-1")
        XCTAssertTrue(rows[1].isOpenable)
        // Only http and https are followed.
        XCTAssertNil(rows[2].url)
        XCTAssertFalse(rows[2].isOpenable)
    }

    func testAWeatherLayoutDecodesNumbersAndText() throws {
        let card = try layoutCard(
            "weather",
            #"{"placeName":"Riverside","currentTemperature":16,"temperatureUnit":"C","conditionText":"Mostly sunny","conditionSymbol":"cloud.sun","highTemperature":"21","lowTemperature":11.5,"hourlyForecast":[{"forecastHour":"2030-03-01T08:00:00Z","forecastTemperature":16,"forecastSymbol":"sun.max","precipitationChancePercent":0},{"forecastHour":"2030-03-01T20:00:00Z","forecastTemperature":15,"precipitationChancePercent":60}]}"#)
        guard case .weather(let weather) = card.layout else { return XCTFail("not weather") }
        XCTAssertEqual(weather.currentTemperature, "16")
        XCTAssertEqual(weather.shown(weather.currentTemperature), "16°C")
        XCTAssertEqual(weather.shown(weather.highTemperature), "21°C")
        XCTAssertEqual(weather.lowTemperature, "11.5")
        XCTAssertEqual(weather.hourlyForecast.count, 2)
        XCTAssertEqual(weather.hourlyForecast[1].precipitationChancePercent, 60)
        XCTAssertNotNil(weather.hourlyForecast[0].date)
    }

    func testAnAgendaLayoutDecodesItsEntriesAndKinds() throws {
        let card = try layoutCard(
            "agenda",
            #"{"agendaEntries":[{"startsAt":"2030-03-01T09:00:00Z","endsAt":"2030-03-01T09:30:00Z","agendaTitle":"Stand-up","agendaEntryKind":"meeting","agendaDetail":"Room 4"},{"startsAt":"2030-03-01T12:30:00Z","agendaTitle":"Lunch","agendaEntryKind":"break"},{"startsAt":"2030-03-01T15:00:00Z","agendaTitle":"Odd","agendaEntryKind":"surprise"}]}"#)
        guard case .agenda(let entries) = card.layout else { return XCTFail("not an agenda") }
        XCTAssertEqual(entries.map(\.agendaEntryKind), [.meeting, .break, .task])
        XCTAssertNotNil(entries[0].endDate)
        XCTAssertNil(entries[1].endDate)
    }

    func testAProjectLayoutKeepsItsProgressAndQuestion() throws {
        let card = try layoutCard("project", #"{"projectId":"garden","projectName":"Garden","progressFraction":0.6,"progressChange":0.18,"projectSteps":[{"stepLabel":"Gate","stepState":"waiting_for_person"}],"question":{"questionId":"q1","questionLabel":"GAR-1","questionText":"Keep the gate?","suggestedAnswer":"Order a new one","answerOptions":["Keep it"]}}"#)
        guard case .project(let content) = card.layout else { return XCTFail("not a project") }
        XCTAssertEqual(content.progressFraction, 0.6)
        XCTAssertEqual(content.progressChange, 0.18)
        XCTAssertEqual(content.projectSteps?.first?.stepState, "waiting_for_person")
        XCTAssertEqual(content.question?.answerOptions, ["Keep it"])
        XCTAssertEqual(content.question?.answers, ["Order a new one", "Keep it"])
        let partial = try layoutCard("project", #"{"projectId":"garden","projectName":"Garden"}"#)
        guard case .project(let partialContent) = partial.layout else { return XCTFail("partial project was not decoded") }
        XCTAssertNil(partialContent.progressFraction)
    }

    func testALayoutThatCannotBeReadFallsBackToText() throws {
        XCTAssertEqual(try layoutCard("list", "not json").layout, .text)
        XCTAssertEqual(try layoutCard("list", #"{"listRows":[]}"#).layout, .text)
        XCTAssertEqual(try layoutCard("weather", #"{"placeName":"Nowhere"}"#).layout, .text)
        XCTAssertEqual(try layoutCard("agenda", #"{"agendaEntries":"soon"}"#).layout, .text)
        XCTAssertEqual(try layoutCard("project", #"{"projectId":""}"#).layout, .text)
        XCTAssertEqual(try layoutCard("carousel", #"{"x":1}"#).layout, .text)
        let plain = try JSONDecoder().decode(AgentFeedItem.self, from: Data(#"{"feedItemId":"card-12","title":"Plain"}"#.utf8))
        XCTAssertEqual(plain.feedCardLayout, "text")
        XCTAssertEqual(plain.layout, .text)
    }

    // MARK: Media

    private func mediaCard(_ mediaJSON: String) throws -> AgentFeedItem {
        let json = #"{"feedItemId":"card-13","title":"Pictures","feedMedia":\#(mediaJSON)}"#
        return try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
    }

    func testMediaDecodesItsFieldsAndAKnownKind() throws {
        let card = try mediaCard(
            #"[{"mediaKey":"m1","feedMediaKind":"video","imageUrl":"/api/v1/photos/photo-7/previews/large","videoUrl":"/api/v1/photos/photo-7/previews/video","mediaCaption":"A clip","widthPixels":1080,"heightPixels":1920},{"mediaKey":"m2","feedMediaKind":"picture","imageUrl":"/api/v1/feed/items/card-13/media/m2","linkUrl":"https://news.example.com/a","siteName":"Example News","widthPixels":1200,"heightPixels":630,"listRowIndex":null},null]"#)
        XCTAssertEqual(card.feedMedia.map(\.mediaKey), ["m1", "m2"])
        let video = card.feedMedia[0]
        XCTAssertEqual(video.mediaKind, .video)
        XCTAssertEqual(video.videoPhotoId, "photo-7")
        XCTAssertTrue(video.isPortrait)
        XCTAssertEqual(video.singleAspectRatio, 4.0 / 5.0)
        XCTAssertEqual(video.mediaCaption, "A clip")
        let picture = card.feedMedia[1]
        XCTAssertEqual(picture.mediaKind, .picture)
        XCTAssertEqual(picture.linkAddress?.absoluteString, "https://news.example.com/a")
        XCTAssertNil(picture.listRowIndex)
        XCTAssertFalse(picture.isPortrait)
        XCTAssertEqual(picture.singleAspectRatio, 16.0 / 9.0)
        XCTAssertNil(picture.videoPhotoId)
    }

    func testAPhotoDecodesItsPhotoIdAndAnOlderServerWithoutOneStillDecodes() throws {
        let card = try mediaCard(
            #"[{"mediaKey":"p1","feedMediaKind":"photo","imageUrl":"/api/v1/photos/photo-9/previews/large","photoId":"photo-9"},{"mediaKey":"p2","feedMediaKind":"photo","imageUrl":"/p","photoId":null},{"mediaKey":"p3","feedMediaKind":"photo","imageUrl":"/p"},{"mediaKey":"p4","feedMediaKind":"photo","imageUrl":"/p","photoId":""}]"#)
        XCTAssertEqual(card.feedMedia.map(\.photoId), ["photo-9", nil, nil, nil])
        XCTAssertEqual(card.feedMedia[0].mediaKind, .photo)
    }

    func testACardWithoutMediaOrWithOddMediaStillDecodes() throws {
        let plain = try JSONDecoder().decode(AgentFeedItem.self, from: Data(#"{"feedItemId":"card-14","title":"Plain"}"#.utf8))
        XCTAssertTrue(plain.feedMedia.isEmpty)
        XCTAssertTrue(plain.cardMedia.isEmpty)
        XCTAssertTrue(plain.rowThumbnails.isEmpty)
        let odd = try mediaCard(#"[{"mediaKey":"m1","feedMediaKind":"hologram","imageUrl":"/p","linkUrl":"javascript:alert(1)","widthPixels":"wide"}]"#)
        XCTAssertEqual(odd.feedMedia[0].mediaKind, .picture)
        XCTAssertNil(odd.feedMedia[0].linkAddress)
        XCTAssertEqual(odd.feedMedia[0].widthPixels, 0)
        let notAList = try mediaCard(#""none""#)
        XCTAssertTrue(notAList.feedMedia.isEmpty)
    }

    func testAFileDecodesAndIsDrawnAsARowOrAPicture() throws {
        let card = try mediaCard(
            #"[{"mediaKey":"f1","feedMediaKind":"file","imageUrl":"","fileAttachmentId":"attachment-1","fileName":"Quarterly summary.pdf","fileContentType":"application/pdf","fileSize":1258291,"fileUrl":"/api/v1/agent/attachments/attachment-1"},{"mediaKey":"f2","feedMediaKind":"file","imageUrl":"/api/v1/agent/attachments/attachment-2","fileAttachmentId":"attachment-2","fileName":"plan.png","fileContentType":"image/png","fileSize":null,"fileUrl":"/api/v1/agent/attachments/attachment-2"},{"mediaKey":"f3","feedMediaKind":"file","fileName":"notes","fileContentType":"text/plain"}]"#)
        XCTAssertEqual(card.cardMedia.map(\.mediaKey), ["f1", "f2", "f3"])
        XCTAssertEqual(card.fileRows.map(\.mediaKey), ["f1", "f3"])
        XCTAssertEqual(card.pictureMedia.map(\.mediaKey), ["f2"])
        let pdf = card.feedMedia[0]
        XCTAssertEqual(pdf.mediaKind, .file)
        XCTAssertEqual(pdf.fileAttachmentId, "attachment-1")
        XCTAssertEqual(pdf.fileName, "Quarterly summary.pdf")
        XCTAssertEqual(pdf.fileContentType, "application/pdf")
        XCTAssertEqual(pdf.fileSize, 1_258_291)
        XCTAssertEqual(pdf.fileUrl, "/api/v1/agent/attachments/attachment-1")
        XCTAssertEqual(pdf.fileSymbolName, "doc.richtext")
        XCTAssertEqual(pdf.fileKindText, "PDF")
        XCTAssertNil(card.feedMedia[1].fileSize)
        let plain = card.feedMedia[2]
        XCTAssertNil(plain.fileSize)
        XCTAssertEqual(plain.fileUrl, "")
        XCTAssertEqual(plain.fileSymbolName, "doc")
        XCTAssertEqual(plain.fileKindText, "")
        XCTAssertEqual(AgentFeedMedia(mediaKey: "m", feedMediaKind: "file", fileName: "clip.mov", fileContentType: "video/quicktime").fileSymbolName, "film")
        XCTAssertEqual(AgentFeedMedia(mediaKey: "m", feedMediaKind: "file", fileName: "song.m4a", fileContentType: "audio/mp4").fileSymbolName, "music.note")
    }

    func testTheCardsMediaIsToldApartFromItsRowThumbnails() throws {
        let card = try mediaCard(
            #"[{"mediaKey":"a","imageUrl":"/a"},{"mediaKey":"r1","imageUrl":"/r1","listRowIndex":1},{"mediaKey":"b","imageUrl":"/b"},{"mediaKey":"r0","imageUrl":"/r0","listRowIndex":0},{"mediaKey":"r1b","imageUrl":"/r1b","listRowIndex":1},{"mediaKey":"empty","imageUrl":""}]"#)
        XCTAssertEqual(card.cardMedia.map(\.mediaKey), ["a", "b"])
        XCTAssertEqual(card.rowThumbnails.keys.sorted(), [0, 1])
        XCTAssertEqual(card.rowThumbnails[0]?.mediaKey, "r0")
        // The first thumbnail given for a row wins.
        XCTAssertEqual(card.rowThumbnails[1]?.mediaKey, "r1")
        XCTAssertNil(card.rowThumbnails[2])
    }

    func testTheHeaderIsTheFirstPicturesSiteElseTheSource() throws {
        let withSite = try mediaCard(#"[{"mediaKey":"p","feedMediaKind":"picture","imageUrl":"/p","siteName":"Example News"}]"#)
        XCTAssertEqual(withSite.headerText, "Example News")
        let json = #"{"feedItemId":"card-15","title":"T","feedSourceTitle":"Morning brief","feedMedia":[{"mediaKey":"p","feedMediaKind":"photo","imageUrl":"/p","siteName":"Ignored"}]}"#
        let ofPhoto = try JSONDecoder().decode(AgentFeedItem.self, from: Data(json.utf8))
        XCTAssertEqual(ofPhoto.headerText, "Morning brief")
        XCTAssertEqual(AgentFeedItem(feedItemId: "x", title: "T").headerText, "")
    }

    func testTheDocumentAsksForTheMedia() {
        for field in ["mediaKey", "feedMediaKind", "imageUrl", "videoUrl", "linkUrl", "photoId", "siteName", "mediaCaption", "widthPixels", "heightPixels", "listRowIndex", "cameraName", "capturedAt", "stillReason", "playbackUrl", "liveUrl", "fileAttachmentId", "fileName", "fileContentType", "fileSize", "fileUrl"] {
            XCTAssertTrue(Documents.agentFeed.contains(field), field)
        }
        XCTAssertTrue(Documents.agentFeedStack.contains("feedMedia {"))
        XCTAssertTrue(Documents.chooseAgentFeedItem.contains("feedMedia {"))
    }

    func testAWeatherCardIsDrawnForItsSky() {
        func condition(_ symbol: String, _ words: String) -> AgentFeedWeatherCondition {
            AgentFeedWeather(currentTemperature: "10", conditionText: words, conditionSymbol: symbol).condition
        }
        XCTAssertEqual(condition("sun.max", "Clear"), .clearDay)
        XCTAssertEqual(condition("cloud.sun", "Mostly sunny"), .clearDay)
        XCTAssertEqual(condition("moon.stars", "Clear"), .clearNight)
        XCTAssertEqual(condition("cloud", "Overcast"), .cloudy)
        XCTAssertEqual(condition("cloud.drizzle", "Light drizzle"), .rain)
        XCTAssertEqual(condition("", "Heavy rain"), .rain)
        XCTAssertEqual(condition("cloud.snow", "Snow"), .snow)
        XCTAssertEqual(condition("cloud.bolt.rain", "Thunderstorms"), .storm)
        XCTAssertEqual(condition("", ""), .cloudy)
    }

    // MARK: Calls

    func testReadingTheNextPageSendsTheCursor() async throws {
        let (connection, fake) = connection(answering: pageJSON)
        _ = try await connection.agentFeed(after: "cursor-2", pageSize: 10, includeDismissed: true)
        let variables = try sentVariables(fake.sent[0])
        XCTAssertEqual(variables["first"], .number(10))
        XCTAssertEqual(variables["after"], .string("cursor-2"))
        XCTAssertEqual(variables["includeDismissed"], .bool(true))
        XCTAssertNil(variables["isDismissedOnly"])
    }

    func testReadingTheDismissedCardsSendsTheFlagOnlyWhenAsked() async throws {
        let (connection, fake) = connection(answering: pageJSON)
        _ = try await connection.agentFeed(isDismissedOnly: true)
        _ = try await connection.agentFeed()
        XCTAssertEqual(try sentVariables(fake.sent[0])["isDismissedOnly"], .bool(true))
        XCTAssertNil(try sentVariables(fake.sent[1])["isDismissedOnly"])
        XCTAssertTrue(Documents.agentFeed.contains("isDismissedOnly: $isDismissedOnly"))
    }

    func testACardKnowsWhenItWasDismissed() throws {
        let dismissed = try JSONDecoder().decode(
            AgentFeedItem.self,
            from: Data(#"{"feedItemId":"card-1","title":"Old","isDismissed":true,"dismissedAt":"2030-03-02T08:30:00Z"}"#.utf8))
        XCTAssertEqual(dismissed.dismissedAt, "2030-03-02T08:30:00Z")
        XCTAssertNotNil(dismissed.dismissedDate)
        let open = try JSONDecoder().decode(AgentFeedItem.self, from: Data(#"{"feedItemId":"card-2","title":"New","dismissedAt":null}"#.utf8))
        XCTAssertNil(open.dismissedAt)
        XCTAssertNil(open.dismissedDate)
    }

    // MARK: Decks

    private func deckCard(_ feedItemId: String, stackKey: String = "", isRead: Bool = true) -> AgentFeedItem {
        AgentFeedItem(feedItemId: feedItemId, title: "Card \(feedItemId)", isRead: isRead, isDismissed: true, feedStackKey: stackKey)
    }

    func testNeighboursWithOneStackKeyBecomeADeck() {
        let decks = AgentFeedDeck.group([
            deckCard("a", stackKey: "goal:one"), deckCard("b", stackKey: "goal:one", isRead: false), deckCard("c"),
            deckCard("d", stackKey: "goal:two"),
        ])
        XCTAssertEqual(decks.map(\.id), ["a", "c", "d"])
        XCTAssertEqual(decks[0].feedItems.map(\.feedItemId), ["a", "b"])
        XCTAssertTrue(decks[0].isDeck)
        XCTAssertFalse(decks[1].isDeck)
        XCTAssertFalse(decks[2].isDeck)
        XCTAssertEqual(decks[0].topItem.stackItemCount, 2)
        XCTAssertEqual(decks[0].topItem.stackUnreadCount, 1)
        XCTAssertTrue(decks[0].topItem.isStack)
        XCTAssertFalse(decks[2].topItem.isStack)
    }

    func testCardsWithNoKeyNeverJoinAndAnInterruptedKeyMakesTwoDecks() {
        let alone = AgentFeedDeck.group([deckCard("a"), deckCard("b")])
        XCTAssertEqual(alone.count, 2)
        let split = AgentFeedDeck.group([
            deckCard("a", stackKey: "goal:one"), deckCard("b", stackKey: "goal:two"), deckCard("c", stackKey: "goal:one"),
        ])
        XCTAssertEqual(split.count, 3)
        XCTAssertTrue(AgentFeedDeck.group([]).isEmpty)
    }

    func testChoosingSendsTheCardAndTheChoice() async throws {
        let card = #"{"feedItemId":"card-2","title":"New sign-in on a laptop","chosenChoiceKey":"mine"}"#
        let (connection, fake) = connection(answering: #"{"data":{"ChooseAgentFeedItem":\#(card)}}"#)
        let settled = try await connection.chooseAgentFeedItem("card-2", choiceKey: "mine")
        XCTAssertEqual(settled.chosenChoiceKey, "mine")
        let variables = try sentVariables(fake.sent[0])
        XCTAssertEqual(variables["feedItemId"], .string("card-2"))
        XCTAssertEqual(variables["choiceKey"], .string("mine"))
    }

    func testLikingShowingLessAndDismissingAnswerWithTheCard() async throws {
        let card = #"{"feedItemId":"card-1","title":"Sunny and mild","isLiked":true,"isDismissed":true}"#
        let (connection, fake) = connection(
            answering: #"{"data":{"LikeAgentFeedItem":\#(card),"ShowLessLikeAgentFeedItem":\#(card)}}"#)
        let liked = try await connection.likeAgentFeedItem("card-1", isLiked: true)
        XCTAssertTrue(liked.isLiked)
        XCTAssertEqual(try sentVariables(fake.sent[0])["isLiked"], .bool(true))
        let lessLikeThis = try await connection.showLessLikeAgentFeedItem("card-1")
        XCTAssertTrue(lessLikeThis.isDismissed)
    }

    func testDismissingSendsExactlyOneSelectorAndReturnsTheDismissedIds() async throws {
        let (connection, fake) = connection(answering: #"{"data":{"DismissAgentFeedItems":["card-1","card-2"]}}"#)
        let byIds = try await connection.dismissAgentFeedItems(.feedItemIds(["card-1", "card-2", "card-3"]))
        XCTAssertEqual(byIds, ["card-1", "card-2"])
        XCTAssertEqual(try sentVariables(fake.sent[0]), ["feedItemIds": .array([.string("card-1"), .string("card-2"), .string("card-3")])])
        _ = try await connection.dismissAgentFeedItems(.feedStackKey("stack-1"))
        XCTAssertEqual(try sentVariables(fake.sent[1]), ["feedStackKey": .string("stack-1")])
        _ = try await connection.dismissAgentFeedItems(.everyReadCard)
        XCTAssertEqual(try sentVariables(fake.sent[2]), ["isEveryReadCard": .bool(true)])
    }

    func testRestoringSendsTheIdsAndReturnsTheRestoredOnes() async throws {
        let (connection, fake) = connection(answering: #"{"data":{"RestoreAgentFeedItems":["card-1"]}}"#)
        let restored = try await connection.restoreAgentFeedItems(["card-1", "card-2"])
        XCTAssertEqual(restored, ["card-1"])
        XCTAssertEqual(try sentVariables(fake.sent[0])["feedItemIds"], .array([.string("card-1"), .string("card-2")]))
    }

    func testMarkingReadSendsTheIdsAndReturnsHowManyWereNew() async throws {
        let (connection, fake) = connection(answering: #"{"data":{"MarkAgentFeedRead":2}}"#)
        let newlyRead = try await connection.markAgentFeedRead(["card-1", "card-2"])
        XCTAssertEqual(newlyRead, 2)
        XCTAssertEqual(try sentVariables(fake.sent[0])["feedItemIds"], .array([.string("card-1"), .string("card-2")]))
    }

    func testDiscussingReturnsTheMainConversation() async throws {
        let (connection, fake) = connection(answering: #"{"data":{"DiscussAgentFeedItem":"conversation-main"}}"#)
        let conversationId = try await connection.discussAgentFeedItem("card-1")
        XCTAssertEqual(conversationId, "conversation-main")
        XCTAssertEqual(try sentVariables(fake.sent[0])["feedItemId"], .string("card-1"))
    }

    // MARK: Resolved, charts and camera stills

    private let richCardJSON = #"""
        {"feedItemId":"card-9","title":"Water in the cellar","isResolved":true,"resolvedAt":"2030-03-01T06:41:00Z",
         "resolutionNote":"The pump is running again.","resolvedByKind":"person",
         "chartBlocks":[
           {"chartKind":"series","chartTitle":"Cellar water level","unit":"cm","provenance":"Read from the sensor at 09:40",
            "xLabels":["Mon","Tue","Wed"],
            "series":[{"seriesName":"Level","seriesRole":"measured","values":[4,null,9.5]},
                      {"seriesName":"Average","seriesRole":"reference","values":[3,3,3]},
                      {"seriesName":"Guess","seriesRole":"somethingnew","values":[5,6,7]}],
            "markers":[{"markerAt":"Tue","markerLabel":"Pump stopped"}],"bars":null},
           {"chartKind":"bars","chartTitle":"Spending","unit":"USD","provenance":"Read from the bank at 09:40",
            "bars":[{"barLabel":"Groceries","barValue":212.5},{"barLabel":"Fuel","barValue":60}]},
           null
         ],
         "feedMedia":[{"mediaKey":"m1","feedMediaKind":"camera_still","imageUrl":"/api/v1/feed/items/card-9/media/m1",
           "mediaCaption":"A parcel by the door","cameraName":"Front door","capturedAt":"2030-03-01T14:02:11+02:00",
           "stillReason":"The camera where the parcel was left","playbackUrl":"https://cameras.example.com/play/1","liveUrl":"javascript:alert(1)"}]}
        """#

    private func richCard() async throws -> AgentFeedItem {
        let (connection, _) = connection(answering: #"{"data":{"ResolveAgentFeedItem":\#(richCardJSON)}}"#)
        return try await connection.resolveAgentFeedItem("card-9", resolutionNote: "The pump is running again.")
    }

    func testAResolvedCardKeepsWhoResolvedItAndWhen() async throws {
        let card = try await richCard()
        XCTAssertTrue(card.isResolved)
        XCTAssertEqual(card.resolvedDate, ServerTime.date("2030-03-01T06:41:00Z"))
        XCTAssertEqual(card.resolutionNote, "The pump is running again.")
        XCTAssertEqual(card.resolvedByKind, "person")
    }

    func testACardFromAnOlderServerIsNotResolvedAndHasNoCharts() async throws {
        let (connection, _) = connection(answering: pageJSON)
        let card = try await connection.agentFeed().feedItems[0]
        XCTAssertFalse(card.isResolved)
        XCTAssertNil(card.resolvedDate)
        XCTAssertEqual(card.resolutionNote, "")
        XCTAssertEqual(card.chartBlocks, [])
        XCTAssertEqual(card.cameraStills, [])
    }

    func testChartsDecodeWithNullsAndUnknownRoles() async throws {
        let card = try await richCard()
        // The null chart is left out.
        XCTAssertEqual(card.chartBlocks.count, 2)
        let series = card.chartBlocks[0]
        XCTAssertEqual(series.chartKind, .series)
        XCTAssertEqual(series.chartUnit, "cm")
        XCTAssertEqual(series.provenance, "Read from the sensor at 09:40")
        XCTAssertEqual(series.xLabels, ["Mon", "Tue", "Wed"])
        XCTAssertEqual(series.series[0].values, [4, nil, 9.5])
        XCTAssertEqual(series.series.map(\.seriesRole), [.measured, .reference, .measured])
        XCTAssertEqual(series.markers, [AgentFeedChartMarker(markerAt: "Tue", markerLabel: "Pump stopped")])
        XCTAssertTrue(series.isDrawable)
        let bars = card.chartBlocks[1]
        XCTAssertEqual(bars.chartKind, .bars)
        XCTAssertEqual(bars.bars.map(\.barLabel), ["Groceries", "Fuel"])
        // The number follows the phone's locale; the unit comes after it.
        XCTAssertTrue(bars.valueText(60).hasPrefix("60"))
        XCTAssertTrue(bars.valueText(60).hasSuffix(" USD"))
        XCTAssertEqual(card.drawableCharts.count, 2)
    }

    func testAChartWithNothingToDrawIsLeftOut() {
        XCTAssertFalse(AgentFeedChart(chartKindName: "bars").isDrawable)
        let empty = AgentFeedChart(
            xLabels: ["Mon", "Tue"], series: [AgentFeedChartSeries(seriesName: "Level", values: [nil, nil])])
        XCTAssertFalse(empty.isDrawable)
    }

    func testACameraStillKeepsTheCamerasOwnClock() async throws {
        let card = try await richCard()
        XCTAssertEqual(card.cameraStills.count, 1)
        XCTAssertTrue(card.pictureMedia.isEmpty)
        let still = card.cameraStills[0]
        XCTAssertEqual(still.mediaKind, .cameraStill)
        XCTAssertEqual(still.cameraName, "Front door")
        // The time of day is read as written, not converted to the phone's zone.
        XCTAssertEqual(still.capturedClockText, "14:02:11")
        XCTAssertEqual(still.stillReason, "The camera where the parcel was left")
        XCTAssertEqual(still.playbackAddress?.absoluteString, "https://cameras.example.com/play/1")
        // Only https and the app's own scheme are followed.
        XCTAssertNil(still.liveAddress)
        XCTAssertNil(AgentFeedMedia(mediaKey: "m", liveUrl: "http://cameras.example.com/live").liveAddress)
        XCTAssertEqual(AgentFeedMedia(mediaKey: "m", liveUrl: "teanode://camera/1").liveAddress?.scheme, "teanode")
        XCTAssertEqual(AgentFeedMedia(mediaKey: "m", capturedAt: "not a time").capturedClockText, "")
    }

    func testAZoneIsNamedOnlyWhenItIsNotThePhones() throws {
        XCTAssertEqual(AgentFeedZone.offsetSeconds(in: "2030-03-01T14:02:11+02:00"), 7200)
        XCTAssertEqual(AgentFeedZone.offsetSeconds(in: "2030-03-01T14:02:11-03:30"), -12600)
        XCTAssertEqual(AgentFeedZone.offsetSeconds(in: "2030-03-01T14:02:11Z"), 0)
        XCTAssertNil(AgentFeedZone.offsetSeconds(in: "2030-03-01"))
        XCTAssertEqual(AgentFeedZone.name(offsetSeconds: 7200), "UTC+2")
        XCTAssertEqual(AgentFeedZone.name(offsetSeconds: -12600), "UTC-3:30")
        XCTAssertEqual(AgentFeedZone.name(offsetSeconds: 0), "UTC")
        let tokyo = try XCTUnwrap(TimeZone(secondsFromGMT: 9 * 3600))
        let utc = try XCTUnwrap(TimeZone(secondsFromGMT: 0))
        XCTAssertNil(AgentFeedZone.foreignName(of: "2030-03-01T14:02:11+09:00", deviceZone: tokyo))
        XCTAssertEqual(AgentFeedZone.foreignName(of: "2030-03-01T14:02:11+09:00", deviceZone: utc), "UTC+9")
        XCTAssertNil(AgentFeedZone.foreignName(of: "", deviceZone: utc))
    }

    func testResolvingSendsTheCardAndATrimmedNoteOnlyWhenThereIsOne() async throws {
        let (connection, fake) = connection(answering: #"{"data":{"ResolveAgentFeedItem":{"feedItemId":"card-9","title":"Water","isResolved":true}}}"#)
        _ = try await connection.resolveAgentFeedItem("card-9", resolutionNote: "  Pump fixed.  ")
        XCTAssertEqual(try sentVariables(fake.sent[0]), ["feedItemId": .string("card-9"), "resolutionNote": .string("Pump fixed.")])
        _ = try await connection.resolveAgentFeedItem("card-9", resolutionNote: "   ")
        XCTAssertEqual(try sentVariables(fake.sent[1]), ["feedItemId": .string("card-9")])
    }

    func testUnresolvingSendsTheCardAndReturnsItOpenAgain() async throws {
        let (connection, fake) = connection(answering: #"{"data":{"UnresolveAgentFeedItem":{"feedItemId":"card-9","title":"Water","isResolved":false}}}"#)
        let card = try await connection.unresolveAgentFeedItem("card-9")
        XCTAssertFalse(card.isResolved)
        XCTAssertEqual(try sentVariables(fake.sent[0]), ["feedItemId": .string("card-9")])
    }

    func testTheFeedDocumentAsksForTheNewFields() {
        for field in ["isResolved", "resolvedAt", "resolutionNote", "resolvedByKind", "chartBlocks", "markerAt", "barValue", "cameraName", "capturedAt", "stillReason", "playbackUrl", "liveUrl"] {
            XCTAssertTrue(Documents.agentFeedItemFields.contains(field), "the card document leaves out \(field)")
        }
    }
}
