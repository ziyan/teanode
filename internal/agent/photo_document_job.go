package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The photo transcription job: a photo the description said is a whiteboard,
// notes or a paper document is read in full by a model, and what it read is
// kept on the photo (every client shows it), as a document of the person's
// knowledge for the dreams to file into their memory graph, and as a quiet
// card in the feed. The description's visible text is capped and unstructured;
// a document needs all of it, laid out.

const (
	// photoDocumentCardCharacters is how much of the photo's description a feed
	// card shows.
	photoDocumentCardCharacters = 300

	// photoDocumentFeedStackKey and photoDocumentFeedStackTitle stack the
	// day's kept documents in the feed.
	photoDocumentFeedStackKey   = "photo-documents"
	photoDocumentFeedStackTitle = "Kept documents"
)

// photoDocumentAnswer is what the model is asked for.
type photoDocumentAnswer struct {
	DocumentTitle string `json:"documentTitle"`
	DocumentText  string `json:"documentText"`
	DocumentDate  string `json:"documentDate"`
}

// QueuePhotoDocumentTranscription asks for a photo of the agent's person to
// be transcribed and kept. A photo already waiting for its job is not queued
// twice.
func (self *Agent) QueuePhotoDocumentTranscription(tx db.Transaction, agentId, photoId string) (*models.AgentJob, error) {
	return self.Enqueue(tx, models.AgentJobTranscribePhotoDocument, agentId, "", photoId)
}

// runTranscribePhotoDocument is the handler for a photo transcription job.
func (self *Agent) runTranscribePhotoDocument(ctx context.Context, run *Run) error {
	photoId, ownerId := run.Job.SubjectID, run.Owner.ID
	if self.PhotoDescriptionUnavailableMessage(run.Configuration()) != "" {
		return nil // the job is not tried again; describing the photo again queues it
	}
	var photo *models.Photo
	var preview *models.PhotoPreview
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		var err error
		if photo, err = tx.GetPhoto(ownerId, photoId); err != nil {
			return err
		}
		preview, err = tx.GetPhotoPreview(ownerId, photoId, models.PhotoPreviewLarge)
		if errors.Is(err, db.ErrNotFound) {
			preview, err = nil, nil
		}
		return err
	}); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil // the photo is gone
		}
		return err
	}
	// The photo may have been described again since the job was queued, as
	// something that is not kept, and a video has no page to read.
	if !photo.PhotoDocumentKind.IsKeptAsDocument() || photo.PhotoKind == models.PhotoKindVideo {
		return nil
	}
	if preview == nil {
		if photo.PhotoProcessingState == models.PhotoProcessingFailed {
			return nil
		}
		return errorprefix.Errorf("agent: the preview of photo %s is not made yet", photoId)
	}
	if run.Storage() == nil {
		return errorprefix.Errorf("agent: there is no storage to read the picture of the photo from")
	}
	content, err := run.Storage().GetFile(ctx, models.PhotoPreviewFileID(photoId, models.PhotoPreviewLarge))
	if err != nil {
		return errorprefix.Errorf("agent: the picture of photo %s cannot be read yet: %w", photoId, err)
	}
	if len(content) == 0 || len(content) > attachmentImageBytes {
		return nil // a picture a model cannot be shown stays described only
	}
	prompt, err := render("transcribe_photo_document.txt", map[string]any{
		"PersonName":   personName(run.Owner),
		"Language":     languageName(KnowledgeLanguage(run.Agent, run.Owner)),
		"DocumentKind": string(photo.PhotoDocumentKind),
	})
	if err != nil {
		return err
	}
	thinking, err := self.thinkAbout(ctx, run, "Transcribing a photo", prompt,
		[]llm.ContentPart{{Type: "image", MediaType: preview.ContentType, Data: content}}, noTools, 1, models.AgentJobTranscribePhotoDocument, config.AgentWorkScan)
	if err != nil {
		return err
	}
	// A taxpayer number in a form is kept nowhere: not in the transcription,
	// nor in the run, which keeps what the model answered.
	if thinking.Conversation != nil && finance.MaskTaxpayerNumbersInFile(thinking.Text) != thinking.Text {
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
			_, err := tx.RedactAgentConversationMessages(thinking.Conversation.ID, finance.MaskTaxpayerNumbersInFile)
			return err
		}); err != nil {
			return err
		}
	}
	answer := readModelAnswer[photoDocumentAnswer](thinking.Text, "documentTitle", "documentText")
	documentTitle := cutRunes(strings.Join(strings.Fields(finance.MaskTaxpayerNumbersInFile(answer.Value.DocumentTitle)), " "), db.MaximumPhotoDocumentTitleCharacters)
	documentText := cutRunes(strings.TrimSpace(finance.MaskTaxpayerNumbersInFile(answer.Value.DocumentText)), db.MaximumPhotoDocumentTextCharacters)
	if !answer.IsValid || documentTitle == "" || documentText == "" {
		problem := answer.Problem
		if answer.IsValid {
			problem = "the title or the text is empty"
		}
		// Asking again would ask the same: the photo stays described, and
		// not kept.
		self.retitle(ctx, run, thinking.Conversation, "Looked at a photo to keep it as a document, and could not tell what the answer said: "+problem)
		return nil
	}
	var documentDate *time.Time
	if parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(answer.Value.DocumentDate)); err == nil {
		documentDate = &parsed
	}
	isKept, isTrashed := false, false
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		// The person may have moved the photo, or it may have been described
		// again, while the model read it; the row is held while the document
		// is written, so that what was read of the old picture does not land
		// after that cleared it.
		current, err := tx.LockPhoto(ownerId, photoId)
		if err != nil {
			return err
		}
		if !current.PhotoDocumentKind.IsKeptAsDocument() || current.PlaceName != photo.PlaceName || current.IsLocationRemoved != photo.IsLocationRemoved {
			return nil
		}
		isKept, isTrashed = true, current.TrashedAt != nil
		return tx.SetPhotoDocument(ownerId, photoId, &db.PhotoDocument{Title: documentTitle, Text: documentText, DocumentDate: documentDate})
	}); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil // the photo was deleted while the model read it
		}
		return err
	}
	if !isKept {
		self.retitle(ctx, run, thinking.Conversation, "Read a photo that changed meanwhile, and kept nothing")
		return nil
	}
	// A photo in the trash is kept for when it is put back, and not announced.
	if !isTrashed {
		if err := self.postPhotoDocumentKept(ctx, run, photoId, documentTitle, photo.PhotoDescription); err != nil {
			return err
		}
	}
	self.retitle(ctx, run, thinking.Conversation, "Kept a photo as a document: "+cutRunes(documentTitle, 120))
	return nil
}

// postPhotoDocumentKept tells the person's feed, quietly, that a photo was
// kept as a document. The card is replaced when the photo is kept again.
func (self *Agent) postPhotoDocumentKept(ctx context.Context, run *Run, photoId, documentTitle, photoDescription string) error {
	card := &models.AgentFeedItem{
		FeedItemKind: models.FeedItemUpdate, FeedSourceKind: models.FeedSourceAgent, FeedUrgency: models.FeedUrgencyWhenever,
		// The stack's name says it was kept, over the title; the card says
		// what the picture is, and the photo, a tap away, has all its text.
		PictureSymbol: "doc.text.viewfinder", Title: documentTitle, Body: photoDocumentCardBody(photoDescription),
		FeedMedia:   []models.FeedMedia{{PhotoID: photoId}},
		CoalesceKey: "photo-document:" + photoId, FeedStackKey: photoDocumentFeedStackKey, FeedStackTitle: photoDocumentFeedStackTitle,
	}
	if _, _, err := self.PostFeedItem(ctx, &FeedPost{AgentID: run.Agent.ID, Item: card}); err != nil {
		return err
	}
	log.Noticef("agent %q kept photo %q as a document and said so in the feed", run.Agent.ID, photoId)
	return nil
}

// photoDocumentCardBody is the first sentence of the photo's description,
// at most photoDocumentCardCharacters of it: what the picture is, in a line,
// since the card is a pointer to the photo and not the document itself.
func photoDocumentCardBody(photoDescription string) string {
	sentence := strings.Join(strings.Fields(photoDescription), " ")
	// The first sentence ends at a full stop and a space, or at the full
	// stop of Chinese and Japanese, which has none after it.
	if end := strings.Index(sentence, ". "); end >= 0 {
		sentence = sentence[:end+1]
	}
	if end := strings.Index(sentence, "。"); end >= 0 {
		sentence = sentence[:end+len("。")]
	}
	return cutMarked(sentence, photoDocumentCardCharacters-1)
}
