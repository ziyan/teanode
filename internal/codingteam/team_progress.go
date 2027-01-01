package codingteam

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// How far a session is with its work, by its own estimate. Nobody else can
// tell, so there is none until the session says so.

// progressCharacters is as long as the status beside the bar may be: it is read
// at a glance, on a phone.
const progressCharacters = 80

// addProgress gives each session what it said last, unless that was another
// conversation in its pane, or was said of other work, under another name.
func (self *teamView) addProgress(progress []*models.CodingProgress) {
	for _, each := range progress {
		for _, session := range self.sessions {
			if !strings.EqualFold(session.ComputerName, each.ComputerName) || session.SessionName != each.SessionName || session.CodingSessionID != each.CodingSessionID {
				continue
			}
			if session.CodingSessionID == "" && session.PaneID != each.PaneID {
				continue
			}
			session.ProgressFraction, session.ProgressText, session.ProgressReportedAt = &each.ProgressFraction, each.ProgressText, &each.ReportedAt
		}
	}
}

// ReportCodingProgress keeps how far a session says it is, or with
// progressFraction nil takes that away.
func (self *Team) ReportCodingProgress(ctx context.Context, agentId, computerName, paneId, codingSessionId string, progressFraction *float64, progressText string) (*TeamSession, error) {
	if progressFraction != nil && (math.IsNaN(*progressFraction) || *progressFraction < 0 || *progressFraction > 1) {
		return nil, teamRefusal("progress is a number from 0 to 1: 0.6 when a little over half is done, 1 when all of it is")
	}
	progressText = strings.Join(strings.Fields(typableText(progressText)), " ")
	switch count := utf8.RuneCountInString(progressText); {
	case progressFraction == nil:
	case count == 0:
		return nil, teamRefusal("say with it, in a few words, what stage the work is at and what it waits for: \"implemented, waiting for the tests\"")
	case count > progressCharacters:
		return nil, teamRefusal("the status is %d characters and may have %d: only what stage the work is at and what it waits for, such as \"implemented, waiting for the tests\"", count, progressCharacters)
	}
	view, err := self.viewTeamForCaller(ctx, agentId, computerName)
	if err != nil {
		return nil, err
	}
	session, err := view.caller(computerName, paneId, codingSessionId)
	if err != nil {
		return nil, err
	}
	session.ProgressFraction, session.ProgressText, session.ProgressReportedAt = nil, "", nil
	project := view.projectOf[session]
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		// What a lead says of its work is said of its project.
		if session.IsLead && project != nil {
			if _, err := tx.UpdateCodingProject(agentId, project.ID, func(project *models.CodingProject) error {
				project.ProgressFraction = progressFraction
				return nil
			}); err != nil {
				return err
			}
		}
		if progressFraction == nil {
			return tx.DeleteCodingProgress(agentId, session.ComputerName, session.PaneID)
		}
		progress, err := tx.SetCodingProgress(&models.CodingProgress{AgentID: agentId, ComputerName: session.ComputerName, PaneID: session.PaneID, CodingSessionID: session.CodingSessionID,
			SessionName: session.SessionName, ProgressFraction: *progressFraction, ProgressText: progressText})
		if err != nil {
			return err
		}
		view.addProgress([]*models.CodingProgress{progress})
		return nil
	}); err != nil {
		return nil, err
	}
	return session, nil
}

// forgetProgress begins a session's progress over, since it was given other
// work.
func (self *Team) forgetProgress(ctx context.Context, agentId, computerName, paneId string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		return tx.DeleteCodingProgress(agentId, computerName, paneId)
	}); err != nil {
		log.Warningf("cannot begin the progress of a coding session over: %s", err)
	}
}
