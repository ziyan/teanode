package apigraph

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

// calendarShareWorld is a server with four people who can use circles and
// calendars: ada and ben in one circle, cora in none of ada's, and dave in a
// circle of his own.
type calendarShareWorld struct {
	*avatarWorld
	ada, ben, cora, dave *models.User
	home                 string
	adaCalendar          string
}

func newCalendarShareWorld(t *testing.T) *calendarShareWorld {
	t.Helper()
	world := &calendarShareWorld{avatarWorld: newAvatarWorld(t)}
	people := graphtest.NewSharing(t, world.database, world.call)
	world.ada, world.ben, world.cora, world.dave = people.Ada, people.Ben, people.Cora, people.Dave
	world.home, world.adaCalendar = people.Home, people.AdaCalendar
	return world
}

func (self *calendarShareWorld) call(t *testing.T, user *models.User, query string) map[string]any {
	t.Helper()
	data, failures := self.ask(t, user, query)
	if len(failures) > 0 {
		t.Fatalf("%s: %v\n%s", user.Username, failures, query)
	}
	return data
}

// refused returns what a refusal said, and fails when there was none.
func (self *calendarShareWorld) refused(t *testing.T, user *models.User, query string) string {
	t.Helper()
	data, failures := self.ask(t, user, query)
	if len(failures) == 0 {
		t.Fatalf("%s was not refused: %v\n%s", user.Username, data, query)
	}
	return strings.Join(failures, "; ")
}
