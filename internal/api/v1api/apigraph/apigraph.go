// Package apigraph implements the GraphQL endpoint, which is the whole of the
// management API.
//
// Queries over mail, deliveries and reports read the database. Everything
// about domains, aliases, credentials, accounts and tokens reads and writes
// the configuration file through config.Store, so a change made here ends up
// in teanode.yaml and survives a restart. That is why the command line client
// goes through this endpoint too rather than editing the file: the running
// server is the only writer.
package apigraph

import (
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/graphql-go/graphql"
	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/api"
	accountsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/accounts"
	assistantapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/assistant"
	calendarapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/calendar"
	chatapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/chat"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph/computers"
	connectionsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/connections"
	contactapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/contacts"
	feedapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/feed"
	financeapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/finance"
	healthapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/health"
	identityapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/identity"
	journalapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/journal"
	previewapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/linkpreview"
	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	mailapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mail"
	mailboxapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/mailbox"
	memoryapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/memory"
	organizerapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/organizer"
	passwordapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/passwords"
	photoapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/photos"
	recordingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/recordings"
	routingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/routing"
	searchapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/search"
	sourcesapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/sources"
	systemapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/system"
	turnsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/turns"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/dns"
	"github.com/ziyan/teanode/internal/mailer"
	"github.com/ziyan/teanode/internal/place"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/upgrade"
	"github.com/ziyan/teanode/internal/util/ceremony"
	"github.com/ziyan/teanode/internal/util/geoip"
	"github.com/ziyan/teanode/internal/util/graphapi"
	"github.com/ziyan/teanode/internal/web"
)

var log = logging.MustGetLogger("apigraph")

type graph struct {
	*accountsapi.AccountsResolver
	*assistantapi.AssistantResolver
	*computers.ComputersResolver
	*connectionsapi.ConnectionsResolver
	*feedapi.FeedResolver
	*financeapi.FinanceResolver
	*healthapi.HealthResolver
	*identityapi.IdentityResolver
	*journalapi.JournalResolver
	*calendarapi.CalendarResolver
	*chatapi.ChatResolver
	*contactapi.ContactsResolver
	*previewapi.LinkPreviewResolver
	*locationapi.LocationResolver
	*mailapi.MailResolver
	*mailboxapi.MailboxResolver
	*memoryapi.MemoryResolver
	*organizerapi.OrganizerResolver
	*passwordapi.PasswordsResolver
	*sourcesapi.SourcesResolver
	*systemapi.SystemResolver
	*turnsapi.TurnsResolver
	*recordingapi.RecordingResolver
	*routingapi.RoutingResolver
	*searchapi.SearchResolver
	*photoapi.PhotoResolver

	placeProviderFor func(*config.Configuration) (place.Provider, error)

	database db.Database
	config   config.Store
	storage  storage.Storage
	locator  geoip.Locator
	verifier dns.Verifier
	mailer   mailer.Mailer
	settings *api.Settings

	// upgrade knows what has been released and can replace this binary with
	// it. Nil when the server was started without it, in which case the
	// dashboard is told there is nothing to say rather than shown an empty
	// card.
	upgrade upgrade.Manager
	schema  graphql.Schema

	// started is when this process built the API, which is close enough to
	// when it started to be what the dashboard shows as uptime.
	started time.Time

	// authenticator is used only by the session and passkey resolvers, which
	// are the only ones a browser calls before it is anybody.
	authenticator web.Authenticator

	// ceremonies parks half-finished WebAuthn challenges, and setup profiles
	// until their one download (mailbox_profile.go). In this process by
	// default; in Redis when one is configured, which is what makes both
	// work behind a load balancer.
	ceremonies ceremony.Store
}

// New builds the GraphQL component, generating the schema by reflection over
// the Query, Mutation and Subscription interfaces.
func New(database db.Database, configuration config.Store, messages storage.Storage, locator geoip.Locator, verifier dns.Verifier, sender mailer.Mailer, upgrader upgrade.Manager, authenticator web.Authenticator, ceremonies ceremony.Store, settings *api.Settings) (web.Component, error) {
	self := &graph{
		database:      database,
		config:        configuration,
		storage:       messages,
		locator:       locator,
		verifier:      verifier,
		mailer:        sender,
		upgrade:       upgrader,
		authenticator: authenticator,
		ceremonies:    ceremonies,
		settings:      settings,
		started:       time.Now(),
	}

	self.initializeIdentity()
	self.initializeTurns()
	self.initializeLinkPreviews()
	self.initializeAssistant()
	self.initializeFinance()
	self.initializeSystem()
	self.initializeConnections()
	self.initializeFeed()
	self.initializeComputers()
	self.HealthResolver = &healthapi.HealthResolver{Config: configuration, TellAboutShare: self.tellAboutShare}
	self.JournalResolver = &journalapi.JournalResolver{Config: configuration}
	self.initializePhotos()
	self.initializeAccounts()
	self.initializeCalendar()
	self.initializeLocation()
	self.initializeMail()
	self.initializeMailbox()
	self.initializeMemory()
	self.initializeOrganizer()
	self.initializeSources()
	self.initializeRecordings()
	self.initializeSearch()
	self.initializeRouting()
	self.initializeChat()
	self.initializeContacts()
	self.PasswordsResolver = &passwordapi.PasswordsResolver{Config: configuration}
	graphApi := graphapi.New()
	if worker := self.agentWorker(); worker != nil {
		worker.SetOperationsFactory(self.operationsFor)
	}
	var query Query = self
	var mutation Mutation = self
	var subscription Subscription = self
	if err := graphApi.Register(&query, &mutation, &subscription); err != nil {
		return nil, err
	}
	schema, err := graphApi.Build()
	if err != nil {
		return nil, err
	}
	self.schema = schema
	self.wrapServiceOperations()
	self.wrapQueryTransactions()
	self.wrapTransactionFreeMutations()
	// A device whose connection fails is taken off its call here, where the
	// call's people are told.
	if settings != nil && settings.Calls != nil {
		settings.Calls.SetDeviceLost(chatapi.DeviceLost(self.ChatResolver))
	}
	return self, nil
}

func (self *graph) AddRoutes(router *mux.Router) error {
	router.Path(api.PathGraphQL).Methods(http.MethodGet).HandlerFunc(self.webSocketView)
	router.Path(api.PathGraphQL).Methods(http.MethodPost).HandlerFunc(locationapi.WithLocation(self.LocationResolver, self.graphView))
	// The Model Context Protocol, for a harness using the person's tools.
	router.Path(api.PathAgentMCP).Methods(http.MethodPost).HandlerFunc(connectionsapi.MCPView(self.ConnectionsResolver))
	router.Path(api.PathAgentTab).Methods(http.MethodGet).HandlerFunc(computers.TabView(self.ComputersResolver))
	router.Path(api.PathAgentTabView).Methods(http.MethodGet).HandlerFunc(computers.TabViewerView(self.ComputersResolver))
	router.Path(api.PathAgentVoice).Methods(http.MethodGet).HandlerFunc(turnsapi.VoiceView(self.TurnsResolver))
	router.Path(api.PathAgentVoiceSample).Methods(http.MethodGet).HandlerFunc(turnsapi.VoiceSampleView(self.TurnsResolver))
	router.Path(api.PathAgentVoiceRead).Methods(http.MethodPost).HandlerFunc(turnsapi.VoiceReadView(self.TurnsResolver))
	router.Path(api.PathAgentComputer).Methods(http.MethodGet).HandlerFunc(computers.ComputerView(self.ComputersResolver))
	// Files for a draft go up as multipart bodies, not inside a query: a
	// browser can stream them and show how far along each is.
	router.Path(api.PathDraftAttachments).Methods(http.MethodPut).HandlerFunc(mailboxapi.DraftAttachmentsView(self.MailboxResolver))
	router.Path(api.PathNewDraftAttachments).Methods(http.MethodPost).HandlerFunc(mailboxapi.DraftAttachmentsView(self.MailboxResolver))
	// And files for a conversation with the agent, the same way.
	router.Path(api.PathRecordingPart).Methods(http.MethodPut).HandlerFunc(recordingapi.RecordingPartView(self.RecordingResolver))
	router.Path(api.PathRecordingComplete).Methods(http.MethodPost).HandlerFunc(recordingapi.RecordingCompleteView(self.RecordingResolver))
	router.Path(api.PathRecordingMedia).Methods(http.MethodGet, http.MethodHead).HandlerFunc(recordingapi.RecordingMediaView(self.RecordingResolver))
	router.Path(api.PathRecordingPlayback).Methods(http.MethodGet, http.MethodHead).HandlerFunc(recordingapi.RecordingPlaybackView(self.RecordingResolver))
	router.Path(api.PathRecordingLive).Methods(http.MethodGet).HandlerFunc(recordingapi.RecordingLiveView(self.RecordingResolver))
	// Photos and videos for the library go up over the resumable upload
	// protocol, and come back as previews and files for their owner.
	router.Path(api.PathPhotoUploads).Methods(http.MethodOptions, http.MethodPost).HandlerFunc(photoapi.PhotoUploadCollectionView(self.PhotoResolver))
	router.Path(api.PathPhotoUpload).Methods(http.MethodOptions, http.MethodHead, http.MethodPatch, http.MethodDelete).HandlerFunc(photoapi.PhotoUploadView(self.PhotoResolver))
	router.Path(api.PathPhotoPreview).Methods(http.MethodGet, http.MethodHead).HandlerFunc(photoapi.PhotoPreviewView(self.PhotoResolver))
	router.Path(api.PathPhotoFile).Methods(http.MethodGet, http.MethodHead).HandlerFunc(photoapi.PhotoFileView(self.PhotoResolver))
	router.Path(api.PathPhotoFacePicture).Methods(http.MethodGet, http.MethodHead).HandlerFunc(photoapi.PhotoFacePictureView(self.PhotoResolver))
	router.Path(api.PathPhotoPlaybackPreview).Methods(http.MethodGet, http.MethodHead).HandlerFunc(photoapi.PhotoPlaybackPreviewView(self.PhotoResolver))
	router.Path(api.PathPhotoPlaybackFile).Methods(http.MethodGet, http.MethodHead).HandlerFunc(photoapi.PhotoPlaybackFileView(self.PhotoResolver))
	router.Path(api.PathAgentAttachments).Methods(http.MethodPost).HandlerFunc(turnsapi.AgentAttachmentsView(self.TurnsResolver))
	router.Path(api.PathAgentAttachment).Methods(http.MethodGet, http.MethodHead).HandlerFunc(turnsapi.AgentAttachmentView(self.TurnsResolver))
	router.Path(api.PathAgentAttachmentUpload).Methods(http.MethodPut).HandlerFunc(turnsapi.AgentAttachmentUploadView(self.TurnsResolver))
	// A picture or a file of a coding session's turns, read from its
	// computer when it is looked at.
	router.Path(api.PathAgentHerdrFile).Methods(http.MethodGet, http.MethodHead).HandlerFunc(computers.HerdrFileHandler(self.ComputersResolver))
	// And the file behind a document a knowledge source indexed, so that
	// a page citing a screenshot can show the screenshot.
	router.Path(api.PathAgentDocumentFile).Methods(http.MethodGet).HandlerFunc(sourcesapi.DocumentFileView(self.SourcesResolver))
	// And a picture the agent put in an answer, fetched here rather than by
	// the browser.
	router.Path(api.PathAgentPicture).Methods(http.MethodGet).HandlerFunc(assistantapi.PictureView(self.AssistantResolver))
	// A contact's picture, which is inside its card and far too large to
	// carry through a listing.
	router.Path(api.PathContactPhoto).Methods(http.MethodGet, http.MethodHead).HandlerFunc(contactapi.ContactPhotoView(self.ContactsResolver))
	// A person's picture, which is a file in storage and far too large to
	// carry through a listing.
	router.Path(api.PathAvatarUser).Methods(http.MethodGet, http.MethodHead).HandlerFunc(self.avatarView)
	// The picture of a link preview, fetched from the linked page once and
	// served from here (linkpreview/link_preview.go).
	router.Path(api.PathLinkPreviewImage).Methods(http.MethodGet, http.MethodHead).HandlerFunc(self.linkPreviewImageView)
	router.Path(api.PathFeedMedia).Methods(http.MethodGet, http.MethodHead).HandlerFunc(feedapi.MediaHandler(self.FeedResolver))
	router.Path(api.PathShoppingPicture).Methods(http.MethodGet, http.MethodHead).HandlerFunc(organizerapi.ShoppingPictureView(self.OrganizerResolver))
	// The map style host's files, fetched here for the signed-in browser
	// (location_map.go).
	router.PathPrefix(api.PathMap + "/").Methods(http.MethodGet).HandlerFunc(locationapi.MapView(self.LocationResolver))
	// A setup profile, downloaded once by the device that installs it.
	router.Path(api.PathMailboxSetupProfile).Methods(http.MethodGet).HandlerFunc(mailboxapi.SetupProfileView(self.MailboxResolver))
	return nil
}
