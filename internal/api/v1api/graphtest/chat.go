package graphtest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/chat"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/storage"
)

type Chat struct {
	Database            db.Database
	Settings            *api.Settings
	Worker              *agent.Agent
	Hub                 *chat.Hub
	Configuration       *config.Configuration
	Frank, Grace, Heidi *models.User
	Operations          func(*models.User, *models.EffectivePermissions) (agent.Operations, error)
}

func NewChat(t *testing.T, database db.Database, settings *api.Settings, hasWorker bool) *Chat {
	t.Helper()
	world := &Chat{Database: database, Settings: settings}
	configuration := config.Default()
	world.Configuration = configuration
	world.Hub = chat.New(&chat.Settings{
		Database: world.Database, Configuration: func() *config.Configuration { return configuration }, Instance: "chat-test",
	})
	world.Settings.Chat = world.Hub
	if hasWorker {
		world.Worker = agent.New(&agent.Settings{
			Database: world.Database, Configuration: func() *config.Configuration { return configuration },
			Instance: "chat-test", Tick: time.Hour, Presence: world.Hub.Presence(), Phones: world.Hub.Phones(), ChatEvents: world.Hub,
		})
		world.Settings.Agent = world.Worker
	}
	dbtest.RunTransactionOn(t, world.Database, func(tx db.Transaction) {
		var err error
		if world.Frank, err = tx.CreateUser(&models.User{Username: "chat-frank", Name: "Chat-frank"}); err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		role, err := tx.CreateRole(&models.Role{Name: "chat-frank role", Permissions: []models.Permission{models.PermissionCircleUse, models.PermissionAgentUse}})
		if err != nil {
			t.Fatalf("CreateRole: %s", err)
		}
		if _, err := tx.CreateGroup(&models.Group{Name: "chat-frank group", UserIDs: []string{world.Frank.ID}, RoleIDs: []string{role.ID}}); err != nil {
			t.Fatalf("CreateGroup: %s", err)
		}
		if _, err := tx.CreateAgent(&models.Agent{UserID: world.Frank.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		create := func(username string, permissions ...models.Permission) *models.User {
			user, err := tx.CreateUser(&models.User{Username: username, Name: username})
			if err != nil {
				t.Fatalf("CreateUser: %s", err)
			}
			role, err := tx.CreateRole(&models.Role{Name: username + " role", Permissions: permissions})
			if err != nil {
				t.Fatalf("CreateRole: %s", err)
			}
			if _, err := tx.CreateGroup(&models.Group{Name: username + " group", UserIDs: []string{user.ID}, RoleIDs: []string{role.ID}}); err != nil {
				t.Fatalf("CreateGroup: %s", err)
			}
			return user
		}
		world.Grace = create("chat-grace", models.PermissionCircleUse, models.PermissionAgentUse)
		world.Heidi = create("chat-heidi", models.PermissionAgentAudit)
	})
	return world
}

// scriptedModel is an OpenAI-shaped server that answers each round of a turn
// from a script, and keeps what it was asked.
func scriptedModel(t *testing.T, script []string) (*httptest.Server, func() []map[string]any) {
	t.Helper()
	var requests []map[string]any
	var mutex sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		writer.Header().Set("Content-Type", "text/event-stream")
		// The server's own quick reaction is a call beside the turn.
		if strings.Contains(string(raw), "Choose the one emoji") {
			_, _ = writer.Write([]byte("data: {\"id\":\"r1\",\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":\"\U0001F440\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
			return
		}
		var round int
		func() {
			mutex.Lock()
			defer mutex.Unlock()
			requests = append(requests, body)
			round = min(len(requests)-1, len(script)-1)
		}()
		for _, line := range strings.Split(script[round], "\n") {
			_, _ = writer.Write([]byte("data: " + line + "\n\n"))
		}
		_, _ = writer.Write([]byte("data: [DONE]\n\n"))
	}))
	t.Cleanup(server.Close)
	return server, func() []map[string]any {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]map[string]any(nil), requests...)
	}
}

// A round that looks at the clock, and a round that answers.
const (
	ClockRound = `{"id":"s1","model":"m","choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"datetime","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}
{"id":"s1","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10}}`

	DentistRound = `{"id":"s2","model":"m","choices":[{"delta":{"content":"Thursday at 3."},"finish_reason":"stop"}]}
{"id":"s2","choices":[],"usage":{"prompt_tokens":120,"completion_tokens":8}}`
)

// WithModel gives the world's worker a model that answers from the script, and
// returns what it was asked.
func (self *Chat) WithModel(t *testing.T, script []string) func() []map[string]any {
	t.Helper()
	model, requests := scriptedModel(t, script)
	self.WithModelServer(t, model)
	return requests
}

// WithModelServer gives the world's worker a model served by the server.
func (self *Chat) WithModelServer(t *testing.T, model *httptest.Server) {
	t.Helper()
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "fake", Kind: "openai", BaseURL: model.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "fake:thinker"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		t.Fatalf("llm.Open: %s", err)
	}
	store, err := storage.Open(&storage.Settings{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	self.Worker = agent.New(&agent.Settings{
		Database: self.Database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration },
		Instance: "chat-test", Tick: time.Hour, Presence: self.Hub.Presence(), Phones: self.Hub.Phones(), ChatEvents: self.Hub,
	})
	// What a turn somebody else asked for may do is the owner's, through the API.
	self.Worker.SetOperationsFactory(func(ctx context.Context, owner *models.User) (agent.Operations, error) {
		permissions := models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})
		return self.Operations(owner, permissions)
	})
	self.Settings.Agent = self.Worker
}

// AgentOf is a person's agent row.
func (self *Chat) AgentOf(t *testing.T, user *models.User) *models.Agent {
	t.Helper()
	var found *models.Agent
	dbtest.RunTransactionOn(t, self.Database, func(tx db.Transaction) {
		var err error
		if found, err = tx.GetAgentByUser(user.ID); err != nil || found == nil {
			t.Fatalf("%s has no agent: %v", user.Username, err)
		}
	})
	return found
}

// ChatRelay stands in for the push relay: what was sent, to which phone.
type ChatRelay struct {
	mutex     sync.Mutex
	sent      []*push.Delivery
	WaitGroup *sync.WaitGroup
}

func (self *ChatRelay) Send(_ context.Context, _ string, delivery *push.Delivery) error {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.sent = append(self.sent, delivery)
	return nil
}

// Settled is what was sent once the background notifications are done.
func (self *ChatRelay) Settled() []*push.Delivery {
	self.WaitGroup.Wait()
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return append([]*push.Delivery(nil), self.sent...)
}
