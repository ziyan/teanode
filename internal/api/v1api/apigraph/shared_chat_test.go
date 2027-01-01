package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

type chatWorld struct {
	*circleWorld
	*graphtest.Chat
	frank, grace *models.User
}

func newChatWorld(t *testing.T) *chatWorld {
	t.Helper()
	circles := newCircleWorld(t)
	shared := graphtest.NewChat(t, circles.database, circles.graph.settings, true)
	shared.Operations = func(owner *models.User, permissions *models.EffectivePermissions) (agent.Operations, error) {
		return NewAgentOperations(circles.graph, owner, permissions)
	}
	return &chatWorld{circleWorld: circles, Chat: shared, frank: shared.Frank, grace: shared.Grace}
}
