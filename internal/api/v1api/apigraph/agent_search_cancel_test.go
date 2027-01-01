package apigraph

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/api"
	connectionsapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/connections"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func slowKnowledgeSearch(test *testing.T) (*httptest.Server, db.Database) {
	test.Helper()
	endpoint, person, _ := mcpEndpoint(test)
	database := endpoint.database
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		agent, err := transaction.GetAgentByUser(person.ID)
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
	dbtest.Exec(test, database, `CREATE FUNCTION fixture_search_delay() RETURNS boolean LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(40); RETURN true; END $$`)
	dbtest.Exec(test, database, `CREATE VIEW "agent_chunk" AS SELECT * FROM "fixture_search_chunks" WHERE fixture_search_delay()`)
	component, err := New(database, endpoint.config, nil, nil, nil, nil, nil, nil, nil, endpoint.settings)
	if err != nil {
		test.Fatal(err)
	}
	resolver := component.(*graph)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.Header.Set(api.AuthenticatedUsernameHeader, person.Username)
		switch request.URL.Path {
		case api.PathGraphQL:
			resolver.graphView(response, request)
		case api.PathAgentMCP:
			connectionsapi.MCPView(resolver.ConnectionsResolver)(response, request)
		default:
			http.NotFound(response, request)
		}
	}))
	test.Cleanup(server.Close)
	return server, database
}

func knowledgeSearchRoutes(test *testing.T) map[string]func(context.Context, string) (string, error) {
	test.Helper()
	post := func(ctx context.Context, address, path, body string) (string, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, address+path, bytes.NewBufferString(body))
		if err != nil {
			return "", err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return "", err
		}
		defer func() { _ = response.Body.Close() }()
		answer, err := io.ReadAll(response.Body)
		return string(answer), err
	}
	return map[string]func(context.Context, string) (string, error){
		"GraphQL": func(ctx context.Context, address string) (string, error) {
			return post(ctx, address, api.PathGraphQL, `{"query":"query { SearchAgentDocuments(query: \"lantern\") { passages { text } } }"}`)
		},
		"CLI client": func(ctx context.Context, address string) (string, error) {
			connection, err := client.New(client.Options{URL: address})
			if err != nil {
				return "", err
			}
			_, err = client.SearchAgentDocuments(ctx, connection, &client.AgentDocumentQuery{Words: "lantern"})
			if err != nil {
				return err.Error(), nil
			}
			return "", nil
		},
		"MCP": func(ctx context.Context, address string) (string, error) {
			return post(ctx, address, api.PathAgentMCP, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"knowledge","arguments":{"action":"search","query":"lantern"}}}`)
		},
	}
}

func activeKnowledgeSearchCount(test *testing.T, database db.Database) string {
	test.Helper()
	return dbtest.QueryString(test, database, `SELECT count(*)::text FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND state = 'active' AND query LIKE '%FROM "agent_chunk"%'`)
}

func waitForSearchCount(test *testing.T, database db.Database, wanted string) {
	test.Helper()
	// A cancel that arrives between two statements is lost, and the search then
	// ends once the driver hangs up, 15 seconds later.
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if found := activeKnowledgeSearchCount(test, database); found == wanted {
			return
		}
		select {
		case <-deadline.C:
			test.Fatalf("active knowledge searches stayed at %s, want %s", activeKnowledgeSearchCount(test, database), wanted)
		case <-tick.C:
		}
	}
}

func TestDisconnectedKnowledgeSearchLeavesPostgres(test *testing.T) {
	server, database := slowKnowledgeSearch(test)
	for name, call := range knowledgeSearchRoutes(test) {
		test.Run(name, func(test *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			finished := make(chan struct{})
			go func() {
				_, _ = call(ctx, server.URL)
				close(finished)
			}()
			waitForSearchCount(test, database, "1")
			cancel()
			select {
			case <-finished:
			case <-time.After(3 * time.Second):
				test.Fatal("the disconnected client did not return")
			}
			waitForSearchCount(test, database, "0")
		})
	}
}

func TestKnowledgeSearchTimeoutIsPlainAtEveryRoute(test *testing.T) {
	server, database := slowKnowledgeSearch(test)
	databaseName := dbtest.QueryString(test, database, `SELECT current_database()`)
	dbtest.Exec(test, database, fmt.Sprintf(`ALTER DATABASE %q SET statement_timeout = '100ms'`, databaseName))
	if err := database.(interface{ CloseIdleConnections() error }).CloseIdleConnections(); err != nil {
		test.Fatal(err)
	}
	for name, call := range knowledgeSearchRoutes(test) {
		test.Run(name, func(test *testing.T) {
			answer, err := call(context.Background(), server.URL)
			if err != nil || !strings.Contains(answer, "knowledge search took too long; use fewer words or narrow it to one source") ||
				strings.Contains(answer, "canceling statement") || strings.Contains(answer, "db: knowledge search") {
				test.Errorf("search timeout answered %q, error %v", answer, err)
			}
		})
	}
}
