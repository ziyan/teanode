package apigraph

import (
	"net/http"
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

// healthWorld is a server with four people: ada and ben in one circle, dave in
// a circle of his own, and cora, who is in none of theirs and may not use
// Health. Ada, ben and dave may.
type healthWorld struct {
	*calendarShareWorld
}

func newHealthWorld(t *testing.T) *healthWorld {
	t.Helper()
	world := &healthWorld{calendarShareWorld: newCalendarShareWorld(t)}
	graphtest.GrantHealth(t, world.database, world.ada, world.ben, world.dave)
	return world
}

// callWith sends a query with its variables as a person and returns what came
// back, or what was refused.
func (self *healthWorld) callWith(t *testing.T, user *models.User, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	return self.client().CallWith(t, user, query, variables)
}

// callWithCredential is callWith for a request that signed in with the
// credential given.
func (self *healthWorld) callWithCredential(t *testing.T, user *models.User, credentialKind models.CredentialKind, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	return self.client().CallWithCredential(t, user, credentialKind, query, variables)
}

// callWithHeaders is callWithCredential with more headers on the request.
func (self *healthWorld) callWithHeaders(t *testing.T, user *models.User, credentialKind models.CredentialKind, headers map[string]string, query string, variables map[string]any) (map[string]any, []string) {
	t.Helper()
	return self.client().CallWithHeaders(t, user, credentialKind, headers, query, variables)
}

func (self *healthWorld) run(t *testing.T, user *models.User, query string, variables map[string]any) map[string]any {
	t.Helper()
	return self.client().Run(t, user, query, variables)
}

func (self *healthWorld) refusal(t *testing.T, user *models.User, query string, variables map[string]any) string {
	t.Helper()
	return self.client().Refusal(t, user, query, variables)
}

func (self *healthWorld) client() graphtest.Client {
	return graphtest.Client{Handler: http.HandlerFunc(self.graph.graphView)}
}
