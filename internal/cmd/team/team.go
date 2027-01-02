// Package team coordinates coding sessions and their projects.
package team

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/models"
)

// A pane inherited from a shared process is not proof of the caller's identity.
func teamCaller(command *cli.Command) (computerName, pane, codingSessionId string, err error) {
	computerName = strings.TrimSpace(os.Getenv("TEANODE_COMPUTER_NAME"))
	if computerName == "" {
		computerName, _ = os.Hostname()
	}
	if strings.TrimSpace(computerName) == "" {
		return "", "", "", fmt.Errorf("cannot identify this computer. Set TEANODE_COMPUTER_NAME to its attached name")
	}
	if explicit := strings.TrimSpace(command.String("session")); explicit != "" {
		return computerName, explicit, "", nil
	}
	codingSessionId = cmd.CodexSession()
	for _, variable := range []string{"CLAUDE_CODE_SESSION_ID", cmd.GrokSessionVariable} {
		candidate := strings.TrimSpace(os.Getenv(variable))
		if candidate == "" {
			continue
		}
		if codingSessionId != "" && codingSessionId != candidate {
			return "", "", "", fmt.Errorf("the conversation identifiers disagree. Say which session with --session")
		}
		codingSessionId = candidate
	}
	if codingSessionId == "" {
		return "", "", "", fmt.Errorf("cannot tell which session this is, so use --session or the team tool")
	}
	return computerName, "", codingSessionId, nil
}

// NewCommand builds "teanode team": the coding sessions on your computers
// as a team. The same operations as the dashboard's Coding page, the phone apps
// and the agent's team tool.
func NewCommand() *cli.Command {
	computerFlag := &cli.StringFlag{Name: "computer", Usage: "the session's computer; needed only when two sessions have one name"}
	workFlags := []cli.Flag{
		computerFlag,
		&cli.StringFlag{Name: "name", Usage: "what to call the session from now on"},
		&cli.StringFlag{Name: "goal", Usage: "the goal it works towards by itself until it is met"},
		&cli.StringFlag{Name: "text", Usage: "the instruction, beyond the goal"},
		&cli.BoolFlag{Name: "replace-goal", Usage: "the goal the session is still at may be replaced"},
		&cli.BoolFlag{Name: "fresh", Usage: "the work has nothing to do with what the session did before: its conversation is cleared first"},
		&cli.BoolFlag{Name: "continue", Usage: "the work builds on what the session just did"},
		cmd.JSONFlag(),
	}
	settingFlags := []cli.Flag{
		&cli.StringFlag{Name: "name", Usage: "the project's name"},
		&cli.StringFlag{Name: "key", Usage: "its short key, which names its questions, such as KIT-7"},
		&cli.StringSliceFlag{Name: "belongs", Usage: "what belongs to it: host/owner/name or host/owner, a directory, or a workspace's label; repeatable"},
		&cli.StringFlag{Name: "lead", Usage: "the session that leads it, by name or pane; empty takes the lead away"},
		&cli.StringFlag{Name: "lead-computer", Usage: "the lead's computer"},
		&cli.BoolFlag{Name: "keep-lead-running", Usage: "open the lead again, with its conversation, when it is gone; =false to stop"},
		&cli.StringFlag{Name: "who-asks", Usage: "who may put questions to you: lead, session or nobody"},
		&cli.IntFlag{Name: "questions", Usage: "how many questions show at a time; 0 holds all but urgent ones back"},
		&cli.StringSliceFlag{Name: "common-question", Usage: "a question to ask the lead with one press; repeatable"},
		&cli.StringSliceFlag{Name: "allow-account", Usage: "allowed account key, repeat for each account or give an empty value for none"},
		&cli.IntFlag{Name: "lead-message-minutes", Usage: "minutes between reports to the lead, 0 for each at once"},
		&cli.IntFlag{Name: "status-minutes", Usage: "how often the lead is asked for its status: 15, 30, 60, 120, 240 or 480; 0 for never"},
		&cli.StringFlag{Name: "command-prompts", Usage: "ask, to be asked about every permission prompt again; always_yes is turned on only on the dashboard or a phone"},
		cmd.JSONFlag(),
	}
	return &cli.Command{
		Name:  "team",
		Usage: "your coding sessions as a team: projects, what is left, questions for you, accounts and computers",
		Description: "Without a command it prints everything at once: the questions that wait for you, what is left of\n" +
			"each plan, how loaded each computer is, and every project with its sessions.\n" +
			"A session is named by its name or its pane, a question by its label, such as KIT-7.\n" +
			"In a coding session itself, 'ask' puts a question to the person and 'progress' says how far it is.",
		Flags:                     []cli.Flag{cmd.JSONFlag()},
		Action:                    runTeamOverview,
		DisableSliceFlagSeparator: true,
		Commands: []*cli.Command{
			{Name: "overview", Usage: "everything at once", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamOverview},
			{Name: "project", Usage: "one project whole: what its lead said, what is left, its questions, sessions and settings", ArgsUsage: "<project>", Flags: []cli.Flag{&cli.BoolFlag{Name: "why", Usage: "show the figures behind team suggestions"}, cmd.JSONFlag()}, Action: runTeamProject},
			{Name: "questions", Usage: "the questions that wait for you, held back ones too", ArgsUsage: "[project]", Flags: []cli.Flag{
				&cli.StringFlag{Name: "status", Value: "waiting", Usage: "waiting, answered or withdrawn"}, &cli.IntFlag{Name: "limit", Value: 50, Usage: "how many at most; 0 for all"}, cmd.JSONFlag()}, Action: runTeamQuestions},
			{Name: "answer", Usage: "answer a question; the answer is typed into the session that asked", ArgsUsage: "<question> <answer>", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamAnswer},
			{Name: "later", Usage: "put a question away for 4 hours", ArgsUsage: "<question>", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamLater},
			{Name: "withdraw", Usage: "take back a question nobody needs answered", ArgsUsage: "<question>", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamWithdraw},
			{
				Name: "ask", Usage: "put a question to the person, from the coding session this runs in", ArgsUsage: "<question>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "project", Usage: "the project it is about; the session's own by default"},
					&cli.StringFlag{Name: "detail", Usage: "what the person needs to know to answer, in a few lines"},
					&cli.StringFlag{Name: "suggest", Usage: "the answer you would give"},
					&cli.StringSliceFlag{Name: "option", Usage: "a short answer to choose from; repeatable, six at most"},
					&cli.BoolFlag{Name: "urgent", Usage: "it cannot wait its turn"},
					&cli.StringFlag{Name: "session", Usage: "the session that asks; the one this runs in by default"}, cmd.JSONFlag(),
				},
				DisableSliceFlagSeparator: true,
				Action:                    runTeamAsk,
			},
			{Name: "ready", Usage: "mark the current commit ready once its checks pass", ArgsUsage: "<change>", Flags: []cli.Flag{&cli.StringFlag{Name: "text", Usage: "what was proven"}, cmd.JSONFlag()}, Action: runTeamReady},
			{Name: "fresh-start", Usage: "start the lead's conversation again from a note", Flags: []cli.Flag{&cli.StringFlag{Name: "note-file", Required: true}, cmd.JSONFlag()}, Action: runTeamFreshStart},
			{Name: "suggestion", Usage: "apply a project suggestion or dismiss it", ArgsUsage: "<project> <id>", Flags: []cli.Flag{&cli.BoolFlag{Name: "dismiss"}, cmd.JSONFlag()}, Action: runTeamSuggestion},
			{Name: "tell", Usage: "report to the lead and keep working without waiting for an answer", ArgsUsage: "<text>", Flags: []cli.Flag{&cli.StringFlag{Name: "project", Usage: "defaults to your project"}, &cli.StringFlag{Name: "session", Usage: "the sending session"}, &cli.StringFlag{Name: "from", Usage: "script name, requires --project"}, &cli.BoolFlag{Name: "urgent", Usage: "skip the wait"}, cmd.JSONFlag()}, Action: runTeamTell},
			{Name: "inbox", Usage: "collect waiting messages or read one in full", ArgsUsage: "[id]", Flags: []cli.Flag{&cli.StringFlag{Name: "project", Usage: "project for --all"}, &cli.StringFlag{Name: "session", Usage: "the lead session"}, &cli.BoolFlag{Name: "all", Usage: "read history without marking messages told"}, cmd.JSONFlag()}, Action: runTeamInbox},
			{Name: "ask-lead", Usage: "say something to the lead of a project", ArgsUsage: "<project> <text>", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamAskLead},
			{Name: "assign", Usage: "give a session work, typed in once it is idle", ArgsUsage: "<session>", Flags: append([]cli.Flag{&cli.BoolFlag{Name: "clear-goal", Usage: "take the session's goal away"}}, workFlags...), Action: runTeamAssign},
			{Name: "hand-off", Usage: "have a session take over another's work, with its handoff note", ArgsUsage: "<from-session> <to-session>", Flags: append([]cli.Flag{&cli.StringFlag{Name: "from-computer", Usage: "the computer of the session that gives its work away"}}, workFlags...), Action: runTeamHandOff},
			{Name: "open", Usage: "open a session for a project, in the folder most of its sessions work in; its lead is told", ArgsUsage: "<project>", Flags: []cli.Flag{
				&cli.StringFlag{Name: "agent", Value: "claude", Usage: "claude, codex, agy (Antigravity) or grok"},
				&cli.StringFlag{Name: "computer", Usage: "the computer to open it on"},
				&cli.StringFlag{Name: "directory", Usage: "another folder"},
				&cli.StringFlag{Name: "name", Usage: "what to call it in herdr"},
				&cli.BoolFlag{Name: "skip-permissions", Usage: "start it without asking before it acts"}, cmd.JSONFlag()}, Action: runTeamOpen},
			{Name: "retire", Usage: "close a session once it is done with what it does; its lead is told", ArgsUsage: "<session>", Flags: []cli.Flag{
				&cli.StringFlag{Name: "computer", Usage: "the session's computer, when its name is not enough"}, cmd.JSONFlag()}, Action: runTeamRetire},
			{Name: "cancel", Usage: "take back work not typed in yet, or a session's retiring", ArgsUsage: "<id>", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamCancel},
			{
				Name: "watch", Usage: "be told in this session when what you wait for happens, instead of looking again and again", ArgsUsage: "[session or request, run or pipeline URL]",
				Description: "TeaNode looks, and types one line into the session when there is news: another session stops, asks or is\n" +
					"gone; a pull or merge request's checks finish, it has a conflict, or it is merged or closed. A GitHub Actions run or\n" +
					"GitLab pipeline is reported once when it ends, with the failed jobs. Watch a rerun again. Without an\n" +
					"argument the lead of a project is told of every session of it, until --stop.",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "computer", Usage: "the computer of the session to be told of, when its name is not enough"},
					&cli.StringFlag{Name: "session", Usage: "the session to tell; the one this runs in by default"},
					&cli.BoolFlag{Name: "stop", Usage: "no longer be told; without an argument, of anything"}, cmd.JSONFlag(),
				},
				Action: runTeamWatch,
			},
			{Name: "progress", Usage: "say how far this session is with its work, from 0 to 1, with a short status such as \"implemented, waiting for the tests\"", ArgsUsage: "<0 to 1> <status>", Flags: []cli.Flag{
				&cli.BoolFlag{Name: "clear", Usage: "take away what was said"},
				&cli.StringFlag{Name: "session", Usage: "the session it is about; the one this runs in by default"}, cmd.JSONFlag()}, Action: runTeamProgress},
			{
				Name: "report", Usage: "say how the whole project stands, for the person to see at a glance; what you leave out stays as it was", ArgsUsage: "[sentence]",
				Description: "The sentence says how it stands, in at most 160 characters. For example:\n" +
					"teanode team report \"The beds are dug; planting starts once the fence is up.\" --progress 0.4 \\\n" +
					"  --step done=Beds --step in_progress=Fence --step not_started=Planting --next \"the gate, about 2 h\" --picture beds.png",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "project", Usage: "the project; the one this session leads by default"},
					&cli.FloatFlag{Name: "progress", Usage: "how far the whole project is, from 0 to 1"},
					&cli.StringSliceFlag{Name: "step", Usage: "a main step as state=name, in order, eight at most: done, in_progress, waiting_for_person or not_started; repeatable, and they replace those shown"},
					&cli.StringFlag{Name: "next", Usage: "what is next, and about how long it takes"},
					&cli.StringFlag{Name: "picture", Usage: "a PNG, JPEG, WebP or GIF of how the work looks now; empty takes it away"},
					&cli.StringFlag{Name: "session", Usage: "the lead that says it; the one this runs in by default"}, cmd.JSONFlag(),
				},
				DisableSliceFlagSeparator: true,
				Action:                    runTeamReport,
			},
			{Name: "publish", Usage: "show a project's own figures, each as label=value; they replace those shown", ArgsUsage: "<project> [label=value]...", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runTeamPublish},
			{Name: "save", Usage: "make a project, or change the settings given of one", ArgsUsage: "[project]", Flags: settingFlags, DisableSliceFlagSeparator: true, Action: runTeamSave},
			{Name: "order", Usage: "put the projects in order, the most important first", ArgsUsage: "<project>...", Action: runTeamOrder},
			{Name: "delete", Usage: "delete a project and its questions; its sessions run on", ArgsUsage: "<project>", Action: runTeamDelete},
			{Name: "prompts", Usage: "the permission prompts answered with yes by themselves", ArgsUsage: "<project>", Flags: []cli.Flag{
				&cli.IntFlag{Name: "limit", Value: 50, Usage: "how many"}, &cli.IntFlag{Name: "offset", Usage: "how many to skip"}, cmd.JSONFlag()}, Action: runTeamPrompts},
		},
	}
}

// onTeam opens a connection, runs one operation, and prints its answer as text
// or as JSON.
func onTeam[Result any](ctx context.Context, command *cli.Command, run func(connection *client.Client) (Result, error), text func(Result) string) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	result, err := run(connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(result)
	}
	_, _ = fmt.Fprint(command.Root().Writer, text(result))
	return nil
}

// teamArguments are the first arguments of a command, all needed, the last one
// taking the rest of the line.
func teamArguments(command *cli.Command, names ...string) ([]string, error) {
	given := command.Args().Slice()
	if len(given) < len(names) {
		return nil, fmt.Errorf("say the %s", names[len(given)])
	}
	last := len(names) - 1
	return append(append([]string{}, given[:last]...), strings.Join(given[last:], " ")), nil
}

func runTeamOverview(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 0 {
		return fmt.Errorf("%q is not a command of team; see teanode team --help", command.Args().First())
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingTeam, error) {
		return client.GetCodingTeam(ctx, connection)
	}, client.CodingTeamText)
}

func runTeamProject(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "project")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingProjectPage, error) {
		return client.GetCodingProject(ctx, connection, given[0])
	}, func(page *client.CodingProjectPage) string {
		return client.CodingProjectDetails(page, command.Bool("why"))
	})
}

func runTeamQuestions(ctx context.Context, command *cli.Command) error {
	return onTeam(ctx, command, func(connection *client.Client) ([]*client.TeamQuestion, error) {
		return client.ListCodingQuestions(ctx, connection, strings.Join(command.Args().Slice(), " "), command.String("status"), int(command.Int("limit")))
	}, client.CodingQuestionsText)
}

func runTeamAnswer(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "question, such as KIT-7", "answer")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingQuestionResult, error) {
		return client.AnswerCodingQuestion(ctx, connection, given[0], given[1])
	}, func(result *client.CodingQuestionResult) string {
		return client.CodingQuestionResultText(result, "is answered")
	})
}

func runTeamLater(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "question, such as KIT-7")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingQuestionResult, error) {
		return client.PostponeCodingQuestion(ctx, connection, given[0])
	}, func(result *client.CodingQuestionResult) string {
		return client.CodingQuestionResultText(result, "goes behind the rest")
	})
}

func runTeamWithdraw(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "question, such as KIT-7")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingQuestionResult, error) {
		return client.WithdrawCodingQuestion(ctx, connection, given[0])
	}, func(result *client.CodingQuestionResult) string {
		return client.CodingQuestionResultText(result, "is taken back")
	})
}

func runTeamAsk(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "question")
	if err != nil {
		return err
	}
	ask := &client.CodingQuestionAsk{Project: command.String("project"), QuestionText: given[0], QuestionDetail: command.String("detail"),
		SuggestedAnswer: command.String("suggest"), AnswerOptions: command.StringSlice("option"), IsUrgent: command.Bool("urgent")}
	ask.Computer, ask.Pane, ask.CodingSessionID, err = teamCaller(command)
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingQuestionResult, error) {
		return client.AskCodingQuestion(ctx, connection, ask)
	}, client.CodingQuestionAskedText)
}

func runTeamAskLead(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "project", "text")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.TeamSession, error) {
		return client.AskCodingLead(ctx, connection, given[0], given[1])
	}, func(lead *client.TeamSession) string { return client.CodingLeadAskedText(lead) + "\n" })
}

func assignFrom(command *cli.Command, session string) *client.CodingAssign {
	return &client.CodingAssign{Computer: command.String("computer"), Pane: session, TaskName: command.String("name"), GoalText: command.String("goal"),
		InstructionText: command.String("text"), ShouldReplaceGoal: command.Bool("replace-goal")}
}

func runAssign(ctx context.Context, command *cli.Command, assign *client.CodingAssign) error {
	switch isFresh, isContinued := command.Bool("fresh"), command.Bool("continue"); {
	case isFresh && isContinued:
		return fmt.Errorf("the work starts fresh or continues, not both")
	case isFresh:
		assign.CodingWorkStart = string(models.CodingWorkStartFresh)
	case isContinued:
		assign.CodingWorkStart = string(models.CodingWorkStartContinue)
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingAssignment, error) {
		return client.AssignCodingWork(ctx, connection, assign)
	}, func(assignment *client.CodingAssignment) string {
		return client.CodingAssignmentText(assignment) + "\n"
	})
}

func runTeamAssign(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "session")
	if err != nil {
		return err
	}
	assign := assignFrom(command, given[0])
	assign.IsGoalCleared = command.Bool("clear-goal")
	return runAssign(ctx, command, assign)
}

func runTeamHandOff(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() != 2 {
		return fmt.Errorf("say the session that gives its work away and the one that takes it; quote a name with spaces")
	}
	assign := assignFrom(command, command.Args().Get(1))
	assign.FromPane, assign.FromComputer = command.Args().Get(0), command.String("from-computer")
	return runAssign(ctx, command, assign)
}

func runTeamOpen(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "project")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.OpenedCodingSession, error) {
		return client.OpenCodingSession(ctx, connection, &client.CodingOpen{Project: given[0], Computer: command.String("computer"), Directory: command.String("directory"),
			CodingAgentKind: command.String("agent"), AgentName: command.String("name"), ShouldSkipPermissions: command.Bool("skip-permissions"), FromPane: cmd.OwnSession()})
	}, func(opened *client.OpenedCodingSession) string { return client.OpenedCodingSessionText(opened) + "\n" })
}

func runTeamRetire(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "session")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingAssignment, error) {
		return client.RetireCodingSession(ctx, connection, command.String("computer"), given[0], cmd.OwnSession())
	}, func(assignment *client.CodingAssignment) string {
		return client.CodingAssignmentText(assignment) + "\n"
	})
}

func runTeamCancel(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "id of the work, as team prints it")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingAssignment, error) {
		return client.CancelCodingAssignment(ctx, connection, given[0])
	}, func(assignment *client.CodingAssignment) string {
		return client.CodingAssignmentText(assignment) + "\n"
	})
}

func runTeamWatch(ctx context.Context, command *cli.Command) error {
	computerName, pane, codingSessionId, err := teamCaller(command)
	if err != nil {
		return err
	}
	ask := &client.CodingWatchAsk{Computer: computerName, Pane: pane, CodingSessionID: codingSessionId, TargetComputer: command.String("computer"), IsStopped: command.Bool("stop")}
	if said := strings.Join(command.Args().Slice(), " "); strings.Contains(said, "://") {
		ask.ChangeURL = said
	} else {
		ask.TargetPane = said
	}
	return onTeam(ctx, command, func(connection *client.Client) ([]*client.CodingWatch, error) {
		return client.WatchCodingTeam(ctx, connection, ask)
	}, client.CodingWatchesText)
}

func runTeamProgress(ctx context.Context, command *cli.Command) error {
	computerName, pane, codingSessionId, err := teamCaller(command)
	if err != nil {
		return err
	}
	var fraction *float64
	if !command.Bool("clear") {
		said, err := strconv.ParseFloat(command.Args().First(), 64)
		if err != nil {
			return fmt.Errorf("say how far it is as a number from 0 to 1, such as 0.6")
		}
		fraction = &said
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.TeamSession, error) {
		return client.ReportCodingProgress(ctx, connection, computerName, pane, codingSessionId, fraction, strings.Join(command.Args().Tail(), " "))
	}, func(session *client.TeamSession) string {
		return session.SessionName + ": " + client.CodingProgressText(session, time.Now()) + "\n"
	})
}

func runTeamReport(ctx context.Context, command *cli.Command) error {
	computerName, pane, codingSessionId, err := teamCaller(command)
	if err != nil {
		return err
	}
	report := &client.CodingProjectReport{Project: command.String("project"), Computer: computerName, Pane: pane, CodingSessionID: codingSessionId}
	if headline := strings.Join(command.Args().Slice(), " "); headline != "" {
		report.HeadlineText = &headline
	}
	if command.IsSet("progress") {
		fraction := command.Float("progress")
		report.ProgressFraction = &fraction
	}
	if command.IsSet("next") {
		next := command.String("next")
		report.NextText = &next
	}
	for _, each := range command.StringSlice("step") {
		state, label, isPair := strings.Cut(each, "=")
		if !isPair {
			return fmt.Errorf("%q is not state=name, such as done=Beds", each)
		}
		report.ProjectSteps = append(report.ProjectSteps, &client.CodingProjectStep{StepLabel: label, StepState: state})
	}
	var picture []byte
	if command.IsSet("picture") {
		path := command.String("picture")
		name := ""
		if path != "" {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			picture, name = content, filepath.Base(path)
		}
		report.PictureName = &name
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingProjectReported, error) {
		reported, err := client.ReportCodingProject(ctx, connection, report)
		if err != nil || picture == nil {
			return reported, err
		}
		return reported, client.SendCodingProjectPicture(ctx, connection, reported, *report.PictureName, picture)
	}, client.CodingProjectReportedText)
}

func runTeamPublish(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() == 0 {
		return fmt.Errorf("say the project")
	}
	var rows []*client.TeamFactRow
	for _, each := range command.Args().Tail() {
		label, value, isPair := strings.Cut(each, "=")
		if !isPair {
			return fmt.Errorf("%q is not label=value", each)
		}
		rows = append(rows, &client.TeamFactRow{FactLabel: label, FactValue: value})
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingProject, error) {
		return client.PublishCodingFacts(ctx, connection, command.Args().First(), rows)
	}, func(project *client.CodingProject) string {
		return fmt.Sprintf("%s shows %d figures now.\n", project.ProjectName, len(project.FactRows))
	})
}

func runTeamSave(ctx context.Context, command *cli.Command) error {
	changes := map[string]any{}
	if command.IsSet("allow-account") {
		keys := []string{}
		for _, key := range command.StringSlice("allow-account") {
			if key != "" {
				keys = append(keys, key)
			}
		}
		changes["allowedAccountKeys"] = keys
	}
	for flag, argument := range map[string]string{"name": "projectName", "key": "projectKey", "lead": "leadPane", "lead-computer": "leadComputer", "who-asks": "questionAsker", "command-prompts": "commandPromptPolicy"} {
		if command.IsSet(flag) {
			changes[argument] = command.String(flag)
		}
	}
	for flag, argument := range map[string]string{"belongs": "sessionMatches", "common-question": "commonQuestions"} {
		if command.IsSet(flag) {
			changes[argument] = command.StringSlice(flag)
		}
	}
	for flag, argument := range map[string]string{"questions": "questionsShownMost", "lead-message-minutes": "leadMessageMinutes", "status-minutes": "statusUpdateMinutes"} {
		if command.IsSet(flag) {
			changes[argument] = int(command.Int(flag))
		}
	}
	if command.IsSet("keep-lead-running") {
		changes["isLeadKeptRunning"] = command.Bool("keep-lead-running")
	}
	project := strings.Join(command.Args().Slice(), " ")
	if len(changes) == 0 {
		return fmt.Errorf("say what to change; see teanode team save --help")
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingProject, error) {
		return client.SaveCodingProject(ctx, connection, project, changes)
	}, client.CodingProjectSettingsText)
}

func runTeamOrder(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() == 0 {
		return fmt.Errorf("say the projects, the most important first")
	}
	return onTeam(ctx, command, func(connection *client.Client) ([]*client.CodingProject, error) {
		return client.OrderCodingProjects(ctx, connection, command.Args().Slice())
	}, func(projects []*client.CodingProject) string {
		var text strings.Builder
		for index, project := range projects {
			fmt.Fprintf(&text, "%d. %s\n", index+1, project.ProjectName)
		}
		return text.String()
	})
}

func runTeamDelete(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "project")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (bool, error) {
		return true, client.DeleteCodingProject(ctx, connection, given[0])
	}, func(bool) string { return given[0] + " is gone; its sessions run on.\n" })
}

func runTeamPrompts(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "project")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingPromptPage, error) {
		return client.ListCodingPrompts(ctx, connection, given[0], int(command.Int("limit")), int(command.Int("offset")))
	}, func(page *client.CodingPromptPage) string { return client.CodingPromptsText(page, time.Local) })
}

func runTeamTell(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "text")
	if err != nil {
		return err
	}
	sender := client.CodingSender{Project: command.String("project")}
	senderName := command.String("from")
	if senderName == "" {
		sender.Computer, sender.Pane, sender.CodingSessionID, err = teamCaller(command)
		if err != nil {
			return err
		}
	} else if sender.Project == "" {
		return fmt.Errorf("--from requires --project")
	}
	return onTeam(ctx, command, func(connection *client.Client) (*client.CodingLeadMessage, error) {
		return client.TellCodingLead(ctx, connection, sender, senderName, given[0], command.Bool("urgent"))
	}, client.CodingToldText)
}

func runTeamInbox(ctx context.Context, command *cli.Command) error {
	sender := client.CodingSender{Project: command.String("project")}
	messageId := command.Args().First()
	includeTold := command.Bool("all")
	if command.Args().Len() > 1 || sender.Project != "" && !includeTold {
		return fmt.Errorf("use inbox [id] or inbox --all [--project <project>]")
	}
	if messageId == "" && sender.Project == "" {
		var err error
		sender.Computer, sender.Pane, sender.CodingSessionID, err = teamCaller(command)
		if err != nil {
			return err
		}
	}
	return onTeam(ctx, command, func(connection *client.Client) ([]*client.CodingLeadMessage, error) {
		return client.CodingInbox(ctx, connection, sender, messageId, includeTold)
	}, client.CodingInboxText)
}

func runTeamReady(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "change")
	if err != nil {
		return err
	}
	computerName, pane, sessionId, err := teamCaller(command)
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (string, error) {
		return client.MarkCodingReady(ctx, connection, client.CodingSender{Computer: computerName, Pane: pane, CodingSessionID: sessionId}, given[0], command.String("text"))
	}, func(commit string) string {
		return "Tracking " + client.ShortCommit(commit) + ". The lead is told once checks pass without a conflict.\n"
	})
}

func runTeamFreshStart(ctx context.Context, command *cli.Command) error {
	computerName, pane, sessionId, err := teamCaller(command)
	if err != nil {
		return err
	}
	note, err := os.ReadFile(command.String("note-file"))
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (string, error) {
		return client.FreshStartCodingLead(ctx, connection, client.CodingSender{Computer: computerName, Pane: pane, CodingSessionID: sessionId}, string(note))
	}, func(notice string) string { return "Queued for the next idle prompt. " + notice + "\n" })
}

func runTeamSuggestion(ctx context.Context, command *cli.Command) error {
	given, err := teamArguments(command, "project", "suggestion id")
	if err != nil {
		return err
	}
	return onTeam(ctx, command, func(connection *client.Client) (bool, error) {
		return client.ApplyCodingSuggestion(ctx, connection, given[0], given[1], command.Bool("dismiss"))
	}, func(bool) string {
		if command.Bool("dismiss") {
			return "Dismissed.\n"
		}
		return "Accepted. See team project for progress.\n"
	})
}
