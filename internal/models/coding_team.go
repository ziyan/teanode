package models

import "time"

// The person's coding sessions as a team: projects with a lead, questions
// that wait on the person, work on its way into a session, and the permission
// prompts TeaNode answered by itself. docs/subsystems/coding-team.md.

// CodingQuestionAsker is which of a project's sessions may put a question to
// the person.
type CodingQuestionAsker string

const (
	CodingQuestionAskerLead    CodingQuestionAsker = "lead"
	CodingQuestionAskerSession CodingQuestionAsker = "session"
	CodingQuestionAskerNobody  CodingQuestionAsker = "nobody"
)

// IsValid says whether it is one of the three.
func (self CodingQuestionAsker) IsValid() bool {
	return self == CodingQuestionAskerLead || self == CodingQuestionAskerSession || self == CodingQuestionAskerNobody
}

// CodingCommandPromptPolicy is what happens when a session asks whether it may
// run a command.
type CodingCommandPromptPolicy string

const (
	CodingCommandPromptAsk       CodingCommandPromptPolicy = "ask"
	CodingCommandPromptAlwaysYes CodingCommandPromptPolicy = "always_yes"
)

// IsValid says whether it is one of the two.
func (self CodingCommandPromptPolicy) IsValid() bool {
	return self == CodingCommandPromptAsk || self == CodingCommandPromptAlwaysYes
}

// The bounds of a project.
const (
	CodingQuestionsShownMost  = 20
	CodingCommonQuestionsMost = 8
	CodingSessionMatchesMost  = 40
	CodingAnswerOptionsMost   = 6
	CodingFactRowsMost        = 8
	CodingProjectStepsMost    = 8
)

// CodingStatusUpdateMinutes are how often a lead may be asked for its status;
// 0 is never.
var CodingStatusUpdateMinutes = []int{0, 15, 30, 60, 120, 240, 480}

// CodingStepState is how far a main step of a project is.
type CodingStepState string

const (
	CodingStepDone             CodingStepState = "done"
	CodingStepInProgress       CodingStepState = "in_progress"
	CodingStepWaitingForPerson CodingStepState = "waiting_for_person"
	CodingStepNotStarted       CodingStepState = "not_started"
)

// IsValid says whether it is one of the four.
func (self CodingStepState) IsValid() bool {
	return self == CodingStepDone || self == CodingStepInProgress || self == CodingStepWaitingForPerson || self == CodingStepNotStarted
}

// CodingProjectStep is one of the main steps of a project, as its lead names
// them.
type CodingProjectStep struct {
	StepLabel string          `json:"stepLabel"`
	StepState CodingStepState `json:"stepState"`
}

// CodingProjectSample is how a project stood at a moment.
type CodingProjectSample struct {
	ID                  string    `json:"id"`
	ProjectID           string    `json:"projectId"`
	SampledAt           time.Time `json:"sampledAt"`
	SessionCount        int       `json:"sessionCount"`
	WorkingSessionCount int       `json:"workingSessionCount"`
	ProgressFraction    *float64  `json:"progressFraction"`
}

// CodingProject is a name, the sessions that belong to it, and one lead.
type CodingProject struct {
	AllowedAccountKeys   []string `json:"-" graphapi:"-"`
	DismissedSuggestions []string `json:"-" graphapi:"-"`
	ID                   string   `json:"id"`
	AgentID              string   `json:"agentId"`
	ProjectName          string   `json:"projectName"`
	ProjectKey           string   `json:"projectKey"`
	// SessionMatches are the repositories, directories and workspace labels
	// whose sessions belong to it.
	SessionMatches []string `json:"sessionMatches"`

	LeadComputerName     string `json:"leadComputerName"`
	LeadPaneID           string `json:"leadPaneId"`
	LeadCodingSessionID  string `json:"leadCodingSessionId"`
	LeadWorkingDirectory string `json:"leadWorkingDirectory"`
	LeadCodingAgentKind  string `json:"leadCodingAgentKind"`
	// IsLeadKeptRunning opens the lead again, with its conversation, when its
	// pane is gone; LeadMissingSince is when it was first seen gone.
	IsLeadKeptRunning bool       `json:"isLeadKeptRunning"`
	LeadMissingSince  *time.Time `json:"leadMissingSince" graphapi:"nullable"`

	// SortOrder is the project's importance, the lowest first.
	SortOrder          int                 `json:"sortOrder"`
	QuestionAsker      CodingQuestionAsker `json:"questionAsker"`
	QuestionsShownMost int                 `json:"questionsShownMost"`
	LastQuestionNumber int                 `json:"lastQuestionNumber"`
	CommonQuestions    []string            `json:"commonQuestions"`

	LeadMessageMinutes  int        `json:"leadMessageMinutes"`
	StatusUpdateMinutes int        `json:"statusUpdateMinutes"`
	StatusAskedAt       *time.Time `json:"statusAskedAt" graphapi:"nullable"`
	StatusPostedAt      *time.Time `json:"statusPostedAt" graphapi:"nullable"`

	CommandPromptPolicy           CodingCommandPromptPolicy `json:"commandPromptPolicy"`
	IsAskingBeforeDelete          bool                      `json:"isAskingBeforeDelete"`
	IsAskingBeforeSudoOrForcePush bool                      `json:"isAskingBeforeSudoOrForcePush"`

	// FactRows are figures the project's own sessions publish. TeaNode shows
	// them and knows nothing of what they mean.
	FactRows         []FeedFactRow `json:"factRows"`
	FactsPublishedAt *time.Time    `json:"factsPublishedAt" graphapi:"nullable"`

	// What its lead reports of the whole project, for a look at a glance.
	// ProgressFraction is from 0 to 1, HeadlineText one sentence, NextText what
	// comes next and PictureAttachmentID a picture of how the work looks now.
	ProgressFraction    *float64            `json:"progressFraction" graphapi:"nullable"`
	HeadlineText        string              `json:"headlineText"`
	ProjectSteps        []CodingProjectStep `json:"projectSteps"`
	NextText            string              `json:"nextText"`
	PictureAttachmentID string              `json:"pictureAttachmentId"`
	// UploadingPictureAttachmentID is the picture whose bytes are to come.
	UploadingPictureAttachmentID string     `json:"-" graphapi:"-"`
	ReportedAt                   *time.Time `json:"reportedAt" graphapi:"nullable"`

	LastLookedAt *time.Time `json:"lastLookedAt" graphapi:"nullable"`
	CreatedAt    time.Time  `json:"createdAt"`
	ModifiedAt   time.Time  `json:"modifiedAt"`
}

// CodingQuestionStatus is what became of a question.
type CodingQuestionStatus string

const (
	CodingQuestionWaiting   CodingQuestionStatus = "waiting"
	CodingQuestionAnswered  CodingQuestionStatus = "answered"
	CodingQuestionWithdrawn CodingQuestionStatus = "withdrawn"
)

// CodingQuestion is a question a session put to the person.
type CodingQuestion struct {
	ID             string `json:"id"`
	AgentID        string `json:"agentId"`
	ProjectID      string `json:"projectId"`
	QuestionNumber int    `json:"questionNumber"`

	QuestionText    string   `json:"questionText"`
	QuestionDetail  string   `json:"questionDetail"`
	SuggestedAnswer string   `json:"suggestedAnswer"`
	AnswerOptions   []string `json:"answerOptions"`
	IsUrgent        bool     `json:"isUrgent"`

	AskerName            string `json:"askerName"`
	AskerComputerName    string `json:"askerComputerName"`
	AskerPaneID          string `json:"askerPaneId"`
	AskerCodingSessionID string `json:"askerCodingSessionId"`

	QuestionStatus CodingQuestionStatus `json:"questionStatus"`
	// PostponedAt is when the person put it off, which sends it behind the
	// rest.
	PostponedAt *time.Time `json:"postponedAt" graphapi:"nullable"`
	NotifiedAt  *time.Time `json:"notifiedAt" graphapi:"nullable"`

	AnswerText string     `json:"answerText"`
	AnsweredAt *time.Time `json:"answeredAt" graphapi:"nullable"`
	// AnsweredFrom is where the person answered it, in words.
	AnsweredFrom string `json:"answeredFrom"`
	// DeliveredAt is when the answer was typed into the session.
	DeliveredAt   *time.Time `json:"deliveredAt" graphapi:"nullable"`
	DeliveryError string     `json:"deliveryError"`

	CreatedAt  time.Time `json:"createdAt"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

// CodingAssignmentStatus is how far work on its way into a session is.
type CodingAssignmentStatus string

const (
	CodingAssignmentWaitingForHandoff CodingAssignmentStatus = "waiting_for_handoff"
	CodingAssignmentWaitingForIdle    CodingAssignmentStatus = "waiting_for_idle"
	CodingAssignmentSent              CodingAssignmentStatus = "sent"
	CodingAssignmentFailed            CodingAssignmentStatus = "failed"
	CodingAssignmentCanceled          CodingAssignmentStatus = "canceled"
	// CodingAssignmentWaitingToRetire is no work: the session is closed once
	// it is done with what it has.
	CodingAssignmentWaitingToRetire CodingAssignmentStatus = "waiting_to_retire"
	CodingAssignmentRetired         CodingAssignmentStatus = "retired"
	CodingAssignmentRetireFailed    CodingAssignmentStatus = "retire_failed"
)

// CodingWorkStart is how a session begins on work, after what it did before.
type CodingWorkStart string

const (
	// CodingWorkStartFresh clears the conversation first: the work stands on its
	// own, and the session remembers nothing of what came before.
	CodingWorkStartFresh CodingWorkStart = "fresh"
	// CodingWorkStartContinue builds on what the session just did.
	CodingWorkStartContinue CodingWorkStart = "continue"
)

// CodingAssignment is a task on its way into a session: its name, its goal and
// what to do, typed once the session is idle.
type CodingAssignment struct {
	Transfer        *CodingTransfer `json:"-" graphapi:"-"`
	ID              string          `json:"id"`
	AgentID         string          `json:"agentId"`
	ComputerName    string          `json:"computerName"`
	PaneID          string          `json:"paneId"`
	PaneName        string          `json:"paneName"`
	TaskName        string          `json:"taskName"`
	GoalText        string          `json:"goalText"`
	InstructionText string          `json:"instructionText"`
	// IsGoalCleared takes away the goal the session has.
	IsGoalCleared bool `json:"isGoalCleared"`
	// CodingWorkStart is empty for a session that had done nothing yet.
	CodingWorkStart CodingWorkStart `json:"codingWorkStart"`

	SourceComputerName string     `json:"sourceComputerName"`
	SourcePaneID       string     `json:"sourcePaneId"`
	SourcePaneName     string     `json:"sourcePaneName"`
	HandoffAskedAt     *time.Time `json:"handoffAskedAt" graphapi:"nullable"`

	AssignmentStatus CodingAssignmentStatus `json:"assignmentStatus"`
	SentStepCount    int                    `json:"sentStepCount"`
	FailureText      string                 `json:"failureText"`
	CreatedAt        time.Time              `json:"createdAt"`
	ModifiedAt       time.Time              `json:"modifiedAt"`
	SentAt           *time.Time             `json:"sentAt" graphapi:"nullable"`
}

// CodingPrompt is a permission prompt TeaNode answered with yes.
type CodingPrompt struct {
	ID           string    `json:"id"`
	AgentID      string    `json:"agentId"`
	ProjectID    string    `json:"projectId"`
	ComputerName string    `json:"computerName"`
	PaneID       string    `json:"paneId"`
	PaneName     string    `json:"paneName"`
	PromptText   string    `json:"promptText"`
	AnsweredWith string    `json:"answeredWith"`
	CreatedAt    time.Time `json:"createdAt"`
}

// CodingWatchKind is what a session is told of.
type CodingWatchKind string

const (
	// CodingWatchSession is one session, until it next stops.
	CodingWatchSession CodingWatchKind = "session"
	// CodingWatchProject is every session of a project, for its lead.
	CodingWatchProject CodingWatchKind = "project"
	// CodingWatchRun ends with a workflow run or pipeline.
	CodingWatchRun CodingWatchKind = "run"
	// CodingWatchChange is a pull or merge request, until it is merged or
	// closed.
	CodingWatchChange CodingWatchKind = "change"
	// CodingWatchGoals is the goals of a project's sessions, for its lead.
	// Nobody asks for it: TeaNode keeps it for every lead.
	CodingWatchGoals CodingWatchKind = "goals"
	// CodingWatchNote is something a lead is told once, as soon as it can be:
	// the note is its TargetName.
	CodingWatchNote CodingWatchKind = "note"
)

// IsValid says whether it is one of them.
func (self CodingWatchKind) IsValid() bool {
	return self == CodingWatchSession || self == CodingWatchProject || self == CodingWatchRun || self == CodingWatchChange || self == CodingWatchGoals || self == CodingWatchNote
}

// CodingWatch is what a session asked to be told of, so that it does not look
// again and again itself.
type CodingWatch struct {
	ID                     string          `json:"id"`
	AgentID                string          `json:"agentId"`
	WatcherComputerName    string          `json:"watcherComputerName"`
	WatcherPaneID          string          `json:"watcherPaneId"`
	WatcherCodingSessionID string          `json:"watcherCodingSessionId"`
	WatcherName            string          `json:"watcherName"`
	WatchKind              CodingWatchKind `json:"watchKind"`
	ProjectID              string          `json:"projectId"`
	TargetComputerName     string          `json:"targetComputerName"`
	TargetPaneID           string          `json:"targetPaneId"`
	// TargetName is what is watched, in words.
	TargetName string `json:"targetName"`
	ChangeURL  string `json:"changeUrl"`
	// SeenStates is how each thing watched stood at the last look.
	SeenStates map[string]string `json:"-" graphapi:"-"`
	LastToldAt *time.Time        `json:"lastToldAt" graphapi:"nullable"`
	CreatedAt  time.Time         `json:"createdAt"`
	ModifiedAt time.Time         `json:"modifiedAt"`
}

// CodingProgress is how far a session says it is with its work.
type CodingProgress struct {
	ID              string `json:"id"`
	AgentID         string `json:"agentId"`
	ComputerName    string `json:"computerName"`
	PaneID          string `json:"paneId"`
	CodingSessionID string `json:"codingSessionId"`
	// SessionName is what it was called when it said so.
	SessionName string `json:"sessionName"`
	// ProgressFraction is from 0 to 1.
	ProgressFraction float64   `json:"progressFraction"`
	ProgressText     string    `json:"progressText"`
	ReportedAt       time.Time `json:"reportedAt"`
}

// CodingLeadMessage stays with the project when its lead changes.
type CodingLeadMessage struct {
	ID              string     `json:"id"`
	ProjectID       string     `json:"projectId"`
	SenderName      string     `json:"senderName"`
	MessageText     string     `json:"messageText"`
	IsUrgent        bool       `json:"isUrgent"`
	IsStatusRequest bool       `json:"isStatusRequest"`
	CreatedAt       time.Time  `json:"createdAt"`
	ToldAt          *time.Time `json:"toldAt" graphapi:"nullable"`
}

type CodingUsageSample struct {
	AgentID       string
	AccountKey    string
	WindowMinutes int
	ResetsAt      time.Time
	ObservedAt    time.Time
	UsedPercent   float64
}

type CodingTransfer struct {
	IsAwaitingSessionID  bool
	LoadWaitStartedAt    *time.Time
	PaceShare            float64
	ProjectID            string
	SourceSessionID      string
	TargetSessionID      string
	SourceAccountKey     string
	TargetAccountKey     string
	TargetAgentKind      string
	PreviousAssignmentID string
	IsFreshStart         bool
	IsLead               bool
	IsOpening            bool
}

type CodingPlace struct {
	ComputerName string
	PaneID       string
	SessionID    string
	SessionName  string
}

type CodingReady struct {
	AgentID         string
	ProjectID       string
	ChangeURL       string
	HeadCommit      string
	ProofText       string
	ComputerName    string
	PaneID          string
	CodingSessionID string
	ReadyState      string
	InboxID         string
}
