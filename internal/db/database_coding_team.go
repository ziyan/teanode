package db

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm/clause"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/security"
)

// CodingTeamOperation keeps the person's coding projects, the questions their
// sessions ask, the work on its way into a session, and the permission prompts
// TeaNode answered by itself.
type CodingTeamOperation interface {
	CodingInboxOperation
	// ListCodingProjects is the agent's projects, the most important first.
	ListCodingProjects(agentId string) ([]*models.CodingProject, error)
	// ListCodingProjectsToTend is every project, of any agent, that asks for
	// something on a clock: status updates, or a lead kept running.
	ListCodingProjectsToTend() ([]CodingProjectToTend, error)
	GetCodingProject(agentId, projectId string) (*models.CodingProject, error)
	CreateCodingProject(project *models.CodingProject) (*models.CodingProject, error)
	// UpdateCodingProject changes one under a lock on its row.
	UpdateCodingProject(agentId, projectId string, modify func(*models.CodingProject) error) (*models.CodingProject, error)
	DeleteCodingProject(agentId, projectId string) error

	// CreateCodingProjectSample keeps how a project stands, and forgets what is
	// older than a project may be looked back at.
	CreateCodingProjectSample(sample *models.CodingProjectSample) error
	// ListCodingProjectSamples is a project's samples since a moment, the
	// oldest first.
	ListCodingProjectSamples(projectId string, since time.Time) ([]*models.CodingProjectSample, error)
	// GetCodingProjectSampleAt is how a project stood at a moment: the last
	// sample until then or else the first after it, nil when there is none.
	GetCodingProjectSampleAt(projectId string, at time.Time) (*models.CodingProjectSample, error)

	// CreateCodingQuestion keeps a question under the project's next number.
	CreateCodingQuestion(question *models.CodingQuestion) (*models.CodingQuestion, error)
	GetCodingQuestion(agentId, questionId string) (*models.CodingQuestion, error)
	UpdateCodingQuestion(agentId, questionId string, modify func(*models.CodingQuestion) error) (*models.CodingQuestion, error)
	// ListCodingQuestions is the agent's questions in a status, of one project
	// or, with projectId empty, of all. Waiting ones come in the order they
	// are shown: urgent first, then those not put off, then the oldest.
	// Others come newest first. most of 0 is all.
	ListCodingQuestions(agentId, projectId string, status models.CodingQuestionStatus, most int) ([]*models.CodingQuestion, error)
	// ListUndeliveredCodingQuestions is every answer, of any agent, given since
	// a moment and not yet typed into a session.
	ListUndeliveredCodingQuestions(since time.Time) ([]*models.CodingQuestion, error)

	CreateCodingAssignment(assignment *models.CodingAssignment) (*models.CodingAssignment, error)
	GetCodingAssignment(agentId, assignmentId string) (*models.CodingAssignment, error)
	UpdateCodingAssignment(agentId, assignmentId string, modify func(*models.CodingAssignment) error) (*models.CodingAssignment, error)
	// ListCodingAssignments is the agent's assignments made since a moment and
	// every one still on its way, the oldest first.
	ListCodingAssignments(agentId string, since time.Time) ([]*models.CodingAssignment, error)
	// ListOpenCodingAssignments is every assignment, of any agent, still on its
	// way, the oldest first.
	ListOpenCodingAssignments() ([]*models.CodingAssignment, error)
	ListUnidentifiedCodingTransfers() ([]*models.CodingAssignment, error)

	CreateCodingWatch(watch *models.CodingWatch) (*models.CodingWatch, error)
	// UpdateCodingWatch changes one under a lock on its row; ErrNotFound when
	// it was taken away meanwhile.
	UpdateCodingWatch(agentId, watchId string, modify func(*models.CodingWatch) error) (*models.CodingWatch, error)
	DeleteCodingWatch(agentId, watchId string) error
	ListCodingProjectOwners() ([]CodingProjectOwner, error)
	// ListCodingWatches is the agent's watches, or with agentId empty every
	// one there is, the oldest first.
	ListCodingWatches(agentId string) ([]*models.CodingWatch, error)

	// SetCodingProgress keeps what a session says of its progress, in the
	// place of what it said before.
	SetCodingProgress(progress *models.CodingProgress) (*models.CodingProgress, error)
	// DeleteCodingProgress forgets that of the session in a pane.
	DeleteCodingProgress(agentId, computerName, paneId string) error
	ListCodingProgress(agentId string) ([]*models.CodingProgress, error)

	CreateCodingPrompt(prompt *models.CodingPrompt) (*models.CodingPrompt, error)
	// ListCodingPrompts is a page of the prompts answered for a project, the
	// newest first, and how many there are.
	ListCodingPrompts(agentId, projectId string, limit, offset int) ([]*models.CodingPrompt, int, error)
}

type codingProjectModel struct {
	AllowedAccountKeys            pq.StringArray `gorm:"type:text[]"`
	DismissedSuggestions          pq.StringArray `gorm:"type:text[]"`
	ID                            string         `gorm:"column:id;primaryKey"`
	AgentID                       string         `gorm:"column:agent_id"`
	ProjectName                   string         `gorm:"column:project_name"`
	ProjectKey                    string         `gorm:"column:project_key"`
	SessionMatches                pq.StringArray `gorm:"column:session_matches;type:text[]"`
	LeadComputerName              string         `gorm:"column:lead_computer_name"`
	LeadPaneID                    string         `gorm:"column:lead_pane_id"`
	LeadCodingSessionID           string         `gorm:"column:lead_coding_session_id"`
	LeadWorkingDirectory          string         `gorm:"column:lead_working_directory"`
	LeadCodingAgentKind           string         `gorm:"column:lead_coding_agent_kind"`
	IsLeadKeptRunning             bool           `gorm:"column:is_lead_kept_running"`
	LeadMissingSince              *time.Time     `gorm:"column:lead_missing_since"`
	SortOrder                     int            `gorm:"column:sort_order"`
	QuestionAsker                 string         `gorm:"column:question_asker"`
	QuestionsShownMost            int            `gorm:"column:questions_shown_most"`
	LastQuestionNumber            int            `gorm:"column:last_question_number"`
	CommonQuestions               pq.StringArray `gorm:"column:common_questions;type:text[]"`
	LeadMessageMinutes            int            `gorm:"column:lead_message_minutes"`
	StatusUpdateMinutes           int            `gorm:"column:status_update_minutes"`
	StatusAskedAt                 *time.Time     `gorm:"column:status_asked_at"`
	StatusPostedAt                *time.Time     `gorm:"column:status_posted_at"`
	CommandPromptPolicy           string         `gorm:"column:command_prompt_policy"`
	IsAskingBeforeDelete          bool           `gorm:"column:is_asking_before_delete"`
	IsAskingBeforeSudoOrForcePush bool           `gorm:"column:is_asking_before_sudo_or_force_push"`
	FactRows                      []byte         `gorm:"column:fact_rows;type:jsonb"`
	FactsPublishedAt              *time.Time     `gorm:"column:facts_published_at"`
	ProgressFraction              *float64       `gorm:"column:progress_fraction"`
	HeadlineText                  string         `gorm:"column:headline_text"`
	ProjectSteps                  []byte         `gorm:"column:project_steps;type:jsonb"`
	NextText                      string         `gorm:"column:next_text"`
	PictureAttachmentID           string         `gorm:"column:picture_attachment_id"`
	UploadingPictureAttachmentID  string         `gorm:"column:uploading_picture_attachment_id"`
	ReportedAt                    *time.Time     `gorm:"column:reported_at"`
	LastLookedAt                  *time.Time     `gorm:"column:last_looked_at"`
	CreatedAt                     time.Time      `gorm:"column:created_at"`
	ModifiedAt                    time.Time      `gorm:"column:modified_at"`
}

func (codingProjectModel) TableName() string { return "coding_project" }

func (self *codingProjectModel) toModel() *models.CodingProject {
	return &models.CodingProject{
		AllowedAccountKeys: self.AllowedAccountKeys, DismissedSuggestions: self.DismissedSuggestions,
		ID:                            self.ID,
		AgentID:                       self.AgentID,
		ProjectName:                   self.ProjectName,
		ProjectKey:                    self.ProjectKey,
		SessionMatches:                append([]string{}, self.SessionMatches...),
		LeadComputerName:              self.LeadComputerName,
		LeadPaneID:                    self.LeadPaneID,
		LeadCodingSessionID:           self.LeadCodingSessionID,
		LeadWorkingDirectory:          self.LeadWorkingDirectory,
		LeadCodingAgentKind:           self.LeadCodingAgentKind,
		IsLeadKeptRunning:             self.IsLeadKeptRunning,
		LeadMissingSince:              inLocal(self.LeadMissingSince),
		SortOrder:                     self.SortOrder,
		QuestionAsker:                 models.CodingQuestionAsker(self.QuestionAsker),
		QuestionsShownMost:            self.QuestionsShownMost,
		LastQuestionNumber:            self.LastQuestionNumber,
		CommonQuestions:               append([]string{}, self.CommonQuestions...),
		LeadMessageMinutes:            self.LeadMessageMinutes,
		StatusUpdateMinutes:           self.StatusUpdateMinutes,
		StatusAskedAt:                 inLocal(self.StatusAskedAt),
		StatusPostedAt:                inLocal(self.StatusPostedAt),
		CommandPromptPolicy:           models.CodingCommandPromptPolicy(self.CommandPromptPolicy),
		IsAskingBeforeDelete:          self.IsAskingBeforeDelete,
		IsAskingBeforeSudoOrForcePush: self.IsAskingBeforeSudoOrForcePush,
		FactRows:                      factRowsOf(self.FactRows),
		FactsPublishedAt:              inLocal(self.FactsPublishedAt),
		ProgressFraction:              self.ProgressFraction,
		HeadlineText:                  self.HeadlineText,
		ProjectSteps:                  projectStepsOf(self.ProjectSteps),
		NextText:                      self.NextText,
		PictureAttachmentID:           self.PictureAttachmentID,
		UploadingPictureAttachmentID:  self.UploadingPictureAttachmentID,
		ReportedAt:                    inLocal(self.ReportedAt),
		LastLookedAt:                  inLocal(self.LastLookedAt),
		CreatedAt:                     self.CreatedAt.In(time.Local),
		ModifiedAt:                    self.ModifiedAt.In(time.Local),
	}
}

func codingProjectModelOf(value *models.CodingProject) *codingProjectModel {
	return &codingProjectModel{
		AllowedAccountKeys: value.AllowedAccountKeys, DismissedSuggestions: value.DismissedSuggestions,
		ID:                            value.ID,
		AgentID:                       value.AgentID,
		ProjectName:                   value.ProjectName,
		ProjectKey:                    value.ProjectKey,
		SessionMatches:                pq.StringArray(append([]string{}, value.SessionMatches...)),
		LeadComputerName:              value.LeadComputerName,
		LeadPaneID:                    value.LeadPaneID,
		LeadCodingSessionID:           value.LeadCodingSessionID,
		LeadWorkingDirectory:          value.LeadWorkingDirectory,
		LeadCodingAgentKind:           value.LeadCodingAgentKind,
		IsLeadKeptRunning:             value.IsLeadKeptRunning,
		LeadMissingSince:              value.LeadMissingSince,
		SortOrder:                     value.SortOrder,
		QuestionAsker:                 string(value.QuestionAsker),
		QuestionsShownMost:            value.QuestionsShownMost,
		LastQuestionNumber:            value.LastQuestionNumber,
		CommonQuestions:               pq.StringArray(append([]string{}, value.CommonQuestions...)),
		LeadMessageMinutes:            value.LeadMessageMinutes,
		StatusUpdateMinutes:           value.StatusUpdateMinutes,
		StatusAskedAt:                 value.StatusAskedAt,
		StatusPostedAt:                value.StatusPostedAt,
		CommandPromptPolicy:           string(value.CommandPromptPolicy),
		IsAskingBeforeDelete:          value.IsAskingBeforeDelete,
		IsAskingBeforeSudoOrForcePush: value.IsAskingBeforeSudoOrForcePush,
		FactRows:                      factRowsJson(value.FactRows),
		FactsPublishedAt:              value.FactsPublishedAt,
		ProgressFraction:              value.ProgressFraction,
		HeadlineText:                  value.HeadlineText,
		ProjectSteps:                  projectStepsJson(value.ProjectSteps),
		NextText:                      value.NextText,
		PictureAttachmentID:           value.PictureAttachmentID,
		UploadingPictureAttachmentID:  value.UploadingPictureAttachmentID,
		ReportedAt:                    value.ReportedAt,
		LastLookedAt:                  value.LastLookedAt,
		CreatedAt:                     value.CreatedAt,
		ModifiedAt:                    value.ModifiedAt,
	}
}

type codingQuestionModel struct {
	ID                   string         `gorm:"column:id;primaryKey"`
	AgentID              string         `gorm:"column:agent_id"`
	ProjectID            string         `gorm:"column:project_id"`
	QuestionNumber       int            `gorm:"column:question_number"`
	QuestionText         string         `gorm:"column:question_text"`
	QuestionDetail       string         `gorm:"column:question_detail"`
	SuggestedAnswer      string         `gorm:"column:suggested_answer"`
	AnswerOptions        pq.StringArray `gorm:"column:answer_options;type:text[]"`
	IsUrgent             bool           `gorm:"column:is_urgent"`
	AskerName            string         `gorm:"column:asker_name"`
	AskerComputerName    string         `gorm:"column:asker_computer_name"`
	AskerPaneID          string         `gorm:"column:asker_pane_id"`
	AskerCodingSessionID string         `gorm:"column:asker_coding_session_id"`
	QuestionStatus       string         `gorm:"column:question_status"`
	PostponedAt          *time.Time     `gorm:"column:postponed_at"`
	NotifiedAt           *time.Time     `gorm:"column:notified_at"`
	AnswerText           string         `gorm:"column:answer_text"`
	AnsweredAt           *time.Time     `gorm:"column:answered_at"`
	AnsweredFrom         string         `gorm:"column:answered_from"`
	DeliveredAt          *time.Time     `gorm:"column:delivered_at"`
	DeliveryError        string         `gorm:"column:delivery_error"`
	CreatedAt            time.Time      `gorm:"column:created_at"`
	ModifiedAt           time.Time      `gorm:"column:modified_at"`
}

func (codingQuestionModel) TableName() string { return "coding_question" }

func (self *codingQuestionModel) toModel() *models.CodingQuestion {
	return &models.CodingQuestion{
		ID:                   self.ID,
		AgentID:              self.AgentID,
		ProjectID:            self.ProjectID,
		QuestionNumber:       self.QuestionNumber,
		QuestionText:         self.QuestionText,
		QuestionDetail:       self.QuestionDetail,
		SuggestedAnswer:      self.SuggestedAnswer,
		AnswerOptions:        append([]string{}, self.AnswerOptions...),
		IsUrgent:             self.IsUrgent,
		AskerName:            self.AskerName,
		AskerComputerName:    self.AskerComputerName,
		AskerPaneID:          self.AskerPaneID,
		AskerCodingSessionID: self.AskerCodingSessionID,
		QuestionStatus:       models.CodingQuestionStatus(self.QuestionStatus),
		PostponedAt:          inLocal(self.PostponedAt),
		NotifiedAt:           inLocal(self.NotifiedAt),
		AnswerText:           self.AnswerText,
		AnsweredAt:           inLocal(self.AnsweredAt),
		AnsweredFrom:         self.AnsweredFrom,
		DeliveredAt:          inLocal(self.DeliveredAt),
		DeliveryError:        self.DeliveryError,
		CreatedAt:            self.CreatedAt.In(time.Local),
		ModifiedAt:           self.ModifiedAt.In(time.Local),
	}
}

func codingQuestionModelOf(value *models.CodingQuestion) *codingQuestionModel {
	return &codingQuestionModel{
		ID:                   value.ID,
		AgentID:              value.AgentID,
		ProjectID:            value.ProjectID,
		QuestionNumber:       value.QuestionNumber,
		QuestionText:         value.QuestionText,
		QuestionDetail:       value.QuestionDetail,
		SuggestedAnswer:      value.SuggestedAnswer,
		AnswerOptions:        pq.StringArray(append([]string{}, value.AnswerOptions...)),
		IsUrgent:             value.IsUrgent,
		AskerName:            value.AskerName,
		AskerComputerName:    value.AskerComputerName,
		AskerPaneID:          value.AskerPaneID,
		AskerCodingSessionID: value.AskerCodingSessionID,
		QuestionStatus:       string(value.QuestionStatus),
		PostponedAt:          value.PostponedAt,
		NotifiedAt:           value.NotifiedAt,
		AnswerText:           value.AnswerText,
		AnsweredAt:           value.AnsweredAt,
		AnsweredFrom:         value.AnsweredFrom,
		DeliveredAt:          value.DeliveredAt,
		DeliveryError:        value.DeliveryError,
		CreatedAt:            value.CreatedAt,
		ModifiedAt:           value.ModifiedAt,
	}
}

type codingAssignmentModel struct {
	Transfer           *models.CodingTransfer `gorm:"column:transfer;serializer:json;type:jsonb"`
	ID                 string                 `gorm:"column:id;primaryKey"`
	AgentID            string                 `gorm:"column:agent_id"`
	ComputerName       string                 `gorm:"column:computer_name"`
	PaneID             string                 `gorm:"column:pane_id"`
	PaneName           string                 `gorm:"column:pane_name"`
	TaskName           string                 `gorm:"column:task_name"`
	GoalText           string                 `gorm:"column:goal_text"`
	InstructionText    string                 `gorm:"column:instruction_text"`
	IsGoalCleared      bool                   `gorm:"column:is_goal_cleared"`
	CodingWorkStart    string                 `gorm:"column:coding_work_start"`
	SourceComputerName string                 `gorm:"column:source_computer_name"`
	SourcePaneID       string                 `gorm:"column:source_pane_id"`
	SourcePaneName     string                 `gorm:"column:source_pane_name"`
	HandoffAskedAt     *time.Time             `gorm:"column:handoff_asked_at"`
	AssignmentStatus   string                 `gorm:"column:assignment_status"`
	SentStepCount      int                    `gorm:"column:sent_step_count"`
	FailureText        string                 `gorm:"column:failure_text"`
	CreatedAt          time.Time              `gorm:"column:created_at"`
	ModifiedAt         time.Time              `gorm:"column:modified_at"`
	SentAt             *time.Time             `gorm:"column:sent_at"`
}

func (codingAssignmentModel) TableName() string { return "coding_assignment" }

func (self *codingAssignmentModel) toModel() *models.CodingAssignment {
	return &models.CodingAssignment{Transfer: self.Transfer,
		ID:                 self.ID,
		AgentID:            self.AgentID,
		ComputerName:       self.ComputerName,
		PaneID:             self.PaneID,
		PaneName:           self.PaneName,
		TaskName:           self.TaskName,
		GoalText:           self.GoalText,
		InstructionText:    self.InstructionText,
		IsGoalCleared:      self.IsGoalCleared,
		CodingWorkStart:    models.CodingWorkStart(self.CodingWorkStart),
		SourceComputerName: self.SourceComputerName,
		SourcePaneID:       self.SourcePaneID,
		SourcePaneName:     self.SourcePaneName,
		HandoffAskedAt:     inLocal(self.HandoffAskedAt),
		AssignmentStatus:   models.CodingAssignmentStatus(self.AssignmentStatus),
		SentStepCount:      self.SentStepCount,
		FailureText:        self.FailureText,
		CreatedAt:          self.CreatedAt.In(time.Local),
		ModifiedAt:         self.ModifiedAt.In(time.Local),
		SentAt:             inLocal(self.SentAt),
	}
}

func codingAssignmentModelOf(value *models.CodingAssignment) *codingAssignmentModel {
	return &codingAssignmentModel{Transfer: value.Transfer,
		ID:                 value.ID,
		AgentID:            value.AgentID,
		ComputerName:       value.ComputerName,
		PaneID:             value.PaneID,
		PaneName:           value.PaneName,
		TaskName:           value.TaskName,
		GoalText:           value.GoalText,
		InstructionText:    value.InstructionText,
		IsGoalCleared:      value.IsGoalCleared,
		CodingWorkStart:    string(value.CodingWorkStart),
		SourceComputerName: value.SourceComputerName,
		SourcePaneID:       value.SourcePaneID,
		SourcePaneName:     value.SourcePaneName,
		HandoffAskedAt:     value.HandoffAskedAt,
		AssignmentStatus:   string(value.AssignmentStatus),
		SentStepCount:      value.SentStepCount,
		FailureText:        value.FailureText,
		CreatedAt:          value.CreatedAt,
		ModifiedAt:         value.ModifiedAt,
		SentAt:             value.SentAt,
	}
}

type codingPromptModel struct {
	ID           string    `gorm:"column:id;primaryKey"`
	AgentID      string    `gorm:"column:agent_id"`
	ProjectID    string    `gorm:"column:project_id"`
	ComputerName string    `gorm:"column:computer_name"`
	PaneID       string    `gorm:"column:pane_id"`
	PaneName     string    `gorm:"column:pane_name"`
	PromptText   string    `gorm:"column:prompt_text"`
	AnsweredWith string    `gorm:"column:answered_with"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (codingPromptModel) TableName() string { return "coding_prompt" }

func (self *codingPromptModel) toModel() *models.CodingPrompt {
	return &models.CodingPrompt{
		ID:           self.ID,
		AgentID:      self.AgentID,
		ProjectID:    self.ProjectID,
		ComputerName: self.ComputerName,
		PaneID:       self.PaneID,
		PaneName:     self.PaneName,
		PromptText:   self.PromptText,
		AnsweredWith: self.AnsweredWith,
		CreatedAt:    self.CreatedAt.In(time.Local),
	}
}

func codingPromptModelOf(value *models.CodingPrompt) *codingPromptModel {
	return &codingPromptModel{
		ID:           value.ID,
		AgentID:      value.AgentID,
		ProjectID:    value.ProjectID,
		ComputerName: value.ComputerName,
		PaneID:       value.PaneID,
		PaneName:     value.PaneName,
		PromptText:   value.PromptText,
		AnsweredWith: value.AnsweredWith,
		CreatedAt:    value.CreatedAt,
	}
}

func factRowsOf(stored []byte) []models.FeedFactRow {
	rows := []models.FeedFactRow{}
	_ = json.Unmarshal(stored, &rows)
	return rows
}

func factRowsJson(rows []models.FeedFactRow) []byte {
	if len(rows) == 0 {
		return []byte("[]")
	}
	encoded, _ := json.Marshal(rows)
	return encoded
}

func projectStepsOf(stored []byte) []models.CodingProjectStep {
	steps := []models.CodingProjectStep{}
	_ = json.Unmarshal(stored, &steps)
	return steps
}

func projectStepsJson(steps []models.CodingProjectStep) []byte {
	if len(steps) == 0 {
		return []byte("[]")
	}
	encoded, _ := json.Marshal(steps)
	return encoded
}

// validCodingProject refuses a project no page could show.
func validCodingProject(project *models.CodingProject) error {
	refuse := func(format string, arguments ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrInvalidArguments}, arguments...)...)
	}
	switch {
	case strings.TrimSpace(project.ProjectName) == "":
		return refuse("a project needs a name")
	case project.ProjectKey == "":
		return refuse("a project needs a short key, such as KIT")
	case !project.QuestionAsker.IsValid():
		return refuse("%q is not lead, session or nobody", project.QuestionAsker)
	case !project.CommandPromptPolicy.IsValid():
		return refuse("%q is not ask or always_yes", project.CommandPromptPolicy)
	case project.QuestionsShownMost < 0 || project.QuestionsShownMost > models.CodingQuestionsShownMost:
		return refuse("between 0 and %d questions may be shown at once", models.CodingQuestionsShownMost)
	case len(project.SessionMatches) > models.CodingSessionMatchesMost:
		return refuse("a project has at most %d repositories, directories and workspaces", models.CodingSessionMatchesMost)
	case len(project.FactRows) > models.CodingFactRowsMost:
		return refuse("a project shows at most %d figures", models.CodingFactRowsMost)
	case len(project.CommonQuestions) > models.CodingCommonQuestionsMost:
		return refuse("a project has at most %d common questions", models.CodingCommonQuestionsMost)
	}
	if project.LeadMessageMinutes < 0 || project.LeadMessageMinutes > 1440 {
		return refuse("lead message minutes must be between 0 and 1440")
	}
	for _, minutes := range models.CodingStatusUpdateMinutes {
		if project.StatusUpdateMinutes == minutes {
			return nil
		}
	}
	return refuse("a status update every %d minutes is not one of the choices: %v", project.StatusUpdateMinutes, models.CodingStatusUpdateMinutes)
}

func (self *transaction) ListCodingProjects(agentId string) ([]*models.CodingProject, error) {
	var found []codingProjectModel
	if err := self.tx.Where(`"agent_id" = ?`, agentId).Order(`"sort_order" ASC, "created_at" ASC, "id" ASC`).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingProjectModel).toModel), nil
}

type CodingProjectToTend struct {
	Project                 *models.CodingProject
	HasWaitingMessages      bool
	HasWaitingStatusRequest bool
}

func (self *transaction) ListCodingProjectsToTend() ([]CodingProjectToTend, error) {
	var found []struct {
		Project                 codingProjectModel `gorm:"embedded"`
		HasWaitingMessages      bool
		HasWaitingStatusRequest bool
	}
	err := self.tx.Raw(`SELECT coding_project.*, pending.project_id IS NOT NULL AS has_waiting_messages,
        COALESCE(pending.has_waiting_status_request, false) AS has_waiting_status_request
        FROM coding_project LEFT JOIN (
            SELECT project_id, BOOL_OR(is_status_request) AS has_waiting_status_request
            FROM coding_lead_message WHERE told_at IS NULL GROUP BY project_id
        ) pending ON pending.project_id = coding_project.id
        WHERE status_update_minutes > 0 OR is_lead_kept_running OR pending.project_id IS NOT NULL
        ORDER BY coding_project.id`).Scan(&found).Error
	if err != nil {
		return nil, err
	}
	projects := make([]CodingProjectToTend, 0, len(found))
	for _, row := range found {
		projects = append(projects, CodingProjectToTend{Project: row.Project.toModel(), HasWaitingMessages: row.HasWaitingMessages, HasWaitingStatusRequest: row.HasWaitingStatusRequest})
	}
	return projects, nil
}

// CodingProjectOwner is an agent whose projects are sampled, and whether a
// lead needs to hear about changes between samples.
type CodingProjectOwner struct {
	AgentID string
	HasLead bool
}

func (self *transaction) ListCodingProjectOwners() ([]CodingProjectOwner, error) {
	var owners []CodingProjectOwner
	err := self.tx.Model(&codingProjectModel{}).Select(`"agent_id", BOOL_OR("lead_pane_id" <> '') AS "has_lead"`).
		Group("agent_id").Order("agent_id").Scan(&owners).Error
	return owners, err
}

// codingRows is rows as the models the rest of the program uses.
func codingRows[Row, Model any](rows []Row, toModel func(*Row) *Model) []*Model {
	converted := make([]*Model, 0, len(rows))
	for index := range rows {
		converted = append(converted, toModel(&rows[index]))
	}
	return converted
}

// codingRow is one row of the agent's by its id, or nil.
func codingRow[Row, Model any](self *transaction, agentId, id string, toModel func(*Row) *Model) (*Model, error) {
	var found []Row
	if err := self.tx.Where(`"id" = ? AND "agent_id" = ?`, id, agentId).Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return toModel(&found[0]), nil
}

func (self *transaction) GetCodingProject(agentId, projectId string) (*models.CodingProject, error) {
	return codingRow(self, agentId, projectId, (*codingProjectModel).toModel)
}

func (self *transaction) CreateCodingProject(project *models.CodingProject) (*models.CodingProject, error) {
	kept := *project
	kept.ID, kept.CreatedAt = security.NewULID(), time.Now()
	kept.ModifiedAt = kept.CreatedAt
	if err := validCodingProject(&kept); err != nil {
		return nil, err
	}
	if err := self.tx.Create(codingProjectModelOf(&kept)).Error; err != nil {
		return nil, err
	}
	return self.GetCodingProject(kept.AgentID, kept.ID)
}

func (self *transaction) UpdateCodingProject(agentId, projectId string, modify func(*models.CodingProject) error) (*models.CodingProject, error) {
	var locked codingProjectModel
	if err := lockRow(self.tx, &locked, projectId); err != nil {
		return nil, err
	}
	if locked.AgentID != agentId {
		return nil, ErrNotFound
	}
	project := locked.toModel()
	if err := modify(project); err != nil {
		return nil, err
	}
	if err := validCodingProject(project); err != nil {
		return nil, err
	}
	if project.StatusUpdateMinutes != locked.StatusUpdateMinutes || project.ReportedAt != nil && (locked.ReportedAt == nil || project.ReportedAt.After(*locked.ReportedAt)) {
		if err := self.tx.Exec("DELETE FROM coding_lead_message WHERE project_id = ? AND is_status_request AND told_at IS NULL", projectId).Error; err != nil {
			return nil, err
		}
	}
	project.ID, project.AgentID, project.CreatedAt, project.ModifiedAt = locked.ID, locked.AgentID, locked.CreatedAt, time.Now()
	if err := self.tx.Save(codingProjectModelOf(project)).Error; err != nil {
		return nil, err
	}
	return self.GetCodingProject(agentId, projectId)
}

func (self *transaction) DeleteCodingProject(agentId, projectId string) error {
	deleted := self.tx.Where(`"id" = ? AND "agent_id" = ?`, projectId, agentId).Delete(&codingProjectModel{})
	if deleted.Error != nil {
		return deleted.Error
	}
	if deleted.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (self *transaction) CreateCodingQuestion(question *models.CodingQuestion) (*models.CodingQuestion, error) {
	if strings.TrimSpace(question.QuestionText) == "" {
		return nil, fmt.Errorf("%w: a question needs its words", ErrInvalidArguments)
	}
	if len(question.AnswerOptions) > models.CodingAnswerOptionsMost {
		return nil, fmt.Errorf("%w: a question has at most %d answers to choose from", ErrInvalidArguments, models.CodingAnswerOptionsMost)
	}
	kept := *question
	if _, err := self.UpdateCodingProject(question.AgentID, question.ProjectID, func(project *models.CodingProject) error {
		project.LastQuestionNumber++
		kept.QuestionNumber = project.LastQuestionNumber
		return nil
	}); err != nil {
		return nil, err
	}
	kept.ID, kept.CreatedAt, kept.QuestionStatus = security.NewULID(), time.Now(), models.CodingQuestionWaiting
	kept.ModifiedAt = kept.CreatedAt
	if err := self.tx.Create(codingQuestionModelOf(&kept)).Error; err != nil {
		return nil, err
	}
	return self.GetCodingQuestion(kept.AgentID, kept.ID)
}

func (self *transaction) GetCodingQuestion(agentId, questionId string) (*models.CodingQuestion, error) {
	return codingRow(self, agentId, questionId, (*codingQuestionModel).toModel)
}

func (self *transaction) UpdateCodingQuestion(agentId, questionId string, modify func(*models.CodingQuestion) error) (*models.CodingQuestion, error) {
	var locked codingQuestionModel
	if err := lockRow(self.tx, &locked, questionId); err != nil {
		return nil, err
	}
	if locked.AgentID != agentId {
		return nil, ErrNotFound
	}
	question := locked.toModel()
	if err := modify(question); err != nil {
		return nil, err
	}
	question.ID, question.AgentID, question.ProjectID, question.QuestionNumber = locked.ID, locked.AgentID, locked.ProjectID, locked.QuestionNumber
	question.CreatedAt, question.ModifiedAt = locked.CreatedAt, time.Now()
	if err := self.tx.Save(codingQuestionModelOf(question)).Error; err != nil {
		return nil, err
	}
	return self.GetCodingQuestion(agentId, questionId)
}

func (self *transaction) ListCodingQuestions(agentId, projectId string, status models.CodingQuestionStatus, most int) ([]*models.CodingQuestion, error) {
	query := self.tx.Where(`"agent_id" = ? AND "question_status" = ?`, agentId, string(status))
	if projectId != "" {
		query = query.Where(`"project_id" = ?`, projectId)
	}
	if status == models.CodingQuestionWaiting {
		query = query.Order(`"is_urgent" DESC, "postponed_at" ASC NULLS FIRST, "created_at" ASC, "id" ASC`)
	} else {
		query = query.Order(`"modified_at" DESC, "id" DESC`)
	}
	if most > 0 {
		query = query.Limit(most)
	}
	var found []codingQuestionModel
	if err := query.Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingQuestionModel).toModel), nil
}

func (self *transaction) ListUndeliveredCodingQuestions(since time.Time) ([]*models.CodingQuestion, error) {
	var found []codingQuestionModel
	if err := self.tx.Where(`"question_status" = 'answered' AND "delivered_at" IS NULL AND "answered_at" >= ?`, since).Order(`"answered_at" ASC, "id" ASC`).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingQuestionModel).toModel), nil
}

func (self *transaction) CreateCodingAssignment(assignment *models.CodingAssignment) (*models.CodingAssignment, error) {
	kept := *assignment
	kept.ID, kept.CreatedAt = security.NewULID(), time.Now()
	kept.ModifiedAt = kept.CreatedAt
	if err := self.tx.Create(codingAssignmentModelOf(&kept)).Error; err != nil {
		return nil, err
	}
	return self.GetCodingAssignment(kept.AgentID, kept.ID)
}

func (self *transaction) GetCodingAssignment(agentId, assignmentId string) (*models.CodingAssignment, error) {
	return codingRow(self, agentId, assignmentId, (*codingAssignmentModel).toModel)
}

func (self *transaction) UpdateCodingAssignment(agentId, assignmentId string, modify func(*models.CodingAssignment) error) (*models.CodingAssignment, error) {
	var locked codingAssignmentModel
	if err := lockRow(self.tx, &locked, assignmentId); err != nil {
		return nil, err
	}
	if locked.AgentID != agentId {
		return nil, ErrNotFound
	}
	assignment := locked.toModel()
	if err := modify(assignment); err != nil {
		return nil, err
	}
	assignment.ID, assignment.AgentID, assignment.CreatedAt, assignment.ModifiedAt = locked.ID, locked.AgentID, locked.CreatedAt, time.Now()
	if err := self.tx.Save(codingAssignmentModelOf(assignment)).Error; err != nil {
		return nil, err
	}
	return self.GetCodingAssignment(agentId, assignmentId)
}

// codingAssignmentsOpen is the statuses of an assignment still on its way.
var codingAssignmentsOpen = []string{string(models.CodingAssignmentWaitingForHandoff), string(models.CodingAssignmentWaitingForIdle), string(models.CodingAssignmentWaitingToRetire)}

func (self *transaction) ListCodingAssignments(agentId string, since time.Time) ([]*models.CodingAssignment, error) {
	var found []codingAssignmentModel
	if err := self.tx.Where(`"agent_id" = ? AND ("created_at" >= ? OR "assignment_status" IN ?)`, agentId, since, codingAssignmentsOpen).
		Order(`"created_at" ASC, "id" ASC`).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingAssignmentModel).toModel), nil
}

func (self *transaction) ListUnidentifiedCodingTransfers() ([]*models.CodingAssignment, error) {
	var found []codingAssignmentModel
	if err := self.tx.Where(`assignment_status = ? AND transfer ->> 'IsAwaitingSessionID' = 'true'`, models.CodingAssignmentSent).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingAssignmentModel).toModel), nil
}

func (self *transaction) ListOpenCodingAssignments() ([]*models.CodingAssignment, error) {
	var found []codingAssignmentModel
	if err := self.tx.Where(`"assignment_status" IN ?`, codingAssignmentsOpen).Order(`"created_at" ASC, "id" ASC`).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingAssignmentModel).toModel), nil
}

func (self *transaction) CreateCodingPrompt(prompt *models.CodingPrompt) (*models.CodingPrompt, error) {
	kept := *prompt
	kept.ID, kept.CreatedAt = security.NewULID(), time.Now()
	if err := self.tx.Create(codingPromptModelOf(&kept)).Error; err != nil {
		return nil, err
	}
	return codingRow(self, kept.AgentID, kept.ID, (*codingPromptModel).toModel)
}

func (self *transaction) ListCodingPrompts(agentId, projectId string, limit, offset int) ([]*models.CodingPrompt, int, error) {
	var count int64
	if err := self.tx.Model(&codingPromptModel{}).Where(`"agent_id" = ? AND "project_id" = ?`, agentId, projectId).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var found []codingPromptModel
	if err := self.tx.Where(`"agent_id" = ? AND "project_id" = ?`, agentId, projectId).Order(`"created_at" DESC, "id" DESC`).
		Limit(limit).Offset(offset).Find(&found).Error; err != nil {
		return nil, 0, err
	}
	return codingRows(found, (*codingPromptModel).toModel), int(count), nil
}

type codingWatchModel struct {
	ID                     string     `gorm:"column:id;primaryKey"`
	AgentID                string     `gorm:"column:agent_id"`
	WatcherComputerName    string     `gorm:"column:watcher_computer_name"`
	WatcherPaneID          string     `gorm:"column:watcher_pane_id"`
	WatcherCodingSessionID string     `gorm:"column:watcher_coding_session_id"`
	WatcherName            string     `gorm:"column:watcher_name"`
	WatchKind              string     `gorm:"column:watch_kind"`
	ProjectID              *string    `gorm:"column:project_id"`
	TargetComputerName     string     `gorm:"column:target_computer_name"`
	TargetPaneID           string     `gorm:"column:target_pane_id"`
	TargetName             string     `gorm:"column:target_name"`
	ChangeURL              string     `gorm:"column:change_url"`
	SeenStates             []byte     `gorm:"column:seen_states;type:jsonb"`
	LastToldAt             *time.Time `gorm:"column:last_told_at"`
	CreatedAt              time.Time  `gorm:"column:created_at"`
	ModifiedAt             time.Time  `gorm:"column:modified_at"`
}

func (codingWatchModel) TableName() string { return "coding_watch" }

func (self *codingWatchModel) toModel() *models.CodingWatch {
	watch := &models.CodingWatch{
		ID: self.ID, AgentID: self.AgentID, WatcherComputerName: self.WatcherComputerName, WatcherPaneID: self.WatcherPaneID,
		WatcherCodingSessionID: self.WatcherCodingSessionID, WatcherName: self.WatcherName, WatchKind: models.CodingWatchKind(self.WatchKind),
		TargetComputerName: self.TargetComputerName, TargetPaneID: self.TargetPaneID, TargetName: self.TargetName, ChangeURL: self.ChangeURL,
		SeenStates: map[string]string{}, LastToldAt: self.LastToldAt, CreatedAt: self.CreatedAt, ModifiedAt: self.ModifiedAt,
	}
	if self.ProjectID != nil {
		watch.ProjectID = *self.ProjectID
	}
	// Unreadable is the same as never looked at.
	_ = json.Unmarshal(self.SeenStates, &watch.SeenStates)
	return watch
}

func codingWatchModelOf(value *models.CodingWatch) (*codingWatchModel, error) {
	seenStates, err := json.Marshal(value.SeenStates)
	if err != nil {
		return nil, err
	}
	if value.SeenStates == nil {
		seenStates = []byte("{}")
	}
	row := &codingWatchModel{
		ID: value.ID, AgentID: value.AgentID, WatcherComputerName: value.WatcherComputerName, WatcherPaneID: value.WatcherPaneID,
		WatcherCodingSessionID: value.WatcherCodingSessionID, WatcherName: value.WatcherName, WatchKind: string(value.WatchKind),
		TargetComputerName: value.TargetComputerName, TargetPaneID: value.TargetPaneID, TargetName: value.TargetName, ChangeURL: value.ChangeURL,
		SeenStates: seenStates, LastToldAt: value.LastToldAt, CreatedAt: value.CreatedAt, ModifiedAt: value.ModifiedAt,
	}
	if value.ProjectID != "" {
		row.ProjectID = &value.ProjectID
	}
	return row, nil
}

func (self *transaction) CreateCodingWatch(watch *models.CodingWatch) (*models.CodingWatch, error) {
	if !watch.WatchKind.IsValid() {
		return nil, fmt.Errorf("%w: a watch is of a session, a project, a change or a run", ErrInvalidArguments)
	}
	kept := *watch
	kept.ID, kept.CreatedAt = security.NewULID(), time.Now()
	kept.ModifiedAt = kept.CreatedAt
	row, err := codingWatchModelOf(&kept)
	if err != nil {
		return nil, err
	}
	if err := self.tx.Create(row).Error; err != nil {
		return nil, err
	}
	return codingRow(self, kept.AgentID, kept.ID, (*codingWatchModel).toModel)
}

func (self *transaction) UpdateCodingWatch(agentId, watchId string, modify func(*models.CodingWatch) error) (*models.CodingWatch, error) {
	var locked codingWatchModel
	if err := lockRow(self.tx, &locked, watchId); err != nil {
		return nil, err
	}
	if locked.AgentID != agentId {
		return nil, ErrNotFound
	}
	watch := locked.toModel()
	if err := modify(watch); err != nil {
		return nil, err
	}
	watch.ID, watch.AgentID, watch.CreatedAt, watch.ModifiedAt = locked.ID, locked.AgentID, locked.CreatedAt, time.Now()
	row, err := codingWatchModelOf(watch)
	if err != nil {
		return nil, err
	}
	if err := self.tx.Save(row).Error; err != nil {
		return nil, err
	}
	return codingRow(self, agentId, watchId, (*codingWatchModel).toModel)
}

func (self *transaction) DeleteCodingWatch(agentId, watchId string) error {
	return self.tx.Where(`"agent_id" = ? AND "id" = ?`, agentId, watchId).Delete(&codingWatchModel{}).Error
}

func (self *transaction) ListCodingWatches(agentId string) ([]*models.CodingWatch, error) {
	query := self.tx.Order(`"created_at" ASC, "id" ASC`)
	if agentId != "" {
		query = query.Where(`"agent_id" = ?`, agentId)
	}
	var found []codingWatchModel
	if err := query.Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingWatchModel).toModel), nil
}

// codingProgressKept is how long the word of a session that is gone is kept.
const codingProgressKept = 30 * 24 * time.Hour

type codingProgressModel struct {
	ID               string    `gorm:"column:id;primaryKey"`
	AgentID          string    `gorm:"column:agent_id"`
	ComputerName     string    `gorm:"column:computer_name"`
	PaneID           string    `gorm:"column:pane_id"`
	CodingSessionID  string    `gorm:"column:coding_session_id"`
	SessionName      string    `gorm:"column:session_name"`
	ProgressFraction float64   `gorm:"column:progress_fraction"`
	ProgressText     string    `gorm:"column:progress_text"`
	ReportedAt       time.Time `gorm:"column:reported_at"`
}

func (codingProgressModel) TableName() string { return "coding_progress" }

func (self *codingProgressModel) toModel() *models.CodingProgress {
	return &models.CodingProgress{ID: self.ID, AgentID: self.AgentID, ComputerName: self.ComputerName, PaneID: self.PaneID, CodingSessionID: self.CodingSessionID,
		SessionName: self.SessionName, ProgressFraction: self.ProgressFraction, ProgressText: self.ProgressText, ReportedAt: self.ReportedAt}
}

func (self *transaction) SetCodingProgress(progress *models.CodingProgress) (*models.CodingProgress, error) {
	if !(progress.ProgressFraction >= 0 && progress.ProgressFraction <= 1) {
		return nil, fmt.Errorf("%w: progress is from 0 to 1", ErrInvalidArguments)
	}
	row := &codingProgressModel{ID: security.NewULID(), AgentID: progress.AgentID, ComputerName: progress.ComputerName, PaneID: progress.PaneID, CodingSessionID: progress.CodingSessionID,
		SessionName: progress.SessionName, ProgressFraction: progress.ProgressFraction, ProgressText: progress.ProgressText, ReportedAt: time.Now()}
	// The conversation may have been in another pane when it last said so.
	if err := self.tx.Where(`"agent_id" = ? AND ("reported_at" < ? OR ("computer_name" = ? AND "pane_id" <> ? AND "coding_session_id" <> '' AND "coding_session_id" = ?))`,
		row.AgentID, row.ReportedAt.Add(-codingProgressKept), row.ComputerName, row.PaneID, row.CodingSessionID).Delete(&codingProgressModel{}).Error; err != nil {
		return nil, err
	}
	if err := self.tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "agent_id"}, {Name: "computer_name"}, {Name: "pane_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"coding_session_id", "session_name", "progress_fraction", "progress_text", "reported_at"}),
	}).Create(row).Error; err != nil {
		return nil, err
	}
	return row.toModel(), nil
}

func (self *transaction) DeleteCodingProgress(agentId, computerName, paneId string) error {
	return self.tx.Where(`"agent_id" = ? AND "computer_name" = ? AND "pane_id" = ?`, agentId, computerName, paneId).Delete(&codingProgressModel{}).Error
}

func (self *transaction) ListCodingProgress(agentId string) ([]*models.CodingProgress, error) {
	var found []codingProgressModel
	if err := self.tx.Where(`"agent_id" = ?`, agentId).Order(`"reported_at" DESC, "id" ASC`).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingProgressModel).toModel), nil
}

// codingProjectSampleKept is how long the samples of a project are kept: a
// little longer than a project page looks back.
const codingProjectSampleKept = 8 * 24 * time.Hour

type codingProjectSampleModel struct {
	ID                  string    `gorm:"column:id;primaryKey"`
	ProjectID           string    `gorm:"column:project_id"`
	SampledAt           time.Time `gorm:"column:sampled_at"`
	SessionCount        int       `gorm:"column:session_count"`
	WorkingSessionCount int       `gorm:"column:working_session_count"`
	ProgressFraction    *float64  `gorm:"column:progress_fraction"`
}

func (codingProjectSampleModel) TableName() string { return "coding_project_sample" }

func (self *codingProjectSampleModel) toModel() *models.CodingProjectSample {
	return &models.CodingProjectSample{ID: self.ID, ProjectID: self.ProjectID, SampledAt: self.SampledAt.In(time.Local), SessionCount: self.SessionCount,
		WorkingSessionCount: self.WorkingSessionCount, ProgressFraction: self.ProgressFraction}
}

func (self *transaction) CreateCodingProjectSample(sample *models.CodingProjectSample) error {
	if err := self.tx.Where(`"project_id" = ? AND "sampled_at" < ?`, sample.ProjectID, sample.SampledAt.Add(-codingProjectSampleKept)).Delete(&codingProjectSampleModel{}).Error; err != nil {
		return err
	}
	return self.tx.Create(&codingProjectSampleModel{ID: security.NewULID(), ProjectID: sample.ProjectID, SampledAt: sample.SampledAt, SessionCount: sample.SessionCount,
		WorkingSessionCount: sample.WorkingSessionCount, ProgressFraction: sample.ProgressFraction}).Error
}

func (self *transaction) ListCodingProjectSamples(projectId string, since time.Time) ([]*models.CodingProjectSample, error) {
	var found []codingProjectSampleModel
	if err := self.tx.Where(`"project_id" = ? AND "sampled_at" >= ?`, projectId, since).Order(`"sampled_at" ASC, "id" ASC`).Find(&found).Error; err != nil {
		return nil, err
	}
	return codingRows(found, (*codingProjectSampleModel).toModel), nil
}

func (self *transaction) GetCodingProjectSampleAt(projectId string, at time.Time) (*models.CodingProjectSample, error) {
	for _, each := range []struct{ condition, order string }{
		{`"project_id" = ? AND "sampled_at" <= ?`, `"sampled_at" DESC, "id" DESC`},
		{`"project_id" = ? AND "sampled_at" > ?`, `"sampled_at" ASC, "id" ASC`},
	} {
		var found []codingProjectSampleModel
		if err := self.tx.Where(each.condition, projectId, at).Order(each.order).Limit(1).Find(&found).Error; err != nil {
			return nil, err
		}
		if len(found) > 0 {
			return found[0].toModel(), nil
		}
	}
	return nil, nil
}
