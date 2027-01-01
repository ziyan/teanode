package chat_test

import (
	"strings"
	"testing"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	chatapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/chat"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/web"
)

type circleWorld struct {
	database                                db.Database
	files                                   storage.Storage
	component                               web.Component
	resolver                                *chatapi.ChatResolver
	settings                                *api.Settings
	router                                  *mux.Router
	client                                  graphtest.Client
	alice, bob, carol, dave, erin, operator *models.User
}

func newCircleWorld(t *testing.T) *circleWorld {
	t.Helper()
	server := graphtest.NewServer(t)
	settings := &api.Settings{}
	component, err := apigraph.New(server.Database, server.Config, server.Files, nil, nil, nil, nil, server.Authenticator, nil, settings)
	if err != nil {
		t.Fatal(err)
	}
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		t.Fatal(err)
	}
	people := graphtest.NewCirclePeople(t, server.Database)
	return &circleWorld{
		database: server.Database, files: server.Files, component: component,
		settings: settings, router: router, client: graphtest.Client{Handler: router},
		resolver: component.(interface{ TestChatResolver() *chatapi.ChatResolver }).TestChatResolver(),
		alice:    people.Alice, bob: people.Bob, carol: people.Carol, dave: people.Dave, erin: people.Erin, operator: people.Operator,
	}
}

func (self *circleWorld) ask(t *testing.T, user *models.User, query string) (map[string]any, []string) {
	t.Helper()
	return self.client.CallWith(t, user, query, nil)
}

// call sends GraphQL as an account and fails the test when it is refused.
func (self *circleWorld) call(t *testing.T, user *models.User, query string) map[string]any {
	t.Helper()
	data, errors := self.ask(t, user, query)
	if len(errors) > 0 {
		t.Fatalf("%s: %v\n%s", user.Username, errors, query)
	}
	return data
}

// refused sends GraphQL as an account and returns what the refusal said,
// failing the test when it was not refused.
func (self *circleWorld) refused(t *testing.T, user *models.User, query string) string {
	t.Helper()
	data, errors := self.ask(t, user, query)
	if len(errors) == 0 {
		t.Fatalf("%s was not refused: %v\n%s", user.Username, data, query)
	}
	return strings.Join(errors, "; ")
}

func (self *circleWorld) makeCircle(t *testing.T, owner *models.User, name, circleKind string) string {
	t.Helper()
	return graphtest.MakeCircleOfKind(self.call, t, owner, name, circleKind)
}

func (self *circleWorld) invite(t *testing.T, admin *models.User, circleId string, invited *models.User, memberRole string) {
	t.Helper()
	graphtest.InviteToCircle(self.call, t, admin, circleId, invited, memberRole)
}

func (self *circleWorld) join(t *testing.T, admin *models.User, circleId string, invited *models.User, memberRole string) {
	t.Helper()
	graphtest.JoinCircle(self.call, t, admin, circleId, invited, memberRole)
}
