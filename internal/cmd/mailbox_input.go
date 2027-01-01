package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// MailboxFlag selects a mailbox by name or identifier.
func MailboxFlag() cli.Flag {
	return &cli.StringFlag{
		Name:  "mailbox",
		Usage: "which mailbox, by name or identifier; needed only when you have more than one",
	}
}

// RequireMailbox is the mailbox a command acts on: the one named, or the
// only one there is. Somebody with several and no --mailbox is shown the
// names rather than a guess.
func RequireMailbox(ctx context.Context, command *cli.Command, connection *client.Client) (*client.MailboxView, error) {
	views, err := client.ListMailboxes(ctx, connection)
	if err != nil {
		return nil, describeError(command, err)
	}
	if len(views) == 0 {
		// The console is not an account, so it owns no mailbox; saying "this
		// account has no mailbox" there reads as though something is broken.
		if connection.URL() == "" || strings.HasPrefix(connection.URL(), "http://127.0.0.1") {
			return nil, fmt.Errorf("a mailbox belongs to an account, and the console is not one; " +
				"sign in with 'teanode auth login --url https://…' to reach yours")
		}
		return nil, fmt.Errorf("this account has no mailbox")
	}
	wanted := strings.TrimSpace(command.String("mailbox"))
	if wanted == "" {
		if len(views) == 1 {
			return views[0], nil
		}
		names := make([]string, 0, len(views))
		for _, view := range views {
			names = append(names, view.Mailbox.Name)
		}
		return nil, usage(fmt.Sprintf("which mailbox? this account has %s; name one with --mailbox", strings.Join(names, ", ")))
	}
	for _, view := range views {
		if view.Mailbox.ID == wanted || strings.EqualFold(view.Mailbox.Name, wanted) {
			return view, nil
		}
	}
	return nil, fmt.Errorf("no mailbox called %q", wanted)
}
