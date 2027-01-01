package contacts_test

import (
	"fmt"
	"testing"

	"github.com/gorilla/mux"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	contactapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/contacts"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/web"
)

type peopleWorld struct {
	component                     web.Component
	graph                         *contactapi.ContactsResolver
	database                      db.Database
	client                        graphtest.Client
	ada, ben, cora, dave, manager *models.User
	home, adaCalendar             string
}

func newPeopleWorld(test *testing.T) *peopleWorld {
	test.Helper()
	server := graphtest.NewServer(test)
	component, err := apigraph.New(server.Database, server.Config, server.Files, nil, nil, nil, nil, server.Authenticator, nil, &api.Settings{})
	if err != nil {
		test.Fatal(err)
	}
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		test.Fatal(err)
	}
	world := &peopleWorld{component: component, graph: component.(interface {
		TestContactsResolver() *contactapi.ContactsResolver
	}).TestContactsResolver(), database: server.Database, client: graphtest.Client{Handler: router}, manager: server.Manager}
	people := graphtest.NewSharing(test, world.database, world.call)
	world.ada, world.ben, world.cora, world.dave = people.Ada, people.Ben, people.Cora, people.Dave
	world.home, world.adaCalendar = people.Home, people.AdaCalendar
	return world
}

func (self *peopleWorld) call(test *testing.T, user *models.User, query string) map[string]any {
	test.Helper()
	return self.client.Run(test, user, query, nil)
}

func (self *peopleWorld) refused(test *testing.T, user *models.User, query string) string {
	test.Helper()
	return self.client.Refusal(test, user, query, nil)
}

func (self *peopleWorld) ask(test *testing.T, user *models.User, query string) (map[string]any, []string) {
	test.Helper()
	return self.client.CallWith(test, user, query, nil)
}

func (self *peopleWorld) join(test *testing.T, admin *models.User, circleId string, invited *models.User) {
	test.Helper()
	graphtest.Join(self.call, test, admin, circleId, invited)
}

func (self *peopleWorld) share(t *testing.T, owner *models.User, calendarId string, grantee string, shareLevel string) map[string]any {
	t.Helper()
	data := self.call(t, owner, fmt.Sprintf(`mutation { ShareCalendar(calendarId: %q, %s, shareLevel: %q) { id shareLevel granteeUsername granteeCircleName } }`,
		calendarId, grantee, shareLevel))
	return data["ShareCalendar"].(map[string]any)
}
