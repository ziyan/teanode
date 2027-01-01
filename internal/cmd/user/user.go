// Package user manages accounts, preferences and avatars.
package user

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// NewCommand builds "teanode user", for the accounts that administer this
// server. Normally the first account is created in the browser on first run;
// these exist for when a browser is not an option.
//
// Everything here goes through the running server. A server that will not
// start, or that nobody can log into, is what "teanode-server user" is for:
// it edits the stored configuration directly.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "user",
		Usage: "manage the accounts that administer this server",
		Commands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "list the accounts",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runUserList,
			},
			{
				Name:      "create",
				Aliases:   []string{"add"},
				Usage:     "add an account, prompting for its password",
				ArgsUsage: "<username>",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "email",
						Usage: "address that receives notifications, such as a domain whose DNS records have stopped resolving",
					},
					&cli.BoolFlag{
						Name:  "stdin",
						Usage: "read the password from standard input instead of prompting",
					},
					&cli.StringSliceFlag{
						Name:  "circle",
						Usage: "put the new account in this circle, by the identifier 'teanode circle list' prints; repeat for several",
					},
				},
				Description: "With --circle the account is also put in each circle at once, as a member and\n" +
					"with no invitation to accept: 'teanode circle add' for an account that was just\n" +
					"made. The person can sign in with the username and the password, and change the\n" +
					"password themselves.",
				Action: runUserCreate,
			},
			{
				Name:      "update",
				Usage:     "change an account's name, address, pronoun, units, or the username it signs in with",
				ArgsUsage: "<username>",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "name",
						Usage: "what to call this person; empty clears it",
					},
					&cli.StringFlag{
						Name:  "email",
						Usage: "address that receives notifications; empty clears it",
					},
					&cli.StringFlag{
						Name:  "pronoun",
						Usage: "how you are described: he, she, they or none; your own account only. The people who share a circle with you see it, as they see your name; it words what you are to them (a son rather than a child) and how your agent speaks of you",
					},
					&cli.StringFlag{
						Name:  "units",
						Usage: "the units you read measurements in: automatic (from your language and region), metric (°C, km, kg) or us (°F, miles, pounds); your own account only unless you manage accounts",
					},
					&cli.StringFlag{
						Name:  "rename",
						Usage: "the username to sign in with from now on; sessions and tokens move with the account",
					},
					cmd.JSONFlag(),
				},
				Action: runUserUpdate,
			},
			{
				Name:      "password",
				Usage:     "set an account's password",
				ArgsUsage: "<username>",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:  "stdin",
						Usage: "read the password from standard input instead of prompting",
					},
				},
				Action: runUserPassword,
			},
			{
				Name:  "avatar",
				Usage: "set or remove a person's picture",
				Commands: []*cli.Command{
					{
						Name:      "set",
						Usage:     "use a PNG or JPEG as the picture of the signed-in account",
						ArgsUsage: "<file>",
						Flags:     append([]cli.Flag{avatarUserFlag()}, cmd.JSONFlag()),
						Action:    runUserAvatarSet,
					},
					{
						Name:   "remove",
						Usage:  "take the picture away, so the account is shown as its initial",
						Flags:  append([]cli.Flag{avatarUserFlag()}, cmd.JSONFlag()),
						Action: runUserAvatarRemove,
					},
				},
			},
			newUserAiConsentCommand(),
			{
				Name:      "delete",
				Aliases:   []string{"remove"},
				Usage:     "remove an account, along with the API tokens issued to it",
				ArgsUsage: "<username>",
				Flags:     []cli.Flag{cmd.ForceFlag()},
				Action:    runUserDelete,
			},
			{
				Name:  "reset",
				Usage: "remove every account, so the server asks for a new one on next visit",
				Description: "Leaves the server unclaimed: the next person to open the dashboard is\n" +
					"asked to create an account. Useful for trying the first-run flow. Anyone\n" +
					"who can reach the dashboard can claim it until somebody does, so do not\n" +
					"leave it in that state.",
				Flags:  []cli.Flag{cmd.ForceFlag()},
				Action: runUserReset,
			},
		},
	}
}

func runUserList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	users, err := client.ListUsers(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(users)
	}
	if len(users) == 0 {
		fmt.Println("no accounts; this server has not been claimed yet, and the next")
		fmt.Println("person to open the dashboard will be asked to create one")
		return nil
	}

	rows := make([][]string, 0, len(users))
	for _, user := range users {
		rows = append(rows, []string{user.Username, user.Name, user.Email})
	}
	return cmd.PrintTable([]string{"USERNAME", "NAME", "EMAIL"}, rows)
}

func runUserCreate(ctx context.Context, command *cli.Command) error {
	username := command.Args().First()
	if username == "" {
		return cmd.Usage("which username? usage: teanode user create <username>")
	}
	password, err := cmd.ReadPassword(command.Bool("stdin"))
	if err != nil {
		return err
	}

	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if _, err := client.CreateUser(ctx, connection, username, password, command.String("email")); err != nil {
		return cmd.Describe(command, err)
	}
	fmt.Printf("added %s\n", username)

	// The account exists now whatever happens next, so a circle that cannot
	// take it is reported with the command that finishes the job, and the
	// others are still tried.
	var refused []string
	for _, circleId := range command.StringSlice("circle") {
		circle, err := client.AddCircleMember(ctx, connection, circleId, username, string(models.MemberRoleMember))
		if err != nil {
			refused = append(refused, fmt.Sprintf("circle %s: %s (try: teanode circle add %s %s)", circleId, errorprefix.ForPerson(err), circleId, username))
			continue
		}
		fmt.Printf("put %s in %s\n", username, cmd.CircleDescription(circle))
	}
	if len(refused) > 0 {
		return fmt.Errorf("%s was added, but not to every circle:\n  %s", username, strings.Join(refused, "\n  "))
	}
	return nil
}

func runUserPassword(ctx context.Context, command *cli.Command) error {
	username := command.Args().First()
	if username == "" {
		return cmd.Usage("which username? usage: teanode user password <username>")
	}
	password, err := cmd.ReadPassword(command.Bool("stdin"))
	if err != nil {
		return err
	}

	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if _, err := client.SetUserPassword(ctx, connection, username, password); err != nil {
		return cmd.DescribeNotFound(command, err, "account called "+username)
	}
	fmt.Printf("changed the password for %s\n", username)
	return nil
}

func runUserDelete(ctx context.Context, command *cli.Command) error {
	username := command.Args().First()
	if username == "" {
		return cmd.Usage("which username? usage: teanode user delete <username>")
	}

	if err := cmd.Confirm(command, fmt.Sprintf("This removes the account %s and revokes every API token issued to it.", username)); err != nil {
		return err
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.DeleteUser(ctx, connection, username); err != nil {
		return cmd.DescribeNotFound(command, err, "account called "+username)
	}
	fmt.Printf("removed %s\n", username)

	remaining, err := client.ListUsers(ctx, connection)
	if err == nil && len(remaining) == 0 {
		fmt.Println("\nThat was the last account. The server is now unclaimed: the next person")
		fmt.Println("to open the dashboard will be asked to create one.")
	}
	return nil
}

func runUserReset(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	users, err := client.ListUsers(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if len(users) == 0 {
		fmt.Println("there are no accounts; the server is already unclaimed")
		return nil
	}
	if err := cmd.Confirm(command, fmt.Sprintf("This removes %d account(s) and leaves the server open for anyone who can\n"+
		"reach the dashboard to claim.", len(users))); err != nil {
		return err
	}
	for _, user := range users {
		if err := client.DeleteUser(ctx, connection, user.Username); err != nil {
			return err
		}
	}
	fmt.Printf("removed %d account(s)\n\n", len(users))
	fmt.Println("Open the dashboard to create a new one. A running server picks this up")
	fmt.Println("without a restart.")
	return nil
}

func runUserUpdate(ctx context.Context, command *cli.Command) error {
	username := command.Args().First()
	if username == "" {
		return cmd.Usage("which username? usage: teanode user update <username> [--name ...] [--email ...] [--pronoun he|she|they|none] [--units automatic|metric|us] [--rename ...]")
	}
	parameters := &client.UserParameters{}
	if command.IsSet("name") {
		value := command.String("name")
		parameters.Name = &value
	}
	if command.IsSet("email") {
		value := command.String("email")
		parameters.Email = &value
	}
	if command.IsSet("rename") {
		value := command.String("rename")
		parameters.NewUsername = &value
	}
	if command.IsSet("pronoun") {
		pronoun, err := pronounFlag(command.String("pronoun"))
		if err != nil {
			return err
		}
		parameters.Pronoun = &pronoun
	}
	if command.IsSet("units") {
		measurementSystem, err := unitsFlag(command.String("units"))
		if err != nil {
			return err
		}
		parameters.MeasurementSystem = &measurementSystem
	}
	if *parameters == (client.UserParameters{}) {
		return fmt.Errorf("nothing to change; pass --name, --email, --pronoun, --units or --rename")
	}

	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	user, err := client.UpdateUser(ctx, connection, username, parameters)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "account called "+username)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(user)
	}
	fmt.Printf("changed %s\n", user.Username)
	return nil
}

// pronounFlag reads --pronoun: he, she or they, or none to say nothing,
// which clears it. The server takes the empty word for none.
func pronounFlag(value string) (string, error) {
	switch pronoun := strings.ToLower(strings.TrimSpace(value)); pronoun {
	case "he", "she", "they":
		return pronoun, nil
	case "none":
		return "", nil
	}
	return "", cmd.Usage("--pronoun is he, she, they or none")
}

// unitsFlag reads --units: metric or us, or automatic to follow the language
// and region, which the server stores as the empty word.
func unitsFlag(value string) (string, error) {
	switch measurementSystem := strings.ToLower(strings.TrimSpace(value)); measurementSystem {
	case models.MeasurementSystemMetric, models.MeasurementSystemUS:
		return measurementSystem, nil
	case "automatic":
		return models.MeasurementSystemAutomatic, nil
	}
	return "", cmd.Usage("--units is automatic, metric or us")
}

func avatarUserFlag() cli.Flag {
	return &cli.StringFlag{
		Name:  "user",
		Usage: "the account to change, by username, when it is not your own; needs user:manage",
	}
}

func runUserAvatarSet(ctx context.Context, command *cli.Command) error {
	path := command.Args().First()
	if path == "" {
		return cmd.Usage("which file? usage: teanode user avatar set <file>")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, err)
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	user, err := client.SetUserAvatar(ctx, connection, command.String("user"), content)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(user)
	}
	fmt.Printf("set the picture of %s\n", user.Username)
	return nil
}

func runUserAvatarRemove(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	user, err := client.RemoveUserAvatar(ctx, connection, command.String("user"))
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(user)
	}
	fmt.Printf("removed the picture of %s\n", user.Username)
	return nil
}
