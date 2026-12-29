package db

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/models/privateturn"
)

// InsightOperation is what the agent worked out about messages, and the
// transcripts of it working.
type InsightOperation interface {
	// PutMailInsight writes sorting fields, preserving existing proposals and
	// research notes. New insights may include initial proposals and notes.
	PutMailInsight(insight *models.MailInsight) error

	// SetMailInsightNotes writes what research found onto an insight.
	SetMailInsightNotes(mailId, mailboxId, notes, runId string) error

	// GetMailInsights reads the insights a mailbox has for these messages,
	// by mail id.
	GetMailInsights(mailboxId string, mailIds []string) (map[string]*models.MailInsight, error)

	// ListAgentConversationActivityBetween is what was said with the agent in
	// a stretch of time: for each of the person's own conversations (the main
	// one and the named ones, not a run's transcript or a chat) that had a
	// message from the person, or an answer in words, created from from up to
	// but not including until, how many such messages and the times of the
	// first and the last, earliest first.
	ListAgentConversationActivityBetween(agentId string, from, until time.Time) ([]*AgentConversationActivity, error)
	LockMailInsight(mailboxId, mailId string) (*models.MailInsight, error)
	SetMailProposalStatus(mailboxId, mailId string, index int, proposalStatus string) error
	ReplaceMailProposals(mailboxId, mailId string, proposals []models.MailProposal) error

	// ListMailWithoutInsight is the newest messages of a mailbox — in any
	// folder but Junk, Trash, Drafts and Sent, since a rule may have filed
	// a message before the agent saw it — that have no insight yet, for a
	// backfill.
	ListMailWithoutInsight(mailboxId string, limit int) ([]string, error)

	// ListMailToTriageAgain is ListMailWithoutInsight for the sweep that
	// catches up after an outage, which runs every few minutes and so must
	// not offer the same message forever: it leaves out a message that
	// already has a triage job of the agent that ended (done, dead or
	// cancelled), and, when addedSince is not zero, one added to the mailbox
	// or received before then. A job that is still queued or running is not left out;
	// queueing it again finds it.
	ListMailToTriageAgain(mailboxId, agentId string, addedSince time.Time, limit int) ([]string, error)

	// GetFirstMailInsightAt is when the first insight of a mailbox was
	// written, and false when it has none.
	GetFirstMailInsightAt(mailboxId string) (time.Time, bool, error)

	// ListMailInsightHeads is the newest messages of a mailbox received
	// since the moment given that have an insight, with just enough of it
	// to choose from: the category, whether sorting asked for an extract,
	// and the subject. Only messages still in a folder that is not Junk,
	// Trash, Drafts or Sent, and whose category is not one of those left
	// out. For the one look back over past mail for follow-ups.
	ListMailInsightHeads(mailboxId string, since time.Time, leftOutCategories []string, limit int) ([]*MailInsightHead, error)

	// DeleteMailInsights forgets everything a mailbox was told.
	DeleteMailInsights(mailboxId string) (int64, error)

	// PutThreadSummary writes or replaces a conversation's summary.
	PutThreadSummary(summary *models.ThreadSummary) error

	// GetThreadSummary reads a conversation's summary, nil when there is
	// none.
	GetThreadSummary(mailboxId, threadId string) (*models.ThreadSummary, error)

	// DeleteThreadSummaries forgets every summary a mailbox has.
	DeleteThreadSummaries(mailboxId string) (int64, error)

	CreateAgentConversation(conversation *models.AgentConversation) (*models.AgentConversation, error)
	// MainAgentConversation is the agent's one continuous conversation,
	// made with the given surface the first time it is needed.
	MainAgentConversation(agentId string, surface string) (*models.AgentConversation, error)
	// FreshMainAgentConversation starts a new main conversation; the old one
	// becomes a named one, due for a title.
	FreshMainAgentConversation(agentId string, surface string) (*models.AgentConversation, error)
	GetAgentConversation(conversationId string) (*models.AgentConversation, error)
	// MarkAgentConversationSpoken records that a turn in the conversation
	// was spoken on a call, at the time given.
	MarkAgentConversationSpoken(conversationId string, at time.Time) error

	// FindAgentConversationBySubject is the newest conversation of a kind
	// whose subject is the one given, not archived, or nil.
	FindAgentConversationBySubject(agentId string, kind models.AgentConversationKind, subjectId string) (*models.AgentConversation, error)

	// UpdateAgentConversation changes a conversation. When its goal becomes
	// met, the ideas it was carrying out are done, and started again when
	// it is taken back up.
	UpdateAgentConversation(conversationId string, modify func(*models.AgentConversation) error) (*models.AgentConversation, error)

	ListAgentConversations(agentId string, kinds []models.AgentConversationKind, options *Options) ([]*models.AgentConversation, error)

	// ListAgentRuns is the runs, newest first, narrowed by the filter and
	// paged by the options; CountAgentRuns is how many the filter leaves.
	// An empty agent is every agent's, for an operator.
	ListAgentRuns(agentId string, filter *AgentRunFilter, options *Options) ([]*models.AgentConversation, error)
	CountAgentRuns(agentId string, filter *AgentRunFilter) (int64, error)

	// SumAgentRunUsage is what each of these conversations cost: every
	// message's usage added up, keyed by conversation.
	SumAgentRunUsage(conversationIds []string) (map[string]models.AgentUsageNote, error)

	// SumAgentMessageCost is what every run of an agent has cost, from
	// the usage on its messages: what a scenario run has spent so far.
	SumAgentMessageCost(agentId string) (float64, error)

	// SumAgentDreamCost is what each of these dreams cost, keyed by
	// dream: its job's model calls made while it ran. By its own hours
	// rather than its whole job, because a dream a restart cut short and
	// the dream that took the job up again share one job.
	SumAgentDreamCost(dreams []*models.AgentDream) (map[string]float64, error)
	DeleteAgentConversation(conversationId string) error

	// SearchAgentConversations finds a person's conversations by words in
	// the title or in what was said, newest first, archived ones included.
	// What was said in a private turn (see privateturn) is searched only with
	// isPrivateIncluded, which is for the person's own screen: a search that
	// says where some words are is a way to read them out one letter at a time.
	SearchAgentConversations(agentId, query string, limit int, isPrivateIncluded bool) ([]*models.AgentConversation, error)

	// ListAgentConversationsToRemember is every conversation with
	// something said in it that no remember run has read yet, quiet since
	// the moment given so that one still being typed into is left alone.
	ListAgentConversationsToRemember(quietSince time.Time, limit int) ([]*models.AgentConversation, error)

	// MarkAgentConversationRemembered records how far a remember run got.
	// Called in the same transaction as the facts it wrote.
	MarkAgentConversationRemembered(conversationId, messageId string, at time.Time) error

	// ListAgentConversationsToDescribe is every conversation quiet since
	// the given time with something said since it was last described.
	ListAgentConversationsToDescribe(quietSince time.Time, limit int) ([]*models.AgentConversation, error)

	// ListAgentConversationsToCompact is every conversation a person talks
	// in (main, named and goal ones, not archived) last used between
	// activeSince and quietSince whose messages since its last compaction
	// hold more than minimumBytes, the most recently used first.
	ListAgentConversationsToCompact(activeSince, quietSince time.Time, minimumBytes, limit int) ([]*models.AgentConversation, error)

	// ListDueAgentGoals is every conversation whose goal is working and
	// whose next turn is due.
	ListDueAgentGoals(now time.Time, limit int) ([]*models.AgentConversation, error)

	// ScavengeAgentConversations removes run transcripts older than the
	// given time.
	ScavengeAgentConversations(kind models.AgentConversationKind, before time.Time) (int64, error)

	AppendAgentMessage(message *models.AgentMessage) (*models.AgentMessage, error)
	// ReplaceAgentMessageContent rewrites one message's text, in a
	// conversation, such as a compaction's note as it reads further.
	ReplaceAgentMessageContent(conversationId, messageId, content string) error
	// RedactAgentConversationMessages rewrites the text of a conversation's
	// messages through redact, answering how many changed: a run that read
	// a person's taxpayer number off a picture keeps no more of it than its
	// last four digits.
	RedactAgentConversationMessages(conversationId string, redact func(string) string) (int, error)
	// ListAgentMessages is a conversation's messages, oldest first, each
	// with its reactions.
	ListAgentMessages(conversationId string, options *Options) ([]*models.AgentMessage, error)
	// ListLatestAgentMessages is the newest limit messages of a
	// conversation, oldest first, without their reactions.
	ListLatestAgentMessages(conversationId string, limit int) ([]*models.AgentMessage, error)
	// GetAgentConversationMessage is one message of the conversation
	// given, with its reactions, or nil when the conversation has no
	// message by that id.
	GetAgentConversationMessage(conversationId, messageId string) (*models.AgentMessage, error)
	// ListAgentOwnTurnAnswers is what the agent answered in a conversation
	// in turns of its own -- its last word of each round, never a round
	// that went on to call a tool -- after the message given and before
	// the moment given, oldest first. A turn of its own is one whose
	// opening message carries one of models.OwnTurnMarkers: nobody wrote
	// to it, so nobody's chat followed it.
	ListAgentOwnTurnAnswers(conversationId, afterMessageId string, before time.Time, limit int) ([]*models.AgentMessage, error)

	// ListAgentOwnTurnFiles is the answers of share_file in turns of the
	// agent's own in a conversation, after the first message given and up to
	// and including the second, oldest first: the files it handed the person
	// there, which a chat app is sent beside what the agent said.
	ListAgentOwnTurnFiles(conversationId, afterMessageId, throughMessageId string) ([]*models.AgentMessage, error)
	// LastAgentMessageID is the newest message of a conversation written
	// before the moment given, or empty.
	LastAgentMessageID(conversationId string, before time.Time) (string, error)
	// HasAgentToolAnswerContaining says whether a tool's answer in the
	// conversation holds any of the texts: what a page, a search or a
	// message showed the agent, as opposed to what the agent wrote.
	HasAgentToolAnswerContaining(conversationId string, texts ...string) (bool, error)
	// LastAgentPersonMessageAt is when the person last wrote in the
	// conversation: their own words, not a goal check-in the agent was
	// handed as a user turn. Nil when they never have.
	LastAgentPersonMessageAt(conversationId string) (*time.Time, error)
	// LastAgentPersonWordAt is when the person last wrote to this agent in
	// any of their own conversations: their words, not a goal check-in.
	// Nil when they never have.
	LastAgentPersonWordAt(agentId string) (*time.Time, error)

	// GetAgentPersonWordAfter is the first thing the person wrote in a
	// conversation after a message and before a moment, passing over the
	// turns the agent opened itself. Nil when they wrote nothing.
	GetAgentPersonWordAfter(conversationId, afterMessageId string, before time.Time) (*models.AgentMessage, error)
}

type mailInsightModel struct {
	MailID        string    `gorm:"column:mail_id;primaryKey"`
	MailboxID     string    `gorm:"column:mailbox_id;primaryKey"`
	AgentID       string    `gorm:"column:agent_id"`
	Category      string    `gorm:"column:category"`
	Priority      string    `gorm:"column:priority"`
	NeedsReply    bool      `gorm:"column:needs_reply"`
	ResearchAsked bool      `gorm:"column:research_asked"`
	Summary       string    `gorm:"column:summary"`
	ActionItems   []byte    `gorm:"column:action_items;type:jsonb"`
	ExtractAsked  bool      `gorm:"column:extract_asked"`
	Proposals     []byte    `gorm:"column:proposals;type:jsonb"`
	Notes         string    `gorm:"column:notes"`
	NotesRunID    string    `gorm:"column:notes_run_id"`
	AlertSignal   string    `gorm:"column:alert_signal"`
	AlertReason   string    `gorm:"column:alert_reason"`
	Model         string    `gorm:"column:model"`
	RunID         string    `gorm:"column:run_id"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (mailInsightModel) TableName() string { return "mail_insight" }

type agentConversationModel struct {
	ID               string     `gorm:"column:id;primaryKey"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	ModifiedAt       time.Time  `gorm:"column:modified_at"`
	AgentID          string     `gorm:"column:agent_id"`
	MailboxID        string     `gorm:"column:mailbox_id"`
	Kind             string     `gorm:"column:kind"`
	Title            string     `gorm:"column:title"`
	Summary          string     `gorm:"column:summary"`
	TitledBy         string     `gorm:"column:titled_by"`
	DescribedAt      *time.Time `gorm:"column:described_at"`
	JobID            string     `gorm:"column:job_id"`
	JobKind          string     `gorm:"column:job_kind"`
	SubjectID        string     `gorm:"column:subject_id"`
	Surface          string     `gorm:"column:surface"`
	ArchivedAt       *time.Time `gorm:"column:archived_at"`
	LastAt           time.Time  `gorm:"column:last_at"`
	CompactedThrough string     `gorm:"column:compacted_through"`

	// How far a remember run has read. See migration 0067.
	RememberedThrough string     `gorm:"column:remembered_through"`
	RememberedAt      *time.Time `gorm:"column:remembered_at"`

	// The goal the agent keeps working toward in this conversation. See
	// migration 0083.
	Goal       string     `gorm:"column:goal"`
	GoalTitle  string     `gorm:"column:goal_title"`
	GoalState  string     `gorm:"column:goal_state"`
	GoalNote   string     `gorm:"column:goal_note"`
	GoalNextAt *time.Time `gorm:"column:goal_next_at"`
	GoalSetAt  *time.Time `gorm:"column:goal_set_at"`

	GoalSurfacedAt *time.Time `gorm:"column:goal_surfaced_at"`

	// When a turn in it was last spoken on a call. See migration 0292.
	LastSpokenAt *time.Time `gorm:"column:last_spoken_at"`

	GoalOriginConversationID *string `gorm:"column:goal_origin_conversation_id"`

	// The times a goal takes its turns at, the mail it waits for and what
	// came, who wrote it, and whether a turn's first card notifies. See
	// migration 0281.
	GoalTimes                []byte `gorm:"column:goal_times;type:jsonb"`
	GoalMailConditions       []byte `gorm:"column:goal_mail_conditions;type:jsonb"`
	GoalMailArrivals         []byte `gorm:"column:goal_mail_arrivals;type:jsonb"`
	GoalWrittenBy            string `gorm:"column:goal_written_by"`
	GoalEmoji                string `gorm:"column:goal_emoji"`
	IsGoalNotifiedWhenPosted bool   `gorm:"column:is_goal_notified_when_posted"`

	// The chat a conversation of the kind chat is a member's own for. See
	// migration 0194.
	ChatID *string `gorm:"column:chat_id"`
}

func (agentConversationModel) TableName() string { return "agent_conversation" }

type agentMessageModel struct {
	ID             string    `gorm:"column:id;primaryKey"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	ConversationID string    `gorm:"column:conversation_id"`
	Role           string    `gorm:"column:role"`
	Content        string    `gorm:"column:content"`
	ToolCalls      []byte    `gorm:"column:tool_calls;type:jsonb"`
	ToolCallID     string    `gorm:"column:tool_call_id"`
	Name           string    `gorm:"column:name"`
	Usage          []byte    `gorm:"column:usage;type:jsonb"`
	Attachments    []byte    `gorm:"column:attachments;type:jsonb"`
	References     []byte    `gorm:"column:references;type:jsonb"`
}

func (agentMessageModel) TableName() string { return "agent_message" }

func insightFromModel(model *mailInsightModel) (*models.MailInsight, error) {
	insight := &models.MailInsight{
		MailID:        model.MailID,
		MailboxID:     model.MailboxID,
		AgentID:       model.AgentID,
		Category:      model.Category,
		Priority:      model.Priority,
		NeedsReply:    model.NeedsReply,
		ResearchAsked: model.ResearchAsked,
		ExtractAsked:  model.ExtractAsked,
		Summary:       model.Summary,
		ActionItems:   []string{},
		Proposals:     []models.MailProposal{},
		Notes:         model.Notes,
		NotesRunID:    model.NotesRunID,
		AlertSignal:   model.AlertSignal,
		AlertReason:   model.AlertReason,
		Model:         model.Model,
		RunID:         model.RunID,
		CreatedAt:     model.CreatedAt.In(time.Local),
	}
	if err := decodeJSON(model.Proposals, &insight.Proposals); err != nil {
		return nil, err
	}
	if insight.Proposals == nil {
		insight.Proposals = []models.MailProposal{}
	}
	if err := decodeJSON(model.ActionItems, &insight.ActionItems); err != nil {
		return nil, fmt.Errorf("db: cannot read the action items of insight %q: %w", model.MailID, err)
	}
	if insight.ActionItems == nil {
		insight.ActionItems = []string{}
	}
	return insight, nil
}

func (self *transaction) PutMailInsight(insight *models.MailInsight) error {
	if insight.MailID == "" || insight.MailboxID == "" {
		return fmt.Errorf("db: an insight needs a message and a mailbox")
	}
	items := insight.ActionItems
	if items == nil {
		items = []string{}
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	proposals := insight.Proposals
	if proposals == nil {
		proposals = []models.MailProposal{}
	}
	encodedProposals, err := json.Marshal(proposals)
	if err != nil {
		return err
	}
	alertSignal := insight.AlertSignal
	if alertSignal == "" {
		alertSignal = models.AlertSignalNone
	}
	model := &mailInsightModel{
		MailID:        insight.MailID,
		MailboxID:     insight.MailboxID,
		AgentID:       insight.AgentID,
		Category:      insight.Category,
		Priority:      insight.Priority,
		NeedsReply:    insight.NeedsReply,
		ResearchAsked: insight.ResearchAsked,
		Summary:       insight.Summary,
		ActionItems:   encoded,
		ExtractAsked:  insight.ExtractAsked,
		Proposals:     encodedProposals,
		Notes:         insight.Notes,
		NotesRunID:    insight.NotesRunID,
		AlertSignal:   alertSignal,
		AlertReason:   insight.AlertReason,
		Model:         insight.Model,
		RunID:         insight.RunID,
		CreatedAt:     time.Now(),
	}
	return self.tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "mail_id"}, {Name: "mailbox_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"agent_id", "category", "priority", "needs_reply", "research_asked", "extract_asked", "summary", "action_items", "alert_signal", "alert_reason", "model", "run_id", "created_at"}),
	}).Create(model).Error
}

type threadSummaryModel struct {
	ThreadID      string    `gorm:"column:thread_id;primaryKey"`
	MailboxID     string    `gorm:"column:mailbox_id;primaryKey"`
	AgentID       string    `gorm:"column:agent_id"`
	Summary       string    `gorm:"column:summary"`
	ThroughMailID string    `gorm:"column:through_mail_id"`
	MessageCount  int       `gorm:"column:message_count"`
	Model         string    `gorm:"column:model"`
	RunID         string    `gorm:"column:run_id"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (threadSummaryModel) TableName() string { return "thread_summary" }

func (self *threadSummaryModel) toModel() *models.ThreadSummary {
	return &models.ThreadSummary{
		ThreadID:      self.ThreadID,
		MailboxID:     self.MailboxID,
		AgentID:       self.AgentID,
		Summary:       self.Summary,
		ThroughMailID: self.ThroughMailID,
		MessageCount:  self.MessageCount,
		Model:         self.Model,
		RunID:         self.RunID,
		CreatedAt:     self.CreatedAt,
	}
}

func (self *transaction) PutThreadSummary(summary *models.ThreadSummary) error {
	if summary.ThreadID == "" || summary.MailboxID == "" {
		return fmt.Errorf("db: a summary needs a conversation and a mailbox")
	}
	model := &threadSummaryModel{
		ThreadID:      summary.ThreadID,
		MailboxID:     summary.MailboxID,
		AgentID:       summary.AgentID,
		Summary:       summary.Summary,
		ThroughMailID: summary.ThroughMailID,
		MessageCount:  summary.MessageCount,
		Model:         summary.Model,
		RunID:         summary.RunID,
		CreatedAt:     time.Now(),
	}
	if err := self.tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "thread_id"}, {Name: "mailbox_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"agent_id", "summary", "through_mail_id", "message_count", "model", "run_id", "created_at"}),
	}).Create(model).Error; err != nil {
		return err
	}
	summary.CreatedAt = model.CreatedAt
	return nil
}

func (self *transaction) GetThreadSummary(mailboxId, threadId string) (*models.ThreadSummary, error) {
	var found []*threadSummaryModel
	if err := self.tx.Where("\"mailbox_id\" = ? AND \"thread_id\" = ?", mailboxId, threadId).Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return found[0].toModel(), nil
}

func (self *transaction) DeleteThreadSummaries(mailboxId string) (int64, error) {
	result := self.tx.Where("\"mailbox_id\" = ?", mailboxId).Delete(&threadSummaryModel{})
	return result.RowsAffected, result.Error
}

func (self *transaction) SetMailInsightNotes(mailId, mailboxId, notes, runId string) error {
	return self.tx.Model(&mailInsightModel{}).Where("\"mail_id\" = ? AND \"mailbox_id\" = ?", mailId, mailboxId).Updates(map[string]any{
		"notes": notes, "notes_run_id": runId,
	}).Error
}

func (self *transaction) GetMailInsights(mailboxId string, mailIds []string) (map[string]*models.MailInsight, error) {
	insights := map[string]*models.MailInsight{}
	if len(mailIds) == 0 {
		return insights, nil
	}
	var found []mailInsightModel
	if err := self.tx.Where("\"mailbox_id\" = ? AND \"mail_id\" IN ?", mailboxId, mailIds).Find(&found).Error; err != nil {
		return nil, err
	}
	for index := range found {
		insight, err := insightFromModel(&found[index])
		if err != nil {
			return nil, err
		}
		insights[insight.MailID] = insight
	}
	return insights, nil
}

func (self *transaction) ListMailWithoutInsight(mailboxId string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 200
	}
	var ids []string
	// A phone's notes are kept in the mailbox and are not mail to be sorted.
	err := self.tx.Raw(`SELECT "mailbox_item"."mail_id" FROM "mailbox_item"
		JOIN "mailbox_folder" ON "mailbox_folder"."id" = "mailbox_item"."folder_id"
		JOIN "mail" ON "mail"."id" = "mailbox_item"."mail_id"
		WHERE "mailbox_folder"."mailbox_id" = ? AND "mailbox_folder"."kind" NOT IN ('junk', 'trash', 'drafts', 'sent') AND "mailbox_item"."deleted" = false
		  AND "mail"."kind" <> 'note'
		  AND NOT EXISTS (SELECT 1 FROM "mail_insight" WHERE "mail_insight"."mail_id" = "mailbox_item"."mail_id" AND "mail_insight"."mailbox_id" = ?)
		ORDER BY "mailbox_item"."added_at" DESC LIMIT ?`, mailboxId, mailboxId, limit).Scan(&ids).Error
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}

func (self *transaction) ListMailToTriageAgain(mailboxId, agentId string, addedSince time.Time, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 200
	}
	// The same messages as ListMailWithoutInsight; see there.
	since := time.Unix(0, 0).UTC()
	if !addedSince.IsZero() {
		since = addedSince
	}
	receivedClause, receivedArguments := receivedSinceClause(addedSince)
	arguments := append([]any{mailboxId, since}, receivedArguments...)
	arguments = append(arguments, mailboxId, agentId, string(models.AgentJobTriage), mailboxId,
		[]string{string(models.AgentJobDone), string(models.AgentJobDead), string(models.AgentJobCancelled)}, limit)
	var ids []string
	err := self.tx.Raw(`SELECT "mailbox_item"."mail_id" FROM "mailbox_item"
		JOIN "mailbox_folder" ON "mailbox_folder"."id" = "mailbox_item"."folder_id"
		JOIN "mail" ON "mail"."id" = "mailbox_item"."mail_id"
		WHERE "mailbox_folder"."mailbox_id" = ? AND "mailbox_folder"."kind" NOT IN ('junk', 'trash', 'drafts', 'sent') AND "mailbox_item"."deleted" = false
		  AND "mail"."kind" <> 'note'
		  AND "mailbox_item"."added_at" >= ?`+receivedClause+`
		  AND NOT EXISTS (SELECT 1 FROM "mail_insight" WHERE "mail_insight"."mail_id" = "mailbox_item"."mail_id" AND "mail_insight"."mailbox_id" = ?)
		  AND NOT EXISTS (SELECT 1 FROM "agent_job" WHERE "agent_job"."agent_id" = ? AND "agent_job"."kind" = ? AND "agent_job"."mailbox_id" = ? AND "agent_job"."subject_id" = "mailbox_item"."mail_id" AND "agent_job"."status" IN ?)
		GROUP BY "mailbox_item"."mail_id"
		ORDER BY MAX("mailbox_item"."added_at") DESC LIMIT ?`, arguments...).Scan(&ids).Error
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}

// receivedSinceClause leaves out, when addedSince is not zero, mail received
// before then, and is nothing otherwise. The time a message was added to the
// mailbox is not enough on its own: moving it to another folder, or
// importing a folder over IMAP, gives an old message a new mailbox item, and
// a boundary the person chose would then reach mail from years before it.
func receivedSinceClause(addedSince time.Time) (string, []any) {
	if addedSince.IsZero() {
		return "", nil
	}
	return ` AND "mail"."received_at" >= ?`, []any{addedSince}
}

func (self *transaction) GetFirstMailInsightAt(mailboxId string) (time.Time, bool, error) {
	var rows []struct {
		FirstAt *time.Time `gorm:"column:first_at"`
	}
	if err := self.tx.Raw(`SELECT MIN("created_at") AS first_at FROM "mail_insight" WHERE "mailbox_id" = ?`, mailboxId).Scan(&rows).Error; err != nil {
		return time.Time{}, false, err
	}
	if len(rows) == 0 || rows[0].FirstAt == nil {
		return time.Time{}, false, nil
	}
	return rows[0].FirstAt.UTC(), true, nil
}

// MailInsightHead is the part of a message and its insight that a choice
// among past messages reads.
type MailInsightHead struct {
	MailID         string
	MailboxID      string
	Category       string
	Subject        string
	IsExtractAsked bool
	ReceivedAt     time.Time
}

func (self *transaction) ListMailInsightHeads(mailboxId string, since time.Time, leftOutCategories []string, limit int) ([]*MailInsightHead, error) {
	// An empty list in IN is NULL to the database, which leaves nothing.
	leftOutClause, leftOutArguments := "", []any{}
	if len(leftOutCategories) > 0 {
		leftOutClause, leftOutArguments = ` AND LOWER("mail_insight"."category") NOT IN ?`, []any{leftOutCategories}
	}
	type row struct {
		MailID       string    `gorm:"column:mail_id"`
		Category     string    `gorm:"column:category"`
		Subject      string    `gorm:"column:subject"`
		ExtractAsked bool      `gorm:"column:extract_asked"`
		ReceivedAt   time.Time `gorm:"column:received_at"`
	}
	var rows []row
	err := self.tx.Raw(`SELECT "mail_insight"."mail_id" AS mail_id, "mail_insight"."category" AS category, "mail"."subject" AS subject,
			"mail_insight"."extract_asked" AS extract_asked, "mail"."received_at" AS received_at
		FROM "mail_insight"
		JOIN "mail" ON "mail"."id" = "mail_insight"."mail_id"
		WHERE "mail_insight"."mailbox_id" = ? AND "mail"."kind" <> 'note' AND "mail"."received_at" >= ?
		  `+leftOutClause+`
		  AND EXISTS (SELECT 1 FROM "mailbox_item" JOIN "mailbox_folder" ON "mailbox_folder"."id" = "mailbox_item"."folder_id"
			WHERE "mailbox_item"."mail_id" = "mail_insight"."mail_id" AND "mailbox_folder"."mailbox_id" = ? AND "mailbox_item"."deleted" = false)
		  AND NOT EXISTS (SELECT 1 FROM "mailbox_item" JOIN "mailbox_folder" ON "mailbox_folder"."id" = "mailbox_item"."folder_id"
			WHERE "mailbox_item"."mail_id" = "mail_insight"."mail_id" AND "mailbox_folder"."mailbox_id" = ? AND "mailbox_folder"."kind" IN ('junk', 'trash', 'drafts', 'sent'))
		ORDER BY "mail"."received_at" DESC LIMIT ?`, append(append([]any{mailboxId, since}, leftOutArguments...), mailboxId, mailboxId, limitOrAll(limit))...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	heads := make([]*MailInsightHead, 0, len(rows))
	for _, found := range rows {
		heads = append(heads, &MailInsightHead{
			MailID: found.MailID, MailboxID: mailboxId, Category: found.Category, Subject: found.Subject,
			IsExtractAsked: found.ExtractAsked, ReceivedAt: found.ReceivedAt,
		})
	}
	return heads, nil
}

func (self *transaction) DeleteMailInsights(mailboxId string) (int64, error) {
	result := self.tx.Where("\"mailbox_id\" = ?", mailboxId).Delete(&mailInsightModel{})
	return result.RowsAffected, result.Error
}

func conversationFromModel(model *agentConversationModel) *models.AgentConversation {
	conversation := &models.AgentConversation{
		ID:                model.ID,
		CreatedAt:         model.CreatedAt.In(time.Local),
		ModifiedAt:        model.ModifiedAt.In(time.Local),
		AgentID:           model.AgentID,
		MailboxID:         model.MailboxID,
		Kind:              models.AgentConversationKind(model.Kind),
		Title:             model.Title,
		Summary:           model.Summary,
		TitledBy:          model.TitledBy,
		JobID:             model.JobID,
		JobKind:           model.JobKind,
		SubjectID:         model.SubjectID,
		Surface:           model.Surface,
		LastAt:            model.LastAt.In(time.Local),
		CompactedThrough:  model.CompactedThrough,
		RememberedThrough: model.RememberedThrough,
		Goal:              model.Goal,
		GoalTitle:         model.GoalTitle,
		GoalState:         models.AgentGoalState(model.GoalState),
		GoalNote:          model.GoalNote,

		ChatID: valueOfString(model.ChatID),
	}
	if model.GoalNextAt != nil {
		at := model.GoalNextAt.In(time.Local)
		conversation.GoalNextAt = &at
	}
	if model.GoalSetAt != nil {
		at := model.GoalSetAt.In(time.Local)
		conversation.GoalSetAt = &at
	}
	if model.GoalSurfacedAt != nil {
		at := model.GoalSurfacedAt.In(time.Local)
		conversation.GoalSurfacedAt = &at
	}
	if model.LastSpokenAt != nil {
		at := model.LastSpokenAt.In(time.Local)
		conversation.LastSpokenAt = &at
	}
	if model.GoalOriginConversationID != nil {
		conversation.GoalOriginConversationID = *model.GoalOriginConversationID
	}
	conversation.GoalWrittenBy, conversation.IsGoalNotifiedWhenPosted = model.GoalWrittenBy, model.IsGoalNotifiedWhenPosted
	conversation.GoalEmoji = model.GoalEmoji
	// Read leniently: a conversation whose goal columns cannot be read is
	// still a conversation, and its goal is then one without times.
	if err := decodeJSON(model.GoalTimes, &conversation.GoalTimes); err != nil {
		log.Warningf("cannot read the times of goal %q: %s", model.ID, err)
	}
	if err := decodeJSON(model.GoalMailConditions, &conversation.GoalMailConditions); err != nil {
		log.Warningf("cannot read the mail conditions of goal %q: %s", model.ID, err)
	}
	if err := decodeJSON(model.GoalMailArrivals, &conversation.GoalMailArrivals); err != nil {
		log.Warningf("cannot read the mail arrivals of goal %q: %s", model.ID, err)
	}
	if model.RememberedAt != nil {
		at := model.RememberedAt.In(time.Local)
		conversation.RememberedAt = &at
	}
	if model.ArchivedAt != nil {
		at := model.ArchivedAt.In(time.Local)
		conversation.ArchivedAt = &at
	}
	if model.DescribedAt != nil {
		at := model.DescribedAt.In(time.Local)
		conversation.DescribedAt = &at
	}
	return conversation
}

// MainAgentConversation finds the main conversation, or makes it, with the
// agent's row locked first: a page that has just loaded asks for it from
// several places at once, and each of them finding none and making one left
// an agent with four, and its first greeting in one the drawer did not show.
func (self *transaction) MainAgentConversation(agentId string, surface string) (*models.AgentConversation, error) {
	if err := lockRow(self.tx, &agentModel{}, agentId); err != nil {
		return nil, err
	}
	conversations, err := self.ListAgentConversations(agentId, []models.AgentConversationKind{models.AgentConversationMain}, &Options{Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(conversations) > 0 {
		return conversations[0], nil
	}
	return self.CreateAgentConversation(&models.AgentConversation{AgentID: agentId, Kind: models.AgentConversationMain, Surface: surface, LastAt: time.Now()})
}

// FreshMainAgentConversation takes the same lock as MainAgentConversation,
// so two at once cannot each demote the old main and leave two new ones.
func (self *transaction) FreshMainAgentConversation(agentId string, surface string) (*models.AgentConversation, error) {
	if err := lockRow(self.tx, &agentModel{}, agentId); err != nil {
		return nil, err
	}
	conversations, err := self.ListAgentConversations(agentId, []models.AgentConversationKind{models.AgentConversationMain}, nil)
	if err != nil {
		return nil, err
	}
	for _, previous := range conversations {
		if _, err := self.UpdateAgentConversation(previous.ID, func(conversation *models.AgentConversation) error {
			conversation.Kind = models.AgentConversationNamed
			conversation.DescribedAt = nil
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return self.CreateAgentConversation(&models.AgentConversation{AgentID: agentId, Kind: models.AgentConversationMain, Surface: surface, LastAt: time.Now()})
}

func (self *transaction) CreateAgentConversation(conversation *models.AgentConversation) (*models.AgentConversation, error) {
	if conversation.AgentID == "" || conversation.Kind == "" {
		return nil, fmt.Errorf("db: a conversation needs an agent and a kind")
	}
	now := time.Now()
	model := &agentConversationModel{
		ID:         newID(),
		CreatedAt:  now,
		ModifiedAt: now,
		AgentID:    conversation.AgentID,
		MailboxID:  conversation.MailboxID,
		Kind:       string(conversation.Kind),
		Title:      truncateRunes(conversation.Title, 200),
		TitledBy:   conversation.TitledBy,
		JobID:      conversation.JobID,
		JobKind:    conversation.JobKind,
		SubjectID:  conversation.SubjectID,
		Surface:    conversation.Surface,
		LastAt:     now,
		Goal:       conversation.Goal,
		GoalTitle:  truncateRunes(conversation.GoalTitle, 200),
		GoalState:  string(conversation.GoalState),
		GoalNote:   conversation.GoalNote,
		GoalNextAt: conversation.GoalNextAt,
		GoalSetAt:  conversation.GoalSetAt,

		GoalSurfacedAt: conversation.GoalSurfacedAt,

		GoalWrittenBy:            conversation.GoalWrittenBy,
		GoalEmoji:                conversation.GoalEmoji,
		IsGoalNotifiedWhenPosted: conversation.IsGoalNotifiedWhenPosted,
	}
	if conversation.GoalOriginConversationID != "" {
		model.GoalOriginConversationID = &conversation.GoalOriginConversationID
	}
	var err error
	if model.GoalTimes, model.GoalMailConditions, model.GoalMailArrivals, err = goalColumns(conversation); err != nil {
		return nil, err
	}
	if err := self.tx.Create(model).Error; err != nil {
		return nil, err
	}
	return conversationFromModel(model), nil
}

func (self *transaction) FindAgentConversationBySubject(agentId string, kind models.AgentConversationKind, subjectId string) (*models.AgentConversation, error) {
	var found []agentConversationModel
	if err := self.tx.Where("\"agent_id\" = ? AND \"kind\" = ? AND \"subject_id\" = ? AND \"archived_at\" IS NULL",
		agentId, string(kind), subjectId).Order("\"last_at\" DESC").Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return conversationFromModel(&found[0]), nil
}

func (self *transaction) MarkAgentConversationSpoken(conversationId string, at time.Time) error {
	return self.tx.Exec(`UPDATE "agent_conversation" SET "last_spoken_at" = ? WHERE "id" = ?`, at, conversationId).Error
}

func (self *transaction) GetAgentConversation(conversationId string) (*models.AgentConversation, error) {
	var model agentConversationModel
	result := self.tx.Where("\"id\" = ?", conversationId).Limit(1).Find(&model)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return conversationFromModel(&model), nil
}

func (self *transaction) UpdateAgentConversation(conversationId string, modify func(*models.AgentConversation) error) (*models.AgentConversation, error) {
	if err := lockRow(self.tx, &agentConversationModel{}, conversationId); err != nil {
		return nil, err
	}
	before, err := self.GetAgentConversation(conversationId)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrNotFound
	}
	after := *before
	if err := modify(&after); err != nil {
		return nil, err
	}
	goalTimes, goalMailConditions, goalMailArrivals, err := goalColumns(&after)
	if err != nil {
		return nil, err
	}
	if err := self.tx.Model(&agentConversationModel{}).Where("\"id\" = ?", conversationId).Updates(map[string]any{
		"modified_at": time.Now(), "kind": string(after.Kind), "title": truncateRunes(after.Title, 200), "summary": truncateRunes(after.Summary, 1000), "titled_by": after.TitledBy, "archived_at": after.ArchivedAt, "described_at": after.DescribedAt,
		"last_at": after.LastAt, "compacted_through": after.CompactedThrough, "surface": after.Surface,
		"goal": after.Goal, "goal_title": truncateRunes(after.GoalTitle, 200), "goal_state": string(after.GoalState), "goal_note": after.GoalNote, "goal_next_at": after.GoalNextAt, "goal_set_at": after.GoalSetAt, "goal_surfaced_at": after.GoalSurfacedAt,
		"goal_times": goalTimes, "goal_mail_conditions": goalMailConditions, "goal_mail_arrivals": goalMailArrivals,
		"goal_written_by": after.GoalWrittenBy, "goal_emoji": after.GoalEmoji, "is_goal_notified_when_posted": after.IsGoalNotifiedWhenPosted,
	}).Error; err != nil {
		return nil, err
	}
	return self.GetAgentConversation(conversationId)
}

// AgentRunFilter narrows a listing of runs: to one job's (a dream makes
// many, one per call), to some kinds, to titles carrying some words.
type AgentRunFilter struct {
	JobID string
	Kinds []string
	Query string
}

func (self *transaction) agentRunQuery(agentId string, filter *AgentRunFilter) *gorm.DB {
	query := self.tx.Model(&agentConversationModel{}).Where("\"kind\" = ?", string(models.AgentConversationRun))
	// No agent means every agent's: the operator's view.
	if agentId != "" {
		query = query.Where("\"agent_id\" = ?", agentId)
	}
	if filter == nil {
		return query
	}
	if filter.JobID != "" {
		query = query.Where("\"job_id\" = ?", filter.JobID)
	}
	if len(filter.Kinds) > 0 {
		query = query.Where("\"job_kind\" IN ?", filter.Kinds)
	}
	if words := strings.TrimSpace(filter.Query); words != "" {
		query = query.Where("\"title\" ILIKE ?", "%"+escapeLike(words)+"%")
	}
	return query
}

// ListAgentRuns is the runs, newest first, as the activity table shows
// them: a page at a time, because a bootstrapping dream makes hundreds a
// night and the table is meant to page through all of them.
func (self *transaction) ListAgentRuns(agentId string, filter *AgentRunFilter, options *Options) ([]*models.AgentConversation, error) {
	query := self.agentRunQuery(agentId, filter).Order("\"last_at\" DESC")
	if options != nil && options.Limit > 0 {
		query = query.Limit(int(options.Limit)).Offset(int(options.Offset))
	}
	var rows []agentConversationModel
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(rows))
	for index := range rows {
		conversations = append(conversations, conversationFromModel(&rows[index]))
	}
	return conversations, nil
}

// SumAgentRunUsage adds up the usage on every message of each conversation,
// so a list of runs can say what each cost without reading its transcript.
func (self *transaction) SumAgentRunUsage(conversationIds []string) (map[string]models.AgentUsageNote, error) {
	totals := map[string]models.AgentUsageNote{}
	if len(conversationIds) == 0 {
		return totals, nil
	}
	var rows []struct {
		ConversationID   string
		PromptTokens     int
		CompletionTokens int
		CacheReadTokens  int
		CacheWriteTokens int
		Cost             float64
	}
	if err := self.tx.Raw(`
		SELECT "conversation_id",
		       coalesce(sum(("usage"->>'promptTokens')::bigint), 0) AS prompt_tokens,
		       coalesce(sum(("usage"->>'completionTokens')::bigint), 0) AS completion_tokens,
		       coalesce(sum(("usage"->>'cacheReadTokens')::bigint), 0) AS cache_read_tokens,
		       coalesce(sum(("usage"->>'cacheWriteTokens')::bigint), 0) AS cache_write_tokens,
		       coalesce(sum(("usage"->>'cost')::double precision), 0) AS cost
		FROM "agent_message"
		WHERE "conversation_id" = ANY(?) AND "usage" IS NOT NULL
		GROUP BY "conversation_id"`, pq.Array(conversationIds)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		totals[row.ConversationID] = models.AgentUsageNote{
			PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens,
			CacheReadTokens: row.CacheReadTokens, CacheWriteTokens: row.CacheWriteTokens, Cost: row.Cost,
		}
	}
	return totals, nil
}

func (self *transaction) SumAgentMessageCost(agentId string) (float64, error) {
	var cost float64
	err := self.tx.Raw(`
		SELECT coalesce(sum((m."usage"->>'cost')::double precision), 0)
		FROM "agent_message" m
		JOIN "agent_conversation" c ON c."id" = m."conversation_id"
		WHERE c."agent_id" = ? AND m."usage" IS NOT NULL`, agentId).Scan(&cost).Error
	return cost, err
}

func (self *transaction) SumAgentDreamCost(dreams []*models.AgentDream) (map[string]float64, error) {
	costs := map[string]float64{}
	var ids, jobIds, starts, ends []string
	for _, dream := range dreams {
		if dream.JobID == "" {
			continue
		}
		end := "infinity"
		if dream.FinishedAt != nil {
			end = dream.FinishedAt.Format(time.RFC3339Nano)
		}
		ids = append(ids, dream.ID)
		jobIds = append(jobIds, dream.JobID)
		starts = append(starts, dream.StartedAt.Format(time.RFC3339Nano))
		ends = append(ends, end)
	}
	if len(ids) == 0 {
		return costs, nil
	}
	var rows []struct {
		DreamID string
		Cost    float64
	}
	if err := self.tx.Raw(`
		SELECT d."dream_id", coalesce(sum((m."usage"->>'cost')::double precision), 0) AS cost
		FROM unnest(?::text[], ?::text[], ?::timestamptz[], ?::timestamptz[]) AS d("dream_id", "job_id", "started_at", "finished_at")
		JOIN "agent_conversation" c ON c."job_id" = d."job_id"
		JOIN "agent_message" m ON m."conversation_id" = c."id"
			AND m."created_at" >= d."started_at" AND m."created_at" <= d."finished_at"
		WHERE m."usage" IS NOT NULL
		GROUP BY d."dream_id"`, pq.Array(ids), pq.Array(jobIds), pq.Array(starts), pq.Array(ends)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		costs[row.DreamID] = row.Cost
	}
	return costs, nil
}

// CountAgentRuns is how many runs the filter leaves, for the pager.
func (self *transaction) CountAgentRuns(agentId string, filter *AgentRunFilter) (int64, error) {
	var total int64
	err := self.agentRunQuery(agentId, filter).Count(&total).Error
	return total, err
}

func (self *transaction) ListAgentConversations(agentId string, kinds []models.AgentConversationKind, options *Options) ([]*models.AgentConversation, error) {
	query := self.tx.Where("\"agent_id\" = ?", agentId).Order("\"last_at\" DESC")
	if len(kinds) > 0 {
		names := make([]string, 0, len(kinds))
		for _, kind := range kinds {
			names = append(names, string(kind))
		}
		query = query.Where("\"kind\" IN ?", names)
	}
	if options != nil && options.Limit > 0 {
		query = query.Limit(int(options.Limit)).Offset(int(options.Offset))
	}
	var found []agentConversationModel
	if err := query.Find(&found).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(found))
	for index := range found {
		conversations = append(conversations, conversationFromModel(&found[index]))
	}
	return conversations, nil
}

func (self *transaction) SearchAgentConversations(agentId, query string, limit int, isPrivateIncluded bool) ([]*models.AgentConversation, error) {
	// Escaped, so that somebody searching for "50%" or "a_b" is looking for
	// those characters rather than for LIKE's wildcards.
	pattern := "%" + escapeLike(strings.TrimSpace(query)) + "%"
	if limit <= 0 {
		limit = 50
	}
	kinds := []string{string(models.AgentConversationMain), string(models.AgentConversationNamed)}
	// The messages read are this agent's own chats only. Unbounded, the
	// pattern was matched against every message on the server, nearly all
	// of them from runs nobody searches, and a search took half a minute.
	chats := self.tx.Model(&agentConversationModel{}).Select("\"id\"").Where("\"agent_id\" = ? AND \"kind\" IN ?", agentId, kinds)
	messages := self.tx.Model(&agentMessageModel{}).Select("\"conversation_id\"").Where("\"conversation_id\" IN (?) AND \"role\" IN ? AND \"content\" ILIKE ?", chats, []string{"user", "assistant"}, pattern)
	// A search that says which conversations hold some words is a way to read
	// those words out one letter at a time. What was said in a private turn
	// (see privateturn) is therefore not searched, unless the caller is the
	// person's own screen. A conversation that has no call of a private tool
	// is searched in SQL as it always was; one that has is read through, since
	// where its turns begin and end is not a thing SQL can say.
	var matchedByPublicTurns []string
	if !isPrivateIncluded {
		withPrivateCalls := self.tx.Model(&agentMessageModel{}).Select("\"conversation_id\"").
			Where("\"conversation_id\" IN (?) AND \"role\" = ? AND \"tool_calls\"::text ~* ?", chats, "assistant", privateToolCallPattern())
		messages = messages.Where("\"conversation_id\" NOT IN (?)", withPrivateCalls)
		var err error
		if matchedByPublicTurns, err = self.searchConversationsWithPrivateCalls(withPrivateCalls, pattern); err != nil {
			return nil, err
		}
	}
	var found []agentConversationModel
	where := "\"agent_id\" = ? AND \"kind\" IN ? AND (\"title\" ILIKE ? OR \"summary\" ILIKE ? OR \"id\" IN (?))"
	arguments := []any{agentId, kinds, pattern, pattern, messages}
	if len(matchedByPublicTurns) > 0 {
		where = "\"agent_id\" = ? AND \"kind\" IN ? AND (\"title\" ILIKE ? OR \"summary\" ILIKE ? OR \"id\" IN (?) OR \"id\" IN ?)"
		arguments = append(arguments, matchedByPublicTurns)
	}
	if err := self.tx.Where(where, arguments...).Order("\"last_at\" DESC").Limit(limit).Find(&found).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(found))
	for index := range found {
		conversations = append(conversations, conversationFromModel(&found[index]))
	}
	return conversations, nil
}

// privateToolCallPattern is a regular expression for a stored tool call that
// may be a call of a private tool: it is looser than privateturn.IsToolCall,
// which decides afterwards, and only has to leave out the conversations that
// cannot hold one.
func privateToolCallPattern() string {
	names := privateturn.ToolNames()
	for index, name := range names {
		names[index] = regexp.QuoteMeta(name)
	}
	return `"name":\s*"(` + strings.Join(names, "|") + `)`
}

// searchConversationsWithPrivateCalls is the conversations, of those the
// subquery names, in which some words were said outside any private turn.
func (self *transaction) searchConversationsWithPrivateCalls(conversations any, pattern string) ([]string, error) {
	var conversationIds []string
	if err := self.tx.Model(&agentMessageModel{}).Distinct().Where("\"conversation_id\" IN (?)", conversations).Pluck("\"conversation_id\"", &conversationIds).Error; err != nil {
		return nil, err
	}
	var matched []string
	for _, conversationId := range conversationIds {
		var rows []struct {
			ConversationID string `gorm:"column:conversation_id"`
			Role           string `gorm:"column:role"`
			ToolCalls      []byte `gorm:"column:tool_calls"`
			Name           string `gorm:"column:name"`
			SubagentAnswer string `gorm:"column:subagent_answer"`
			IsMatch        bool   `gorm:"column:is_match"`
		}
		// A subagent's answer says whether its run called a private tool, which
		// makes the turn private, so that one tool's content is read too.
		if err := self.tx.Raw(`SELECT "conversation_id", "role", "tool_calls", "name",
				CASE WHEN "role" = 'tool' AND "name" = ? THEN "content" ELSE '' END AS "subagent_answer",
				("role" IN ('user', 'assistant') AND "content" ILIKE ?) AS "is_match"
			FROM "agent_message" WHERE "conversation_id" = ? ORDER BY "created_at" ASC, "id" ASC`, privateturn.SubagentToolName, pattern, conversationId).Scan(&rows).Error; err != nil {
			return nil, err
		}
		stored := make([]*models.AgentMessage, 0, len(rows))
		for _, row := range rows {
			message := &models.AgentMessage{ConversationID: row.ConversationID, Role: row.Role, Name: row.Name, Content: row.SubagentAnswer}
			if err := decodeJSON(row.ToolCalls, &message.ToolCalls); err != nil {
				return nil, fmt.Errorf("db: cannot read the tool calls of a message of conversation %q: %w", conversationId, err)
			}
			stored = append(stored, message)
		}
		isPrivate := privateturn.Turns(stored)
		for index, row := range rows {
			if row.IsMatch && !isPrivate[index] {
				matched = append(matched, conversationId)
				break
			}
		}
	}
	return matched, nil
}

func (self *transaction) ListAgentConversationsToDescribe(quietSince time.Time, limit int) ([]*models.AgentConversation, error) {
	if limit <= 0 {
		limit = 20
	}
	var found []agentConversationModel
	if err := self.tx.Where("\"kind\" IN ? AND \"last_at\" < ? AND (\"described_at\" IS NULL OR \"described_at\" < \"last_at\")",
		[]string{string(models.AgentConversationMain), string(models.AgentConversationNamed)}, quietSince,
	).Order("\"last_at\" ASC").Limit(limit).Find(&found).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(found))
	for index := range found {
		conversations = append(conversations, conversationFromModel(&found[index]))
	}
	return conversations, nil
}

// ListAgentConversationsToCompact is the conversations whose history has
// grown past what a turn should carry, measured in bytes of what was said
// and of the tool calls since the last compaction note: octet_length reads a
// stored value's size without unpacking it, where length counts its
// characters. The size is a
// rough first cut, read in the database so that only a few histories are
// loaded; the agent measures each one properly before it compacts it.
func (self *transaction) ListAgentConversationsToCompact(activeSince, quietSince time.Time, minimumBytes, limit int) ([]*models.AgentConversation, error) {
	if limit <= 0 {
		limit = 10
	}
	var found []agentConversationModel
	if err := self.tx.Raw(`
		SELECT c.* FROM "agent_conversation" c
		WHERE c."kind" IN ('main', 'named', 'goal') AND c."archived_at" IS NULL
		  AND c."last_at" >= ? AND c."last_at" < ?
		  AND (
			SELECT coalesce(sum(octet_length(coalesce(m."content", '')) + octet_length(coalesce(m."tool_calls"::text, ''))), 0)
			FROM "agent_message" m
			WHERE m."conversation_id" = c."id"
			  AND (coalesce(c."compacted_through", '') = '' OR m."id" > c."compacted_through")
		  ) > ?
		ORDER BY c."last_at" DESC LIMIT ?`, activeSince, quietSince, minimumBytes, limit).Scan(&found).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(found))
	for index := range found {
		conversations = append(conversations, conversationFromModel(&found[index]))
	}
	return conversations, nil
}

// ListDueAgentGoals is the conversations the agent owes a turn of its own:
// a goal that is working, with its next time passed.
//
// A goal that is waiting for the person or already met has no next time,
// so this is the whole of the sweep's question; the partial index of
// migration 0083 answers it out of the few rows that have a goal running.
func (self *transaction) ListDueAgentGoals(now time.Time, limit int) ([]*models.AgentConversation, error) {
	if limit <= 0 {
		limit = 50
	}
	var found []agentConversationModel
	if err := self.tx.Where("\"kind\" = ? AND \"goal_state\" = ? AND \"goal_next_at\" IS NOT NULL AND \"goal_next_at\" <= ?",
		string(models.AgentConversationGoal), string(models.GoalWorking), now,
	).Order("\"goal_next_at\" ASC").Limit(limit).Find(&found).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(found))
	for index := range found {
		conversations = append(conversations, conversationFromModel(&found[index]))
	}
	return conversations, nil
}

// ListAgentConversationsToRemember is the conversations with something in
// them the agent has not filed.
//
// "Not filed" is a message newer than the one the last run stopped at,
// which is a different question from "changed since we last looked": a run
// that failed leaves the mark where it was, so the work comes back round
// rather than being lost.
func (self *transaction) ListAgentConversationsToRemember(quietSince time.Time, limit int) ([]*models.AgentConversation, error) {
	if limit <= 0 {
		limit = 20
	}
	var found []agentConversationModel
	if err := self.tx.Raw(`
		SELECT c.* FROM "agent_conversation" c
		WHERE c."kind" IN ('main', 'named') AND c."last_at" < ?
		  AND EXISTS (
			SELECT 1 FROM "agent_message" m
			WHERE m."conversation_id" = c."id"
			  AND m."role" IN ('user', 'assistant')
			  AND (c."remembered_through" = '' OR m."id" > c."remembered_through")
		  )
		ORDER BY c."last_at" ASC LIMIT ?`, quietSince, limit).Scan(&found).Error; err != nil {
		return nil, err
	}
	conversations := make([]*models.AgentConversation, 0, len(found))
	for index := range found {
		conversations = append(conversations, conversationFromModel(&found[index]))
	}
	return conversations, nil
}

func (self *transaction) MarkAgentConversationRemembered(conversationId, messageId string, at time.Time) error {
	if conversationId == "" {
		return fmt.Errorf("db: marking a conversation filed needs the conversation")
	}
	return self.tx.Model(&agentConversationModel{}).Where(`"id" = ?`, conversationId).
		Updates(map[string]any{"remembered_through": messageId, "remembered_at": at}).Error
}

func (self *transaction) DeleteAgentConversation(conversationId string) error {
	// An idea started in the conversation would otherwise stay started,
	// pointing at nothing, and never be offered again: it goes back on
	// offer. One done or dismissed keeps what became of it and loses only
	// the link. Here rather than at each caller, so that none can forget.
	if conversationId == "" {
		return fmt.Errorf("db: deleting a conversation needs the conversation")
	}
	now := time.Now()
	if err := self.tx.Model(&agentIdeaModel{}).
		Where(`"started_conversation_id" = ? AND "idea_status" = ?`, conversationId, string(models.IdeaStarted)).
		Updates(map[string]any{"idea_status": string(models.IdeaOpen), "started_conversation_id": "", "started_at": nil, "closed_at": nil, "modified_at": now}).Error; err != nil {
		return err
	}
	if err := self.tx.Model(&agentIdeaModel{}).
		Where(`"started_conversation_id" = ?`, conversationId).
		Updates(map[string]any{"started_conversation_id": "", "modified_at": now}).Error; err != nil {
		return err
	}
	// A card has no foreign key to its conversation, so it would outlive
	// it, still counted as waiting and with nowhere to be answered.
	if err := self.tx.Where(`"conversation_id" = ?`, conversationId).Delete(&agentInteractionModel{}).Error; err != nil {
		return err
	}
	return self.tx.Where("\"id\" = ?", conversationId).Delete(&agentConversationModel{}).Error
}

func (self *transaction) ScavengeAgentConversations(kind models.AgentConversationKind, before time.Time) (int64, error) {
	// The cards go with their conversations, as in DeleteAgentConversation.
	if err := self.tx.Where(`"conversation_id" IN (SELECT "id" FROM "agent_conversation" WHERE "kind" = ? AND "last_at" < ?)`, string(kind), before).
		Delete(&agentInteractionModel{}).Error; err != nil {
		return 0, err
	}
	result := self.tx.Where("\"kind\" = ? AND \"last_at\" < ?", string(kind), before).Delete(&agentConversationModel{})
	return result.RowsAffected, result.Error
}

func (self *transaction) ReplaceAgentMessageContent(conversationId, messageId, content string) error {
	return self.tx.Model(&agentMessageModel{}).Where(`"id" = ? AND "conversation_id" = ?`, messageId, conversationId).
		Update("content", strings.ToValidUTF8(content, "\uFFFD")).Error
}

func (self *transaction) AppendAgentMessage(message *models.AgentMessage) (*models.AgentMessage, error) {
	if message.ConversationID == "" || message.Role == "" {
		return nil, fmt.Errorf("db: a message needs a conversation and a role")
	}
	// A message is text. A prompt that quotes a file read from disk may
	// carry bytes that are not, and PostgreSQL refuses the row for one of
	// them; the replacement character keeps the row and marks the spot.
	model := &agentMessageModel{
		ID:             newID(),
		CreatedAt:      time.Now(),
		ConversationID: message.ConversationID,
		Role:           message.Role,
		Content:        strings.ToValidUTF8(message.Content, "\uFFFD"),
		ToolCallID:     message.ToolCallID,
		Name:           message.Name,
	}
	var err error
	if len(message.ToolCalls) > 0 {
		if model.ToolCalls, err = json.Marshal(message.ToolCalls); err != nil {
			return nil, err
		}
	}
	if model.Usage, err = encodeJSON(message.Usage); err != nil {
		return nil, err
	}
	if len(message.Attachments) > 0 {
		if model.Attachments, err = json.Marshal(message.Attachments); err != nil {
			return nil, err
		}
	}
	if len(message.References) > 0 {
		if model.References, err = json.Marshal(message.References); err != nil {
			return nil, err
		}
	}
	if err := self.tx.Create(model).Error; err != nil {
		return nil, err
	}
	if err := self.tx.Model(&agentConversationModel{}).Where("\"id\" = ?", message.ConversationID).Updates(map[string]any{
		"last_at": model.CreatedAt, "modified_at": model.CreatedAt,
	}).Error; err != nil {
		return nil, err
	}
	return messageFromModel(model)
}

func messageFromModel(model *agentMessageModel) (*models.AgentMessage, error) {
	message := &models.AgentMessage{
		ID:             model.ID,
		CreatedAt:      model.CreatedAt.In(time.Local),
		ConversationID: model.ConversationID,
		Role:           model.Role,
		Content:        model.Content,
		ToolCallID:     model.ToolCallID,
		Name:           model.Name,
	}
	if err := decodeJSON(model.ToolCalls, &message.ToolCalls); err != nil {
		return nil, fmt.Errorf("db: cannot read the tool calls of message %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.Usage, &message.Usage); err != nil {
		return nil, fmt.Errorf("db: cannot read the usage of message %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.Attachments, &message.Attachments); err != nil {
		return nil, fmt.Errorf("db: cannot read the attachments of message %q: %w", model.ID, err)
	}
	if err := decodeJSON(model.References, &message.References); err != nil {
		return nil, fmt.Errorf("db: cannot read the references of message %q: %w", model.ID, err)
	}
	return message, nil
}

func (self *transaction) ListAgentMessages(conversationId string, options *Options) ([]*models.AgentMessage, error) {
	query := self.tx.Where("\"conversation_id\" = ?", conversationId).Order("\"created_at\" ASC, \"id\" ASC")
	if options != nil && options.Limit > 0 {
		query = query.Limit(int(options.Limit)).Offset(int(options.Offset))
	}
	var found []agentMessageModel
	if err := query.Find(&found).Error; err != nil {
		return nil, err
	}
	messages := make([]*models.AgentMessage, 0, len(found))
	for index := range found {
		message, err := messageFromModel(&found[index])
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	if err := self.attachReactions(conversationId, messages); err != nil {
		return nil, err
	}
	return messages, nil
}

func (self *transaction) ListLatestAgentMessages(conversationId string, limit int) ([]*models.AgentMessage, error) {
	if limit <= 0 {
		limit = 1
	}
	var found []agentMessageModel
	if err := self.tx.Where("\"conversation_id\" = ?", conversationId).Order("\"created_at\" DESC, \"id\" DESC").Limit(limit).Find(&found).Error; err != nil {
		return nil, err
	}
	messages := make([]*models.AgentMessage, 0, len(found))
	for index := len(found) - 1; index >= 0; index-- {
		message, err := messageFromModel(&found[index])
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func (self *transaction) GetAgentConversationMessage(conversationId, messageId string) (*models.AgentMessage, error) {
	var found []agentMessageModel
	if err := self.tx.Where("\"conversation_id\" = ? AND \"id\" = ?", conversationId, messageId).Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	message, err := messageFromModel(&found[0])
	if err != nil {
		return nil, err
	}
	if err := self.attachReactions(conversationId, []*models.AgentMessage{message}); err != nil {
		return nil, err
	}
	return message, nil
}

func (self *transaction) ListAgentOwnTurnAnswers(conversationId, afterMessageId string, before time.Time, limit int) ([]*models.AgentMessage, error) {
	if limit <= 0 {
		limit = 20
	}
	markers := make([]string, 0, len(models.OwnTurnMarkers))
	for _, marker := range models.OwnTurnMarkers {
		markers = append(markers, escapeLike(marker)+"%")
	}
	var found []agentMessageModel
	if err := self.tx.Raw(`SELECT "answer".* FROM "agent_message" AS "answer"
		WHERE "answer"."conversation_id" = ? AND "answer"."id" > ? AND "answer"."created_at" < ?
		  AND "answer"."role" = 'assistant' AND "answer"."content" <> ''
		  AND ("answer"."tool_calls" IS NULL OR jsonb_typeof("answer"."tool_calls") <> 'array' OR jsonb_array_length("answer"."tool_calls") = 0)
		  AND (SELECT "opening"."content" FROM "agent_message" AS "opening"
		       WHERE "opening"."conversation_id" = "answer"."conversation_id" AND "opening"."role" = 'user'
		         AND ("opening"."created_at", "opening"."id") < ("answer"."created_at", "answer"."id")
		       ORDER BY "opening"."created_at" DESC, "opening"."id" DESC LIMIT 1) LIKE ANY (?)
		ORDER BY "answer"."created_at" ASC, "answer"."id" ASC LIMIT ?`,
		conversationId, afterMessageId, before, pq.Array(markers), limit).Scan(&found).Error; err != nil {
		return nil, err
	}
	messages := make([]*models.AgentMessage, 0, len(found))
	for index := range found {
		message, err := messageFromModel(&found[index])
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func (self *transaction) ListAgentOwnTurnFiles(conversationId, afterMessageId, throughMessageId string) ([]*models.AgentMessage, error) {
	markers := make([]string, 0, len(models.OwnTurnMarkers))
	for _, marker := range models.OwnTurnMarkers {
		markers = append(markers, escapeLike(marker)+"%")
	}
	var found []agentMessageModel
	if err := self.tx.Raw(`SELECT "handed".* FROM "agent_message" AS "handed"
		WHERE "handed"."conversation_id" = ? AND "handed"."id" > ? AND "handed"."id" <= ?
		  AND "handed"."role" = 'tool' AND "handed"."name" = 'share_file'
		  AND (SELECT "opening"."content" FROM "agent_message" AS "opening"
		       WHERE "opening"."conversation_id" = "handed"."conversation_id" AND "opening"."role" = 'user'
		         AND ("opening"."created_at", "opening"."id") < ("handed"."created_at", "handed"."id")
		       ORDER BY "opening"."created_at" DESC, "opening"."id" DESC LIMIT 1) LIKE ANY (?)
		ORDER BY "handed"."created_at" ASC, "handed"."id" ASC LIMIT 50`,
		conversationId, afterMessageId, throughMessageId, pq.Array(markers)).Scan(&found).Error; err != nil {
		return nil, err
	}
	messages := make([]*models.AgentMessage, 0, len(found))
	for index := range found {
		message, err := messageFromModel(&found[index])
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func (self *transaction) LastAgentMessageID(conversationId string, before time.Time) (string, error) {
	var ids []string
	if err := self.tx.Model(&agentMessageModel{}).Where("\"conversation_id\" = ? AND \"created_at\" < ?", conversationId, before).
		Order("\"created_at\" DESC, \"id\" DESC").Limit(1).Pluck("id", &ids).Error; err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", nil
	}
	return ids[0], nil
}

func (self *transaction) HasAgentToolAnswerContaining(conversationId string, texts ...string) (bool, error) {
	for _, text := range texts {
		if text == "" {
			continue
		}
		var found bool
		if err := self.tx.Raw(`SELECT EXISTS (SELECT 1 FROM "agent_message" WHERE "conversation_id" = ? AND "role" = 'tool' AND strpos("content", ?) > 0)`,
			conversationId, text).Scan(&found).Error; err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	return false, nil
}

func (self *transaction) LastAgentPersonMessageAt(conversationId string) (*time.Time, error) {
	var last []time.Time
	query := self.tx.Model(&agentMessageModel{}).
		Where("\"conversation_id\" = ? AND \"role\" = ?", conversationId, "user")
	if err := withoutOwnTurns(query, "\"content\"").
		Order("\"created_at\" DESC").Limit(1).Pluck("created_at", &last).Error; err != nil {
		return nil, err
	}
	if len(last) == 0 {
		return nil, nil
	}
	return &last[0], nil
}

func (self *transaction) LastAgentPersonWordAt(agentId string) (*time.Time, error) {
	var last []time.Time
	query := self.tx.Model(&agentMessageModel{}).
		Joins("JOIN \"agent_conversation\" ON \"agent_conversation\".\"id\" = \"agent_message\".\"conversation_id\"").
		Where("\"agent_conversation\".\"agent_id\" = ? AND \"agent_conversation\".\"kind\" IN ? AND \"agent_message\".\"role\" = ?",
			agentId, []string{string(models.AgentConversationMain), string(models.AgentConversationNamed)}, "user")
	if err := withoutOwnTurns(query, "\"agent_message\".\"content\"").
		Order("\"agent_message\".\"created_at\" DESC").Limit(1).Pluck("\"agent_message\".\"created_at\"", &last).Error; err != nil {
		return nil, err
	}
	if len(last) == 0 {
		return nil, nil
	}
	return &last[0], nil
}

func (self *transaction) GetAgentPersonWordAfter(conversationId, afterMessageId string, before time.Time) (*models.AgentMessage, error) {
	query := self.tx.Where("\"conversation_id\" = ? AND \"id\" > ? AND \"created_at\" < ? AND \"role\" = ?", conversationId, afterMessageId, before, "user")
	var found []agentMessageModel
	if err := withoutOwnTurns(query, "\"content\"").Order("\"created_at\" ASC, \"id\" ASC").Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return messageFromModel(&found[0])
}

// withoutOwnTurns leaves out the messages that open a turn the agent took
// on its own: they are in the person's shape and are not the person.
func withoutOwnTurns(query *gorm.DB, column string) *gorm.DB {
	for _, marker := range models.OwnTurnMarkers {
		query = query.Where(column+" NOT LIKE ?", escapeLike(marker)+"%")
	}
	return query
}

var _ = gorm.ErrRecordNotFound

// LockMailInsight serializes proposal acceptance with other insight writers.
func (self *transaction) LockMailInsight(mailboxId, mailId string) (*models.MailInsight, error) {
	var found []mailInsightModel
	if err := self.tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("mailbox_id = ? AND mail_id = ?", mailboxId, mailId).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return insightFromModel(&found[0])
}

// SetMailProposalStatus changes only one proposal status, preserving unrelated
// insight fields. Callers lock the insight and validate the proposal first.
func (self *transaction) SetMailProposalStatus(mailboxId, mailId string, index int, proposalStatus string) error {
	if index < 0 || (proposalStatus != models.MailProposalAccepted && proposalStatus != models.MailProposalDismissed) {
		return ErrInvalidArguments
	}
	update := self.tx.Exec(`UPDATE mail_insight SET proposals = jsonb_set(proposals, ARRAY[?::text, 'status'], to_jsonb(?::text)) WHERE mailbox_id = ? AND mail_id = ? AND jsonb_array_length(proposals) > ?`, fmt.Sprint(index), proposalStatus, mailboxId, mailId, index)
	if update.Error != nil {
		return update.Error
	}
	if update.RowsAffected != 1 {
		return ErrNotFound
	}
	return nil
}

// ReplaceMailProposals replaces outstanding offers while preserving the person's
// decisions. The row lock prevents acceptance from being lost to a reading run.
func (self *transaction) ReplaceMailProposals(mailboxId, mailId string, proposals []models.MailProposal) error {
	insight, err := self.LockMailInsight(mailboxId, mailId)
	if err != nil || insight == nil {
		return err
	}
	kept := make([]models.MailProposal, 0, len(insight.Proposals)+len(proposals))
	for _, proposal := range insight.Proposals {
		if proposal.Status != models.MailProposalOffered {
			kept = append(kept, proposal)
		}
	}
	// An offer the person already accepted or dismissed is not made again:
	// a second reading of the same message (a look back over past mail
	// reads the ones sorting flagged long ago) would otherwise put a card
	// beside the decision, and a dismissed one back in front of them.
	for _, proposal := range proposals {
		if !hasDecidedProposal(kept, &proposal) {
			kept = append(kept, proposal)
		}
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	return self.tx.Model(&mailInsightModel{}).Where("mailbox_id = ? AND mail_id = ?", mailboxId, mailId).Update("proposals", encoded).Error
}

// hasDecidedProposal says the list holds a proposal the person decided that
// says the same thing as the one given: the same appointment (summary and
// start), or a person with an address or number in common.
func hasDecidedProposal(decided []models.MailProposal, proposal *models.MailProposal) bool {
	for index := range decided {
		other := &decided[index]
		if other.Status == models.MailProposalOffered || other.Kind != proposal.Kind {
			continue
		}
		switch proposal.Kind {
		case models.MailProposalEvent:
			if strings.EqualFold(strings.TrimSpace(other.Summary), strings.TrimSpace(proposal.Summary)) && other.Starts == proposal.Starts {
				return true
			}
		case models.MailProposalContact:
			for _, value := range append(append([]string{}, proposal.Emails...), proposal.Phones...) {
				for _, known := range append(append([]string{}, other.Emails...), other.Phones...) {
					if strings.EqualFold(value, known) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (self *transaction) RedactAgentConversationMessages(conversationId string, redact func(string) string) (int, error) {
	var messages []agentMessageModel
	if err := self.tx.Where(`"conversation_id" = ?`, conversationId).Find(&messages).Error; err != nil {
		return 0, err
	}
	changedCount := 0
	for index := range messages {
		redacted := redact(messages[index].Content)
		if redacted == messages[index].Content {
			continue
		}
		if err := self.tx.Model(&agentMessageModel{}).Where(`"id" = ?`, messages[index].ID).Update("content", redacted).Error; err != nil {
			return changedCount, err
		}
		changedCount++
	}
	return changedCount, nil
}

// AgentConversationActivity is one conversation with the agent in a stretch
// of time: how many messages were said in it then, and when the first and the
// last were.
type AgentConversationActivity struct {
	ConversationID string
	Title          string
	Summary        string
	MessageCount   int

	// IsMain is the person's main conversation with their agent, which is
	// called that and not by a title a turn once gave it.
	IsMain bool

	// FirstMessageID is the first message said in the stretch, which is where
	// a link to the conversation opens it.
	FirstMessageID string
	FirstAt        time.Time
	LastAt         time.Time
}

func (self *transaction) ListAgentConversationActivityBetween(agentId string, from, until time.Time) ([]*AgentConversationActivity, error) {
	if agentId == "" || !from.Before(until) {
		return nil, ErrInvalidArguments
	}
	// A conversation whose last message is before from cannot have one in the
	// stretch, which keeps the join to the conversations that were alive then
	// instead of every conversation the agent ever had. A tool's result and a
	// system note are not something said, and neither is an answer that is
	// only tool calls.
	var rows []struct {
		ConversationID string    `gorm:"column:conversation_id"`
		Title          string    `gorm:"column:title"`
		Summary        string    `gorm:"column:summary"`
		Kind           string    `gorm:"column:kind"`
		MessageCount   int       `gorm:"column:message_count"`
		FirstMessageID string    `gorm:"column:first_message_id"`
		FirstAt        time.Time `gorm:"column:first_at"`
		LastAt         time.Time `gorm:"column:last_at"`
	}
	if err := self.tx.Raw(`
		SELECT c."id" AS conversation_id, c."title" AS title, c."summary" AS summary, c."kind" AS kind,
		       count(*) AS message_count, (array_agg(m."id" ORDER BY m."created_at", m."id"))[1] AS first_message_id,
		       min(m."created_at") AS first_at, max(m."created_at") AS last_at
		FROM "agent_conversation" c
		JOIN "agent_message" m ON m."conversation_id" = c."id"
		WHERE c."agent_id" = ? AND c."kind" IN ('main', 'named') AND c."last_at" >= ?
		  AND m."created_at" >= ? AND m."created_at" < ?
		  AND (m."role" = 'user' OR (m."role" = 'assistant' AND m."content" <> ''))
		GROUP BY c."id", c."title", c."summary", c."kind"
		ORDER BY min(m."created_at") ASC, c."id" ASC`, agentId, from, from, until).Scan(&rows).Error; err != nil {
		return nil, err
	}
	activity := make([]*AgentConversationActivity, 0, len(rows))
	for _, row := range rows {
		activity = append(activity, &AgentConversationActivity{
			ConversationID: row.ConversationID, Title: row.Title, Summary: row.Summary, IsMain: row.Kind == "main",
			MessageCount: row.MessageCount, FirstMessageID: row.FirstMessageID,
			FirstAt: row.FirstAt.In(time.Local), LastAt: row.LastAt.In(time.Local),
		})
	}
	return activity, nil
}

// goalColumns encodes a goal's times, mail conditions and arrivals, each
// NULL when there are none: a goal that keeps its own pace, and every
// conversation that is not a goal.
func goalColumns(conversation *models.AgentConversation) (goalTimes, goalMailConditions, goalMailArrivals []byte, err error) {
	if len(conversation.GoalTimes) > 0 {
		if goalTimes, err = json.Marshal(conversation.GoalTimes); err != nil {
			return nil, nil, nil, err
		}
	}
	if len(conversation.GoalMailConditions) > 0 {
		if goalMailConditions, err = json.Marshal(conversation.GoalMailConditions); err != nil {
			return nil, nil, nil, err
		}
	}
	if len(conversation.GoalMailArrivals) > 0 {
		if goalMailArrivals, err = json.Marshal(conversation.GoalMailArrivals); err != nil {
			return nil, nil, nil, err
		}
	}
	return goalTimes, goalMailConditions, goalMailArrivals, nil
}
