package apigraph

import (
	"fmt"
	"image/color"
	"net/http"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

// circleWorld is a server with four people who can use circles, one who
// cannot, and an operator who manages accounts.
type circleWorld struct {
	*avatarWorld

	// alice makes circles; bob, carol and erin join them; dave holds no
	// circle:use; operator holds user:manage as well as circle:use.
	alice, bob, carol, dave, erin, operator *models.User

	// carolAgent is carol's agent, which is on.
	carolAgent *models.Agent
}

func newCircleWorld(t *testing.T) *circleWorld {
	t.Helper()
	world := &circleWorld{avatarWorld: newAvatarWorld(t)}
	people := graphtest.NewCirclePeople(t, world.database)
	world.alice = people.Alice
	world.bob = people.Bob
	world.carol = people.Carol
	world.dave = people.Dave
	world.erin = people.Erin
	world.operator = people.Operator
	world.carolAgent = people.CarolAgent

	return world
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

func (self *circleWorld) join(t *testing.T, admin *models.User, circleId string, invited *models.User, memberRole string) {
	t.Helper()
	graphtest.JoinCircle(self.call, t, admin, circleId, invited, memberRole)
}

func TestACircleMateSeesAPictureAndAStrangerDoesNot(t *testing.T) {
	t.Parallel()
	world := newCircleWorld(t)
	if _, errors := world.ask(t, world.alice, setAvatar("", picture(t, color.RGBA{R: 40, G: 90, A: 255}))); len(errors) > 0 {
		t.Fatalf("SetUserAvatar: %v", errors)
	}
	address := "/api/v1/avatar/user/" + world.alice.ID

	if got := world.fetch(world.bob, address).Code; got != http.StatusNotFound {
		t.Fatalf("a stranger fetching the picture got %d", got)
	}
	circleId := world.makeCircle(t, world.alice, "Home", "family")
	world.join(t, world.alice, circleId, world.bob, "member")
	if got := world.fetch(world.bob, address).Code; got != http.StatusOK {
		t.Errorf("a circle-mate fetching the picture got %d", got)
	}
	if got := world.fetch(world.carol, address).Code; got != http.StatusNotFound {
		t.Errorf("somebody in no circle with her fetching the picture got %d", got)
	}
	// The circle's member list carries the address, so the screens can draw it.
	data := world.call(t, world.bob, fmt.Sprintf(`query { ReadCircle(circleId: %q) { members { username avatarUrl } } }`, circleId))
	for _, each := range data["ReadCircle"].(map[string]any)["members"].([]any) {
		member := each.(map[string]any)
		if member["username"] == world.alice.Username && !strings.HasPrefix(fmt.Sprint(member["avatarUrl"]), address) {
			t.Errorf("alice's address in the member list is %v", member["avatarUrl"])
		}
	}

	// Leaving ends it.
	world.call(t, world.bob, fmt.Sprintf(`mutation { LeaveCircle(circleId: %q) }`, circleId))
	if got := world.fetch(world.bob, address).Code; got != http.StatusNotFound {
		t.Errorf("after leaving, the picture answered %d", got)
	}
}
