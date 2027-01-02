package codingteam

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type CodingSender struct {
	Computer        string
	Pane            string
	CodingSessionID string
	Project         string
}

func (self *Team) TellCodingLead(ctx context.Context, agentId string, sender CodingSender, senderName, messageText string, isUrgent bool) (*models.CodingLeadMessage, error) {
	if typableText(messageText) == "" {
		return nil, teamRefusal("give a message for the lead")
	}
	var project *models.CodingProject
	if senderName != "" {
		if strings.TrimSpace(sender.Project) == "" || strings.TrimSpace(senderName) == "" || strings.ContainsAny(senderName, "\r\n") {
			return nil, teamRefusal("give a project and a sender name on one line")
		}
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
			projects, err := tx.ListCodingProjects(agentId)
			if err != nil {
				return err
			}
			project, err = findCodingProject(projects, sender.Project)
			return err
		}); err != nil {
			return nil, err
		}
	} else {
		view, err := self.viewTeamForCaller(ctx, agentId, sender.Computer)
		if err != nil {
			return nil, err
		}
		session, err := view.caller(sender.Computer, sender.Pane, sender.CodingSessionID)
		if err != nil {
			return nil, err
		}
		senderName = session.SessionName
		project = view.projectOf[session]
		if sender.Project != "" {
			project, err = findCodingProject(view.projects, sender.Project)
			if err != nil {
				return nil, err
			}
		}
		if project == nil {
			return nil, teamRefusal("name the project whose lead should hear this")
		}
	}
	entry := &models.CodingLeadMessage{ProjectID: project.ID, SenderName: senderName, MessageText: messageText, IsUrgent: isUrgent, CreatedAt: time.Now()}
	err := self.database.TransactionContext(ctx, func(tx db.Transaction) error { return tx.CreateLeadMessage(agentId, entry) })
	return entry, err
}

func (self *Team) CodingInbox(ctx context.Context, agentId string, sender CodingSender, messageId string, includeTold bool) ([]*models.CodingLeadMessage, error) {
	var entries []*models.CodingLeadMessage
	var callerProject *models.CodingProject
	if messageId == "" && (!includeTold || sender.Project == "") {
		view, err := self.viewTeamForCaller(ctx, agentId, sender.Computer)
		if err != nil {
			return nil, err
		}
		session, err := view.caller(sender.Computer, sender.Pane, sender.CodingSessionID)
		if err != nil {
			return nil, err
		}
		project := view.projectOf[session]
		if project == nil || !session.IsLead {
			return nil, teamRefusal("only the lead can collect waiting messages")
		}
		callerProject = project
		sender.Project = project.ID
	}
	err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		projectId := ""
		if messageId == "" {
			projects, err := tx.ListCodingProjects(agentId)
			if err != nil {
				return err
			}
			project, err := findCodingProject(projects, sender.Project)
			if err != nil {
				return err
			}
			projectId = project.ID
			if !includeTold {
				locked, _, err := tx.LockLeadInbox(agentId, projectId)
				if err != nil {
					return err
				}
				if !sameLead(callerProject, locked) {
					return teamRefusal("the lead changed, check the project again")
				}
			}
		}
		var err error
		entries, err = tx.ListLeadMessages(agentId, projectId, messageId, includeTold || messageId != "")
		if err != nil {
			return err
		}
		if messageId != "" && len(entries) == 0 {
			return teamRefusal("no such message")
		}
		if messageId == "" && !includeTold && len(entries) > 0 {
			return tx.MarkLeadMessagesTold(projectId, entries, time.Now())
		}
		return nil
	})
	return entries, err
}

func sameLead(first, second *models.CodingProject) bool {
	return first.LeadComputerName == second.LeadComputerName && first.LeadPaneID == second.LeadPaneID && first.LeadCodingSessionID == second.LeadCodingSessionID
}

func dueMessages(entries []*models.CodingLeadMessage, minutes int, lastToldAt *time.Time, now time.Time) []*models.CodingLeadMessage {
	var batch []*models.CodingLeadMessage
	for index, entry := range entries {
		if entry.IsUrgent {
			if minutes == 0 {
				return entries[index : index+1]
			}
			batch = append(batch, entry)
		}
	}
	if minutes == 0 && len(entries) > 0 {
		return entries[:1]
	}
	if len(batch) > 0 {
		for _, entry := range entries {
			if !entry.IsUrgent {
				batch = append(batch, entry)
			}
		}
		return batch
	}
	if lastToldAt != nil && now.Sub(*lastToldAt) < time.Duration(minutes)*time.Minute {
		return nil
	}
	return entries
}

func leadMessageText(entries []*models.CodingLeadMessage, now time.Time) string {
	var lines strings.Builder
	if len(entries) == 1 && now.Sub(entries[0].CreatedAt) <= time.Minute && entries[0].SenderName == "TeaNode" && len([]rune(entries[0].MessageText)) <= 400 {
		return leadOpening + " " + entries[0].MessageText
	}
	lines.WriteString(leadOpening)
	for _, entry := range entries {
		characters := []rune(entry.MessageText)
		fmt.Fprintf(&lines, "\n- %s", entry.SenderName)
		if age := now.Sub(entry.CreatedAt); age > time.Minute {
			fmt.Fprintf(&lines, ", %d min ago", age/time.Minute)
		}
		lines.WriteString(": ")
		if len(characters) > 400 {
			fmt.Fprintf(&lines, "%s… (%d characters, read all with teanode team inbox %s)", string(characters[:400]), len(characters), entry.ID)
		} else {
			lines.WriteString(entry.MessageText)
		}
	}
	return lines.String()
}

func (self *Team) deliverLeadMessages(ctx context.Context, project *models.CodingProject, lead *TeamSession, now time.Time) {
	if lead == nil || lead.HerdrSessionState == computer.HerdrSessionStateAsking {
		return
	}
	for {
		var batch []*models.CodingLeadMessage
		hasMore := false
		err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
			locked, lastToldAt, err := tx.LockLeadInbox(project.AgentID, project.ID)
			if err != nil || !sameLead(project, locked) {
				return err
			}
			entries, err := tx.ListLeadMessages(project.AgentID, project.ID, "", false)
			if err != nil {
				return err
			}
			batch = dueMessages(entries, locked.LeadMessageMinutes, lastToldAt, now)
			hasMore = locked.LeadMessageMinutes == 0 && len(entries) > 1
			return nil
		})
		if err != nil {
			log.Debugf("cannot read messages for the project lead: %s", err)
			return
		}
		if len(batch) == 0 {
			return
		}
		isUncertain, err := self.typeIntoSession(ctx, project.AgentID, lead.ComputerName, lead.PaneID, leadMessageText(batch, now))
		if err != nil && !isUncertain {
			log.Debugf("cannot deliver messages to the project lead yet: %s", err)
			return
		}
		if err := self.database.TransactionContext(context.WithoutCancel(ctx), func(tx db.Transaction) error {
			return tx.MarkLeadMessagesTold(project.ID, batch, now)
		}); err != nil {
			log.Warningf("cannot record delivery to the project lead: %s", err)
			return
		}
		if !hasMore {
			return
		}
	}
}

func (self *Team) IsCodingLead(ctx context.Context, agentId, computerName, paneId string) (bool, error) {
	var isLead bool
	err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		isLead, err = tx.IsCodingLead(agentId, computerName, paneId)
		return err
	})
	return isLead, err
}
