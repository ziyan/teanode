package cmd

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/cmd/cmdtest"
)

// "user ai-consent" lists the services the server sends to through the one
// operation the phone apps call, says what each is used for, that a
// self-hosted model is one, and that each app asks on its own device. It
// captures standard output, so it is not parallel.
func TestUserAIConsentListsTheServices(test *testing.T) {
	answer := `{"data":{"ReadAIConsent":{"isConsentNeeded":true,"providers":[{"providerName":"OpenAI","isSelfHosted":false,"usedFor":["conversation","background"],"privacyUrl":"https://openai.com/policies/privacy-policy","providerKeys":["openai"]},{"providerName":"OpenAI","isSelfHosted":true,"usedFor":["embeddings"],"privacyUrl":"","providerKeys":["openai@localhost"]}]}}}`
	for _, subcommand := range []string{"", "show"} {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			body := make([]byte, 4096)
			count, _ := request.Body.Read(body)
			response.Header().Set("Content-Type", "application/json")
			if strings.Contains(string(body[:count]), "ReadAIConsent") {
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
		output := cmdtest.CaptureStandardOutput(test, func() { err = command.Run(test.Context(), arguments) })
		server.Close()
		if err != nil {
			test.Fatalf("%v: %s", arguments, err)
		}
		if !strings.Contains(output, "a self-hosted model (OpenAI compatible): embeddings") || !strings.Contains(output, "OpenAI: conversation, background  https://openai.com/policies/privacy-policy") || !strings.Contains(output, "each phone app asks once for each sign-in") {
			test.Errorf("%v printed %q", arguments, output)
		}
	}
}

// What the command line does is what the API offers, under the same names:
// the one operation has the one subcommand, and nothing changes anything.
func TestUserAIConsentParity(test *testing.T) {
	test.Parallel()

	operations := map[string]bool{}
	kind := reflect.TypeFor[apigraph.AIConsentQuery]()
	for index := 0; index < kind.NumMethod(); index++ {
		operations[kind.Method(index).Name] = true
	}
	subcommands := map[string]bool{}
	for _, subcommand := range NewUserCommand().Commands {
		if subcommand.Name == "ai-consent" {
			for _, leaf := range subcommand.Commands {
				subcommands[leaf.Name] = true
			}
		}
	}
	if !operations["ReadAIConsent"] || len(operations) != 1 {
		test.Errorf("the API offers %v", operations)
	}
	if !subcommands["show"] || len(subcommands) != 1 {
		test.Errorf("teanode user ai-consent has %v", subcommands)
	}
}
