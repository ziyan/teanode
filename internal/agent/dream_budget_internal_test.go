package agent

import (
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"strings"
	"testing"
	"time"
)

// What a night is held to is the whole day's spending, every kind of work,
// from the owner's own midnight.
func TestTheDaysSpendIsReadBackWhateverTheKind(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()

	owner := &models.User{Timezone: "Europe/London"}
	var agentId string
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		person, err := tx.CreateUser(&models.User{Username: "alice", Timezone: owner.Timezone})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		found, err := tx.CreateAgent(&models.Agent{UserID: person.ID, Enabled: true})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		agentId = found.ID
	})
	today := DayStart(owner, time.Now())
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for _, each := range []struct {
			kind   string
			at     time.Time
			tokens uint64
		}{
			// Placed against the owner's own day rather than the clock of
			// whoever runs the test, so that the hours after the owner's
			// midnight do not change the answer.
			{string(models.AgentJobDream), today.Add(time.Minute), 40000},
			{string(models.AgentJobDream), today.Add(2 * time.Minute), 5000},
			{"ask", today.Add(time.Minute), 90000},
			{string(models.AgentJobDream), today.Add(-3 * time.Hour), 70000},
		} {
			if err := tx.PutAgentUsage(&db.AgentUsage{
				AgentID: agentId, Model: "fake:thinker", Kind: each.kind, At: each.at,
				Values: []uint64{each.tokens, 0, 0, 0, 1},
			}); err != nil {
				t.Fatalf("PutAgentUsage: %s", err)
			}
		}
		spent, _, err := SumSpend(tx, config.Default(), agentId, today)
		if err != nil {
			t.Fatalf("SumSpend: %s", err)
		}
		// The conversation's ninety thousand counts, and yesterday's night
		// does not.
		if spent != 135000 {
			t.Fatalf("today spent 135000, not %d", spent)
		}
	})
}

// The night's row said the model did not answer whenever the reading gave
// up, including when what stopped it was the day's allowance. The two look
// the same from the reading's side: a turn the allowance stopped is noted
// and ends without an error, so the batch comes back unanswered either way.
func TestTheRowSaysWhatStoppedTheReading(t *testing.T) {
	t.Parallel()
	quiet := readingStopReason(nil)
	if quiet != "the model did not answer; the reading stops here" {
		t.Errorf("with no budget to read: %q", quiet)
	}
	if got := readingStopReason(&Budget{Limit: 1000, Used: 10}); got != quiet {
		t.Errorf("with room left: %q", got)
	}
	spent := readingStopReason(&Budget{CostLimit: 70, Cost: 70.01, Currency: "USD"})
	if !strings.Contains(spent, "is used up") || strings.Contains(spent, "the model did not answer") {
		t.Errorf("with the day's money gone: %q", spent)
	}
	if !strings.HasSuffix(spent, "; the reading stops here") {
		t.Errorf("and it still says the reading stops: %q", spent)
	}
}
