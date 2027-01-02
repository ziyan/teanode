package codingteam

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func TestCodingReadyFollowsExactHead(t *testing.T) {
	t.Parallel()
	fixture := newTeamFixture(t)
	changeUrl := kitchenRepository + "/pull/7"
	change := &computer.RepositoryChange{ChangeURL: changeUrl, ChangeNumber: 7, HeadCommit: strings.Repeat("a", 40), ChangeState: computer.ChangeStateOpen, ChangeChecksState: computer.ChangeChecksRunning, IsMergeKnown: true}
	fixture.world.change(func() {
		fixture.world.work = computer.RepositoryWork{RepositoryURL: kitchenRepository, AskedChange: change, OpenChanges: []*computer.RepositoryChange{change}}
		fixture.world.reports["p2"].ChangeURLs = []string{changeUrl}
	})
	worker, agentId := fixture.worker, fixture.agent.ID
	worker.forgetTeamReports(agentId)
	if _, err := worker.MarkCodingReady(t.Context(), agentId, CodingSender{Pane: "Sink"}, changeUrl, ""); err == nil {
		t.Fatal("unrelated owner")
	}
	owner := CodingSender{Computer: "laptop", CodingSessionID: "session-p2"}
	commit, err := worker.MarkCodingReady(t.Context(), agentId, owner, changeUrl, "tested")
	if err != nil || commit != change.HeadCommit {
		t.Fatalf("head %q %v", commit, err)
	}
	check := func(expectedCount int) {
		entries, err := worker.CodingInbox(t.Context(), agentId, CodingSender{Project: "KIT"}, "", true)
		if err != nil || len(entries) != expectedCount || len(entries) > 0 && (!strings.Contains(entries[0].MessageText, commit) || !strings.Contains(entries[0].MessageText, "tested")) {
			t.Fatalf("inbox %v %v", entries, err)
		}
	}
	check(0)
	var entries []*models.CodingReady
	if err := fixture.database.TransactionContext(t.Context(), func(tx db.Transaction) (err error) { entries, err = tx.ListCodingReady(agentId, ""); return err }); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	change.ChangeChecksState = computer.ChangeChecksPassed
	change.IsMergeKnown = false
	update := func() {
		if err := worker.updateReady(t.Context(), entries[0], change, false); err != nil {
			t.Fatal(err)
		}
	}
	update()
	check(0)
	change.IsMergeKnown = true
	update()
	update()
	check(1)
	change.ChangeChecksState = computer.ChangeChecksRunning
	update()
	check(0)
	change.ChangeChecksState = computer.ChangeChecksPassed
	update()
	check(1)
	page, err := worker.CodingProjectPage(t.Context(), agentId, "KIT", nil, false)
	if err != nil || len(page.WorkItems) == 0 || page.WorkItems[0].ReadyCommit != commit || page.WorkItems[0].ProofText != "tested" {
		t.Fatalf("project missing ready commit %v", err)
	}
	change.HeadCommit = strings.Repeat("b", 40)
	update()
	check(0)
	fixture.look(time.Now())
	if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p2:") || !strings.Contains(typed[0], "commit changed") {
		t.Fatal(typed)
	}
}

func TestCodingReadyRevokedAfterDelivery(t *testing.T) {
	t.Parallel()
	for _, reason := range []string{"a check failed", "a conflict"} {
		t.Run(reason, func(t *testing.T) {
			fixture := newTeamFixture(t)
			worker, agentId := fixture.worker, fixture.agent.ID
			entry := &models.CodingReady{AgentID: agentId, ProjectID: fixture.project.ID, ComputerName: "laptop", PaneID: "p2", CodingSessionID: "session-p2", ChangeURL: kitchenRepository + "/pull/8", HeadCommit: strings.Repeat("a", 40)}
			change := &computer.RepositoryChange{ChangeState: computer.ChangeStateOpen, HeadCommit: entry.HeadCommit, ChangeChecksState: computer.ChangeChecksPassed, IsMergeKnown: true}
			update := func(mark bool) {
				if err := worker.updateReady(t.Context(), entry, change, mark); err != nil {
					t.Fatal(err)
				}
			}
			update(true)
			collect := func(want int) {
				notes, err := worker.CodingInbox(t.Context(), agentId, CodingSender{Computer: "laptop", CodingSessionID: "session-p1"}, "", false)
				if err != nil || len(notes) != want {
					t.Fatalf("got %d notes, %v", len(notes), err)
				}
			}
			collect(1)
			change.ChangeChecksState = computer.ChangeChecksRunning
			update(false)
			change.ChangeChecksState = computer.ChangeChecksPassed
			update(false)
			collect(0)
			if reason == "a conflict" {
				change.HasConflict = true
			} else {
				change.ChangeChecksState = computer.ChangeChecksFailed
			}
			update(false)
			update(false)
			fixture.look(time.Now())
			if typed := fixture.world.said(); len(typed) != 1 || !strings.HasPrefix(typed[0], "p2:") || !strings.Contains(typed[0], reason) {
				t.Fatal(typed)
			}
		})
	}
}
