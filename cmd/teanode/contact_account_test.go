package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	_ "github.com/ziyan/teanode/internal/agent/tools/all"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd/contact"
	"github.com/ziyan/teanode/internal/cmd/photo"
)

// Linking a contact to a person in the circles is on every surface that keeps
// contacts: the API, the command line and the contact tool. One table names
// each, and the photo listing's account filter is in the documents that send
// the filters.
func TestContactAccountParity(test *testing.T) {
	test.Parallel()
	table := map[string]struct {
		document       string
		subcommands    []string
		toolOperations []string
	}{
		"SetContactAccount":             {client.DocumentSetContactAccount, []string{"link", "unlink"}, []string{"link-account", "unlink-account"}},
		"ListContactAccountSuggestions": {client.DocumentListContactAccountSuggestions, []string{"suggestions"}, []string{"list"}},

		// A circle's address book is kept by its members, in the dashboard, on
		// the phone and from the command line. The agent is not given one: the
		// text in its cards was typed by anybody in the circle.
		"ListReachableAddressBooks": {client.DocumentListReachableAddressBooks, []string{"book"}, nil},
		"CreateCircleAddressBook":   {client.DocumentCreateCircleAddressBook, []string{"book"}, nil},
		"DeleteCircleAddressBook":   {client.DocumentDeleteCircleAddressBook, []string{"book"}, nil},
		"SaveAddressBook":           {client.DocumentSaveAddressBook, []string{"book"}, nil},
	}

	operations := map[string]bool{}
	for _, interfaceType := range []reflect.Type{reflect.TypeFor[apigraph.AddressBookQuery](), reflect.TypeFor[apigraph.AddressBookMutation]()} {
		for index := 0; index < interfaceType.NumMethod(); index++ {
			operations[interfaceType.Method(index).Name] = true
		}
	}
	subcommands := map[string]bool{}
	for _, subcommand := range contact.NewCommand().Commands {
		subcommands[subcommand.Name] = true
	}
	toolOperations := map[string]bool{}
	contactTool := tools.Build().Get("contact_book")
	if contactTool == nil {
		test.Fatal("the agent has no contact_book tool")
	}
	properties, _ := contactTool.Parameters["properties"].(map[string]any)
	action, _ := properties["action"].(map[string]any)
	switch enum := action["enum"].(type) {
	case []string:
		for _, name := range enum {
			toolOperations[name] = true
		}
	case []any:
		for _, name := range enum {
			toolOperations[name.(string)] = true
		}
	}

	for name, entry := range table {
		if !operations[name] {
			test.Errorf("the API has no operation %s", name)
		}
		if !strings.Contains(entry.document, " "+name+"(") && !strings.Contains(entry.document, " "+name+" ") {
			test.Errorf("the document for %s does not call it:\n%s", name, entry.document)
		}
		for _, subcommand := range entry.subcommands {
			if !subcommands[subcommand] {
				test.Errorf("teanode contact has no %s, which does %s", subcommand, name)
			}
		}
		for _, toolOperation := range entry.toolOperations {
			if !toolOperations[toolOperation] {
				test.Errorf("the contact tool has no %s, which does %s", toolOperation, name)
			}
		}
	}

	// The photo listing takes the account on every surface: the document, the
	// command line's flag and the photo tool's argument.
	if !strings.Contains(client.DocumentListPhotos, "accountUserId") || !strings.Contains(client.DocumentCountPhotos, "accountUserId") {
		test.Error("the photo listing documents do not send accountUserId")
	}
	foundFlag := false
	for _, subcommand := range photo.NewCommand().Commands {
		if subcommand.Name != "list" {
			continue
		}
		for _, flag := range subcommand.Flags {
			foundFlag = foundFlag || slices.Contains(flag.Names(), "person")
		}
	}
	if !foundFlag {
		test.Error("teanode photo list has no --person")
	}
	photoProperties, _ := tools.Build().Get("photo").Parameters["properties"].(map[string]any)
	if _, isThere := photoProperties["person"]; !isThere {
		test.Error("the photo tool takes no person")
	}
}
