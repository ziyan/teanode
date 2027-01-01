package chat

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/passwords"
)

// --kind triage --kind reply and --kind triage,reply are the same thing,
// and both have to arrive as two kinds rather than one string the server
// then matches nothing against.
func TestAKindFlagTakesAListEitherWay(test *testing.T) {
	test.Parallel()

	for name, arguments := range map[string][]string{
		"repeated":            {"list", "--kind", "triage", "--kind", "reply"},
		"separated":           {"list", "--kind", "triage,reply"},
		"separatedWithSpaces": {"list", "--kind", "triage, reply"},
	} {
		test.Run(name, func(test *testing.T) {
			var kinds []string
			command := &cli.Command{
				Name:  "list",
				Flags: []cli.Flag{&cli.StringSliceFlag{Name: "kind"}},
				Action: func(_ context.Context, command *cli.Command) error {
					kinds = flagList(command, "kind")
					return nil
				},
			}
			if err := command.Run(test.Context(), arguments); err != nil {
				test.Fatal(err)
			}
			if len(kinds) != 2 || kinds[0] != "triage" || kinds[1] != "reply" {
				test.Errorf("%v became %q", arguments, kinds)
			}
		})
	}
}

// The task list is what a person asks for when they want to know how far
// a long piece of work has got, and it reads the way the drawer shows it:
// under the messages, with the done ones marked.
func TestTheTranscriptPrintsTheTaskList(test *testing.T) {
	test.Parallel()

	written := &bytes.Buffer{}
	command := &cli.Command{Name: "show", Writer: written}
	done := time.Now()
	view := &client.AgentConversationView{
		Conversation: &client.AgentConversation{ID: "cnv_1", Kind: "named", Title: "The lease"},
		Messages: []*client.AgentMessage{
			{CreatedAt: time.Now(), Role: "user", Content: "where are we?"},
		},
		Total: 1,
		Todos: []*client.AgentTodo{
			{ID: "td_1", Text: "read the lease", DoneAt: &done},
			{ID: "td_2", Text: "write to the landlord"},
		},
	}
	if err := printTranscript(command, view); err != nil {
		test.Fatal(err)
	}
	printed := written.String()
	if !strings.Contains(printed, "☑ read the lease") {
		test.Errorf("a done task is marked done:\n%s", printed)
	}
	if !strings.Contains(printed, "☐ write to the landlord") {
		test.Errorf("a task still to do is not:\n%s", printed)
	}
	if strings.Index(printed, "where are we?") > strings.Index(printed, "read the lease") {
		test.Errorf("the task list comes after the messages:\n%s", printed)
	}
}

// A terminal shows the Markdown of an answer as it was written, and not the
// hidden lines the dashboard and the app read.
func TestTheTranscriptLeavesOutWhatTheDashboardHides(test *testing.T) {
	test.Parallel()

	written := &bytes.Buffer{}
	command := &cli.Command{Name: "show", Writer: written}
	view := &client.AgentConversationView{
		Conversation: &client.AgentConversation{ID: "cnv_1", Kind: "named", Title: "The lease"},
		Messages: []*client.AgentMessage{
			{CreatedAt: time.Now(), Role: "assistant", Content: "Signed. <!-- kept: 1 -->\n<!--suggestions:[\"Send it\",\"Not now\"]-->"},
		},
		Total: 1,
	}
	if err := printTranscript(command, view); err != nil {
		test.Fatal(err)
	}
	if printed := written.String(); strings.Contains(printed, "<!--") || !strings.Contains(printed, "agent: Signed.") {
		test.Errorf("the transcript printed:\n%s", printed)
	}
}

// A command the agent's own shell runs (the computer program marks it) must
// not start a turn that counts as the person's: it sends the surface
// "agent_command" where the person's terminal sends "cli". Any other surface
// is sent as given.
func TestAgentChatSendsAgentCommandSurfaceWhenTheAgentRunsIt(test *testing.T) {
	test.Setenv(passwords.AgentCommandEnvironmentName, "")
	if surface := terminalSurface("cli"); surface != "cli" {
		test.Errorf("the person's terminal sent %q", surface)
	}
	test.Setenv(passwords.AgentCommandEnvironmentName, "1")
	if surface := terminalSurface("cli"); surface != "agent_command" {
		test.Errorf("the agent's shell sent %q", surface)
	}
	if surface := terminalSurface("api"); surface != "api" {
		test.Errorf("another surface was changed to %q", surface)
	}
}
