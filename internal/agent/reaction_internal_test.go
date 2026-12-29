package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
)

func TestOnlyChangedReactionsFollowTheHistory(t *testing.T) {
	t.Parallel()
	stored := []*models.AgentMessage{
		{ID: "m1", Role: "user", Content: "thanks, that fixed it", Reactions: []models.AgentMessageReaction{{Emoji: "🙏", ReactorKind: models.ReactorAgent}}},
		{ID: "m2", Role: "assistant", Content: "Glad it worked.", Reactions: []models.AgentMessageReaction{{Emoji: "👍", ReactorKind: models.ReactorPerson}}},
		{ID: "m3", Role: "user", Content: "one more thing"},
		{ID: "m4", Role: "assistant", Content: "Go on.", Reactions: []models.AgentMessageReaction{
			{Emoji: "❤️", ReactorKind: models.ReactorPerson}, {Emoji: "🎉", ReactorKind: models.ReactorAgent},
		}},
	}
	history := historyOf(stored, "")
	if len(history) != 4 {
		t.Fatalf("four messages: %+v", history)
	}
	for index, message := range history {
		if message.Content != stored[index].Content {
			t.Fatalf("reaction rewrote %q", message.Content)
		}
	}
	changes, news := changedReactions(stored, history)
	if len(changes) != 2 || !strings.Contains(news, "👍") || !strings.Contains(news, "Glad it worked.") || !strings.Contains(news, "❤️") || strings.Contains(news, "🎉") || strings.Contains(news, "🙏") {
		t.Fatalf("unexpected reaction news %q", news)
	}
	stored = append(stored, &models.AgentMessage{Usage: &models.AgentUsageNote{ReactionChanges: changes}})
	if _, news = changedReactions(stored, history); news != "" {
		t.Fatalf("repeated reaction %q", news)
	}
	stored[1].Reactions[0].Emoji = "🎉"
	stored[3].Reactions = nil
	changes, news = changedReactions(stored, history)
	if len(changes) != 2 || !strings.Contains(news, "changed 👍 to 🎉") || !strings.Contains(news, "removed ❤️") {
		t.Fatalf("missing changes %q", news)
	}
	stored = append(stored, &models.AgentMessage{Usage: &models.AgentUsageNote{ReactionChanges: changes}})
	if _, news = changedReactions(stored, history); news != "" {
		t.Fatalf("repeated changes %q", news)
	}
}

// Rebuild the follow-up from stored rows alone, as a new worker must.
func TestResponsesPrefixAfterHandoffAndRestart(t *testing.T) {
	t.Parallel()
	stored := []*models.AgentMessage{{ID: "first", Role: "user", Content: "Plan a trip."}}
	for index := 0; index < 10; index++ {
		callId := fmt.Sprintf("call_%d", index)
		name := "calendar"
		if index == 0 {
			name = thinkHarderToolName
		}
		stored = append(stored, &models.AgentMessage{Role: "assistant", ToolCalls: []models.AgentToolCall{{ID: callId, Name: name, Arguments: "{}"}}}, &models.AgentMessage{Role: "tool", ToolCallID: callId, Name: name, Content: strings.Repeat("available ", 100)})
	}
	encode := func(rows []*models.AgentMessage, isKeyed bool) []json.RawMessage {
		history := historyOf(rows, "")
		_, news := changedReactions(rows, history)
		messages := append([]llm.ChatMessage{{Role: llm.RoleSystem, Content: "Be brief."}}, history...)
		messages = append(messages, llm.ChatMessage{Role: llm.RoleSystem, Content: "Current context. " + news})
		request := &llm.ChatRequest{Model: "large", CacheKey: "conversation", Messages: messages, ReasoningEffort: "low", MaxTokens: 800}
		encoded, err := llm.EncodeResponses(request, isKeyed)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Input     []json.RawMessage `json:"input"`
			CacheKey  string            `json:"prompt_cache_key"`
			MaxTokens int               `json:"max_output_tokens"`
		}
		if err := json.Unmarshal(encoded, &body); err != nil {
			t.Fatal(err)
		}
		if body.CacheKey != request.CacheKey || (body.MaxTokens > 0) != isKeyed {
			t.Fatal("wrong endpoint or cache key")
		}
		return body.Input
	}
	persisted, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	var reloaded []*models.AgentMessage
	if err := json.Unmarshal(persisted, &reloaded); err != nil {
		t.Fatal(err)
	}
	reloaded[0].Reactions = []models.AgentMessageReaction{{ReactorKind: models.ReactorAgent, Emoji: "👀"}}
	reloaded = append(reloaded, &models.AgentMessage{ID: "reply", Role: "assistant", Content: "Take the train.", Reactions: []models.AgentMessageReaction{{ReactorKind: models.ReactorPerson, Emoji: "👍"}}}, &models.AgentMessage{ID: "next", Role: "user", Content: "When?"})
	for _, isKeyed := range []bool{false, true} {
		before, after := encode(stored, isKeyed), encode(reloaded, isKeyed)
		if len(before) != 23 || len(after) != 25 || !strings.Contains(string(after[24]), "👍") {
			t.Fatalf("missing prefix or reaction, lengths %d and %d", len(before), len(after))
		}
		for index, raw := range before[:len(before)-1] {
			if string(raw) != string(after[index]) {
				t.Errorf("keyed %t: input %d changed", isKeyed, index)
			}
		}
	}
}
