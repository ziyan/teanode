package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
)

// A reading cut off by the end of its time is not a model that stopped
// answering: several batches in flight when the deadline passes come back
// unanswered together, and none of them is a silence to blame on the model.
func TestAReadingCutByItsDeadlineRecordsNoSilence(t *testing.T) {
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	arrived := make(chan struct{}, 16)
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		arrived <- struct{}{}
		// Never answers within the reading's time; gives up shortly after so
		// the test can close the server.
		select {
		case <-request.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer provider.Close()

	worker, run := digestSplitWorld(t, database, provider.URL)
	var files []tinyDocument
	for _, name := range []string{"first", "second", "third", "fourth"} {
		files = append(files, tinyDocument{name: name, kind: models.DocumentFile, text: strings.Repeat("words ", 4000)})
	}
	fileTinyDocuments(t, database, run, files)

	record := &models.AgentDream{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The deadline passes only once at least memoryjobs.DreamSilences batches are
	// waiting on the model, so the cut-off path is the one exercised.
	go func() {
		for range memoryjobs.DreamSilences {
			select {
			case <-arrived:
			case <-time.After(30 * time.Second):
			}
		}
		cancel()
	}()
	worker.dreamDigest(ctx, run, record, &dreamBudget{})
	if ctx.Err() == nil {
		t.Fatal("the reading ended before the deadline was reached")
	}

	if record.LastError != "" {
		t.Errorf("a reading that ran out of time recorded %q", record.LastError)
	}
}

// A reading that cannot start because the day's allowance is spent says so
// on the night's row, with what was waiting, so the nights that follow can
// be seen to stop.
func TestAReadingThatCannotStartSaysWhy(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	provider, prompts := tinyProvider()
	defer provider.Close()

	worker, run := digestSplitWorld(t, database, provider.URL)
	fileTinyDocuments(t, database, run, []tinyDocument{{name: "a file", kind: models.DocumentFile, text: "A few lines that say something worth reading."}})

	record := &models.AgentDream{}
	worker.dreamDigest(context.Background(), run, record, spentDreamBudget())

	if made := prompts(); len(made) > 0 {
		t.Fatalf("an exhausted allowance still made %d calls", len(made))
	}
	if !isStalledDream(&models.AgentDream{FinishedAt: &time.Time{}, LastError: record.LastError, Backlog: record.Backlog}) {
		t.Errorf("the row says %q with a backlog of %d, which the stall check does not see", record.LastError, record.Backlog)
	}
	var documents int
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		counts, err := tx.CountAgentDocumentsReading(run.Agent.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		documents = int(counts.Waiting)
	})
	if documents != 1 {
		t.Errorf("%d documents waiting, want 1", documents)
	}
}

// A reading that answered nothing from a small queue still says so: fewer
// batches than memoryjobs.DreamSilences never reach the count of silences.
func TestASmallQueueThatIsNeverAnsweredRecordsAFault(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "unavailable", http.StatusServiceUnavailable)
	}))
	defer provider.Close()

	worker, run := digestSplitWorld(t, database, provider.URL)
	fileTinyDocuments(t, database, run, []tinyDocument{{name: "a file", kind: models.DocumentFile, text: "A few lines that say something worth reading."}})

	record := &models.AgentDream{}
	worker.dreamDigest(context.Background(), run, record, &dreamBudget{})
	if !strings.HasSuffix(record.LastError, "the reading stops here") {
		t.Errorf("one unanswered batch recorded %q", record.LastError)
	}
}

// Running out of allowance after a night has read something is not a night
// that stopped reading.
func TestAnAllowanceSpentAfterReadingRecordsNoFault(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	provider, _ := tinyProvider()
	defer provider.Close()

	worker, run := digestSplitWorld(t, database, provider.URL)
	fileTinyDocuments(t, database, run, []tinyDocument{{name: "a file", kind: models.DocumentFile, text: "A few lines that say something worth reading."}})

	record := &models.AgentDream{Digested: 5}
	worker.dreamDigest(context.Background(), run, record, spentDreamBudget())
	if record.LastError != "" {
		t.Errorf("a night that had read recorded %q", record.LastError)
	}
}
