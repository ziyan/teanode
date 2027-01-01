package sources_test

import (
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/db"
)

type endpoint interface {
	apigraph.Query
	apigraph.Mutation
}

func newEndpoint(t *testing.T, database db.Database) endpoint {
	t.Helper()
	component, err := apigraph.New(database, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return component.(endpoint)
}
