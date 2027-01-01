package graphtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/web"
)

// Media supplies temporary storage and accounts for upload and photo tests.
type Media struct {
	Test     *testing.T
	Database db.Database
	Files    storage.Storage
	Config   config.Store
	Server   *httptest.Server
}

// TestUserHeader stands in for the session: the middleware turns a bearer
// token or a cookie into the authenticated username header.
const TestUserHeader = "X-Test-Session-Username"

func NewMedia(test *testing.T) *Media {
	test.Helper()
	database, release := dbtest.AcquireDatabase(test)
	test.Cleanup(release)
	files, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = files.Close() })
	// Photos are on unless an operator turns them off; the world says so
	// outright, so that no test depends on the default.
	configuration := config.Example()
	configuration.Services.Photos.IsEnabled = new(true)
	// Signed addresses need the server's secret, which setup generates.
	configuration.Server.Secret = "photo-test-signing-secret"
	return &Media{Test: test, Database: database, Files: files, Config: config.NewMemoryStore(configuration)}
}

func (self *Media) Serve(component web.Component) {
	test := self.Test
	test.Helper()
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		test.Fatal(err)
	}
	self.Server = httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.Header.Del(api.AuthenticatedUsernameHeader)
		if username := request.Header.Get(TestUserHeader); username != "" {
			request.Header.Set(api.AuthenticatedUsernameHeader, username)
		}
		router.ServeHTTP(response, request)
	}))
	test.Cleanup(self.Server.Close)
}

// Person is an account that may keep photos, or one that may not.
func (self *Media) Person(username string, permissions ...models.Permission) string {
	self.Test.Helper()
	userId := dbtest.CreateUser(self.Test, self.Database, username)
	if len(permissions) > 0 {
		dbtest.RunTransactionOn(self.Test, self.Database, func(transaction db.Transaction) {
			role, err := transaction.CreateRole(&models.Role{Name: "Role of " + username, Permissions: permissions})
			if err != nil {
				self.Test.Fatal(err)
			}
			if _, err := transaction.CreateGroup(&models.Group{Name: "Group of " + username, UserIDs: []string{userId}, RoleIDs: []string{role.ID}}); err != nil {
				self.Test.Fatal(err)
			}
		})
	}
	return userId
}

// NewWorker makes an agent worker with a model for the
// bulk work, which is never called: asking for a description only queues one.
func (self *Media) NewWorker() *agent.Agent {
	self.Test.Helper()
	configuration := self.Config.Current()
	configuration.Agent.Enabled = true
	configuration.Agent.Providers = []config.AgentProvider{{Name: "p", Kind: "openai", BaseURL: "http://127.0.0.1:1", APIKey: "k"}}
	configuration.Agent.Models.Default = "p:thinker"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		self.Test.Fatal(err)
	}
	worker := agent.New(&agent.Settings{Database: self.Database, Registry: registry, Configuration: self.Config.Current, Instance: "test", Tick: time.Hour})
	worker.SetOperationsFactory(func(context.Context, *models.User) (agent.Operations, error) { return nil, nil })
	return worker
}

func (self *Media) GiveAgent(userId string, isEnabled bool) *models.Agent {
	self.Test.Helper()
	var created *models.Agent
	dbtest.RunTransactionOn(self.Test, self.Database, func(transaction db.Transaction) {
		var err error
		if created, err = transaction.CreateAgent(&models.Agent{UserID: userId, Enabled: isEnabled}); err != nil {
			self.Test.Fatal(err)
		}
	})
	return created
}
