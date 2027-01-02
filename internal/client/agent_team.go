package client

import (
	"context"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The person's coding sessions as a team: accounts, computers, projects with a
// lead, questions and work on its way into a session.

// CodingTeam is everything at once.
type CodingTeam struct {
	ObservedAt           time.Time           `json:"observedAt"`
	Accounts             []*TeamAccount      `json:"accounts"`
	Computers            []*TeamComputer     `json:"computers"`
	Projects             []*TeamProject      `json:"projects"`
	OtherSessions        []*TeamSession      `json:"otherSessions"`
	SuggestedProjects    []*SuggestedProject `json:"suggestedProjects"`
	Assignments          []*CodingAssignment `json:"assignments"`
	WaitingQuestionCount int                 `json:"waitingQuestionCount"`
}

// SuggestedProject is a repository several sessions of no project work on.
type SuggestedProject struct {
	ProjectName     string `json:"projectName"`
	RepositoryMatch string `json:"repositoryMatch"`
	SessionCount    int    `json:"sessionCount"`
}

// TeamAccount is a coding agent account and what is left of its plan.
type TeamAccount struct {
	AccountKey       string               `json:"accountKey"`
	CodingAgentKind  string               `json:"codingAgentKind"`
	AccountEmail     string               `json:"accountEmail"`
	OrganizationName string               `json:"organizationName"`
	PlanName         string               `json:"planName"`
	ComputerNames    []string             `json:"computerNames"`
	SessionCount     int                  `json:"sessionCount"`
	UsageObservedAt  *time.Time           `json:"usageObservedAt"`
	UsageWindows     []*CodingUsageWindow `json:"usageWindows"`
	IsUsageLow       bool                 `json:"isUsageLow"`
	IsUsedUp         bool                 `json:"isUsedUp"`
	UsedUpUntil      *time.Time           `json:"usedUpUntil"`
}

// CodingUsageWindow is one limit of a plan.
type CodingUsageWindow struct {
	Forecast      *CodingForecast `json:"forecast,omitempty" graphapi:"nullable"`
	WindowMinutes int             `json:"windowMinutes"`
	UsedPercent   float64         `json:"usedPercent"`
	ResetsAt      *time.Time      `json:"resetsAt"`
	HasReset      bool            `json:"hasReset"`
}

// TeamComputer is a computer and how loaded it is.
type TeamComputer struct {
	ComputerName        string          `json:"computerName"`
	SessionCount        int             `json:"sessionCount"`
	WorkingSessionCount int             `json:"workingSessionCount"`
	IsProgramTooOld     bool            `json:"isProgramTooOld"`
	IsAnswering         bool            `json:"isAnswering"`
	ComputerHealth      *ComputerHealth `json:"computerHealth"`
	// ComputerSamples are its processor's last hour, the oldest first.
	ComputerSamples []*ComputerSample `json:"computerSamples"`
}

// ComputerSample is how busy a computer was for two minutes.
type ComputerSample struct {
	SampledAt      time.Time `json:"sampledAt"`
	CPUUsedPercent float64   `json:"cpuUsedPercent"`
}

// ComputerHealth is how loaded a computer is; a nil figure is not known.
type ComputerHealth struct {
	LoadAverage        *float64        `json:"loadAverage"`
	CoreCount          int             `json:"coreCount"`
	CPUUsedPercent     *float64        `json:"cpuUsedPercent"`
	MemoryUsedBytes    *int64          `json:"memoryUsedBytes"`
	MemoryTotalBytes   *int64          `json:"memoryTotalBytes"`
	TemperatureCelsius *float64        `json:"temperatureCelsius"`
	Disks              []*ComputerDisk `json:"disks"`
}

// ComputerDisk is a file system.
type ComputerDisk struct {
	MountPath  string `json:"mountPath"`
	FreeBytes  int64  `json:"freeBytes"`
	TotalBytes int64  `json:"totalBytes"`
}

// TeamSession is a coding session and what it does.
type TeamSession struct {
	ComputerName         string              `json:"computerName"`
	PaneID               string              `json:"paneId"`
	PaneName             string              `json:"paneName"`
	CodingAgentKind      string              `json:"codingAgentKind"`
	HerdrSessionState    string              `json:"herdrSessionState"`
	WorkingDirectory     string              `json:"workingDirectory"`
	RepositoryURL        string              `json:"repositoryUrl"`
	AccountKey           string              `json:"accountKey"`
	SessionName          string              `json:"sessionName"`
	IsLead               bool                `json:"isLead"`
	GoalText             string              `json:"goalText"`
	CodingGoalState      string              `json:"codingGoalState"`
	GoalReason           string              `json:"goalReason"`
	LastAgentText        string              `json:"lastAgentText"`
	LastAgentTextAt      *time.Time          `json:"lastAgentTextAt"`
	LastAgentOpeningText string              `json:"lastAgentOpeningText"`
	LastWrittenAt        *time.Time          `json:"lastWrittenAt"`
	Changes              []*TeamChange       `json:"changes"`
	RunningCommandCount  int                 `json:"runningCommandCount"`
	OldestCommandAt      *time.Time          `json:"oldestCommandAt"`
	RunningSubagentCount int                 `json:"runningSubagentCount"`
	TeamAttention        string              `json:"teamAttention"`
	LeadAttention        string              `json:"leadAttention"`
	ProgressFraction     *float64            `json:"progressFraction"`
	ProgressText         string              `json:"progressText"`
	ProgressReportedAt   *time.Time          `json:"progressReportedAt"`
	RetiringAssignmentID string              `json:"retiringAssignmentId"`
	Question             *AgentHerdrQuestion `json:"question"`
}

// TeamChange is a pull or merge request.
type TeamChange struct {
	ChangeLabel string `json:"changeLabel"`
	ChangeURL   string `json:"changeUrl"`
}

// TeamProject is a project with its sessions.
type TeamProject struct {
	Project             *CodingProject   `json:"project"`
	Sessions            []*TeamSession   `json:"sessions"`
	ProjectFolders      []*ProjectFolder `json:"projectFolders"`
	IsLeadMissing       bool             `json:"isLeadMissing"`
	WorkingSessionCount int              `json:"workingSessionCount"`
	AttentionCount      int              `json:"attentionCount"`
	ShownQuestions      []*TeamQuestion  `json:"shownQuestions"`
	LaterQuestionCount  int              `json:"laterQuestionCount"`
	// ProgressChange is how much further it is than at ChangeSinceAt.
	ProgressFraction *float64          `json:"progressFraction"`
	ProgressChange   *float64          `json:"progressChange"`
	ChangeSinceAt    *time.Time        `json:"changeSinceAt"`
	IsPaused         bool              `json:"isPaused"`
	PausedUntil      *time.Time        `json:"pausedUntil"`
	ChangeCounts     *TeamChangeCounts `json:"changeCounts"`
	PictureURL       string            `json:"pictureUrl"`
}

// TeamChangeCounts are how a project's pull and merge requests stand.
type TeamChangeCounts struct {
	MergedTodayCount int `json:"mergedTodayCount"`
	OpenCount        int `json:"openCount"`
	FailingCount     int `json:"failingCount"`
}

// CodingProjectStep is a main step of a project: done, in_progress,
// waiting_for_person or not_started.
type CodingProjectStep struct {
	StepLabel string `json:"stepLabel"`
	StepState string `json:"stepState"`
}

// ProjectFolder is where sessions of a project work, on one computer.
type ProjectFolder struct {
	ComputerName     string `json:"computerName"`
	WorkingDirectory string `json:"workingDirectory"`
	SessionCount     int    `json:"sessionCount"`
}

// CodingProject is a project's settings.
type CodingProject struct {
	ID                            string         `json:"id"`
	ProjectName                   string         `json:"projectName"`
	ProjectKey                    string         `json:"projectKey"`
	SessionMatches                []string       `json:"sessionMatches"`
	LeadComputerName              string         `json:"leadComputerName"`
	LeadPaneID                    string         `json:"leadPaneId"`
	IsLeadKeptRunning             bool           `json:"isLeadKeptRunning"`
	QuestionAsker                 string         `json:"questionAsker"`
	QuestionsShownMost            int            `json:"questionsShownMost"`
	CommonQuestions               []string       `json:"commonQuestions"`
	LeadMessageMinutes            int            `json:"leadMessageMinutes"`
	StatusUpdateMinutes           int            `json:"statusUpdateMinutes"`
	CommandPromptPolicy           string         `json:"commandPromptPolicy"`
	IsAskingBeforeDelete          bool           `json:"isAskingBeforeDelete"`
	IsAskingBeforeSudoOrForcePush bool           `json:"isAskingBeforeSudoOrForcePush"`
	FactRows                      []*TeamFactRow `json:"factRows"`
	FactsPublishedAt              *time.Time     `json:"factsPublishedAt"`
	LastLookedAt                  *time.Time     `json:"lastLookedAt"`

	HeadlineText        string               `json:"headlineText"`
	ProjectSteps        []*CodingProjectStep `json:"projectSteps"`
	NextText            string               `json:"nextText"`
	PictureAttachmentID string               `json:"pictureAttachmentId"`
	ReportedAt          *time.Time           `json:"reportedAt"`
}

// TeamFactRow is a figure a project's sessions published.
type TeamFactRow struct {
	FactLabel string `json:"factLabel"`
	FactValue string `json:"factValue"`
}

// TeamQuestion is a question and what to call it.
type TeamQuestion struct {
	QuestionLabel string          `json:"questionLabel"`
	ProjectName   string          `json:"projectName"`
	Question      *CodingQuestion `json:"question"`
}

// CodingQuestion is a question that a session put to the person.
type CodingQuestion struct {
	ID                string     `json:"id"`
	QuestionText      string     `json:"questionText"`
	QuestionDetail    string     `json:"questionDetail"`
	SuggestedAnswer   string     `json:"suggestedAnswer"`
	AnswerOptions     []string   `json:"answerOptions"`
	IsUrgent          bool       `json:"isUrgent"`
	AskerName         string     `json:"askerName"`
	AskerComputerName string     `json:"askerComputerName"`
	QuestionStatus    string     `json:"questionStatus"`
	AnswerText        string     `json:"answerText"`
	AnsweredAt        *time.Time `json:"answeredAt"`
	AnsweredFrom      string     `json:"answeredFrom"`
	DeliveredAt       *time.Time `json:"deliveredAt"`
	DeliveryError     string     `json:"deliveryError"`
	CreatedAt         time.Time  `json:"createdAt"`
}

// CodingQuestionResult is what became of a question, and what is next.
type CodingQuestionResult struct {
	Question     *TeamQuestion `json:"question"`
	IsShown      bool          `json:"isShown"`
	NextQuestion *TeamQuestion `json:"nextQuestion"`
	WaitingCount int           `json:"waitingCount"`
	DeliveryText string        `json:"deliveryText"`
}

// CodingAssignment is work on its way into a session.
type CodingAssignment struct {
	ID               string    `json:"id"`
	ComputerName     string    `json:"computerName"`
	PaneID           string    `json:"paneId"`
	PaneName         string    `json:"paneName"`
	TaskName         string    `json:"taskName"`
	GoalText         string    `json:"goalText"`
	InstructionText  string    `json:"instructionText"`
	SourcePaneName   string    `json:"sourcePaneName"`
	AssignmentStatus string    `json:"assignmentStatus"`
	FailureText      string    `json:"failureText"`
	CreatedAt        time.Time `json:"createdAt"`
}

// ProjectActivity is how many of a project's sessions were at work over a past
// day, and when its changes were merged.
type ProjectActivity struct {
	ActivityStartsAt    time.Time `json:"activityStartsAt"`
	ActivityStepMinutes int       `json:"activityStepMinutes"`
	// WorkingSessionCounts are the average of each step, nil where nobody
	// looked.
	WorkingSessionCounts []*float64           `json:"workingSessionCounts"`
	MergedAts            []time.Time          `json:"mergedAts"`
	MergedItems          []*ProjectMergedItem `json:"mergedItems"`
}

// ProjectMergedItem identifies one change on the graph, even before the last visit.
type ProjectMergedItem struct {
	ItemLabel string    `json:"itemLabel"`
	ItemTitle string    `json:"itemTitle"`
	ItemURL   string    `json:"itemUrl"`
	MergedAt  time.Time `json:"mergedAt"`
}

type CodingAccountChoice struct {
	AccountKey   string `json:"accountKey"`
	AccountLabel string `json:"accountLabel"`
}

type CodingSuggestion struct {
	SuggestionID           string     `json:"suggestionId"`
	SuggestionKind         string     `json:"suggestionKind"`
	AccountLabel           string     `json:"accountLabel"`
	TargetAccountLabel     string     `json:"targetAccountLabel"`
	ComputerName           string     `json:"computerName"`
	CodingAgentKind        string     `json:"codingAgentKind"`
	SessionNames           []string   `json:"sessionNames"`
	WaitingNames           []string   `json:"waitingNames"`
	PausedNames            []string   `json:"pausedNames"`
	IsUrgent               bool       `json:"isUrgent"`
	IsUsedUp               bool       `json:"isUsedUp"`
	ProjectedAt            *time.Time `json:"projectedAt"`
	ResetsAt               *time.Time `json:"resetsAt"`
	TargetProjectedPercent float64    `json:"targetProjectedPercent"`
	TargetResetsAt         *time.Time `json:"targetResetsAt"`
	WorkingCount           int        `json:"workingCount"`
	IdleCount              int        `json:"idleCount"`
	OpenChangeCount        int        `json:"openChangeCount"`
	WaitingCount           int        `json:"waitingCount"`
	UsedPercent            float64    `json:"usedPercent"`
	CPUUsedPercent         float64    `json:"cpuUsedPercent"`
	MemoryUsedPercent      float64    `json:"memoryUsedPercent"`
	DiskFreeGB             float64    `json:"diskFreeGb"`
}

// CodingProjectPage is one project whole.
type CodingProjectPage struct {
	AccountChoices      []*CodingAccountChoice `json:"accountChoices"`
	AllowedAccountKeys  []string               `json:"allowedAccountKeys"`
	Suggestions         []*CodingSuggestion    `json:"suggestions"`
	FreshStartNotice    string                 `json:"freshStartNotice"`
	LeadWaitingCount    int                    `json:"leadWaitingCount"`
	Activity            *ProjectActivity       `json:"activity"`
	TeamProject         *TeamProject           `json:"teamProject"`
	SinceAt             time.Time              `json:"sinceAt"`
	WorkItems           []*TeamWorkItem        `json:"workItems"`
	WorkFailures        []string               `json:"workFailures"`
	IsWorkTruncated     bool                   `json:"isWorkTruncated"`
	MetGoalSessionNames []string               `json:"metGoalSessionNames"`
	AnsweredPromptCount int                    `json:"answeredPromptCount"`
}

// TeamWorkItem is a pull request, a merge request or a ticket.
type TeamWorkItem struct {
	ReadyCommit       string     `json:"readyCommit"`
	ProofText         string     `json:"proofText"`
	TeamWorkState     string     `json:"teamWorkState"`
	ItemLabel         string     `json:"itemLabel"`
	ItemTitle         string     `json:"itemTitle"`
	ItemURL           string     `json:"itemUrl"`
	IsChange          bool       `json:"isChange"`
	IsDraft           bool       `json:"isDraft"`
	HasConflict       bool       `json:"hasConflict"`
	ChangeChecksState string     `json:"changeChecksState"`
	UpdatedAt         *time.Time `json:"updatedAt"`
	MergedAt          *time.Time `json:"mergedAt"`
	SessionName       string     `json:"sessionName"`
	ComputerName      string     `json:"computerName"`
}

// CodingPromptPage is a page of the permission prompts answered with yes.
type CodingPromptPage struct {
	Prompts    []*CodingPrompt `json:"prompts"`
	TotalCount int             `json:"totalCount"`
}

// CodingPrompt is one of them.
type CodingPrompt struct {
	ComputerName string    `json:"computerName"`
	PaneName     string    `json:"paneName"`
	PromptText   string    `json:"promptText"`
	AnsweredWith string    `json:"answeredWith"`
	CreatedAt    time.Time `json:"createdAt"`
}

// CodingWatch is something a session is told of.
type CodingWatch struct {
	ID                  string     `json:"id"`
	WatcherComputerName string     `json:"watcherComputerName"`
	WatcherName         string     `json:"watcherName"`
	WatchKind           string     `json:"watchKind"`
	TargetComputerName  string     `json:"targetComputerName"`
	TargetName          string     `json:"targetName"`
	ChangeURL           string     `json:"changeUrl"`
	LastToldAt          *time.Time `json:"lastToldAt"`
	CreatedAt           time.Time  `json:"createdAt"`
}

const (
	codingProjectFields = `{ id projectName projectKey sessionMatches leadComputerName leadPaneId isLeadKeptRunning questionAsker questionsShownMost
  commonQuestions leadMessageMinutes statusUpdateMinutes commandPromptPolicy isAskingBeforeDelete isAskingBeforeSudoOrForcePush
  factRows { factLabel factValue } factsPublishedAt lastLookedAt
  headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt }`

	teamSessionFields = `{ computerName paneId paneName codingAgentKind herdrSessionState workingDirectory repositoryUrl accountKey sessionName isLead
  goalText codingGoalState goalReason lastAgentText lastAgentTextAt lastAgentOpeningText lastWrittenAt changes { changeLabel changeUrl }
  runningCommandCount oldestCommandAt runningSubagentCount teamAttention leadAttention progressFraction progressText progressReportedAt retiringAssignmentId
  question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript options { optionNumber optionLabel optionDescription herdrOptionKind } } }`

	teamQuestionFields = `{ questionLabel projectName question { id questionText questionDetail suggestedAnswer answerOptions isUrgent askerName askerComputerName
  questionStatus answerText answeredAt answeredFrom deliveredAt deliveryError createdAt } }`

	teamProjectFields = `{ project ` + codingProjectFields + ` sessions ` + teamSessionFields + ` projectFolders { computerName workingDirectory sessionCount } isLeadMissing workingSessionCount attentionCount
  shownQuestions ` + teamQuestionFields + ` laterQuestionCount
  progressFraction progressChange changeSinceAt isPaused pausedUntil changeCounts { mergedTodayCount openCount failingCount } pictureUrl }`

	codingAssignmentFields = `{ id computerName paneId paneName taskName goalText instructionText sourcePaneName assignmentStatus failureText createdAt }`

	codingQuestionResultFields = `{ question ` + teamQuestionFields + ` isShown nextQuestion ` + teamQuestionFields + ` waitingCount deliveryText }`

	DocumentIsCodingLead  = `query ($computer: String!, $pane: String!) { IsCodingLead(computer: $computer, pane: $pane) }`
	DocumentGetCodingTeam = `query { GetCodingTeam { observedAt
  accounts { accountKey codingAgentKind accountEmail organizationName planName computerNames sessionCount usageObservedAt
    usageWindows { windowMinutes usedPercent resetsAt hasReset forecast { observedAt projectedAt projectedPercent isAverage isStale isWarning isFirst } } isUsageLow isUsedUp usedUpUntil }
  computers { computerName sessionCount workingSessionCount isProgramTooOld isAnswering
    computerHealth { loadAverage coreCount cpuUsedPercent memoryUsedBytes memoryTotalBytes temperatureCelsius disks { mountPath freeBytes totalBytes } } computerSamples { sampledAt cpuUsedPercent } }
  projects ` + teamProjectFields + ` otherSessions ` + teamSessionFields + ` suggestedProjects { projectName repositoryMatch sessionCount } assignments ` + codingAssignmentFields + ` waitingQuestionCount } }`

	mergedItemFields = `mergedItems { itemLabel itemTitle itemUrl mergedAt }`
	projectReadStart = `query ($project: String!, $since: DateTime) { GetCodingProject(project: $project, since: $since) {
  teamProject ` + teamProjectFields + ` sinceAt
  activity { activityStartsAt activityStepMinutes workingSessionCounts mergedAts `
	projectReadEnd = ` }
  accountChoices { accountKey accountLabel } allowedAccountKeys freshStartNotice
  suggestions { suggestionId suggestionKind accountLabel targetAccountLabel computerName codingAgentKind
    sessionNames waitingNames pausedNames isUrgent isUsedUp projectedAt resetsAt targetProjectedPercent targetResetsAt
    workingCount idleCount openChangeCount waitingCount usedPercent cpuUsedPercent memoryUsedPercent diskFreeGb }
  workItems { readyCommit proofText teamWorkState itemLabel itemTitle itemUrl isChange isDraft hasConflict changeChecksState updatedAt mergedAt sessionName computerName }
  workFailures isWorkTruncated metGoalSessionNames answeredPromptCount leadWaitingCount } }`

	DocumentGetCodingProject    = projectReadStart + mergedItemFields + projectReadEnd
	DocumentListCodingQuestions = `query ($project: String, $questionStatus: String, $limit: Int) {
  ListCodingQuestions(project: $project, questionStatus: $questionStatus, limit: $limit) ` + teamQuestionFields + ` }`

	DocumentListCodingPrompts = `query ($project: String!, $limit: Int, $offset: Int) { ListCodingPrompts(project: $project, limit: $limit, offset: $offset) {
  prompts { computerName paneName promptText answeredWith createdAt } totalCount } }`

	DocumentSaveCodingProject = `mutation ($project: String, $projectName: String, $projectKey: String, $sessionMatches: [String!], $allowedAccountKeys: [String!], $leadComputer: String, $leadPane: String,
  $isLeadKeptRunning: Boolean, $questionAsker: String, $questionsShownMost: Int, $commonQuestions: [String!], $statusUpdateMinutes: Int, $leadMessageMinutes: Int,
  $commandPromptPolicy: String, $isAskingBeforeDelete: Boolean, $isAskingBeforeSudoOrForcePush: Boolean) {
  SaveCodingProject(project: $project, projectName: $projectName, projectKey: $projectKey, sessionMatches: $sessionMatches, allowedAccountKeys: $allowedAccountKeys, leadComputer: $leadComputer, leadPane: $leadPane,
    isLeadKeptRunning: $isLeadKeptRunning, questionAsker: $questionAsker, questionsShownMost: $questionsShownMost, commonQuestions: $commonQuestions,
    statusUpdateMinutes: $statusUpdateMinutes, leadMessageMinutes: $leadMessageMinutes, commandPromptPolicy: $commandPromptPolicy, isAskingBeforeDelete: $isAskingBeforeDelete,
    isAskingBeforeSudoOrForcePush: $isAskingBeforeSudoOrForcePush) ` + codingProjectFields + ` }`

	DocumentDeleteCodingProject = `mutation ($project: String!) { DeleteCodingProject(project: $project) }`

	DocumentOrderCodingProjects = `mutation ($projects: [String!]!) { OrderCodingProjects(projects: $projects) ` + codingProjectFields + ` }`

	DocumentReportCodingProject = `mutation ($project: String, $computer: String, $codingSessionId: String, $pane: String, $progressFraction: Float, $headlineText: String, $projectSteps: [CodingProjectStepInput!], $nextText: String, $pictureName: String) {
  ReportCodingProject(project: $project, computer: $computer, codingSessionId: $codingSessionId, pane: $pane, progressFraction: $progressFraction, headlineText: $headlineText, projectSteps: $projectSteps, nextText: $nextText, pictureName: $pictureName) {
    project ` + codingProjectFields + ` pictureUpload { attachmentId name uploadUrl maxBytes } } }`

	DocumentPublishCodingFacts = `mutation ($project: String!, $factRows: [FeedFactRowInput!]!) { PublishCodingFacts(project: $project, factRows: $factRows) ` + codingProjectFields + ` }`

	DocumentAskCodingQuestion = `mutation ($project: String, $computer: String, $codingSessionId: String, $pane: String, $askerName: String, $questionText: String!, $questionDetail: String,
  $suggestedAnswer: String, $answerOptions: [String!], $isUrgent: Boolean) {
  AskCodingQuestion(project: $project, computer: $computer, codingSessionId: $codingSessionId, pane: $pane, askerName: $askerName, questionText: $questionText, questionDetail: $questionDetail,
    suggestedAnswer: $suggestedAnswer, answerOptions: $answerOptions, isUrgent: $isUrgent) ` + codingQuestionResultFields + ` }`

	DocumentAnswerCodingQuestion = `mutation ($question: String!, $answerText: String!) { AnswerCodingQuestion(question: $question, answerText: $answerText) ` + codingQuestionResultFields + ` }`

	DocumentPostponeCodingQuestion = `mutation ($question: String!) { PostponeCodingQuestion(question: $question) ` + codingQuestionResultFields + ` }`

	DocumentWithdrawCodingQuestion = `mutation ($question: String!) { WithdrawCodingQuestion(question: $question) ` + codingQuestionResultFields + ` }`

	DocumentAssignCodingWork = `mutation ($computer: String, $pane: String!, $taskName: String, $goalText: String, $instructionText: String, $isGoalCleared: Boolean,
  $shouldReplaceGoal: Boolean, $codingWorkStart: String, $fromComputer: String, $fromPane: String) {
  AssignCodingWork(computer: $computer, pane: $pane, taskName: $taskName, goalText: $goalText, instructionText: $instructionText, isGoalCleared: $isGoalCleared,
    shouldReplaceGoal: $shouldReplaceGoal, codingWorkStart: $codingWorkStart, fromComputer: $fromComputer, fromPane: $fromPane) ` + codingAssignmentFields + ` }`

	DocumentOpenCodingSession = `mutation ($project: String!, $computer: String, $directory: String, $codingAgentKind: String, $agentName: String, $shouldSkipPermissions: Boolean, $fromPane: String) {
  OpenCodingSession(project: $project, computer: $computer, directory: $directory, codingAgentKind: $codingAgentKind, agentName: $agentName, shouldSkipPermissions: $shouldSkipPermissions, fromPane: $fromPane) { computer paneId paneName codingAgentKind workingDirectory openPlacement } }`

	DocumentRetireCodingSession = `mutation ($computer: String, $pane: String!, $fromPane: String) { RetireCodingSession(computer: $computer, pane: $pane, fromPane: $fromPane) ` + codingAssignmentFields + ` }`

	DocumentCancelCodingAssignment = `mutation ($assignmentId: String!) { CancelCodingAssignment(assignmentId: $assignmentId) ` + codingAssignmentFields + ` }`

	DocumentReportCodingProgress = `mutation ($computer: String, $codingSessionId: String, $pane: String!, $progressFraction: Float, $progressText: String) {
  ReportCodingProgress(computer: $computer, codingSessionId: $codingSessionId, pane: $pane, progressFraction: $progressFraction, progressText: $progressText) ` + teamSessionFields + ` }`
	DocumentWatchCodingTeam = `mutation ($computer: String, $codingSessionId: String, $pane: String!, $targetComputer: String, $targetPane: String, $changeUrl: String, $isStopped: Boolean) {
  WatchCodingTeam(computer: $computer, codingSessionId: $codingSessionId, pane: $pane, targetComputer: $targetComputer, targetPane: $targetPane, changeUrl: $changeUrl, isStopped: $isStopped) {
    id watcherComputerName watcherName watchKind targetComputerName targetName changeUrl lastToldAt createdAt } }`

	leadMessageFields      = `{ id senderName messageText isUrgent createdAt toldAt }`
	DocumentTellCodingLead = `mutation ($project: String, $computer: String, $pane: String, $codingSessionId: String, $senderName: String, $messageText: String!, $isUrgent: Boolean) {
 TellCodingLead(project: $project, computer: $computer, pane: $pane, codingSessionId: $codingSessionId, senderName: $senderName, messageText: $messageText, isUrgent: $isUrgent) ` + leadMessageFields + ` }`
	DocumentCodingInbox = `mutation ($project: String, $computer: String, $pane: String, $codingSessionId: String, $messageId: String, $includeTold: Boolean) {
 CodingInbox(project: $project, computer: $computer, pane: $pane, codingSessionId: $codingSessionId, messageId: $messageId, includeTold: $includeTold) ` + leadMessageFields + ` }`
	DocumentAskCodingLead = `mutation ($project: String!, $text: String!) { AskCodingLead(project: $project, text: $text) ` + teamSessionFields + ` }`
)

// CodingTeamDocuments are the documents by their operation.
var CodingTeamDocuments = map[string]string{
	"MarkCodingReady": `mutation ($changeUrl: String!, $proofText: String!, $computer: String!, $pane: String!, $codingSessionId: String) {
        MarkCodingReady(changeUrl:$changeUrl,proofText:$proofText,computer:$computer,pane:$pane,codingSessionId:$codingSessionId) }`,
	"FreshStartCodingLead": `mutation ($project: String!, $noteText: String!, $computer: String, $pane: String, $codingSessionId: String) {
        FreshStartCodingLead(project:$project,noteText:$noteText,computer:$computer,pane:$pane,codingSessionId:$codingSessionId) }`,
	"ApplyCodingSuggestion": `mutation ($project: String!, $suggestionId: String!, $isDismissed: Boolean!) {
        ApplyCodingSuggestion(project:$project,suggestionId:$suggestionId,isDismissed:$isDismissed) }`,
	"GetCodingTeam":          DocumentGetCodingTeam,
	"IsCodingLead":           DocumentIsCodingLead,
	"GetCodingProject":       DocumentGetCodingProject,
	"ListCodingQuestions":    DocumentListCodingQuestions,
	"ListCodingPrompts":      DocumentListCodingPrompts,
	"SaveCodingProject":      DocumentSaveCodingProject,
	"DeleteCodingProject":    DocumentDeleteCodingProject,
	"OrderCodingProjects":    DocumentOrderCodingProjects,
	"PublishCodingFacts":     DocumentPublishCodingFacts,
	"ReportCodingProject":    DocumentReportCodingProject,
	"AskCodingQuestion":      DocumentAskCodingQuestion,
	"AnswerCodingQuestion":   DocumentAnswerCodingQuestion,
	"PostponeCodingQuestion": DocumentPostponeCodingQuestion,
	"WithdrawCodingQuestion": DocumentWithdrawCodingQuestion,
	"AssignCodingWork":       DocumentAssignCodingWork,
	"OpenCodingSession":      DocumentOpenCodingSession,
	"RetireCodingSession":    DocumentRetireCodingSession,
	"CancelCodingAssignment": DocumentCancelCodingAssignment,
	"WatchCodingTeam":        DocumentWatchCodingTeam,
	"ReportCodingProgress":   DocumentReportCodingProgress,
	"TellCodingLead":         DocumentTellCodingLead, "CodingInbox": DocumentCodingInbox,
	"AskCodingLead": DocumentAskCodingLead,
}

// executeTeam sends an operation's document and gives its answer.
func executeTeam[Result any](ctx context.Context, executor Executor, operation string, variables map[string]any) (Result, error) {
	var result map[string]Result
	var none Result
	document := CodingTeamDocuments[operation]
	if err := executor.Execute(ctx, document, variables, &result); err != nil {
		return none, err
	}
	return result[operation], nil
}

func IsCodingLead(ctx context.Context, executor Executor, computer, pane string) (bool, error) {
	return executeTeam[bool](ctx, executor, "IsCodingLead", map[string]any{"computer": computer, "pane": pane})
}

func GetCodingTeam(ctx context.Context, executor Executor) (*CodingTeam, error) {
	return executeTeam[*CodingTeam](ctx, executor, "GetCodingTeam", nil)
}

func GetCodingProject(ctx context.Context, executor Executor, project string) (*CodingProjectPage, error) {
	variables := map[string]any{"project": project}
	page, err := executeTeam[*CodingProjectPage](ctx, executor, "GetCodingProject", variables)
	if err == nil {
		return page, nil
	}
	// Older servers know the merge times but not the items.
	problem := errorprefix.ForPerson(err)
	if !strings.Contains(problem, "Cannot query field") || !strings.Contains(problem, "mergedItems") {
		return nil, err
	}
	var response struct{ GetCodingProject *CodingProjectPage }
	err = executor.Execute(ctx, projectReadStart+projectReadEnd, variables, &response)
	return response.GetCodingProject, err
}

func ListCodingQuestions(ctx context.Context, executor Executor, project, questionStatus string, limit int) ([]*TeamQuestion, error) {
	return executeTeam[[]*TeamQuestion](ctx, executor, "ListCodingQuestions",
		map[string]any{"project": project, "questionStatus": questionStatus, "limit": limit})
}

func ListCodingPrompts(ctx context.Context, executor Executor, project string, limit, offset int) (*CodingPromptPage, error) {
	return executeTeam[*CodingPromptPage](ctx, executor, "ListCodingPrompts", map[string]any{"project": project, "limit": limit, "offset": offset})
}

// SaveCodingProject changes the settings named in changes, by the operation's
// own argument names, and leaves the rest; without a project it makes one.
func SaveCodingProject(ctx context.Context, executor Executor, project string, changes map[string]any) (*CodingProject, error) {
	variables := map[string]any{"project": project}
	for name, value := range changes {
		variables[name] = value
	}
	return executeTeam[*CodingProject](ctx, executor, "SaveCodingProject", variables)
}

func DeleteCodingProject(ctx context.Context, executor Executor, project string) error {
	_, err := executeTeam[bool](ctx, executor, "DeleteCodingProject", map[string]any{"project": project})
	return err
}

func OrderCodingProjects(ctx context.Context, executor Executor, projects []string) ([]*CodingProject, error) {
	return executeTeam[[]*CodingProject](ctx, executor, "OrderCodingProjects", map[string]any{"projects": projects})
}

func PublishCodingFacts(ctx context.Context, executor Executor, project string, factRows []*TeamFactRow) (*CodingProject, error) {
	rows := make([]map[string]any, 0, len(factRows))
	for _, row := range factRows {
		rows = append(rows, map[string]any{"factLabel": row.FactLabel, "factValue": row.FactValue})
	}
	return executeTeam[*CodingProject](ctx, executor, "PublishCodingFacts", map[string]any{"project": project, "factRows": rows})
}

// CodingProjectReport is what a lead says of its project; what is nil stays as
// it was. Without a project it is the one the session in Pane leads.
type CodingProjectReport struct {
	CodingSessionID  string
	Project          string
	Computer         string
	Pane             string
	ProgressFraction *float64
	HeadlineText     *string
	ProjectSteps     []*CodingProjectStep
	NextText         *string
	// PictureName is the name of the picture's file; an empty one takes the
	// picture away.
	PictureName *string
}

// CodingProjectReported is the project now, and where the picture's bytes go.
type CodingProjectReported struct {
	Project       *CodingProject   `json:"project"`
	PictureUpload *AgentFileUpload `json:"pictureUpload"`
}

func ReportCodingProject(ctx context.Context, executor Executor, report *CodingProjectReport) (*CodingProjectReported, error) {
	variables := map[string]any{"project": report.Project, "computer": report.Computer, "codingSessionId": report.CodingSessionID, "pane": report.Pane}
	if report.ProgressFraction != nil {
		variables["progressFraction"] = *report.ProgressFraction
	}
	for name, value := range map[string]*string{"headlineText": report.HeadlineText, "nextText": report.NextText, "pictureName": report.PictureName} {
		if value != nil {
			variables[name] = *value
		}
	}
	if report.ProjectSteps != nil {
		steps := make([]map[string]any, 0, len(report.ProjectSteps))
		for _, step := range report.ProjectSteps {
			steps = append(steps, map[string]any{"stepLabel": step.StepLabel, "stepState": step.StepState})
		}
		variables["projectSteps"] = steps
	}
	return executeTeam[*CodingProjectReported](ctx, executor, "ReportCodingProject", variables)
}

// SendCodingProjectPicture sends the picture a report named.
func SendCodingProjectPicture(ctx context.Context, connection *Client, reported *CodingProjectReported, name string, content []byte) error {
	if reported.PictureUpload == nil {
		return errorprefix.New("client: the server answered no address for the picture")
	}
	return sendUpload(ctx, connection, reported.PictureUpload, name, "", content)
}

// CodingQuestionAsk is a question to put to the person: from a session, named
// by its computer and pane, or from somebody else, by a name.
type CodingQuestionAsk struct {
	CodingSessionID string
	Project         string
	Computer        string
	Pane            string
	AskerName       string
	QuestionText    string
	QuestionDetail  string
	SuggestedAnswer string
	AnswerOptions   []string
	IsUrgent        bool
}

func AskCodingQuestion(ctx context.Context, executor Executor, ask *CodingQuestionAsk) (*CodingQuestionResult, error) {
	return executeTeam[*CodingQuestionResult](ctx, executor, "AskCodingQuestion", map[string]any{
		"project": ask.Project, "computer": ask.Computer, "codingSessionId": ask.CodingSessionID, "pane": ask.Pane, "askerName": ask.AskerName, "questionText": ask.QuestionText, "questionDetail": ask.QuestionDetail,
		"suggestedAnswer": ask.SuggestedAnswer, "answerOptions": append([]string{}, ask.AnswerOptions...), "isUrgent": ask.IsUrgent})
}

func AnswerCodingQuestion(ctx context.Context, executor Executor, question, answerText string) (*CodingQuestionResult, error) {
	return executeTeam[*CodingQuestionResult](ctx, executor, "AnswerCodingQuestion", map[string]any{"question": question, "answerText": answerText})
}

func PostponeCodingQuestion(ctx context.Context, executor Executor, question string) (*CodingQuestionResult, error) {
	return executeTeam[*CodingQuestionResult](ctx, executor, "PostponeCodingQuestion", map[string]any{"question": question})
}

func WithdrawCodingQuestion(ctx context.Context, executor Executor, question string) (*CodingQuestionResult, error) {
	return executeTeam[*CodingQuestionResult](ctx, executor, "WithdrawCodingQuestion", map[string]any{"question": question})
}

// CodingAssign is work for a session.
type CodingAssign struct {
	Computer          string
	Pane              string
	TaskName          string
	GoalText          string
	InstructionText   string
	IsGoalCleared     bool
	ShouldReplaceGoal bool
	// CodingWorkStart is fresh or continue.
	CodingWorkStart string
	FromComputer    string
	FromPane        string
}

func AssignCodingWork(ctx context.Context, executor Executor, assign *CodingAssign) (*CodingAssignment, error) {
	return executeTeam[*CodingAssignment](ctx, executor, "AssignCodingWork", map[string]any{
		"computer": assign.Computer, "pane": assign.Pane, "taskName": assign.TaskName, "goalText": assign.GoalText, "instructionText": assign.InstructionText,
		"isGoalCleared": assign.IsGoalCleared, "shouldReplaceGoal": assign.ShouldReplaceGoal, "codingWorkStart": assign.CodingWorkStart, "fromComputer": assign.FromComputer, "fromPane": assign.FromPane})
}

// CodingOpen is a session to open for a project; where is the folder most of
// its sessions work in when left out.
type CodingOpen struct {
	Project               string
	Computer              string
	Directory             string
	CodingAgentKind       string
	AgentName             string
	ShouldSkipPermissions bool
	FromPane              string
}

// OpenedCodingSession is where it is.
type OpenedCodingSession struct {
	OpenPlacement    string `json:"openPlacement,omitempty"`
	ComputerName     string `json:"computer"`
	PaneID           string `json:"paneId"`
	PaneName         string `json:"paneName"`
	CodingAgentKind  string `json:"codingAgentKind"`
	WorkingDirectory string `json:"workingDirectory"`
}

func OpenCodingSession(ctx context.Context, executor Executor, open *CodingOpen) (*OpenedCodingSession, error) {
	return executeTeam[*OpenedCodingSession](ctx, executor, "OpenCodingSession", map[string]any{"project": open.Project, "computer": open.Computer, "directory": open.Directory,
		"codingAgentKind": open.CodingAgentKind, "agentName": open.AgentName, "shouldSkipPermissions": open.ShouldSkipPermissions, "fromPane": open.FromPane})
}

// RetireCodingSession has a session closed once it is done.
func RetireCodingSession(ctx context.Context, executor Executor, computerName, pane, fromPane string) (*CodingAssignment, error) {
	return executeTeam[*CodingAssignment](ctx, executor, "RetireCodingSession", map[string]any{"computer": computerName, "pane": pane, "fromPane": fromPane})
}

func CancelCodingAssignment(ctx context.Context, executor Executor, assignmentId string) (*CodingAssignment, error) {
	return executeTeam[*CodingAssignment](ctx, executor, "CancelCodingAssignment", map[string]any{"assignmentId": assignmentId})
}

// CodingWatchAsk says which session is told of what: a session, a change, a run, or
// with neither the project it leads.
type CodingWatchAsk struct {
	CodingSessionID string
	Computer        string
	Pane            string
	TargetComputer  string
	TargetPane      string
	ChangeURL       string
	IsStopped       bool
}

func WatchCodingTeam(ctx context.Context, executor Executor, ask *CodingWatchAsk) ([]*CodingWatch, error) {
	return executeTeam[[]*CodingWatch](ctx, executor, "WatchCodingTeam", map[string]any{"computer": ask.Computer, "codingSessionId": ask.CodingSessionID, "pane": ask.Pane,
		"targetComputer": ask.TargetComputer, "targetPane": ask.TargetPane, "changeUrl": ask.ChangeURL, "isStopped": ask.IsStopped})
}

func AskCodingLead(ctx context.Context, executor Executor, project, text string) (*TeamSession, error) {
	return executeTeam[*TeamSession](ctx, executor, "AskCodingLead", map[string]any{"project": project, "text": text})
}

// ReportCodingProgress says how far a session is, from 0 to 1; nil takes that
// away.
func ReportCodingProgress(ctx context.Context, executor Executor, computerName, pane, codingSessionId string, progressFraction *float64, progressText string) (*TeamSession, error) {
	return executeTeam[*TeamSession](ctx, executor, "ReportCodingProgress", map[string]any{"computer": computerName, "pane": pane, "codingSessionId": codingSessionId, "progressFraction": progressFraction, "progressText": progressText})
}

type CodingForecast struct {
	ObservedAt       time.Time           `json:"observedAt"`
	ProjectedAt      time.Time           `json:"projectedAt"`
	ProjectedPercent float64             `json:"projectedPercent"`
	IsAverage        bool                `json:"isAverage"`
	IsStale          bool                `json:"isStale"`
	IsWarning        bool                `json:"isWarning"`
	IsFirst          bool                `json:"isFirst"`
	Samples          []*CodingUsagePoint `json:"samples"`
}

type CodingUsagePoint struct {
	ObservedAt  time.Time `json:"observedAt"`
	UsedPercent float64   `json:"usedPercent"`
}

type CodingLeadMessage struct {
	ID          string     `json:"id"`
	SenderName  string     `json:"senderName"`
	MessageText string     `json:"messageText"`
	IsUrgent    bool       `json:"isUrgent"`
	CreatedAt   time.Time  `json:"createdAt"`
	ToldAt      *time.Time `json:"toldAt"`
}

type CodingSender struct {
	Project         string
	Computer        string
	Pane            string
	CodingSessionID string
}

func (self CodingSender) variables() map[string]any {
	return map[string]any{"project": self.Project, "computer": self.Computer, "pane": self.Pane, "codingSessionId": self.CodingSessionID}
}

func TellCodingLead(ctx context.Context, executor Executor, sender CodingSender, senderName, messageText string, isUrgent bool) (*CodingLeadMessage, error) {
	variables := sender.variables()
	variables["senderName"], variables["messageText"], variables["isUrgent"] = senderName, messageText, isUrgent
	return executeTeam[*CodingLeadMessage](ctx, executor, "TellCodingLead", variables)
}

func CodingInbox(ctx context.Context, executor Executor, sender CodingSender, messageId string, includeTold bool) ([]*CodingLeadMessage, error) {
	variables := sender.variables()
	variables["messageId"], variables["includeTold"] = messageId, includeTold
	return executeTeam[[]*CodingLeadMessage](ctx, executor, "CodingInbox", variables)
}

func MarkCodingReady(ctx context.Context, executor Executor, sender CodingSender, changeUrl, proofText string) (string, error) {
	return executeTeam[string](ctx, executor, "MarkCodingReady", map[string]any{"computer": sender.Computer, "pane": sender.Pane, "codingSessionId": sender.CodingSessionID, "changeUrl": changeUrl, "proofText": proofText})
}

func FreshStartCodingLead(ctx context.Context, executor Executor, sender CodingSender, noteText string) (string, error) {
	return executeTeam[string](ctx, executor, "FreshStartCodingLead", map[string]any{"project": sender.Project, "computer": sender.Computer, "pane": sender.Pane, "codingSessionId": sender.CodingSessionID, "noteText": noteText})
}

func ApplyCodingSuggestion(ctx context.Context, executor Executor, project, suggestionId string, isDismissed bool) (bool, error) {
	return executeTeam[bool](ctx, executor, "ApplyCodingSuggestion", map[string]any{"project": project, "suggestionId": suggestionId, "isDismissed": isDismissed})
}
