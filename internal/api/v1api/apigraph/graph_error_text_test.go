package apigraph

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type graphTextError string

func (self graphTextError) Error() string { return string(self) }

func TestGraphErrorKeepsTheDisplayedText(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		sourceErr  error
		personText string
	}{
		{"relay error", computer.ErrKnownMissing, computer.KnownMissingWireText},
		{"new leaf error", graphTextError("commands: cannot save"), "cannot save"},
		{"existing database text", graphTextError("db: not found"), "db: not found"},
		{"existing API text", graphTextError("api: not found"), "api: not found"},
		{"new graph error", errorprefix.New("apigraph: GraphQL document exceeds maximum size"), "GraphQL document exceeds maximum size"},
		{"existing graph error", graphTextError("apigraph: token expired"), "apigraph: token expired"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			located := graphql.NewLocatedError(testCase.sourceErr, nil)
			result := &graphql.Result{Errors: gqlerrors.FormatErrors(located)}
			response := httptest.NewRecorder()
			WriteGraphResult(response, result, nil)
			var answer struct {
				Errors []struct {
					Message string `json:"message"`
				} `json:"errors"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
				t.Fatal(err)
			}
			if len(answer.Errors) != 1 || answer.Errors[0].Message != testCase.personText {
				t.Fatalf("GraphQL error text changed: %+v", answer.Errors)
			}
		})
	}
}
