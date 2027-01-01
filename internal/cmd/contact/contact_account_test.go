package contact

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd/cmdtest"
)

// A fake server for the commands that link a contact to a person in the
// circles. The contact lives in the second of two address books, so linking
// has to look past the first.
func contactAccountServer(test *testing.T, linked *[]map[string]any, holdingBoth *bool) *httptest.Server {
	test.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var asked struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if json.NewDecoder(request.Body).Decode(&asked) != nil {
			http.NotFound(response, request)
			return
		}
		response.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(asked.Query, "ListAddressBooks"):
			_, _ = response.Write([]byte(`{"data":{"ListAddressBooks":[{"id":"book-one","name":"Contacts","contacts":1},{"id":"book-two","name":"Work","contacts":1}]}}`))
		case strings.Contains(asked.Query, "ListContacts("):
			// The contact is in the second book, and also in the first when a test asks.
			if asked.Variables["addressBookId"] == "book-two" || *holdingBoth {
				_, _ = response.Write([]byte(`{"data":{"ListContacts":[{"id":"contact-sam","name":"Sam Example","emails":[],"phones":[]}]}}`))
				return
			}
			_, _ = response.Write([]byte(`{"data":{"ListContacts":[]}}`))
		case strings.Contains(asked.Query, "ListCirclePeople"):
			_, _ = response.Write([]byte(`{"data":{"ListCirclePeople":[{"userId":"user-sam","username":"sam-example","name":"Sam Example"}]}}`))
		case strings.Contains(asked.Query, "SetContactAccount("):
			*linked = append(*linked, asked.Variables)
			if asked.Variables["addressBookId"] != "book-two" {
				_, _ = response.Write([]byte(`{"errors":[{"message":"api: not found"}],"data":null}`))
				return
			}
			account := `null`
			if asked.Variables["accountUserId"] != nil {
				account = `{"userId":"user-sam","username":"sam-example","name":"Sam Example"}`
			}
			_, _ = response.Write([]byte(`{"data":{"SetContactAccount":{"id":"contact-sam","name":"Sam Example","emails":[],"phones":[],"account":` + account + `}}}`))
		case strings.Contains(asked.Query, "ListContactAccountSuggestions"):
			_, _ = response.Write([]byte(`{"data":{"ListContactAccountSuggestions":[{"addressBookId":"book-two","contact":{"id":"contact-riley","name":"Riley Example","emails":["riley@example.test"],"phones":[]},"account":{"userId":"user-riley","username":"riley-example","name":"Riley"}}]}}`))
		case strings.Contains(asked.Query, "GetContact("):
			_, _ = response.Write([]byte(`{"data":{"GetContact":{"id":"contact-sam","name":"Sam Example","emails":[],"phones":[],"card":"BEGIN:VCARD\r\nEND:VCARD\r\n","accountUserId":"user-sam","account":{"userId":"user-sam","username":"sam-example","name":"Sam Example"}}}}`))
		default:
			_, _ = response.Write([]byte(`{"data":{}}`))
		}
	}))
	test.Cleanup(server.Close)
	return server
}

func runContactCommand(test *testing.T, server *httptest.Server, arguments ...string) (string, error) {
	test.Helper()
	var writer bytes.Buffer
	command := &cli.Command{
		Name: "fixture", Writer: &writer,
		Flags:    []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}},
		Commands: []*cli.Command{NewCommand()},
	}
	var runErr error
	output := cmdtest.CaptureStandardOutput(test, func() {
		runErr = command.Run(test.Context(), append([]string{"fixture", "contact"}, arguments...))
	})
	return output + writer.String(), runErr
}

// Linking names the person by username, finds the book that holds the
// contact, and says who the contact is; unlinking sends no account; showing a
// contact says who it is in the circles.
func TestContactLinkAndUnlink(test *testing.T) {
	var linked []map[string]any
	server := contactAccountServer(test, &linked, new(bool))

	output, err := runContactCommand(test, server, "link", "contact-sam", "@Sam-Example")
	if err != nil || !strings.Contains(output, "Sam Example is in your circles as sam-example") {
		test.Fatalf("%v: %s", err, output)
	}
	if len(linked) != 1 || linked[0]["addressBookId"] != "book-two" ||
		linked[0]["contactId"] != "contact-sam" || linked[0]["accountUserId"] != "user-sam" {
		test.Fatalf("%v", linked)
	}

	linked = nil
	output, err = runContactCommand(test, server, "unlink", "contact-sam")
	if err != nil || !strings.Contains(output, "no longer linked") || linked[len(linked)-1]["accountUserId"] != nil {
		test.Fatalf("%v: %s %v", err, output, linked)
	}

	if _, err := runContactCommand(test, server, "link", "contact-sam", "nobody-here"); err == nil || !strings.Contains(err.Error(), "not somebody you share a circle with") {
		test.Fatalf("a username that is nobody in the circles: %v", err)
	}
	if _, err := runContactCommand(test, server, "link", "contact-sam"); err == nil {
		test.Fatal("link needs a contact and a username")
	}

	output, err = runContactCommand(test, server, "show", "contact-sam")
	if err != nil || !strings.Contains(output, "In your circles as sam-example") {
		test.Fatalf("%v: %s", err, output)
	}
}

// A contact id that is in two of your address books is not linked until one
// is chosen with --address-book.
func TestContactLinkInTwoAddressBooksNeedsAChoice(test *testing.T) {
	var linked []map[string]any
	holdingBoth := true
	server := contactAccountServer(test, &linked, &holdingBoth)

	for _, arguments := range [][]string{{"link", "contact-sam", "sam-example"}, {"unlink", "contact-sam"}} {
		_, err := runContactCommand(test, server, arguments...)
		if err == nil || !strings.Contains(err.Error(), "more than one of your address books") ||
			!strings.Contains(err.Error(), "Contacts (book-one)") || !strings.Contains(err.Error(), "Work (book-two)") {
			test.Errorf("%v: %v", arguments, err)
		}
	}
	if len(linked) != 0 {
		test.Fatalf("nothing is linked before a book is chosen: %v", linked)
	}
	output, err := runContactCommand(test, server, "link", "contact-sam", "sam-example", "--address-book", "book-two")
	if err != nil || !strings.Contains(output, "is in your circles as sam-example") || len(linked) != 1 || linked[0]["addressBookId"] != "book-two" {
		test.Fatalf("%v: %s %v", err, output, linked)
	}
}

// Suggestions are listed with the command that confirms each, and are JSON
// with --json. The address that matched is not in them.
func TestContactSuggestions(test *testing.T) {
	var linked []map[string]any
	server := contactAccountServer(test, &linked, new(bool))

	output, err := runContactCommand(test, server, "suggestions")
	if err != nil || !strings.Contains(output, "Riley Example") || !strings.Contains(output, "riley-example") ||
		!strings.Contains(output, "teanode contact link contact-riley riley-example") ||
		!strings.Contains(output, "ADDRESS BOOK") || !strings.Contains(output, "Work") {
		test.Fatalf("%v: %s", err, output)
	}
	if len(linked) != 0 {
		test.Fatalf("a suggestion was acted on: %v", linked)
	}
	output, err = runContactCommand(test, server, "suggestions", "--json")
	var suggestions []*client.ContactAccountSuggestion
	if err != nil || json.Unmarshal([]byte(output), &suggestions) != nil || len(suggestions) != 1 || suggestions[0].Account.Username != "riley-example" {
		test.Fatalf("%v: %s", err, output)
	}
}
