package integrations

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
)

// Grok permits 256 characters. Keep aliases within the shorter function
// name budget even when qualified by the usual server name.
const grokAliasLength = 64 - len("teanode__")

var grokReserved = regexp.MustCompile(`^_+|_{2,}|[^A-Za-z0-9_-]+`)

// Each pipe has its own catalog. Reserve accepted names before allocating
// aliases so a literal hyphen and a replaced delimiter never share a tool.
type grokToolNames map[string]string

func (self grokToolNames) list(tools []any) {
	clear(self)
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		if name, ok := tool["name"].(string); ok && !grokReserved.MatchString(name) {
			self[name] = name
		}
	}
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		name, ok := tool["name"].(string)
		if !ok || !grokReserved.MatchString(name) {
			continue
		}
		base := grokReserved.ReplaceAllString(name, "-")
		alias := base[:min(len(base), grokAliasLength)]
		for number := 2; self[alias] != ""; number++ {
			suffix := "-" + strconv.Itoa(number)
			alias = base[:min(len(base), grokAliasLength-len(suffix))] + suffix
		}
		self[alias] = name
		tool["name"] = alias
	}
}

// Only the names on the stdio connection change. Keep extension fields and
// numeric arguments intact, including integers larger than a float can hold.
func (self grokToolNames) rename(encoded []byte, isCatalog bool) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var envelope map[string]any
	if err := decoder.Decode(&envelope); err != nil {
		return encoded, nil
	}
	if isCatalog {
		result, _ := envelope["result"].(map[string]any)
		tools, ok := result["tools"].([]any)
		if !ok {
			return encoded, nil
		}
		self.list(tools)
	} else {
		parameters, _ := envelope["params"].(map[string]any)
		name, _ := parameters["name"].(string)
		original, known := self[name]
		if !known || original == name {
			return encoded, nil
		}
		parameters["name"] = original
	}
	return json.Marshal(envelope)
}
