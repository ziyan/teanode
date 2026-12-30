package agent

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// A text file is read to the model, whole; a picture is not text; what
// is neither is named, never read.
func TestExtractAttachmentTextReadsTextOnly(t *testing.T) {
	t.Parallel()
	if got := ExtractAttachmentText(t.Context(), "notes.txt", "text/plain", []byte("hello")); got != "hello" {
		t.Fatalf("a text file: %q", got)
	}
	if got := ExtractAttachmentText(t.Context(), "data.csv", "", []byte("a,b\n1,2")); got != "a,b\n1,2" {
		t.Fatalf("a csv by name: %q", got)
	}
	if got := ExtractAttachmentText(t.Context(), "photo.jpg", "image/jpeg", []byte{0xff, 0xd8, 0xff}); got != "" {
		t.Fatalf("a picture became text: %q", got)
	}
	if got := ExtractAttachmentText(t.Context(), "clip.mp4", "video/mp4", []byte("not a video")); got != "" {
		t.Fatalf("a video became text: %q", got)
	}
	long := strings.Repeat("x", tools.AttachmentPageCharacters*3+100)
	if got := ExtractAttachmentText(t.Context(), "long.txt", "text/plain", []byte(long)); got != long {
		t.Fatalf("a long file was cut: %d of %d characters", len(got), len(long))
	}
}

// A turn shows the first page of a long file and says how to read on; a
// short file is shown whole with no such line; nine pictures all ride.
func TestUserTurnPagesALongFileAndKeepsEveryPicture(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("y", tools.AttachmentPageCharacters+250)
	pictures := map[string][]byte{}
	attachments := []*models.AgentAttachment{{ID: "doc", Name: "long.txt", ContentType: "text/plain", Text: long}}
	for index := range 9 {
		identifier := fmt.Sprintf("pic%d", index)
		pictures[identifier] = []byte{0x89, 'P', 'N', 'G'}
		attachments = append(attachments, &models.AgentAttachment{ID: identifier, Name: identifier + ".png", ContentType: "image/png", Size: 4})
	}
	message := userTurn(context.Background(), &fakeFiles{files: pictures}, "look", attachments, nil, nil)
	if !strings.Contains(message.Content, "250 more characters") || !strings.Contains(message.Content, "read_attachment") ||
		!strings.Contains(message.Content, fmt.Sprintf("offset %d", tools.AttachmentPageCharacters)) {
		t.Fatalf("the turn does not say how to read on: %.300s", message.Content[len(message.Content)-400:])
	}
	if got := len(message.Parts) - 1; got != 9 {
		t.Fatalf("pictures shown = %d, want 9", got)
	}
}

// The turn the model is given: references first, the words, a text file
// read out, a picture as an image part, and a video named with a line
// saying it cannot be opened. Earlier turns name every file. Every file
// carries its agent_attachment_id, which a tool takes it by: a receipt
// photographed in the chat is recorded from that upload.
// A file's text never keeps a taxpayer number whole: one written with
// dashes always masked, nine digits alone masked in a text that reads like
// a tax document and kept as an order number elsewhere.
func TestExtractAttachmentTextMasksTaxpayerNumbers(t *testing.T) {
	t.Parallel()
	form := ExtractAttachmentText(t.Context(), "form.txt", "text/plain", []byte("Employee's social security number 987654321"))
	if strings.Contains(form, "987654321") || !strings.Contains(form, "XXXXX4321") {
		t.Fatalf("a tax document's number is masked: %q", form)
	}
	note := ExtractAttachmentText(t.Context(), "note.txt", "text/plain", []byte("order 987654321, ref 987-65-4321"))
	if !strings.Contains(note, "order 987654321") || strings.Contains(note, "987-65-4321") {
		t.Fatalf("an order number is kept and a dashed number masked: %q", note)
	}
}

func TestUserTurnCarriesWhatTheModelCanRead(t *testing.T) {
	t.Parallel()
	store := &fakeFiles{files: map[string][]byte{"pic": {0x89, 'P', 'N', 'G'}}}
	attachments := []*models.AgentAttachment{
		{ID: "pic", Name: "boat.png", ContentType: "image/png", Size: 4},
		{ID: "txt", Name: "notes.txt", ContentType: "text/plain", Size: 5, Text: "hello"},
		{ID: "vid", Name: "clip.mp4", ContentType: "video/mp4", Size: 1 << 20},
	}
	references := []models.AgentReference{{ItemID: "item1", ThreadID: "thread1", Subject: "Thursday?", From: "maria@example.net"}}
	message := userTurn(context.Background(), store, "What do you make of these?", attachments, nil, references)
	for _, want := range []string{"<references>", "item_id item1", `subject "Thursday?"`, "What do you make of these?", `<attachment name="notes.txt" type="text/plain" agent_attachment_id="txt">`, "hello", "clip.mp4 (video/mp4, 1.0 MB, agent_attachment_id vid)", "cannot open these kinds of file", "[picture attached: boat.png (image/png, 4 bytes, agent_attachment_id pic)]"} {
		if !strings.Contains(message.Content, want) {
			t.Fatalf("the turn lacks %q:\n%s", want, message.Content)
		}
	}
	if len(message.Parts) != 2 || message.Parts[0].Type != "text" || message.Parts[1].Type != "image" || message.Parts[1].MediaType != "image/png" || len(message.Parts[1].Data) != 4 {
		t.Fatalf("parts: %+v", message.Parts)
	}
	if message.Parts[0].Text != message.Content {
		t.Fatal("the text part should be the whole content")
	}

	stored := &models.AgentMessage{Content: "What do you make of these?", References: references}
	for _, attachment := range attachments {
		stored.Attachments = append(stored.Attachments, *attachment)
	}
	history := historyTurn(stored)
	for _, want := range []string{"<references>", "<attachments>", "boat.png (image/png, 4 bytes, agent_attachment_id pic)", "notes.txt (text/plain, 5 bytes, agent_attachment_id txt)", "clip.mp4 (video/mp4, 1.0 MB, agent_attachment_id vid)"} {
		if !strings.Contains(history, want) {
			t.Fatalf("the history turn lacks %q:\n%s", want, history)
		}
	}
	if strings.Contains(history, "hello") {
		t.Fatal("an earlier turn should name a text file, not carry it again")
	}
}

// A turn without files or references is the words alone.
func TestUserTurnPlain(t *testing.T) {
	t.Parallel()
	message := userTurn(context.Background(), nil, "hi", nil, nil, nil)
	if message.Content != "hi" || len(message.Parts) != 0 {
		t.Fatalf("message %+v", message)
	}
}

// fakeFiles is a file store in memory.
type fakeFiles struct {
	files map[string][]byte
}

func (self *fakeFiles) Put(context.Context, string, []string, []byte) error { return nil }
func (self *fakeFiles) Get(context.Context, string) ([]string, []byte, error) {
	return nil, nil, nil
}
func (self *fakeFiles) Delete(context.Context, string) error { return nil }
func (self *fakeFiles) PutFile(_ context.Context, id string, content []byte) error {
	self.files[id] = content
	return nil
}
func (self *fakeFiles) GetFile(_ context.Context, id string) ([]byte, error) {
	content, ok := self.files[id]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return content, nil
}
func (self *fakeFiles) DeleteFile(_ context.Context, id string) error {
	delete(self.files, id)
	return nil
}
func (self *fakeFiles) Close() error { return nil }

func TestSavedTurnKeepsFileContentsBesideTheMessage(t *testing.T) {
	t.Parallel()
	file := models.AgentAttachment{Name: "notes.txt", Text: "Bring two cups."}
	saved := &models.AgentMessage{ID: "first", Role: "user", Content: "How many?", Attachments: []models.AgentAttachment{{Name: file.Name}}}
	turn := &AskRun{agent: &Agent{settings: &Settings{}}}
	first := turn.savedUserTurn(t.Context(), &AskSettings{Message: saved.Content, Attachments: []*models.AgentAttachment{&file}}, saved)
	if first.Content != historyOf([]*models.AgentMessage{saved}, "")[0].Content || !strings.Contains(first.Content, file.Name) || strings.Contains(first.Content, file.Text) {
		t.Fatalf("unstable first message %q", first.Content)
	}
	if len(turn.turnContext) != 0 || !strings.Contains(turn.filesAfter[saved.ID].Content, file.Text) {
		t.Fatal("the file contents did not stay with the message")
	}
}

// A background run hands over a picture and no words with it. Providers refuse
// a request in which a text says nothing.
func TestAPictureWithoutWordsSendsNoEmptyText(t *testing.T) {
	t.Parallel()
	saved := &models.AgentMessage{ID: "first", Role: "user", Content: "Describe the picture."}
	turn := &AskRun{agent: &Agent{settings: &Settings{}}}
	picture := llm.ContentPart{Type: "image", MediaType: "image/png", Data: []byte("a picture")}
	first := turn.savedUserTurn(t.Context(), &AskSettings{Message: saved.Content, Pictures: []llm.ContentPart{picture}}, saved)
	messages := turn.withTurnFiles([]llm.ChatMessage{first})
	if len(messages) != 2 || len(messages[1].Parts) != 1 || messages[1].Parts[0].Type != "image" {
		t.Fatalf("the picture did not follow the message alone: %d messages", len(messages))
	}
	body, err := llm.EncodeResponses(&llm.ChatRequest{Model: "example", Messages: messages}, true)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte(`{"type":"input_text"}`)) || !bytes.Contains(body, []byte("input_image")) {
		t.Fatalf("the request holds a text without words: %s", body)
	}
}
