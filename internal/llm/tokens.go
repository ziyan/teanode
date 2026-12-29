package llm

import "unicode"

// EstimateTokens guesses how many tokens a text costs, for budgeting a
// prompt against a context window before sending it. It is not a tokenizer,
// and costs nothing: five plain letters or spaces to a token, three quarters
// of a token for a digit, a mark or a line break, half for a letter with an
// accent or of another alphabet, and one and a half for a CJK character.
//
// Letters and marks are counted apart because most of what an agent reads is
// the answers of tools. Four characters a token, right for prose, made them a
// quarter smaller than the provider counted.
func EstimateTokens(text string) int {
	letters, foreign, marks, wide := 0, 0, 0, 0
	for _, character := range text {
		switch {
		case character >= 0x2E80:
			wide++
		case character == ' ', 'a' <= character && character <= 'z', 'A' <= character && character <= 'Z':
			letters++
		case character >= 0x80 && unicode.IsLetter(character):
			foreign++
		default:
			marks++
		}
	}
	return (letters*4 + marks*15 + foreign*10 + wide*30 + 19) / 20
}

// EstimateMessagesTokens sums the estimate over a conversation, charging a
// few tokens per message for the framing every API adds.
func EstimateMessagesTokens(messages []ChatMessage) int {
	total := 0
	for _, message := range messages {
		total += 4 + EstimateTokens(message.Text())
		for _, call := range message.ToolCalls {
			total += 8 + EstimateTokens(call.Name) + EstimateTokens(call.Arguments)
		}
		for _, part := range message.Parts {
			if part.Type == "image" {
				total += 1000
			}
		}
	}
	return total
}

// EstimateToolsTokens sums the estimate over tool definitions, which are
// sent with every round and are the bulk of a large catalog.
func EstimateToolsTokens(tools []ToolDefinition) int {
	total := 0
	for _, tool := range tools {
		total += 12 + EstimateTokens(tool.Name) + EstimateTokens(tool.Description) + estimateSchemaTokens(tool.Parameters)
	}
	return total
}

func estimateSchemaTokens(schema map[string]any) int {
	total := 0
	for key, value := range schema {
		total += EstimateTokens(key) + 2
		switch typed := value.(type) {
		case string:
			total += EstimateTokens(typed)
		case map[string]any:
			total += estimateSchemaTokens(typed)
		case []any:
			for _, item := range typed {
				if nested, ok := item.(map[string]any); ok {
					total += estimateSchemaTokens(nested)
				} else if text, ok := item.(string); ok {
					total += EstimateTokens(text)
				}
			}
		case []string:
			for _, item := range typed {
				total += EstimateTokens(item)
			}
		}
	}
	return total
}
