// Package session lists and revokes dashboard sessions.
package session

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
)

// NewCommand builds "teanode session": the browsers an account is
// signed in on.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "session",
		Usage: "the browsers signed in to the dashboard",
		Commands: []*cli.Command{
			{
				Name:  "list",
				Usage: "list signed-in browsers, newest first",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "user",
						Usage: "whose sessions; required on the server's own console, where the caller is not an account",
					},
					&cli.BoolFlag{
						Name:  "revoked",
						Usage: "include sessions that have been ended",
					},
					cmd.JSONFlag(),
				},
				Action: runSessionList,
			},
			{
				Name:      "revoke",
				Usage:     "sign one browser out",
				ArgsUsage: "<session-id>",
				Action:    runSessionRevoke,
			},
			{
				Name:   "revoke-all",
				Usage:  "sign every browser out of the account this command acts as",
				Flags:  []cli.Flag{cmd.ForceFlag()},
				Action: runSessionRevokeAll,
			},
		},
	}
}

func runSessionList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	sessions, err := client.ListSessions(ctx, connection, command.String("user"), command.Bool("revoked"))
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(sessions)
	}
	if len(sessions) == 0 {
		fmt.Println("no sessions; nobody is signed in to the dashboard")
		return nil
	}
	rows := make([][]string, 0, len(sessions))
	for _, session := range sessions {
		state := "active"
		if session.Revoked != nil {
			state = "ended"
		}
		// Said in the row, so whose hand it was is not left to a column
		// nobody reads.
		if session.ImpersonatorUsername != "" {
			state += ", signed in as you by " + session.ImpersonatorUsername
		}
		rows = append(rows, []string{
			session.ID, cmd.FormatTime(&session.Created), cmd.FormatTime(session.LastUsed), session.IP,
			cmd.Truncate(session.UserAgent, 40), state,
		})
	}
	return cmd.PrintTable([]string{"ID", "SIGNED IN", "LAST USED", "FROM", "BROWSER", "STATE"}, rows)
}

func runSessionRevoke(ctx context.Context, command *cli.Command) error {
	sessionId := command.Args().First()
	if sessionId == "" {
		return cmd.Usage("which session? usage: teanode session revoke <session-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.RevokeSession(ctx, connection, sessionId); err != nil {
		return cmd.DescribeNotFound(command, err, "session "+sessionId+" belonging to this account")
	}
	fmt.Printf("ended session %s\n", sessionId)
	return nil
}

func runSessionRevokeAll(ctx context.Context, command *cli.Command) error {
	if err := cmd.Confirm(command, "This signs every browser out of the account; API tokens are unaffected."); err != nil {
		return err
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.RevokeAllSessions(ctx, connection); err != nil {
		return cmd.Describe(command, err)
	}
	fmt.Println("ended every session")
	return nil
}
