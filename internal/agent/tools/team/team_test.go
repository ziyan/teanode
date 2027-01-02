package team

import (
	"encoding/json"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
)

func teamTool(t *testing.T) *tools.Tool {
	t.Helper()
	tool := tools.Build().Get("team")
	if tool == nil {
		t.Fatal("team is not registered")
	}
	return tool
}

func TestLookingIsARead(t *testing.T) {
	tool := teamTool(t)
	for arguments, risk := range map[string]tools.Risk{
		`{"action":"project","project":"KIT","why":true}`: tools.RiskRead,
		`{"action":"inbox"}`:                              tools.RiskWrite, `{"action":"inbox","all":true}`: tools.RiskRead, `{"action":"inbox","message_id":"report"}`: tools.RiskRead,
		`{"action":"fresh_start"}`: tools.RiskDestructive, `{"action":"apply_suggestion"}`: tools.RiskDestructive, `{"action":"ready"}`: tools.RiskWrite, `{"action":"dismiss_suggestion"}`: tools.RiskWrite,
		`{"action":"tell"}`:     tools.RiskWrite,
		`{"action":"overview"}`: tools.RiskRead, `{}`: tools.RiskRead, `{"action":"project","project":"KIT"}`: tools.RiskRead, `{"action":"answer"}`: tools.RiskWrite,
		`{"action":"delete_project"}`: tools.RiskDestructive, `not json`: tools.RiskWrite,
	} {
		if said := tool.RiskOf(json.RawMessage(arguments)); said != risk {
			t.Errorf("%s is %v, not %v", arguments, said, risk)
		}
	}
}

func TestOnlyTheSettingsGivenAreChanged(t *testing.T) {
	var asked arguments
	if err := json.Unmarshal([]byte(`{"lead_message_minutes":0,"questions_at_once":0,"lead":"","command_prompts_ask":true}`), &asked); err != nil {
		t.Fatal(err)
	}
	changes := asked.changes()
	if len(changes) != 4 || changes["leadMessageMinutes"] != 0 || changes["questionsShownMost"] != 0 || changes["leadPane"] != "" || changes["commandPromptPolicy"] != "ask" {
		t.Fatalf("zero and empty are said, the rest is not: %+v", changes)
	}
}
