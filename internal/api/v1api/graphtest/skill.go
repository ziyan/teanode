package graphtest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// SkillShareWorld is the page-sharing world (ada and ben in one circle, cora in
// none of it, eve who cannot use circles) with ada's agent on, a payment skill
// installed, a worker whose computer for ada answers shell commands, and a way
// to make a call wait without a model.
type SkillShareWorld struct {
	*PageShareWorld
	Database db.Database
	Worker   *agent.Agent
	Computer *shellComputer
	AdaAgent *models.Agent
}

// shellComputer is ada's computer: it answers every command and counts them.
type shellComputer struct {
	worker  *agent.Agent
	agentId string
	Ran     atomic.Int32
}

func (self *shellComputer) Send(message []byte) error {
	var decoded struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(message, &decoded)
	self.Ran.Add(1)
	go self.worker.ComputerAnswered(self.agentId, self, decoded.ID, true, json.RawMessage(`{"stdout":"{\"id\":\"req_0001abcd\"}","stderr":"","exitCode":0}`), "")
	return nil
}

func NewSkillShareWorld(t *testing.T, pages *PageShareWorld, database db.Database, settings *api.Settings, fixturePath string) *SkillShareWorld {
	t.Helper()
	content, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	world := &SkillShareWorld{PageShareWorld: pages, Database: database}
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		found, err := tx.GetAgentByUser(world.Ada.ID)
		if err != nil || found == nil {
			t.Fatalf("GetAgentByUser: %v %v", found, err)
		}
		if world.AdaAgent, err = tx.UpdateAgent(found.ID, func(each *models.Agent) error {
			each.Enabled = true
			return nil
		}); err != nil {
			t.Fatalf("UpdateAgent: %s", err)
		}
		if _, err := tx.PutAgentSkill(&models.AgentSkill{Name: "payments", Version: "1", Description: "A fictional payment program", Content: string(content), Enabled: true}); err != nil {
			t.Fatalf("PutAgentSkill: %s", err)
		}
	})
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Server.Secret = "a secret for sealing in this test"
	world.Worker = agent.New(&agent.Settings{
		Database: world.Database, Configuration: func() *config.Configuration { return configuration },
		Instance: "skill-share-test", Tick: time.Hour,
	})
	settings.Agent = world.Worker
	world.Computer = &shellComputer{worker: world.Worker, agentId: world.AdaAgent.ID}
	world.Worker.AttachComputer(world.AdaAgent.ID, world.Computer, agent.ComputerIdentity{Name: "laptop", System: "linux", Home: "/home/example"})
	return world
}

const SkillShareFields = `{ id skillName toolNames ownerUsername granteeUsername paymentLimitMinor monthlyLimitMinor currencyCode isApprovalRequired isOwnedByCaller waitingCallCount }`
const SkillShareCallFields = `{ id toolName callState amountMinor currencyCode requestReason granteeUsername answerNote toolArguments amountArgumentName }`

func (self *SkillShareWorld) ShareQuery(toolNames string, granteeId string, extra string) string {
	return fmt.Sprintf(`mutation { ShareSkill(skillName: "payments", toolNames: %s, granteeUserId: %q %s) %s }`, toolNames, granteeId, extra, SkillShareFields)
}

// ShareWithBen makes a share that asks every time, so that every call waits.
func (self *SkillShareWorld) ShareWithBen(t *testing.T) string {
	t.Helper()
	data := self.Call(t, self.Ada, self.ShareQuery(`["pay"]`, self.Ben.ID, `, isApprovalRequired: true`))
	return data["ShareSkill"].(map[string]any)["id"].(string)
}

// WaitingCall makes a call of the share wait, as ben's agent would.
func (self *SkillShareWorld) WaitingCall(t *testing.T, shareId string) string {
	t.Helper()
	outcome, err := self.Worker.RunShared(context.Background(), &agent.SharedCall{
		ShareID: shareId, ToolName: "pay", GranteeUserID: self.Ben.ID, RequestReason: "the weekly groceries",
		Arguments: map[string]any{"action": "card", "merchant": "Example Store", "amount_minor": 2500, "currency": "usd"},
	})
	if err != nil || outcome.Call.CallState != models.SkillShareCallWaitingForApproval {
		t.Fatalf("a call that waits: %+v %v", outcome, err)
	}
	return outcome.Call.ID
}

func (self *SkillShareWorld) Answer(callId string, isApproved bool) string {
	return fmt.Sprintf(`mutation { AnswerSkillShareCall(callId: %q, isApproved: %v, answerNote: "ok") %s }`, callId, isApproved, SkillShareCallFields)
}

// ShareOf is the share the owner made with ben as the owner's dashboard lists
// it.
func (self *SkillShareWorld) ShareOf(t *testing.T) map[string]any {
	t.Helper()
	listed := self.Call(t, self.Ada, `query { ListSkillShares `+SkillShareFields+` }`)["ListSkillShares"].([]any)
	if len(listed) != 1 {
		t.Fatalf("the owner is shown %d shares: %v", len(listed), listed)
	}
	return listed[0].(map[string]any)
}
