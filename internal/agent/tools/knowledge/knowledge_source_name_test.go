package knowledge_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestKnowledgeRemoveRequiresAnUnambiguousNameOrID(test *testing.T) {
	run, database, release := world(test, "source-selection-owner")
	defer release()
	var first, second *models.AgentKnowledgeSource
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for index, name := range []string{"Atlas", "Other"} {
			source, err := transaction.PutAgentSource(&models.AgentKnowledgeSource{
				AgentID: run.agent.ID, Kind: models.SourceArchive, Name: name, Enabled: true,
				Specification: models.AgentKnowledgeSpecification{
					Computer: "fixture-computer", Path: "~/fixture-records", Format: models.FormatRecords,
				},
			})
			if err != nil {
				test.Fatal(err)
			}
			if index == 0 {
				first = source
			} else {
				second = source
			}
		}
	})
	dbtest.Exec(test, database, `UPDATE "agent_source" SET "name" = 'atlas' WHERE "name" = 'Other'`)
	tool := find(test, "knowledge")
	call := func(source string) error {
		arguments, err := json.Marshal(map[string]string{"action": "remove", "source": source})
		if err != nil {
			test.Fatal(err)
		}
		_, err = tool.Run(tools.WithRun(context.Background(), run), &tools.Call{ID: "fixture-call", Arguments: arguments})
		return err
	}
	if err := call("ATLAS"); err == nil || !strings.Contains(err.Error(), first.ID) || !strings.Contains(err.Error(), second.ID) {
		test.Fatalf("ambiguous remove returned %v; want both source identifiers", err)
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for _, sourceId := range []string{first.ID, second.ID} {
			if source, err := transaction.GetAgentSource(run.agent.ID, sourceId); err != nil || source == nil {
				test.Errorf("ambiguous remove changed %s: %v, %v", sourceId, source, err)
			}
		}
	})
	if err := call(second.ID); err != nil {
		test.Fatalf("remove by identifier: %v", err)
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if source, err := transaction.GetAgentSource(run.agent.ID, first.ID); err != nil || source == nil {
			test.Errorf("identifier removed the other source: %v, %v", source, err)
		}
		if source, err := transaction.GetAgentSource(run.agent.ID, second.ID); err != nil || source != nil {
			test.Errorf("identifier left the selected source: %v, %v", source, err)
		}
	})
}

func TestKnowledgeSentSourceSelectsTheExactGrantedMailbox(test *testing.T) {
	run, database, release := world(test, "mailbox-selection-owner")
	defer release()
	var first, second *models.Mailbox
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		for index, name := range []string{"Atlas", "atlas"} {
			mailbox, err := transaction.CreateMailbox(&models.Mailbox{
				UserID: run.owner.ID, Name: name, Agent: &models.AgentMailbox{Granted: true},
			})
			if err != nil {
				test.Fatal(err)
			}
			if index == 0 {
				first = mailbox
			} else {
				second = mailbox
			}
		}
	})
	tool := find(test, "knowledge")
	call := func(name, mailbox string) error {
		arguments, err := json.Marshal(map[string]string{
			"action": "add", "kind": "sent", "name": name, "mailboxId": mailbox, "rootPath": "people",
		})
		if err != nil {
			test.Fatal(err)
		}
		_, err = tool.Run(tools.WithRun(context.Background(), run), &tools.Call{ID: "fixture-call", Arguments: arguments})
		return err
	}
	for _, selection := range []struct {
		name    string
		mailbox string
		id      string
	}{{"first-sent", "Atlas", first.ID}, {"second-sent", "atlas", second.ID}} {
		if err := call(selection.name, selection.mailbox); err != nil {
			test.Fatal(err)
		}
		dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
			source, err := transaction.GetAgentSourceByName(run.agent.ID, selection.name)
			if err != nil || source == nil || source.Specification.MailboxID != selection.id {
				test.Errorf("%q selected %v, error %v; want mailbox %s", selection.name, source, err, selection.id)
			}
		})
	}
	if err := call("ambiguous-sent", "ATLAS"); err == nil || !strings.Contains(err.Error(), "several granted mailboxes") {
		test.Errorf("ambiguous mailbox was accepted: %v", err)
	}
}
