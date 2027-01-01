package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
)

// newUserAIConsentCommand is "teanode user ai-consent": the AI services this
// server sends to. It only reads: the server keeps no agreement, and each
// phone app asks once on its own device.
func newUserAiConsentCommand() *cli.Command {
	return &cli.Command{
		Name:  "ai-consent",
		Usage: "see which AI services your assistant sends your data to",
		Description: "Your assistant sends what you type, what you attach and what it reads for a\n" +
			"request (mail, calendar, contacts, notes, documents, photos, finance,\n" +
			"location visits, health records, recordings) to the AI services this\n" +
			"server's operator set up. Nothing is sent for ads. The server keeps no\n" +
			"agreement: the phone apps ask once for each sign-in.",
		Flags:  []cli.Flag{cmd.JSONFlag()},
		Action: runUserAiConsentShow,
		Commands: []*cli.Command{
			{
				Name:   "show",
				Usage:  "list the AI services the server uses and what for",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runUserAiConsentShow,
			},
		},
	}
}

func runUserAiConsentShow(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	consent, err := client.ReadAIConsent(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	return printAiConsent(command, consent)
}

func printAiConsent(command *cli.Command, consent *client.AIConsent) error {
	if command.Bool("json") {
		return cmd.PrintJSON(consent)
	}
	if len(consent.Providers) == 0 {
		fmt.Println("this server uses no AI service, so nothing of yours is sent and nothing is asked")
		return nil
	}
	fmt.Println("your assistant sends your data to:")
	for _, provider := range consent.Providers {
		line := "  " + aiProviderName(provider) + ": " + strings.Join(provider.UsedFor, ", ")
		if provider.PrivacyURL != "" {
			line += "  " + provider.PrivacyURL
		}
		fmt.Println(line)
	}
	fmt.Println("the server keeps no agreement: each phone app asks once for each sign-in")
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
