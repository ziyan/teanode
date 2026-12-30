package db_test

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// postgresCancelCode is what a connection that only asks for a cancel starts
// with, after the message's length.
const postgresCancelCode = 80877102

// cancelLosingRelay passes connections on to PostgreSQL. A request to cancel
// it swallows, as PostgreSQL ignores one that arrives between two statements,
// and hangs up instead, as the driver does a while after its request.
type cancelLosingRelay struct {
	address string
	mutex   sync.Mutex
	servers []net.Conn
}

func startCancelLosingRelay(test *testing.T, address string) uint16 {
	test.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = listener.Close() })
	relay := &cancelLosingRelay{address: address}
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go relay.pass(client)
		}
	}()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

func (self *cancelLosingRelay) pass(client net.Conn) {
	defer func() { _ = client.Close() }()
	start := make([]byte, 8)
	if _, err := io.ReadFull(client, start); err != nil {
		return
	}
	if binary.BigEndian.Uint32(start[4:]) == postgresCancelCode {
		self.hangUp()
		return
	}
	server, err := net.Dial("tcp", self.address)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	self.keep(server)
	if _, err := server.Write(start); err != nil {
		return
	}
	go func() { _, _ = io.Copy(client, server) }()
	_, _ = io.Copy(server, client)
}

func (self *cancelLosingRelay) keep(server net.Conn) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.servers = append(self.servers, server)
}

func (self *cancelLosingRelay) hangUp() {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	for _, server := range self.servers {
		_ = server.Close()
	}
	self.servers = nil
}

// A search whose cancel is lost still ends soon after the connection is gone,
// and not only at its timeout.
func TestKnowledgeSearchEndsWhenItsCancelIsLost(test *testing.T) {
	host := os.Getenv("TEANODE_TEST_DATABASE_HOST")
	if host == "" {
		test.Skip("TEANODE_TEST_DATABASE_HOST is not set")
	}
	database, agentId := sourceNameDatabase(test)
	source := putNamedSource(test, database, agentId, "Atlas")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		document, err := transaction.PutAgentDocument(&models.AgentDocument{
			AgentID: agentId, SourceID: source.ID, ExternalID: "fixture-note", Kind: models.DocumentFile, Title: "Fixture note",
		})
		if err != nil {
			test.Fatal(err)
		}
		if err := transaction.ReplaceAgentChunks(document, []*models.AgentChunk{{Text: "lantern", Segmented: true}}); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, database, `ALTER TABLE "agent_chunk" RENAME TO "fixture_search_chunks"`)
	dbtest.Exec(test, database, `CREATE FUNCTION fixture_search_delay() RETURNS boolean LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(20); RETURN true; END $$`)
	dbtest.Exec(test, database, `CREATE VIEW "agent_chunk" AS SELECT * FROM "fixture_search_chunks" WHERE fixture_search_delay()`)
	relayed, err := db.Open(&db.Settings{
		Host: "127.0.0.1", Port: startCancelLosingRelay(test, net.JoinHostPort(host, "5432")), User: "teanode", Password: "teanode",
		DBName: dbtest.QueryString(test, database, `SELECT current_database()`), SSLMode: "disable", BackendID: "relayed",
	})
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = relayed.Close() }()

	for name, search := range map[string]func(db.Transaction) error{
		"ranked words": func(transaction db.Transaction) error {
			_, _, err := transaction.SearchAgentChunks(agentId, nil, "", "lantern", 40, time.Now().Add(time.Minute))
			return err
		},
		"most words": func(transaction db.Transaction) error {
			_, err := transaction.SearchAgentChunksMostWords(agentId, "lantern", 40)
			return err
		},
	} {
		test.Run(name, func(test *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			finished := make(chan error, 1)
			go func() { finished <- relayed.TransactionContext(ctx, search) }()
			waitForSearches(test, database, "1", 10*time.Second)
			cancel()
			if err := <-finished; err == nil {
				test.Fatal("the cancelled search answered")
			}
			waitForSearches(test, database, "0", 8*time.Second)
		})
	}
}

func waitForSearches(test *testing.T, database db.Database, wanted string, limit time.Duration) {
	test.Helper()
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		found := dbtest.QueryString(test, database, `SELECT count(*)::text FROM pg_stat_activity WHERE datname = current_database()
			AND pid <> pg_backend_pid() AND state = 'active' AND wait_event = 'PgSleep'`)
		if found == wanted {
			return
		}
		select {
		case <-deadline.C:
			test.Fatalf("%s searches are running, want %s", found, wanted)
		case <-tick.C:
		}
	}
}
