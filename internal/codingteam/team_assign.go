package codingteam

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Work on its way into a session. A session takes /rename and /goal only at an
// idle prompt: typed while it works they are read as a message. So the work is
// kept here until the session is idle, and typed then, a line at a time.

const (
	// handoffWait is how long a session has to write its note.
	handoffWait = 20 * time.Minute

	// assignmentGoneAfter is how long the session work is meant for may be
	// gone from a computer that answers before the work fails.
	assignmentGoneAfter = 5 * time.Minute

	// assignmentStepGap is left between two lines typed at an idle prompt.
	assignmentStepGap = 1500 * time.Millisecond

	// assignmentClearGap is left after the conversation is cleared, while the
	// session begins its new one and runs its hooks.
	assignmentClearGap = 4 * time.Second

	// openChangesWait is how long the pages of a session's changes may take.
	openChangesWait = 20 * time.Second

	// goalCharacters is the longest goal the coding agents take.
	goalCharacters = 3900
)

// handoffMarker begins the note a session writes when it hands its work off.
const handoffMarker = "Handoff:"

const handoffRequest = "Another session takes over what you are doing. Bring it to a safe place to stop, then answer with a message that begins with \"" + handoffMarker + "\" and holds " +
	"everything the other session needs to go on: the goal, what is done, what is left, the branches, files, pull requests and commands by name, what you started that still runs, what exists only on this computer (scripts, sign-ins without secrets, background commands and folders), and what you learned the hard way. Then stop; do not go on with the work."

// CodingAssign is work to give to a session.
type CodingAssign struct {
	ComputerName string
	// PaneID is the session, by its pane or its name.
	PaneID          string
	TaskName        string
	GoalText        string
	InstructionText string
	IsGoalCleared   bool
	// ShouldReplaceGoal says the goal the session is still at may go.
	ShouldReplaceGoal bool
	// CodingWorkStart has to be said for a session that did other work before.
	CodingWorkStart models.CodingWorkStart
	// FromComputerName and FromPaneID are the session whose work it takes
	// over, if it does.
	FromComputerName string
	FromPaneID       string
}

// AssignCodingWork keeps work for a session and types it in as soon as the
// session is idle.
func (self *Team) AssignCodingWork(ctx context.Context, agentId string, assign *CodingAssign) (*models.CodingAssignment, error) {
	if strings.TrimSpace(assign.FromPaneID) != "" {
		self.assignMutex.Lock()
		defer self.assignMutex.Unlock()
	}
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	target, err := view.find(assign.ComputerName, assign.PaneID)
	if err != nil {
		return nil, err
	}
	if target.RetiringAssignmentID != "" {
		return nil, teamRefusal("%s retires: it is closed once it is done. Give the work to another session, or take the retiring back first", target.SessionName)
	}
	oneLine := func(text string) string { return strings.Join(strings.Fields(text), " ") }
	assignment := &models.CodingAssignment{AgentID: agentId, ComputerName: target.ComputerName, PaneID: target.PaneID, PaneName: target.SessionName,
		TaskName: oneLine(assign.TaskName), GoalText: oneLine(assign.GoalText), InstructionText: strings.TrimSpace(assign.InstructionText),
		IsGoalCleared: assign.IsGoalCleared, CodingWorkStart: assign.CodingWorkStart, AssignmentStatus: models.CodingAssignmentWaitingForIdle}
	if len([]rune(assignment.GoalText)) > goalCharacters {
		return nil, teamRefusal("the goal is longer than the %d characters a session takes; put the detail in the instruction", goalCharacters)
	}
	if strings.TrimSpace(assign.FromPaneID) != "" {
		source, err := view.find(assign.FromComputerName, assign.FromPaneID)
		if err != nil {
			return nil, err
		}
		if view.transferring[source] || view.transferring[target] || source.RetiringAssignmentID != "" {
			return nil, teamRefusal("finish the pending handoff, fresh start or retirement first")
		}
		if source == target {
			return nil, teamRefusal("a session cannot take over its own work")
		}
		if source.HerdrSessionState == computer.HerdrSessionStateAsking {
			return nil, teamRefusal("%s waits for an answer; answer it first, then hand its work off", source.SessionName)
		}
		if view.isYesWidened(source, target) {
			return nil, teamRefusal("%s leads %s, whose commands are answered with yes, and %s does not belong to it. The person first makes %s its lead, in the settings of the project on the dashboard or in the phone app",
				source.SessionName, view.projectOf[source].ProjectName, target.SessionName, target.SessionName)
		}
		assignment.SourceComputerName, assignment.SourcePaneID, assignment.SourcePaneName = source.ComputerName, source.PaneID, source.SessionName
		assignment.Transfer = transferOf(view, source, target)
		assignment.AssignmentStatus = models.CodingAssignmentWaitingForHandoff
		// The work keeps its name and its goal unless it is given others.
		if assignment.TaskName == "" && source.SessionName != source.PaneName {
			assignment.TaskName = source.SessionName
		}
		if assignment.GoalText == "" && source.CodingGoalState == computer.CodingGoalStateActive {
			assignment.GoalText = cutMarked(oneLine(source.GoalText), goalCharacters)
		}
	} else if assignment.TaskName == "" && assignment.GoalText == "" && assignment.InstructionText == "" && !assignment.IsGoalCleared {
		return nil, teamRefusal("say what to do: a name, a goal or an instruction")
	}
	if (assignment.GoalText != "" || assignment.IsGoalCleared) && target.CodingGoalState == computer.CodingGoalStateActive && !assign.ShouldReplaceGoal && !assignment.IsGoalCleared {
		return nil, teamRefusal("%s is still at a goal: %q. Choose another session, or say that its goal may be replaced", target.SessionName, cutMarked(target.GoalText, 300))
	}
	if err := self.checkWorkStart(ctx, view, target, assignment); err != nil {
		return nil, err
	}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		assignment, err = tx.CreateCodingAssignment(assignment)
		return err
	}); err != nil {
		return nil, err
	}
	// Under way at once, without the caller waiting on what is typed.
	self.waitGroup.Add(1)
	go func() {
		defer deferutil.Recover()
		defer self.waitGroup.Done()
		self.advanceAssignments(self.ctx, time.Now())
	}()
	return assignment, nil
}

// checkWorkStart refuses work that does not say whether it builds on what the
// session did before, and to clear a session that still needs its memory.
func (self *Team) checkWorkStart(ctx context.Context, view *teamView, target *TeamSession, assignment *models.CodingAssignment) error {
	isHandoff := assignment.SourcePaneID != ""
	hasWork := isHandoff || assignment.GoalText != "" || assignment.InstructionText != ""
	switch assignment.CodingWorkStart {
	case models.CodingWorkStartContinue:
		return nil
	case "":
		// A lead always goes on: it is never cleared.
		if hasWork && target.LastAgentText != "" && !target.IsLead {
			return teamRefusal("%s did other work before. Say how it starts: fresh, when this has nothing to do with that work, which clears its conversation, or continue, when it builds on it. "+
				"Before a fresh start, see that what is worth keeping is in a ticket or a note: the session remembers nothing", target.SessionName)
		}
		return nil
	case models.CodingWorkStartFresh:
	default:
		return teamRefusal("work starts fresh or continue, not %q", assignment.CodingWorkStart)
	}
	switch {
	case !isHandoff && (assignment.TaskName == "" || assignment.GoalText == ""):
		return teamRefusal("a session that starts fresh remembers nothing: give the work a name and a goal that stand on their own")
	case view.isProgramTooOld(target.ComputerName):
		return teamRefusal("the program on %s is too old to say whether a session is done; update teanode there and restart it", target.ComputerName)
	case target.IsLead:
		return teamRefusal("%s leads %s and keeps what it knows of it. Give the work to another session, or say that it continues", target.SessionName, view.projectOf[target].ProjectName)
	case target.CodingGoalState == computer.CodingGoalStateActive:
		return teamRefusal("%s has not met its goal: %q. Clear that goal first, or choose another session", target.SessionName, cutMarked(target.GoalText, 300))
	}
	if changeUrl := self.openChangeOf(ctx, assignment.AgentID, view, target); changeUrl != "" {
		return teamRefusal("%s still has %s open. Give it this once that is merged or closed, or open another session", target.SessionName, changeUrl)
	}
	return nil
}

// openChangeOf is a change the session worked on that is still open, empty when
// none is known to be.
func (self *Team) openChangeOf(ctx context.Context, agentId string, view *teamView, session *TeamSession) string {
	ctx, cancel := context.WithTimeout(ctx, openChangesWait)
	defer cancel()
	openUrls := make([]string, len(session.Changes))
	var waitGroup sync.WaitGroup
	for index, change := range session.Changes {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			defer deferutil.Recover()
			repositoryUrl, changeNumber := repositoryOfChange(change.ChangeURL)
			work, err := self.repositoryWork(ctx, agentId, repositoryUrl, changeNumber, view.sessions, time.Now(), false)
			if err != nil {
				log.Debugf("cannot read how %s stands: %s", change.ChangeURL, err)
			} else if work.AskedChange != nil && work.AskedChange.ChangeState == computer.ChangeStateOpen {
				openUrls[index] = change.ChangeURL
			}
		}()
	}
	waitGroup.Wait()
	for _, openUrl := range openUrls {
		if openUrl != "" {
			return openUrl
		}
	}
	return ""
}

// isYesWidened says that making target the lead in the place of source would
// bring it into a project whose commands are answered with yes: only the
// person does that.
func (self *teamView) isYesWidened(source, target *TeamSession) bool {
	project := self.projectOf[source]
	return source.IsLead && project != nil && project.CommandPromptPolicy == models.CodingCommandPromptAlwaysYes && self.projectOf[target] != project
}

// CancelCodingAssignment takes back work that has not all been typed yet.
func (self *Team) CancelCodingAssignment(ctx context.Context, agentId, assignmentId string) (*models.CodingAssignment, error) {
	var canceled *models.CodingAssignment
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		canceled, err = tx.UpdateCodingAssignment(agentId, strings.TrimSpace(assignmentId), func(assignment *models.CodingAssignment) error {
			if !isAssignmentOpen(assignment) {
				return teamRefusal("this work was %s already", assignment.AssignmentStatus)
			}
			assignment.AssignmentStatus = models.CodingAssignmentCanceled
			return nil
		})
		return err
	}); err != nil {
		return nil, err
	}
	return canceled, nil
}

func isAssignmentOpen(assignment *models.CodingAssignment) bool {
	return assignment.AssignmentStatus == models.CodingAssignmentWaitingForHandoff || assignment.AssignmentStatus == models.CodingAssignmentWaitingForIdle ||
		assignment.AssignmentStatus == models.CodingAssignmentWaitingToRetire
}

// clearStep has a coding agent begin a new conversation in its pane. Every one
// TeaNode opens takes it, and /rename and /goal.
const clearStep = "/clear"

// assignmentSteps are the lines to type, in order. The goal comes before the
// instruction: a session that has one starts on it, and reads the instruction
// as a message in that turn, where a /goal typed after the instruction would
// come while it works.
func assignmentSteps(assignment *models.CodingAssignment) []string {
	var steps []string
	if assignment.CodingWorkStart == models.CodingWorkStartFresh {
		steps = append(steps, clearStep)
	}
	if assignment.IsGoalCleared {
		steps = append(steps, "/goal clear")
	}
	if assignment.TaskName != "" {
		steps = append(steps, "/rename "+assignment.TaskName)
	}
	if assignment.GoalText != "" {
		steps = append(steps, "/goal "+assignment.GoalText)
	}
	if assignment.InstructionText != "" {
		steps = append(steps, assignment.InstructionText)
	}
	return steps
}

// advanceAssignments moves every assignment as far as it can go now.
func (self *Team) advanceAssignments(ctx context.Context, now time.Time) {
	self.assignMutex.Lock()
	defer self.assignMutex.Unlock()
	var open []*models.CodingAssignment
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if open, err = tx.ListOpenCodingAssignments(); err != nil {
			return err
		}
		awaiting, err := tx.ListUnidentifiedCodingTransfers()
		open = append(open, awaiting...)
		return err
	}); err != nil {
		log.Warningf("cannot read the work on its way to coding sessions: %s", err)
		return
	}
	views := map[string]*teamView{}
	// What is typed goes by how a session is now. One that retires may do so
	// for hours, and the reports kept are new enough to wait by.
	isTyping := func(agentId string) bool {
		return slices.ContainsFunc(open, func(each *models.CodingAssignment) bool {
			return each.AgentID == agentId && each.AssignmentStatus != models.CodingAssignmentWaitingToRetire
		})
	}
	// One piece of work at a time for a session, the oldest first.
	isBusy := map[string]bool{}
	for _, assignment := range open {
		if assignment.SourcePaneID != "" && isAssignmentOpen(assignment) {
			isBusy[assignment.AgentID+"\x00"+assignment.SourceComputerName+"\x00"+assignment.SourcePaneID] = true
		}
	}
	for _, assignment := range open {
		if len(self.sessions.Computers(assignment.AgentID)) == 0 {
			continue
		}
		view := views[assignment.AgentID]
		if view == nil {
			var err error
			if isTyping(assignment.AgentID) {
				self.forgetTeamReports(assignment.AgentID)
			}
			if view, err = self.viewTeam(ctx, assignment.AgentID); err != nil {
				log.Warningf("cannot look at the coding sessions of agent %q: %s", assignment.AgentID, err)
				continue
			}
			views[assignment.AgentID] = view
		}
		if assignment.AssignmentStatus == models.CodingAssignmentSent {
			self.identifyTransfer(ctx, view, assignment)
			continue
		}
		if !self.prepareTransfer(ctx, view, assignment, now) {
			continue
		}
		target := assignment.AgentID + "\x00" + assignment.ComputerName + "\x00" + assignment.PaneID
		if isBusy[target] {
			continue
		}
		isBusy[target] = true
		if assignment.AssignmentStatus == models.CodingAssignmentWaitingToRetire {
			self.retireSession(ctx, view, assignment, open, now)
			continue
		}
		if assignment.AssignmentStatus == models.CodingAssignmentWaitingForHandoff {
			assignment = self.advanceHandoff(ctx, view, assignment, now)
		}
		if assignment != nil && assignment.AssignmentStatus == models.CodingAssignmentWaitingForIdle {
			self.typeAssignment(ctx, view, assignment, now)
		}
	}
}

// updateAssignment changes one that is still open; nil when it is not any
// more, or could not be changed.
func (self *Team) updateAssignment(ctx context.Context, assignment *models.CodingAssignment, modify func(*models.CodingAssignment)) *models.CodingAssignment {
	var updated *models.CodingAssignment
	if err := self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) (err error) {
		updated, err = tx.UpdateCodingAssignment(assignment.AgentID, assignment.ID, func(assignment *models.CodingAssignment) error {
			if !isAssignmentOpen(assignment) {
				return db.ErrNotFound
			}
			modify(assignment)
			return nil
		})
		return err
	}); err != nil {
		return nil
	}
	return updated
}

func (self *Team) failAssignment(ctx context.Context, assignment *models.CodingAssignment, format string, arguments ...any) {
	self.updateAssignment(ctx, assignment, func(assignment *models.CodingAssignment) {
		assignment.AssignmentStatus, assignment.FailureText = models.CodingAssignmentFailed, fmt.Sprintf(format, arguments...)
	})
}

// advanceHandoff asks the session that hands off for its note, or takes the
// note it has written since. It answers with the assignment as it is then, nil
// when there is nothing more to do with it now.
func (self *Team) advanceHandoff(ctx context.Context, view *teamView, assignment *models.CodingAssignment, now time.Time) *models.CodingAssignment {
	source := view.session(assignment.SourceComputerName, assignment.SourcePaneID)
	if source == nil {
		if view.isAnswering(assignment.SourceComputerName) && now.Sub(assignment.ModifiedAt) > assignmentGoneAfter {
			self.failAssignment(ctx, assignment, "%s is gone, and left no handoff note", assignment.SourcePaneName)
		}
		return nil
	}
	if isExhausted(view, source) {
		return self.updateAssignment(ctx, assignment, func(current *models.CodingAssignment) {
			current.InstructionText = recoveryNote(view, source) + "\n" + current.InstructionText
			current.AssignmentStatus = models.CodingAssignmentWaitingForIdle
		})
	}
	if assignment.HandoffAskedAt == nil {
		if source.HerdrSessionState == computer.HerdrSessionStateAsking {
			return nil
		}
		// Not sure it was typed: the note is waited for as if it was.
		if isUncertain, err := self.typeIntoSession(ctx, assignment.AgentID, source.ComputerName, source.PaneID, handoffRequest); err != nil && !isUncertain {
			log.Debugf("cannot ask %s for its handoff note yet: %s", source.SessionName, err)
			return nil
		}
		self.updateAssignment(ctx, assignment, func(assignment *models.CodingAssignment) { assignment.HandoffAskedAt = &now })
		return nil
	}
	note := self.agentTextSince(ctx, assignment.AgentID, source, *assignment.HandoffAskedAt, handoffMarker)
	if note == "" {
		if now.Sub(*assignment.HandoffAskedAt) > handoffWait && source.HerdrSessionState != computer.HerdrSessionStateWorking {
			self.failAssignment(ctx, assignment, "%s wrote no handoff note in %d minutes", source.SessionName, int(handoffWait.Minutes()))
		}
		return nil
	}
	advanced := self.updateAssignment(ctx, assignment, func(assignment *models.CodingAssignment) {
		instruction := fmt.Sprintf("You take over the work of the session %s on %s. Its note:\n\n%s", assignment.SourcePaneName, assignment.SourceComputerName, note)
		if assignment.InstructionText != "" {
			instruction += "\n\nThe person adds: " + assignment.InstructionText
		}
		assignment.InstructionText, assignment.AssignmentStatus = instruction, models.CodingAssignmentWaitingForIdle
	})
	if advanced == nil {
		return nil
	}
	return advanced
}

// agentTextSince is the newest thing a session said since a moment that holds
// a line beginning with the marker, from the marker on; empty when there is
// none.
func (self *Team) agentTextSince(ctx context.Context, agentId string, session *TeamSession, since time.Time, marker string) string {
	read, err := self.sessions.Read(ctx, agentId, session.ComputerName, &computer.HerdrArguments{PaneID: session.PaneID, TurnCount: 40})
	if err != nil {
		return ""
	}
	for index := len(read.Turns) - 1; index >= 0; index-- {
		turn := read.Turns[index]
		if turn.HerdrTurnRole != computer.HerdrTurnRoleAgent || turn.TurnAt == nil || turn.TurnAt.Before(since.Add(-2*time.Second)) {
			continue
		}
		if text, isMarked := textFromMarker(turn.TurnText, marker); isMarked {
			return text
		}
	}
	return ""
}

// textFromMarker is a text after the marker that begins one of its lines,
// whatever emphasis is around it.
func textFromMarker(text, marker string) (string, bool) {
	position := 0
	for _, line := range strings.SplitAfter(text, "\n") {
		trimmed := strings.TrimLeft(line, " \t*#_>")
		if strings.HasPrefix(strings.ToLower(trimmed), strings.ToLower(marker)) {
			rest := text[position+len(line)-len(trimmed)+len(marker):]
			return strings.TrimSpace(strings.TrimLeft(rest, "*_")), true
		}
		position += len(line)
	}
	return "", false
}

// typeAssignment types the lines of an assignment that were not typed yet, as
// long as the session is idle.
func (self *Team) typeAssignment(ctx context.Context, view *teamView, assignment *models.CodingAssignment, now time.Time) {
	target := view.session(assignment.ComputerName, assignment.PaneID)
	if target == nil {
		if view.isAnswering(assignment.ComputerName) && now.Sub(assignment.ModifiedAt) > assignmentGoneAfter {
			self.failAssignment(ctx, assignment, "%s is gone from %s", assignment.PaneName, assignment.ComputerName)
		}
		return
	}
	steps := assignmentSteps(assignment)
	for assignment.SentStepCount < len(steps) {
		step := steps[assignment.SentStepCount]
		followsClear := assignment.SentStepCount > 0 && steps[assignment.SentStepCount-1] == clearStep
		if strings.HasPrefix(step, "/") || assignment.SentStepCount == 0 || followsClear {
			// Looked at again: the last line may have set it to work.
			if assignment.SentStepCount > 0 {
				stepGap := assignmentStepGap
				if steps[assignment.SentStepCount-1] == clearStep {
					stepGap = assignmentClearGap
				}
				time.Sleep(stepGap)
				self.forgetTeamReports(assignment.AgentID)
				again, err := self.viewTeam(ctx, assignment.AgentID)
				if err != nil {
					return
				}
				if target = again.session(assignment.ComputerName, assignment.PaneID); target == nil {
					return
				}
			}
			if target.HerdrSessionState != computer.HerdrSessionStateIdle {
				return
			}
		}
		isLeadStart := assignment.Transfer != nil && assignment.Transfer.IsFreshStart
		if isLeadStart && assignment.SentStepCount > 0 && (target.CodingSessionID == "" || target.CodingSessionID == assignment.Transfer.SourceSessionID) {
			if now.Sub(assignment.ModifiedAt) > assignmentGoneAfter {
				self.failAssignment(ctx, assignment, "cannot confirm the new conversation. The note is still on the assignment")
			}
			return
		}
		if step == clearStep && !isLeadStart && !self.isReadyToClear(ctx, view, target, assignment, now) {
			return
		}
		if isUncertain, err := self.typeIntoSession(ctx, assignment.AgentID, assignment.ComputerName, assignment.PaneID, step); isUncertain {
			self.failAssignment(ctx, assignment, "%s may or may not have been given %q; look at it before you give it again: %s", assignment.PaneName, cutMarked(step, 100), errorprefix.ForPerson(err))
			return
		} else if err != nil {
			log.Debugf("cannot type the work for %s yet: %s", assignment.PaneName, err)
			return
		}
		if assignment.GoalText != "" || assignment.InstructionText != "" {
			self.forgetProgress(ctx, assignment.AgentID, target.ComputerName, target.PaneID)
		}
		if step == clearStep && !isLeadStart {
			self.forgetWatches(ctx, assignment.AgentID, target)
		}
		sentCount := assignment.SentStepCount + 1
		if sentCount == len(steps) && assignment.Transfer != nil {
			// The new pane has the note. Stop the old goal before switching the lead.
			if !assignment.Transfer.IsFreshStart {
				source := view.session(assignment.SourceComputerName, assignment.SourcePaneID)
				if source != nil && source.CodingGoalState == computer.CodingGoalStateActive {
					if _, err := self.typeIntoSession(ctx, assignment.AgentID, source.ComputerName, source.PaneID, "/goal clear"); err != nil {
						self.noteToLead(ctx, view, view.projectOf[source], "", fmt.Sprintf("Check the old goal in %s. The new session received the note but stopping the old goal could not be confirmed.", source.SessionName))
					}
				}
			}
			if err := self.finishTransfer(ctx, view, assignment, target); err != nil {
				self.failAssignment(ctx, assignment, "the destination received the work but the transfer could not be recorded: %s", err)
			}
			self.forgetTeamReports(assignment.AgentID)
			return
		}
		if assignment = self.updateAssignment(ctx, assignment, func(assignment *models.CodingAssignment) {
			assignment.SentStepCount = sentCount
			if sentCount == len(steps) {
				sentAt := time.Now()
				assignment.AssignmentStatus, assignment.SentAt = models.CodingAssignmentSent, &sentAt
			}
		}); assignment == nil {
			return
		}
	}
	self.forgetTeamReports(assignment.AgentID)
}

// isReadyToClear says nothing of a session's earlier work is left to do, as for
// one that retires. A change it opened while the work waited fails the work.
func (self *Team) isReadyToClear(ctx context.Context, view *teamView, target *TeamSession, assignment *models.CodingAssignment, now time.Time) bool {
	var open []*models.CodingAssignment
	var questions []*models.CodingQuestion
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if open, err = tx.ListOpenCodingAssignments(); err != nil {
			return err
		}
		questions, err = tx.ListCodingQuestions(assignment.AgentID, "", models.CodingQuestionWaiting, 0)
		return err
	}); err != nil {
		log.Warningf("cannot read whether %s is done: %s", assignment.PaneName, err)
		return false
	}
	// The work on its way to the session is this, and what comes after it.
	open = slices.DeleteFunc(open, func(each *models.CodingAssignment) bool { return isAssignmentTo(each, assignment.AgentID, target) })
	if !isSessionDone(assignment.AgentID, target, open, questions, now) {
		return false
	}
	if changeUrl := self.openChangeOf(ctx, assignment.AgentID, view, target); changeUrl != "" {
		self.failAssignment(ctx, assignment, "%s has opened %s, and is not cleared before that is merged or closed", target.SessionName, changeUrl)
		return false
	}
	return true
}

// forgetWatches takes away what a session asked to be told of: once cleared, it
// no longer knows why.
func (self *Team) forgetWatches(ctx context.Context, agentId string, session *TeamSession) {
	if err := self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
		watches, err := tx.ListCodingWatches(agentId)
		if err != nil {
			return err
		}
		for _, watch := range watches {
			if watch.WatchKind != models.CodingWatchProject && isWatchOf(watch, session) {
				if err := tx.DeleteCodingWatch(agentId, watch.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		log.Warningf("cannot take away what %s waited for: %s", session.SessionName, err)
	}
}
