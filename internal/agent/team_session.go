package agent

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Sessions that come to a project and leave it. The person opens one without
// saying where, since the project's other sessions say that, and retires one
// once its work is done. The lead is told of both: it deals out the work.

const (
	// projectFoldersMost is how many folders are offered for a new session.
	projectFoldersMost = 12

	// retireQuietAfter is how long a session has written nothing before it
	// counts as done: between two turns it is idle for a moment.
	retireQuietAfter = time.Minute
)

// ProjectFolder is where sessions of a project work, on one computer.
type ProjectFolder struct {
	ComputerName string `json:"computerName"`
	// WorkingDirectory is written from ~ when it is under a home directory.
	WorkingDirectory string `json:"workingDirectory"`
	SessionCount     int    `json:"sessionCount"`
}

// projectFoldersOf are the folders the sessions work in, the most used first.
func projectFoldersOf(sessions []*TeamSession) []*ProjectFolder {
	folders := []*ProjectFolder{}
	for _, session := range sessions {
		directory := homeAsTilde(session.WorkingDirectory)
		if directory == "" {
			continue
		}
		index := slices.IndexFunc(folders, func(each *ProjectFolder) bool {
			return each.ComputerName == session.ComputerName && each.WorkingDirectory == directory
		})
		if index < 0 {
			index = len(folders)
			folders = append(folders, &ProjectFolder{ComputerName: session.ComputerName, WorkingDirectory: directory})
		}
		folders[index].SessionCount++
	}
	slices.SortStableFunc(folders, func(left, right *ProjectFolder) int {
		return cmp.Or(right.SessionCount-left.SessionCount, strings.Compare(left.ComputerName, right.ComputerName), strings.Compare(left.WorkingDirectory, right.WorkingDirectory))
	})
	return folders[:min(len(folders), projectFoldersMost)]
}

// CodingOpen is a session to open for a project.
type CodingOpen struct {
	ProjectID string
	// ComputerName and Directory are where; the project's most used folder
	// when left out.
	ComputerName    string
	Directory       string
	CodingAgentKind string
	// AgentName is what it is called in herdr.
	AgentName             string
	ShouldSkipPermissions bool
	// SenderPaneID is the session that asks for it, if one does: a lead is not
	// told of what it did itself.
	SenderPaneID string
}

// projectNeighbor chooses a pane on the requested computer: the same folder
// first, then the project lead, then the first session there.
func projectNeighbor(sessions []*TeamSession, computerName, directory string) string {
	var neighbor string
	for _, session := range sessions {
		if !strings.EqualFold(session.ComputerName, computerName) {
			continue
		}
		if homeAsTilde(session.WorkingDirectory) == homeAsTilde(directory) {
			return session.PaneID
		}
		if neighbor == "" || session.IsLead {
			neighbor = session.PaneID
		}
	}
	return neighbor
}

// OpenCodingSession opens a tab beside the project's sessions and tells its lead.
func (self *Agent) OpenCodingSession(ctx context.Context, agentId string, open *CodingOpen) (*HerdrSession, error) {
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	project, err := findCodingProject(view.projects, open.ProjectID)
	if err != nil {
		return nil, err
	}
	kind := cmp.Or(strings.TrimSpace(open.CodingAgentKind), computer.CodingAgentKindClaude)
	if kind != computer.CodingAgentKindClaude && kind != computer.CodingAgentKindCodex {
		return nil, teamRefusal("%q is not a coding agent TeaNode opens; say %s or %s", kind, computer.CodingAgentKindClaude, computer.CodingAgentKindCodex)
	}
	sessions := view.sessionsOf(project)
	computerName, directory := strings.TrimSpace(open.ComputerName), homeAsTilde(strings.TrimSpace(open.Directory))
	for _, folder := range projectFoldersOf(sessions) {
		if (computerName == "" || strings.EqualFold(folder.ComputerName, computerName)) && (directory == "" || folder.WorkingDirectory == directory) {
			computerName, directory = folder.ComputerName, folder.WorkingDirectory
			break
		}
	}
	if directory == "" {
		return nil, teamRefusal("say the folder: no session of %s runs to take it from", strings.TrimSpace(project.ProjectName+" "+computerName))
	}
	if computerName == "" {
		computerName = project.LeadComputerName
	}
	attached, err := self.herdrComputer(agentId, computerName)
	if err != nil {
		return nil, err
	}
	besidePaneId := ""
	if attached.HasFeature(computer.FeatureHerdrOpenBeside) {
		besidePaneId = projectNeighbor(sessions, attached.name, directory)
	}
	opened, err := self.OpenHerdrSession(ctx, agentId, attached.name, directory, kind, strings.TrimSpace(open.AgentName), open.ShouldSkipPermissions, besidePaneId)
	if err != nil {
		return nil, err
	}
	self.forgetTeamReports(agentId)
	self.noteToLead(ctx, view, project, open.SenderPaneID, fmt.Sprintf("a new %s session was opened for %s: %s, pane %s, in %s. Unless the person gives it work themselves, it is free for yours",
		codingAgentName(kind), project.ProjectName, opened.ComputerName, opened.PaneID, directory))
	return opened, nil
}

// noteToLead has the lead of a project told something, as soon as it can be:
// kept until then, since a lead that waits for an answer cannot be typed into.
func (self *Agent) noteToLead(ctx context.Context, view *teamView, project *models.CodingProject, senderPaneId, note string) {
	if project == nil {
		return
	}
	lead := leadOf(project, view.sessions)
	if lead == nil {
		return
	}
	if senderPaneId = strings.TrimSpace(senderPaneId); senderPaneId != "" {
		if sender, err := view.find("", senderPaneId); err == nil && sender == lead {
			return
		}
	}
	if err := self.settings.Database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
		_, err := tx.CreateCodingWatch(&models.CodingWatch{AgentID: project.AgentID, WatcherComputerName: lead.ComputerName, WatcherPaneID: lead.PaneID, WatcherCodingSessionID: lead.CodingSessionID,
			WatcherName: lead.SessionName, WatchKind: models.CodingWatchNote, ProjectID: project.ID, TargetName: note, SeenStates: map[string]string{}})
		return err
	}); err != nil {
		log.Warningf("cannot keep a note for the lead of %q: %s", project.ProjectName, err)
	}
}

// RetireCodingSession closes a session once it is done with what it does. Until
// then that can be taken back like any work on its way.
func (self *Agent) RetireCodingSession(ctx context.Context, agentId, computerName, paneId, senderPaneId string) (*models.CodingAssignment, error) {
	view, err := self.viewTeam(ctx, agentId)
	if err != nil {
		return nil, err
	}
	session, err := view.find(computerName, paneId)
	if err != nil {
		return nil, err
	}
	project := view.projectOf[session]
	if session.IsLead {
		return nil, teamRefusal("%s leads %s; make another session its lead first", session.SessionName, project.ProjectName)
	}
	if view.isProgramTooOld(session.ComputerName) {
		return nil, teamRefusal("the program on %s is too old to say whether a session is done; update teanode there and restart it", session.ComputerName)
	}
	retiring := &models.CodingAssignment{AgentID: agentId, ComputerName: session.ComputerName, PaneID: session.PaneID, PaneName: session.SessionName, AssignmentStatus: models.CodingAssignmentWaitingToRetire}
	isNew := false
	var open []*models.CodingAssignment
	var questions []*models.CodingQuestion
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if open, err = tx.ListOpenCodingAssignments(); err != nil {
			return err
		}
		if questions, err = tx.ListCodingQuestions(agentId, "", models.CodingQuestionWaiting, 0); err != nil {
			return err
		}
		for _, each := range open {
			if each.AssignmentStatus == models.CodingAssignmentWaitingToRetire && isAssignmentTo(each, agentId, session) {
				retiring = each
				return nil
			}
		}
		retiring, err = tx.CreateCodingAssignment(retiring)
		isNew = true
		return err
	}); err != nil {
		return nil, err
	}
	if !isNew {
		return retiring, nil
	}
	// One that is done is closed in a moment, and that is told then.
	if !isSessionDone(agentId, session, open, questions, time.Now().Add(retireQuietAfter)) {
		self.noteToLead(ctx, view, project, senderPaneId, fmt.Sprintf("%s (%s, pane %s) retires: it finishes what it does and is closed then. Give it no more work", session.SessionName, session.ComputerName, session.PaneID))
	}
	self.waitGroup.Add(1)
	go func() {
		defer self.waitGroup.Done()
		defer deferutil.Recover()
		self.advanceAssignments(self.ctx, time.Now())
	}()
	return retiring, nil
}

func isAssignmentTo(assignment *models.CodingAssignment, agentId string, session *TeamSession) bool {
	return assignment.AgentID == agentId && assignment.PaneID == session.PaneID && strings.EqualFold(assignment.ComputerName, session.ComputerName)
}

// isSessionDone says a session has nothing left to do: it is idle and has been
// quiet, no goal of it is unmet, nothing it started runs, no work is on its way
// to it, and nobody waits for its handoff note or for an answer it asked for.
func isSessionDone(agentId string, session *TeamSession, open []*models.CodingAssignment, questions []*models.CodingQuestion, now time.Time) bool {
	switch {
	case !session.isReported,
		session.HerdrSessionState != computer.HerdrSessionStateIdle,
		session.CodingGoalState == computer.CodingGoalStateActive,
		session.RunningCommandCount > 0, session.RunningSubagentCount > 0,
		session.LastWrittenAt != nil && now.Sub(*session.LastWrittenAt) < retireQuietAfter:
		return false
	}
	isWaitingWork := func(assignment *models.CodingAssignment) bool {
		if assignment.AssignmentStatus != models.CodingAssignmentWaitingToRetire && isAssignmentTo(assignment, agentId, session) {
			return true
		}
		return assignment.AgentID == agentId && assignment.AssignmentStatus == models.CodingAssignmentWaitingForHandoff &&
			assignment.SourcePaneID == session.PaneID && strings.EqualFold(assignment.SourceComputerName, session.ComputerName)
	}
	isAsker := func(question *models.CodingQuestion) bool {
		return question.AskerPaneID == session.PaneID && strings.EqualFold(question.AskerComputerName, session.ComputerName)
	}
	return !slices.ContainsFunc(open, isWaitingWork) && !slices.ContainsFunc(questions, isAsker)
}

// retireSession closes a session that retires once it is done, and tells its
// lead.
func (self *Agent) retireSession(ctx context.Context, view *teamView, assignment *models.CodingAssignment, open []*models.CodingAssignment, now time.Time) {
	session := view.session(assignment.ComputerName, assignment.PaneID)
	if session == nil {
		// Closed by hand meanwhile, which is what was wanted.
		if view.isAnswering(assignment.ComputerName) && now.Sub(assignment.ModifiedAt) > assignmentGoneAfter {
			self.finishRetiring(ctx, assignment, models.CodingAssignmentRetired, "")
		}
		return
	}
	var questions []*models.CodingQuestion
	if err := self.settings.Database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		questions, err = tx.ListCodingQuestions(assignment.AgentID, "", models.CodingQuestionWaiting, 0)
		return err
	}); err != nil {
		log.Warningf("cannot read whether %s waits for an answer: %s", assignment.PaneName, err)
		return
	}
	if !isSessionDone(assignment.AgentID, session, open, questions, now) {
		return
	}
	// The reports are kept for a while: looked at again before it is closed.
	self.forgetTeamReports(assignment.AgentID)
	again, err := self.viewTeam(ctx, assignment.AgentID)
	if err != nil {
		return
	}
	if session = again.session(assignment.ComputerName, assignment.PaneID); session == nil || !isSessionDone(assignment.AgentID, session, open, questions, now) {
		return
	}
	project := again.projectOf[session]
	if session.IsLead {
		self.finishRetiring(ctx, assignment, models.CodingAssignmentRetireFailed, fmt.Sprintf("it leads %s now", project.ProjectName))
		return
	}
	if _, err := self.CloseHerdrSession(ctx, assignment.AgentID, session.ComputerName, session.PaneID); err != nil {
		self.finishRetiring(ctx, assignment, models.CodingAssignmentRetireFailed, errorprefix.ForPerson(err))
		return
	}
	self.finishRetiring(ctx, assignment, models.CodingAssignmentRetired, "")
	self.forgetProgress(ctx, assignment.AgentID, session.ComputerName, session.PaneID)
	self.forgetTeamReports(assignment.AgentID)
	note := fmt.Sprintf("%s (%s, pane %s) is retired: it was done, and its session is closed", session.SessionName, session.ComputerName, session.PaneID)
	if session.LastAgentText != "" {
		note += ". It last said: " + watchedText(session.LastAgentText)
	}
	self.noteToLead(ctx, again, project, "", note)
}

func (self *Agent) finishRetiring(ctx context.Context, assignment *models.CodingAssignment, status models.CodingAssignmentStatus, failureText string) {
	self.updateAssignment(ctx, assignment, func(assignment *models.CodingAssignment) {
		assignment.AssignmentStatus, assignment.FailureText = status, failureText
	})
}
