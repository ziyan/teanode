package cmd

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/models"
)

// "user ai-consent" shows the agreement, allows it and withdraws it through
// the three operations the dashboard and the apps call, and says where the
// data goes and that a self-hosted model is one.
func TestUserAIConsentShowsAllowsAndWithdraws(test *testing.T) {
	test.Parallel()

	answers := map[string]string{
		"ReadAIConsent":     `{"data":{"ReadAIConsent":{"isConsentGiven":false,"isConsentNeeded":true,"consentedAt":null,"providers":[{"providerName":"OpenAI","isSelfHosted":false,"usedFor":["conversation","background"],"privacyUrl":"https://openai.com/policies/privacy-policy"},{"providerName":"OpenAI","isSelfHosted":true,"usedFor":["embeddings"]}]}}}`,
		"GiveAIConsent":     `{"data":{"GiveAIConsent":{"isConsentGiven":true,"isConsentNeeded":false,"consentedAt":"2026-01-02T03:04:05Z","providers":[{"providerName":"Anthropic","isSelfHosted":false,"usedFor":["conversation"]}]}}}`,
		"WithdrawAIConsent": `{"data":{"WithdrawAIConsent":{"isConsentGiven":false,"isConsentNeeded":true,"consentedAt":null,"providers":[{"providerName":"Anthropic","isSelfHosted":false,"usedFor":["conversation"]}]}}}`,
	}
	for subcommand, operation := range map[string]string{"": "ReadAIConsent", "show": "ReadAIConsent", "allow": "GiveAIConsent", "withdraw": "WithdrawAIConsent"} {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			body := make([]byte, 4096)
			count, _ := request.Body.Read(body)
			response.Header().Set("Content-Type", "application/json")
			if answer, isKnown := answers[operation]; isKnown && strings.Contains(string(body[:count]), operation) {
				_, _ = response.Write([]byte(answer))
				return
			}
			response.WriteHeader(http.StatusBadRequest)
		}))
		command := &cli.Command{
			Name:     "fixture",
			Flags:    []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}},
			Commands: []*cli.Command{NewUserCommand()},
		}
		arguments := []string{"fixture", "user", "ai-consent"}
		if subcommand != "" {
			arguments = append(arguments, subcommand)
		}
		var err error
		output := captureStandardOutput(test, func() { err = command.Run(test.Context(), arguments) })
		server.Close()
		if err != nil {
			test.Fatalf("%v: %s", arguments, err)
		}
		switch operation {
		case "ReadAIConsent":
			if !strings.Contains(output, "you have not agreed") || !strings.Contains(output, "a self-hosted model (OpenAI compatible): embeddings") || !strings.Contains(output, "OpenAI: conversation, background  https://openai.com/policies/privacy-policy") || !strings.Contains(output, "teanode user ai-consent allow") {
				test.Errorf("%v printed %q", arguments, output)
			}
		case "GiveAIConsent":
			if !strings.Contains(output, "you agreed on 2026-01-0") || !strings.Contains(output, "Anthropic") {
				test.Errorf("%v printed %q", arguments, output)
			}
		case "WithdrawAIConsent":
			if !strings.Contains(output, "you have not agreed") || !strings.Contains(output, "Anthropic: conversation") {
				test.Errorf("%v printed %q", arguments, output)
			}
		}
	}
}

// What the command line does is what the API offers, under the same names:
// the three operations have the three subcommands.
func TestUserAIConsentParity(test *testing.T) {
	test.Parallel()

	operations := map[string]bool{}
	for _, kind := range []reflect.Type{reflect.TypeFor[apigraph.AIConsentQuery](), reflect.TypeFor[apigraph.AIConsentMutation]()} {
		for index := 0; index < kind.NumMethod(); index++ {
			operations[kind.Method(index).Name] = true
		}
	}
	// operation, then the subcommand of teanode user ai-consent that does it.
	table := map[string]string{"ReadAIConsent": "show", "GiveAIConsent": "allow", "WithdrawAIConsent": "withdraw"}
	subcommands := map[string]bool{}
	for _, subcommand := range NewUserCommand().Commands {
		if subcommand.Name == "ai-consent" {
			for _, leaf := range subcommand.Commands {
				subcommands[leaf.Name] = true
			}
		}
	}
	for operation, subcommand := range table {
		if !operations[operation] {
			test.Errorf("the API has no %s", operation)
		}
		if !subcommands[subcommand] {
			test.Errorf("teanode user ai-consent has no %s for %s", subcommand, operation)
		}
	}
	if len(operations) != len(table) || len(subcommands) != len(table) {
		test.Errorf("the API has %d operations and the command line %d subcommands, the table knows %d", len(operations), len(subcommands), len(table))
	}
	if !strings.Contains(describeErrorText(test, models.AIConsentRequiredToken+": x"), "teanode user ai-consent") {
		test.Error("a refused turn does not say where to agree")
	}
}

func describeErrorText(test *testing.T, message string) string {
	test.Helper()
	command := &cli.Command{Name: "fixture"}
	return describeError(command, &fixtureError{message}).Error()
}

type fixtureError struct{ message string }

func (self *fixtureError) Error() string { return self.message }
