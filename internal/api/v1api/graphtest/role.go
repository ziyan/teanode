package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// TakeRolePermissions leaves a role granting only what is given, as an
// operator editing the role would.
func TakeRolePermissions(test *testing.T, database db.Database, roleName string, remaining ...models.Permission) {
	test.Helper()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		role, err := tx.GetRoleByName(roleName)
		if err != nil || role == nil {
			test.Fatalf("GetRoleByName: %v %v", role, err)
		}
		if _, err := tx.UpdateRole(role.ID, func(current *models.Role) error {
			current.Permissions = remaining
			return nil
		}); err != nil {
			test.Fatalf("UpdateRole: %s", err)
		}
	})
}
