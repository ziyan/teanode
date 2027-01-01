package chat

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
)

// What others write is shown with its author, whether it was edited, taken
// back or answered with a reaction, and cannot move the cursor or rewrite
// the line above.
func TestAChatTranscriptShowsAuthorsAndIsSafeForATerminal(test *testing.T) {
	test.Parallel()

	written := &bytes.Buffer{}
	command := &cli.Command{Name: "show", Writer: written}
	edited := time.Now()
	view := &client.AgentConversationView{
		Conversation: &client.AgentConversation{ID: "c1", Kind: "chat", Title: "Weekend",
			Chat: &client.AgentChat{ChatID: "chat1", ChatKind: "group", UnreadCount: 2, Members: []*client.AgentChatMember{
				{UserID: "u1", Name: "Alice", Username: "alice"},
				{Name: "Bob (old)", IsDeletedAccount: true, IsRemoved: true},
			}}},
		Messages: []*client.AgentMessage{
			{ID: "m1", CreatedAt: time.Now(), Role: "user", Content: "hello\x1b[2K there", AuthorKind: "person", AuthorUserID: "u2", AuthorName: "Maria"},
			{ID: "m2", CreatedAt: time.Now(), Role: "user", Content: "hi", AuthorKind: "person", AuthorUserID: "u1", AuthorName: "Alice", IsMine: true, EditedAt: &edited,
				Reactions:  []client.AgentMessageReaction{{Emoji: "👍", ReactorKind: "person", ReactorName: "Maria"}},
				References: []client.AgentReference{{AgentMessageID: "m1", QuotedText: "hello"}}},
			{ID: "m3", CreatedAt: time.Now(), Role: "user", AuthorKind: "person", AuthorName: "Bob (old)", IsDeleted: true},
			{ID: "m4", CreatedAt: time.Now(), Role: "assistant", Content: "Alice will be late.", AuthorKind: "agent", AuthorUserID: "u1", AuthorName: "Bertie", AuthorOwnerName: "Alice", IsMine: true},
			{ID: "m5", CreatedAt: time.Now(), Role: "assistant", Content: "noted", AuthorKind: "agent", AuthorUserID: "u2", AuthorName: "Agent", AuthorOwnerName: "Maria"},
			{ID: "m6", CreatedAt: time.Now(), Role: "assistant", Content: "same here", AuthorKind: "agent", AuthorUserID: "u1", AuthorName: "Agent", AuthorOwnerName: "Alice", IsMine: true},
			{ID: "m7", CreatedAt: time.Now(), Role: "assistant", Content: "and me", AuthorKind: "agent", AuthorUserID: "u3", AuthorName: "Robin\x1b[2K", AuthorOwnerName: "Dana"},
		},
		Total: 7,
	}
	if err := printTranscript(command, view); err != nil {
		test.Fatal(err)
	}
	printed := written.String()
	for _, want := range []string{
		"Weekend (c1), 7 message(s), 2 unread", "in it: Alice, Bob (old) (deleted account)",
		"Maria: hello\\x1b[2K there", "↪ replying to \"hello\"", "you: hi (edited)", "(Maria reacted 👍)",
		"(deleted)",
		// An agent is told by its owner, and two that are both called "Agent"
		// are told apart by it.
		"Bertie · Alice's agent: Alice will be late.", "Maria's agent: noted", "Alice's agent: same here",
		"Robin\\x1b[2K · Dana's agent: and me",
	} {
		if !strings.Contains(printed, want) {
			test.Errorf("the transcript lacks %q:\n%s", want, printed)
		}
	}
	if strings.Contains(printed, "\x1b") {
		test.Errorf("an escape sequence from another person reached the terminal:\n%q", printed)
	}
}

// Adding somebody who is in the chat adds nobody and says so; somebody who
// left is added again.
func TestAddingSomebodyAlreadyInAChatAddsNobody(test *testing.T) {
	test.Parallel()

	members := []*client.AgentChatMember{
		{UserID: "u1", Name: "Rowan"},
		{UserID: "u2", Name: "Sam", IsRemoved: true},
	}
	newUserIds, already := splitNewMembers(members, []string{"u1", "u2", "u3"})
	if !reflect.DeepEqual(newUserIds, []string{"u2", "u3"}) {
		test.Errorf("the people to add are %v", newUserIds)
	}
	if len(already) != 1 || already[0].Name != "Rowan" {
		test.Errorf("the people already in are %v", already)
	}
}

// Saying something in a chat sends it to the people and says so: there is no
// turn to follow.
func TestSayingInAChatSaysItWasSent(test *testing.T) {
	test.Parallel()

	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body := new(bytes.Buffer)
		_, _ = body.ReadFrom(request.Body)
		asked = body.String()
		_, _ = response.Write([]byte(`{"data":{"AskAgent":{"runId":"","conversationId":"c1"}}}`))
	}))
	defer server.Close()
	connection, err := client.New(client.Options{URL: server.URL, Token: "tnt_x"})
	if err != nil {
		test.Fatal(err)
	}
	written := &bytes.Buffer{}
	command := &cli.Command{Name: "ask", Writer: written}
	if err := askOnce(test.Context(), command, connection, &client.AskAgentRequest{ConversationID: "c1", Message: "dinner at 7?", Surface: "cli"}, false, false); err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(asked, `"conversationId":"c1"`) || !strings.Contains(asked, "dinner at 7?") {
		test.Errorf("the server was asked %s", asked)
	}
	if written.String() != "sent in c1\n" {
		test.Errorf("the command printed %q", written.String())
	}
}
