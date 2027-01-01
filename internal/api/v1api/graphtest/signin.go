package graphtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apioauth"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/web"
)

// SignInWorld is a server with one person, its OAuth endpoints and its graph,
// for following a program from registering to holding a token.
type SignInWorld struct {
	Graph         http.Handler
	Settings      *api.Settings
	Authenticator web.Authenticator
	Database      db.Database
	router        *mux.Router
	Person        *models.User

	// host is what the dashboard was reached as: loopback unless a test
	// says otherwise, since a connect code is made only over https or on
	// the server's own machine.
	Host string
}

func NewSignInWorld(t *testing.T, build func(db.Database, config.Store, web.Authenticator, *api.Settings) (http.Handler, error)) *SignInWorld {
	t.Helper()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	world := &SignInWorld{Host: "127.0.0.1:10081", Database: database}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		user, err := tx.CreateUser(&models.User{Username: "fixture-pairing-person"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		world.Person = user
	})
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "teanode1.key"), []byte("not a real key"), 0o600); err != nil {
		t.Fatalf("WriteFile: %s", err)
	}
	configuration := config.Example()
	configuration.Server.DataDirectory = directory
	store := config.NewMemoryStore(configuration)
	t.Cleanup(func() { _ = store.Close() })
	if err := config.EnsureSecrets(store); err != nil {
		t.Fatalf("EnsureSecrets: %s", err)
	}
	authenticator, err := web.NewAuthenticator(store, database)
	if err != nil {
		t.Fatalf("NewAuthenticator: %s", err)
	}
	worker := agent.New(&agent.Settings{Database: database, Configuration: store.Current, Instance: "test", Tick: time.Hour})
	world.Settings = &api.Settings{Agent: worker}
	component, err := build(database, store, authenticator, world.Settings)
	if err != nil {
		t.Fatalf("New: %s", err)
	}
	discovery, err := apioauth.New(store, database, authenticator)
	if err != nil {
		t.Fatalf("apioauth.New: %s", err)
	}
	world.router = mux.NewRouter()
	if err := discovery.AddRoutes(world.router); err != nil {
		t.Fatalf("AddRoutes: %s", err)
	}
	world.Graph, world.Authenticator = component, authenticator
	return world
}

// Post sends a form to an OAuth endpoint and reads the JSON answer.
func (self *SignInWorld) Post(t *testing.T, path string, form url.Values) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.RemoteAddr = "192.0.2.10:4000"
	response := httptest.NewRecorder()
	self.router.ServeHTTP(response, request)
	answer := map[string]any{}
	_ = json.Unmarshal(response.Body.Bytes(), &answer)
	return response.Code, answer
}

// Register registers a program with these return addresses.
func (self *SignInWorld) Register(t *testing.T, redirects ...string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "a test app", "redirect_uris": redirects})
	request := httptest.NewRequest(http.MethodPost, api.PathOAuthRegister, strings.NewReader(string(body)))
	request.RemoteAddr = "192.0.2.10:4000"
	response := httptest.NewRecorder()
	self.router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("registering %v: %d %s", redirects, response.Code, response.Body.String())
	}
	var registered struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal(response.Body.Bytes(), &registered)
	return registered.ClientID
}

// Ask sends GraphQL as the signed-in person and returns the data and the
// error messages.
func (self *SignInWorld) Ask(t *testing.T, query string) (map[string]any, []string) {
	t.Helper()
	return self.AskWith(t, models.CredentialSession, query)
}

// AskWith is Ask with the credential the request signed in with.
func (self *SignInWorld) AskWith(t *testing.T, credentialKind models.CredentialKind, query string) (map[string]any, []string) {
	t.Helper()
	body, _ := json.Marshal(GraphRequest{Query: query})
	request := httptest.NewRequest(http.MethodPost, api.PathGraphQL, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(api.AuthenticatedUsernameHeader, self.Person.Username)
	request.Header.Set(api.CredentialKindHeader, string(credentialKind))
	request.Host = self.Host
	response := httptest.NewRecorder()
	self.Graph.ServeHTTP(response, request)
	var outcome struct {
		Data   map[string]any `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(response.Body.Bytes(), &outcome)
	var messages []string
	for _, failure := range outcome.Errors {
		messages = append(messages, failure.Message)
	}
	return outcome.Data, messages
}

// WorksOnTheAPI says whether a token is taken at the GraphQL endpoint.
func (self *SignInWorld) WorksOnTheAPI(token string) bool {
	request := httptest.NewRequest(http.MethodPost, api.PathGraphQL, nil)
	request.Header.Set("Authorization", "Bearer "+token)
	username, ok := self.Authenticator.Authenticate(request)
	return ok && username == self.Person.Username
}

// CredentialOf is what a request carrying the token signs in with.
func (self *SignInWorld) CredentialOf(token string) models.CredentialKind {
	request := httptest.NewRequest(http.MethodPost, api.PathGraphQL, nil)
	request.Header.Set("Authorization", "Bearer "+token)
	identity, _ := self.Authenticator.AuthenticateIdentity(request)
	return identity.CredentialKind
}

// ConnectCode makes a connect code as the person and returns the secret the
// link carries.
func (self *SignInWorld) ConnectCode(t *testing.T) string {
	t.Helper()
	return self.ConnectCodeWith(t, models.CredentialSession)
}

// ConnectCodeWith is ConnectCode made with another credential.
func (self *SignInWorld) ConnectCodeWith(t *testing.T, credentialKind models.CredentialKind) string {
	t.Helper()
	data, errors := self.AskWith(t, credentialKind, `mutation { CreateOAuthConnectCode { connectLink qrCodeSvg expiresAt } }`)
	if len(errors) > 0 {
		t.Fatalf("CreateOAuthConnectCode: %v", errors)
	}
	made, _ := data["CreateOAuthConnectCode"].(map[string]any)
	link, _ := made["connectLink"].(string)
	if !strings.HasPrefix(link, api.AppConnectLink+"#") || !strings.HasPrefix(made["qrCodeSvg"].(string), "<svg") {
		t.Fatalf("the code came back as %v", made)
	}
	// The secret and the server travel after the "#", which no browser sends.
	fragment, err := url.ParseQuery(strings.TrimPrefix(link, api.AppConnectLink+"#"))
	if err != nil || fragment.Get("server") == "" || len(fragment.Get("code")) < 32 {
		t.Fatalf("the link carries %v (%v)", fragment, err)
	}
	return fragment.Get("code")
}

type GraphRequest struct {
	Query         string                 `json:"query"`
	Variables     map[string]interface{} `json:"variables"`
	OperationName string                 `json:"operationName"`
}
