package apigraph

import (
	"fmt"
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// endAfterLosingThePermission has ada lose every permission but circle:use
// after she shared, and checks that the Sharing page still lists the share
// (as the only one she made) and that the stop mutation built by stopQuery
// from its identifier ends it.
func (self *sharingWorld) endAfterLosingThePermission(test *testing.T, shareKind string, stopQuery func(shareId string) string) {
	test.Helper()
	graphtest.TakeRolePermissions(test, self.database, "Sharing role of "+self.ada.Username, models.PermissionCircleUse)
	made, _ := self.sharing(test, self.ada)
	if fmt.Sprint(graphtest.ShareKindsOf(made)) != fmt.Sprintf("[%s]", shareKind) {
		test.Fatalf("ada shares %v", graphtest.ShareKindsOf(made))
	}
	self.call(test, self.ada, stopQuery(made[0]["shareId"].(string)))
	if made, _ := self.sharing(test, self.ada); len(made) != 0 {
		test.Errorf("ada still shares %v", graphtest.ShareKindsOf(made))
	}
}

func TestAPersonWhoLostLocationUseEndsTheirLocationShare(test *testing.T) {
	test.Parallel()
	world := newSharingWorld(test)
	world.call(test, world.ada, fmt.Sprintf(`mutation { ShareLocation(granteeUserId: %q, shareLevel: "current") { id } }`, world.ben.ID))
	world.endAfterLosingThePermission(test, "location", func(shareId string) string {
		return fmt.Sprintf(`mutation { UnshareLocation(shareId: %q) }`, shareId)
	})
}

// Taking a share back is open to somebody without health:use, and sharing
// more is not.
func TestAPersonWhoLostHealthUseEndsTheirHealthShare(test *testing.T) {
	test.Parallel()
	world := newSharingWorld(test)
	world.call(test, world.ada, fmt.Sprintf(`mutation { SetHealthShare(granteeUserId: %q, healthCategories: ["activity", "sleep"]) { id } }`, world.ben.ID))
	graphtest.TakeRolePermissions(test, world.database, "Sharing role of "+world.ada.Username, models.PermissionCircleUse)
	world.refused(test, world.ada, fmt.Sprintf(`mutation { SetHealthShare(granteeUserId: %q, healthCategories: ["activity", "sleep", "heart"]) { id } }`, world.ben.ID))
	world.refused(test, world.ada, fmt.Sprintf(`mutation { SetHealthShare(granteeUserId: %q, healthCategories: ["activity"]) { id } }`, world.cora.ID))
	made, _ := world.sharing(test, world.ada)
	if fmt.Sprint(graphtest.ShareKindsOf(made)) != "[health]" {
		test.Fatalf("ada shares %v", graphtest.ShareKindsOf(made))
	}
	world.call(test, world.ada, fmt.Sprintf(`mutation { SetHealthShare(granteeUserId: %q, healthCategories: []) { id } }`, world.ben.ID))
	if made, _ := world.sharing(test, world.ada); len(made) != 0 {
		test.Errorf("ada still shares %v", graphtest.ShareKindsOf(made))
	}
}

func TestAPersonWhoLostPhotosUseEndsTheirAlbumShare(test *testing.T) {
	test.Parallel()
	world := newSharingWorld(test)
	world.call(test, world.ada, fmt.Sprintf(`mutation { SharePhotoAlbum(photoAlbumId: %q, granteeUserId: %q, shareLevel: "view") { id } }`,
		world.albumId, world.ben.ID))
	world.endAfterLosingThePermission(test, "photo_album", func(shareId string) string {
		return fmt.Sprintf(`mutation { RemovePhotoAlbumShare(photoAlbumShareId: %q) }`, shareId)
	})
}

func TestAPersonWhoLostAgentUseEndsTheirPageShare(test *testing.T) {
	test.Parallel()
	world := newSharingWorld(test)
	world.call(test, world.ada, fmt.Sprintf(`mutation { ShareAgentPage(path: "people/kim", granteeUserId: %q) { id } }`, world.ben.ID))
	world.endAfterLosingThePermission(test, "memory_page", func(shareId string) string {
		return fmt.Sprintf(`mutation { UnshareAgentPage(shareId: %q) }`, shareId)
	})
}

func TestAPersonWhoLostAgentUseEndsTheirSkillShare(test *testing.T) {
	test.Parallel()
	world := newSharingWorld(test)
	dbtest.RunTransactionOn(test, world.database, func(tx db.Transaction) {
		if _, err := tx.ShareSkill(world.ada.ID, &models.SkillShare{SkillName: "groceries", ToolNames: []string{"order"}, GranteeUserID: world.ben.ID}); err != nil {
			test.Fatalf("ShareSkill: %s", err)
		}
	})
	world.endAfterLosingThePermission(test, "skill", func(shareId string) string {
		return fmt.Sprintf(`mutation { UnshareSkill(shareId: %q) }`, shareId)
	})
}

// A share is still only its owner's to end, whatever the owner may use.
func TestEndingAShareStillNeedsToBeItsOwner(test *testing.T) {
	test.Parallel()
	world := newSharingWorld(test)
	world.call(test, world.ada, fmt.Sprintf(`mutation { ShareLocation(granteeUserId: %q, shareLevel: "current") { id } }`, world.ben.ID))
	world.call(test, world.ada, fmt.Sprintf(`mutation { ShareAgentPage(path: "people/kim", granteeUserId: %q) { id } }`, world.ben.ID))
	made, _ := world.sharing(test, world.ada)
	graphtest.TakeRolePermissions(test, world.database, "Sharing role of "+world.cora.Username, models.PermissionCircleUse)
	for _, row := range made {
		stop := map[string]string{
			"location":    `mutation { UnshareLocation(shareId: %q) }`,
			"memory_page": `mutation { UnshareAgentPage(shareId: %q) }`,
		}[row["shareKind"].(string)]
		world.refused(test, world.cora, fmt.Sprintf(stop, row["shareId"]))
	}
	if made, _ := world.sharing(test, world.ada); len(made) != 2 {
		test.Errorf("ada shares %v", graphtest.ShareKindsOf(made))
	}
}

func TestAFinanceOwnerWhoLostAgentUseEndsTheShare(t *testing.T) {
	t.Parallel()
	world := newFinanceShareWorld(t)
	share := world.shareAsTap(t, world.checkingId, world.ben.ID, nil, "spending")
	graphtest.TakeRolePermissions(t, world.database, world.ada.Username+" agent role", models.PermissionCircleUse)
	if _, failures := world.callWithCredential(t, world.ben, models.CredentialSession, unshareFinanceQuery, map[string]any{"shareId": share["id"]}); len(failures) == 0 {
		t.Error("a reader ended the owner's share")
	}
	if data := world.run(t, world.ada, unshareFinanceQuery, map[string]any{"shareId": share["id"]}); data["UnshareFinanceAccount"] != true {
		t.Fatalf("the owner ends the share: %v", data)
	}
}
