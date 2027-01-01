package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

// sharingWorld is a healthWorld in which ada, ben and cora also keep an
// agent that is on, and may use location, photos and the agent; ada and ben
// may use Health too. Ada and ben share the circle home; cora is in none of
// theirs, and may not use Health.
// Ada has a page of memory, an album and a skill to share.
type sharingWorld struct {
	*healthWorld
	albumId string
}

func newSharingWorld(test *testing.T) *sharingWorld {
	test.Helper()
	world := &sharingWorld{healthWorld: &healthWorld{calendarShareWorld: newCalendarShareWorld(test)}}
	graphtest.GrantPasswords(test, world.database, world.ada, world.ben, world.cora)
	world.albumId = graphtest.SeedSharing(test, world.database, world.ada, world.ben, world.cora)
	return world
}

func (self *sharingWorld) notesOf(test *testing.T, user *models.User, noteKind models.AgentNoteKind) []string {
	test.Helper()
	return graphtest.NotesOf(test, self.database, user, noteKind)
}

func (self *sharingWorld) sharing(test *testing.T, user *models.User) (made, received []map[string]any) {
	test.Helper()
	return self.client().ListSharing(test, user)
}

// personCardWorld is the health world (ada and ben in one circle, cora in none
// of ada's, dave in a circle of his own), where ada, ben and dave may also use
// everything a card reads: Location, Contacts, Mail, Photos and the agent.
type personCardWorld struct {
	*healthWorld

	// addressBooks are the address books made so far, by owner.
	addressBooks map[string]string
}

func newPersonCardWorld(test *testing.T) *personCardWorld {
	test.Helper()
	world := &personCardWorld{healthWorld: newHealthWorld(test), addressBooks: map[string]string{}}
	graphtest.GrantPersonCard(test, world.database, world.ada, world.ben, world.dave)
	return world
}
