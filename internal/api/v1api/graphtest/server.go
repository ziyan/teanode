// Package graphtest supplies account and sharing fixtures for endpoint tests.
package graphtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/web"
)

type Server struct {
	Database               db.Database
	Config                 config.Store
	Files                  storage.Storage
	Authenticator          web.Authenticator
	Person, Other, Manager *models.User
}

func NewServer(t *testing.T) *Server {
	t.Helper()
	database, release := dbtest.AcquireDatabase(t)
	t.Cleanup(release)
	world := &Server{Database: database}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		create := func(username string, permissions ...models.Permission) *models.User {
			user, err := tx.CreateUser(&models.User{Username: username})
			if err != nil {
				t.Fatalf("CreateUser: %s", err)
			}
			if len(permissions) > 0 {
				role, err := tx.CreateRole(&models.Role{Name: username + " role", Permissions: permissions})
				if err != nil {
					t.Fatalf("CreateRole: %s", err)
				}
				if _, err := tx.CreateGroup(&models.Group{Name: username + " group", UserIDs: []string{user.ID}, RoleIDs: []string{role.ID}}); err != nil {
					t.Fatalf("CreateGroup: %s", err)
				}
			}
			return user
		}
		world.Person = create("fixture-avatar-person")
		world.Other = create("fixture-avatar-other")
		world.Manager = create("fixture-avatar-manager", models.PermissionUserManage)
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
	files, err := storage.Open(&storage.Settings{Directory: filepath.Join(directory, "spool")})
	if err != nil {
		t.Fatalf("storage.Open: %s", err)
	}
	t.Cleanup(func() { _ = files.Close() })
	world.Files = files
	world.Config = store
	world.Authenticator = authenticator
	return world

}

type Sharing struct {
	Ada, Ben, Cora, Dave *models.User
	Home, AdaCalendar    string
}

type Call func(*testing.T, *models.User, string) map[string]any

func MakeCircle(call Call, t *testing.T, owner *models.User, name string) string {
	t.Helper()
	data := call(t, owner, fmt.Sprintf(`mutation { CreateCircle(name: %q, circleKind: "family") { id } }`, name))
	return data["CreateCircle"].(map[string]any)["id"].(string)
}

func Join(call Call, t *testing.T, admin *models.User, circleId string, invited *models.User) {
	t.Helper()
	call(t, admin, fmt.Sprintf(`mutation { InviteToCircle(circleId: %q, username: %q, memberRole: "member") }`, circleId, invited.Username))
	data := call(t, invited, `query { ListCircleInvitations { id circleId } }`)
	for _, each := range data["ListCircleInvitations"].([]any) {
		invitation := each.(map[string]any)
		if invitation["circleId"] == circleId {
			call(t, invited, fmt.Sprintf(`mutation { AnswerCircleInvitation(invitationId: %q, isAccepted: true) { id } }`, invitation["id"]))
			return
		}
	}
	t.Fatalf("%s has no invitation", invited.Username)
}

func NewSharing(t *testing.T, database db.Database, call Call) *Sharing {
	t.Helper()
	world := &Sharing{}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		create := func(username string) *models.User {
			user, err := tx.CreateUser(&models.User{Username: username, Name: strings.ToUpper(username[:1]) + username[1:]})
			if err != nil {
				t.Fatalf("CreateUser: %s", err)
			}
			role, err := tx.CreateRole(&models.Role{Name: username + " role", Permissions: []models.Permission{
				models.PermissionCircleUse, models.PermissionCalendarUse}})
			if err != nil {
				t.Fatalf("CreateRole: %s", err)
			}
			if _, err := tx.CreateGroup(&models.Group{Name: username + " group", UserIDs: []string{user.ID}, RoleIDs: []string{role.ID}}); err != nil {
				t.Fatalf("CreateGroup: %s", err)
			}
			return user
		}
		world.Ada, world.Ben, world.Cora, world.Dave = create("share-ada"), create("share-ben"), create("share-cora"), create("share-dave")
	})
	world.Home = MakeCircle(call, t, world.Ada, "Home")
	Join(call, t, world.Ada, world.Home, world.Ben)
	MakeCircle(call, t, world.Dave, "Dave's")
	// ada's calendar, as the server makes it the first time she looks.
	data := call(t, world.Ada, `query { ListCalendars { id calendarKind shareLevel } }`)
	for _, each := range data["ListCalendars"].([]any) {
		listed := each.(map[string]any)
		if listed["calendarKind"] == "events" {
			world.AdaCalendar = listed["id"].(string)
		}
	}
	if world.AdaCalendar == "" {
		t.Fatal("ada has no calendar")
	}
	return world
}

const ReportHealthQuery = `mutation ($agentPhoneId: String, $healthErasedAt: DateTime, $samples: [HealthSampleInput!], $deletedHealthSampleIds: [String!], $daySummaries: [HealthDaySummaryInput!], $routes: [HealthRouteInput!], $characteristics: [HealthCharacteristicInput!]) {
  ReportHealth(agentPhoneId: $agentPhoneId, healthErasedAt: $healthErasedAt, samples: $samples, deletedHealthSampleIds: $deletedHealthSampleIds, daySummaries: $daySummaries, routes: $routes, characteristics: $characteristics) {
    newSampleCount deletedSampleCount updatedDayCount healthErasedAt unmatchedRouteHealthSampleIds deletedSamples { healthType startedAt endedAt }
  }
}`

func DaySummaryInput(healthType, summaryDay string, fields map[string]any) map[string]any {
	summary := map[string]any{"healthType": healthType, "summaryDay": summaryDay, "sampleCount": 1}
	for name, value := range fields {
		summary[name] = value
	}
	return summary
}

func GrantHealth(t *testing.T, database db.Database, users ...*models.User) {
	t.Helper()
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, user := range users {
			dbtest.GrantPermission(t, tx, user.ID, models.PermissionHealthUse)
		}
	})
}

// request sends a GraphQL request with the given credentials and headers.
func request(t *testing.T, handler http.Handler, user *models.User, credentialKind models.CredentialKind, headers map[string]string, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	body, err := json.Marshal(struct {
		Query         string         `json:"query"`
		Variables     map[string]any `json:"variables"`
		OperationName string         `json:"operationName"`
	}{Query: query, Variables: variables})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, api.PathGraphQL, strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(api.AuthenticatedUsernameHeader, user.Username)
	request.Header.Set(api.CredentialKindHeader, string(credentialKind))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var outcome struct {
		Data   map[string]any `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &outcome); err != nil {
		t.Fatalf("the answer is not JSON: %s\n%s", err, response.Body.String())
	}
	var messages []string
	for _, failure := range outcome.Errors {
		messages = append(messages, failure.Message)
	}
	return outcome.Data, messages
}

// Client sends test requests through the supplied endpoint.
type Client struct{ Handler http.Handler }

// CallWith sends a query with its variables as a person and returns what came
// back, or what was refused.
func (self Client) CallWith(t *testing.T, user *models.User, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	return self.CallWithCredential(t, user, models.CredentialSession, query, variables)
}

// CallWithCredential is CallWith for a request that signed in with the
// credential given.
func (self Client) CallWithCredential(t *testing.T, user *models.User, credentialKind models.CredentialKind, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	return self.CallWithHeaders(t, user, credentialKind, nil, query, variables)
}

// CallWithHeaders is CallWithCredential with more headers on the request.
func (self Client) CallWithHeaders(t *testing.T, user *models.User, credentialKind models.CredentialKind, headers map[string]string, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	return request(t, self.Handler, user, credentialKind, headers, query, variables)
}

func (self Client) Run(t *testing.T, user *models.User, query string, variables map[string]any) map[string]any {
	t.Helper()
	data, failures := self.CallWith(t, user, query, variables)
	if len(failures) > 0 {
		t.Fatalf("%s: %v\n%s", user.Username, failures, query)
	}
	return data
}

func (self Client) Refusal(t *testing.T, user *models.User, query string, variables map[string]any) string {
	t.Helper()
	data, failures := self.CallWith(t, user, query, variables)
	if len(failures) == 0 {
		t.Fatalf("%s was not refused: %v\n%s", user.Username, data, query)
	}
	return strings.Join(failures, "; ")
}

func UserGrantee(user *models.User) string { return fmt.Sprintf(`granteeUserId: %q`, user.ID) }
