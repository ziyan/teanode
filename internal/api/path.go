package api

import (
	"fmt"
	"net/url"
	"strings"
)

// Prefix is where the current API version is mounted. Everything the
// dashboard and the command line client call lives under it.
//
// The version is in the path rather than in a header so that a request can be
// read, logged and routed by a proxy without knowing anything about TeaNode,
// and so that a future version 2 can be served alongside version 1 rather
// than replacing it under everybody.
const Prefix = "/api/v1"

// The paths making up version 1.
const (
	// PathAgentTab is the websocket the browser extension attaches a tab
	// through, for the person's agent.
	PathAgentTab = Prefix + "/agent/tab"

	// PathAgentTabView is the websocket the dashboard's browser page
	// watches the person's tab through, and takes it over.
	PathAgentTabView = Prefix + "/agent/tab/view"

	// PathAgentVoice is the websocket the drawer streams the microphone
	// over, for the server to have transcribed.
	PathAgentVoice = Prefix + "/agent/voice"

	// PathAgentVoiceSample is a few words in one of the voices, for a
	// person choosing the one their answers are read in.
	PathAgentVoiceSample = Prefix + "/agent/voice/sample"

	// PathAgentVoiceRead is a piece of a message said in the person's voice,
	// for reading a message aloud.
	PathAgentVoiceRead = Prefix + "/agent/voice/read"

	// PathAgentComputer is the websocket `teanode computer` attaches the
	// person's computer through.
	PathAgentComputer = Prefix + "/agent/computer"

	// PathAgentHerdrFile is a picture or a file of a coding session's
	// turns, read from the computer the session is on when it is asked for:
	// whole, or as a preview with thumbnail=1. The query names the
	// computer, the pane and the reference a read gave.
	PathAgentHerdrFile = Prefix + "/agent/herdr/file"

	// PathAgentAttachments takes files for a conversation with the agent,
	// as a multipart body; PathAgentAttachment hands one back to its owner.
	// Recording media has its own bounded uploads and private playback.
	PathRecordingPart     = Prefix + "/recordings/media/{mediaId}/parts/{partIndex}"
	PathRecordingComplete = Prefix + "/recordings/media/{mediaId}/complete"
	PathRecordingMedia    = Prefix + "/recordings/media/{mediaId}"
	PathRecordingPlayback = Prefix + "/recordings/media/{mediaId}/playback"

	// PathRecordingLive is the websocket a capture streams its microphone to
	// for words as they are spoken.
	PathRecordingLive = Prefix + "/recordings/{recordingId}/live"

	// PathPhotoUploads takes a photo or a video for the library over the
	// resumable upload protocol, and PathPhotoUpload is one upload in
	// progress. Their bytes go up in parts a client can resume. A phone's
	// background upload signs in with a device password rather than a
	// session, so these are let through the middleware (see
	// PublicPrefixes) and the handler checks who is calling.
	PathPhotoUploads = Prefix + "/photos/uploads"
	PathPhotoUpload  = Prefix + "/photos/uploads/{photoUploadId}"

	// PathPhotoPreview serves a smaller copy of a photo for showing it, and
	// PathPhotoFile one of the files the photo is made of, to download.
	PathPhotoPreview = Prefix + "/photos/{photoId}/previews/{photoPreviewSize}"
	PathPhotoFile    = Prefix + "/photos/{photoId}/files/{photoFileRole}"

	// PathPhotoFacePicture serves the picture of one face found in a photo:
	// a square cut from the photo's large preview.
	PathPhotoFacePicture = Prefix + "/photos/faces/{photoFaceId}/picture"

	// PathPhotoPlaybackPreview and PathPhotoPlaybackFile serve the same bytes
	// to a player that cannot send the person's sign-in: the address
	// carries a signature made by PhotoPlaybackAddress, names one preview or file of
	// one photo, and expires. They are let through the middleware (see
	// PublicPrefixes) and the handler checks the signature.
	PathPhotoPlaybackPreview = Prefix + "/photos/playback/{photoId}/previews/{photoPreviewSize}"
	PathPhotoPlaybackFile    = Prefix + "/photos/playback/{photoId}/files/{photoFileRole}"

	PathAgentAttachments = Prefix + "/agent/attachments"
	PathAgentAttachment  = Prefix + "/agent/attachments/{attachmentId}"

	// PathAgentAttachmentUpload takes one PUT of the bytes of a file a
	// program is sending to the person's main chat, at the signed address
	// share_file answered with. It is under PathAgentAttachments, which
	// the middleware lets through (see PublicPrefixes), and the handler
	// checks the signature.
	PathAgentAttachmentUpload = Prefix + "/agent/attachments/{attachmentId}/upload"

	// AgentAttachmentTaxDocumentParameter, set to true on a
	// PathAgentAttachments upload, hands the files in as paystubs or tax
	// forms: their text, which holds the person's taxpayer number, is
	// never kept.
	AgentAttachmentTaxDocumentParameter = "isTaxDocument"

	// AgentAttachmentVoiceMessageParameter, set to true on a
	// PathAgentAttachments upload, hands the files in as the recording of a
	// voice message: each is made into one mono AAC file, its length and
	// waveform are worked out, and a recording too short, too long or
	// without sound is refused with a 422.
	AgentAttachmentVoiceMessageParameter = "isVoiceMessage"

	// PathAgentDocumentFile serves the bytes of one thing a knowledge
	// source indexed: the picture or the file a record came with, kept in
	// object storage under the document's key. The document itself is
	// read through the graph; this is the file behind it, so that a page
	// citing a screenshot can show the screenshot.
	PathAgentDocumentFile = Prefix + "/agent/documents/{documentId}/file"

	// PathAgentPicture fetches, for the person reading a conversation, an
	// image the agent put in an answer: one whose address a tool showed
	// the agent in that conversation, and no other.
	PathAgentPicture = Prefix + "/agent/conversations/{conversationId}/picture"

	// PathAgentMCP answers the Model Context Protocol, so that a harness
	// somebody codes in -- or any other program that speaks it -- can use
	// the person's own agent tools. One POST is one JSON-RPC message.
	PathAgentMCP = Prefix + "/mcp"

	// PathGraphQL is the whole of the management API. POST executes a query
	// or mutation; GET upgrades to a WebSocket for subscriptions.
	PathGraphQL = Prefix + "/graphql"

	// PathSend accepts a request to send a templated message.
	PathSend = Prefix + "/send/{domain}/{template}"

	// PathMailRaw serves a stored message in its original form, as a file the
	// browser can save.
	PathMailRaw = Prefix + "/mail/{mailId}/raw"

	// PathMailAttachment serves one part of a stored message: a file to save,
	// or the image an HTML part refers to with a cid: URL.
	PathMailAttachment = Prefix + "/mail/{mailId}/attachment/{index}"

	// PathDraftAttachments adds files to a draft, as a multipart body, and
	// answers with the draft that now holds them; PathNewDraftAttachments
	// makes the first draft of a message around the files.
	PathDraftAttachments    = Prefix + "/mailbox/drafts/{itemId}/attachments"
	PathNewDraftAttachments = Prefix + "/mailbox/{mailboxId}/drafts/attachments"

	// PathMediaUpload accepts a picture to put in a template. An operator's
	// action, so it is inside the API and behind a session.
	PathMediaUpload = Prefix + "/media"

	// PathMediaFile serves an uploaded picture. Outside the API prefix, and
	// so outside the session check, because the callers are the dashboard's
	// preview and — once a message has been sent — mail programs, which have
	// no session and never will.
	PathMediaFile = "/media/{mediaId}"

	// PathMediaLink serves a picture at an address belonging to one sent
	// message. Public, and short, because it goes in the message: a mail
	// program fetching it is how an open is noticed.
	PathMediaLink = "/m/{token}"

	// PathMailRemote fetches an image a message links to somewhere else, on
	// behalf of a reader who asked for it. The address in the query is the
	// address in the message.
	PathMailRemote = Prefix + "/mail/{mailId}/remote"

	// PathBimiLogoUpload accepts the logo a domain will publish for its own
	// mail. An operator's action, so it is inside the API and behind a
	// session.
	PathBimiLogoUpload = Prefix + "/domains/{domainId}/logo"

	// PathDomainLogo serves the same file to the dashboard, which shows the
	// operator what they published. Inside the API and behind a session,
	// because it is the dashboard asking rather than a receiver.
	PathDomainLogo = Prefix + "/domains/{domainId}/logo.svg"

	// PathBimiLogo serves that logo. Outside the API prefix and outside the
	// session check, because what fetches it is a receiving mail system
	// following a DNS record — it has no session and never will.
	PathBimiLogo = "/.well-known/bimi/{fileId}.svg"

	// PathSenderLogo serves the logo a sending domain publishes for its mail,
	// as this server fetched and cached it. Fetched here rather than by the
	// browser, so that showing one does not tell the sender which address
	// opened which message at what moment.
	PathSenderLogo = Prefix + "/logo/{domain}"

	// PathContactPhoto is the picture on a contact's card, served as an
	// image so that a page can show it without carrying four hundred
	// kilobytes of base64 through a listing.
	PathContactPhoto = Prefix + "/contacts/{contactId}/photo"

	// PathMap is the map style host's files (the style, its vector tiles,
	// fonts and icons), fetched by this server for the signed-in browser,
	// so that the dashboard's content security policy keeps allowing nothing
	// but this server and a viewer's browser never talks to a third party.
	// Only the host of the configured map style is ever fetched from,
	// whatever the address says. PathMapStyle is the style itself, wherever
	// on that host the configured style is.
	PathMap      = Prefix + "/map"
	PathMapStyle = PathMap + "/style"

	// PathAvatarUser is a person's picture, a square PNG. The address the
	// API hands out carries ?v=<when it changed>, so a new picture is a new
	// address and the old one can be cached for a day; ?size=64 asks for the
	// small one a list row needs.
	PathAvatarUser = Prefix + "/avatar/user/{userId}"

	// PathFeedMedia is the picture of a web page shown on a card of the
	// feed, as this server kept it: a JPEG scaled down to at most 1200
	// pixels wide, served only to the card's person. A changed picture has
	// a new key, so a copy can be kept for a day.
	PathFeedMedia = Prefix + "/feed/items/{feedItemId}/media/{mediaKey}"

	// PathLinkPreviewImage is the picture of a link preview, as this server
	// kept it: a JPEG scaled down to at most 600 pixels wide. Fetched from the
	// linked page once and served from here, so that showing a preview does
	// not tell the page's site who is reading. The name changes whenever the
	// picture does, so a copy can be kept for a day.
	PathLinkPreviewImage = Prefix + "/link-preview/image/{imageFileId}"

	// PathShoppingPicture is the picture of an item on a shopping list, kept
	// scaled down: found on the web by the agent or uploaded by a person.
	// Served to anybody the item's list reaches. The name of the picture's
	// file goes on the address as ?v=, so a changed picture has a new
	// address and the old one can be kept for a day.
	PathShoppingPicture = Prefix + "/shopping/pictures/{shoppingItemId}"

	// A setup profile for an iPhone or a Mac, downloaded once. The address
	// is the credential: Safari opens it without the person's session, and
	// it works for five minutes.
	PathMailboxSetupProfile = Prefix + "/mailbox/profile/{token}.mobileconfig"

	// The two documents a program reads before it knows how to ask for a
	// token. Outside the API prefix and outside the session check, like
	// PathBimiLogo above, because whatever fetches them has no credential
	// yet -- being told how to get one is the entire point of them.
	//
	// The protected resource document is served at two addresses because
	// clients disagree about which to ask for, and the disagreement is
	// visible in this tree: wellKnown in internal/mcp/oauth.go builds both
	// the suffixed and the prefixed form and tries them in turn. Answering
	// only one works with some clients and, with the rest, looks like a
	// document that would not parse.
	PathOAuthProtectedResource    = "/.well-known/oauth-protected-resource"
	PathOAuthProtectedResourceMCP = "/.well-known/oauth-protected-resource" + PathAgentMCP
	PathOAuthAuthorizationServer  = "/.well-known/oauth-authorization-server"

	// Where a program registers itself, sends a person to approve, and
	// swaps that approval for a token. Named here because the document at
	// PathOAuthAuthorizationServer has to publish the addresses, and a
	// published address and the route serving it must come from one place
	// or they drift apart silently.
	PathOAuthRegister  = "/oauth/register"
	PathOAuthAuthorize = "/oauth/authorize"
	PathOAuthToken     = "/oauth/token"
	PathOAuthRevoke    = "/oauth/revoke"

	// The dashboard page that shows a one-time code for the TeaNode phone
	// app to scan, signing it in as the person who is signed in there.
	PathOAuthConnect = "/connect"

	// The push relay's endpoints (internal/api/v1api/apipush): a phone
	// registering its device token, and a server sending a notification.
	PathPushRegistrations = Prefix + "/push/registrations"
	PathPushNotifications = Prefix + "/push/notifications"

	// AppConnectLink is what that code holds: the project's own address,
	// which the app claims, so a phone's camera opens the app (or the App
	// Store) with the server and the code. Both go after the "#", which a
	// browser never sends, so neither reaches the project's web server.
	AppConnectLink = "https://teanode.com/app/connect"
)

// BimiLogoUploadPath is PathBimiLogoUpload with its parameter filled in: where
// a logo is sent, which is a multipart request and so has no place in the
// schema.
func BimiLogoUploadPath(domainId string) string {
	return Prefix + "/domains/" + url.PathEscape(domainId) + "/logo"
}

// DomainLogoPath is PathDomainLogo with its parameter filled in.
func DomainLogoPath(domainId string) string {
	return Prefix + "/domains/" + url.PathEscape(domainId) + "/logo.svg"
}

// BimiLogoPath is PathBimiLogo with its parameter filled in. The address goes
// in a DNS record, so it has to keep meaning the same thing.
func BimiLogoPath(fileId string) string {
	return "/.well-known/bimi/" + fileId + ".svg"
}

// SenderLogoPath is PathSenderLogo with its parameter filled in.
func SenderLogoPath(domain string) string {
	return Prefix + "/logo/" + url.PathEscape(domain)
}

// AgentHerdrFilePath is PathAgentHerdrFile for one picture or file of a
// session's turns, or its preview.
func AgentHerdrFilePath(computerName, paneId, herdrFileReference string, isThumbnail bool) string {
	query := url.Values{"computer": {computerName}, "paneId": {paneId}, "reference": {herdrFileReference}}
	if isThumbnail {
		query.Set("thumbnail", "1")
	}
	return PathAgentHerdrFile + "?" + query.Encode()
}

// AgentAttachmentPath is PathAgentAttachment with its parameter filled in.
func AgentAttachmentPath(attachmentId string) string {
	return Prefix + "/agent/attachments/" + url.PathEscape(attachmentId)
}

// FeedMediaPath is PathFeedMedia with its parameters filled in.
func FeedMediaPath(feedItemId, mediaKey string) string {
	return Prefix + "/feed/items/" + url.PathEscape(feedItemId) + "/media/" + url.PathEscape(mediaKey)
}

// LinkPreviewImagePath is PathLinkPreviewImage with its parameter filled in.
func LinkPreviewImagePath(imageFileId string) string {
	return Prefix + "/link-preview/image/" + url.PathEscape(imageFileId)
}

// ShoppingPicturePath is PathShoppingPicture with its parameter filled in,
// and the picture's file named so that a new picture has a new address.
func ShoppingPicturePath(shoppingItemId, pictureFileId string) string {
	return Prefix + "/shopping/pictures/" + url.PathEscape(shoppingItemId) + "?v=" + url.QueryEscape(pictureFileId)
}

// AgentDocumentFilePath is PathAgentDocumentFile with its parameter filled
// in: where the bytes of one indexed document are served from.
func AgentDocumentFilePath(documentId string) string {
	return Prefix + "/agent/documents/" + url.PathEscape(documentId) + "/file"
}

// PhotoUploadPath is PathPhotoUpload with its parameter filled in.
func PhotoUploadPath(photoUploadId string) string {
	return PathPhotoUploads + "/" + url.PathEscape(photoUploadId)
}

// PhotoPreviewPath is PathPhotoPreview with its parameters filled in.
func PhotoPreviewPath(photoId, photoPreviewSize string) string {
	return Prefix + "/photos/" + url.PathEscape(photoId) + "/previews/" + url.PathEscape(photoPreviewSize)
}

// PhotoFacePicturePath is PathPhotoFacePicture with its parameter filled in.
func PhotoFacePicturePath(photoFaceId string) string {
	return Prefix + "/photos/faces/" + url.PathEscape(photoFaceId) + "/picture"
}

// PhotoFilePath is PathPhotoFile with its parameters filled in.
func PhotoFilePath(photoId, photoFileRole string) string {
	return Prefix + "/photos/" + url.PathEscape(photoId) + "/files/" + url.PathEscape(photoFileRole)
}

// PhotoPlaybackPreviewPath is PathPhotoPlaybackPreview with its parameters filled
// in.
func PhotoPlaybackPreviewPath(photoId, photoPreviewSize string) string {
	return Prefix + "/photos/playback/" + url.PathEscape(photoId) + "/previews/" + url.PathEscape(photoPreviewSize)
}

// PhotoPlaybackFilePath is PathPhotoPlaybackFile with its parameters filled in.
func PhotoPlaybackFilePath(photoId, photoFileRole string) string {
	return Prefix + "/photos/playback/" + url.PathEscape(photoId) + "/files/" + url.PathEscape(photoFileRole)
}

// MailAttachmentPath is PathMailAttachment with its parameters filled in.
func MailAttachmentPath(mailId string, index int) string {
	return fmt.Sprintf("%s/mail/%s/attachment/%d", Prefix, mailId, index)
}

// MediaPath is PathMediaFile with its parameter filled in. It is where a
// picture lives while a template is being edited; a sent message names an
// address of its own instead.
func MediaPath(mediaId string) string {
	return "/media/" + mediaId
}

// MediaLinkPath is PathMediaLink with its token filled in.
func MediaLinkPath(token string) string {
	return "/m/" + token
}

// MailRemotePath is PathMailRemote with its parameter filled in. The caller
// appends the address it wants, escaped.
func MailRemotePath(mailId string) string {
	return fmt.Sprintf("%s/mail/%s/remote", Prefix, mailId)
}

const ()

// PublicPaths are reachable without the middleware turning them away.
//
// The GraphQL endpoint is on the list, which looks alarming and is not:
// logging in happens there, so a caller has to be able to reach it before
// being anybody. Authorization is the resolvers' job — every one of them
// refuses a caller who is not an operator, and TestEveryOperationAuthorizes
// fails if a new one forgets. The middleware was never the thing keeping the
// mail private; it was a second lock on the same door, and having it made the
// login endpoints have to live outside GraphQL.
func PublicPaths() []string {
	return []string{
		PathGraphQL, PathAgentTab, PathAgentTabView, PathAgentComputer, PathAgentVoice,
		// A phone uploads photos with a device password in an HTTP Basic
		// header, which the authenticator does not know; the handler checks
		// it, and refuses a caller who has neither that nor a session.
		PathPhotoUploads,
		// A program reads these precisely because it has no credential
		// yet; refusing them would refuse the answer to the refusal.
		PathOAuthProtectedResource, PathOAuthProtectedResourceMCP, PathOAuthAuthorizationServer,
		// The push relay serves phones and servers that have no account
		// here; it answers 404 unless the operator turned it on, and limits
		// what it does per address and per phone.
		PathPushRegistrations, PathPushNotifications,
	}
}

// IsRecordingLivePath says whether a path is a recording's live socket,
// PathRecordingLive with its id filled in. Like PathAgentVoice it is let
// through the middleware: a phone opens it with its token in the first
// message, which the handler checks, since a websocket from a phone cannot
// be counted on to carry a header, and a session cookie is taken only from
// this server's own pages.
func IsRecordingLivePath(path string) bool {
	recordingId, isLive := strings.CutSuffix(strings.TrimPrefix(path, Prefix+"/recordings/"), "/live")
	return isLive && strings.HasPrefix(path, Prefix+"/recordings/") && recordingId != "" && !strings.Contains(recordingId, "/")
}

// PublicPrefixes are reachable without the middleware turning them away, for
// paths with a parameter in them, which an exact match cannot name.
//
// The send endpoint is here because the caller is not an operator: it is an
// application holding an SMTP credential, and it authenticates with that
// credential inside the handler, the way it would at the submission port.
// The middleware turning it away for having no session made the endpoint
// unreachable on any server with an account, which is every server.
func PublicPrefixes() []string {
	// Sending with an API key carries its own authentication; single
	// sign-on is how somebody with no session yet gets one.
	//
	// Fetching one file of a conversation is here because a picture and a
	// framed artifact are fetched by the browser itself, which cannot be
	// told to send a header: those carry the token in the address, and the
	// handler checks it exactly as a header would be checked. The trailing
	// slash keeps it to fetching one file by its id; uploading, which is
	// the same path without it, stays behind the middleware. Without this
	// the drawer framed into another site showed neither, because the
	// middleware turned the request away before the handler could look at
	// the token.
	//
	// A setup profile is downloaded by Safari or Settings on the device
	// that installs it, which has no session: its address is the
	// credential, and it works once.
	//
	// An upload in progress is one of the photo upload paths, for the same
	// reason as the collection above.
	//
	// A photo's signed playback address is here because a player fetches it
	// itself and cannot send a header; the signature in the address is what
	// the handler checks, and it names one file and expires.
	return []string{Prefix + "/send/", Prefix + "/sso/", PathAgentAttachments + "/", Prefix + "/mailbox/profile/", PathPhotoUploads + "/", Prefix + "/photos/playback/"}
}
