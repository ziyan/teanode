package graphtest

import (
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func SeedSharing(test *testing.T, database db.Database, ada, ben, cora *models.User) string {
	test.Helper()
	var albumId string
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		for _, user := range []*models.User{ada, ben, cora} {
			permissions := []models.Permission{models.PermissionLocationUse, models.PermissionPhotosUse, models.PermissionAgentUse}
			if user != cora {
				permissions = append(permissions, models.PermissionHealthUse)
			}
			role, err := tx.CreateRole(&models.Role{Name: "Sharing role of " + user.Username, Permissions: permissions})
			if err != nil {
				test.Fatalf("CreateRole: %s", err)
			}
			if _, err := tx.CreateGroup(&models.Group{Name: "Sharing group of " + user.Username, UserIDs: []string{user.ID}, RoleIDs: []string{role.ID}}); err != nil {
				test.Fatalf("CreateGroup: %s", err)
			}
			// Everybody who can use circles has an agent row already, off until
			// they turn it on.
			person, err := tx.EnsureAgent(user.ID)
			if err != nil {
				test.Fatalf("EnsureAgent: %s", err)
			}
			if _, err := tx.UpdateAgent(person.ID, func(agent *models.Agent) error {
				agent.Enabled = true
				return nil
			}); err != nil {
				test.Fatalf("UpdateAgent: %s", err)
			}
		}
		adaAgent, err := tx.GetAgentByUser(ada.ID)
		if err != nil || adaAgent == nil {
			test.Fatalf("GetAgentByUser: %v %v", adaAgent, err)
		}
		if err := tx.EnsureAgentRoots(adaAgent.ID); err != nil {
			test.Fatalf("EnsureAgentRoots: %s", err)
		}
		if _, err := tx.PutAgentNode(&models.AgentNode{AgentID: adaAgent.ID, Path: "people/kim", Kind: models.NodeTopic, Name: "Kim", Summary: "Likes boats."}); err != nil {
			test.Fatalf("PutAgentNode: %s", err)
		}
		album, err := tx.CreatePhotoAlbum(ada.ID, "Boat trip", nil)
		if err != nil {
			test.Fatalf("CreatePhotoAlbum: %s", err)
		}
		albumId = album.ID
	})
	return albumId
}

// NotesOf are the notes in the main conversation of a person's agent, as
// kind and detail.
func NotesOf(test *testing.T, database db.Database, user *models.User, noteKind models.AgentNoteKind) []string {
	test.Helper()
	var details []string
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		person, err := tx.GetAgentByUser(user.ID)
		if err != nil || person == nil {
			test.Fatalf("GetAgentByUser: %v %v", person, err)
		}
		main, err := tx.MainAgentConversation(person.ID, "drawer")
		if err != nil {
			test.Fatal(err)
		}
		messages, err := tx.ListAgentMessages(main.ID, nil)
		if err != nil {
			test.Fatal(err)
		}
		for _, message := range messages {
			if message.Role == models.AgentMessageNote && message.Name == string(noteKind) {
				details = append(details, models.NoteText(noteKind, message.Content))
			}
		}
	})
	return details
}

const ListSharingQuery = `query { ListSharing {
  sharesMade { shareKind shareId subjectId subjectName shareLevel shareScopes passwordItemCount granteeUserId granteeUsername granteeCircleId granteeCircleName }
  sharesReceived { shareKind shareId subjectId subjectName shareLevel shareScopes passwordItemCount ownerUserId ownerUsername ownerName granteeCircleId granteeCircleName isDirect canDecline }
} }`

// ListSharing is the lists ListSharing answers a person, as rows keyed by kind.
func (self Client) ListSharing(test *testing.T, user *models.User) (made, received []map[string]any) {
	test.Helper()
	view := self.Run(test, user, ListSharingQuery, nil)["ListSharing"].(map[string]any)
	for _, each := range view["sharesMade"].([]any) {
		made = append(made, each.(map[string]any))
	}
	for _, each := range view["sharesReceived"].([]any) {
		received = append(received, each.(map[string]any))
	}
	return made, received
}

func ShareKindsOf(rows []map[string]any) []string {
	kinds := []string{}
	for _, row := range rows {
		kinds = append(kinds, row["shareKind"].(string))
	}
	return kinds
}

func GrantPersonCard(test *testing.T, database db.Database, ada, ben, dave *models.User) {
	test.Helper()
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		role, err := transaction.CreateRole(&models.Role{Name: "card role", Permissions: []models.Permission{
			models.PermissionLocationUse, models.PermissionContactsUse, models.PermissionMailRead,
			models.PermissionPhotosUse, models.PermissionAgentUse,
		}})
		if err != nil {
			test.Fatal(err)
		}
		for _, user := range []*models.User{ada, ben, dave} {
			if _, err := transaction.CreateGroup(&models.Group{Name: user.Username + " card group", UserIDs: []string{user.ID}, RoleIDs: []string{role.ID}}); err != nil {
				test.Fatal(err)
			}
		}
	})
}

func PersonCardSection(card map[string]any, name string) map[string]any {
	section, _ := card[name].(map[string]any)
	return section
}
