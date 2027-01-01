package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd/cmdtest"
)

// "user update --pronoun" sends he, she or they, and none sends the empty
// word that clears it; anything else is refused before the server is asked.
func TestUserUpdatePronoun(test *testing.T) {
	for given, wanted := range map[string]string{"she": "she", "He": "he", "they": "they", "none": ""} {
		var sent map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
			var document struct {
				Query     string         `json:"query"`
				Variables map[string]any `json:"variables"`
			}
			_ = json.NewDecoder(request.Body).Decode(&document)
			response.Header().Set("Content-Type", "application/json")
			switch {
			case strings.Contains(document.Query, "GetCurrentUser"):
				_, _ = response.Write([]byte(`{"data":{"GetCurrentUser":{"id":"u-robin","username":"robin"}}}`))
			case strings.Contains(document.Query, "UpdateUser"):
				sent = document.Variables
				_, _ = response.Write([]byte(`{"data":{"UpdateUser":{"id":"u-robin","username":"robin"}}}`))
			default:
				response.WriteHeader(http.StatusBadRequest)
			}
		}))
		command := &cli.Command{
			Name:     "fixture",
			Flags:    []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}},
			Commands: []*cli.Command{NewUserCommand()},
		}
		var err error
		output := cmdtest.CaptureStandardOutput(test, func() {
			err = command.Run(test.Context(), []string{"fixture", "user", "update", "robin", "--pronoun", given})
		})
		server.Close()
		if err != nil {
			test.Fatal(err)
		}
		if pronoun, isSent := sent["pronoun"]; !isSent || pronoun != wanted || sent["userId"] != "u-robin" {
			test.Errorf("--pronoun %s sent %v", given, sent)
		}
		if output != "changed robin\n" {
			test.Errorf("it printed %q", output)
		}
	}

	if _, err := pronounFlag("hers"); err == nil || !strings.Contains(err.Error(), "he, she, they or none") {
		test.Errorf("hers was not refused: %v", err)
	}
}
