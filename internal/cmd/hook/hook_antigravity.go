package hook

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Antigravity sends the last user input again on every model invocation.
func readAntigravityEvent(input io.Reader) (*hookEvent, error) {
	var payload struct {
		ConversationID string   `json:"conversationId"`
		HookEventName  string   `json:"hookEventName"`
		WorkspacePaths []string `json:"workspacePaths"`
		Directory      string   `json:"cwd"`
		LastUserInput  string   `json:"lastUserInput"`
	}
	if err := json.NewDecoder(input).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Directory == "" && len(payload.WorkspacePaths) > 0 {
		payload.Directory = payload.WorkspacePaths[0]
	}
	if payload.Directory == "" || payload.ConversationID == "" {
		return nil, nil
	}
	event := &hookEvent{SessionID: payload.ConversationID, HookEventName: payload.HookEventName, Directory: payload.Directory, isAntigravity: true}
	switch event.HookEventName {
	case "SessionStart":
	case "PreInvocation":
		event.Prompt = payload.LastUserInput
		if strings.TrimSpace(event.Prompt) == "" {
			return nil, nil
		}
	default:
		return nil, nil
	}
	return event, nil
}

func antigravityPromptKey(prompt string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(prompt)))
}

func writeAntigravityContext(output io.Writer, text string) error {
	step := map[string]any{"systemMessage": map[string]string{"systemMessage": text}}
	return json.NewEncoder(output).Encode(map[string]any{"injectSteps": []any{step}})
}

// Native hook definitions are named at the top level, with flat handler lists.
func editAntigravityHooks(file, hookCommand string) error {
	return editSettingsFile(file, func(settings map[string]any) {
		const name = "teanode-memory"
		definition, _ := settings[name].(map[string]any)
		if definition == nil {
			definition = map[string]any{}
		}
		for eventName, timeoutSeconds := range map[string]int{"SessionStart": 30, "PreInvocation": 15} {
			handlers, _ := definition[eventName].([]any)
			handlers = slices.DeleteFunc(handlers, func(handler any) bool {
				fields, _ := handler.(map[string]any)
				command, _ := fields["command"].(string)
				return isTeaNodeHook(command, "antigravity")
			})
			if hookCommand != "" {
				handlers = append(handlers, map[string]any{"type": "command", "command": hookCommand, "timeout": timeoutSeconds})
			}
			if len(handlers) == 0 {
				delete(definition, eventName)
			} else {
				definition[eventName] = handlers
			}
		}
		if len(definition) == 0 {
			delete(settings, name)
		} else {
			settings[name] = definition
		}
	})
}
