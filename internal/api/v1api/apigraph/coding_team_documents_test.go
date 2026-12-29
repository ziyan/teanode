package apigraph

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

var swiftLine = regexp.MustCompile(`static let (\w+) = "((?:query|mutation) [^"\n]*)"`)

// A document of the Android app is a constant written as strings joined with +.
var (
	kotlinConstant = regexp.MustCompile(`const val (\w+) =\s*((?:"(?:[^"\\]|\\.)*"[\s+]*)+)`)
	kotlinString   = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
	kotlinEscapes  = strings.NewReplacer(`\$`, "$", `\n`, "\n", `\"`, `"`)
)

// The client, the dashboard and the two phone apps write their documents by hand; each is read
// from where it is written and validated against the schema.
func TestEveryCodingTeamDocumentIsValidAgainstTheSchema(t *testing.T) {
	t.Parallel()
	world := newAvatarWorld(t)
	documents := map[string]string{}
	for name, document := range client.CodingTeamDocuments {
		documents["client "+name] = document
	}
	const dashboard = "../../../../web/src/components/codingTeam.tsx"
	dashboardCount := 0
	for name, document := range backtickDocuments(t, dashboard) {
		if strings.Contains(document, "Coding") {
			documents["dashboard "+name] = document
			dashboardCount++
		}
	}
	// The longer ones are read by TestTheAppDocumentsMatchTheSchema.
	const phone = "../../../../ios/TeaNodeKit/Sources/TeaNodeKit/CodingTeam.swift"
	raw, err := os.ReadFile(phone)
	if err != nil {
		t.Fatalf("ReadFile %s: %s", phone, err)
	}
	for _, match := range swiftLine.FindAllStringSubmatch(string(raw), -1) {
		documents["iPhone "+match[1]] = match[2]
	}
	const android = "../../../../android/kit/src/main/kotlin/com/teanode/kit/coding/CodingTeam.kt"
	if raw, err = os.ReadFile(android); err != nil {
		t.Fatalf("ReadFile %s: %s", android, err)
	}
	androidCount := 0
	for _, match := range kotlinConstant.FindAllStringSubmatch(string(raw), -1) {
		var document strings.Builder
		for _, part := range kotlinString.FindAllStringSubmatch(match[2], -1) {
			document.WriteString(kotlinEscapes.Replace(part[1]))
		}
		if strings.HasPrefix(document.String(), "query") || strings.HasPrefix(document.String(), "mutation") {
			documents["Android "+match[1]] = document.String()
			androidCount++
		}
	}
	if androidCount < 12 {
		t.Errorf("only %d documents were found in %s", androidCount, android)
	}
	if dashboardCount < 11 {
		t.Errorf("only %d documents were found in %s", dashboardCount, dashboard)
	}
	for name, document := range documents {
		if _, rejected := world.graph.prepareGraphRequest(&graphRequest{Query: document}); rejected != nil {
			t.Errorf("%s is refused by the schema: %v\n%s", name, rejected.Errors[0].Message, document)
		}
	}
}
