package codingteam

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// teamRoleWait is how long a starting session waits to be told its part: it is
// worth a moment, not a computer that does not answer.
const teamRoleWait = 5 * time.Second

// Role says to a session that starts in herdr which project it works
// for, whether it leads it or who does, and how it asks, waits and reports.
// Empty when it is in no project.
func (self *Team) Role(ctx context.Context, agentId string, request *RoleRequest) string {
	if request.PaneID == "" {
		return ""
	}
	var projects []*models.CodingProject
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		projects, err = tx.ListCodingProjects(agentId)
		return err
	}); err != nil || len(projects) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, teamRoleWait)
	defer cancel()
	view, err := self.viewTeamForCaller(ctx, agentId, request.ComputerName)
	if err != nil {
		return "I cannot verify this conversation. No team role was assigned."
	}
	if request.SessionID == "" {
		return "I cannot identify this conversation. No team role was assigned."
	}
	paneId := request.PaneID
	// A shared process can supply the conversation id in place of a pane.
	if paneId == request.SessionID {
		paneId = ""
	}
	session, err := view.caller(request.ComputerName, paneId, request.SessionID)
	if err != nil {
		return err.Error()
	}
	project := view.projectOf[session]
	if project == nil {
		return ""
	}
	return teamRoleText(project, leadOf(project, view.sessions), session)
}

func teamRoleText(project *models.CodingProject, lead, session *TeamSession) string {
	var text strings.Builder
	if session == lead {
		fmt.Fprintf(&text, "You lead the project %s (%s) for the person: TeaNode shows its sessions on all computers with `teanode team project %s`, gives them work with `teanode team assign`, and hands work over with `teanode team hand-off`. ",
			project.ProjectName, project.ProjectKey, project.ProjectKey)
		text.WriteString("Run `teanode team watch` once: TeaNode collects reports together and sends questions at once. Run `teanode team inbox` at the start of a step to collect waiting messages. ")
		text.WriteString("The person sees the project at a glance from what you report whenever it moves: `teanode team report \"<how it stands, in one sentence>\" --progress 0.4 --step done=<step> --step in_progress=<step> --next \"<what is next>\"`. ")
	} else {
		fmt.Fprintf(&text, "You work on the project %s (%s). ", project.ProjectName, project.ProjectKey)
		text.WriteString("Send a report with `teanode team tell \"<text>\"`. Keep working without waiting for an answer. ")
		if lead != nil {
			fmt.Fprintf(&text, "Its lead is %s on %s (pane %s). ", lead.SessionName, lead.ComputerName, lead.PaneID)
		}
	}
	switch {
	case project.QuestionAsker == models.CodingQuestionAskerNobody:
		text.WriteString("Do not ask the person: decide, go on, and say in your report what you chose and why. ")
	case project.QuestionAsker == models.CodingQuestionAskerLead && session != lead && lead != nil:
		text.WriteString("Questions for the person go to the lead. ")
	default:
		text.WriteString("A question for the person: `teanode team ask \"<question>\"`, then go on with what does not depend on it; the answer is typed in here. ")
	}
	text.WriteString("With each step finished, say how far you are, from 0 to 1: `teanode team progress 0.4 \"<status>\"`, the status a few words on the stage it is at and what it waits for, such as \"implemented, waiting for the tests\". ")
	text.WriteString("Waiting for another session, a pull or merge request, a GitHub Actions run or a GitLab pipeline: `teanode team watch <session or its page>`, then end the turn. The teanode-team skill says the rest.")
	return text.String()
}
