package db

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/security"
	"gorm.io/gorm/clause"
)

type CodingInboxOperation interface {
	CountWaitingLeadMessages(agentId, projectId string) (int, error)
	CreateLeadMessage(agentId string, entry *models.CodingLeadMessage) error
	ListLeadMessages(agentId, projectId, messageId string, includeTold bool) ([]*models.CodingLeadMessage, error)
	LockLeadInbox(agentId, projectId string) (*models.CodingProject, *time.Time, error)
	MarkLeadMessagesTold(projectId string, entries []*models.CodingLeadMessage, now time.Time) error
	SaveUsageSamples(samples []*models.CodingUsageSample) error
	ListUsageSamples(agentId string) ([]*models.CodingUsageSample, error)
	PruneCodingHistory(now time.Time) error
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

// Serialize typing with a manual fetch and changes of lead.
func (self *transaction) LockLeadInbox(agentId, projectId string) (*models.CodingProject, *time.Time, error) {
	var locked codingProjectModel
	if err := lockRow(self.tx, &locked, projectId); err != nil {
		return nil, nil, err
	}
	if locked.AgentID != agentId {
		return nil, nil, ErrNotFound
	}
	var latest struct{ ToldAt *time.Time }
	err := self.tx.Table("coding_lead_message").Select("max(told_at) AS told_at").Where("project_id = ? AND NOT is_urgent", projectId).Scan(&latest).Error
	return locked.toModel(), latest.ToldAt, err
}

func (self *transaction) MarkLeadMessagesTold(projectId string, entries []*models.CodingLeadMessage, now time.Time) error {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.ProjectID != projectId {
			return ErrInvalidArguments
		}
		ids = append(ids, entry.ID)
		if entry.IsStatusRequest {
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

func (self *transaction) ListUsageSamples(agentId string) ([]*models.CodingUsageSample, error) {
	var samples []*models.CodingUsageSample
	err := self.tx.Table("coding_usage_sample").Where("agent_id = ?", agentId).Order("observed_at").Find(&samples).Error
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
