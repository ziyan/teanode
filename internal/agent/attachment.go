package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// Files a person hands their agent with a turn. A picture is shown to the
// model as an image, once, in the turn it came with; a text file, or the
// text of a PDF, is read to it, the first part in the turn and the rest a
// part at a time through the conversation tool; everything else (a video, a
// recording, an archive, a document nobody here can parse) is named, with
// its type and size and a line saying the agent cannot open it. Earlier turns name every file
// rather than carry it again, so a conversation with pictures in it does
// not cost the pictures every round.

// The bounds.
const (
	// attachmentImageBytes is the largest picture handed to a model as an
	// image; the providers refuse larger ones.
	attachmentImageBytes = 10 << 20

	// orphanAttachmentAge is how long an uploaded file waits for the turn
	// it was meant for before the sweep takes it.
	orphanAttachmentAge = 24 * time.Hour
)

// IsImageAttachment says whether a file is a picture a model can look at.
func IsImageAttachment(contentType string) bool {
	return tools.IsImage(contentType)
}

// IsMediaAttachment says whether a file is a video or a sound a browser
// plays in the page.
func IsMediaAttachment(contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	return strings.HasPrefix(contentType, "video/") || strings.HasPrefix(contentType, "audio/")
}

// IsTextAttachment says whether a file is read as text.
func IsTextAttachment(name, contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if index := strings.Index(contentType, ";"); index >= 0 {
		contentType = strings.TrimSpace(contentType[:index])
	}
	switch {
	case strings.HasPrefix(contentType, "text/"):
		return true
	case contentType == "application/json", contentType == "application/xml", contentType == "application/x-yaml",
		contentType == "application/yaml", contentType == "application/javascript", contentType == "application/x-sh":
		return true
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".yaml", ".yml", ".xml", ".log", ".ini", ".toml", ".sh", ".py", ".go", ".js", ".ts", ".html", ".htm", ".eml"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// ExtractAttachmentText is what a model reads of a file: its text when it
// is a text file, valid UTF-8, or a PDF with a text layer, capped; empty
// otherwise. Called once, when the file is uploaded, and kept on the row.
// A PDF is known by its bytes, whatever it was declared as.
func ExtractAttachmentText(ctx context.Context, name, contentType string, content []byte) string {
	var text string
	switch {
	case isPdfContent(content):
		read, err := readPdfText(ctx, content)
		if err != nil {
			// Not fatal to the upload: the file is kept, and named to the
			// model as one it cannot open.
			log.Warningf("cannot read the text of the PDF %q: %s", name, err)
			return ""
		}
		text = read
	case IsTextAttachment(name, contentType) && utf8.Valid(content):
		text = strings.ToValidUTF8(string(content), "")
	default:
		return ""
	}
	// A person's taxpayer number is never kept whole on a row, whatever
	// the file was handed in as: a W-2 dropped into a conversation is a
	// file like any other.
	return finance.MaskTaxpayerNumbersInFile(text)
}

// attachmentTextBlock is a file's text as a turn shows it: the first page,
// and when there is more, how many characters follow and the call that reads
// them.
func attachmentTextBlock(attachment *models.AgentAttachment) string {
	shown, next := tools.PageOfText(attachment.Text, 0, tools.AttachmentPageCharacters)
	if next > 0 {
		shown += fmt.Sprintf("\n[the file goes on: %d more characters; read them with the conversation tool, action read_attachment, agent_attachment_id %s, offset %d]", utf8.RuneCountInString(attachment.Text)-next, attachment.ID, next)
	}
	return fmt.Sprintf("<attachment name=%q type=%q agent_attachment_id=%q>\n%s\n</attachment>", attachment.Name, attachment.ContentType, attachment.ID, shown)
}

// describeAttachment is a file in a line: name, type, size and the id a
// tool takes it by (the finance tool records a receipt photographed in
// it as agent_attachment_id), so the model never has to ask for the file
// again to act on it.
func describeAttachment(attachment *models.AgentAttachment) string {
	kind := attachment.ContentType
	if kind == "" {
		kind = "unknown type"
	}
	if attachment.ID == "" {
		return fmt.Sprintf("%s (%s, %s)", attachment.Name, kind, formatBytes(attachment.Size))
	}
	return fmt.Sprintf("%s (%s, %s, agent_attachment_id %s)", attachment.Name, kind, formatBytes(attachment.Size), attachment.ID)
}

func formatBytes(size int64) string {
	switch {
	case size >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(size)/float64(1<<30))
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/float64(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.0f kB", float64(size)/float64(1<<10))
	default:
		return fmt.Sprintf("%d bytes", size)
	}
}

// attachmentLines is how earlier turns name their files, and how a turn
// names the ones the model cannot open.
func attachmentLines(attachments []models.AgentAttachment) string {
	if len(attachments) == 0 {
		return ""
	}
	lines := make([]string, 0, len(attachments))
	for index := range attachments {
		lines = append(lines, "- "+describeAttachment(&attachments[index]))
	}
	return "<attachments>\n" + strings.Join(lines, "\n") + "\n</attachments>"
}

// referenceLines is what the person pointed at, for the model.
func referenceLines(references []models.AgentReference) string {
	if len(references) == 0 {
		return ""
	}
	lines := make([]string, 0, len(references))
	for _, reference := range references {
		parts := []string{}
		if reference.ItemID != "" {
			parts = append(parts, "item_id "+reference.ItemID)
		}
		if reference.ThreadID != "" {
			parts = append(parts, "thread_id "+reference.ThreadID)
		}
		if reference.Subject != "" {
			parts = append(parts, fmt.Sprintf("subject %q", reference.Subject))
		}
		if reference.From != "" {
			parts = append(parts, "from "+reference.From)
		}
		if reference.Path != "" {
			// A page of memory, not a message: the tool that reads and
			// changes it is named, since that is what the person points
			// at a page for.
			line := "memory page " + reference.Path
			if reference.Name != "" {
				line += fmt.Sprintf(" (%s)", reference.Name)
			}
			parts = append(parts, line+": read it whole with the memory tool (get) before answering, and change it with the same tool if asked -- its opening, its facts, its links")
		}
		if reference.FinanceTransactionID != "" {
			// A finance transaction, not a message. What the provider wrote
			// is left out here: the turn it was pointed at carries it
			// fenced, and an earlier turn reads it again with the tool.
			parts = append(parts, fmt.Sprintf("finance transaction %s (posted on %s, %s %s): described below when it was pointed at in this turn, else read it with the finance tool (transactions with finance_transaction_ids); act on it by that id with the same tool if asked, as categorize_transaction does",
				reference.FinanceTransactionID, reference.PostedOn, reference.Amount, reference.CurrencyCode))
		}
		if reference.RecordingID != "" {
			// A recording, not a message: the turn it was pointed at carries
			// its summary fenced, and an earlier turn reads it with the tool.
			parts = append(parts, fmt.Sprintf("recording %s (%q): described below when it was pointed at in this turn, else read it with the recording tool (read with recording_id); read its words with the same tool (transcript) when the answer needs them",
				reference.RecordingID, reference.RecordingTitle))
		}
		if reference.PhotoID != "" {
			// A photo, not a message: the turn it was pointed at carries
			// what is known about it, and the picture is seen with the tool.
			parts = append(parts, fmt.Sprintf("photo %s (%q): described below when it was pointed at in this turn; look at the picture with the photo tool (look with photo_ids) and read its details with the same tool (read with photo_id) when the answer needs them",
				reference.PhotoID, reference.PhotoTitle))
		}
		if reference.FeedItemID != "" {
			// A card of the agent's feed, not a message: the turn it was
			// pointed at carries what it said.
			parts = append(parts, fmt.Sprintf("feed card %s (%q): described below when it was pointed at in this turn; \"this\" is the card, which you posted or which was posted for you",
				reference.FeedItemID, reference.FeedItemTitle))
		}
		if reference.QuotedText != "" {
			// A message of this conversation the person is answering: what
			// they write is about it, and "this" or "that" means it.
			whose := "your earlier answer"
			if reference.QuotedRole == string(llm.RoleUser) {
				whose = "their own earlier message"
			}
			line := "replying to " + whose
			if reference.AgentMessageID != "" {
				line += " (agent_message_id " + reference.AgentMessageID + ")"
			}
			parts = append(parts, fmt.Sprintf("%s, which said: %q", line, reference.QuotedText))
		}
		if len(parts) > 0 {
			lines = append(lines, "- "+strings.Join(parts, ", "))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "<references>\nThe person points at these; \"this\" means them. Read a message with mail_read before answering about it.\n" + strings.Join(lines, "\n") + "\n</references>"
}

// savedUserTurn starts with exactly what a restart will read. Reference
// details follow the latest results, but a file stays beside its message.
func (self *AskRun) savedUserTurn(ctx context.Context, settings *AskSettings, saved *models.AgentMessage) llm.ChatMessage {
	text := strings.TrimSuffix(personText(settings), settings.Message)
	details := turnDetails(ctx, nil, nil, strings.TrimSpace(text), nil, nil, settings.References)
	if details.Content != "" {
		self.turnContext = append(self.turnContext, details)
	}
	if len(settings.Attachments) > 0 || len(settings.Pictures) > 0 {
		self.keepTurnFiles(saved.ID, userTurn(ctx, self.agent.settings.Storage, "", settings.Attachments, settings.Pictures, nil))
	}
	return llm.ChatMessage{Role: llm.RoleUser, Content: historyTurn(saved), SourceID: saved.ID}
}

// keepTurnFiles attaches the bytes to the saved row for this run alone.
func (self *AskRun) keepTurnFiles(messageId string, files llm.ChatMessage) {
	if self.filesAfter == nil {
		self.filesAfter = make(map[string]llm.ChatMessage)
	}
	self.filesAfter[messageId] = files
}

// withTurnFiles also works when a concurrent compaction reloaded the rows.
func (self *AskRun) withTurnFiles(history []llm.ChatMessage) []llm.ChatMessage {
	if len(self.filesAfter) == 0 {
		return history
	}
	messages := make([]llm.ChatMessage, 0, len(history)+len(self.filesAfter))
	for _, message := range history {
		messages = append(messages, message)
		if files, ok := self.filesAfter[message.SourceID]; ok {
			messages = append(messages, files)
		}
	}
	return messages
}

// userTurn is the person's message as the model is given it in the turn it
// was said: the references, a finance transaction pointed at described, the text, the text files read out, the files
// it cannot open named, and the pictures as image parts.
//
// pictures are images the caller carries itself rather than files of the
// person's, and they are put in the same place by the same rules: a night
// that has fetched an attachment's bytes out of the store hands them here
// instead of building a message of its own.
func userTurn(ctx context.Context, store storage.Storage, text string, attachments []*models.AgentAttachment, pictures []llm.ContentPart, references []models.AgentReference) llm.ChatMessage {
	var blocks []string
	if lines := referenceLines(references); lines != "" {
		blocks = append(blocks, lines)
	}
	return turnDetails(ctx, store, blocks, text, attachments, pictures, references)
}

func turnDetails(ctx context.Context, store storage.Storage, blocks []string, text string, attachments []*models.AgentAttachment, pictures []llm.ContentPart, references []models.AgentReference) llm.ChatMessage {
	for _, reference := range references {
		if reference.FinanceTransactionContext != "" {
			blocks = append(blocks, reference.FinanceTransactionContext)
		}
		if reference.RecordingContext != "" {
			blocks = append(blocks, reference.RecordingContext)
		}
		if reference.PhotoContext != "" {
			blocks = append(blocks, reference.PhotoContext)
		}
		if reference.FeedItemContext != "" {
			blocks = append(blocks, reference.FeedItemContext)
		}
	}
	if text != "" {
		blocks = append(blocks, text)
	}
	var images []llm.ContentPart
	var named []models.AgentAttachment
	for _, attachment := range attachments {
		switch {
		case IsImageAttachment(attachment.ContentType) && attachment.Size <= attachmentImageBytes && store != nil:
			content, err := store.GetFile(ctx, attachment.ID)
			if err != nil {
				named = append(named, *attachment)
				continue
			}
			images = append(images, llm.ContentPart{Type: "image", MediaType: attachment.ContentType, Data: content})
			blocks = append(blocks, fmt.Sprintf("[picture attached: %s]", describeAttachment(attachment)))
		case attachment.Text != "":
			blocks = append(blocks, attachmentTextBlock(attachment))
		default:
			named = append(named, *attachment)
		}
	}
	if len(named) > 0 {
		blocks = append(blocks, attachmentLines(named)+"\nYou cannot open these kinds of file; if what is in one matters, ask the person.")
	}
	// After the person's own: what the caller passes is never what somebody
	// uploaded.
	images = append(images, pictures...)
	message := llm.ChatMessage{Role: llm.RoleUser, Content: strings.Join(blocks, "\n\n")}
	if len(images) > 0 {
		// A provider refuses a request that holds a text without words.
		if message.Content != "" {
			message.Parts = append(message.Parts, llm.ContentPart{Type: "text", Text: message.Content})
		}
		message.Parts = append(message.Parts, images...)
	}
	return message
}

// historyTurn is the same message as earlier turns carry it: references and
// text, and every file by name.
func historyTurn(message *models.AgentMessage) string {
	var blocks []string
	if lines := referenceLines(message.References); lines != "" {
		blocks = append(blocks, lines)
	}
	// A voice message is its recording and its words; the file is not
	// something the model can open, so it is not listed as one.
	if message.IsVoiceMessage {
		blocks = append(blocks, message.WordsForReading())
		return strings.Join(blocks, "\n\n")
	}
	blocks = append(blocks, message.Content)
	if lines := attachmentLines(message.Attachments); lines != "" {
		blocks = append(blocks, lines)
	}
	return strings.Join(blocks, "\n\n")
}

// deleteAttachments removes rows and bytes.
func deleteAttachments(ctx context.Context, tx db.Transaction, store storage.Storage, attachments []*models.AgentAttachment) error {
	for _, attachment := range attachments {
		if err := tx.DeleteAgentAttachment(attachment.ID); err != nil {
			return err
		}
		if store != nil {
			if err := store.DeleteFile(ctx, attachment.ID); err != nil {
				log.Warningf("cannot remove the bytes of attachment %q: %s", attachment.ID, err)
			}
		}
	}
	return nil
}

// ForgetAttachments removes every file a person's agent holds, for the
// person forgetting their agent.
func ForgetAttachments(ctx context.Context, tx db.Transaction, store storage.Storage, agentId string) error {
	attachments, err := tx.ListAgentAttachments(agentId, "")
	if err != nil {
		return err
	}
	return deleteAttachments(ctx, tx, store, attachments)
}

// scavengeAttachments removes what was uploaded and never sent.
func (self *Agent) scavengeAttachments(ctx context.Context, tx db.Transaction, now time.Time) error {
	orphans, err := tx.ListOrphanAgentAttachments(now.Add(-orphanAttachmentAge))
	if err != nil {
		return err
	}
	return deleteAttachments(ctx, tx, self.settings.Storage, orphans)
}
