package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/models"
)

func mcpEndpoint(test *testing.T) (*graph, *models.User, *models.User) {
	test.Helper()
	database, store, settings, person, reader := graphtest.NewMCPEndpoint(test)
	component, err := New(database, store, nil, nil, nil, nil, nil, nil, nil, settings)
	if err != nil {
		test.Fatal(err)
	}
	return component.(*graph), person, reader
}
