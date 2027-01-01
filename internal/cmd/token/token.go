// Package token manages access tokens.
package token

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
)

// NewCommand builds "teanode token", which issues the tokens that let
// this tool administer a server from somewhere else.
//
// On the server itself no token is needed: the tool authenticates with one it
// mints from the server secret in the configuration file. Tokens are for
// running "teanode --url https://mail.example.com ..." from a laptop, or from
// a deployment script.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "token",
		Usage: "manage API tokens for administering this server remotely",
		Commands: []*cli.Command{
			{
				Name:      "create",
				Usage:     "issue a token and print it",
				ArgsUsage: "<name>",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "user",
						Usage: "account the token belongs to and acts as; required on the server's own console, where the caller is not an account",
					},
					&cli.StringFlag{
						Name:  "lifetime",
						Usage: "how long it lasts, for example 720h; omit for a token that does not expire",
					},
					cmd.JSONFlag(),
				},
				Action: runTokenCreate,
			},
			{
				Name:  "list",
				Usage: "list the issued tokens",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "user",
						Usage: "whose tokens; required on the server's own console, where the caller is not an account",
					},
					&cli.BoolFlag{
						Name:  "revoked",
						Usage: "include tokens that have been revoked",
					},
					cmd.JSONFlag(),
				},
				Action: runTokenList,
			},
			{
				Name:      "update",
				Usage:     "rename a token, or give it a new lifetime counted from now",
				ArgsUsage: "<id>",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "user",
						Usage: "whose token; required on the server's own console, where the caller is not an account",
					},
					&cli.StringFlag{
						Name:  "name",
						Usage: "a new name",
					},
					&cli.StringFlag{
						Name:  "lifetime",
						Usage: "how long it lasts from now, for example 30d or 720h, or never",
					},
					cmd.JSONFlag(),
				},
				Action: runTokenUpdate,
			},
			{
				Name:      "revoke",
				Usage:     "revoke a token",
				ArgsUsage: "<id>",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "user",
						Usage: "whose token; required on the server's own console, where the caller is not an account",
					},
				},
				Action: runTokenRevoke,
			},
		},
	}
}

func runTokenCreate(ctx context.Context, command *cli.Command) error {
	name := command.Args().First()
	if name == "" {
		return cmd.Usage("what will hold it? usage: teanode token create <name>")
	}

	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	username, err := tokenOwner(ctx, command, connection)
	if err != nil {
		return err
	}

	token, secret, err := client.CreateToken(ctx, connection, name, username, command.String("lifetime"))
	if err != nil {
		return cmd.Describe(command, err)
	}

	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"token": token, "secret": secret})
	}

	// The server's own address when it is known, so the line can be pasted
	// as it is; on the console the client only knows the loopback.
	serverUrl := "https://your-server"
	if resolved, err := cmd.ResolveCommandTarget(command); err == nil && !resolved.Local {
		serverUrl = resolved.URL
	}
	fmt.Printf("Issued %s for %s. Only its hash is stored, so this is the only time\n", token.ID, token.Username)
	fmt.Printf("it is shown.\n\n")
	fmt.Printf("  %s\n\n", secret)
	fmt.Printf("Use it from another machine by saving it as a profile:\n\n")
	fmt.Printf("  teanode auth login --url %s --token -\n\n", serverUrl)
	fmt.Printf("and paste it at the prompt, so it stays out of the shell history. Or, in\n")
	fmt.Printf("a script, set TEANODE_URL and TEANODE_TOKEN.\n")
	return nil
}

func runTokenList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	tokens, err := client.ListTokens(ctx, connection, command.String("user"), command.Bool("revoked"))
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(tokens)
	}
	if len(tokens) == 0 {
		fmt.Println("no tokens; issue one with 'teanode token create <name>'")
		return nil
	}

	rows := make([][]string, 0, len(tokens))
	for _, token := range tokens {
		state := "enabled"
		switch {
		case token.Revoked != nil:
			state = "revoked"
		case token.Expires != nil && token.Expires.Before(time.Now()):
			state = "expired"
		}
		rows = append(rows, []string{
			token.ID, token.Name, token.Username, cmd.FormatTime(&token.Created),
			cmd.FormatTime(token.Expires), cmd.FormatTime(token.LastUsed), token.LastUsedIP, state,
		})
	}
	return cmd.PrintTable([]string{"ID", "NAME", "ACTS AS", "CREATED", "EXPIRES", "LAST USED", "FROM", "STATE"}, rows)
}

func runTokenUpdate(ctx context.Context, command *cli.Command) error {
	id := command.Args().First()
	if id == "" {
		return cmd.Usage("which token? usage: teanode token update <id> --name <name> --lifetime 90d")
	}
	name, lifetime := command.String("name"), command.String("lifetime")
	if name == "" && lifetime == "" {
		return cmd.Usage("what to change? give --name, --lifetime, or both")
	}

	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	username, err := tokenOwner(ctx, command, connection)
	if err != nil {
		return err
	}
	token, err := client.UpdateToken(ctx, connection, id, username, name, lifetime)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "token "+id+" belonging to this account")
	}
	if command.Bool("json") {
		return cmd.PrintJSON(token)
	}
	fmt.Printf("%s is now %q, expiring %s\n", token.ID, token.Name, cmd.FormatTime(token.Expires))
	return nil
}

func runTokenRevoke(ctx context.Context, command *cli.Command) error {
	id := command.Args().First()
	if id == "" {
		return cmd.Usage("which token? usage: teanode token revoke <id>")
	}

	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	username, err := tokenOwner(ctx, command, connection)
	if err != nil {
		return err
	}
	if err := client.DeleteToken(ctx, connection, id, username); err != nil {
		return cmd.DescribeNotFound(command, err, "token "+id+" belonging to this account")
	}
	fmt.Printf("revoked %s\n", id)
	return nil
}

// tokenOwner works out which account a new token should belong to.
//
// The dashboard and a client already holding a token both act as somebody, and
// that is the answer. On the server's own console the caller is not an account
// at all, so --user is required — unless there is exactly one account, which
// is the common case and leaves nothing to guess.
func tokenOwner(ctx context.Context, command *cli.Command, connection *client.Client) (string, error) {
	if username := command.String("user"); username != "" {
		return username, nil
	}

	current, err := client.GetCurrentUser(ctx, connection)
	if err != nil {
		return "", cmd.Describe(command, err)
	}
	if current != nil {
		return current.Username, nil
	}

	users, err := client.ListUsers(ctx, connection)
	if err != nil {
		return "", err
	}
	switch len(users) {
	case 0:
		return "", fmt.Errorf("a token belongs to an account, and this server has none yet; " +
			"create one with 'teanode user add <username>', or open the dashboard")
	case 1:
		return users[0].Username, nil
	default:
		names := make([]string, 0, len(users))
		for _, user := range users {
			names = append(names, user.Username)
		}
		return "", cmd.Usage(fmt.Sprintf("which account should hold it? pass --user with one of: %s",
			strings.Join(names, ", ")))
	}
}
