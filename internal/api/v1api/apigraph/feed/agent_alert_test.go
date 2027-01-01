package feed_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph/feed"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func alertApiFixture(t *testing.T) (db.Database, endpoint, *api.Principal, *models.Agent) {
	t.Helper()
	database, store, principal, created := graphtest.NewListener(t)
	return database, newEndpoint(t, database, store, nil, &api.Settings{}), principal, created
}

// Muted from an alert, by default and by a scope the person names, or by
// a target alone, listed, and taken back; an alert listed with what it
// covered and what a Mute of it offers.
func TestAlertMutesThroughTheAPI(t *testing.T) {
	t.Parallel()
	database, resolver, principal, created := alertApiFixture(t)
	var alert *models.AgentAlert
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		mailbox, err := tx.CreateMailbox(&models.Mailbox{UserID: principal.User.ID, Name: "Personal"})
		if err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		mail, err := tx.CreateMail(&models.Mail{Subject: "Your sign-in code is 123456", From: "no-reply@photos.example.com", Kind: models.MailKindIncoming}, nil)
		if err != nil {
			t.Fatalf("CreateMail: %s", err)
		}
		candidate, err := tx.CreateAgentAlertCandidate(&models.AgentAlertCandidate{AgentID: created.ID, MailboxID: mailbox.ID, MailID: mail.ID, CandidateKind: models.AlertCandidateBurst, BurstKey: "no-reply@photos.example.com|your sign-in code is", BurstCount: 6})
		if err != nil {
			t.Fatalf("CreateAgentAlertCandidate: %s", err)
		}
		if alert, err = tx.CreateAgentAlert(&models.AgentAlert{AgentID: created.ID, SubjectKey: "photo app sign-in codes", AlertText: "Someone is asking for your codes.", CandidateIDs: []string{candidate.ID}}); err != nil {
			t.Fatalf("CreateAgentAlert: %s", err)
		}
	})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := graphtest.AsListener(principal, tx)
		alerts, err := resolver.ListAgentAlerts(ctx, feed.ListAgentAlertsArguments{})
		if err != nil || len(alerts) != 1 || alerts[0].ID != alert.ID || len(alerts[0].Covered) != 1 || alerts[0].Covered[0].CandidateKind != "burst" {
			t.Fatalf("ListAgentAlerts: %+v %v", alerts, err)
		}
		if choices := alerts[0].MuteChoices; len(choices) == 0 || choices[0].MuteScope != models.AlertMuteSubjectKey || choices[0].MuteTarget != "no-reply@photos.example.com|your sign-in code is" {
			t.Fatalf("a Mute offers the burst first: %+v", choices)
		}
		bySubject, err := resolver.MuteAgentAlert(ctx, feed.MuteAgentAlertArguments{AlertID: alert.ID})
		if err != nil || bySubject.MuteScope != models.AlertMuteSubjectKey || bySubject.MuteTarget != "no-reply@photos.example.com|your sign-in code is" {
			t.Fatalf("muted by its burst, not the model's words: %+v %v", bySubject, err)
		}
		if byKind, err := resolver.MuteAgentAlert(ctx, feed.MuteAgentAlertArguments{AlertID: alert.ID, MuteScope: "kind"}); err != nil || byKind.MuteTarget != "burst" {
			t.Fatalf("muted by its kind: %+v %v", byKind, err)
		}
		if bySender, err := resolver.MuteAgentAlert(ctx, feed.MuteAgentAlertArguments{MuteScope: "sender", MuteTarget: "Offers@Shop.example.com"}); err != nil || bySender.MuteTarget != "offers@shop.example.com" {
			t.Fatalf("muted by a sender named: %+v %v", bySender, err)
		}
		if byTarget, err := resolver.MuteAgentAlert(ctx, feed.MuteAgentAlertArguments{MuteTarget: "lottery.example.net"}); err != nil || byTarget.MuteScope != models.AlertMuteDomain {
			t.Fatalf("a target named alone has its scope read from it: %+v %v", byTarget, err)
		}
		for _, refused := range []feed.MuteAgentAlertArguments{{}, {MuteScope: "sender"}, {MuteScope: "color", MuteTarget: "blue"}, {AlertID: "no-such-alert"}} {
			if _, err := resolver.MuteAgentAlert(ctx, refused); err == nil {
				t.Fatalf("refused: %+v", refused)
			}
		}
		if _, err := resolver.MuteAgentAlert(ctx, feed.MuteAgentAlertArguments{MuteScope: "domain", MuteTarget: "bad name"}); !errors.Is(err, api.ErrInvalidArguments) || err.Error() != `api: invalid arguments: "bad name" is not a domain` {
			t.Fatalf("domain refusal text = %v", err)
		}
		mutes, err := resolver.ListAgentAlertMutes(ctx)
		if err != nil || len(mutes) != 4 {
			t.Fatalf("ListAgentAlertMutes: %+v %v", mutes, err)
		}
		if isUnmuted, err := resolver.UnmuteAgentAlert(ctx, feed.UnmuteAgentAlertArguments{MuteID: bySubject.ID}); err != nil || !isUnmuted {
			t.Fatalf("UnmuteAgentAlert: %v %v", isUnmuted, err)
		}
		if _, err := resolver.UnmuteAgentAlert(ctx, feed.UnmuteAgentAlertArguments{MuteID: bySubject.ID}); err == nil {
			t.Fatal("a mute taken back is gone")
		}
		if mutes, _ := resolver.ListAgentAlertMutes(ctx); len(mutes) != 3 {
			t.Fatalf("three left: %+v", mutes)
		}
	})
}

// What the agent follows: named by the person, found again as one row when
// named twice, listed open or all, stopped, and never reachable by somebody
// else's agent.
func TestFollowUpsThroughTheAPI(t *testing.T) {
	t.Parallel()
	database, resolver, principal, created := alertApiFixture(t)
	var otherFollowUp *models.AgentFollowUp
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		stranger, err := tx.CreateUser(&models.User{Username: "stranger", Name: "Sam Example"})
		if err != nil {
			t.Fatalf("CreateUser: %s", err)
		}
		strangerAgent, err := tx.CreateAgent(&models.Agent{UserID: stranger.ID, Enabled: true})
		if err != nil {
			t.Fatalf("CreateAgent: %s", err)
		}
		if otherFollowUp, _, err = tx.UpsertAgentFollowUp(&models.AgentFollowUp{AgentID: strangerAgent.ID, FollowUpKind: models.AgentFollowUpEvent, FollowUpKey: "event:book fair 2026-11-07", FollowUpTitle: "Book fair", DueOn: "2026-11-07"}); err != nil {
			t.Fatalf("UpsertAgentFollowUp: %s", err)
		}
	})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := graphtest.AsListener(principal, tx)
		bill, err := resolver.AddAgentFollowUp(ctx, feed.AddAgentFollowUpArguments{
			FollowUpKind: "bill", FollowUpTitle: "Water bill", Payee: "Example Water", Amount: "$1,084.20", CurrencyCode: "usd", DueOn: "2026-11-03",
		})
		if err != nil || bill.FollowUpState != models.AgentFollowUpOpen || bill.Amount != "1084.20" || bill.CurrencyCode != "USD" || bill.AgentID != created.ID || bill.FollowUpKey != "bill:example water 2026-11-03" {
			t.Fatalf("a bill is followed with its key made as extract makes it: %+v %v", bill, err)
		}
		again, err := resolver.AddAgentFollowUp(ctx, feed.AddAgentFollowUpArguments{FollowUpKind: "Bill", FollowUpTitle: "Water bill, reminder", Payee: "example  water", Amount: "1084.20", DueOn: "2026-11-03"})
		if err != nil || again.ID != bill.ID {
			t.Fatalf("the same bill named again is the one row: %+v %v", again, err)
		}
		if _, err := resolver.AddAgentFollowUp(ctx, feed.AddAgentFollowUpArguments{FollowUpKind: "parcel", FollowUpTitle: "Garden shears", Carrier: "Example Post", TrackingNumber: "EX123456789"}); err != nil {
			t.Fatalf("a parcel needs no day: %s", err)
		}
		for _, refused := range []feed.AddAgentFollowUpArguments{
			{FollowUpKind: "invoice", FollowUpTitle: "Water bill", DueOn: "2026-11-03"},
			{FollowUpKind: "bill", FollowUpTitle: "Water bill", DueOn: "2026-11-03"},
			{FollowUpKind: "bill", FollowUpTitle: "Water bill", Amount: "84.20"},
			{FollowUpKind: "event", FollowUpTitle: "Street fair", DueOn: "next Friday"},
			{FollowUpKind: "event", DueOn: "2026-10-31"},
		} {
			if _, err := resolver.AddAgentFollowUp(ctx, refused); err == nil {
				t.Fatalf("refused: %+v", refused)
			}
		}

		open, err := resolver.ListAgentFollowUps(ctx, feed.ListAgentFollowUpsArguments{})
		if err != nil || len(open) != 2 {
			t.Fatalf("what is open, none of the other person's: %+v %v", open, err)
		}
		stopped, err := resolver.StopAgentFollowUp(ctx, feed.StopAgentFollowUpArguments{FollowUpID: bill.ID})
		if err != nil || stopped.FollowUpState != models.AgentFollowUpStopped || stopped.ClosedReason == "" {
			t.Fatalf("StopAgentFollowUp: %+v %v", stopped, err)
		}
		if _, err := resolver.StopAgentFollowUp(ctx, feed.StopAgentFollowUpArguments{FollowUpID: otherFollowUp.ID}); !errors.Is(err, api.ErrNotFound) {
			t.Fatalf("another person's follow-up is not found: %v", err)
		}
		if _, err := resolver.StopAgentFollowUp(ctx, feed.StopAgentFollowUpArguments{FollowUpID: "no-such-follow-up"}); !errors.Is(err, api.ErrNotFound) {
			t.Fatalf("and neither is one that does not exist: %v", err)
		}
		isOpenOnly := true
		if open, _ = resolver.ListAgentFollowUps(ctx, feed.ListAgentFollowUpsArguments{IsOpenOnly: &isOpenOnly}); len(open) != 1 {
			t.Fatalf("a stopped one is not open: %+v", open)
		}
		isOpenOnly = false
		if all, _ := resolver.ListAgentFollowUps(ctx, feed.ListAgentFollowUpsArguments{IsOpenOnly: &isOpenOnly}); len(all) != 2 {
			t.Fatalf("but is listed with all: %+v", all)
		}
		reopened, err := resolver.AddAgentFollowUp(ctx, feed.AddAgentFollowUpArguments{FollowUpKind: "bill", FollowUpTitle: "Water bill", Payee: "Example Water", Amount: "1084.20", DueOn: "2026-11-03"})
		if err != nil || reopened.ID != bill.ID || reopened.FollowUpState != models.AgentFollowUpOpen || reopened.ClosedReason != "" {
			t.Fatalf("naming a stopped one follows it again: %+v %v", reopened, err)
		}
	})
}

// A follow-up kind is muted like any other kind of alert, by the word the
// surfaces offer.
func TestFollowUpKindsAreMuted(t *testing.T) {
	t.Parallel()
	database, resolver, principal, _ := alertApiFixture(t)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := graphtest.AsListener(principal, tx)
		for _, target := range []string{"follow_up", "bill", "parcel", "deadline", "event"} {
			mute, err := resolver.MuteAgentAlert(ctx, feed.MuteAgentAlertArguments{MuteScope: "kind", MuteTarget: " " + strings.ToUpper(target)})
			if err != nil || mute.MuteScope != models.AlertMuteKind || mute.MuteTarget != target {
				t.Fatalf("%s: %+v %v", target, mute, err)
			}
		}
	})
}

// The look back over past mail runs for the caller's own agent, on demand
// and as often as asked: it queues the extract runs of the sorted messages
// that look like follow-ups and answers how many, and it needs the agent
// permission.
func TestBackfillAgentFollowUpsThroughTheAPI(t *testing.T) {
	t.Parallel()
	database, resolver, principal, created := alertApiFixture(t)
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		mailbox, err := tx.CreateMailbox(&models.Mailbox{UserID: created.UserID, Name: "Personal", Agent: &models.AgentMailbox{Granted: true, Triage: &models.AgentTriage{Enabled: true}}})
		if err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		inbox, err := tx.GetFolderByKind(mailbox.ID, models.MailboxFolderKindInbox)
		if err != nil || inbox == nil {
			t.Fatalf("GetFolderByKind: %v %v", inbox, err)
		}
		mail, err := tx.CreateMail(&models.Mail{Subject: "Your water statement is ready", Kind: models.MailKindIncoming, ReceivedAt: time.Now().Add(-48 * time.Hour)}, nil)
		if err != nil {
			t.Fatalf("CreateMail: %s", err)
		}
		if _, err := tx.AddItem(inbox.ID, mail.ID, "", models.MailboxItemFlags{}); err != nil {
			t.Fatalf("AddItem: %s", err)
		}
		if err := tx.PutMailInsight(&models.MailInsight{MailboxID: mailbox.ID, MailID: mail.ID, AgentID: created.ID, Category: "notification", Priority: "low"}); err != nil {
			t.Fatalf("PutMailInsight: %s", err)
		}
	})
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		ctx := graphtest.AsListener(principal, tx)
		for round := 1; round <= 2; round++ {
			view, err := resolver.BackfillAgentFollowUps(ctx)
			if err != nil || view.QueuedMessageCount != 1 {
				t.Fatalf("round %d: one message queued, even though it ran before: %+v %v", round, view, err)
			}
		}
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: created.ID, Kinds: []models.AgentJobKind{models.AgentJobExtract}}, nil)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("one extract job, not two: %+v %v", jobs, err)
		}
		found, err := tx.GetAgent(created.ID)
		if err != nil || found.FollowUpBackfilledAt == nil {
			t.Fatalf("the time is written: %+v %v", found, err)
		}
		stranger := &api.Principal{User: principal.User}
		if _, err := resolver.BackfillAgentFollowUps(graphtest.AsListener(stranger, tx)); err == nil {
			t.Fatalf("without the agent permission it is refused")
		}
	})
}
