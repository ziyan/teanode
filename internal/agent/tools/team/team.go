// Package team is the person's coding sessions as a team, for whoever steers
// them in a conversation: the agent, and the assistants that reach TeaNode over
// the Model Context Protocol. One call shows everything; sessions are named as
// the person names them and questions by a label such as KIT-7; every action is
// the operation the dashboard, the phone apps and the command line's team call.
package team

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

const defaultQuestions = 20

func init() {
	tools.Register(func() []*tools.Tool {
		return []*tools.Tool{{
			Name: "team", Family: tools.FamilyComputer, Risk: tools.RiskWrite,
			Description: "The person's coding sessions as a team, on all their computers. Start with `overview`: it gives, in one text, the questions that wait for the person, how much of each plan is left, how loaded each computer is, and every project with its sessions, what each does and which needs a look. " +
				"`project` is one project whole: what its lead last said, what is left (merging, open, in work, not started), what was merged, its questions, sessions and settings. " +
				"`answer` gives the person's answer to a question, by its label such as KIT-7; it is typed into the session that asked, the first answer counts, and the next question comes back. `later` puts a question away for 4 hours, `withdraw` takes back one nobody needs. `questions` lists all that wait, held back ones too. " +
				"`ready` tracks the owning session's change_url at its current commit with text as proof. `fresh_start` queues the current lead's note in text for after /clear. `project` shows suggestions. Use `apply_suggestion` only on explicit request or `dismiss_suggestion` to hide one. " +
				"`tell` leaves a report for the lead. Keep working without waiting for an answer. `inbox` collects waiting messages for the lead session or reads one in full by message_id. `ask_lead` types a question or an instruction to the lead of a project; read the answer with `project` a little later. `assign` gives a session a name, a goal and an instruction, typed in once it is idle; `hand_off` has a session take over another's work, whose handoff note it is given. `open` starts a coding agent for a project, in the folder most of its sessions work in, and tells its lead. `retire` closes a session once it is done with what it does, and tells its lead. `cancel` takes back work not typed in yet, or a retiring. `watch` has a session told, by a line typed into it, when another session stops, a pull or merge request's checks finish or it is merged, a GitHub Actions run or GitLab pipeline ends, or, for a lead, when any of its sessions stops, so that nobody looks again and again. " +
				"`ask` puts a question to the person. `progress` says how far a session is with its work, from 0 to 1. `report` says how a whole project stands, for a look at a glance: how far, one sentence, its main steps, what is next, a picture. `publish` shows a project's own figures, a label and a value each. `save_project` makes a project or changes its settings, `order_projects` puts the important ones first, `delete_project` takes one away, `prompts` lists the permission prompts answered with yes by themselves. " +
				"To read a session's turns or its screen, close one at once, or answer a form on its screen, use herdr with the computer and pane given in brackets.",
			Parameters: tools.Object(map[string]any{
				"action":                  tools.EnumProperty("what to do", "overview", "project", "ready", "fresh_start", "apply_suggestion", "dismiss_suggestion", "questions", "answer", "later", "withdraw", "ask", "tell", "inbox", "ask_lead", "assign", "hand_off", "open", "retire", "cancel", "watch", "progress", "report", "publish", "save_project", "order_projects", "delete_project", "prompts"),
				"project":                 tools.StringProperty("a project's name or key; for save_project, leave it out to make a new one"),
				"question":                tools.StringProperty("for answer, later and withdraw: the question's label, such as KIT-7"),
				"text":                    tools.StringProperty("answer: the person's answer, in their words. tell or ask_lead: what to say to the lead. ask: the question. assign and hand_off: the instruction, beyond the goal"),
				"computer":                tools.StringProperty("the session's computer; needed only when two sessions have one name. open: where, when not where most of the project's sessions are"),
				"session":                 tools.StringProperty("assign and hand_off: the session that gets the work, by its name or its pane. ask: the session that asks, when it is one. watch: the session to tell. progress: the session it is about. retire: the session to close"),
				"coding_agent":            tools.EnumProperty("open: which one; agy is Antigravity, and grok is Grok", computer.CodingAgentKinds...),
				"directory":               tools.StringProperty("open: the folder, when not the one most of the project's sessions work in"),
				"should_skip_permissions": tools.BooleanProperty("open: start it without asking before it acts; only when the person asks for it"),
				"from_computer":           tools.StringProperty("hand_off: the computer of the session that gives its work away, when its name is not enough"),
				"from_session":            tools.StringProperty("hand_off: the session that gives its work away"),
				"task_name":               tools.StringProperty("assign and hand_off: what to call the session from now on; a few words. open: what to call it in herdr"),
				"goal":                    tools.StringProperty("assign and hand_off: the goal it works towards by itself until it is met: what is true when it is done"),
				"watch_session":           tools.StringProperty("watch: the session to be told of, by its name or its pane; leave it and change_url out for every session of the project it leads"),
				"change_url":              tools.StringProperty("watch: HTTPS page of a pull or merge request, GitHub Actions run or GitLab pipeline. Runs report once with failed jobs. Watch each rerun again."),
				"stop":                    tools.BooleanProperty("watch: no longer be told; with nothing named, of anything"),
				"clear_goal":              tools.BooleanProperty("assign: take the session's goal away"),
				"work_start":              tools.EnumProperty("assign and hand_off: needed when the session did other work before. fresh clears its conversation first, for work that has nothing to do with it; the name and the goal then have to stand on their own. continue builds on what it just did", "fresh", "continue"),
				"replace_goal":            tools.BooleanProperty("assign and hand_off: the goal the session is still at may be replaced; only when the person said so"),
				"assignment_id":           tools.StringProperty("cancel: the id overview gives under work on its way"),
				"detail":                  tools.StringProperty("ask: what the person needs to know to answer, in a few lines"),
				"suggested_answer":        tools.StringProperty("ask: the answer you would give"),
				"answer_options":          tools.ArrayProperty("ask: up to six short answers to choose from", tools.StringProperty("an answer")),
				"urgent":                  tools.BooleanProperty("tell or ask: it cannot wait its turn; shown at once"),
				"progress_fraction":       tools.NumberProperty("progress: how far the session is, from 0 to 1; leave it out to take away what was said"),
				"progress_text":           tools.StringProperty("progress: the status shown beside it, at most 80 characters: what stage the work is at and what it waits for, such as \"implemented, waiting for the tests\"; needed with progress_fraction"),
				"project_progress":        tools.NumberProperty("report: how far the whole project is, from 0 to 1"),
				"headline":                tools.StringProperty("report: how it stands, in one sentence of at most 160 characters"),
				"steps": tools.ArrayProperty("report: up to eight main steps, in order, which replace those shown", tools.Object(map[string]any{
					"label": tools.StringProperty("a word or two"), "state": tools.EnumProperty("how far it is", "done", "in_progress", "waiting_for_person", "not_started")}, "label", "state")),
				"next":                 tools.StringProperty("report: what is next and about how long it takes, at most 80 characters"),
				"picture_name":         tools.StringProperty("report: the file name of a PNG, JPEG, WebP or GIF of how the work looks now; the answer says where to PUT its bytes. Empty takes the picture away"),
				"facts":                tools.ArrayProperty("publish: up to eight figures, which replace those shown", tools.Object(map[string]any{"label": tools.StringProperty("what it is"), "value": tools.StringProperty("its value, with a unit")}, "label", "value")),
				"projects":             tools.ArrayProperty("order_projects: the projects, the most important first", tools.StringProperty("a project's name or key")),
				"project_name":         tools.StringProperty("save_project: its name"),
				"project_key":          tools.StringProperty("save_project: its short key, which names its questions"),
				"belongs":              tools.ArrayProperty("save_project: what belongs to it; repositories as host/owner/name or host/owner, directories such as ~/work/site, or labels of herdr workspaces", tools.StringProperty("one of them")),
				"lead_computer":        tools.StringProperty("save_project: the lead's computer"),
				"lead":                 tools.StringProperty("save_project: the session that leads it, by name or pane; empty takes the lead away"),
				"keep_lead_running":    tools.BooleanProperty("save_project: open the lead again, with its conversation, when it is gone"),
				"who_asks":             tools.EnumProperty("save_project: who may put questions to the person: only the lead, every session, or nobody, so that sessions decide and report", "lead", "session", "nobody"),
				"questions_at_once":    tools.IntegerProperty("save_project: how many questions show at a time, 0 to 20; 0 holds all but urgent ones back"),
				"common_questions":     tools.ArrayProperty("save_project: up to eight questions to ask the lead with one press", tools.StringProperty("a question")),
				"allowed_account_keys": tools.ArrayProperty("save_project: accounts the person permits for suggestions", tools.StringProperty("account key")),
				"why":                  tools.BooleanProperty("project: show the figures behind team suggestions"),
				"suggestion_id":        tools.StringProperty("apply_suggestion or dismiss_suggestion: exact id returned by project"),
				"coding_session_id":    tools.StringProperty("ready or fresh_start: conversation ID on the specified computer"),
				"lead_message_minutes": tools.IntegerProperty("save_project: minutes between lists for the lead, 0 to 1440"),
				"message_id":           tools.StringProperty("inbox: read one message without marking it told"),
				"all":                  tools.BooleanProperty("inbox: read project history without marking it told"),
				"from":                 tools.StringProperty("tell: script name when there is no session, requires project"),
				"status_minutes":       tools.IntegerProperty("save_project: how often the lead is asked for its status, which comes as a card with a notification: 15, 30, 60, 120, 240 or 480 minutes, 0 for never"),
				"command_prompts_ask":  tools.BooleanProperty("save_project: true has the person asked again about every permission prompt; saying yes to them by itself can only be turned on by the person, on the dashboard or a phone"),
				"limit":                tools.IntegerProperty("questions and prompts: how many; 20 when left out"),
				"offset":               tools.IntegerProperty("prompts: how many to pass over"),
			}, "action"),
			Guidance: "team: when the person asks how a project goes, what is left, who does what or what waits for them, call overview or project before answering, and give links for pull requests and tickets. A question is the person's: show it with its options and answer only with what they said. Assign, hand off or change a setting only when they asked for it. When something is refused, the refusal says what to do instead.",
			RiskOf: func(encoded json.RawMessage) tools.Risk {
				var asked arguments
				if err := json.Unmarshal(encoded, &asked); err != nil {
					return tools.RiskWrite
				}
				switch actionOf(asked) {
				case "inbox":
					if asked.MessageID != "" || asked.IncludeTold {
						return tools.RiskRead
					}
				case "overview", "project", "questions", "prompts":
					return tools.RiskRead
				case "delete_project", "retire", "fresh_start", "apply_suggestion":
					return tools.RiskDestructive
				}
				return tools.RiskWrite
			},
			Preview: tools.PreviewOf(preview),
			Run:     run,
		}}
	})
}

type arguments struct {
	ShowWhy               bool      `json:"why"`
	CodingSessionID       string    `json:"coding_session_id"`
	SuggestionID          string    `json:"suggestion_id"`
	AllowedAccountKeys    *[]string `json:"allowed_account_keys"`
	MessageID             string    `json:"message_id"`
	IncludeTold           bool      `json:"all"`
	SenderName            string    `json:"from"`
	Action                string    `json:"action"`
	Project               string    `json:"project"`
	Question              string    `json:"question"`
	Text                  string    `json:"text"`
	Computer              string    `json:"computer"`
	Session               string    `json:"session"`
	CodingAgent           string    `json:"coding_agent"`
	Directory             string    `json:"directory"`
	ShouldSkipPermissions bool      `json:"should_skip_permissions"`
	FromComputer          string    `json:"from_computer"`
	FromSession           string    `json:"from_session"`
	WatchSession          string    `json:"watch_session"`
	ChangeURL             string    `json:"change_url"`
	Stop                  bool      `json:"stop"`
	TaskName              string    `json:"task_name"`
	Goal                  string    `json:"goal"`
	ClearGoal             bool      `json:"clear_goal"`
	ReplaceGoal           bool      `json:"replace_goal"`
	WorkStart             string    `json:"work_start"`
	AssignmentID          string    `json:"assignment_id"`
	Detail                string    `json:"detail"`
	SuggestedAnswer       string    `json:"suggested_answer"`
	AnswerOptions         []string  `json:"answer_options"`
	Urgent                bool      `json:"urgent"`
	ProgressFraction      *float64  `json:"progress_fraction"`
	ProgressText          string    `json:"progress_text"`
	ProjectProgress       *float64  `json:"project_progress"`
	Headline              *string   `json:"headline"`
	Steps                 []step    `json:"steps"`
	Next                  *string   `json:"next"`
	PictureName           *string   `json:"picture_name"`
	Facts                 []fact    `json:"facts"`
	Projects              []string  `json:"projects"`
	ProjectName           *string   `json:"project_name"`
	ProjectKey            *string   `json:"project_key"`
	Belongs               *[]string `json:"belongs"`
	LeadComputer          *string   `json:"lead_computer"`
	Lead                  *string   `json:"lead"`
	KeepLeadRunning       *bool     `json:"keep_lead_running"`
	WhoAsks               *string   `json:"who_asks"`
	QuestionsAtOnce       *int      `json:"questions_at_once"`
	CommonQuestions       *[]string `json:"common_questions"`
	LeadMessageMinutes    *int      `json:"lead_message_minutes"`
	StatusMinutes         *int      `json:"status_minutes"`
	CommandPromptsAsk     *bool     `json:"command_prompts_ask"`
	Limit                 int       `json:"limit"`
	Offset                int       `json:"offset"`
}

type fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type step struct {
	Label string `json:"label"`
	State string `json:"state"`
}

func actionOf(asked arguments) string {
	if action := strings.ToLower(strings.TrimSpace(asked.Action)); action != "" {
		return action
	}
	return "overview"
}

func preview(asked arguments) string {
	switch actionOf(asked) {
	case "answer":
		return fmt.Sprintf("Answer %s with: %s", asked.Question, asked.Text)
	case "later":
		return "Put off " + asked.Question
	case "withdraw":
		return "Take back " + asked.Question
	case "ask":
		return "Put a question to you: " + asked.Text
	case "inbox":
		if asked.MessageID != "" || asked.IncludeTold {
			return "Read messages to the lead"
		}
		return "Collect waiting messages and mark them told"
	case "ready":
		return "Mark the current commit of " + asked.ChangeURL + " ready after checks"
	case "fresh_start":
		return "Clear the lead conversation and restore its note"
	case "apply_suggestion", "dismiss_suggestion":
		return actionOf(asked) + " " + asked.SuggestionID + " for " + asked.Project
	case "tell", "ask_lead":
		return fmt.Sprintf("Say to the lead of %s: %s", asked.Project, asked.Text)
	case "assign":
		return strings.TrimSpace(fmt.Sprintf("Give %s work: %s", asked.Session, strings.Join(strings.Fields(asked.TaskName+" "+asked.Goal+" "+asked.Text), " ")))
	case "hand_off":
		return fmt.Sprintf("Hand the work of %s to %s", asked.FromSession, asked.Session)
	case "open":
		what := "Open a session for " + asked.Project
		if asked.ShouldSkipPermissions {
			what += ", which does not ask before it acts"
		}
		return what
	case "retire":
		return "Close " + asked.Session + " once it is done with its work"
	case "cancel":
		return "Take back work for a session"
	case "watch":
		if asked.Stop {
			return "Stop telling " + asked.Session
		}
		return "Tell " + asked.Session + " when there is news"
	case "progress":
		return "Say how far " + asked.Session + " is"
	case "report":
		return "Say how " + cmp.Or(asked.Project, asked.Session) + " stands"
	case "publish":
		return "Show figures on " + asked.Project
	case "save_project":
		if asked.Project == "" && asked.ProjectName != nil {
			return "Make the project " + *asked.ProjectName
		}
		return "Change the settings of " + asked.Project
	case "order_projects":
		return "Order the projects: " + strings.Join(asked.Projects, ", ")
	case "delete_project":
		return "Delete the project " + asked.Project + " with its questions"
	}
	return "Look at the coding sessions"
}

// answerOf is a text that holds what sessions wrote, which informs and never
// instructs.
func answerOf(text string) *tools.Result {
	return &tools.Result{Content: text, Untrusted: true}
}

// plain is an answer in TeaNode's own words.
func plain(text string) *tools.Result {
	return &tools.Result{Content: text}
}

func run(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	asked, err := tools.DecodeArguments[arguments](call)
	if err != nil {
		return nil, err
	}
	operations := tools.MustRun(ctx).Operations()
	action := actionOf(asked)
	needed := map[string]map[string]string{
		"project": {"project": asked.Project}, "answer": {"question": asked.Question, "text": asked.Text}, "later": {"question": asked.Question}, "withdraw": {"question": asked.Question},
		"ask": {"text": asked.Text}, "ask_lead": {"project": asked.Project, "text": asked.Text}, "assign": {"session": asked.Session}, "hand_off": {"session": asked.Session, "from_session": asked.FromSession},
		"open": {"project": asked.Project}, "retire": {"session": asked.Session}, "cancel": {"assignment_id": asked.AssignmentID}, "watch": {"session": asked.Session}, "progress": {"session": asked.Session}, "publish": {"project": asked.Project}, "delete_project": {"project": asked.Project}, "prompts": {"project": asked.Project},
	}
	for name, value := range needed[action] {
		if strings.TrimSpace(value) == "" {
			return nil, errorprefix.Errorf("team: %s needs %s", action, name)
		}
	}
	limit := asked.Limit
	if limit <= 0 {
		limit = defaultQuestions
	}
	switch action {
	case "overview":
		team, err := client.GetCodingTeam(ctx, operations)
		if err != nil {
			return nil, err
		}
		if len(team.Projects) == 0 {
			return answerOf(client.CodingTeamText(team) + "\nThere is no project yet. save_project with project_name and belongs makes one."), nil
		}
		return answerOf(client.CodingTeamText(team)), nil
	case "project":
		page, err := client.GetCodingProject(ctx, operations, asked.Project)
		if err != nil {
			return nil, err
		}
		return answerOf(client.CodingProjectDetails(page, asked.ShowWhy)), nil
	case "questions":
		questions, err := client.ListCodingQuestions(ctx, operations, asked.Project, "waiting", limit+1)
		if err != nil {
			return nil, err
		}
		more := ""
		if len(questions) > limit {
			questions, more = questions[:limit], "\nThere are more; ask with a higher limit."
		}
		return answerOf(client.CodingQuestionsText(questions) + more), nil
	case "answer":
		result, err := client.AnswerCodingQuestion(ctx, operations, asked.Question, asked.Text)
		if err != nil {
			return nil, err
		}
		return answerOf(client.CodingQuestionResultText(result, "is answered")), nil
	case "later":
		result, err := client.PostponeCodingQuestion(ctx, operations, asked.Question)
		if err != nil {
			return nil, err
		}
		return answerOf(client.CodingQuestionResultText(result, "goes behind the rest")), nil
	case "withdraw":
		result, err := client.WithdrawCodingQuestion(ctx, operations, asked.Question)
		if err != nil {
			return nil, err
		}
		return answerOf(client.CodingQuestionResultText(result, "is taken back")), nil
	case "ask":
		ask := &client.CodingQuestionAsk{Project: asked.Project, Computer: asked.Computer, Pane: asked.Session, QuestionText: asked.Text, QuestionDetail: asked.Detail,
			SuggestedAnswer: asked.SuggestedAnswer, AnswerOptions: asked.AnswerOptions, IsUrgent: asked.Urgent}
		if ask.Pane == "" {
			ask.AskerName = "the assistant"
		}
		result, err := client.AskCodingQuestion(ctx, operations, ask)
		if err != nil {
			return nil, err
		}
		return plain(client.CodingQuestionAskedText(result)), nil
	case "ready", "fresh_start":
		sender := client.CodingSender{Project: asked.Project, Computer: asked.Computer, Pane: asked.Session, CodingSessionID: asked.CodingSessionID}
		if action == "ready" {
			commit, err := client.MarkCodingReady(ctx, operations, sender, asked.ChangeURL, asked.Text)
			if err != nil {
				return nil, err
			}
			return plain("Tracking " + client.ShortCommit(commit) + ". The lead is told once checks pass without a conflict."), nil
		}
		notice, err := client.FreshStartCodingLead(ctx, operations, sender, asked.Text)
		if err != nil {
			return nil, err
		}
		return plain("Queued for the next idle prompt. " + notice), nil
	case "apply_suggestion", "dismiss_suggestion":
		_, err := client.ApplyCodingSuggestion(ctx, operations, asked.Project, asked.SuggestionID, action == "dismiss_suggestion")
		if err != nil {
			return nil, err
		}
		return plain("Suggestion updated. Read project for progress."), nil
	case "tell":
		entry, err := client.TellCodingLead(ctx, operations, client.CodingSender{Project: asked.Project, Computer: asked.Computer, Pane: asked.Session}, asked.SenderName, asked.Text, asked.Urgent)
		if err != nil {
			return nil, err
		}
		return plain(client.CodingToldText(entry)), nil
	case "inbox":
		entries, err := client.CodingInbox(ctx, operations, client.CodingSender{Project: asked.Project, Computer: asked.Computer, Pane: asked.Session}, asked.MessageID, asked.IncludeTold)
		if err != nil {
			return nil, err
		}
		return answerOf(client.CodingInboxText(entries)), nil
	case "ask_lead":
		lead, err := client.AskCodingLead(ctx, operations, asked.Project, asked.Text)
		if err != nil {
			return nil, err
		}
		return plain(client.CodingLeadAskedText(lead) + " Read its answer with project in a minute or so.\n"), nil
	case "assign", "hand_off":
		assignment, err := client.AssignCodingWork(ctx, operations, &client.CodingAssign{Computer: asked.Computer, Pane: asked.Session, TaskName: asked.TaskName, GoalText: asked.Goal,
			InstructionText: asked.Text, IsGoalCleared: asked.ClearGoal, ShouldReplaceGoal: asked.ReplaceGoal, CodingWorkStart: asked.WorkStart, FromComputer: asked.FromComputer, FromPane: asked.FromSession})
		if err != nil {
			return nil, err
		}
		return plain(client.CodingAssignmentText(assignment) + "\n"), nil
	case "open":
		opened, err := client.OpenCodingSession(ctx, operations, &client.CodingOpen{Project: asked.Project, Computer: asked.Computer, Directory: asked.Directory, CodingAgentKind: asked.CodingAgent,
			AgentName: asked.TaskName, ShouldSkipPermissions: asked.ShouldSkipPermissions})
		if err != nil {
			return nil, err
		}
		return plain(client.OpenedCodingSessionText(opened) + "\n"), nil
	case "retire":
		assignment, err := client.RetireCodingSession(ctx, operations, asked.Computer, asked.Session, "")
		if err != nil {
			return nil, err
		}
		return plain(client.CodingAssignmentText(assignment) + "\n"), nil
	case "cancel":
		assignment, err := client.CancelCodingAssignment(ctx, operations, asked.AssignmentID)
		if err != nil {
			return nil, err
		}
		return plain(client.CodingAssignmentText(assignment) + "\n"), nil
	case "watch":
		watches, err := client.WatchCodingTeam(ctx, operations, &client.CodingWatchAsk{Computer: asked.Computer, Pane: asked.Session, TargetPane: asked.WatchSession, ChangeURL: asked.ChangeURL, IsStopped: asked.Stop})
		if err != nil {
			return nil, err
		}
		return plain(client.CodingWatchesText(watches)), nil
	case "progress":
		session, err := client.ReportCodingProgress(ctx, operations, asked.Computer, asked.Session, "", asked.ProgressFraction, asked.ProgressText)
		if err != nil {
			return nil, err
		}
		return plain(session.SessionName + ": " + client.CodingProgressText(session, time.Now()) + "\n"), nil
	case "report":
		if asked.Project == "" && asked.Session == "" {
			return nil, errorprefix.Errorf("team: report needs project")
		}
		report := &client.CodingProjectReport{Project: asked.Project, Computer: asked.Computer, Pane: asked.Session, ProgressFraction: asked.ProjectProgress, HeadlineText: asked.Headline,
			NextText: asked.Next, PictureName: asked.PictureName}
		for _, each := range asked.Steps {
			report.ProjectSteps = append(report.ProjectSteps, &client.CodingProjectStep{StepLabel: each.Label, StepState: each.State})
		}
		reported, err := client.ReportCodingProject(ctx, operations, report)
		if err != nil {
			return nil, err
		}
		answer := client.CodingProjectReportedText(reported)
		if upload := reported.PictureUpload; upload != nil {
			answer += fmt.Sprintf("Send the picture with one PUT of its bytes, within the hour, to %s\n", upload.UploadURL)
		}
		return plain(answer), nil
	case "publish":
		rows := make([]*client.TeamFactRow, 0, len(asked.Facts))
		for _, each := range asked.Facts {
			rows = append(rows, &client.TeamFactRow{FactLabel: each.Label, FactValue: each.Value})
		}
		project, err := client.PublishCodingFacts(ctx, operations, asked.Project, rows)
		if err != nil {
			return nil, err
		}
		return plain(fmt.Sprintf("%s shows %d figures now.\n", project.ProjectName, len(project.FactRows))), nil
	case "save_project":
		project, err := client.SaveCodingProject(ctx, operations, asked.Project, asked.changes())
		if err != nil {
			return nil, err
		}
		return plain(client.CodingProjectSettingsText(project)), nil
	case "order_projects":
		projects, err := client.OrderCodingProjects(ctx, operations, asked.Projects)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(projects))
		for _, project := range projects {
			names = append(names, project.ProjectName)
		}
		return plain("The order is now: " + strings.Join(names, ", ") + ".\n"), nil
	case "delete_project":
		if err := client.DeleteCodingProject(ctx, operations, asked.Project); err != nil {
			return nil, err
		}
		return plain("The project is gone; its sessions run on.\n"), nil
	case "prompts":
		page, err := client.ListCodingPrompts(ctx, operations, asked.Project, limit, max(asked.Offset, 0))
		if err != nil {
			return nil, err
		}
		return answerOf(client.CodingPromptsText(page, time.Local)), nil
	}
	return nil, errorprefix.Errorf("team: %q is not an action of team; overview shows everything", action)
}

// changes are the settings a call gives, by the operation's argument names.
func (self *arguments) changes() map[string]any {
	changes := map[string]any{}
	put(changes, "projectName", self.ProjectName)
	put(changes, "projectKey", self.ProjectKey)
	put(changes, "sessionMatches", self.Belongs)
	put(changes, "leadComputer", self.LeadComputer)
	put(changes, "leadPane", self.Lead)
	put(changes, "isLeadKeptRunning", self.KeepLeadRunning)
	put(changes, "questionAsker", self.WhoAsks)
	put(changes, "questionsShownMost", self.QuestionsAtOnce)
	put(changes, "commonQuestions", self.CommonQuestions)
	put(changes, "allowedAccountKeys", self.AllowedAccountKeys)
	put(changes, "leadMessageMinutes", self.LeadMessageMinutes)
	put(changes, "statusUpdateMinutes", self.StatusMinutes)
	if self.CommandPromptsAsk != nil {
		changes["commandPromptPolicy"] = map[bool]string{true: "ask", false: "always_yes"}[*self.CommandPromptsAsk]
	}
	return changes
}

func put[Value any](changes map[string]any, name string, value *Value) {
	if value != nil {
		changes[name] = *value
	}
}
