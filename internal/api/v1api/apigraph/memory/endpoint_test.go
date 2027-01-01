package memory_test

import (
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
)

type endpoint interface {
	apigraph.Query
	apigraph.Mutation
}

func newEndpoint(t *testing.T, database db.Database, store config.Store, settings *api.Settings) endpoint {
	t.Helper()
	component, err := apigraph.New(database, store, nil, nil, nil, nil, nil, nil, nil, settings)
	if err != nil {
		t.Fatal(err)
	}
	return component.(endpoint)
}
