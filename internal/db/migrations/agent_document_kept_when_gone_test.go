package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// The conversations already read from a coding assistant's source are
// marked kept when gone, and nothing else is: not its notes, and not the
// conversations of any other source. Running it twice changes nothing
// more, and the reverse file takes the column and its index away.
func TestTheKeptWhenGoneMigrationMarksCodingConversations(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	userId := dbtest.CreateUser(t, database, "kept-when-gone-user")
	source := func(id, specification string) string {
		return `INSERT INTO "agent_source" ("id", "agent_id", "created_at", "modified_at", "kind", "specification") VALUES ('` + id + `', 'kept-agent', now(), now(), 'computer', '` + specification + `')`
	}
	document := func(id, sourceId, kind string) string {
		return `INSERT INTO "agent_document" ("id", "agent_id", "source_id", "external_id", "kind", "created_at") VALUES ('` + id + `', 'kept-agent', '` + sourceId + `', '` + id + `', '` + kind + `', now())`
	}
	for _, statement := range []string{
		`INSERT INTO "agent" ("id", "created_at", "modified_at", "user_id", "name") VALUES ('kept-agent', now(), now(), '` + userId + `', 'Agent')`,
		source("source-claude", `{"type": "claude-code", "format": "typed"}`),
		source("source-codex", `{"type": "codex", "format": "typed"}`),
		source("source-chat", `{"type": "mattermost-mm", "format": "typed"}`),
		document("claude-conversation", "source-claude", "chat"),
		document("claude-note", "source-claude", "page"),
		document("codex-conversation", "source-codex", "chat"),
		document("other-conversation", "source-chat", "chat"),
		`UPDATE "agent_document" SET "is_kept_when_gone" = false`,
	} {
		dbtest.Exec(t, database, statement)
	}

	forward, err := os.ReadFile("0293_agent_document_kept_when_gone.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	for range 2 {
		dbtest.Exec(t, database, string(forward))
		if got := dbtest.QueryString(t, database, `SELECT string_agg("id", ' ' ORDER BY "id") FROM "agent_document" WHERE "is_kept_when_gone"`); got != "claude-conversation codex-conversation" {
			t.Errorf("the documents kept when gone are %q", got)
		}
	}

	reverse, err := os.ReadFile("0293_agent_document_kept_when_gone.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM information_schema.columns WHERE table_name = 'agent_document' AND column_name IN ('is_kept_when_gone', 'is_container_gone')`); got != "0" {
		t.Error("the agent_document table still has the columns")
	}
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM pg_indexes WHERE indexname = 'agent_document_kept_when_gone'`); got != "0" {
		t.Error("the index is still there")
	}
}
