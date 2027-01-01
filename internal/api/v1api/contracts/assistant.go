// Package contracts defines arguments and results shared by endpoint areas.
package contracts

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// AgentView is the caller's agent as the page shows it.
type AgentView struct {
	// Agent is null until the caller turns one on.
	Agent *models.Agent `json:"agent"`

	// Sources are every mailbox the caller owns, with its policy where the
	// agent has been granted it.
	Sources []*AgentSource `json:"sources"`

	// Collections are the caller's calendars and address books, each with
	// its own switch. A mailbox carries a policy and these do not, which is
	// why they are a list of their own rather than more sources.
	Collections []*AgentCollection `json:"collections"`

	// Allowed is what the deployment offers, resolved against what is
	// configured: a feature that needs an embedding model or a browser is
	// off here when there is none.
	Allowed *AgentAllowed `json:"allowed"`

	// Budget is today's tokens against the limit.
	Budget *AgentBudget `json:"budget"`

	// Choices are the models the caller may pick for conversations.
	Choices []string `json:"choices"`

	// Timezone and Language are what the agent resolves for the caller;
	// KnowledgeLanguage is what its notes are written in.
	Timezone          string `json:"timezone"`
	Language          string `json:"language"`
	KnowledgeLanguage string `json:"knowledgeLanguage"`

	// Categories are the fixed vocabulary followed by the caller's own.
	Categories []string `json:"categories"`
}

// AgentSource is one of the caller's mailboxes as a source.
type AgentSource struct {
	MailboxID string   `json:"mailboxId"`
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`

	// Policy is null until the mailbox has been granted once.
	Policy *models.AgentMailbox `json:"policy"`
}

// AgentAllowed is what the deployment offers.
type AgentAllowed struct {
	Enabled          bool `json:"enabled"`
	Triage           bool `json:"triage"`
	Summaries        bool `json:"summaries"`
	DraftReplies     bool `json:"draftReplies"`
	Search           bool `json:"search"`
	Research         bool `json:"research"`
	AutoReply        bool `json:"autoReply"`
	Ask              bool `json:"ask"`
	Schedules        bool `json:"schedules"`
	Browser          bool `json:"browser"`
	ConnectedServers bool `json:"connectedServers"`
}

// AgentBudget is today's spend, in tokens and in money. A limit of zero
// is no limit of that kind; where both are set, whichever runs out first
// stops the day. Cost and CostLimit are in Currency, which is what the
// operator says the providers' prices are written in.
type AgentBudget struct {
	Used      int64     `json:"used"`
	Limit     int64     `json:"limit"`
	ResetsAt  time.Time `json:"resetsAt"`
	Cost      float64   `json:"cost"`
	CostLimit float64   `json:"costLimit"`
	Currency  string    `json:"currency"`
}

// UpdateAgentArguments are what a person may change about their agent.
type UpdateAgentArguments struct {
	Enabled      *bool   `json:"enabled"`
	Name         *string `json:"name"`
	Instructions *string `json:"instructions"`
	Language     *string `json:"language"`
	// KnowledgeLanguage is what the agent's notes are written in.
	KnowledgeLanguage *string                    `json:"knowledgeLanguage"`
	Voice             *models.AgentVoice         `json:"voice"`
	Categories        *[]models.AgentCategory    `json:"categories"`
	Notifications     *models.AgentNotifications `json:"notifications"`
	Confirm           *[]string                  `json:"confirm"`

	// UnattendedAllowedRisks are the kinds of action needing the person's
	// word that the agent may take when they are not there: outward,
	// destructive, granting, listed.
	UnattendedAllowedRisks *[]string `json:"unattendedAllowedRisks"`
	AskModel               *string   `json:"askModel"`

	// SpeechVoice is the voice the person's answers are read aloud in, one
	// of the provider's; empty is the server's.
	SpeechVoice *string `json:"speechVoice"`

	// DreamFrom and DreamUntil are the hours of this person's night, as
	// "HH:MM" in their own zone. The nightly run happens between them and
	// nowhere else, so a person who works at two in the morning can move
	// it rather than have their agent rewrite a page they are reading.
	DreamFrom  *string `json:"dreamFrom"`
	DreamUntil *string `json:"dreamUntil"`

	// IsSuggestionsEnabled says whether the agent may suggest things on its
	// own: an idea to try, or a check of what it remembers.
	IsSuggestionsEnabled *bool `json:"isSuggestionsEnabled"`

	// IsAlertsEnabled says whether the agent may tell the person, unasked,
	// what their mail says they should know now. AlertQuietStart,
	// AlertQuietEnd and AlertDailyMost are no longer used: they are
	// accepted and ignored for one release, so an older app still saves.
	IsAlertsEnabled *bool   `json:"isAlertsEnabled"`
	AlertQuietStart *string `json:"alertQuietStart"`
	AlertQuietEnd   *string `json:"alertQuietEnd"`
	AlertDailyMost  *int    `json:"alertDailyMost"`

	// FeedDestination is where what the agent says unasked goes: feed, the
	// default, or main, the main conversation.
	FeedDestination *string `json:"feedDestination"`

	// LookAroundWeekday and LookAroundTime are no longer used: the look
	// around is an ordinary goal. They are accepted and ignored for one
	// release, so an older app still saves.
	LookAroundWeekday *string `json:"lookAroundWeekday"`
	LookAroundTime    *string `json:"lookAroundTime"`

	// Forget deletes the agent and everything it holds; the other fields
	// are ignored when it is set.
	Forget *bool `json:"forget"`
}
