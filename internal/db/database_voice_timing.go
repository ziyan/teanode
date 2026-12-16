package db

import (
	"fmt"
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// VoiceTimingOperation keeps where the time went in spoken turns, as the
// clients that played them measured it.
type VoiceTimingOperation interface {
	// CreateAgentVoiceTurnTiming keeps one turn's timing, and lets go of
	// the agent's timings older than models.AgentVoiceTurnTimingKeptFor.
	CreateAgentVoiceTurnTiming(timing *models.AgentVoiceTurnTiming) error

	// ListAgentVoiceTurnTimings is the agent's newest timings, newest
	// first, at most limit.
	ListAgentVoiceTurnTimings(agentId string, limit int) ([]*models.AgentVoiceTurnTiming, error)
}

type agentVoiceTurnTimingModel struct {
	ID               string    `gorm:"column:id;primaryKey"`
	AgentID          string    `gorm:"column:agent_id"`
	AgentRunID       string    `gorm:"column:agent_run_id"`
	Surface          string    `gorm:"column:surface"`
	TranscriptWaitMS *int      `gorm:"column:transcript_wait_ms"`
	SendWaitMS       *int      `gorm:"column:send_wait_ms"`
	FirstWordsWaitMS *int      `gorm:"column:first_words_wait_ms"`
	SpeechWaitMS     *int      `gorm:"column:speech_wait_ms"`
	AnswerWaitMS     *int      `gorm:"column:answer_wait_ms"`
	CueWaitMS        *int      `gorm:"column:cue_wait_ms"`
	CreatedAt        time.Time `gorm:"column:created_at"`
}

func (agentVoiceTurnTimingModel) TableName() string { return "agent_voice_turn_timing" }

func (self *agentVoiceTurnTimingModel) toModel() *models.AgentVoiceTurnTiming {
	return &models.AgentVoiceTurnTiming{
		ID: self.ID, AgentID: self.AgentID, AgentRunID: self.AgentRunID, Surface: self.Surface,
		CreatedAt:        self.CreatedAt.In(time.Local),
		TranscriptWaitMS: self.TranscriptWaitMS, SendWaitMS: self.SendWaitMS, FirstWordsWaitMS: self.FirstWordsWaitMS,
		SpeechWaitMS: self.SpeechWaitMS, AnswerWaitMS: self.AnswerWaitMS, CueWaitMS: self.CueWaitMS,
	}
}

// voiceTurnWaitLongestMS bounds a wait a client may report: anything
// longer is a clock gone wrong, or a turn nobody waited through.
const voiceTurnWaitLongestMS = 10 * 60 * 1000

func (self *transaction) CreateAgentVoiceTurnTiming(timing *models.AgentVoiceTurnTiming) error {
	if timing.AgentID == "" {
		return fmt.Errorf("%w: a timing needs its agent", ErrInvalidArguments)
	}
	for _, waitMS := range []*int{timing.TranscriptWaitMS, timing.SendWaitMS, timing.FirstWordsWaitMS, timing.SpeechWaitMS, timing.AnswerWaitMS, timing.CueWaitMS} {
		if waitMS != nil && (*waitMS < 0 || *waitMS > voiceTurnWaitLongestMS) {
			return fmt.Errorf("%w: a wait of %d ms is not one", ErrInvalidArguments, *waitMS)
		}
	}
	now := time.Now()
	model := &agentVoiceTurnTimingModel{
		ID: newID(), AgentID: timing.AgentID, AgentRunID: truncateRunes(timing.AgentRunID, 32), Surface: truncateRunes(timing.Surface, 16),
		TranscriptWaitMS: timing.TranscriptWaitMS, SendWaitMS: timing.SendWaitMS, FirstWordsWaitMS: timing.FirstWordsWaitMS,
		SpeechWaitMS: timing.SpeechWaitMS, AnswerWaitMS: timing.AnswerWaitMS, CueWaitMS: timing.CueWaitMS,
		CreatedAt: now,
	}
	if err := self.tx.Create(model).Error; err != nil {
		return err
	}
	return self.tx.Exec(`DELETE FROM "agent_voice_turn_timing" WHERE "agent_id" = ? AND "created_at" < ?`, timing.AgentID, now.Add(-models.AgentVoiceTurnTimingKeptFor)).Error
}

func (self *transaction) ListAgentVoiceTurnTimings(agentId string, limit int) ([]*models.AgentVoiceTurnTiming, error) {
	if limit <= 0 {
		limit = 100
	}
	var found []*agentVoiceTurnTimingModel
	if err := self.tx.Where(`"agent_id" = ?`, agentId).Order(`"created_at" DESC`).Limit(limit).Find(&found).Error; err != nil {
		return nil, err
	}
	timings := make([]*models.AgentVoiceTurnTiming, 0, len(found))
	for _, model := range found {
		timings = append(timings, model.toModel())
	}
	return timings, nil
}
