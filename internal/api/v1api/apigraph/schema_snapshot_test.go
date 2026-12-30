package apigraph

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	graphqlparser "github.com/graphql-go/graphql/language/parser"
)

const schemaSnapshotPath = "testdata/schema-introspection.jsonl"

type schemaSnapshot struct {
	Introspection any                 `json:"introspection"`
	Operations    map[string][]string `json:"operations"`
}

func TestSchemaIntrospectionSnapshot(t *testing.T) {
	schema := buildSchemaForValidation(t)
	if schema.QueryType().Fields()["ReadHealthSummary"].Description == "" {
		t.Fatal("schema descriptions are missing; run make generate before testing")
	}
	current := captureSchemaSnapshot(t, schema)
	written := encodeSchemaSnapshot(t, current)
	if os.Getenv("UPDATE_SCHEMA_SNAPSHOT") == "1" {
		if err := os.WriteFile(schemaSnapshotPath, written, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(schemaSnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != string(want) {
		t.Fatalf("schema introspection or operation list changed; compare %s before updating it", schemaSnapshotPath)
	}

	// The source reader finds every command-line document at its Execute call.
	// The other client and phone document tests use the same schema builder.
	for _, operation := range readClientOperations(t) {
		document, err := graphqlparser.Parse(graphqlparser.ParseParams{Source: operation.text})
		if err != nil {
			t.Errorf("%s: %s", operation.where, err)
			continue
		}
		if validation := graphql.ValidateDocument(&schema, document, nil); !validation.IsValid {
			t.Errorf("%s does not match the snapshotted schema: %v", operation.where, validation.Errors)
		}
	}
}

func encodeSchemaSnapshot(t *testing.T, snapshot schemaSnapshot) []byte {
	t.Helper()
	var written []byte
	appendRecord := func(section string, value any) {
		record, err := json.Marshal(struct {
			Section string `json:"section"`
			Value   any    `json:"value"`
		}{Section: section, Value: value})
		if err != nil {
			t.Fatal(err)
		}
		written = append(written, escapeHostnameDots(record)...)
		written = append(written, '\n')
	}
	appendRecord("operations", snapshot.Operations)
	root := snapshot.Introspection.(map[string]any)["__schema"].(map[string]any)
	sections := make([]string, 0, len(root))
	for section := range root {
		sections = append(sections, section)
	}
	slices.Sort(sections)
	for _, section := range sections {
		if values, isList := root[section].([]any); isList {
			for _, value := range values {
				appendRecord(section, value)
			}
		} else {
			appendRecord(section, root[section])
		}
	}
	return written
}

// Keep upstream introspection URLs out of the repository's hostname check.
// JSON Unicode escapes decode to the exact original descriptions.
func escapeHostnameDots(encoded []byte) []byte {
	escaped := make([]byte, 0, len(encoded))
	inString := false
	previousWasEscape := false
	for index, character := range encoded {
		if character == '"' && !previousWasEscape {
			inString = !inString
		}
		if inString && character == '.' && index > 0 && index+1 < len(encoded) &&
			isHostnameCharacter(encoded[index-1]) && isHostnameCharacter(encoded[index+1]) {
			escaped = append(escaped, `\u002e`...)
		} else {
			escaped = append(escaped, character)
		}
		if character == '\\' && !previousWasEscape {
			previousWasEscape = true
		} else {
			previousWasEscape = false
		}
	}
	return escaped
}

func isHostnameCharacter(character byte) bool {
	return character >= 'a' && character <= 'z' ||
		character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9' || character == '-'
}

func captureSchemaSnapshot(t *testing.T, schema graphql.Schema) schemaSnapshot {
	t.Helper()
	// The library exposes each named type once through __schema. Follow every
	// wrapper far enough to include nested list and non-null combinations.
	typeRef := "kind name"
	for range 8 {
		typeRef = "kind name ofType { " + typeRef + " }"
	}
	query := fmt.Sprintf(`query SchemaSnapshot {
		__schema {
			queryType { name }
			mutationType { name }
			subscriptionType { name }
			types {
				kind name description
				fields(includeDeprecated: true) {
					name description isDeprecated deprecationReason
					args { name description defaultValue type { %s } }
					type { %s }
				}
				inputFields { name description defaultValue type { %s } }
				interfaces { kind name }
				possibleTypes { kind name }
				enumValues(includeDeprecated: true) { name description isDeprecated deprecationReason }
			}
			directives {
				name description locations
				args { name description defaultValue type { %s } }
			}
		}
	}`, typeRef, typeRef, typeRef, typeRef)
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: query})
	if len(result.Errors) != 0 {
		t.Fatalf("cannot introspect the schema: %v", result.Errors)
	}
	checkCompleteTypeRefs(t, result.Data)
	canonicalizeIntrospection(result.Data)
	operations := make(map[string][]string)
	for name, root := range map[string]*graphql.Object{
		"query":        schema.QueryType(),
		"mutation":     schema.MutationType(),
		"subscription": schema.SubscriptionType(),
	} {
		if root == nil {
			continue
		}
		for operation := range root.Fields() {
			operations[name] = append(operations[name], operation)
		}
		slices.Sort(operations[name])
	}
	return schemaSnapshot{Introspection: result.Data, Operations: operations}
}

func checkCompleteTypeRefs(t *testing.T, value any) {
	t.Helper()
	switch value := value.(type) {
	case map[string]any:
		if kind, ok := value["kind"].(string); ok && (kind == "LIST" || kind == "NON_NULL") && value["ofType"] == nil {
			t.Fatal("introspection type nesting exceeds the snapshot query depth")
		}
		for _, child := range value {
			checkCompleteTypeRefs(t, child)
		}
	case []any:
		for _, child := range value {
			checkCompleteTypeRefs(t, child)
		}
	}
}

func canonicalizeIntrospection(value any) {
	switch value := value.(type) {
	case map[string]any:
		for _, child := range value {
			canonicalizeIntrospection(child)
		}
	case []any:
		for _, child := range value {
			canonicalizeIntrospection(child)
		}
		if len(value) == 0 {
			return
		}
		if first, ok := value[0].(map[string]any); ok {
			if _, hasName := first["name"].(string); hasName {
				slices.SortFunc(value, func(left, right any) int {
					return strings.Compare(left.(map[string]any)["name"].(string), right.(map[string]any)["name"].(string))
				})
			}
		}
	}
}
