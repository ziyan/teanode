package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
)

type pageShareWorld struct {
	*avatarWorld
	*graphtest.PageShareWorld
}

func newPageShareWorld(t *testing.T) *pageShareWorld {
	t.Helper()
	server := newAvatarWorld(t)
	return &pageShareWorld{avatarWorld: server, PageShareWorld: graphtest.NewPageShareWorld(t, server.database, server.ask)}
}
