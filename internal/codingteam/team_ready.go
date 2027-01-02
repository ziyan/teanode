package codingteam

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

func (self *Team) MarkCodingReady(ctx context.Context, agentId string, sender CodingSender, changeUrl, proofText string) (string, error) {
	if sender.CodingSessionID == "" {
		return "", teamRefusal("identify the owning conversation first")
	}
	page := watchPageOf(strings.TrimSpace(changeUrl))
	if page == nil || page.kind != models.CodingWatchChange {
		return "", teamRefusal("give the page of a pull or merge request")
	}
	view, err := self.viewTeamForCaller(ctx, agentId, sender.Computer)
	if err != nil {
		return "", err
	}
	owner, err := view.caller(sender.Computer, sender.Pane, sender.CodingSessionID)
	if err != nil {
		return "", err
	}
	project := view.projectOf[owner]
	if project == nil || owner.CodingSessionID == "" || !slices.ContainsFunc(owner.Changes, func(change *TeamChange) bool { return strings.TrimSuffix(change.ChangeURL, "/") == page.address }) {
		return "", teamRefusal("only the session working on this change can mark it ready")
	}
	repository, number := repositoryOfChange(page.address)
	self.teamMutex.Lock()
	delete(self.teamWork, agentId+"\x00"+repository+fmt.Sprintf("\x00%d", number))
	self.teamMutex.Unlock()
	work, err := self.repositoryWork(ctx, agentId, repository, number, view.sessions, time.Now(), false)
	if err != nil {
		return "", err
	}
	change := work.AskedChange
	if change == nil || change.ChangeState != computer.ChangeStateOpen || change.HeadCommit == "" || change.ChangeURL != page.address {
		return "", teamRefusal("cannot confirm the current commit of this open change")
	}
	if change.HasConflict || change.ChangeChecksState == computer.ChangeChecksFailed {
		return "", teamRefusal("fix the failed checks or conflict before marking ready")
	}
	entry := &models.CodingReady{AgentID: agentId, ProjectID: project.ID, ChangeURL: page.address, ProofText: proofText, ComputerName: owner.ComputerName, PaneID: owner.PaneID, CodingSessionID: owner.CodingSessionID, HeadCommit: change.HeadCommit, ReadyState: "waiting"}
	return entry.HeadCommit, self.updateReady(ctx, entry, change, true)
}

func (self *Team) checkReady(ctx context.Context, view *teamView, entry *models.CodingReady) {
	repository, number := repositoryOfChange(entry.ChangeURL)
	work, err := self.repositoryWork(ctx, entry.AgentID, repository, number, view.sessions, time.Now(), false)
	if err != nil || work.AskedChange == nil || work.AskedChange.ChangeURL != entry.ChangeURL {
		return
	}
	if err := self.updateReady(ctx, entry, work.AskedChange, false); err != nil {
		log.Debugf("cannot update change readiness: %s", err)
	}
}

func (self *Team) updateReady(ctx context.Context, entry *models.CodingReady, change *computer.RepositoryChange, isMark bool) error {
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		if _, _, err := tx.LockLeadInbox(entry.AgentID, entry.ProjectID); err != nil {
			return err
		}
		existing, err := tx.ListCodingReady(entry.AgentID, "")
		if err != nil {
			return err
		}
		index := slices.IndexFunc(existing, func(other *models.CodingReady) bool { return other.ChangeURL == entry.ChangeURL })
		if index < 0 && !isMark {
			return nil
		}
		if index >= 0 {
			previous := existing[index]
			if previous.ProjectID != entry.ProjectID || previous.CodingSessionID != entry.CodingSessionID || previous.ComputerName != entry.ComputerName {
				if isMark {
					return teamRefusal("another session owns this change")
				}
				return nil
			}
			if !isMark && previous.HeadCommit != entry.HeadCommit {
				return nil
			}
			if previous.HeadCommit == entry.HeadCommit {
				entry = previous
			} else if err := tx.DeleteCodingReady(previous); err != nil {
				return err
			}
		}
		if change.ChangeState == computer.ChangeStateClosed || change.ChangeState == computer.ChangeStateMerged {
			return tx.DeleteCodingReady(entry)
		}
		reason := ""
		switch {
		case change.HeadCommit != "" && entry.HeadCommit != change.HeadCommit:
			reason = "the commit changed"
		case change.HasConflict:
			reason = "there is a conflict"
		case change.ChangeChecksState == computer.ChangeChecksFailed:
			reason = "a check failed"
		}
		if reason != "" {
			if err := tx.DeleteCodingReady(entry); err != nil {
				return err
			}
			_, err := tx.CreateCodingWatch(&models.CodingWatch{AgentID: entry.AgentID, WatchKind: models.CodingWatchNote, WatcherComputerName: entry.ComputerName, WatcherPaneID: entry.PaneID, WatcherCodingSessionID: entry.CodingSessionID, TargetName: entry.ChangeURL + " is no longer ready because " + reason + ". Mark it ready again after checking it.", SeenStates: map[string]string{}})
			return err
		}
		passed := change.ChangeState == computer.ChangeStateOpen && change.HeadCommit == entry.HeadCommit && change.ChangeChecksState == computer.ChangeChecksPassed && change.IsMergeKnown
		if entry.ReadyState == "ready" {
			if passed {
				return nil
			}
			// A rerun can start while the announcement waits in the inbox.
			pending, err := tx.ListLeadMessages(entry.AgentID, entry.ProjectID, entry.InboxID, false)
			if err != nil {
				return err
			}
			if len(pending) > 0 {
				if err := tx.DeleteCodingReady(entry); err != nil {
					return err
				}
				entry.InboxID = ""
			}
			entry.ReadyState = "waiting"
		} else if passed {
			if entry.InboxID == "" {
				note := &models.CodingLeadMessage{ProjectID: entry.ProjectID, SenderName: "TeaNode", MessageText: strings.TrimSpace("Ready to merge: " + entry.ChangeURL + " at " + entry.HeadCommit + "\n" + entry.ProofText), CreatedAt: time.Now()}
				if err := tx.CreateLeadMessage(entry.AgentID, note); err != nil {
					return err
				}
				entry.InboxID = note.ID
			}
			entry.ReadyState = "ready"
		} else if !isMark {
			return nil
		}
		return tx.SaveCodingReady(entry)
	})
}

func fillReadyChanges(tx db.Transaction, agentId, projectId string, page *CodingProjectPage) error {
	entries, err := tx.ListCodingReady(agentId, projectId)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.ReadyState != "ready" {
			continue
		}
		for _, item := range page.WorkItems {
			if item.ItemURL == entry.ChangeURL && item.IsChange && item.TeamWorkState != TeamWorkMerged && !item.HasConflict && item.ChangeChecksState != computer.ChangeChecksFailed && item.ChangeChecksState != computer.ChangeChecksRunning && item.headCommit == entry.HeadCommit {
				item.ReadyCommit, item.ProofText = entry.HeadCommit, entry.ProofText
			}
		}
	}
	slices.SortStableFunc(page.WorkItems, func(left, right *TeamWorkItem) int {
		if (left.ReadyCommit == "") == (right.ReadyCommit == "") {
			return 0
		}
		if left.ReadyCommit != "" {
			return -1
		}
		return 1
	})
	return nil
}
