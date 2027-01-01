package knowledge_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/cmd/agent"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestCommandLineAbandonsKnowledgeSearchAndExplainsItsTimeout(test *testing.T) {
	database, release := dbtest.AcquireDatabase(test)
	defer release()
	var owner *models.User
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		var err error
		owner, err = transaction.CreateUser(&models.User{Username: "fixture-searcher"})
		if err != nil {
			test.Fatal(err)
		}
		dbtest.GrantPermission(test, transaction, owner.ID, models.PermissionAgentUse)
		agent, err := transaction.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true, Name: "Fixture Agent"})
		if err != nil {
			test.Fatal(err)
		}
		source, err := transaction.PutAgentSource(&models.AgentKnowledgeSource{
			AgentID: agent.ID, Kind: models.SourceArchive, Name: "Fixture", Enabled: true,
			Specification: models.AgentKnowledgeSpecification{
				Computer: "fixture-computer", Path: "~/fixture-records", Format: models.FormatRecords,
			},
		})
		if err != nil {
			test.Fatal(err)
		}
		document, err := transaction.PutAgentDocument(&models.AgentDocument{
			AgentID: agent.ID, SourceID: source.ID, ExternalID: "fixture-note", Kind: models.DocumentFile, Title: "Fixture note",
		})
		if err != nil {
			test.Fatal(err)
		}
		if err := transaction.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "lantern", Segmented: true}}); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, database, `ALTER TABLE "agent_chunk" RENAME TO "fixture_search_chunks"`)
	dbtest.Exec(test, database, `CREATE FUNCTION fixture_search_delay() RETURNS boolean LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(5); RETURN true; END $$`)
	dbtest.Exec(test, database, `CREATE VIEW "agent_chunk" AS SELECT * FROM "fixture_search_chunks" WHERE fixture_search_delay()`)
	component, err := apigraph.New(database, config.NewMemoryStore(config.Default()), nil, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		test.Fatal(err)
	}
	router := mux.NewRouter()
	if err := component.AddRoutes(router); err != nil {
		test.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.Header.Set(api.AuthenticatedUsernameHeader, owner.Username)
		router.ServeHTTP(response, request)
	}))
	defer server.Close()
	run := func(ctx context.Context) error {
		command := &cli.Command{
			Name: "fixture",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "url", Value: server.URL},
				&cli.StringFlag{Name: "token", Value: "fixture-token"},
			},
			Commands: []*cli.Command{agent.NewCommand()}, Writer: &bytes.Buffer{},
		}
		return command.Run(ctx, []string{"fixture", "agent", "knowledge", "search", "lantern"})
	}
	active := func() string {
		return dbtest.QueryString(test, database, `SELECT count(*)::text FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND state = 'active' AND query LIKE '%FROM "agent_chunk"%'`)
	}
	waitCount := func(wanted string) {
		deadline := time.NewTimer(3 * time.Second)
		defer deadline.Stop()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			if active() == wanted {
				return
			}
			select {
			case <-deadline.C:
				test.Fatalf("active CLI searches stayed at %s, want %s", active(), wanted)
			case <-tick.C:
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { finished <- run(ctx) }()
	waitCount("1")
	cancel()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		test.Fatal("the canceled CLI search did not return")
	}
	waitCount("0")
	databaseName := dbtest.QueryString(test, database, `SELECT current_database()`)
	dbtest.Exec(test, database, fmt.Sprintf(`ALTER DATABASE %q SET statement_timeout = '100ms'`, databaseName))
	if err := database.(interface{ CloseIdleConnections() error }).CloseIdleConnections(); err != nil {
		test.Fatal(err)
	}
	err = run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "knowledge search took too long; use fewer words or narrow it to one source") ||
		strings.Contains(err.Error(), "canceling statement") || strings.Contains(err.Error(), "db: knowledge search") {
		test.Fatalf("CLI search timeout answered %v", err)
	}
}
