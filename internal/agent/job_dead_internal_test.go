package agent

import (
	"context"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Drive real claims with a clock that advances past each retry.
func (self *journalFixture) exhaustJob(t *testing.T, kind models.AgentJobKind, subjectId string, beforeLast func(*models.AgentJob)) {
	t.Helper()
	self.worker.ctx = t.Context()
	self.worker.Register(kind, func(context.Context, *Run) error { return errorprefix.New("agent: private provider diagnostic") })
	var job *models.AgentJob
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		var err error
		job, err = self.worker.Enqueue(tx, kind, self.run.Agent.ID, "", subjectId)
		if err != nil {
			t.Fatal(err)
		}
	})
	for attempt := 0; attempt <= len(retryLadder); attempt++ {
		now := time.Now().Add(time.Duration(attempt+1) * 24 * time.Hour)
		dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
			claimed, err := tx.ClaimAgentJobs("test", 1, now)
			if err != nil || len(claimed) != 1 || claimed[0].ID != job.ID {
				t.Fatalf("claim %d: %v, %v", attempt, claimed, err)
			}
			job = claimed[0]
		})
		if attempt == len(retryLadder) {
			stale := *job
			stale.ClaimID = "expired"
			self.worker.execute(&stale, now)
			beforeLast(job)
		}
		self.worker.execute(job, now)
	}
	dbtest.RunTransactionOn(t, self.database, func(tx db.Transaction) {
		ended, err := tx.GetAgentJob(job.ID)
		if err != nil || ended.Status != models.AgentJobDead || ended.FailureCount != len(retryLadder)+1 {
			t.Fatalf("final job: %+v, %v", ended, err)
		}
	})
}

func TestDeadAnswerLaterOnlyClosesTheUnansweredQuestion(t *testing.T) {
	t.Parallel()
	for _, laterRole := range []string{"", "user", "assistant"} {
		t.Run("later_"+laterRole, func(t *testing.T) {
			fixture := newJournalFixture(t, nil)
			var conversation *models.AgentConversation
			dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
				var err error
				conversation, err = tx.CreateAgentConversation(&models.AgentConversation{AgentID: fixture.run.Agent.ID, Kind: models.AgentConversationNamed, Title: "A question", LastAt: time.Now()})
				if err != nil {
					t.Fatal(err)
				}
				if _, err = tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: "user", Content: "What did I miss?"}); err != nil {
					t.Fatal(err)
				}
				note := models.NewAgentNote(conversation.ID, "", "I will try later.")
				note.Usage = &models.AgentUsageNote{AnswerLaterTurn: &models.AnswerLaterTurn{ModelName: "fixture"}}
				if _, err = tx.AppendAgentMessage(note); err != nil {
					t.Fatal(err)
				}
			})
			events, unsubscribe := fixture.worker.SubscribeConversation(conversation.ID)
			defer unsubscribe()
			fixture.exhaustJob(t, models.AgentJobAnswerLater, conversation.ID, func(job *models.AgentJob) {
				dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
					messages, err := tx.ListLatestAgentMessages(conversation.ID, 10)
					if err != nil || len(messages) != 2 {
						t.Fatalf("premature answer: %v, %v", messages, err)
					}
					if laterRole != "" {
						if _, err = tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: laterRole, Content: "A later turn"}); err != nil {
							t.Fatal(err)
						}
					}
				})
			})
			dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
				messages, err := tx.ListLatestAgentMessages(conversation.ID, 10)
				if err != nil || len(messages) != 3 {
					t.Fatalf("expected one final line, got %d messages: %v", len(messages), err)
				}
				last := messages[2]
				if laterRole == "" {
					if last.Role != "assistant" || last.Content != "I couldn’t get back to your question. Please ask again." {
						t.Fatalf("unexpected answer: %+v", last)
					}
					if len(events) != 2 {
						t.Fatalf("got %d events, want the answer and done", len(events))
					}
					answer, done := <-events, <-events
					if answer.Kind != EventMessage || answer.Text != last.Content || answer.RunID == "" || answer.Sequence != 0 ||
						done.Kind != EventDone || done.RunID != answer.RunID || done.Sequence != 1 {
						t.Fatalf("unexpected events: %+v, %+v", answer, done)
					}
				} else if len(events) != 0 {
					t.Fatalf("unexpected event after a later turn: %+v", <-events)
				} else if last.Role != laterRole || last.Content != "A later turn" {
					t.Fatal("a newer turn was disturbed")
				}
			})
		})
	}
}

func TestDeadJournalEndsOnlyCoveredRequests(t *testing.T) {
	t.Parallel()
	fixture := newJournalFixture(t, nil)
	ownerId := fixture.run.Owner.ID
	day := fixture.dayAgo(2)
	fixture.words(t, day, "My original words.")
	fixture.requestTouchUp(t, day, "briefly")
	fixture.requestNarrative(t, day)
	staleDay := fixture.dayAgo(3)
	fixture.words(t, staleDay, "Newer writing.")
	fixture.requestTouchUp(t, staleDay, "")
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		stored, err := tx.PutJournalTouchedUp(ownerId, models.JournalTarget{Day: staleDay}, "Old version.", models.JournalWordsDigest("Older writing.", ""))
		if err != nil || !stored {
			t.Fatalf("stale touch-up: %v", err)
		}
	})
	period := models.JournalTarget{PeriodKind: models.JournalPeriodMonth, PeriodStart: "2031-02-01"}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		now := time.Now()
		if _, err := tx.SetJournalLookingBack(ownerId, period.PeriodKind, period.PeriodStart, "My original month.", nil, now); err != nil {
			t.Fatal(err)
		}
		if err := tx.RequestJournalTouchUp(ownerId, period, "UTC", nil, now); err != nil {
			t.Fatal(err)
		}
		if err := tx.RequestJournalNarrative(ownerId, period, "UTC", now); err != nil {
			t.Fatal(err)
		}
	})
	fixture.exhaustJob(t, models.AgentJobJournal, ownerId, func(job *models.AgentJob) {
		if touchUps, narratives := fixture.waiting(t); len(touchUps) != 3 || len(narratives) != 2 {
			t.Fatal("requests ended before the last attempt")
		}
		dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
			later := job.ClaimedAt.Add(time.Second)
			if err := tx.RequestJournalNarrative(ownerId, period, "UTC", later); err != nil {
				t.Fatal(err)
			}
			if err := tx.RequestJournalTouchUp(ownerId, models.JournalTarget{Day: day}, "UTC", nil, later); err != nil {
				t.Fatal(err)
			}
		})
	})
	if stale := fixture.day(t, staleDay); stale.TouchedUpWords != nil || stale.Words != "Newer writing." {
		t.Fatal("a stale touch-up still appears pending")
	}
	savedDay := fixture.day(t, day)
	savedMonth := fixture.period(t, period.PeriodKind, period.PeriodStart)
	if savedDay.Words != "My original words." || savedMonth.LookingBack != "My original month." {
		t.Fatal("lost original writing")
	}
	if savedDay.NarrativeRequestedAt != nil || savedDay.NarrativeFailure != "I couldn’t finish writing this. Please try again." || savedMonth.TouchUpRequestedAt != nil || savedMonth.TouchedUpLookingBack != nil {
		t.Fatal("failed requests did not return to a retryable state")
	}
	if touchUps, narratives := fixture.waiting(t); len(touchUps) != 1 || touchUps[0].Day != day || len(narratives) != 1 || narratives[0] != period {
		t.Fatal("expected only the newer requests to remain pending")
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		jobs, err := tx.ClaimAgentJobs("next", 1, time.Now().Add(8*24*time.Hour))
		if err != nil || len(jobs) != 1 || jobs[0].Kind != models.AgentJobJournal || jobs[0].FailureCount != 0 {
			t.Fatalf("new requests lost their job: %v, %v", jobs, err)
		}
	})
}

func TestConversationLocksAllowUncommittedReaction(t *testing.T) {
	t.Parallel()
	fixture := newJournalFixture(t, nil)
	agentId := fixture.run.Agent.ID
	var original *models.AgentMessage
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		conversation, err := tx.MainAgentConversation(agentId, "")
		if err != nil {
			t.Fatal(err)
		}
		original, err = tx.AppendAgentMessage(&models.AgentMessage{ConversationID: conversation.ID, Role: "assistant", Content: "Ready."})
		if err != nil {
			t.Fatal(err)
		}
	})
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		// Keep the foreign key's key-share lock until both other transactions finish.
		if changed, err := tx.SetAgentMessageReaction(agentId, original.ConversationID, original.ID, models.ReactorPerson, "👍"); err != nil || !changed {
			t.Fatalf("reaction: %v, %v", changed, err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		if err := fixture.database.TransactionContext(ctx, func(other db.Transaction) error {
			_, err := other.AppendAgentMessage(&models.AgentMessage{ConversationID: original.ConversationID, Role: "user", Content: "What next?"})
			return err
		}); err != nil {
			t.Fatalf("append while reacting: %v", err)
		}
		if err := fixture.database.TransactionContext(ctx, func(other db.Transaction) error {
			_, err := other.LockAgentConversation(original.ConversationID)
			return err
		}); err != nil {
			t.Fatalf("lock while reacting: %v", err)
		}
	})
}
