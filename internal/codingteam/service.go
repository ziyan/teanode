// Package codingteam coordinates projects and coding sessions across computers.
package codingteam

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
)

var log = logging.MustGetLogger("agent")

const (
	ListWait            = 15 * time.Second
	FeedLabelCharacters = 80
	FeedFactCharacters  = 200
)

type Database interface {
	TransactionContext(context.Context, func(db.Transaction) error) error
}

type Computer struct {
	Name       string
	HasFeature func(string) bool
	Ask        func(context.Context, string, *computer.HerdrArguments, time.Duration, any) error
}

type HerdrSession struct {
	ComputerName string
	*computer.HerdrSession
}

type RoleRequest struct {
	ComputerName, PaneID, SessionID, Directory string
	RemoteURLs                                 []string
}

type Sessions interface {
	Computers(agentId string) []*Computer
	Computer(agentId, computerName string) (*Computer, error)
	Read(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (*computer.HerdrReadResult, error)
	Send(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (isUncertain bool, err error)
	Answer(ctx context.Context, agentId, computerName, paneId, fingerprint string, option *computer.HerdrQuestionOption) (*computer.HerdrAnswerResult, error)
	Open(ctx context.Context, agentId, computerName, directory, kind, name string, shouldSkipPermissions bool, besidePaneId string) (*HerdrSession, error)
	Close(ctx context.Context, agentId, computerName, paneId string) error
}

type Notices interface {
	Post(context.Context, string, *models.AgentFeedItem) error
	Settle(ctx context.Context, agentId, computerName, paneId, answerText string) error
	NotifyQuestion(string, *push.Content)
	Language(*models.Agent, *models.User) string
}

type Team struct {
	ctx       context.Context
	waitGroup *sync.WaitGroup
	database  Database
	sessions  Sessions
	notices   Notices

	// teamReports is what each computer last said of its coding sessions,
	// teamWork the open work of each repository, both by agent, and
	// tendingTeams says the tick's look at them is under way.
	teamMutex     sync.Mutex
	teamReports   map[string]*keptTeamReport
	teamWork      map[string]*keptTeamWork
	tendingTeams  atomic.Bool
	lastLeadLook  time.Time
	lastWatchLook time.Time
	// computerSamples is the last hour of each computer's processor, by the
	// keys of teamReports, teamWorkRefreshedAt when the work of an agent's
	// projects was last read behind a page, both under teamMutex, and
	// lastProjectSamples when an agent's projects were last noted, which only
	// the tick touches.
	computerSamples     map[string][]*ComputerSample
	teamWorkRefreshedAt map[string]time.Time
	lastProjectSamples  map[string]time.Time

	// assignMutex is held while work is typed into sessions, so that no line is
	// typed twice.
	assignMutex sync.Mutex
}

// New shares the agent's cancellation and shutdown barrier with all team work.
func New(ctx context.Context, workers *sync.WaitGroup, database Database, sessions Sessions, notices Notices) *Team {
	return &Team{ctx: ctx, waitGroup: workers, database: database, sessions: sessions, notices: notices}
}

func askHerdr[Result any](ctx context.Context, attached *Computer, action string, arguments *computer.HerdrArguments, wait time.Duration) (*Result, error) {
	var result Result
	if err := attached.Ask(ctx, action, arguments, wait, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func cutMarked(text string, characters int) string {
	runes := []rune(text)
	if len(runes) <= characters {
		return text
	}
	return strings.TrimSpace(string(runes[:characters])) + "…"
}

// PaneNameOf is a session's pane as the person knows it in herdr, or its
// id where herdr gave it no name.
func PaneNameOf(session *computer.HerdrSession) string {
	if name := strings.TrimSpace(session.PaneName); name != "" {
		return name
	}
	return "pane " + session.PaneID
}

// CodingAgentName is what a coding agent is called to the person.
func CodingAgentName(codingAgentKind string) string {
	switch codingAgentKind {
	case computer.CodingAgentKindClaude:
		return "Claude Code"
	case computer.CodingAgentKindCodex:
		return "Codex"
	}
	return codingAgentKind
}
