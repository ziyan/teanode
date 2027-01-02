package client

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type projectReader struct {
	hasItems  bool
	documents []string
}

func (self *projectReader) Execute(_ context.Context, document string, _ map[string]any, response any) error {
	self.documents = append(self.documents, document)
	fields := ""
	if strings.Contains(document, "mergedItems") {
		if !self.hasItems {
			return errors.New(`Cannot query field "mergedItems" on type "ProjectActivity".`)
		}
		fields = `,"mergedItems":[{"itemLabel":"#9","itemTitle":"Repaint the gate","itemUrl":"https://example.org/pull/9","mergedAt":"2025-06-08T12:00:00Z"}]`
	}
	return json.Unmarshal([]byte(`{"GetCodingProject":{"teamProject":{"project":{}},"sinceAt":"2025-06-08T13:00:00Z",
    "activity":{"mergedAts":["2025-06-08T12:00:00Z"]`+fields+`}}}`), response)
}

func TestProjectActivityWithAndWithoutMergedItems(t *testing.T) {
	t.Parallel()
	for _, hasItems := range []bool{true, false} {
		reader := &projectReader{hasItems: hasItems}
		page, err := GetCodingProject(t.Context(), reader, "garden")
		if err != nil {
			t.Fatal(err)
		}
		if page.Activity == nil || len(page.Activity.MergedAts) != 1 || !strings.Contains(reader.documents[0], mergedItemFields) {
			t.Fatalf("missing activity: %+v", page)
		}
		if hasItems {
			if len(reader.documents) != 1 || !strings.Contains(CodingProjectText(page), "#9 Repaint the gate https://example.org/pull/9") {
				t.Fatalf("missing change: %s", CodingProjectText(page))
			}
		} else if len(reader.documents) != 2 || !strings.Contains(reader.documents[1], "mergedAts") || len(page.Activity.MergedItems) != 0 {
			t.Fatalf("older server: %v", reader.documents)
		}
	}
}

func TestTeamAccountTextNamesTheAgentWithoutAPlan(t *testing.T) {
	t.Parallel()
	for _, each := range []struct{ kind, plan, want string }{
		{"agy", "", "Antigravity"},
		{"grok", "SuperGrok", "Grok SuperGrok"},
		{"claude", "Max", "Claude Max"},
		{"codex", "", "Codex"},
	} {
		account := &TeamAccount{CodingAgentKind: each.kind, PlanName: each.plan, ComputerNames: []string{"orchard"}}
		if line := teamAccountText(account, time.Now()); !strings.HasPrefix(line, each.want+", on orchard;") {
			t.Errorf("%s account: %q", each.kind, line)
		}
	}
}

func TestCodingReportAndOverview(t *testing.T) {
	if response := CodingToldText(&CodingLeadMessage{ID: "report"}); !strings.Contains(response, "Keep working without waiting for an answer") {
		t.Fatal(response)
	}
	if strings.Contains(DocumentGetCodingTeam, "samples {") || strings.Contains(DocumentIsCodingLead, "GetCodingTeam") {
		t.Fatal("overview or lead hint asks for more than it needs")
	}
}

func TestCodingSuggestionDetails(t *testing.T) {
	reset := time.Now().Add(time.Hour)
	suggestion := &CodingSuggestion{SuggestionKind: "move", AccountLabel: "Cloud", TargetAccountLabel: "River", SessionNames: []string{"Seed"}, WaitingNames: []string{"Water"}, PausedNames: []string{"Pot"}, ResetsAt: &reset, ProjectedAt: &reset, TargetResetsAt: &reset, TargetProjectedPercent: 72, UsedPercent: 95, WorkingCount: 2, CPUUsedPercent: 42, DiskFreeGB: 10}
	compact := suggestionText(suggestion, false)
	for _, part := range []string{"Cloud", "River", "Seed", "Water", "Pot", "Resets", "72%"} {
		if !strings.Contains(compact, part) {
			t.Fatalf("missing %q: %s", part, compact)
		}
	}
	for _, part := range []string{"95%", "2 working", "42%"} {
		if strings.Contains(compact, part) || !strings.Contains(suggestionText(suggestion, true), part) {
			t.Fatalf("expected %q only behind Why", part)
		}
	}
	if ShortCommit("123456789abcdef") != "123456789" || ShortCommit("abc") != "abc" {
		t.Fatal("unexpected short commit")
	}
}
