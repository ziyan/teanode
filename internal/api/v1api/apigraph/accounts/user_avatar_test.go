package accounts

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func TestCanSeeAvatarIsTheOnePlaceThatDecides(t *testing.T) {
	t.Parallel()
	world := graphtest.NewServer(t)

	principalOf := func(user *models.User, permissions ...models.Grant) *api.Principal {
		return &api.Principal{User: user, Permissions: models.NewEffectivePermissions(permissions)}
	}
	own := principalOf(world.Person)
	manager := principalOf(world.Manager, models.Grant{Permission: models.PermissionUserManage})
	if err := world.Database.Transaction(func(tx db.Transaction) error {
		for _, test := range []struct {
			name      string
			principal *api.Principal
			userId    string
			want      bool
		}{
			{"a person sees their own", own, world.Person.ID, true},
			{"a person does not see a stranger's", own, world.Other.ID, false},
			{"nobody has an empty id", own, "", false},
			{"an account manager sees every picture", manager, world.Person.ID, true},
			{"nobody signed in sees nothing", nil, world.Person.ID, false},
			{"the console is not in any circle", &api.Principal{Permissions: models.NewEffectivePermissions(nil)}, world.Person.ID, false},
		} {
			got, err := canSeeAvatar(tx, test.principal, test.userId)
			if err != nil || got != test.want {
				t.Errorf("%s: %v, %v; want %v", test.name, got, err, test.want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A chat shows each member's name to the others, so the picture goes with it:
// for as long as they are both in it, whatever circles they share.
func TestPeopleInAChatTogetherSeeEachOthersPicture(t *testing.T) {
	t.Parallel()
	world := graphtest.NewServer(t)
	own := &api.Principal{User: world.Other, Permissions: models.NewEffectivePermissions(nil)}
	canSee := func() bool {
		t.Helper()
		var got bool
		if err := world.Database.Transaction(func(tx db.Transaction) (err error) {
			got, err = canSeeAvatar(tx, own, world.Person.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if canSee() {
		t.Fatal("strangers see each other's pictures")
	}
	var chatId string
	if err := world.Database.Transaction(func(tx db.Transaction) error {
		chat, err := tx.CreateGroupChat(world.Person.ID, "Trip", []string{world.Other.ID})
		if err != nil {
			return err
		}
		chatId = chat.ID
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !canSee() {
		t.Error("two people in a chat together do not see each other's pictures")
	}
	if err := world.Database.Transaction(func(tx db.Transaction) error {
		_, err := tx.RemoveChatMember(chatId, world.Person.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if canSee() {
		t.Error("a person who left the chat is still seen")
	}
}
