package codingteam

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func newTeamWorker(t *testing.T, world *teamWorld) *teamFixture {
	t.Helper()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	fixture := &teamFixture{database: database, world: world}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		var err error
		if fixture.owner, err = tx.CreateUser(&models.User{Username: "robin", Name: "Robin Example", Timezone: "UTC"}); err != nil {
			t.Fatal(err)
		}
		if fixture.agent, err = tx.CreateAgent(&models.Agent{UserID: fixture.owner.ID, Enabled: true, FeedDestination: models.FeedDestinationMain}); err != nil {
			t.Fatal(err)
		}
	})
	world.agentId = fixture.agent.ID
	fixture.worker = New(t.Context(), new(sync.WaitGroup), database, world, fixture)
	t.Cleanup(fixture.worker.waitGroup.Wait)
	return fixture
}

func (self *teamWorld) ask(_ context.Context, action string, arguments *computer.HerdrArguments, _ time.Duration, target any) error {
	encoded, err := json.Marshal(arguments)
	if err != nil {
		return err
	}
	ok, answer := self.answer(action, encoded)
	if !ok {
		return errors.New(answer)
	}
	return json.Unmarshal([]byte(answer), target)
}

func (self *teamWorld) ComputerAgentIDs() []string { return []string{self.agentId} }

func (self *teamWorld) Computers(string) []*Computer {
	return []*Computer{{Name: "laptop", HasFeature: func(name string) bool {
		return name == computer.FeatureHerdr || name == computer.FeatureCodingTeam || name == computer.FeatureTeamRuns && !self.isRunReaderOld
	}, Ask: self.ask}}
}

func (self *teamWorld) Computer(agentId, computerName string) (*Computer, error) {
	if computerName != "" && computerName != "laptop" {
		return nil, errorprefix.New("codingteam: unknown computer")
	}
	return self.Computers(agentId)[0], nil
}

func (self *teamWorld) Read(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (*computer.HerdrReadResult, error) {
	var read computer.HerdrReadResult
	return &read, self.ask(ctx, "herdr_read", arguments, 0, &read)
}

func (self *teamWorld) Send(ctx context.Context, agentId, computerName string, arguments *computer.HerdrArguments) (bool, error) {
	err := self.ask(ctx, "herdr_send", arguments, 0, &computer.HerdrSendResult{})
	return err != nil && strings.Contains(err.Error(), "may not have been typed"), err
}

func (self *teamWorld) Answer(ctx context.Context, agentId, computerName, paneId, fingerprint string, option *computer.HerdrQuestionOption) (*computer.HerdrAnswerResult, error) {
	var answer computer.HerdrAnswerResult
	return &answer, self.ask(ctx, "herdr_answer", &computer.HerdrArguments{PaneID: paneId, QuestionFingerprint: fingerprint, OptionNumbers: []int{option.OptionNumber}, OptionLabels: []string{option.OptionLabel}}, 0, &answer)
}

func (self *teamWorld) Open(ctx context.Context, agentId, computerName, directory, kind, name string, shouldSkipPermissions bool, besidePaneId string) (*HerdrSession, error) {
	var session computer.HerdrSession
	err := self.ask(ctx, "herdr_open", &computer.HerdrArguments{Directory: directory, CodingAgentKind: kind, AgentName: name, ShouldSkipPermissions: shouldSkipPermissions, PaneID: besidePaneId}, 0, &session)
	return &HerdrSession{ComputerName: computerName, HerdrSession: &session}, err
}

func (self *teamWorld) Close(ctx context.Context, agentId, computerName, paneId string) error {
	return self.ask(ctx, "herdr_close", &computer.HerdrArguments{PaneID: paneId}, 0, &computer.HerdrCloseResult{})
}

func (self *teamFixture) Post(ctx context.Context, agentId string, item *models.AgentFeedItem) error {
	if !self.world.acceptFeed {
		return nil
	}
	item.AgentID, item.UserID = agentId, self.owner.ID
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		_, _, err := tx.UpsertAgentFeedItem(item, time.Now())
		return err
	})
}

func (self *teamFixture) Settle(context.Context, string, string, string, string) error { return nil }
func (self *teamFixture) NotifyQuestion(string, *push.Content)                         {}
func (self *teamFixture) Language(*models.Agent, *models.User) string                  { return "en" }
