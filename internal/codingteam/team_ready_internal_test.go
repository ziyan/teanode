package codingteam

import (
	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"strings"
	"testing"
	"time"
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
