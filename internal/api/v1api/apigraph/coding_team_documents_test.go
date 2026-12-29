package apigraph

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

// The client and the dashboard write their documents by hand; each is read
// from where it is written and validated against the schema.
func TestEveryCodingTeamDocumentIsValidAgainstTheSchema(t *testing.T) {
	world := newAvatarWorld(t)
	documents := map[string]string{}
	for name, document := range client.CodingTeamDocuments {
		documents["client "+name] = document
	}
	const dashboard = "../../../../web/src/components/codingTeam.tsx"
	dashboardCount := 0
	for name, document := range backtickDocuments(t, dashboard) {
		if strings.Contains(document, "Coding") {
			documents["dashboard "+name] = document
			dashboardCount++
		}
	}
	if dashboardCount < 11 {
		t.Errorf("only %d documents were found in %s", dashboardCount, dashboard)
	}
	for name, document := range documents {
		if _, rejected := world.graph.prepareGraphRequest(&graphRequest{Query: document}); rejected != nil {
			t.Errorf("%s is refused by the schema: %v\n%s", name, rejected.Errors[0].Message, document)
		}
	}
}
