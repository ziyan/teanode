// Command teanode administers a TeaNode server over its API.
//
// Sign in once with "teanode auth login --url https://mail.example.com", and
// every other command works from anywhere. On the server's own host nothing
// has to be set up: with the server's environment in the shell, the client
// reaches it over the loopback interface.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/cmd/access"
	"github.com/ziyan/teanode/internal/cmd/agent"
	"github.com/ziyan/teanode/internal/cmd/alias"
	"github.com/ziyan/teanode/internal/cmd/api"
	"github.com/ziyan/teanode/internal/cmd/app"
	"github.com/ziyan/teanode/internal/cmd/audit"
	"github.com/ziyan/teanode/internal/cmd/auth"
	"github.com/ziyan/teanode/internal/cmd/calendar"
	"github.com/ziyan/teanode/internal/cmd/circle"
	"github.com/ziyan/teanode/internal/cmd/computer"
	"github.com/ziyan/teanode/internal/cmd/contact"
	"github.com/ziyan/teanode/internal/cmd/credential"
	"github.com/ziyan/teanode/internal/cmd/delivery"
	"github.com/ziyan/teanode/internal/cmd/dkim"
	"github.com/ziyan/teanode/internal/cmd/domain"
	"github.com/ziyan/teanode/internal/cmd/finance"
	"github.com/ziyan/teanode/internal/cmd/health"
	"github.com/ziyan/teanode/internal/cmd/hook"
	"github.com/ziyan/teanode/internal/cmd/instance"
	"github.com/ziyan/teanode/internal/cmd/journal"
	"github.com/ziyan/teanode/internal/cmd/layout"
	"github.com/ziyan/teanode/internal/cmd/link"
	"github.com/ziyan/teanode/internal/cmd/location"
	"github.com/ziyan/teanode/internal/cmd/mail"
	"github.com/ziyan/teanode/internal/cmd/mailbox"
	"github.com/ziyan/teanode/internal/cmd/note"
	"github.com/ziyan/teanode/internal/cmd/passkey"
	"github.com/ziyan/teanode/internal/cmd/passwords"
	"github.com/ziyan/teanode/internal/cmd/photo"
	"github.com/ziyan/teanode/internal/cmd/recording"
	"github.com/ziyan/teanode/internal/cmd/reminder"
	"github.com/ziyan/teanode/internal/cmd/report"
	"github.com/ziyan/teanode/internal/cmd/search"
	"github.com/ziyan/teanode/internal/cmd/services"
	"github.com/ziyan/teanode/internal/cmd/session"
	"github.com/ziyan/teanode/internal/cmd/settings"
	"github.com/ziyan/teanode/internal/cmd/sharing"
	"github.com/ziyan/teanode/internal/cmd/shopping"
	"github.com/ziyan/teanode/internal/cmd/sync"
	"github.com/ziyan/teanode/internal/cmd/team"
	"github.com/ziyan/teanode/internal/cmd/template"
	"github.com/ziyan/teanode/internal/cmd/terminal"
	"github.com/ziyan/teanode/internal/cmd/token"
	"github.com/ziyan/teanode/internal/cmd/upgrade"
	"github.com/ziyan/teanode/internal/cmd/user"
	versionCommand "github.com/ziyan/teanode/internal/cmd/version"
	"github.com/ziyan/teanode/internal/version"
)

func newCommand() *cli.Command {
	command := &cli.Command{
		Name:                  "teanode",
		Usage:                 "administer a TeaNode mail server",
		Version:               version.String(),
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "url",
				Usage:   "the server to administer, for example https://mail.example.com; bypasses saved profiles",
				Sources: cli.EnvVars("TEANODE_URL"),
			},
			&cli.StringFlag{
				Name:    "token",
				Usage:   "API token for --url; obtained with 'teanode auth login' or 'teanode token create'",
				Sources: cli.EnvVars("TEANODE_TOKEN"),
			},
			&cli.StringFlag{
				Name:    "profile",
				Aliases: []string{"p"},
				Usage:   "which saved server to talk to, instead of the active one; \"local\" means the server this environment points at",
				Sources: cli.EnvVars("TEANODE_PROFILE"),
			},
			&cli.BoolFlag{
				Name:    "insecure",
				Usage:   "do not verify the server's certificate; for a development server with a self-signed one",
				Sources: cli.EnvVars("TEANODE_INSECURE"),
			},
			&cli.BoolFlag{
				Name:    "read-only",
				Usage:   "refuse to change anything on the server, whatever the profile allows; for handing the tool to a script or an agent that should only look",
				Sources: cli.EnvVars("TEANODE_READ_ONLY"),
			},
			&cli.StringFlag{
				Name:    "log-level",
				Aliases: []string{"l"},
				Usage:   "log level (DEBUG, INFO, NOTICE, WARNING, ERROR, CRITICAL)",
				Sources: cli.EnvVars("TEANODE_LOG_LEVEL"),
			},
		},
		Before: func(ctx context.Context, command *cli.Command) (context.Context, error) {
			cmd.SetupLogging(command.String("log-level"))
			return ctx, nil
		},
		// The library would otherwise print and exit on its own for an error
		// carrying an exit code, before main below could print it as JSON.
		ExitErrHandler: func(ctx context.Context, command *cli.Command, err error) {},
		Commands: []*cli.Command{
			auth.NewCommand(),
			domain.NewCommand(),
			alias.NewCommand(),
			credential.NewCommand(),
			dkim.NewCommand(),
			user.NewCommand(),
			access.NewGroupCommand(),
			access.NewRoleCommand(),
			token.NewCommand(),
			app.NewCommand(),
			session.NewCommand(),
			passkey.NewCommand(),
			settings.NewCommand(),
			services.NewCommand(),
			sync.NewCommand(),
			instance.NewCommand(),
			upgrade.NewCommand(),
			mailbox.NewCommand(),
			contact.NewCommand(),
			calendar.NewCommand(),
			location.NewCommand(),
			health.NewCommand(),
			journal.NewCommand(),
			passwords.NewCommand(),
			circle.NewCommand(),
			sharing.NewCommand(),
			reminder.NewCommand(),
			note.NewCommand(),
			finance.NewCommand(),
			recording.NewCommand(),
			photo.NewCommand(),
			shopping.NewCommand(),
			search.NewCommand(),
			link.NewCommand(),
			agent.NewCommand(),
			hook.NewCommand(),
			computer.NewCommand(),
			team.NewCommand(),
			terminal.NewCommand(),
			mail.NewCommand(),
			delivery.NewCommand(),
			report.NewCommand(),
			audit.NewCommand(),
			template.NewCommand(),
			layout.NewCommand(),
			api.NewCommand(),
			versionCommand.NewCommand("teanode"),
		},
	}

	setUsageErrorHandlers(command)
	return command
}

func main() {
	command := newCommand()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Errors are printed here rather than left to the library, so that a
	// command asked for JSON fails in JSON, and the exit code says what kind
	// of failure it was.
	if err := command.Run(ctx, os.Args); err != nil {
		// An error from before the flags were parsed never reached a flag
		// action, so whether JSON was wanted is read from the arguments.
		cmd.NoteUsageError(nil, os.Args)
		err = cmd.Describe(command, err)
		cmd.PrintError(err)
		os.Exit(cmd.ExitCode(err))
	}
}

// setUsageErrorHandlers makes a flag that does not exist, a value that is
// not a number, or a command that does not exist, exit with the usage code
// and say where the rest are listed. The library consults the handlers of
// the command that was parsing, not the root's, so every command in the
// tree gets them.
//
// The library's own answer to an unknown command is "No help topic for
// 'x'" and exit code 3, which reads as a help system with a page missing,
// and 3 is the code a read-only refusal exits with.
func setUsageErrorHandlers(command *cli.Command) {
	command.OnUsageError = func(ctx context.Context, failed *cli.Command, err error, isSubcommand bool) error {
		cmd.NoteUsageError(failed, os.Args)
		return cmd.Usage(fmt.Sprintf("%s; '%s --help' shows the flags", err, failed.FullName()))
	}
	command.CommandNotFound = func(ctx context.Context, parent *cli.Command, name string) {
		cmd.NoteUsageError(parent, os.Args)
		cmd.PrintError(cmd.Usage(fmt.Sprintf("unknown command %q; '%s --help' lists them", name, parent.FullName())))
		os.Exit(cmd.ExitUsage)
	}
	for _, subcommand := range command.Commands {
		setUsageErrorHandlers(subcommand)
	}
}
