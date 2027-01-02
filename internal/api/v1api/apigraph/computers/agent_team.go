package computers

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/graphapi"
)

// The person's coding sessions as a team: projects with a lead, what is left
// in each, the questions that wait on the person, and work on its way into a
// session. The dashboard, the phone apps, the command line's team and the
// agent's team tool all call these. docs/subsystems/coding-team.md.

// AgentTeamQuery reads the team.
type AgentTeamQuery interface {
	// The Claude and Codex accounts with what is left of each plan, the
	// computers with how loaded each is, and the coding sessions by
	// project, with what each does, which needs a look, and the questions
	// to answer now. Needs agent:use.
	GetCodingTeam(ctx context.Context) (*codingteam.CodingTeam, error)

	// One account with its usage history for the graph.
	GetCodingAccount(ctx context.Context, arguments GetCodingAccountArguments) (*codingteam.TeamAccount, error)
	IsCodingLead(ctx context.Context, arguments IsCodingLeadArguments) (bool, error)

	// One project whole: its sessions, its questions, and its open work
	// from GitHub or GitLab, with what changed since a moment, or since the
	// caller last looked. Needs agent:use.
	GetCodingProject(ctx context.Context, arguments GetCodingProjectArguments) (*codingteam.CodingProjectPage, error)

	// The questions of a project, or of every project, in a status: waiting
	// ones by default, in the order they are shown. Needs agent:use.
	ListCodingQuestions(ctx context.Context, arguments ListCodingQuestionsArguments) ([]*codingteam.TeamQuestion, error)

	// The permission prompts that were answered with yes for a project
	// because it always says yes, the newest first. Needs agent:use.
	ListCodingPrompts(ctx context.Context, arguments ListCodingPromptsArguments) (*CodingPromptPage, error)
}

// AgentTeamMutation changes it.
type AgentTeamMutation interface {
	MarkCodingReady(ctx context.Context, arguments MarkCodingReadyArguments) (string, error)
	FreshStartCodingLead(ctx context.Context, arguments FreshStartCodingLeadArguments) (string, error)
	ApplyCodingSuggestion(ctx context.Context, arguments ApplyCodingSuggestionArguments) (bool, error)

	// Leave a report for the project lead. Needs agent:use.
	TellCodingLead(ctx context.Context, arguments TellCodingLeadArguments) (*models.CodingLeadMessage, error)
	// Collect waiting reports as the lead, or read history. Needs agent:use.
	CodingInbox(ctx context.Context, arguments CodingInboxArguments) ([]*models.CodingLeadMessage, error)

	// Make a project, or change the settings given of one. Having it say yes
	// to permission prompts, or widening what gets that yes, is refused to
	// anything but the caller's own tap on the dashboard or in a phone app.
	// Needs agent:use.
	SaveCodingProject(ctx context.Context, arguments SaveCodingProjectArguments) (*models.CodingProject, error)

	// Take a project away with its questions. Its sessions stay as they
	// are. Needs agent:use.
	DeleteCodingProject(ctx context.Context, arguments CodingProjectArguments) (bool, error)

	// Put the projects in the order given, the most important first. Needs
	// agent:use.
	OrderCodingProjects(ctx context.Context, arguments OrderCodingProjectsArguments) ([]*models.CodingProject, error)

	// Note that the caller looked at a project now. Needs agent:use.
	MarkCodingProjectLooked(ctx context.Context, arguments CodingProjectArguments) (bool, error)

	// Replace the figures a project shows, each a label and a value, with
	// those its sessions give. Needs agent:use.
	PublishCodingFacts(ctx context.Context, arguments PublishCodingFactsArguments) (*models.CodingProject, error)

	// Say how a whole project stands, for a look at a glance: how far it is
	// from 0 to 1, one sentence, its main steps, what is next, and a picture.
	// What is left out stays as it was. Without a project it is the one the
	// session leads. A picture is uploaded to the address in the answer. Needs
	// agent:use.
	ReportCodingProject(ctx context.Context, arguments ReportCodingProjectArguments) (*CodingProjectReported, error)

	// Put a question to the caller, in a project's list. Refused, with what
	// to do instead, when the project does not let the one asking do so.
	// Needs agent:use.
	AskCodingQuestion(ctx context.Context, arguments AskCodingQuestionArguments) (*codingteam.CodingQuestionResult, error)

	// Answer a question by its id or its label, such as KIT-7. The answer is
	// typed into the session that asked. The first answer counts. Needs
	// agent:use.
	AnswerCodingQuestion(ctx context.Context, arguments AnswerCodingQuestionArguments) (*codingteam.CodingQuestionResult, error)

	// Send a question behind the rest of its project. Needs agent:use.
	PostponeCodingQuestion(ctx context.Context, arguments CodingQuestionArguments) (*codingteam.CodingQuestionResult, error)

	// Take a question back: nobody needs its answer. Needs agent:use.
	WithdrawCodingQuestion(ctx context.Context, arguments CodingQuestionArguments) (*codingteam.CodingQuestionResult, error)

	// Give work to a session: a name, a goal and an instruction, typed in
	// once it is idle; or have it take over another session's work, which
	// is asked for a handoff note first. Refused while it is still at a
	// goal, unless that may be replaced. Needs agent:use.
	AssignCodingWork(ctx context.Context, arguments AssignCodingWorkArguments) (*models.CodingAssignment, error)

	// Open Claude Code or Codex for a project, beside its sessions and in the
	// folder most of them work in unless another is given, and tell its lead.
	// Needs agent:use.
	OpenCodingSession(ctx context.Context, arguments OpenCodingSessionArguments) (*AgentHerdrSessionView, error)

	// Close a session once it is done: idle, its goal met or cleared, nothing
	// it started still running and no answer awaited. Its project's lead is
	// told. CancelCodingAssignment takes it back until then. Needs agent:use.
	RetireCodingSession(ctx context.Context, arguments RetireCodingSessionArguments) (*models.CodingAssignment, error)

	// Take back work that is not typed in yet. Needs agent:use.
	CancelCodingAssignment(ctx context.Context, arguments CancelCodingAssignmentArguments) (*models.CodingAssignment, error)

	// Have a session told when something it waits for happens, so that it
	// need not look again and again: when another session stops, asks or is
	// gone; when a pull or merge request's checks finish, it has a conflict,
	// or it is merged or closed; once when a GitHub Actions run or GitLab pipeline
	// ends (watch each rerun again); or, with neither named, when any session of
	// the project it leads stops. Answers with all the session waits for.
	// Needs agent:use.
	WatchCodingTeam(ctx context.Context, arguments WatchCodingTeamArguments) ([]*models.CodingWatch, error)

	// Say how far a coding session is with its work, by its own estimate from
	// 0 to 1 and in a few words; without a fraction, take that away. New work
	// begins it over. Needs agent:use.
	ReportCodingProgress(ctx context.Context, arguments ReportCodingProgressArguments) (*codingteam.TeamSession, error)

	// Type a question or an instruction into a project's lead. A lead at
	// work reads it in its turn. Needs agent:use.
	AskCodingLead(ctx context.Context, arguments AskCodingLeadArguments) (*codingteam.TeamSession, error)
}

// CodingProjectArguments name a project, by its id, key or name.
type CodingProjectArguments struct {
	Project string `json:"project"`
}

// GetCodingProjectArguments name a project, and the moment to tell of changes
// from.
type GetCodingProjectArguments struct {
	Project string     `json:"project"`
	Since   *time.Time `json:"since" graphapi:"nullable"`
	// IsKeptWorkEnough answers at once with the pull requests and tickets as
	// they were read last, up to an hour ago, and reads them again for the
	// next time. A screen that asks again by itself says so.
	IsKeptWorkEnough bool `json:"isKeptWorkEnough" graphapi:"nullable"`
}

// ListCodingQuestionsArguments narrow the listing.
type ListCodingQuestionsArguments struct {
	Project string `json:"project" graphapi:"nullable"`
	// QuestionStatus is waiting, answered or withdrawn; waiting when left
	// out.
	QuestionStatus string `json:"questionStatus" graphapi:"nullable"`
	// Limit is how many at most, every one when zero.
	Limit int `json:"limit" graphapi:"nullable"`
}

// ListCodingPromptsArguments are a page of a project's prompts, 50 when Limit
// is left out.
type ListCodingPromptsArguments struct {
	Project string `json:"project"`
	Limit   int    `json:"limit" graphapi:"nullable"`
	Offset  int    `json:"offset" graphapi:"nullable"`
}

// CodingPromptPage is a page of prompts, and how many there are in all.
type CodingPromptPage struct {
	Prompts    []*models.CodingPrompt `json:"prompts"`
	TotalCount int                    `json:"totalCount"`
}

// SaveCodingProjectArguments are the settings to change; what is left out
// stays as it is. Without a project one is made, which needs a name.
type SaveCodingProjectArguments struct {
	AllowedAccountKeys *[]string `json:"allowedAccountKeys" graphapi:"nullable"`
	Project            string    `json:"project" graphapi:"nullable"`
	ProjectName        *string   `json:"projectName" graphapi:"nullable"`
	ProjectKey         *string   `json:"projectKey" graphapi:"nullable"`
	// SessionMatches are repositories (host/owner/name, or host/owner for
	// all of an owner's), directories, and labels of workspaces.
	SessionMatches *[]string `json:"sessionMatches" graphapi:"nullable"`
	// The lead's computer and its pane or name; an empty LeadPane takes the
	// lead away.
	LeadComputer                  *string   `json:"leadComputer" graphapi:"nullable"`
	LeadPane                      *string   `json:"leadPane" graphapi:"nullable"`
	IsLeadKeptRunning             *bool     `json:"isLeadKeptRunning" graphapi:"nullable"`
	QuestionAsker                 *string   `json:"questionAsker" graphapi:"nullable"`
	QuestionsShownMost            *int      `json:"questionsShownMost" graphapi:"nullable"`
	CommonQuestions               *[]string `json:"commonQuestions" graphapi:"nullable"`
	LeadMessageMinutes            *int      `json:"leadMessageMinutes" graphapi:"nullable"`
	StatusUpdateMinutes           *int      `json:"statusUpdateMinutes" graphapi:"nullable"`
	CommandPromptPolicy           *string   `json:"commandPromptPolicy" graphapi:"nullable"`
	IsAskingBeforeDelete          *bool     `json:"isAskingBeforeDelete" graphapi:"nullable"`
	IsAskingBeforeSudoOrForcePush *bool     `json:"isAskingBeforeSudoOrForcePush" graphapi:"nullable"`
}

// OrderCodingProjectsArguments are the projects in order.
type OrderCodingProjectsArguments struct {
	Projects []string `json:"projects"`
}

// PublishCodingFactsArguments are a project's figures.
type PublishCodingFactsArguments struct {
	Project  string               `json:"project"`
	FactRows []models.FeedFactRow `json:"factRows"`
}

// ReportCodingProjectArguments are what a lead says of its project. Pane is the
// session that says it, by its pane or name.
type ReportCodingProjectArguments struct {
	CodingSessionID  string                      `json:"codingSessionId" graphapi:"nullable"`
	Project          string                      `json:"project" graphapi:"nullable"`
	Computer         string                      `json:"computer" graphapi:"nullable"`
	Pane             string                      `json:"pane" graphapi:"nullable"`
	ProgressFraction *float64                    `json:"progressFraction" graphapi:"nullable"`
	HeadlineText     *string                     `json:"headlineText" graphapi:"nullable"`
	ProjectSteps     *[]models.CodingProjectStep `json:"projectSteps" graphapi:"nullable"`
	NextText         *string                     `json:"nextText" graphapi:"nullable"`
	// PictureName is the file name of a picture to upload; an empty one takes
	// the picture away.
	PictureName *string `json:"pictureName" graphapi:"nullable"`
}

// CodingProjectReported is the project as it stands now, and where to send the
// picture's bytes, null without one.
type CodingProjectReported struct {
	Project       *models.CodingProject      `json:"project"`
	PictureUpload *contracts.AgentFileUpload `json:"pictureUpload" graphapi:"nullable"`
}

// AskCodingQuestionArguments are a question, and who asks it: a session, by
// its computer and its pane or name, or somebody else, by a name.
type AskCodingQuestionArguments struct {
	CodingSessionID string   `json:"codingSessionId" graphapi:"nullable"`
	Project         string   `json:"project" graphapi:"nullable"`
	Computer        string   `json:"computer" graphapi:"nullable"`
	Pane            string   `json:"pane" graphapi:"nullable"`
	AskerName       string   `json:"askerName" graphapi:"nullable"`
	QuestionText    string   `json:"questionText"`
	QuestionDetail  string   `json:"questionDetail" graphapi:"nullable"`
	SuggestedAnswer string   `json:"suggestedAnswer" graphapi:"nullable"`
	AnswerOptions   []string `json:"answerOptions" graphapi:"nullable"`
	IsUrgent        bool     `json:"isUrgent" graphapi:"nullable"`
}

// CodingQuestionArguments name a question, by its id or its label.
type CodingQuestionArguments struct {
	Question string `json:"question"`
}

// AnswerCodingQuestionArguments are the answer to one.
type AnswerCodingQuestionArguments struct {
	Question   string `json:"question"`
	AnswerText string `json:"answerText"`
}

// AssignCodingWorkArguments are the work and the session it is for.
type AssignCodingWorkArguments struct {
	Computer          string `json:"computer" graphapi:"nullable"`
	Pane              string `json:"pane"`
	TaskName          string `json:"taskName" graphapi:"nullable"`
	GoalText          string `json:"goalText" graphapi:"nullable"`
	InstructionText   string `json:"instructionText" graphapi:"nullable"`
	IsGoalCleared     bool   `json:"isGoalCleared" graphapi:"nullable"`
	ShouldReplaceGoal bool   `json:"shouldReplaceGoal" graphapi:"nullable"`
	// CodingWorkStart is fresh or continue, needed for a session that did other
	// work before.
	CodingWorkStart string `json:"codingWorkStart" graphapi:"nullable"`
	// The session whose work it takes over.
	FromComputer string `json:"fromComputer" graphapi:"nullable"`
	FromPane     string `json:"fromPane" graphapi:"nullable"`
}

// OpenCodingSessionArguments say for which project, and where when that is not
// the folder most of its sessions work in.
type OpenCodingSessionArguments struct {
	Project   string `json:"project"`
	Computer  string `json:"computer" graphapi:"nullable"`
	Directory string `json:"directory" graphapi:"nullable"`
	// CodingAgentKind is claude, the default, or codex.
	CodingAgentKind string `json:"codingAgentKind" graphapi:"nullable"`
	AgentName       string `json:"agentName" graphapi:"nullable"`
	// ShouldSkipPermissions starts it without asking before it acts.
	ShouldSkipPermissions bool `json:"shouldSkipPermissions" graphapi:"nullable"`
	// FromPane is the session that asks for it, if one does.
	FromPane string `json:"fromPane" graphapi:"nullable"`
}

// RetireCodingSessionArguments are the session, by its computer and pane or
// name.
type RetireCodingSessionArguments struct {
	Computer string `json:"computer" graphapi:"nullable"`
	Pane     string `json:"pane"`
	// FromPane is the session that asks for it, if one does.
	FromPane string `json:"fromPane" graphapi:"nullable"`
}

// CancelCodingAssignmentArguments name the work.
type CancelCodingAssignmentArguments struct {
	AssignmentID string `json:"assignmentId"`
}

// WatchCodingTeamArguments are the session to tell, by its computer and pane or
// name, and what of.
type WatchCodingTeamArguments struct {
	CodingSessionID string `json:"codingSessionId" graphapi:"nullable"`
	Computer        string `json:"computer" graphapi:"nullable"`
	Pane            string `json:"pane"`
	TargetComputer  string `json:"targetComputer" graphapi:"nullable"`
	TargetPane      string `json:"targetPane" graphapi:"nullable"`
	// ChangeURL is the page of a pull or merge request, GitHub Actions run or GitLab pipeline.
	ChangeURL string `json:"changeUrl" graphapi:"nullable"`
	// IsStopped takes the watch away; with nothing named, all of the session.
	IsStopped bool `json:"isStopped" graphapi:"nullable"`
}

// ReportCodingProgressArguments are the session, by its computer and pane or
// name, and how far it is.
type ReportCodingProgressArguments struct {
	CodingSessionID  string   `json:"codingSessionId" graphapi:"nullable"`
	Computer         string   `json:"computer" graphapi:"nullable"`
	Pane             string   `json:"pane"`
	ProgressFraction *float64 `json:"progressFraction" graphapi:"nullable"`
	ProgressText     string   `json:"progressText" graphapi:"nullable"`
}

// AskCodingLeadArguments are what to say to a project's lead.
type AskCodingLeadArguments struct {
	Project string `json:"project"`
	Text    string `json:"text"`
}

// codingCaller is who asks about their coding sessions, or why they may not.
type codingCaller struct {
	worker    *agent.Agent
	principal *api.Principal
	agentId   string
	refusal   error
}

// requireCodingPerson is the caller, who may use an agent and is a person with
// an account; or the refusal, which onTeam answers with.
func (self *ComputersResolver) requireCodingPerson(ctx context.Context) *codingCaller {
	principal, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return &codingCaller{refusal: err}
	}
	worker := self.AgentWorker()
	if worker == nil {
		return &codingCaller{refusal: agent.ErrUnavailable}
	}
	return &codingCaller{worker: worker, principal: principal, agentId: found.ID}
}

// onTeam runs one operation as the caller's agent.
func onTeam[Result any](caller *codingCaller, run func(worker *codingteam.Team, principal *api.Principal, agentId string) (Result, error)) (Result, error) {
	var none Result
	if caller.refusal != nil {
		return none, caller.refusal
	}
	result, err := run(caller.worker.Team(), caller.principal, caller.agentId)
	if err != nil {
		return none, graphaccess.TranslateError(err)
	}
	return result, nil
}

func (self *ComputersResolver) GetCodingTeam(ctx context.Context) (*codingteam.CodingTeam, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.CodingTeam, error) {
		return worker.CodingTeam(ctx, agentId)
	})
}

type GetCodingAccountArguments struct {
	AccountKey string `json:"accountKey"`
}

func (self *ComputersResolver) GetCodingAccount(ctx context.Context, arguments GetCodingAccountArguments) (*codingteam.TeamAccount, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.TeamAccount, error) {
		return worker.CodingAccount(ctx, agentId, arguments.AccountKey)
	})
}

type IsCodingLeadArguments struct {
	Computer string `json:"computer"`
	Pane     string `json:"pane"`
}

func (self *ComputersResolver) IsCodingLead(ctx context.Context, arguments IsCodingLeadArguments) (bool, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (bool, error) {
		return worker.IsCodingLead(ctx, agentId, arguments.Computer, arguments.Pane)
	})
}

func (self *ComputersResolver) GetCodingProject(ctx context.Context, arguments GetCodingProjectArguments) (*codingteam.CodingProjectPage, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.CodingProjectPage, error) {
		page, err := worker.CodingProjectPage(ctx, agentId, arguments.Project, arguments.Since, arguments.IsKeptWorkEnough)
		if err != nil {
			return nil, err
		}
		fields, isKnown := graphapi.SelectedFieldNames(ctx)
		if !isKnown || slices.Contains(fields, "leadMessages") {
			page.LeadMessages, err = worker.CodingInbox(ctx, agentId, codingteam.CodingSender{Project: page.TeamProject.Project.ID}, "", true)
		}
		return page, err
	})
}

func (self *ComputersResolver) ListCodingQuestions(ctx context.Context, arguments ListCodingQuestionsArguments) ([]*codingteam.TeamQuestion, error) {
	status := models.CodingQuestionStatus(arguments.QuestionStatus)
	switch status {
	case "":
		status = models.CodingQuestionWaiting
	case models.CodingQuestionWaiting, models.CodingQuestionAnswered, models.CodingQuestionWithdrawn:
	default:
		return nil, fmt.Errorf("%w: %q is not waiting, answered or withdrawn", api.ErrInvalidArguments, status)
	}
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) ([]*codingteam.TeamQuestion, error) {
		return worker.CodingQuestions(ctx, agentId, arguments.Project, status, max(arguments.Limit, 0))
	})
}

func (self *ComputersResolver) ListCodingPrompts(ctx context.Context, arguments ListCodingPromptsArguments) (*CodingPromptPage, error) {
	limit := arguments.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*CodingPromptPage, error) {
		prompts, count, err := worker.CodingPrompts(ctx, agentId, arguments.Project, limit, max(arguments.Offset, 0))
		return &CodingPromptPage{Prompts: prompts, TotalCount: count}, err
	})
}

func (self *ComputersResolver) SaveCodingProject(ctx context.Context, arguments SaveCodingProjectArguments) (*models.CodingProject, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, principal *api.Principal, agentId string) (*models.CodingProject, error) {
		isPersonsTap := principal.IsPersonsTap() && db.PrincipalFromContext(ctx).ActorKind != models.AuditActorAgent
		return worker.SaveCodingProject(ctx, agentId, arguments.Project, &codingteam.CodingProjectChange{
			AllowedAccountKeys: arguments.AllowedAccountKeys, ProjectName: arguments.ProjectName, ProjectKey: arguments.ProjectKey, SessionMatches: arguments.SessionMatches,
			LeadComputerName: arguments.LeadComputer, LeadPaneID: arguments.LeadPane, IsLeadKeptRunning: arguments.IsLeadKeptRunning,
			QuestionAsker: arguments.QuestionAsker, QuestionsShownMost: arguments.QuestionsShownMost, CommonQuestions: arguments.CommonQuestions,
			LeadMessageMinutes: arguments.LeadMessageMinutes, StatusUpdateMinutes: arguments.StatusUpdateMinutes, CommandPromptPolicy: arguments.CommandPromptPolicy,
			IsAskingBeforeDelete: arguments.IsAskingBeforeDelete, IsAskingBeforeSudoOrForcePush: arguments.IsAskingBeforeSudoOrForcePush,
		}, isPersonsTap)
	})
}

func (self *ComputersResolver) DeleteCodingProject(ctx context.Context, arguments CodingProjectArguments) (bool, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (bool, error) {
		return true, worker.DeleteCodingProject(ctx, agentId, arguments.Project)
	})
}

func (self *ComputersResolver) OrderCodingProjects(ctx context.Context, arguments OrderCodingProjectsArguments) ([]*models.CodingProject, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) ([]*models.CodingProject, error) {
		return worker.OrderCodingProjects(ctx, agentId, arguments.Projects)
	})
}

func (self *ComputersResolver) MarkCodingProjectLooked(ctx context.Context, arguments CodingProjectArguments) (bool, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, principal *api.Principal, agentId string) (bool, error) {
		// An operator signed in as the person is not the person looking.
		if principal.IsImpersonation() {
			return false, nil
		}
		return true, worker.MarkCodingProjectLooked(ctx, agentId, arguments.Project)
	})
}

func (self *ComputersResolver) PublishCodingFacts(ctx context.Context, arguments PublishCodingFactsArguments) (*models.CodingProject, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*models.CodingProject, error) {
		return worker.PublishCodingFacts(ctx, agentId, arguments.Project, arguments.FactRows)
	})
}

func (self *ComputersResolver) ReportCodingProject(ctx context.Context, arguments ReportCodingProjectArguments) (*CodingProjectReported, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*CodingProjectReported, error) {
		report := &codingteam.CodingProjectReport{CodingSessionID: arguments.CodingSessionID, ProjectSaid: arguments.Project, ComputerName: arguments.Computer, PaneID: arguments.Pane, ProgressFraction: arguments.ProgressFraction,
			HeadlineText: arguments.HeadlineText, ProjectSteps: arguments.ProjectSteps, NextText: arguments.NextText}
		reported := &CodingProjectReported{}
		if arguments.PictureName != nil {
			attachmentId := ""
			if *arguments.PictureName != "" {
				upload, err := self.MakeAgentUpload(ctx, found, &models.AgentAttachment{MessageID: models.AttachmentMessageUploadCodingProject, Name: *arguments.PictureName})
				if err != nil {
					return nil, err
				}
				reported.PictureUpload, attachmentId = upload, upload.AttachmentID
			}
			report.PictureAttachmentID = &attachmentId
		}
		project, err := worker.ReportCodingProject(ctx, agentId, report)
		if err != nil {
			return nil, err
		}
		reported.Project = project
		return reported, nil
	})
}

func (self *ComputersResolver) AskCodingQuestion(ctx context.Context, arguments AskCodingQuestionArguments) (*codingteam.CodingQuestionResult, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.CodingQuestionResult, error) {
		return worker.AskCodingQuestion(ctx, agentId, &codingteam.CodingQuestionAsk{
			CodingSessionID: arguments.CodingSessionID,
			ProjectSaid:     arguments.Project, ComputerName: arguments.Computer, PaneID: arguments.Pane, AskerName: arguments.AskerName,
			QuestionText: arguments.QuestionText, QuestionDetail: arguments.QuestionDetail, SuggestedAnswer: arguments.SuggestedAnswer,
			AnswerOptions: arguments.AnswerOptions, IsUrgent: arguments.IsUrgent,
		})
	})
}

// answeredFrom is where an answer came from, for whoever comes second.
func answeredFrom(ctx context.Context, principal *api.Principal) string {
	switch {
	case db.PrincipalFromContext(ctx).ActorKind == models.AuditActorAgent:
		return "the assistant"
	case principal.IsImpersonation():
		return "an administrator"
	case principal.IsPersonsTap():
		return "the dashboard or a phone"
	}
	return "a program with the person's token"
}

func (self *ComputersResolver) AnswerCodingQuestion(ctx context.Context, arguments AnswerCodingQuestionArguments) (*codingteam.CodingQuestionResult, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, principal *api.Principal, agentId string) (*codingteam.CodingQuestionResult, error) {
		return worker.AnswerCodingQuestion(ctx, agentId, arguments.Question, arguments.AnswerText, answeredFrom(ctx, principal))
	})
}

func (self *ComputersResolver) PostponeCodingQuestion(ctx context.Context, arguments CodingQuestionArguments) (*codingteam.CodingQuestionResult, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.CodingQuestionResult, error) {
		return worker.PostponeCodingQuestion(ctx, agentId, arguments.Question)
	})
}

func (self *ComputersResolver) WithdrawCodingQuestion(ctx context.Context, arguments CodingQuestionArguments) (*codingteam.CodingQuestionResult, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.CodingQuestionResult, error) {
		return worker.WithdrawCodingQuestion(ctx, agentId, arguments.Question)
	})
}

func (self *ComputersResolver) AssignCodingWork(ctx context.Context, arguments AssignCodingWorkArguments) (*models.CodingAssignment, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*models.CodingAssignment, error) {
		return worker.AssignCodingWork(ctx, agentId, &codingteam.CodingAssign{
			ComputerName: arguments.Computer, PaneID: arguments.Pane, TaskName: arguments.TaskName, GoalText: arguments.GoalText,
			InstructionText: arguments.InstructionText, IsGoalCleared: arguments.IsGoalCleared, ShouldReplaceGoal: arguments.ShouldReplaceGoal,
			CodingWorkStart:  models.CodingWorkStart(arguments.CodingWorkStart),
			FromComputerName: arguments.FromComputer, FromPaneID: arguments.FromPane,
		})
	})
}

func (self *ComputersResolver) OpenCodingSession(ctx context.Context, arguments OpenCodingSessionArguments) (*AgentHerdrSessionView, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*AgentHerdrSessionView, error) {
		opened, err := worker.OpenCodingSession(ctx, agentId, &codingteam.CodingOpen{ProjectID: arguments.Project, ComputerName: arguments.Computer, Directory: arguments.Directory,
			CodingAgentKind: arguments.CodingAgentKind, AgentName: arguments.AgentName, ShouldSkipPermissions: arguments.ShouldSkipPermissions, SenderPaneID: arguments.FromPane})
		if err != nil {
			return nil, err
		}
		return herdrSessionView(opened.ComputerName, opened.HerdrSession), nil
	})
}

func (self *ComputersResolver) RetireCodingSession(ctx context.Context, arguments RetireCodingSessionArguments) (*models.CodingAssignment, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*models.CodingAssignment, error) {
		return worker.RetireCodingSession(ctx, agentId, arguments.Computer, arguments.Pane, arguments.FromPane)
	})
}

func (self *ComputersResolver) CancelCodingAssignment(ctx context.Context, arguments CancelCodingAssignmentArguments) (*models.CodingAssignment, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*models.CodingAssignment, error) {
		return worker.CancelCodingAssignment(ctx, agentId, arguments.AssignmentID)
	})
}

func (self *ComputersResolver) WatchCodingTeam(ctx context.Context, arguments WatchCodingTeamArguments) ([]*models.CodingWatch, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) ([]*models.CodingWatch, error) {
		return worker.WatchCodingTeam(ctx, agentId, &codingteam.CodingWatchAsk{
			CodingSessionID: arguments.CodingSessionID,
			ComputerName:    arguments.Computer, PaneID: arguments.Pane, TargetComputerName: arguments.TargetComputer, TargetPaneID: arguments.TargetPane,
			ChangeURL: arguments.ChangeURL, IsStopped: arguments.IsStopped,
		})
	})
}

func (self *ComputersResolver) ReportCodingProgress(ctx context.Context, arguments ReportCodingProgressArguments) (*codingteam.TeamSession, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.TeamSession, error) {
		return worker.ReportCodingProgress(ctx, agentId, arguments.Computer, arguments.Pane, arguments.CodingSessionID, arguments.ProgressFraction, arguments.ProgressText)
	})
}

func (self *ComputersResolver) AskCodingLead(ctx context.Context, arguments AskCodingLeadArguments) (*codingteam.TeamSession, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*codingteam.TeamSession, error) {
		return worker.AskCodingLead(ctx, agentId, arguments.Project, arguments.Text)
	})
}

type TellCodingLeadArguments struct {
	Project         string `json:"project" graphapi:"nullable"`
	Computer        string `json:"computer" graphapi:"nullable"`
	Pane            string `json:"pane" graphapi:"nullable"`
	CodingSessionID string `json:"codingSessionId" graphapi:"nullable"`
	SenderName      string `json:"senderName" graphapi:"nullable"`
	MessageText     string `json:"messageText"`
	IsUrgent        bool   `json:"isUrgent" graphapi:"nullable"`
}

func (self *ComputersResolver) TellCodingLead(ctx context.Context, arguments TellCodingLeadArguments) (*models.CodingLeadMessage, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (*models.CodingLeadMessage, error) {
		return worker.TellCodingLead(ctx, agentId, codingteam.CodingSender{Project: arguments.Project, Computer: arguments.Computer, Pane: arguments.Pane, CodingSessionID: arguments.CodingSessionID}, arguments.SenderName, arguments.MessageText, arguments.IsUrgent)
	})
}

type CodingInboxArguments struct {
	Project         string `json:"project" graphapi:"nullable"`
	Computer        string `json:"computer" graphapi:"nullable"`
	Pane            string `json:"pane" graphapi:"nullable"`
	CodingSessionID string `json:"codingSessionId" graphapi:"nullable"`
	MessageID       string `json:"messageId" graphapi:"nullable"`
	IncludeTold     bool   `json:"includeTold" graphapi:"nullable"`
}

func (self *ComputersResolver) CodingInbox(ctx context.Context, arguments CodingInboxArguments) ([]*models.CodingLeadMessage, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) ([]*models.CodingLeadMessage, error) {
		return worker.CodingInbox(ctx, agentId, codingteam.CodingSender{Project: arguments.Project, Computer: arguments.Computer, Pane: arguments.Pane, CodingSessionID: arguments.CodingSessionID}, arguments.MessageID, arguments.IncludeTold)
	})
}

type MarkCodingReadyArguments struct {
	ChangeURL       string `json:"changeUrl"`
	ProofText       string `json:"proofText"`
	Computer        string `json:"computer"`
	Pane            string `json:"pane"`
	CodingSessionID string `json:"codingSessionId" graphapi:"nullable"`
}

func (self *ComputersResolver) MarkCodingReady(ctx context.Context, arguments MarkCodingReadyArguments) (string, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (string, error) {
		return worker.MarkCodingReady(ctx, agentId, codingteam.CodingSender{Computer: arguments.Computer, Pane: arguments.Pane, CodingSessionID: arguments.CodingSessionID}, arguments.ChangeURL, arguments.ProofText)
	})
}

type FreshStartCodingLeadArguments struct {
	Project         string `json:"project"`
	NoteText        string `json:"noteText"`
	Computer        string `json:"computer" graphapi:"nullable"`
	Pane            string `json:"pane" graphapi:"nullable"`
	CodingSessionID string `json:"codingSessionId" graphapi:"nullable"`
}

func (self *ComputersResolver) FreshStartCodingLead(ctx context.Context, arguments FreshStartCodingLeadArguments) (string, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, principal *api.Principal, agentId string) (string, error) {
		isPersonsTap := principal.IsPersonsTap() && db.PrincipalFromContext(ctx).ActorKind != models.AuditActorAgent
		return worker.FreshStartCodingLead(ctx, agentId, codingteam.CodingSender{Project: arguments.Project, Computer: arguments.Computer, Pane: arguments.Pane, CodingSessionID: arguments.CodingSessionID}, arguments.NoteText, isPersonsTap)
	})
}

type ApplyCodingSuggestionArguments struct {
	Project      string `json:"project"`
	SuggestionID string `json:"suggestionId"`
	IsDismissed  bool   `json:"isDismissed"`
}

func (self *ComputersResolver) ApplyCodingSuggestion(ctx context.Context, arguments ApplyCodingSuggestionArguments) (bool, error) {
	return onTeam(self.requireCodingPerson(ctx), func(worker *codingteam.Team, _ *api.Principal, agentId string) (bool, error) {
		return worker.ApplyCodingSuggestion(ctx, agentId, arguments.Project, arguments.SuggestionID, arguments.IsDismissed)
	})
}
