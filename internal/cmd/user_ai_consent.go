package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// newUserAIConsentCommand is "teanode user ai-consent": whether the
// signed-in person agreed that their assistant may send what it works with to
// the AI provider this server uses, and the two ways to change that.
func newUserAIConsentCommand() *cli.Command {
	return &cli.Command{
		Name:  "ai-consent",
		Usage: "see, give or take back your agreement to send your data to the assistant's AI provider",
		Description: "Your assistant sends what you type, what you attach and what it reads for a\n" +
			"request (mail, calendar, contacts, notes, documents, photos, finance,\n" +
			"location visits, health records, recordings) to the AI providers this\n" +
			"server's operator set up. Nothing is sent for ads. Until you allow it,\n" +
			"nothing of yours is sent: turns are refused and background work waits.",
		Flags:  []cli.Flag{JSONFlag()},
		Action: runUserAIConsentShow,
		Commands: []*cli.Command{
			{
				Name:   "show",
				Usage:  "say whether you agreed, when, and which providers the server uses",
				Flags:  []cli.Flag{JSONFlag()},
				Action: runUserAIConsentShow,
			},
			{
				Name:   "allow",
				Usage:  "agree; refused to a command your agent runs, which is never your word",
				Flags:  []cli.Flag{JSONFlag()},
				Action: runUserAIConsentAllow,
			},
			{
				Name:   "withdraw",
				Usage:  "take the agreement back, which also turns your agent off",
				Flags:  []cli.Flag{JSONFlag()},
				Action: runUserAIConsentWithdraw,
			},
		},
	}
}

func runUserAIConsentShow(ctx context.Context, command *cli.Command) error {
	connection, err := openClient(command)
	if err != nil {
		return err
	}
	consent, err := client.ReadAIConsent(ctx, connection)
	if err != nil {
		return describeError(command, err)
	}
	return printAIConsent(command, consent)
}

func runUserAIConsentAllow(ctx context.Context, command *cli.Command) error {
	connection, err := openClient(command)
	if err != nil {
		return err
	}
	consent, err := client.GiveAIConsent(ctx, connection)
	if err != nil {
		return describeError(command, err)
	}
	return printAIConsent(command, consent)
}

func runUserAIConsentWithdraw(ctx context.Context, command *cli.Command) error {
	connection, err := openClient(command)
	if err != nil {
		return err
	}
	consent, err := client.WithdrawAIConsent(ctx, connection)
	if err != nil {
		return describeError(command, err)
	}
	return printAIConsent(command, consent)
}

func printAIConsent(command *cli.Command, consent *client.AIConsent) error {
	if command.Bool("json") {
		return PrintJSON(consent)
	}
	if len(consent.Providers) == 0 {
		fmt.Println("this server uses no AI service, so nothing of yours is sent and nothing is asked")
		return nil
	}
	switch {
	case consent.IsConsentGiven && !consent.IsConsentNeeded && consent.ConsentedAt != nil:
		fmt.Printf("you agreed on %s that your assistant may send your data to:\n", consent.ConsentedAt.Local().Format("2006-01-02 15:04"))
	case consent.IsConsentGiven:
		fmt.Println("you agreed earlier, but this server now uses a service you have not agreed to, so nothing is sent until you agree again to:")
	default:
		fmt.Println("you have not agreed, so nothing of yours is sent to:")
	}
	for _, provider := range consent.Providers {
		line := "  " + aiProviderName(provider) + ": " + strings.Join(provider.UsedFor, ", ")
		if provider.IsNew && consent.IsConsentGiven {
			line += " (new)"
		}
		if provider.PrivacyURL != "" {
			line += "  " + provider.PrivacyURL
		}
		fmt.Println(line)
	}
	if consent.IsConsentNeeded {
		fmt.Println("allow it with: teanode user ai-consent allow")
	}
	return nil
}

// aiProviderName is a service as a line names it: a self-hosted model is said
// to be one.
func aiProviderName(provider *client.AIConsentProvider) string {
	if provider.IsSelfHosted {
		return "a self-hosted model (" + provider.ProviderName + " compatible)"
	}
	return provider.ProviderName
}
