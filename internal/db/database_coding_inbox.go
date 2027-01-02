package db

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/security"
	"gorm.io/gorm/clause"
)

type CodingInboxOperation interface {
	ListCodingReady(agentId, projectId string) ([]*models.CodingReady, error)
	SaveCodingReady(entry *models.CodingReady) error
	DeleteCodingReady(entry *models.CodingReady) error
	TransferCodingSession(agentId string, assignment *models.CodingAssignment, source, target models.CodingPlace) error
	IsCodingLead(agentId, computerName, paneId string) (bool, error)
	CountWaitingLeadMessages(agentId, projectId string) (int, error)
	CreateLeadMessage(agentId string, entry *models.CodingLeadMessage) error
	ListLeadMessages(agentId, projectId, messageId string, includeTold bool) ([]*models.CodingLeadMessage, error)
	LockLeadInbox(agentId, projectId string) (*models.CodingProject, *time.Time, error)
	MarkLeadMessagesTold(projectId string, entries []*models.CodingLeadMessage, now time.Time) error
	SaveUsageSamples(samples []*models.CodingUsageSample) error
	ListUsageSamples(agentId, accountKey string, since time.Time) ([]*models.CodingUsageSample, error)
	PruneCodingHistory(now time.Time) error
}

func (self *transaction) IsCodingLead(agentId, computerName, paneId string) (bool, error) {
	var isLead bool
	err := self.tx.Raw(`SELECT EXISTS (SELECT 1 FROM coding_project
        WHERE agent_id = ? AND lower(lead_computer_name) = lower(?) AND lead_pane_id = ? AND lead_pane_id <> '')`,
		agentId, computerName, paneId).Scan(&isLead).Error
	return isLead, err
}

func (self *transaction) CreateLeadMessage(agentId string, entry *models.CodingLeadMessage) error {
	project, err := self.GetCodingProject(agentId, entry.ProjectID)
	if err != nil {
		return err
	}
	if project == nil {
		return ErrNotFound
	}
	entry.ID = security.NewULID()
	return self.tx.Table("coding_lead_message").Clauses(clause.OnConflict{DoNothing: true}).Create(entry).Error
}

func (self *transaction) ListLeadMessages(agentId, projectId, messageId string, includeTold bool) ([]*models.CodingLeadMessage, error) {
	query := self.tx.Table("coding_lead_message").Where("project_id IN (SELECT id FROM coding_project WHERE agent_id = ?)", agentId)
	if projectId != "" {
		query = query.Where("project_id = ?", projectId)
	}
	if messageId != "" {
		query = query.Where("id = ?", messageId)
	}
	if !includeTold {
		query = query.Where("told_at IS NULL")
	}
	entries := []*models.CodingLeadMessage{}
	err := query.Order("created_at, id").Find(&entries).Error
	return entries, err
}

// Read the lead and interval together before releasing the lock to type.
func (self *transaction) LockLeadInbox(agentId, projectId string) (*models.CodingProject, *time.Time, error) {
	var locked codingProjectModel
	if err := lockRow(self.tx, &locked, projectId); err != nil {
		return nil, nil, err
	}
	if locked.AgentID != agentId {
		return nil, nil, ErrNotFound
	}
	var latest struct{ ToldAt *time.Time }
	err := self.tx.Table("coding_lead_message").Select("max(told_at) AS told_at").Where("project_id = ?", projectId).Scan(&latest).Error
	return locked.toModel(), latest.ToldAt, err
}

func (self *transaction) MarkLeadMessagesTold(projectId string, entries []*models.CodingLeadMessage, now time.Time) error {
	ids := make([]string, 0, len(entries))
	hasStatusRequest := false
	for _, entry := range entries {
		if entry.ProjectID != projectId {
			return ErrInvalidArguments
		}
		ids = append(ids, entry.ID)
		hasStatusRequest = hasStatusRequest || entry.IsStatusRequest
	}
	if hasStatusRequest {
		// Match the project then inbox lock order of a manual collection.
		var locked codingProjectModel
		if err := lockRow(self.tx, &locked, projectId); err != nil {
			return err
		}
		updated := self.tx.Table("coding_lead_message").Where("project_id = ? AND id IN ? AND told_at IS NULL AND is_status_request", projectId, ids).Update("told_at", now)
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected > 0 {
			if err := self.tx.Table("coding_project").Where("id = ?", projectId).Update("status_asked_at", now).Error; err != nil {
				return err
			}
		}
	}
	return self.tx.Table("coding_lead_message").Where("project_id = ? AND id IN ? AND told_at IS NULL", projectId, ids).Update("told_at", now).Error
}

func (self *transaction) SaveUsageSamples(samples []*models.CodingUsageSample) error {
	if len(samples) == 0 {
		return nil
	}
	return self.tx.Table("coding_usage_sample").Clauses(clause.OnConflict{DoNothing: true}).Create(&samples).Error
}

func (self *transaction) ListUsageSamples(agentId, accountKey string, since time.Time) ([]*models.CodingUsageSample, error) {
	var samples []*models.CodingUsageSample
	query := self.tx.Table("coding_usage_sample").Where("agent_id = ? AND observed_at >= ?", agentId, since)
	if accountKey != "" {
		query = query.Where("account_key = ?", accountKey)
	}
	err := query.Order("observed_at").Find(&samples).Error
	return samples, err
}

func (self *transaction) PruneCodingHistory(now time.Time) error {
	if err := self.tx.Exec("DELETE FROM coding_lead_message WHERE told_at < ?", now.Add(-14*24*time.Hour)).Error; err != nil {
		return err
	}
	return self.tx.Exec("DELETE FROM coding_usage_sample WHERE observed_at < ?", now.Add(-15*24*time.Hour)).Error
}

func (self *transaction) CountWaitingLeadMessages(agentId, projectId string) (int, error) {
	var waitingCount int64
	err := self.tx.Table("coding_lead_message").Where("project_id = ? AND told_at IS NULL AND project_id IN (SELECT id FROM coding_project WHERE agent_id = ?)", projectId, agentId).Count(&waitingCount).Error
	return int(waitingCount), err
}

// Keep pending deliveries attached to the conversation taking over.
func (self *transaction) TransferCodingSession(agentId string, assignment *models.CodingAssignment, source, target models.CodingPlace) error {
	if err := self.tx.Exec(`UPDATE coding_watch SET watcher_computer_name=?, watcher_pane_id=?, watcher_coding_session_id=?, watcher_name=?
        WHERE agent_id=? AND watcher_computer_name=? AND watcher_pane_id=? AND watcher_coding_session_id IN ('',?)`,
		target.ComputerName, target.PaneID, target.SessionID, target.SessionName, agentId, source.ComputerName, source.PaneID, source.SessionID).Error; err != nil {
		return err
	}
	if err := self.tx.Exec(`UPDATE coding_question SET asker_computer_name=?, asker_pane_id=?, asker_coding_session_id=?, asker_name=?
        WHERE agent_id=? AND asker_computer_name=? AND asker_pane_id=? AND asker_coding_session_id IN ('',?) AND delivered_at IS NULL`,
		target.ComputerName, target.PaneID, target.SessionID, target.SessionName, agentId, source.ComputerName, source.PaneID, source.SessionID).Error; err != nil {
		return err
	}
	if err := self.tx.Exec(`UPDATE coding_ready SET computer_name=?, pane_id=?, coding_session_id=?
        WHERE agent_id=? AND computer_name=? AND pane_id=? AND coding_session_id=?`,
		target.ComputerName, target.PaneID, target.SessionID, agentId, source.ComputerName, source.PaneID, source.SessionID).Error; err != nil {
		return err
	}
	if source.ComputerName == target.ComputerName && source.PaneID == target.PaneID {
		return nil
	}
	return self.tx.Exec(`UPDATE coding_assignment SET computer_name=?, pane_id=?, pane_name=?
        WHERE agent_id=? AND computer_name=? AND pane_id=? AND id<>? AND assignment_status IN ('waiting_for_idle','waiting_for_handoff')`,
		target.ComputerName, target.PaneID, target.SessionName, agentId, source.ComputerName, source.PaneID, assignment.ID).Error
}

func (self *transaction) ListCodingReady(agentId, projectId string) ([]*models.CodingReady, error) {
	query := self.tx.Table("coding_ready")
	if agentId != "" {
		query = query.Where("agent_id=?", agentId)
	}
	if projectId != "" {
		query = query.Where("project_id=?", projectId)
	}
	var found []*models.CodingReady
	err := query.Find(&found).Error
	return found, err
}

func (self *transaction) SaveCodingReady(entry *models.CodingReady) error {
	saved := self.tx.Table("coding_ready").Clauses(clause.OnConflict{Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "coding_ready.project_id=excluded.project_id AND coding_ready.computer_name=excluded.computer_name AND coding_ready.coding_session_id=excluded.coding_session_id"}}}, Columns: []clause.Column{{Name: "agent_id"}, {Name: "change_url"}}, DoUpdates: clause.AssignmentColumns([]string{"proof_text", "head_commit", "ready_state", "inbox_id"})}).Create(entry)
	if saved.Error == nil && saved.RowsAffected == 0 {
		return ErrInvalidArguments
	}
	return saved.Error
}

func (self *transaction) DeleteCodingReady(entry *models.CodingReady) error {
	if entry.InboxID != "" {
		if err := self.tx.Exec("DELETE FROM coding_lead_message WHERE project_id=? AND id=? AND told_at IS NULL", entry.ProjectID, entry.InboxID).Error; err != nil {
			return err
		}
	}
	return self.tx.Exec("DELETE FROM coding_ready WHERE agent_id=? AND project_id=? AND change_url=? AND head_commit=?", entry.AgentID, entry.ProjectID, entry.ChangeURL, entry.HeadCommit).Error
}
