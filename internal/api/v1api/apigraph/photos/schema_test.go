package photos_test

import (
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/util/graphapi"
)

func buildSchemaForValidation(t *testing.T) graphql.Schema {
	t.Helper()

	component, err := apigraph.New(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	graphApi := graphapi.New()
	query := component.(apigraph.Query)
	mutation := component.(apigraph.Mutation)
	subscription := component.(apigraph.Subscription)
	if err := graphApi.Register(&query, &mutation, &subscription); err != nil {
		t.Fatalf("cannot register the schema: %s", err)
	}
	schema, err := graphApi.Build()
	if err != nil {
		t.Fatalf("cannot build the schema: %s", err)
	}
	return schema
}
