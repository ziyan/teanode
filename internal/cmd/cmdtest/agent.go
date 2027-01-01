package cmdtest

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// RunAgainst runs the agent command against a server and says what it
// printed.
func RunAgainst(test *testing.T, agentCommand *cli.Command, server *httptest.Server, arguments ...string) string {
	test.Helper()
	var written bytes.Buffer
	command := &cli.Command{
		Name: "fixture", Writer: &written,
		Flags:    []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}},
		Commands: []*cli.Command{agentCommand},
	}
	if err := command.Run(test.Context(), append([]string{"fixture", "agent"}, arguments...)); err != nil {
		test.Fatalf("%v: %s", arguments, errorprefix.ForPerson(err))
	}
	return written.String()
}
