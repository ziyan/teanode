// Package audit lists administrative audit events.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// NewCommand builds "teanode audit": the log of administrative
// changes, who made them, and what the row looked like before and after.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "audit",
		Usage: "the log of administrative changes",
		Commands: []*cli.Command{
			{
				Name:  "list",
				Usage: "list the audit log, newest first",
				Description: "  teanode audit list --type mailbox_folder\n" +
					"  teanode audit list --actor ada --since 2026-09-01\n" +
					"  teanode audit list --id 01m1... --json",
				Flags: []cli.Flag{
					cmd.JSONFlag(),
					&cli.StringFlag{Name: "type", Usage: "only changes to this kind of thing: user, group, role, domain, mailbox, ..."},
					&cli.StringFlag{Name: "id", Usage: "only changes to this row"},
					&cli.StringFlag{Name: "actor", Usage: "only changes made by this account, by username"},
					&cli.StringFlag{Name: "since", Usage: "only changes at or after this time, as 2026-09-01 or a full timestamp"},
					&cli.StringFlag{Name: "until", Usage: "only changes before this time"},
					&cli.IntFlag{Name: "first", Value: 20, Usage: "how many, at most 200"},
					&cli.IntFlag{Name: "offset", Usage: "how many to skip, for reading further back"},
				},
				Action: runAuditList,
			},
		},
	}
}

// parseWhen reads a time flag: a date, or a full timestamp.
func parseWhen(flag, value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if when, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return &when, nil
		}
	}
	return nil, fmt.Errorf("--%s: %q is not a time; write it as 2026-09-01 or 2026-09-01T09:00:00", flag, value)
}

func runAuditList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	since, err := parseWhen("since", command.String("since"))
	if err != nil {
		return cmd.Usage(errorprefix.ForPerson(err))
	}
	until, err := parseWhen("until", command.String("until"))
	if err != nil {
		return cmd.Usage(errorprefix.ForPerson(err))
	}
	filter := &client.AuditFilter{
		ResourceType: command.String("type"),
		ResourceID:   command.String("id"),
		Since:        since,
		Until:        until,
		First:        int(command.Int("first")),
		Offset:       int(command.Int("offset")),
	}
	if actor := command.String("actor"); actor != "" {
		ids, err := cmd.ResolveUsers(ctx, connection, []string{actor})
		if err != nil {
			return err
		}
		filter.ActorUserID = ids[0]
	}
	page, err := client.ListAuditEvents(ctx, connection, filter)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(page)
	}
	if page == nil || len(page.Events) == 0 {
		fmt.Println("no audit events")
		return nil
	}
	rows := make([][]string, 0, len(page.Events))
	for _, event := range page.Events {
		actor := event.ActorLabel
		if actor == "" {
			actor = event.ActorKind
		}
		if event.ImpersonatorLabel != "" {
			actor += " (by " + event.ImpersonatorLabel + ")"
		}
		rows = append(rows, []string{
			cmd.FormatTime(&event.CreatedAt),
			actor,
			event.Action,
			event.ResourceType,
			cmd.Truncate(describeAuditRow(event), 44),
		})
	}
	if err := cmd.PrintTable([]string{"WHEN", "WHO", "WHAT", "TO", "WHICH"}, rows); err != nil {
		return err
	}
	if page.Total > len(page.Events) {
		fmt.Printf("\n%d of %d; read further back with --offset %d\n", len(page.Events), page.Total, len(page.Events)+filter.Offset)
	}
	return nil
}

// describeAuditRow names the row a change was made to: its name where it has
// one, since an identifier says nothing to a reader.
func describeAuditRow(event *client.AuditEvent) string {
	for _, raw := range []json.RawMessage{event.After, event.Before} {
		if len(raw) == 0 {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			continue
		}
		for _, key := range []string{"name", "username", "domain", "pattern", "address", "email"} {
			if value, ok := fields[key].(string); ok && value != "" {
				return value
			}
		}
	}
	return event.ResourceID
}
