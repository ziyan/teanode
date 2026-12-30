package memoryjobs

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

// The page keeps the night's tiers (the person's chat, their journal, then
// a coding agent's sessions) and groups by source only inside a tier, so
// sessions that interleave newest first are batched together without being
// read ahead of the person's own material.
func TestADigestPageKeepsItsTiersAndGroupsBySourceInsideOne(test *testing.T) {
	test.Parallel()
	unit := func(externalId, sourceId string, kind models.AgentDocumentKind, participants ...any) *models.AgentDocument {
		return &models.AgentDocument{
			ExternalID: externalId, SourceID: sourceId, Kind: kind,
			Metadata: map[string]any{"participants": participants},
		}
	}
	waiting := []*models.AgentDocument{
		unit("session-b1", "source-b", models.DocumentChat, "Coding Agent"),
		unit("session-a1", "source-a", models.DocumentChat, "Coding Agent"),
		unit("journal", "source-b", models.DocumentJournal),
		unit("session-b2", "source-b", models.DocumentChat, "Coding Agent"),
		unit("session-a2", "source-a", models.DocumentChat, "Coding Agent"),
		unit("with-the-person", "source-b", models.DocumentChat, "fixture-person", "someone else"),
	}
	sortDigestPage(waiting, []string{"fixture-person"})
	var order []string
	for _, document := range waiting {
		order = append(order, document.ExternalID)
	}
	if want := "with-the-person journal session-a1 session-a2 session-b1 session-b2"; strings.Join(order, " ") != want {
		test.Fatalf("page order %v, want %s", order, want)
	}
}
