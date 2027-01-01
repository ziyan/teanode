package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

func TestCalendarRequestSchemaSupportsLegacyAndIdentifiedSave(test *testing.T) {
	test.Parallel()
	resolver := &graph{schema: buildSchemaForValidation(test)}
	for _, document := range []string{
		client.DocumentSaveCalendarEvent,
		client.DocumentSaveCalendarEventWithRequest,
		client.DocumentGetCalendarRequest,
		`mutation ($requestId: String!, $calendarId: String!, $proposalItemId: String, $proposalIndex: Int, $expectedProposal: String) {
 SaveCalendarEvent(requestId: $requestId, calendarId: $calendarId, proposalItemId: $proposalItemId, proposalIndex: $proposalIndex, expectedProposal: $expectedProposal) { id }
 }`,
		`mutation ($requestId: String!) { CancelCalendarRequest(requestId: $requestId) { requestId isMissing } }`,
		client.DocumentDeleteCalendarEvent,
		client.DocumentDeleteCalendarEventWithRequest,
	} {
		if _, rejected := resolver.prepareGraphRequest(&graphRequest{Query: document}); rejected != nil {
			test.Fatalf("schema rejected request: %+v", rejected)
		}
	}
}
