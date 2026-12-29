// Package db provides the database interface.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/aggregate"
)

var log = logging.MustGetLogger("db")

var (
	ErrInvalidOptions   = errors.New("db: invalid options")
	ErrAlreadyExists    = errors.New("db: already exists")
	ErrInvalidEmail     = errors.New("db: invalid email")
	ErrInvalidArguments = errors.New("db: invalid arguments")
	ErrNotFound         = errors.New("db: not found")

	// ErrTooMuchAsked is a question whose answer is larger than this server
	// will build: a stretch of time holding more times something happens
	// than it will describe at once. The asker is told, because the
	// alternative -- the first hundred thousand, silently -- answers "when
	// is this person busy" with a window that stops in the middle.
	ErrTooMuchAsked = errors.New("db: more was asked for than this server answers at once")

	// ErrLimitReached is a bound on what one person may make or do, such as
	// how many circles they made or how many people a group chat holds. The
	// error says which in words the person can act on, and is shown to them.
	ErrLimitReached = errors.New("db: a limit is reached")
)

// limitError is ErrLimitReached with the words that say which limit.
type limitError struct {
	limitMessage string
}

func (self *limitError) Error() string { return self.limitMessage }

func (self *limitError) Is(target error) bool { return target == ErrLimitReached }

// limitReached is a refusal that names a limit, in words for the person.
func limitReached(format string, arguments ...any) error {
	return &limitError{limitMessage: fmt.Sprintf(format, arguments...)}
}

type Options struct {
	// if supplied, limit the number of rows to return
	Limit uint64

	// if supplied, offset the returned rows
	Offset uint64

	// if supplied, offset the returned rows
	Cursor string

	// Aggregations is the filter, sort and distinct pipeline the caller
	// asked for. Running it here rather than in the browser is the point:
	// the browser only has the rows it fetched, and "which domains have
	// mail" is a question about all of them.
	Aggregations aggregate.Pipeline

	// Columns says which fields the pipeline may name, for the table being
	// queried. A query with a pipeline and no columns refuses everything,
	// which is the safe direction to be wrong in.
	Columns aggregate.Columns
}

// Facet is one value of a column and how many rows carry it: what fills a
// filter menu, and the number beside each option.
type Facet struct {
	Value string
	Count int
}

type Database interface {
	// The settings, read on start and on every change made elsewhere.
	ConfigurationOperation

	// SetSecret hands over the server secret the domain table's secrets are
	// sealed with, once the settings that hold it have been read.
	SetSecret(secret []byte) error

	// Users are looked up on every authenticated request, outside any
	// transaction.
	UserLookup

	// MailExists says whether a stored message still has a row, for the
	// spool sweep deciding what it may remove.
	MailExists(mailId string) (bool, error)

	// ListenFolderChanges delivers the id of each folder any instance
	// changes, until the context ends.
	ListenFolderChanges(ctx context.Context) (<-chan string, error)

	// NotifyAgentEvent tells every instance about an event of a turn, and
	// ListenAgentEvents delivers what the others said, until the context
	// ends. The payload is the instance's to shape; what a slow listener
	// misses is not kept.
	// LockSession, TryLockSession and WhileLocked hold an advisory lock
	// across transactions, on a connection of their own: what makes a long
	// sweep, or a name, one instance's at a time (see LockKey).
	LockSession(ctx context.Context, key int64) (func(), error)
	TryLockSession(ctx context.Context, key int64) (func(), bool, error)
	WhileLocked(ctx context.Context, key int64, work func(context.Context) error) (bool, error)
	DescribeSessionLockHolder(ctx context.Context, key int64) (string, error)

	NotifyAgentEvent(payload string) error
	ListenAgentEvents(ctx context.Context) (<-chan string, error)

	// NotifyChatEvent and ListenChatEvents are the same for what happens in a
	// chat, which exists whether or not the server runs an agent.
	NotifyChatEvent(payload string) error
	ListenChatEvents(ctx context.Context) (<-chan string, error)

	// NotifyLocationEvent and ListenLocationEvents are the same for a
	// person's location having been reported: the payload is a LocationEvent
	// holding the person's id and never a coordinate, and the ids of people who
	// were reading it and now cannot, when a share ended.
	NotifyLocationEvent(userId string, endedForUserIds ...string) error
	ListenLocationEvents(ctx context.Context) (<-chan string, error)

	// NotifyShoppingEvent and ListenShoppingEvents are the same for a
	// shopping list having changed: the payload is a ShoppingEvent holding
	// the list's id, and the ids of people who could read it until now.
	NotifyShoppingEvent(shoppingListId string, endedForUserIds ...string) error
	ListenShoppingEvents(ctx context.Context) (<-chan string, error)

	// NotifyChatCallEvent and ListenChatCallEvents are the same for a call
	// in a chat: it rang, somebody joined or left, it ended. The people
	// given are those with a part in it, told so that every tab and phone of
	// theirs on any instance reads the call again.
	NotifyChatCallEvent(callId string, userIds []string) error
	ListenChatCallEvents(ctx context.Context) (<-chan string, error)

	// NotifyFeedEvent and ListenFeedEvents are the same for a card of an
	// agent's feed posted, replaced, settled or dismissed: the payload is a
	// models.FeedEvent naming the person it is for.
	NotifyFeedEvent(event *models.FeedEvent) error
	ListenFeedEvents(ctx context.Context) (<-chan string, error)

	// NotifyPresenceEvent and ListenPresenceEvents carry what a person's
	// tabs and phones report about being shown, to every instance.
	NotifyPresenceEvent(payload string) error
	ListenPresenceEvents(ctx context.Context) (<-chan string, error)

	// NotifyAgentCommand and ListenAgentCommands are the same for a word
	// to a turn — stop, an answer, a decision on a card — from an instance
	// that is not running it.
	NotifyAgentCommand(payload string) error
	ListenAgentCommands(ctx context.Context) (<-chan string, error)

	// Sessions, API tokens and passkeys are read and written outside a
	// transaction: every authenticated request looks one up, and wrapping
	// that in a transaction would buy nothing.
	SessionOperation
	TokenOperation
	OAuthOperation
	PasskeyOperation

	// Items deleted long enough ago are swept outside a transaction, as
	// sessions and tokens are.
	PasswordsScavengeOperation

	// Media is read on every request for a picture in a sent message, which
	// arrives from a mail program with no session and no transaction to join.
	MediaOperation
	MediaLinkOperation

	// The built-in spam filter reads its learned counts while scoring a
	// message, outside any transaction the delivery is in: an advisory score
	// must not be able to hold a delivery's transaction open.
	SpamOperation

	// VectorIndexing says whether the database ranks vectors itself, and
	// EnsureVectorIndex builds the index one table needs for one model.
	// Both are outside any transaction: the first is asked once at start,
	// the second is DDL. See database_vector.go.
	VectorIndexing() bool
	EnsureVectorIndex(table VectorTable, model string, dimension int) error

	// migrate database schema
	Migrate() error
	UnknownMigrations() ([]string, error)

	// close opened database
	Close() error

	// Transaction runs a function in a transaction, as the server itself.
	Transaction(func(Transaction) error) error

	// TransactionContext runs a function in a transaction on behalf of
	// whoever the context says is acting, so that every audited write in it
	// names them. See ContextWithAuditPrincipal.
	TransactionContext(ctx context.Context, function func(Transaction) error) error
}

type Transaction interface {
	Commit() error

	// AfterCommit queues a non-durable in-memory update after successful SQL
	// commit. Rollback discards it, including rollback of a nested command.
	// Callbacks must be short in-memory operations and must not panic or use
	// the completed transaction. Durable work belongs in database queue records.
	AfterCommit(callback func())

	// TransactionContext runs one command under a savepoint on this connection.
	// A failure rolls back only that command; success remains subject to the
	// outer transaction's commit. The nested transaction cannot commit early.
	TransactionContext(ctx context.Context, function func(Transaction) error) error

	// TryAdvisoryLock takes an advisory lock for the rest of the
	// transaction, or says another transaction holds it.
	TryAdvisoryLock(key int64) (bool, error)

	ThrottleOperation
	AcmeChallengeOperation
	McpHeldResultOperation
	LocationVisitNoticeOperation
	AgentProviderSignInOperation
	AgentTurnOperation
	OversightOperation
	AgentComputerAttachmentOperation

	DomainOperation
	AliasOperation
	CredentialOperation
	UserOperation
	RoleOperation
	GroupOperation
	CircleOperation
	RelationshipOperation
	CalendarShareOperation
	LocationOperation
	LocationLockOperation
	LocationPauseOperation
	LocationPermissionOperation
	TravelOperation
	LocationNotificationMuteOperation
	LocationKnowledgeOperation
	PhotoKnowledgeOperation
	LocationShareOperation
	HealthOperation
	JournalOperation
	JournalSourceOperation
	HealthLockOperation
	HealthShareOperation
	FinanceShareOperation
	AllFinanceShareOperation
	PasswordsOperation
	PageShareOperation
	SkillShareOperation
	RecordingShareOperation
	ShoppingOperation
	ChatOperation
	ChatAgentOperation
	AuditOperation
	SyncOperation
	MailboxOperation
	PersonCardOperation
	LinkPreviewOperation
	SubscriptionQuery
	BimiQuery
	IdentityOperation
	AgentOperation
	InsightOperation
	ReactionOperation
	AttachmentOperation
	RecordingTextCorrectionOperation
	RecordingReferenceOperation
	RecordingSpeakerOperation
	RecordingTemporarySpeakerOperation
	RecordingKnowledgeOperation
	RecordingTranscriptOperation
	RecordingLiveUtteranceOperation
	RecordingPreviewOperation
	RecordingOperation
	RecordingMetadataOperation
	PhotoOperation
	PhotoAlbumOperation
	PhotoAlbumShareOperation
	SharingOperation
	PhotoFaceOperation
	PhotoReadingOperation
	PhotoUploadOperation
	RecordingRetryOperation
	ReplyOperation
	EmbeddingOperation
	VectorOperation
	PlanUsageOperation
	AgentBillingOperation
	StorageUsageOperation
	OverviewSectionOperation
	GraphOperation
	KnowledgeOperation
	DreamOperation
	OverviewOperation
	ThemeOperation
	RevisionOperation
	MemoryOperation
	ConnectionOperation
	ChannelOperation
	PhoneOperation
	EvaluationOperation
	InteractionOperation
	IdeaOperation
	CodingTeamOperation
	BackgroundWorkOperation
	VoiceTimingOperation
	GoalOperation
	FeedOperation
	WatchedItemOperation
	AlertOperation
	FinanceOperation
	FinanceImportOperation
	FinanceReceiptOperation
	FinanceTaxOperation
	TaxYearOperation
	ExchangeRateOperation
	NetWorthOperation
	BudgetOperation

	DomainUsageOperation
	AliasUsageOperation
	CredentialUsageOperation
	MailOperation
	SubmissionOperation
	CalendarRequestOperation
	MediaCompositionOperation
	DeliveryOperation
	ReportOperation
	LayoutOperation
	TemplateOperation
}

// ThrottleOperation is what every instance counts together: the turns of
// something that happens at most once in a while, and the token buckets of
// the limits that guard a password.
type ThrottleOperation interface {
	TakeThrottle(throttleKey string, interval time.Duration, now time.Time) (bool, error)
	TakeThrottleWait(throttleKey string, interval time.Duration, now time.Time) (bool, error)
	DeleteThrottlesTakenBefore(before time.Time) (int64, error)
	TakeRateLimitToken(limiterKey string, ratePerSecond float64, capacity int64, now time.Time) (bool, error)
	SpendRateLimitTokens(limiterKey string, ratePerSecond float64, capacity, tokenCount int64, now time.Time) error
	CountRateLimitTokens(limiterKey string, ratePerSecond float64, capacity int64, now time.Time) (float64, error)
	DeleteRateLimitBucketsRefilledBefore(before time.Time) (int64, error)
}
