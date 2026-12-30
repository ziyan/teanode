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
  - {key: account, description: an account number, scope: person, optional: true}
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

	const longToken = "invented-token-value"
	const shortAccount = "123"
	replies := make(chan string, 5)
	replies <- "short cursor"
	replies <- "short error"
	replies <- "error"
	replies <- "cursor"
	replies <- "malformed"
	device := &fakeComputer{agent: worker, agentId: source.AgentID, answers: func(action string, arguments json.RawMessage) (bool, string) {
		var request struct {
			After   string            `json:"after"`
			Secrets map[string]string `json:"secrets"`
		}
		if action != "scan" || json.Unmarshal(arguments, &request) != nil || len(request.Secrets) != 2 || request.Secrets["token"] != longToken || request.Secrets["account"] != shortAccount {
			t.Error("expected only the declared credentials on the scan")
			return false, "invalid scan"
		}
		select {
		case reply := <-replies:
			switch reply {
			case "short cursor":
				return true, `{"next":"page-123.jsonl","entries":[]}`
			case "short error":
				if request.After != "page-123.jsonl" {
					t.Error("expected the next page to continue from the short match")
				}
				return false, "failed to read " + request.Secrets["account"]
			case "error":
				return false, "failed to read " + request.Secrets["token"]
			case "malformed":
				return true, `{"entries":[{"modifiedAt":"` + longToken + `"}]}`
			case "cursor":
				return true, `{"next":"cursor-` + longToken + `","entries":[]}`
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
	sealed, err := worker.SealSecret(longToken)
	if err != nil {
		t.Fatal(err)
	}
	sealedAccount, err := worker.SealSecret(shortAccount)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.RunTransactionOn(t, database, func(tx db.Transaction) {
		for key, value := range map[string]string{"token": sealed, "account": sealedAccount, "undeclared": "invalid ciphertext"} {
			if err := tx.PutAgentSourceSecret(source.AgentID, &models.AgentSourceSecret{SourceID: source.ID, Key: key, Value: value}); err != nil {
				t.Fatal(err)
			}
		}
	})
	next, _, err := reader.ReadPage(t.Context(), run, source, cursor)
	if err != nil || next != "page-123.jsonl" {
		t.Fatal("a short credential inside an ordinary cursor must allow the next page")
	}
	cursor["after"] = next
	for range 4 {
		next, _, err := reader.ReadPage(t.Context(), run, source, cursor)
		encoded, marshalErr := json.Marshal(cursor)
		if err == nil || marshalErr != nil || next != "" || strings.Contains(err.Error(), shortAccount) || strings.Contains(err.Error(), longToken) || strings.Contains(string(encoded), longToken) {
			t.Fatal("a credential echoed in an error or continuation must not escape the scan")
		}
	}
	if len(replies) != 0 {
		t.Fatal("expected all scan replies to be consumed")
	}
}
