package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A typed source's secrets go to its computer opened, only those its type
// declares, and a required one not yet filled in stops the reading with a
// word on how to fill it.
func TestATypedSourceIsSentItsSecrets(t *testing.T) {
	t.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(t)
	defer closeDatabase()
	configuration := config.Default()
	configuration.Server.Secret = "a secret long enough to seal things with"
	settings := &Settings{Database: database, Configuration: func() *config.Configuration { return configuration }, Instance: "test"}
	worker := New(settings)
	run := worker.ingestRun(&Run{settings: settings})

	var source *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		owner, err := tx.CreateUser(&models.User{Username: "typed-owner"})
		if err != nil {
			t.Fatal(err)
		}
		person, err := tx.CreateAgent(&models.Agent{UserID: owner.ID, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.PutAgentSourceType(&models.AgentSourceType{Name: "invented-api", Publisher: "local", IsLocal: true, Content: `---
name: invented-api
description: an invented web API
secrets:
  - {key: token, description: an API token, scope: person}
authenticationProfiles:
  api: {type: bearer, token: "{{secret:token}}"}
containers:
  - fixed: [{}]
    name: all.jsonl
records:
  - request: {url: "https://api.example.com/items", auth: api}
    parse: {json: {items: items}}
    record: {id: "{{item.id}}"}
---
`}); err != nil {
			t.Fatal(err)
		}
		settingsJson, _ := json.Marshal(map[string]any{})
		if source, err = tx.PutAgentSource(&models.AgentKnowledgeSource{AgentID: person.ID, Name: "items", Kind: models.SourceComputer, Enabled: true,
			Specification: models.AgentKnowledgeSpecification{Type: "invented-api", Format: models.FormatTyped, Computer: "laptop", Settings: settingsJson}}); err != nil {
			t.Fatal(err)
		}
	})

	replies := make(chan string, 4)
	replies <- "ok"
	replies <- "error"
	replies <- "cursor"
	replies <- "malformed"
	device := &fakeComputer{agent: worker, agentId: source.AgentID, answers: func(action string, arguments json.RawMessage) (bool, string) {
		var request struct {
			Secrets map[string]string `json:"secrets"`
		}
		if action != "scan" || json.Unmarshal(arguments, &request) != nil || len(request.Secrets) != 1 || request.Secrets["token"] != "the-token" {
			t.Error("expected only the declared credential on the scan")
			return false, "invalid scan"
		}
		select {
		case reply := <-replies:
			switch reply {
			case "ok":
				return true, `{"entries":[]}`
			case "error":
				return false, "failed to read " + request.Secrets["token"]
			case "malformed":
				return true, `{"entries":[{"modifiedAt":"the-token"}]}`
			case "cursor":
				return true, `{"next":"cursor-the-token","entries":[]}`
			}
		default:
			t.Error("unexpected scan")
		}
		return false, "unexpected scan"
	}}
	worker.AttachComputer(source.AgentID, device, ComputerIdentity{Name: "laptop", System: "linux", Home: "~"})
	reader := worker.ingestJobs()
	cursor := map[string]any{}
	if _, _, err := reader.ReadPage(t.Context(), run, source, cursor); err == nil || !strings.Contains(err.Error(), `knowledge secret set "items" token`) {
		t.Fatal("missing token must explain how to set it")
	}
	sealed, err := worker.SealSecret("the-token")
	if err != nil {
		t.Fatal(err)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for key, value := range map[string]string{"token": sealed, "undeclared": "invalid ciphertext"} {
			if err := tx.PutAgentSourceSecret(source.AgentID, &models.AgentSourceSecret{SourceID: source.ID, Key: key, Value: value}); err != nil {
				t.Fatal(err)
			}
		}
	})
	if _, _, err := reader.ReadPage(t.Context(), run, source, cursor); err != nil {
		t.Fatal("could not send the declared credential")
	}
	for range 3 {
		next, _, err := reader.ReadPage(t.Context(), run, source, cursor)
		encoded, marshalErr := json.Marshal(cursor)
		if err == nil || marshalErr != nil || next != "" || strings.Contains(err.Error(), "the-token") || strings.Contains(string(encoded), "the-token") {
			t.Fatal("a credential echoed in an error or continuation must not escape the scan")
		}
	}
	if len(replies) != 0 {
		t.Fatal("expected all scan replies to be consumed")
	}
}
