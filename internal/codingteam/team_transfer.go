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

func freshStartNotice(lead *TeamSession) string {
	if lead == nil {
		return ""
	}
	switch lead.CodingAgentKind {
	case computer.CodingAgentKindClaude:
		return "Claude Code can leave background commands running after /clear. Include how to find them in the note."
	case computer.CodingAgentKindCodex:
		return "Codex starts a new thread. Its managed terminals can stop. Detach work you need before clearing."
	default:
		return computer.CodingAgentName(lead.CodingAgentKind) + " does not guarantee that background commands survive /clear. Record how to resume them."
	}
}

func (self *Team) FreshStartCodingLead(ctx context.Context, agentId string, sender CodingSender, noteText string, isPersonsTap bool) (string, error) {
	if strings.TrimSpace(typableText(noteText)) == "" {
		return "", teamRefusal("give the lead a note for the new conversation")
	}
	self.assignMutex.Lock()
	defer self.assignMutex.Unlock()
	view, err := self.viewTeamForCaller(ctx, agentId, sender.Computer)
	if err != nil {
		return "", err
	}
	var project *models.CodingProject
	if isPersonsTap {
		project, err = findCodingProject(view.projects, sender.Project)
		if err != nil {
			return "", err
		}
	} else {
		if sender.CodingSessionID == "" {
			return "", teamRefusal("only the current lead or the person can start afresh")
		}
		session, err := view.caller(sender.Computer, sender.Pane, sender.CodingSessionID)
		if err != nil {
			return "", err
		}
		project = view.projectOf[session]
		if project == nil || !session.IsLead {
			return "", teamRefusal("only the current lead or the person can start afresh")
		}
		if sender.Project != "" {
			named, err := findCodingProject(view.projects, sender.Project)
			if err != nil || named != project {
				return "", teamRefusal("this session does not lead that project")
			}
		}
	}
	lead := leadOf(project, view.sessions)
	if lead == nil || lead.CodingSessionID == "" || !lead.isReported || project.LeadCodingSessionID != "" && project.LeadCodingSessionID != lead.CodingSessionID {
		return "", teamRefusal("confirm the running lead in project settings first")
	}
	if lead.HerdrSessionState == computer.HerdrSessionStateIdle && freshStartLosesWork(lead) {
		return "", teamRefusal("%s Finish or detach the active work first.", freshStartNotice(lead))
	}
	change := &models.CodingTransfer{ProjectID: project.ID, SourceSessionID: lead.CodingSessionID, IsLead: true, IsFreshStart: true}
	assignment := &models.CodingAssignment{AgentID: agentId, ComputerName: lead.ComputerName, PaneID: lead.PaneID, PaneName: lead.SessionName, Transfer: change,
		CodingWorkStart: models.CodingWorkStartFresh, InstructionText: "Continue as project lead from your note:\n" + noteText, AssignmentStatus: models.CodingAssignmentWaitingForIdle}
	if lead.CodingGoalState == computer.CodingGoalStateActive {
		assignment.GoalText = lead.GoalText
	}
	err = self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		locked, _, err := tx.LockLeadInbox(agentId, project.ID)
		if err != nil {
			return err
		}
		if !sameLead(project, locked) {
			return teamRefusal("the lead changed")
		}
		open, err := tx.ListOpenCodingAssignments()
		if err != nil {
			return err
		}
		for _, other := range open {
			if isAssignmentTo(other, agentId, lead) || other.AgentID == agentId && other.SourceComputerName == lead.ComputerName && other.SourcePaneID == lead.PaneID {
				return teamRefusal("finish pending work for the lead first")
			}
		}
		_, err = tx.CreateCodingAssignment(assignment)
		return err
	})
	return freshStartNotice(lead), err
}

func freshStartLosesWork(lead *TeamSession) bool {
	return lead.RunningSubagentCount > 0 || lead.CodingAgentKind == computer.CodingAgentKindCodex && lead.RunningCommandCount > 0
}

func transferOf(view *teamView, source, target *TeamSession) *models.CodingTransfer {
	transfer := &models.CodingTransfer{SourceSessionID: source.CodingSessionID, IsLead: source.IsLead, SourceAccountKey: source.AccountKey}
	if project := view.projectOf[source]; project != nil {
		transfer.ProjectID = project.ID
	}
	if target != nil {
		transfer.TargetSessionID = target.CodingSessionID
	}
	return transfer
}

func isExhausted(view *teamView, source *TeamSession) bool {
	return slices.ContainsFunc(view.accounts, func(account *TeamAccount) bool { return account.AccountKey == source.AccountKey && account.IsUsedUp })
}

func recoveryNote(view *teamView, source *TeamSession) string {
	var text strings.Builder
	fmt.Fprintf(&text, "No handoff note is available. The old account is used up. Continue the work of %s on %s.\nGoal: %s\n", source.SessionName, source.ComputerName, source.GoalText)
	for _, change := range source.Changes {
		fmt.Fprintln(&text, change.ChangeURL)
	}
	if project := view.projectOf[source]; project != nil {
		fmt.Fprintf(&text, "Last project report: %s\nNext: %s\n", project.HeadlineText, project.NextText)
	}
	fmt.Fprintf(&text, "Last session report: %s\n", source.LastAgentText)
	if source.transcriptPath != "" {
		fmt.Fprintf(&text, "Conversation file on the old computer: %s", source.transcriptPath)
	} else {
		fmt.Fprintf(&text, "Conversation file unavailable. Conversation ID: %s", source.CodingSessionID)
	}
	return text.String()
}

func (self *Team) destinationFits(ctx context.Context, view *teamView, assignment *models.CodingAssignment, project *models.CodingProject, now time.Time) bool {
	transfer := assignment.Transfer
	var source, target *TeamAccount
	for _, account := range view.accounts {
		if account.AccountKey == transfer.SourceAccountKey {
			source = account
		}
		if account.AccountKey == transfer.TargetAccountKey {
			target = account
		}
	}
	if source == nil || target == nil || target.CodingAgentKind != transfer.TargetAgentKind {
		self.failAssignment(ctx, assignment, "the destination account or tool changed")
		return false
	}
	var figures CodingSuggestion
	if !slices.ContainsFunc(view.computers, func(machine *TeamComputer) bool {
		return machine.ComputerName == assignment.ComputerName && (assignment.PaneID != "" || canOpenOn(view, project, target, machine)) && (figures.measure(machine) || figures.loadReason != "")
	}) {
		self.failAssignment(ctx, assignment, "cannot verify the computer, project folder or free disk space on %s", assignment.ComputerName)
		return false
	}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		samples, err := tx.ListUsageSamples(assignment.AgentID, "", view.observedAt.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		forecastAccounts(view.accounts, samples, view.observedAt, false)
		return nil
	}); err != nil {
		return false
	}
	if _, _, fits := view.fitsAccount(target, source, transfer.PaceShare); !fits {
		self.failAssignment(ctx, assignment, "the destination account no longer has room for the added usage")
		return false
	}
	if figures.loadReason != "" {
		if transfer.LoadWaitStartedAt == nil {
			self.updateAssignment(ctx, assignment, func(current *models.CodingAssignment) { current.Transfer.LoadWaitStartedAt = &now })
		} else if now.Sub(*transfer.LoadWaitStartedAt) >= 30*time.Minute {
			self.failAssignment(ctx, assignment, "%s is still busy after 30 minutes: %s", assignment.ComputerName, figures.loadReason)
		}
		return false
	}
	if transfer.LoadWaitStartedAt != nil {
		return self.updateAssignment(ctx, assignment, func(current *models.CodingAssignment) { current.Transfer.LoadWaitStartedAt = nil }) != nil
	}
	return true
}

func (self *Team) prepareTransfer(ctx context.Context, view *teamView, assignment *models.CodingAssignment, now time.Time) bool {
	transfer := assignment.Transfer
	if transfer == nil && assignment.AssignmentStatus == models.CodingAssignmentWaitingForHandoff {
		source := view.session(assignment.SourceComputerName, assignment.SourcePaneID)
		if source == nil {
			return true
		}
		transfer = transferOf(view, source, view.session(assignment.ComputerName, assignment.PaneID))
		if self.updateAssignment(ctx, assignment, func(current *models.CodingAssignment) { current.Transfer = transfer }) == nil {
			return false
		}
		assignment.Transfer = transfer
	}
	if transfer == nil {
		return true
	}
	if transfer.PreviousAssignmentID != "" {
		var previous *models.CodingAssignment
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			previous, err = tx.GetCodingAssignment(assignment.AgentID, transfer.PreviousAssignmentID)
			return err
		}); err != nil || previous == nil {
			return false
		}
		if isAssignmentOpen(previous) {
			return false
		}
		if previous.AssignmentStatus != models.CodingAssignmentSent {
			failure := previous.FailureText
			if failure == "" {
				failure = string(previous.AssignmentStatus)
			}
			self.failAssignment(ctx, assignment, "could not move %s from %s: %s", previous.SourcePaneName, previous.SourceComputerName, failure)
			return false
		}
	}
	if transfer.IsFreshStart {
		lead := view.session(assignment.ComputerName, assignment.PaneID)
		if lead == nil {
			return true
		}
		project := view.projectOf[lead]
		if project == nil || project.ID != transfer.ProjectID || !lead.IsLead || assignment.SentStepCount == 0 && lead.CodingSessionID != transfer.SourceSessionID {
			self.failAssignment(ctx, assignment, "the lead changed before the fresh start")
			return false
		}
		if assignment.SentStepCount == 0 && lead.HerdrSessionState == computer.HerdrSessionStateIdle && freshStartLosesWork(lead) {
			self.failAssignment(ctx, assignment, "%s", freshStartNotice(lead))
			return false
		}
		return true
	}
	source := view.session(assignment.SourceComputerName, assignment.SourcePaneID)
	if source == nil {
		if view.isAnswering(assignment.SourceComputerName) && now.Sub(assignment.ModifiedAt) > assignmentGoneAfter {
			self.failAssignment(ctx, assignment, "the source session is gone")
		}
		return false
	}
	if source.CodingSessionID != transfer.SourceSessionID || transfer.IsLead != source.IsLead || transfer.IsLead && (view.projectOf[source] == nil || view.projectOf[source].ID != transfer.ProjectID) {
		self.failAssignment(ctx, assignment, "the source conversation or lead changed")
		return false
	}
	if transfer.TargetAccountKey != "" {
		project := view.projectOf[source]
		if project == nil || project.ID != transfer.ProjectID || source.AccountKey != transfer.SourceAccountKey || !slices.Contains(allowedAccounts(view, project), transfer.TargetAccountKey) {
			self.failAssignment(ctx, assignment, "the project or allowed accounts changed")
			return false
		}
	}
	if transfer.TargetAccountKey != "" && assignment.SentStepCount == 0 && !self.destinationFits(ctx, view, assignment, view.projectOf[source], now) {
		return false
	}
	if transfer.TargetAccountKey != "" && assignment.PaneID == "" {
		if transfer.IsOpening {
			self.failAssignment(ctx, assignment, "check the new tab before retrying")
			return false
		}
		if self.updateAssignment(ctx, assignment, func(current *models.CodingAssignment) { current.Transfer.IsOpening = true }) == nil {
			return false
		}
		opened, err := self.OpenCodingSession(ctx, assignment.AgentID, &CodingOpen{isReserved: true, ProjectID: transfer.ProjectID, ComputerName: assignment.ComputerName, CodingAgentKind: transfer.TargetAgentKind, SenderPaneID: source.PaneID})
		if err != nil {
			self.failAssignment(ctx, assignment, "%s", err)
			return false
		}
		self.updateAssignment(ctx, assignment, func(current *models.CodingAssignment) {
			current.Transfer.IsOpening = false
			current.Transfer.IsAwaitingSessionID = opened.CodingSessionID == ""
			current.PaneID, current.ComputerName, current.PaneName = opened.PaneID, opened.ComputerName, PaneNameOf(opened.HerdrSession)
			current.Transfer.TargetSessionID = opened.CodingSessionID
		})
		return false
	}
	target := view.session(assignment.ComputerName, assignment.PaneID)
	if target == nil || transfer.TargetAccountKey != "" && (target.AccountKey == "" || target.CodingSessionID == "" && !transfer.IsAwaitingSessionID) {
		if now.Sub(assignment.ModifiedAt) > assignmentGoneAfter {
			self.failAssignment(ctx, assignment, "cannot verify the destination session")
		}
		return false
	}
	if transfer.TargetAccountKey != "" && (view.projectOf[target] != view.projectOf[source] || target.IsLead || target.CodingAgentKind != transfer.TargetAgentKind || target.AccountKey != transfer.TargetAccountKey || source.AccountKey != transfer.SourceAccountKey || isExhausted(view, target)) || view.isYesWidened(source, target) || transfer.TargetSessionID != "" && target.CodingSessionID != transfer.TargetSessionID && assignment.CodingWorkStart != models.CodingWorkStartFresh {
		self.failAssignment(ctx, assignment, "the destination account, session or project changed")
		return false
	}
	return true
}

func codingPlace(session *TeamSession) models.CodingPlace {
	return models.CodingPlace{ComputerName: session.ComputerName, PaneID: session.PaneID, SessionID: session.CodingSessionID, SessionName: session.SessionName}
}

func (self *Team) finishTransfer(ctx context.Context, view *teamView, assignment *models.CodingAssignment, target *TeamSession) error {
	transfer := assignment.Transfer
	source := view.session(assignment.SourceComputerName, assignment.SourcePaneID)
	if transfer.IsFreshStart {
		source = target
	}
	if source == nil {
		return teamRefusal("the source session changed")
	}
	origin := codingPlace(source)
	origin.SessionID = transfer.SourceSessionID
	return self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
		if transfer.IsLead {
			_, err := tx.UpdateCodingProject(assignment.AgentID, transfer.ProjectID, func(project *models.CodingProject) error {
				if project.LeadComputerName != origin.ComputerName || project.LeadPaneID != origin.PaneID || project.LeadCodingSessionID != "" && project.LeadCodingSessionID != origin.SessionID {
					return teamRefusal("the lead changed")
				}
				project.LeadComputerName, project.LeadPaneID, project.LeadCodingSessionID = target.ComputerName, target.PaneID, target.CodingSessionID
				project.LeadWorkingDirectory, project.LeadCodingAgentKind = target.WorkingDirectory, target.CodingAgentKind
				return nil
			})
			if err != nil {
				return err
			}
		}
		if err := tx.TransferCodingSession(assignment.AgentID, assignment, origin, codingPlace(target)); err != nil {
			return err
		}
		_, err := tx.UpdateCodingAssignment(assignment.AgentID, assignment.ID, func(current *models.CodingAssignment) error {
			if !isAssignmentOpen(current) {
				return db.ErrNotFound
			}
			current.Transfer.TargetSessionID = target.CodingSessionID
			if target.CodingSessionID != "" {
				current.Transfer.IsAwaitingSessionID = false
			}
			now := time.Now()
			current.AssignmentStatus, current.SentAt, current.SentStepCount = models.CodingAssignmentSent, &now, len(assignmentSteps(current))
			return nil
		})
		return err
	})
}

// Codex reports the conversation ID only after its first message.
func (self *Team) identifyTransfer(ctx context.Context, view *teamView, assignment *models.CodingAssignment) {
	target := view.session(assignment.ComputerName, assignment.PaneID)
	transfer := assignment.Transfer
	if !view.isAnswering(assignment.ComputerName) {
		return
	}
	if target == nil && view.observedAt.Sub(assignment.ModifiedAt) < assignmentGoneAfter {
		return
	}
	if target != nil && (target.AccountKey == "" || target.CodingSessionID == "") {
		return
	}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		if target == nil || target.AccountKey != transfer.TargetAccountKey || target.CodingAgentKind != transfer.TargetAgentKind || view.projectOf[target] == nil || view.projectOf[target].ID != transfer.ProjectID {
			_, err := tx.UpdateCodingAssignment(assignment.AgentID, assignment.ID, func(current *models.CodingAssignment) error {
				current.Transfer.IsAwaitingSessionID = false
				return nil
			})
			return err
		}
		if transfer.IsLead && target.IsLead {
			_, err := tx.UpdateCodingProject(assignment.AgentID, transfer.ProjectID, func(project *models.CodingProject) error {
				if project.LeadComputerName == target.ComputerName && project.LeadPaneID == target.PaneID && project.LeadCodingSessionID == "" {
					project.LeadCodingSessionID = target.CodingSessionID
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		origin := codingPlace(target)
		origin.SessionID = ""
		if err := tx.TransferCodingSession(assignment.AgentID, assignment, origin, codingPlace(target)); err != nil {
			return err
		}
		_, err := tx.UpdateCodingAssignment(assignment.AgentID, assignment.ID, func(current *models.CodingAssignment) error {
			current.Transfer.TargetSessionID = target.CodingSessionID
			current.Transfer.IsAwaitingSessionID = false
			return nil
		})
		return err
	}); err != nil {
		log.Warningf("cannot record the conversation for %s: %s", assignment.PaneName, err)
	}
}
