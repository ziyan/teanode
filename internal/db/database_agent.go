package db

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ziyan/teanode/internal/models"
)

// AgentOperation is the agent, its queue and its usage.
type AgentOperation interface {
	GetAgent(agentId string) (*models.Agent, error)
	GetAgentByUser(userId string) (*models.Agent, error)
	CreateAgent(agent *models.Agent) (*models.Agent, error)
	UpdateAgent(agentId string, modify func(*models.Agent) error) (*models.Agent, error)

	// MarkAgentSpokeFirst records when the agent last spoke first, when its
	// onboarding ended and until when it keeps quiet; nil leaves one alone.
	MarkAgentSpokeFirst(agentId string, spokeFirstAt, onboardedAt, snoozedUntil *time.Time) error

	// RestoreAgentSpokeFirstAt puts back the time the agent last spoke
	// first, nil meaning it never had, for a turn that never started.
	RestoreAgentSpokeFirstAt(agentId string, spokeFirstAt *time.Time) error

	// ClaimAgentFollowUpBackfill writes that the look back over past mail
	// for follow-ups runs now, and answers whether this call is the one
	// that made it: false when it already ran, so it never runs twice.
	// MarkAgentFollowUpBackfilled writes it without asking, for the person
	// who has it run again.
	ClaimAgentFollowUpBackfill(agentId string, at time.Time) (bool, error)
	MarkAgentFollowUpBackfilled(agentId string, at time.Time) error
	DeleteAgent(agentId string) error
	ListAgents(options *Options) ([]*models.Agent, error)

	// EnqueueAgentJob adds a job, unless one for the same agent, kind and
	// subject is already queued or running, in which case that one is
	// returned: the second arrival coalesces into the first.
	EnqueueAgentJob(job *models.AgentJob) (*models.AgentJob, error)

	// PostponeAgentJob moves a queued job's start to notBefore when that is
	// later than its start now, so a burst of changes runs it once, after the
	// last of them. A job already running or finished is left as it is.
	PostponeAgentJob(jobId string, notBefore time.Time) error

	// ClaimAgentJobs takes up to limit due jobs for this instance, skipping
	// any another instance has locked, and marks them running.
	ClaimAgentJobs(instance string, limit int, now time.Time) ([]*models.AgentJob, error)

	// ClaimAgentJobsKeepingRoom is ClaimAgentJobs with the background
	// reading (ingest, dream, backfill) held to backgroundLimit jobs
	// running on this instance at once, so a slot stays for work somebody
	// is waiting on.
	ClaimAgentJobsKeepingRoom(instance string, limit, backgroundLimit int, now time.Time, shouldExcludeMailboxJobs ...bool) ([]*models.AgentJob, error)

	// FinishAgentJob changes only the running claim named by claimId.
	// False means that claim was released or replaced while its worker ran.
	FinishAgentJob(jobId, claimId string, outcome *AgentJobOutcome) (bool, error)

	// RenewAgentJobClaim moves the time the running claim named by claimId
	// was taken to at, and says whether that claim still holds: a job with
	// no deadline of its own is kept from being put back in the queue as a
	// lost one by renewing its claim while it runs.
	RenewAgentJobClaim(jobId, claimId string, at time.Time) (bool, error)

	// RetryAgentJob returns a terminal job to the queue with a fresh failure allowance.
	RetryAgentJob(jobId string) (bool, error)
	// RetryAgentJobs does the same for every job that died since diedSince,
	// of one kind when it is given, and says how many went back. With no
	// kind, the kinds that act outward (models.AgentJobKindsActingOutward)
	// are left out.
	RetryAgentJobs(kind models.AgentJobKind, diedSince time.Time) (int64, error)

	// ReleaseAgentJobsWaitingForAllowance makes due, within a minute of
	// now, the queued jobs put off past now by a provider out of
	// allowance, found by the words their error carries
	// (llm.OutOfAllowanceWords). It answers how many.
	ReleaseAgentJobsWaitingForAllowance(words string, now time.Time) (int64, error)

	// ReleaseStaleAgentJobs puts back jobs claimed before the given time
	// whose instance never finished them.
	ReleaseStaleAgentJobs(before time.Time) (int64, error)

	// ReleaseStaleAgentJobsOfKind is the same for one kind of job with
	// its own idea of how long is too long: the night may take an hour.
	ReleaseStaleAgentJobsOfKind(kind models.AgentJobKind, before time.Time) (int64, error)

	// ReleaseAgentJobsClaimedBy puts back every job an instance holds:
	// for that instance's own start-up, when whatever it held before is
	// certainly not running any more.
	ReleaseAgentJobsClaimedBy(instance string) (int64, error)

	// CancelAgentJobs cancels what is queued for an agent, or for one of its
	// mailboxes when mailboxId is given.
	CancelAgentJobs(agentId, mailboxId string) (int64, error)

	GetAgentJob(jobId string) (*models.AgentJob, error)
	ListAgentJobs(filter *AgentJobFilter, options *Options) ([]*models.AgentJob, error)
	CountAgentJobs(filter *AgentJobFilter) (int64, error)

	// ScavengeAgentJobs removes finished jobs older than the given time.
	ScavengeAgentJobs(before time.Time) (int64, error)

	// PutAgentUsage adds tokens to the hourly row for this agent, source,
	// model and kind.
	PutAgentUsage(usage *AgentUsage) error

	// SumAgentUsage totals an agent's rows since a time; an empty agentId
	// totals the whole server.
	SumAgentUsage(agentId string, since time.Time) (models.AgentUsageTotals, error)

	// QueryAgentUsage totals rows since a time under one key: "day",
	// "kind", "mailbox" or "model". An empty agentId is the whole server.
	QueryAgentUsage(agentId string, since, until time.Time, by string) ([]models.AgentUsageRow, error)

	// QueryAgentUsageByModel is the same, with the model kept beside the
	// key so a caller can price what it reads.
	QueryAgentUsageByModel(agentId string, since, until time.Time, by string) ([]models.AgentUsageModelRow, error)

	// ScavengeAgentUsage removes rows older than the retention. Nothing
	// calls it; see the implementation for why.
	ScavengeAgentUsage(before time.Time) (int64, error)

	// TouchUserLocation records where a person is and what they read in, as
	// their browser or command line said. The zone is kept only while the
	// account follows the browser. A locale the person chose in the
	// dashboard replaces the one kept; one a client only passed along, a
	// browser's or a shell's, fills it in when nothing is kept yet. Not
	// audited: crossing a border is not an administrative change.
	TouchUserLocation(userId, timezone, locale string, isLocaleChosen bool, at time.Time) error
}

// AgentJobFilter narrows a job listing.
type AgentJobFilter struct {
	AgentID  string
	Statuses []models.AgentJobStatus
	Kinds    []models.AgentJobKind

	// SubjectID is what the jobs are about: one message, one schedule,
	// one conversation. Since counts only the jobs made from that moment
	// on, which is how a goal knows how many turns it has taken today
	// without a column of its own.
	SubjectID string
	Since     time.Time
}

// AgentUsage is one addition to the usage rows.
type AgentUsage struct {
	AgentID   string
	MailboxID string
	Model     string
	Kind      string
	At        time.Time
	Values    []uint64 // models.AgentUsageValueCount long
}

type agentModel struct {
	ID                string    `gorm:"column:id;primaryKey"`
	CreatedAt         time.Time `gorm:"column:created_at"`
	ModifiedAt        time.Time `gorm:"column:modified_at"`
	UserID            string    `gorm:"column:user_id"`
	Name              string    `gorm:"column:name"`
	Enabled           bool      `gorm:"column:enabled"`
	Instructions      string    `gorm:"column:instructions"`
	Language          string    `gorm:"column:language"`
	KnowledgeLanguage string    `gorm:"column:knowledge_language"`
	Voice             []byte    `gorm:"column:voice;type:jsonb"`
	Categories        []byte    `gorm:"column:categories;type:jsonb"`
	Notifications     []byte    `gorm:"column:notifications;type:jsonb"`
	Confirm           []byte    `gorm:"column:confirm;type:jsonb"`
	// UnattendedAllowedRisks are the kinds of action needing the person's
	// word that the agent may take when they are not there.
	UnattendedAllowedRisks []byte     `gorm:"column:unattended_allowed_risks;type:jsonb"`
	AskModel               string     `gorm:"column:ask_model"`
	SpeechVoice            string     `gorm:"column:speech_voice"`
	DailyTokens            int64      `gorm:"column:daily_tokens"`
	DailyCost              float64    `gorm:"column:daily_cost"`
	OperatorDisabledAt     *time.Time `gorm:"column:operator_disabled_at"`

	// When the person's night is, and when the nightly run last finished.
	DreamFrom      string     `gorm:"column:dream_from"`
	DreamUntil     string     `gorm:"column:dream_until"`
	DreamedAt      *time.Time `gorm:"column:dreamed_at"`
	DreamBootstrap bool       `gorm:"column:dream_bootstrap"`

	FollowUpBackfilledAt *time.Time `gorm:"column:follow_up_backfilled_at"`

	SpokeFirstAt           *time.Time `gorm:"column:spoke_first_at"`
	OnboardedAt            *time.Time `gorm:"column:onboarded_at"`
	IsSuggestionsEnabled   bool       `gorm:"column:is_suggestions_enabled"`
	SpeakFirstSnoozedUntil *time.Time `gorm:"column:speak_first_snoozed_until"`

	// The person's say over alerts. See migration 0126.
	IsAlertsEnabled bool   `gorm:"column:is_alerts_enabled"`
	AlertQuietStart string `gorm:"column:alert_quiet_start"`
	AlertQuietEnd   string `gorm:"column:alert_quiet_end"`
	AlertDailyMost  int    `gorm:"column:alert_daily_most"`

	// Where what the agent says unasked goes. See migration 0276.
	FeedDestination string `gorm:"column:feed_destination"`

	// The day and time of the weekly look around. See migration 0191.
	LookAroundWeekday string `gorm:"column:look_around_weekday"`
	LookAroundTime    string `gorm:"column:look_around_time"`

	// The currency totals are shown in. See migration 0133.
	ReportingCurrencyCode string `gorm:"column:reporting_currency_code"`

	// How the person files their tax return. See migration 0182.
	TaxFilingStatus string `gorm:"column:tax_filing_status"`

	// The sealed token of the tax document address. See migration 0183.
	TaxDocumentToken string `gorm:"column:tax_document_token"`

	// When the links were last faded. See migration 0084.
	DecayedAt *time.Time `gorm:"column:decayed_at"`
}

func (agentModel) TableName() string { return "agent" }

// AgentJobOutcome records progress separately from retryable failures.
type AgentJobOutcome struct {
	JobStatus    models.AgentJobStatus
	ErrorMessage string
	NotBefore    *time.Time
	FailureCount int
	FinishedAt   time.Time
}

type agentJobModel struct {
	ID           string     `gorm:"column:id;primaryKey"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
	AgentID      string     `gorm:"column:agent_id"`
	MailboxID    string     `gorm:"column:mailbox_id"`
	Kind         string     `gorm:"column:kind"`
	SubjectID    string     `gorm:"column:subject_id"`
	Status       string     `gorm:"column:status"`
	Attempts     int        `gorm:"column:attempts"`
	FailureCount int        `gorm:"column:failure_count"`
	ClaimID      string     `gorm:"column:claim_id"`
	NotBefore    *time.Time `gorm:"column:not_before"`
	ClaimedAt    *time.Time `gorm:"column:claimed_at"`
	ClaimedBy    string     `gorm:"column:claimed_by"`
	Error        string     `gorm:"column:error"`
	FinishedAt   *time.Time `gorm:"column:finished_at"`
}

func (agentJobModel) TableName() string { return "agent_job" }

type agentUsageModel struct {
	BackendID string        `gorm:"column:backend_id;primaryKey;size:32"`
	AgentID   string        `gorm:"column:agent_id;primaryKey;size:32"`
	MailboxID string        `gorm:"column:mailbox_id;primaryKey;size:32"`
	Model     string        `gorm:"column:model;primaryKey;size:200"`
	Kind      string        `gorm:"column:kind;primaryKey;size:16"`
	Interval  uint64        `gorm:"column:interval;primaryKey"`
	Timestamp uint64        `gorm:"column:timestamp;primaryKey"`
	Values    pq.Int64Array `gorm:"column:values;type:bigint[]"`
}

func (agentUsageModel) TableName() string { return "agent_usage" }

func agentFromModel(model *agentModel) (*models.Agent, error) {
	agent := &models.Agent{
		ID:                     model.ID,
		CreatedAt:              model.CreatedAt.In(time.Local),
		ModifiedAt:             model.ModifiedAt.In(time.Local),
		UserID:                 model.UserID,
		Name:                   model.Name,
		Enabled:                model.Enabled,
		Instructions:           model.Instructions,
		Language:               model.Language,
		KnowledgeLanguage:      model.KnowledgeLanguage,
		Categories:             []models.AgentCategory{},
		Confirm:                []string{},
		UnattendedAllowedRisks: []models.UnattendedRisk{},
		AskModel:               model.AskModel,
		SpeechVoice:            model.SpeechVoice,
		DailyTokens:            model.DailyTokens,
		DailyCost:              model.DailyCost,
		DreamFrom:              model.DreamFrom,
		DreamUntil:             model.DreamUntil,
		DreamBootstrap:         model.DreamBootstrap,
		SpokeFirstAt:           localTime(model.SpokeFirstAt),
		OnboardedAt:            localTime(model.OnboardedAt),
		IsSuggestionsEnabled:   model.IsSuggestionsEnabled,
		SpeakFirstSnoozedUntil: localTime(model.SpeakFirstSnoozedUntil),
		IsAlertsEnabled:        model.IsAlertsEnabled,
		AlertQuietStart:        model.AlertQuietStart,
		AlertQuietEnd:          model.AlertQuietEnd,
		AlertDailyMost:         model.AlertDailyMost,
		FeedDestination:        model.FeedDestination,
		LookAroundWeekday:      model.LookAroundWeekday,
		LookAroundTime:         model.LookAroundTime,
		ReportingCurrencyCode:  model.ReportingCurrencyCode,
		TaxFilingStatus:        model.TaxFilingStatus,
		TaxDocumentToken:       model.TaxDocumentToken,
	}
	if model.DreamedAt != nil {
		at := model.DreamedAt.In(time.Local)
		agent.DreamedAt = &at
	}
	if model.DecayedAt != nil {
		at := model.DecayedAt.In(time.Local)
		agent.DecayedAt = &at
	}
	if model.FollowUpBackfilledAt != nil {
		at := model.FollowUpBackfilledAt.In(time.Local)
		agent.FollowUpBackfilledAt = &at
	}
	if model.OperatorDisabledAt != nil {
		at := model.OperatorDisabledAt.In(time.Local)
		agent.OperatorDisabledAt = &at
	}
	if err := decodeJSON(model.Voice, &agent.Voice); err != nil {
		return nil, fmt.Errorf("db: cannot read the voice of agent %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.Categories, &agent.Categories); err != nil {
		return nil, fmt.Errorf("db: cannot read the categories of agent %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.Notifications, &agent.Notifications); err != nil {
		return nil, fmt.Errorf("db: cannot read the notifications of agent %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.Confirm, &agent.Confirm); err != nil {
		return nil, fmt.Errorf("db: cannot read the confirm list of agent %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.UnattendedAllowedRisks, &agent.UnattendedAllowedRisks); err != nil {
		return nil, fmt.Errorf("db: cannot read what agent %q may do unattended: %w", model.ID, err)
	}
	if agent.Categories == nil {
		agent.Categories = []models.AgentCategory{}
	}
	if agent.Confirm == nil {
		agent.Confirm = []string{}
	}
	if agent.UnattendedAllowedRisks == nil {
		agent.UnattendedAllowedRisks = []models.UnattendedRisk{}
	}
	return agent, nil
}

func agentToModel(agent *models.Agent) (*agentModel, error) {
	model := &agentModel{
		ID:                     agent.ID,
		CreatedAt:              agent.CreatedAt,
		ModifiedAt:             agent.ModifiedAt,
		UserID:                 agent.UserID,
		Name:                   agent.Name,
		Enabled:                agent.Enabled,
		Instructions:           agent.Instructions,
		Language:               agent.Language,
		KnowledgeLanguage:      agent.KnowledgeLanguage,
		AskModel:               agent.AskModel,
		SpeechVoice:            agent.SpeechVoice,
		DailyTokens:            agent.DailyTokens,
		DailyCost:              agent.DailyCost,
		OperatorDisabledAt:     agent.OperatorDisabledAt,
		DreamFrom:              agent.DreamFrom,
		DreamUntil:             agent.DreamUntil,
		DreamedAt:              agent.DreamedAt,
		DreamBootstrap:         agent.DreamBootstrap,
		SpokeFirstAt:           agent.SpokeFirstAt,
		OnboardedAt:            agent.OnboardedAt,
		IsSuggestionsEnabled:   agent.IsSuggestionsEnabled,
		SpeakFirstSnoozedUntil: agent.SpeakFirstSnoozedUntil,
		DecayedAt:              agent.DecayedAt,
		FollowUpBackfilledAt:   agent.FollowUpBackfilledAt,
		IsAlertsEnabled:        agent.IsAlertsEnabled,
		AlertQuietStart:        agent.AlertQuietStart,
		AlertQuietEnd:          agent.AlertQuietEnd,
		AlertDailyMost:         agent.AlertDailyMost,
		FeedDestination:        agent.FeedDestination,
		LookAroundWeekday:      agent.LookAroundWeekday,
		LookAroundTime:         agent.LookAroundTime,
		ReportingCurrencyCode:  agent.ReportingCurrencyCode,
		TaxFilingStatus:        agent.TaxFilingStatus,
		TaxDocumentToken:       agent.TaxDocumentToken,
	}
	var err error
	if model.Voice, err = encodeJSON(agent.Voice); err != nil {
		return nil, err
	}
	categories := agent.Categories
	if categories == nil {
		categories = []models.AgentCategory{}
	}
	if model.Categories, err = json.Marshal(categories); err != nil {
		return nil, err
	}
	if model.Notifications, err = encodeJSON(agent.Notifications); err != nil {
		return nil, err
	}
	confirm := agent.Confirm
	if confirm == nil {
		confirm = []string{}
	}
	if model.Confirm, err = json.Marshal(confirm); err != nil {
		return nil, err
	}
	unattendedAllowedRisks := agent.UnattendedAllowedRisks
	if unattendedAllowedRisks == nil {
		unattendedAllowedRisks = []models.UnattendedRisk{}
	}
	if model.UnattendedAllowedRisks, err = json.Marshal(unattendedAllowedRisks); err != nil {
		return nil, err
	}
	return model, nil
}

// decodeJSON reads an optional JSON column; empty and "null" leave the
// target as it is.
func decodeJSON(data []byte, target any) error {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	return json.Unmarshal(data, target)
}

// encodeJSON writes an optional value; a nil pointer becomes SQL NULL.
func encodeJSON(value any) ([]byte, error) {
	if value == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if string(encoded) == "null" {
		return nil, nil
	}
	return encoded, nil
}

func agentJobFromModel(model *agentJobModel) *models.AgentJob {
	job := &models.AgentJob{
		ID:           model.ID,
		CreatedAt:    model.CreatedAt.In(time.Local),
		AgentID:      model.AgentID,
		MailboxID:    model.MailboxID,
		Kind:         models.AgentJobKind(model.Kind),
		SubjectID:    model.SubjectID,
		Status:       models.AgentJobStatus(model.Status),
		Attempts:     model.Attempts,
		FailureCount: model.FailureCount,
		ClaimID:      model.ClaimID,
		ClaimedBy:    model.ClaimedBy,
		Error:        model.Error,
	}
	for source, target := range map[*time.Time]**time.Time{model.NotBefore: &job.NotBefore, model.ClaimedAt: &job.ClaimedAt, model.FinishedAt: &job.FinishedAt} {
		if source != nil {
			local := source.In(time.Local)
			*target = &local
		}
	}
	return job
}

func (self *transaction) GetAgent(agentId string) (*models.Agent, error) {
	var model agentModel
	result := self.tx.Where("\"id\" = ?", agentId).Limit(1).Find(&model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return agentFromModel(&model)
}

func (self *transaction) GetAgentByUser(userId string) (*models.Agent, error) {
	var model agentModel
	result := self.tx.Where("\"user_id\" = ?", userId).Limit(1).Find(&model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return agentFromModel(&model)
}

func (self *transaction) CreateAgent(agent *models.Agent) (*models.Agent, error) {
	if err := agent.Validate(); err != nil {
		return nil, err
	}
	existing, err := self.GetAgentByUser(agent.UserID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrAlreadyExists
	}
	created := *agent
	created.ID = newID()
	created.CreatedAt = time.Now()
	created.ModifiedAt = created.CreatedAt
	// On, as the columns default: a new agent introduces itself, checks
	// what it remembers, offers ideas and tells the person what their mail
	// says they should know until the person says otherwise. A Go false
	// here is the zero value nobody chose, not a choice.
	created.IsSuggestionsEnabled, created.IsAlertsEnabled = true, true
	if created.FeedDestination == "" {
		created.FeedDestination = models.FeedDestinationFeed
	}
	model, err := agentToModel(&created)
	if err != nil {
		return nil, err
	}
	if err := self.applyMutation(models.AuditResourceAgent, created.ID, models.AuditActionCreate, nil, &created, func(tx *gorm.DB) error {
		return tx.Create(model).Error
	}); err != nil {
		return nil, err
	}
	// Every agent has its transfer category from the start, so a
	// transaction is a transfer by its spending category alone, and its
	// other category, so what fits nothing has a spending category to go to.
	if _, err := self.EnsureTransferSpendingCategory(created.ID); err != nil {
		return nil, err
	}
	if _, err := self.EnsureOtherSpendingCategory(created.ID); err != nil {
		return nil, err
	}
	return self.GetAgent(created.ID)
}

func (self *transaction) UpdateAgent(agentId string, modify func(*models.Agent) error) (*models.Agent, error) {
	if err := lockRow(self.tx, &agentModel{}, agentId); err != nil {
		return nil, err
	}
	before, err := self.GetAgent(agentId)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrNotFound
	}
	after := *before
	after.Categories = append([]models.AgentCategory(nil), before.Categories...)
	after.Confirm = append([]string(nil), before.Confirm...)
	after.UnattendedAllowedRisks = append([]models.UnattendedRisk(nil), before.UnattendedAllowedRisks...)
	if before.Voice != nil {
		voice := *before.Voice
		after.Voice = &voice
	}
	if before.Notifications != nil {
		notifications := *before.Notifications
		after.Notifications = &notifications
	}
	if err := modify(&after); err != nil {
		return nil, err
	}
	if err := after.Validate(); err != nil {
		return nil, err
	}
	after.ID, after.UserID, after.CreatedAt = before.ID, before.UserID, before.CreatedAt
	after.ModifiedAt = time.Now()
	model, err := agentToModel(&after)
	if err != nil {
		return nil, err
	}
	if err := self.applyMutation(models.AuditResourceAgent, agentId, models.AuditActionUpdate, before, &after, func(tx *gorm.DB) error {
		return tx.Model(&agentModel{}).Where("\"id\" = ?", agentId).Updates(map[string]any{
			"modified_at": model.ModifiedAt, "name": model.Name, "enabled": model.Enabled,
			"instructions": model.Instructions, "language": model.Language, "knowledge_language": model.KnowledgeLanguage,
			"voice": model.Voice, "categories": model.Categories, "notifications": model.Notifications,
			"confirm": model.Confirm, "unattended_allowed_risks": model.UnattendedAllowedRisks, "ask_model": model.AskModel, "speech_voice": model.SpeechVoice, "daily_tokens": model.DailyTokens, "daily_cost": model.DailyCost,
			"operator_disabled_at": model.OperatorDisabledAt,
			"dream_from":           model.DreamFrom, "dream_until": model.DreamUntil,
			"dreamed_at":              model.DreamedAt,
			"dream_bootstrap":         model.DreamBootstrap,
			"is_suggestions_enabled":  model.IsSuggestionsEnabled,
			"is_alerts_enabled":       model.IsAlertsEnabled,
			"alert_quiet_start":       model.AlertQuietStart,
			"alert_quiet_end":         model.AlertQuietEnd,
			"alert_daily_most":        model.AlertDailyMost,
			"feed_destination":        model.FeedDestination,
			"look_around_weekday":     model.LookAroundWeekday,
			"look_around_time":        model.LookAroundTime,
			"reporting_currency_code": model.ReportingCurrencyCode,
			"tax_filing_status":       model.TaxFilingStatus,
			"tax_document_token":      model.TaxDocumentToken,
			"decayed_at":              model.DecayedAt,
		}).Error
	}); err != nil {
		return nil, err
	}
	return self.GetAgent(agentId)
}

// MarkAgentSpokeFirst records the agent's own bookkeeping about speaking
// first -- when it last did, when onboarding ended, until when it keeps
// quiet -- without going through UpdateAgent, whose every write is an
// audited change of the person's settings. A nil leaves that column alone.
func (self *transaction) MarkAgentSpokeFirst(agentId string, spokeFirstAt, onboardedAt, snoozedUntil *time.Time) error {
	updates := map[string]any{}
	if spokeFirstAt != nil {
		updates["spoke_first_at"] = *spokeFirstAt
	}
	if onboardedAt != nil {
		updates["onboarded_at"] = *onboardedAt
	}
	if snoozedUntil != nil {
		updates["speak_first_snoozed_until"] = *snoozedUntil
	}
	if len(updates) == 0 {
		return nil
	}
	return self.tx.Model(&agentModel{}).Where(`"id" = ?`, agentId).Updates(updates).Error
}

func (self *transaction) RestoreAgentSpokeFirstAt(agentId string, spokeFirstAt *time.Time) error {
	var value any
	if spokeFirstAt != nil {
		value = *spokeFirstAt
	}
	return self.tx.Model(&agentModel{}).Where(`"id" = ?`, agentId).Update("spoke_first_at", value).Error
}

func (self *transaction) ClaimAgentFollowUpBackfill(agentId string, at time.Time) (bool, error) {
	result := self.tx.Model(&agentModel{}).Where(`"id" = ? AND "follow_up_backfilled_at" IS NULL`, agentId).Update("follow_up_backfilled_at", at)
	return result.RowsAffected > 0, result.Error
}

func (self *transaction) MarkAgentFollowUpBackfilled(agentId string, at time.Time) error {
	return self.tx.Model(&agentModel{}).Where(`"id" = ?`, agentId).Update("follow_up_backfilled_at", at).Error
}

func (self *transaction) DeleteAgent(agentId string) error {
	before, err := self.GetAgent(agentId)
	if err != nil {
		return err
	}
	if before == nil {
		return ErrNotFound
	}
	return self.applyMutation(models.AuditResourceAgent, agentId, models.AuditActionDelete, before, nil, func(tx *gorm.DB) error {
		if err := tx.Where("\"agent_id\" = ?", agentId).Delete(&agentUsageModel{}).Error; err != nil {
			return err
		}
		// The chats the owner is in say their agent reads them and may be
		// asked in them; it is gone, and the sources and the conversations
		// that made it so go with it. Left set, a screen showed an agent in
		// the chat that is not there, and the others offered to ask it.
		if err := tx.Model(&chatMemberModel{}).Where(`"user_id" = ?`, before.UserID).
			Updates(map[string]any{"is_agent_reading": false, "is_agent_askable_by_others": false}).Error; err != nil {
			return err
		}
		return tx.Where("\"id\" = ?", agentId).Delete(&agentModel{}).Error
	})
}

func (self *transaction) ListAgents(options *Options) ([]*models.Agent, error) {
	var found []agentModel
	query := self.tx.Order("\"created_at\" ASC")
	if options != nil && options.Limit > 0 {
		query = query.Limit(int(options.Limit)).Offset(int(options.Offset))
	}
	if err := query.Find(&found).Error; err != nil {
		return nil, err
	}
	agents := make([]*models.Agent, 0, len(found))
	for index := range found {
		agent, err := agentFromModel(&found[index])
		if err != nil {
			return nil, err
		}
		agents = append(agents, agent)
	}
	return agents, nil
}

func (self *transaction) EnqueueAgentJob(job *models.AgentJob) (*models.AgentJob, error) {
	if job.AgentID == "" || job.Kind == "" {
		return nil, fmt.Errorf("db: a job needs an agent and a kind")
	}
	// One open job per agent, kind and subject: the index agent_job_open
	// is unique over the open statuses, so two deliveries of one thread
	// queuing at once insert one row between them, and the loser reads it.
	open := func() (*agentJobModel, error) {
		var existing agentJobModel
		result := self.tx.Where("\"agent_id\" = ? AND \"kind\" = ? AND \"subject_id\" = ? AND \"status\" IN ?", job.AgentID, string(job.Kind), job.SubjectID, []string{string(models.AgentJobQueued), string(models.AgentJobRunning)}).Limit(1).Find(&existing)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected > 0 {
			return &existing, nil
		}
		return nil, nil
	}
	if existing, err := open(); err != nil || existing != nil {
		if err != nil {
			return nil, err
		}
		return agentJobFromModel(existing), nil
	}
	model := &agentJobModel{
		ID:        newID(),
		CreatedAt: time.Now(),
		AgentID:   job.AgentID,
		MailboxID: job.MailboxID,
		Kind:      string(job.Kind),
		SubjectID: job.SubjectID,
		Status:    string(models.AgentJobQueued),
		NotBefore: job.NotBefore,
	}
	result := self.tx.Clauses(clause.OnConflict{DoNothing: true}).Create(model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		if existing, err := open(); err != nil || existing != nil {
			if err != nil {
				return nil, err
			}
			return agentJobFromModel(existing), nil
		}
	}
	return agentJobFromModel(model), nil
}

// backgroundLast puts what a person is waiting for ahead of the reading.
//
// The queue was the order things were made in and nothing else. A server
// works three jobs at once; the nightly reading holds one of those for as
// long as it runs, and a pass over a large source holds another for up to
// forty minutes. So while a hundred and fifty thousand documents are being
// read -- which is days, not minutes -- a message arriving found four
// ingest jobs in front of it and waited an hour to be triaged. The agent
// looked dead to the person whose agent it is.
//
// Within each band the order is still the order they were made in, and
// when nobody is waiting -- which is almost always -- this is exactly what
// it was. The reading is not starved by it either: what goes first is
// short by nature, a triage or an embedding, not another long pass.
var backgroundLast = fmt.Sprintf(`CASE WHEN "kind" IN ('%s', '%s', '%s') THEN 1 ELSE 0 END`,
	models.AgentJobIngest, models.AgentJobDream, models.AgentJobBackfill)

func (self *transaction) ClaimAgentJobs(instance string, limit int, now time.Time) ([]*models.AgentJob, error) {
	return self.ClaimAgentJobsKeepingRoom(instance, limit, limit, now)
}

// backgroundKinds are the long reading jobs backgroundLast puts last.
// backgroundKinds are the long jobs nobody is waiting on. Transcribing a
// recording is not one: the person who just recorded waits for it, and as
// background it sat behind two long ingests until one of them finished.
var backgroundKinds = []string{string(models.AgentJobIngest), string(models.AgentJobDream), string(models.AgentJobBackfill)}

// ClaimAgentJobsKeepingRoom keeps a slot from the reading. Putting what a
// person waits for first in the queue was not enough: with every slot
// held by a dream and two long ingests, a memory check the person had just
// asked for sat first in the queue for five minutes with nowhere to run.
func (self *transaction) ClaimAgentJobsKeepingRoom(instance string, limit, backgroundLimit int, now time.Time, shouldExcludeMailboxJobs ...bool) ([]*models.AgentJob, error) {
	if limit <= 0 {
		return nil, nil
	}
	var runningBackground int64
	if err := self.tx.Model(&agentJobModel{}).
		Where("\"status\" = ? AND \"claimed_by\" = ? AND \"kind\" IN ?", string(models.AgentJobRunning), instance, backgroundKinds).
		Count(&runningBackground).Error; err != nil {
		return nil, err
	}
	query := self.tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
		Where("\"status\" = ? AND (\"not_before\" IS NULL OR \"not_before\" <= ?)", string(models.AgentJobQueued), now)
	if len(shouldExcludeMailboxJobs) > 0 && shouldExcludeMailboxJobs[0] {
		query = query.Where("\"mailbox_id\" = ? AND \"kind\" NOT IN ?", "", []string{"triage", "research", "summarize", "embed", "reply", "send", "backfill"})
	}
	backgroundRoom := backgroundLimit - int(runningBackground)
	if backgroundRoom <= 0 {
		query = query.Where("\"kind\" NOT IN ?", backgroundKinds)
	}
	// Several pieces of one capture are transcribed at once, and a backlog
	// has plenty of them, so they get the same bound: a slot stays for the
	// triage or the answer somebody is waiting on.
	var runningRecording int64
	if err := self.tx.Model(&agentJobModel{}).
		Where("\"status\" = ? AND \"claimed_by\" = ? AND \"kind\" = ?", string(models.AgentJobRunning), instance, string(models.AgentJobRecording)).
		Count(&runningRecording).Error; err != nil {
		return nil, err
	}
	recordingRoom := backgroundLimit - int(runningRecording)
	if recordingRoom <= 0 {
		query = query.Where("\"kind\" <> ?", string(models.AgentJobRecording))
	}
	var due []agentJobModel
	if err := query.Order(backgroundLast).Order("\"created_at\" ASC").Limit(limit).Find(&due).Error; err != nil {
		return nil, err
	}
	// Of the reading found, only as many as there is room for.
	kept := due[:0]
	for _, job := range due {
		if job.Kind == string(models.AgentJobRecording) {
			if recordingRoom <= 0 {
				continue
			}
			recordingRoom--
		}
		if slices.Contains(backgroundKinds, job.Kind) {
			if backgroundRoom <= 0 {
				continue
			}
			backgroundRoom--
		}
		kept = append(kept, job)
	}
	due = kept
	jobs := make([]*models.AgentJob, 0, len(due))
	for index := range due {
		due[index].ClaimID = newID()
		if err := self.tx.Model(&agentJobModel{}).Where("\"id\" = ?", due[index].ID).Updates(map[string]any{
			"status": string(models.AgentJobRunning), "claimed_at": now, "claimed_by": instance, "claim_id": due[index].ClaimID, "finished_at": nil, "attempts": gorm.Expr("\"attempts\" + 1"),
		}).Error; err != nil {
			return nil, err
		}
		due[index].Status = string(models.AgentJobRunning)
		due[index].ClaimedAt = &now
		due[index].ClaimedBy = instance
		due[index].Attempts++
		jobs = append(jobs, agentJobFromModel(&due[index]))
	}
	return jobs, nil
}

func (self *transaction) FinishAgentJob(jobId, claimId string, outcome *AgentJobOutcome) (bool, error) {
	if claimId == "" || outcome == nil || outcome.FailureCount < 0 {
		return false, ErrInvalidArguments
	}
	switch outcome.JobStatus {
	case models.AgentJobQueued, models.AgentJobDone, models.AgentJobDead, models.AgentJobCancelled:
	default:
		return false, ErrInvalidArguments
	}
	updates := map[string]any{
		"status": string(outcome.JobStatus), "error": outcome.ErrorMessage,
		"not_before": outcome.NotBefore, "failure_count": outcome.FailureCount,
		"claim_id": "", "finished_at": outcome.FinishedAt,
	}
	if outcome.JobStatus == models.AgentJobQueued {
		updates["claimed_at"] = nil
		updates["claimed_by"] = ""
		updates["finished_at"] = nil
	}
	updated := self.tx.Model(&agentJobModel{}).
		Where("id = ? AND status = ? AND claim_id = ?", jobId, string(models.AgentJobRunning), claimId).
		Updates(updates)
	return updated.RowsAffected == 1, updated.Error
}

func (self *transaction) RenewAgentJobClaim(jobId, claimId string, at time.Time) (bool, error) {
	if claimId == "" {
		return false, ErrInvalidArguments
	}
	updated := self.tx.Model(&agentJobModel{}).
		Where("id = ? AND status = ? AND claim_id = ?", jobId, string(models.AgentJobRunning), claimId).
		Update("claimed_at", at)
	return updated.RowsAffected == 1, updated.Error
}

func (self *transaction) PostponeAgentJob(jobId string, notBefore time.Time) error {
	return self.tx.Model(&agentJobModel{}).
		Where("id = ? AND status = ? AND (not_before IS NULL OR not_before < ?)", jobId, string(models.AgentJobQueued), notBefore).
		Update("not_before", notBefore).Error
}

func (self *transaction) RetryAgentJob(jobId string) (bool, error) {
	updated := self.tx.Model(&agentJobModel{}).
		Where("id = ? AND status IN ?", jobId, []string{string(models.AgentJobDead), string(models.AgentJobCancelled)}).
		Updates(map[string]any{
			"status": string(models.AgentJobQueued), "error": "", "not_before": nil,
			"failure_count": 0, "claim_id": "", "claimed_at": nil, "claimed_by": "", "finished_at": nil,
		})
	return updated.RowsAffected == 1, updated.Error
}

func (self *transaction) RetryAgentJobs(kind models.AgentJobKind, diedSince time.Time) (int64, error) {
	// At most one open job exists for an agent, kind and subject (the unique
	// index agent_job_open), but dead rows are not bounded the same way:
	// recurring work leaves one for each failed run, and the work may have
	// been queued again since. Putting every dead row back would break the
	// index and roll the whole retry back, so each key is reopened once,
	// from its newest dead row, and not at all while it has open work.
	//
	// A key whose newest dead row died before diedSince is left alone, and
	// so are the kinds that send something to somebody unless the kind is
	// named: a send that died weeks ago would otherwise send that mail now.
	kindFilter := ""
	arguments := []any{string(models.AgentJobDead), diedSince}
	if kind != "" {
		kindFilter = " AND dead.kind = ?"
		arguments = append(arguments, string(kind))
	} else {
		outwardKinds := make([]string, 0, len(models.AgentJobKindsActingOutward))
		for _, outwardKind := range models.AgentJobKindsActingOutward {
			outwardKinds = append(outwardKinds, string(outwardKind))
		}
		kindFilter = " AND dead.kind NOT IN ?"
		arguments = append(arguments, outwardKinds)
	}
	arguments = append(arguments, string(models.AgentJobQueued), string(models.AgentJobRunning))
	updated := self.tx.Exec(`UPDATE agent_job SET status = 'queued', error = '', not_before = NULL,
			failure_count = 0, claim_id = '', claimed_at = NULL, claimed_by = '', finished_at = NULL
		WHERE id IN (
			SELECT DISTINCT ON (dead.agent_id, dead.kind, dead.subject_id) dead.id
			FROM agent_job dead
			WHERE dead.status = ? AND dead.finished_at >= ?`+kindFilter+`
			AND NOT EXISTS (
				SELECT 1 FROM agent_job open
				WHERE open.agent_id = dead.agent_id AND open.kind = dead.kind
				AND open.subject_id = dead.subject_id AND open.status IN (?, ?)
			)
			ORDER BY dead.agent_id, dead.kind, dead.subject_id, dead.finished_at DESC NULLS LAST, dead.id DESC
		)`, arguments...)
	return updated.RowsAffected, updated.Error
}

func (self *transaction) ReleaseAgentJobsWaitingForAllowance(words string, now time.Time) (int64, error) {
	if words == "" {
		return 0, nil
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(words) + "%"
	// Spread over a minute, as a limit puts them off: hundreds of jobs
	// waiting on one plan must not all start in the same second.
	updated := self.tx.Exec(`UPDATE agent_job SET not_before = ?::timestamptz + random() * interval '1 minute'
		WHERE status = ? AND not_before > ? AND error LIKE ? ESCAPE '\'`,
		now, string(models.AgentJobQueued), now.Add(time.Minute), pattern)
	return updated.RowsAffected, updated.Error
}

func (self *transaction) ReleaseStaleAgentJobs(before time.Time) (int64, error) {
	// Every kind but the night, the ingest and background work, which
	// have bounds of their own: a night of forty minutes was put back at fifteen while still
	// running, and a second night started beside it. An ingest page of
	// a large source read through a script took twenty-four minutes,
	// was put back at fifteen, and ran a second time beside the first --
	// and with both holding a slot the night could not claim one.
	result := self.tx.Model(&agentJobModel{}).Where("\"status\" = ? AND \"claimed_at\" < ? AND \"kind\" NOT IN ?", string(models.AgentJobRunning), before, []string{string(models.AgentJobDream), string(models.AgentJobIngest), string(models.AgentJobBackground), string(models.AgentJobRecording)}).Updates(map[string]any{
		"status": string(models.AgentJobQueued), "claimed_at": nil, "claimed_by": "", "claim_id": "",
	})
	return result.RowsAffected, result.Error
}

func (self *transaction) ReleaseStaleAgentJobsOfKind(kind models.AgentJobKind, before time.Time) (int64, error) {
	result := self.tx.Model(&agentJobModel{}).Where("\"status\" = ? AND \"claimed_at\" < ? AND \"kind\" = ?", string(models.AgentJobRunning), before, string(kind)).Updates(map[string]any{
		"status": string(models.AgentJobQueued), "claimed_at": nil, "claimed_by": "", "claim_id": "",
	})
	return result.RowsAffected, result.Error
}

func (self *transaction) ReleaseAgentJobsClaimedBy(instance string) (int64, error) {
	if instance == "" {
		return 0, nil
	}
	result := self.tx.Model(&agentJobModel{}).Where("\"status\" = ? AND \"claimed_by\" = ?", string(models.AgentJobRunning), instance).Updates(map[string]any{
		"status": string(models.AgentJobQueued), "claimed_at": nil, "claimed_by": "", "claim_id": "",
	})
	return result.RowsAffected, result.Error
}

func (self *transaction) CancelAgentJobs(agentId, mailboxId string) (int64, error) {
	query := self.tx.Model(&agentJobModel{}).Where("\"agent_id\" = ? AND \"status\" = ?", agentId, string(models.AgentJobQueued))
	if mailboxId != "" {
		query = query.Where("\"mailbox_id\" = ?", mailboxId)
	}
	result := query.Updates(map[string]any{"status": string(models.AgentJobCancelled), "finished_at": time.Now()})
	return result.RowsAffected, result.Error
}

func (self *transaction) GetAgentJob(jobId string) (*models.AgentJob, error) {
	var model agentJobModel
	result := self.tx.Where("\"id\" = ?", jobId).Limit(1).Find(&model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return agentJobFromModel(&model), nil
}

func (self *transaction) agentJobQuery(filter *AgentJobFilter) *gorm.DB {
	query := self.tx.Model(&agentJobModel{})
	if filter == nil {
		return query
	}
	if filter.AgentID != "" {
		query = query.Where("\"agent_id\" = ?", filter.AgentID)
	}
	if len(filter.Statuses) > 0 {
		statuses := make([]string, 0, len(filter.Statuses))
		for _, status := range filter.Statuses {
			statuses = append(statuses, string(status))
		}
		query = query.Where("\"status\" IN ?", statuses)
	}
	if len(filter.Kinds) > 0 {
		kinds := make([]string, 0, len(filter.Kinds))
		for _, kind := range filter.Kinds {
			kinds = append(kinds, string(kind))
		}
		query = query.Where("\"kind\" IN ?", kinds)
	}
	if filter.SubjectID != "" {
		query = query.Where("\"subject_id\" = ?", filter.SubjectID)
	}
	if !filter.Since.IsZero() {
		query = query.Where("\"created_at\" >= ?", filter.Since)
	}
	return query
}

func (self *transaction) ListAgentJobs(filter *AgentJobFilter, options *Options) ([]*models.AgentJob, error) {
	var found []agentJobModel
	query := self.agentJobQuery(filter).Order("\"created_at\" DESC, \"id\" DESC")
	if options != nil && options.Limit > 0 {
		query = query.Limit(int(options.Limit)).Offset(int(options.Offset))
	}
	if err := query.Find(&found).Error; err != nil {
		return nil, err
	}
	jobs := make([]*models.AgentJob, 0, len(found))
	for index := range found {
		jobs = append(jobs, agentJobFromModel(&found[index]))
	}
	return jobs, nil
}

func (self *transaction) CountAgentJobs(filter *AgentJobFilter) (int64, error) {
	var count int64
	err := self.agentJobQuery(filter).Count(&count).Error
	return count, err
}

func (self *transaction) ScavengeAgentJobs(before time.Time) (int64, error) {
	result := self.tx.Where("\"status\" IN ? AND \"finished_at\" < ?", []string{string(models.AgentJobDone), string(models.AgentJobDead), string(models.AgentJobCancelled)}, before).Delete(&agentJobModel{})
	return result.RowsAffected, result.Error
}

func (self *transaction) PutAgentUsage(usage *AgentUsage) error {
	if usage == nil || usage.AgentID == "" {
		return nil
	}
	timestamp := models.DiscretizeTimestamp(models.HourlyInterval, uint64(usage.At.Unix()))
	values := make(pq.Int64Array, models.AgentUsageValueCount)
	for index, value := range usage.Values {
		if index < len(values) {
			values[index] = int64(value)
		}
	}
	// One statement, so two runs writing the same hour add up rather than
	// one of them failing: the row is inserted, or its values are summed
	// element by element with what arrived.
	return self.tx.Exec(`INSERT INTO "agent_usage" ("backend_id", "agent_id", "mailbox_id", "model", "kind", "interval", "timestamp", "values")
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT ("backend_id", "agent_id", "mailbox_id", "model", "kind", "interval", "timestamp") DO UPDATE SET "values" = ARRAY(
			SELECT COALESCE(mine.value, 0) + COALESCE(theirs.value, 0)
			FROM unnest("agent_usage"."values") WITH ORDINALITY AS mine(value, position)
			FULL OUTER JOIN unnest(EXCLUDED."values") WITH ORDINALITY AS theirs(value, position) USING (position)
			ORDER BY position)`,
		self.database.settings.BackendID, usage.AgentID, usage.MailboxID, usage.Model, usage.Kind, models.HourlyInterval, timestamp, values).Error
}

func totalsFromOrdinals(rows []struct {
	Key        string
	Ordinality uint64
	Value      int64
}) map[string]models.AgentUsageTotals {
	totals := map[string]models.AgentUsageTotals{}
	for _, row := range rows {
		total := totals[row.Key]
		switch row.Ordinality - 1 {
		case models.AgentUsagePromptTokens:
			total.PromptTokens += row.Value
		case models.AgentUsageCompletionTokens:
			total.CompletionTokens += row.Value
		case models.AgentUsageCacheReadTokens:
			total.CacheReadTokens += row.Value
		case models.AgentUsageCacheWriteTokens:
			total.CacheWriteTokens += row.Value
		case models.AgentUsageAudioInputTokens:
			total.AudioInputTokens += row.Value
		case models.AgentUsageCalls:
			total.Calls += row.Value
		}
		totals[row.Key] = total
	}
	return totals
}

func (self *transaction) SumAgentUsage(agentId string, since time.Time) (models.AgentUsageTotals, error) {
	rows, err := self.QueryAgentUsage(agentId, since, time.Time{}, "")
	if err != nil {
		return models.AgentUsageTotals{}, err
	}
	var totals models.AgentUsageTotals
	for _, row := range rows {
		totals.PromptTokens += row.Totals.PromptTokens
		totals.CompletionTokens += row.Totals.CompletionTokens
		totals.CacheReadTokens += row.Totals.CacheReadTokens
		totals.CacheWriteTokens += row.Totals.CacheWriteTokens
		totals.AudioInputTokens += row.Totals.AudioInputTokens
		totals.Calls += row.Totals.Calls
	}
	return totals, nil
}

// usageKeyExpression is what a grouping selects as its key.
func usageKeyExpression(by string) (string, error) {
	switch by {
	case "day":
		return `to_char(to_timestamp("timestamp"), 'YYYY-MM-DD')`, nil
	case "kind":
		return `"kind"`, nil
	case "mailbox":
		return `"mailbox_id"`, nil
	case "model":
		return `"model"`, nil
	case "agent":
		return `"agent_id"`, nil
	case "":
		return "''", nil
	}
	return "", fmt.Errorf("db: %q is not a usage grouping", by)
}

// usageWhere bounds a usage query to one agent and a period.
func usageWhere(agentId string, since, until time.Time) ([]string, []any) {
	where := []string{`"interval" = ?`, `"timestamp" >= ?`}
	arguments := []any{models.HourlyInterval, models.DiscretizeTimestamp(models.HourlyInterval, uint64(since.Unix()))}
	if !until.IsZero() {
		where = append(where, `"timestamp" < ?`)
		arguments = append(arguments, uint64(until.Unix()))
	}
	if agentId != "" {
		where = append(where, `"agent_id" = ?`)
		arguments = append(arguments, agentId)
	}
	return where, arguments
}

func (self *transaction) QueryAgentUsage(agentId string, since, until time.Time, by string) ([]models.AgentUsageRow, error) {
	keyExpression, err := usageKeyExpression(by)
	if err != nil {
		return nil, err
	}
	where, arguments := usageWhere(agentId, since, until)
	var rows []struct {
		Key        string
		Ordinality uint64
		Value      int64
	}
	query := fmt.Sprintf(`SELECT %s AS "key", "ordinality", SUM("unnest") AS "value" FROM "agent_usage", unnest("values") WITH ORDINALITY WHERE %s GROUP BY "key", "ordinality" ORDER BY "key", "ordinality"`, keyExpression, strings.Join(where, " AND "))
	if err := self.tx.Raw(query, arguments...).Find(&rows).Error; err != nil {
		return nil, err
	}
	totals := totalsFromOrdinals(rows)
	keys := make([]string, 0, len(totals))
	for key := range totals {
		keys = append(keys, key)
	}
	sortStrings(keys)
	result := make([]models.AgentUsageRow, 0, len(keys))
	for _, key := range keys {
		result = append(result, models.AgentUsageRow{Key: key, Totals: totals[key]})
	}
	return result, nil
}

// QueryAgentUsageByModel is QueryAgentUsage with the model kept beside
// the key, so a caller that knows what the models cost can add up what a
// period was worth as well as what it used. Grouping by both in the one
// query is what keeps a table of thirty days from being thirty queries.
func (self *transaction) QueryAgentUsageByModel(agentId string, since, until time.Time, by string) ([]models.AgentUsageModelRow, error) {
	keyExpression, err := usageKeyExpression(by)
	if err != nil {
		return nil, err
	}
	where, arguments := usageWhere(agentId, since, until)
	var rows []struct {
		Key        string
		Model      string
		Ordinality uint64
		Value      int64
	}
	query := fmt.Sprintf(
		`SELECT %s AS "key", "model" AS "model", "ordinality", SUM("unnest") AS "value" FROM "agent_usage", unnest("values") WITH ORDINALITY WHERE %s GROUP BY "key", "model", "ordinality" ORDER BY "key", "model", "ordinality"`,
		keyExpression, strings.Join(where, " AND "))
	if err := self.tx.Raw(query, arguments...).Find(&rows).Error; err != nil {
		return nil, err
	}
	type pair struct{ key, model string }
	totals := map[pair]models.AgentUsageTotals{}
	order := make([]pair, 0, len(rows))
	for _, row := range rows {
		at := pair{row.Key, row.Model}
		total, seen := totals[at]
		if !seen {
			order = append(order, at)
		}
		switch row.Ordinality - 1 {
		case models.AgentUsagePromptTokens:
			total.PromptTokens += row.Value
		case models.AgentUsageCompletionTokens:
			total.CompletionTokens += row.Value
		case models.AgentUsageCacheReadTokens:
			total.CacheReadTokens += row.Value
		case models.AgentUsageCacheWriteTokens:
			total.CacheWriteTokens += row.Value
		case models.AgentUsageAudioInputTokens:
			total.AudioInputTokens += row.Value
		case models.AgentUsageCalls:
			total.Calls += row.Value
		}
		totals[at] = total
	}
	result := make([]models.AgentUsageModelRow, 0, len(order))
	for _, at := range order {
		result = append(result, models.AgentUsageModelRow{Key: at.key, Model: at.model, Totals: totals[at]})
	}
	return result, nil
}

// ScavengeAgentUsage removes usage older than a time. Nothing calls it:
// the worker's hourly sweep takes transcripts, jobs, replies and files, and
// deliberately leaves usage, which is what a year of spending is added up
// from. It is here for an operator who one day wants a retention on it.
func (self *transaction) ScavengeAgentUsage(before time.Time) (int64, error) {
	result := self.tx.Where("\"timestamp\" < ?", uint64(before.Unix())).Delete(&agentUsageModel{})
	return result.RowsAffected, result.Error
}

func (self *transaction) TouchUserLocation(userId, timezone, locale string, isLocaleChosen bool, at time.Time) error {
	if userId == "" {
		return nil
	}
	updates := map[string]any{"timezone_seen_at": at}
	if locale != "" && isLocaleChosen {
		updates["locale_seen"] = locale
	} else if locale != "" {
		updates["locale_seen"] = gorm.Expr(`CASE WHEN COALESCE("locale_seen", '') = '' THEN ? ELSE "locale_seen" END`, locale)
	}
	if timezone != "" {
		// Only while the account follows the browser; a pinned zone stays.
		updates["timezone"] = gorm.Expr(`CASE WHEN "timezone_mode" = 'fixed' THEN "timezone" ELSE ? END`, timezone)
	}
	return self.tx.Model(&userModel{}).Where("\"id\" = ?", userId).Updates(updates).Error
}

func sortStrings(values []string) {
	for index := 1; index < len(values); index++ {
		for at := index; at > 0 && values[at] < values[at-1]; at-- {
			values[at], values[at-1] = values[at-1], values[at]
		}
	}
}
