package recordings_test

import (
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	recordingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/recordings"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/graphapi"
	"github.com/ziyan/teanode/internal/web"
)

func endpoint(test *testing.T, database db.Database, configuration config.Store, files storage.Storage, settings *api.Settings) web.Component {
	test.Helper()
	component, err := apigraph.New(database, configuration, files, nil, nil, nil, nil, nil, nil, settings)
	if err != nil {
		test.Fatal(err)
	}
	return component
}

func newResolver(test *testing.T, database db.Database, configuration config.Store, files storage.Storage, settings *api.Settings) *recordingapi.RecordingResolver {
	test.Helper()
	return endpoint(test, database, configuration, files, settings).(interface {
		TestRecordingResolver() *recordingapi.RecordingResolver
	}).TestRecordingResolver()
}

func buildSchemaForValidation(t *testing.T) graphql.Schema {
	t.Helper()

	component := endpoint(t, nil, nil, nil, nil)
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
