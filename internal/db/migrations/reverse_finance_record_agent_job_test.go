package migrations_test

import (
	"os"
	"testing"

	"github.com/ziyan/teanode/internal/db/dbtest"
)

// A receipt, a tax form and a transaction name the job that made them, and
// the reverse file takes the columns and their indexes away.
func TestTheFinanceRecordAgentJobMigrationNamesTheJobAndReverses(t *testing.T) {
	t.Parallel()

	database, releaseDatabase := dbtest.AcquireDatabase(t)
	defer releaseDatabase()
	if err := database.Migrate(); err != nil {
		t.Fatalf("failed to migrate: %s", err)
	}
	userId := dbtest.CreateUser(t, database, "reverse-finance-job-user")
	agentId := "reverse-finance-agent"
	dbtest.Exec(t, database, `INSERT INTO "agent" ("id", "created_at", "modified_at", "user_id", "name") VALUES ('`+agentId+`', now(), now(), '`+userId+`', 'Agent')`)
	dbtest.Exec(t, database, `INSERT INTO "agent_finance_receipt" ("id", "agent_id", "receipt_source_kind", "gmail_message_id", "currency_code", "total_amount", "receipt_check_state", "created_at", "modified_at", "agent_job_id")
		VALUES ('reverse-finance-receipt', '`+agentId+`', 'gmail_message', 'reverse-finance-message', 'USD', '1', 'balanced', now(), now(), 'reverse-finance-job')`)
	if got := dbtest.QueryString(t, database, `SELECT coalesce("agent_job_id", '') FROM "agent_finance_receipt" WHERE "id" = 'reverse-finance-receipt'`); got != "reverse-finance-job" {
		t.Errorf("the receipt names the job %q", got)
	}

	reverse, err := os.ReadFile("0287_finance_record_agent_job.reverse.sql")
	if err != nil {
		t.Fatalf("ReadFile: %s", err)
	}
	dbtest.Exec(t, database, string(reverse))
	if got := dbtest.QueryString(t, database, `SELECT count(*)::text FROM information_schema.columns WHERE column_name = 'agent_job_id' AND table_name IN ('agent_finance_receipt', 'agent_finance_tax_form', 'agent_finance_transaction')`); got != "0" {
		t.Errorf("%s of the columns are still there", got)
	}
}
