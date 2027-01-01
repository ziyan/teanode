package graphtest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

type CirclePeople struct {
	Alice, Bob, Carol, Dave, Erin, Operator *models.User
	CarolAgent                              *models.Agent
}

func NewCirclePeople(t *testing.T, database db.Database) *CirclePeople {
	t.Helper()
	world := &CirclePeople{}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		create := func(username string, permissions ...models.Permission) *models.User {
			user, err := tx.CreateUser(&models.User{Username: username, Name: strings.ToUpper(username[:1]) + username[1:]})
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
		world.Alice = create("circle-alice", models.PermissionCircleUse)
		world.Bob = create("circle-bob", models.PermissionCircleUse)
		world.Carol = create("circle-carol", models.PermissionCircleUse)
		world.Dave = create("circle-dave")
		world.Erin = create("circle-erin", models.PermissionCircleUse)
		world.Operator = create("circle-operator", models.PermissionCircleUse, models.PermissionUserManage)
		var err error
		if world.CarolAgent, err = tx.CreateAgent(&models.Agent{UserID: world.Carol.ID, Enabled: true}); err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
	})
	return world
}

func MakeCircleOfKind(call Call, t *testing.T, owner *models.User, name, circleKind string) string {
	t.Helper()
	data := call(t, owner, fmt.Sprintf(`mutation { CreateCircle(name: %q, circleKind: %q) { id } }`, name, circleKind))
	return data["CreateCircle"].(map[string]any)["id"].(string)
}

func InviteToCircle(call Call, t *testing.T, admin *models.User, circleId string, invited *models.User, memberRole string) {
	t.Helper()
	data := call(t, admin, fmt.Sprintf(`mutation { InviteToCircle(circleId: %q, username: %q, memberRole: %q) }`, circleId, invited.Username, memberRole))
	if data["InviteToCircle"] != true {
		t.Fatalf("InviteToCircle answered %v", data["InviteToCircle"])
	}
}

// JoinCircle invites a person and has them accept.
func JoinCircle(call Call, t *testing.T, admin *models.User, circleId string, invited *models.User, memberRole string) {
	t.Helper()
	InviteToCircle(call, t, admin, circleId, invited, memberRole)
	data := call(t, invited, `query { ListCircleInvitations { id circleId } }`)
	for _, each := range data["ListCircleInvitations"].([]any) {
		invitation := each.(map[string]any)
		if invitation["circleId"] == circleId {
			call(t, invited, fmt.Sprintf(`mutation { AnswerCircleInvitation(invitationId: %q, isAccepted: true) { id } }`, invitation["id"]))
			return
		}
	}
	t.Fatalf("%s has no invitation to %s", invited.Username, circleId)
}
