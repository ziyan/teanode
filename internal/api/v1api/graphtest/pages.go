package graphtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// PageShareWorld is a server with four people who can use circles and their
// agents' memory: ada and ben in one circle, cora in none of it, and eve, who
// can use memory but not circles. Ada keeps people/a, a page under it, a page
// whose name only starts like it, and a private one.
type PageShareWorld struct {
	Ask                 func(*testing.T, *models.User, string) (map[string]any, []string)
	Ada, Ben, Cora, Eve *models.User
	Home                string
}

func NewPageShareWorld(t *testing.T, database db.Database, ask func(*testing.T, *models.User, string) (map[string]any, []string)) *PageShareWorld {
	t.Helper()
	world := &PageShareWorld{Ask: ask}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		create := func(username string, permissions ...models.Permission) *models.User {
			user, err := tx.CreateUser(&models.User{Username: username, Name: strings.ToUpper(username[:1]) + username[1:]})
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
			if _, err := tx.EnsureAgent(user.ID); err != nil {
				t.Fatalf("EnsureAgent: %s", err)
			}
			return user
		}
		both := []models.Permission{models.PermissionCircleUse, models.PermissionAgentUse}
		world.Ada, world.Ben, world.Cora = create("page-ada", both...), create("page-ben", both...), create("page-cora", both...)
		world.Eve = create("page-eve", models.PermissionAgentUse)

		adaAgent, err := tx.GetAgentByUser(world.Ada.ID)
		if err != nil || adaAgent == nil {
			t.Fatalf("GetAgentByUser: %v %v", adaAgent, err)
		}
		if err := tx.EnsureAgentRoots(adaAgent.ID); err != nil {
			t.Fatalf("EnsureAgentRoots: %s", err)
		}
		for path, summary := range map[string]string{
			"people/a": "Lives by the sea.", "people/a/doctor": "Sees the doctor in spring.",
			"people/ab": "Not the same person.", "projects/private": "Nobody else's business.",
		} {
			node, err := tx.PutAgentNode(&models.AgentNode{AgentID: adaAgent.ID, Path: path, Kind: models.NodeTopic, Name: path, Summary: summary})
			if err != nil {
				t.Fatalf("PutAgentNode: %s", err)
			}
			if _, err := tx.AddAgentFact(&models.AgentFact{
				AgentID: adaAgent.ID, NodeID: node.ID, Kind: models.FactPlain, Text: "A fact of " + path + ".", Confidence: 1,
				Evidence: []models.Evidence{{Kind: models.EvidenceMail, ID: "a-private-message", Quote: "words from a private mail"}},
			}); err != nil {
				t.Fatalf("AddAgentFact: %s", err)
			}
		}
	})
	data := world.Call(t, world.Ada, `mutation { CreateCircle(name: "Home", circleKind: "family") { id } }`)
	world.Home = data["CreateCircle"].(map[string]any)["id"].(string)
	world.Call(t, world.Ada, fmt.Sprintf(`mutation { InviteToCircle(circleId: %q, username: %q, memberRole: "member") }`, world.Home, world.Ben.Username))
	invitations := world.Call(t, world.Ben, `query { ListCircleInvitations { id circleId } }`)
	for _, each := range invitations["ListCircleInvitations"].([]any) {
		world.Call(t, world.Ben, fmt.Sprintf(`mutation { AnswerCircleInvitation(invitationId: %q, isAccepted: true) { id } }`, each.(map[string]any)["id"]))
	}
	return world
}

func (self *PageShareWorld) Call(t *testing.T, user *models.User, query string) map[string]any {
	t.Helper()
	data, failures := self.Ask(t, user, query)
	if len(failures) > 0 {
		t.Fatalf("%s: %v\n%s", user.Username, failures, query)
	}
	return data
}

// Refused returns what a refusal said, and fails when there was none.
func (self *PageShareWorld) Refused(t *testing.T, user *models.User, query string) string {
	t.Helper()
	data, failures := self.Ask(t, user, query)
	if len(failures) == 0 {
		t.Fatalf("%s was not refused: %v\n%s", user.Username, data, query)
	}
	return strings.Join(failures, "; ")
}
