package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// GrantPermissions gives a person permissions the way a deployment
// does: a role in a group they are in.
func GrantPermissions(test *testing.T, tx db.Transaction, person *models.User, permissions ...models.Permission) {
	test.Helper()
	role, err := tx.CreateRole(&models.Role{Name: "Role " + person.Username, Permissions: permissions})
	if err != nil {
		test.Fatalf("CreateRole: %s", err)
	}
	if _, err := tx.CreateGroup(&models.Group{
		Name: "Group " + person.Username, UserIDs: []string{person.ID}, RoleIDs: []string{role.ID},
	}); err != nil {
		test.Fatalf("CreateGroup: %s", err)
	}
}

// GrantAgentUse gives a person the permission the file endpoints ask for,
// the way a deployment does: a role in a group they are in.
func GrantAgentUse(test *testing.T, tx db.Transaction, person *models.User) {
	test.Helper()
	role, err := tx.CreateRole(&models.Role{
		Name: "Agent " + person.Username, Permissions: []models.Permission{models.PermissionAgentUse},
	})
	if err != nil {
		test.Fatalf("CreateRole: %s", err)
	}
	if _, err := tx.CreateGroup(&models.Group{
		Name: "Group " + person.Username, UserIDs: []string{person.ID}, RoleIDs: []string{role.ID},
	}); err != nil {
		test.Fatalf("CreateGroup: %s", err)
	}
}
