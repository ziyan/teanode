// Package sync sets up device sync and manages collection credentials.
package sync

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd"
)

// NewCommand manages account-owned collection passwords without a mailbox.
func NewCommand() *cli.Command {
	credentialFields := "id credentialName hasCalendarAccess hasRemindersAccess hasContactsAccess hasPhotosAccess createdAt lastUsedAt"
	scopeFlags := []cli.Flag{cmd.JSONFlag(), &cli.StringFlag{Name: "name", Required: true, Usage: "the device name"}, &cli.BoolFlag{Name: "calendar"}, &cli.BoolFlag{Name: "reminders"}, &cli.BoolFlag{Name: "contacts"}, &cli.BoolFlag{Name: "photos"}, &cli.BoolFlag{Name: "profile", Usage: "create an HTTPS setup profile instead of displaying a password"}}
	return &cli.Command{Name: "sync", Usage: "set up selected device services or revoke collection sync", Commands: append(syncProfileCommands(), []*cli.Command{
		{Name: "list", Flags: []cli.Flag{cmd.JSONFlag()}, Action: func(ctx context.Context, command *cli.Command) error {
			connection, err := cmd.OpenClient(command)
			if err != nil {
				return err
			}
			var response map[string]any
			if err := connection.Execute(ctx, "query { ListSyncCredentials { "+credentialFields+" } }", nil, &response); err != nil {
				return cmd.Describe(command, err)
			}
			return cmd.PrintJSON(response["ListSyncCredentials"])
		}},
		{Name: "create", Flags: scopeFlags, Action: func(ctx context.Context, command *cli.Command) error {
			connection, err := cmd.OpenClient(command)
			if err != nil {
				return err
			}
			operationName := "CreateSyncCredential"
			selectedFields := "username password principalPath credential { " + credentialFields + " }"
			if command.Bool("profile") {
				operationName = "CreateSyncSetupProfile"
				selectedFields = "downloadLink expiresAt credential { " + credentialFields + " }"
			}
			document := "mutation ($credentialName: String!, $hasCalendarAccess: Boolean!, $hasRemindersAccess: Boolean!, $hasContactsAccess: Boolean!, $hasPhotosAccess: Boolean!) { " + operationName + "(credentialName: $credentialName, hasCalendarAccess: $hasCalendarAccess, hasRemindersAccess: $hasRemindersAccess, hasContactsAccess: $hasContactsAccess, hasPhotosAccess: $hasPhotosAccess) { " + selectedFields + " } }"
			var response map[string]any
			if err := connection.Execute(ctx, document, map[string]any{"credentialName": command.String("name"), "hasCalendarAccess": command.Bool("calendar"), "hasRemindersAccess": command.Bool("reminders"), "hasContactsAccess": command.Bool("contacts"), "hasPhotosAccess": command.Bool("photos")}, &response); err != nil {
				return cmd.Describe(command, err)
			}
			return cmd.PrintJSON(response[operationName])
		}},
		{Name: "revoke", ArgsUsage: "<credential-id>", Action: func(ctx context.Context, command *cli.Command) error {
			credentialId := command.Args().First()
			if credentialId == "" {
				return fmt.Errorf("give the device credential identifier")
			}
			connection, err := cmd.OpenClient(command)
			if err != nil {
				return err
			}
			var response map[string]any
			if err := connection.Execute(ctx, "mutation ($credentialId: String!) { RevokeSyncCredential(credentialId: $credentialId) }", map[string]any{"credentialId": credentialId}, &response); err != nil {
				return cmd.Describe(command, err)
			}
			return cmd.PrintJSON(response["RevokeSyncCredential"])
		}},
	}...)}
}
