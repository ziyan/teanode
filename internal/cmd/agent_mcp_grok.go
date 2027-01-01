package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Grok reserves double underscores. Escape the prefix itself so even a tool
// already named like another tool's alias keeps its own address.
const grokToolPrefix = "tn-"

func grokToolName(name string) string {
	if strings.Contains(name, "__") || strings.HasPrefix(name, grokToolPrefix) {
		return grokToolPrefix + strings.ReplaceAll(name, "_", "_u")
	}
	return name
}

func originalToolName(alias string) string {
	encoded, ok := strings.CutPrefix(alias, grokToolPrefix)
	if !ok {
		return alias
	}
	name := strings.ReplaceAll(encoded, "_u", "_")
	if grokToolName(name) != alias {
		return alias
	}
	return name
}

// Only the names on the stdio connection change. Keep extension fields and
// numeric arguments intact, including integers larger than a float can hold.
func renameGrokTools(encoded []byte, isCatalog bool) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var envelope map[string]any
	if err := decoder.Decode(&envelope); err != nil {
		return encoded, nil
	}
	if isCatalog {
		result, _ := envelope["result"].(map[string]any)
		tools, _ := result["tools"].([]any)
		if len(tools) == 0 {
			return encoded, nil
		}
		for _, entry := range tools {
			tool, _ := entry.(map[string]any)
			if name, ok := tool["name"].(string); ok {
				tool["name"] = grokToolName(name)
			}
		}
	} else {
		parameters, _ := envelope["params"].(map[string]any)
		name, _ := parameters["name"].(string)
		if !strings.HasPrefix(name, grokToolPrefix) {
			return encoded, nil
		}
		parameters["name"] = originalToolName(name)
	}
	return json.Marshal(envelope)
}
