package db

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/models"
)

// The photos kept as documents: a picture that is mostly a whiteboard, notes
// or a paper document is transcribed, and the transcription is both a part of
// the photo (every client shows it) and a document of the agent's "photos"
// knowledge source, which dreams file into the memory graph. The document is
// made from the photo's own fields, so that putting a trashed photo back can
// make it again.

// The most a kept document's title and text hold, in characters.
const (
	MaximumPhotoDocumentTitleCharacters = 200
	MaximumPhotoDocumentTextCharacters  = 100000
)

// PhotoDocument is what the transcription job read from a picture.
type PhotoDocument struct {
	// Title names the document in a few words, and Text is everything
	// written in the picture, as Markdown.
	Title string
	Text  string

	// DocumentDate is the date the document says it is of, nil when it says
	// none. The knowledge document is filed at that date, else at the
	// photo's own.
	DocumentDate *time.Time
}

// PhotoKnowledgeOperation keeps the transcription of a photo kept as a
// document.
type PhotoKnowledgeOperation interface {
	// EnsurePhotoSource answers the agent's photos source, making it,
	// switched on, the first time. It has no schedule: nothing reads it from
	// anywhere, the documents are put in directly.
	EnsurePhotoSource(agentId string) (*models.AgentKnowledgeSource, error)

	// SetPhotoDocument keeps the transcription on a photo whose kind is kept
	// as a document, and files it as the document of the person's agent
	// named photo:<photoId>, replacing the one before. A photo in the trash
	// keeps the fields and has no document until it is put back. The photo's
	// search document is made again.
	SetPhotoDocument(userId, photoId string, document *PhotoDocument) error
}

func photoDocumentExternalId(photoId string) string {
	return "photo:" + photoId
}

func (self *transaction) EnsurePhotoSource(agentId string) (*models.AgentKnowledgeSource, error) {
	if agentId == "" {
		return nil, ErrInvalidArguments
	}
	// The agent's row is taken first, so that two callers making the source
	// do not both find none.
	if err := lockRow(self.tx, &agentModel{}, agentId); err != nil {
		return nil, err
	}
	sources, err := self.ListAgentSources(agentId)
	if err != nil {
		return nil, err
	}
	for _, source := range sources {
		if source.Kind == models.SourcePhoto {
			return source, nil
		}
	}
	return self.PutGeneratedAgentSource(&models.AgentKnowledgeSource{
		AgentID: agentId, Kind: models.SourcePhoto, Name: "photos", Enabled: true,
	})
}

func (self *transaction) SetPhotoDocument(userId, photoId string, document *PhotoDocument) error {
	if document == nil || userId == "" || photoId == "" || strings.TrimSpace(document.Title) == "" || strings.TrimSpace(document.Text) == "" ||
		utf8.RuneCountInString(document.Title) > MaximumPhotoDocumentTitleCharacters || utf8.RuneCountInString(document.Text) > MaximumPhotoDocumentTextCharacters {
		return ErrInvalidArguments
	}
	photo, err := self.LockPhoto(userId, photoId)
	if err != nil {
		return err
	}
	if !photo.PhotoDocumentKind.IsKeptAsDocument() {
		return ErrInvalidArguments
	}
	keptAt := photoNow()
	if err := self.tx.Model(&photoModel{}).Where("photo.id = ?", photoId).Updates(map[string]any{
		"document_title": document.Title, "document_text": document.Text, "document_kept_at": keptAt,
	}).Error; err != nil {
		return err
	}
	if err := self.refreshPhotoSearchDocumentsOf([]string{photoId}); err != nil {
		return err
	}
	if photo.TrashedAt != nil {
		return nil
	}
	photo.DocumentTitle, photo.DocumentText, photo.DocumentKeptAt = document.Title, document.Text, &keptAt
	return self.putPhotoKnowledgeDocuments(userId, []*models.Photo{photo}, map[string]*time.Time{photoId: document.DocumentDate})
}

// putPhotoKnowledgeDocuments files the photos' transcriptions as documents of
// the person's agent. A photo is filed at the date in documentDates when it
// has one, else at the date it sits at in the timeline. A person without an
// agent has nothing to file them into.
func (self *transaction) putPhotoKnowledgeDocuments(userId string, photos []*models.Photo, documentDates map[string]*time.Time) error {
	if len(photos) == 0 {
		return nil
	}
	agent, err := self.GetAgentByUser(userId)
	if err != nil || agent == nil {
		return err
	}
	source, err := self.EnsurePhotoSource(agent.ID)
	if err != nil {
		return err
	}
	for _, photo := range photos {
		text := strings.TrimSpace(photo.DocumentTitle + "\n\n" + photo.DocumentText)
		digest := sha256.Sum256([]byte(text))
		happenedAt := documentDates[photo.ID]
		if happenedAt == nil {
			happenedAt = photo.TakenAt
		}
		if happenedAt == nil {
			createdAt := photo.CreatedAt
			happenedAt = &createdAt
		}
		document, err := self.PutAgentDocument(&models.AgentDocument{
			AgentID: agent.ID, SourceID: source.ID, ExternalID: photoDocumentExternalId(photo.ID), Kind: models.DocumentFile,
			Title: photo.DocumentTitle, URL: "/photos/" + photo.ID, HappenedAt: happenedAt,
			Hash: hex.EncodeToString(digest[:]), Bytes: int64(len(text)), Private: true,
			Metadata: map[string]any{"photoId": photo.ID, "documentKind": string(photo.PhotoDocumentKind), "title": photo.DocumentTitle},
		})
		if err != nil {
			return err
		}
		chunks := photoDocumentChunks(text)
		if err := self.ReplaceAgentChunks(document, chunks); err != nil {
			return err
		}
	}
	return nil
}

// photoDocumentChunks cuts a transcription into chunks of at most
// models.ChunkCharacters characters, at the end of a line where it can, so
// that a long page is found by any part of it.
func photoDocumentChunks(text string) []*models.AgentChunk {
	chunks := []*models.AgentChunk{}
	current := []rune{}
	flush := func() {
		if piece := strings.TrimSpace(string(current)); piece != "" {
			chunks = append(chunks, &models.AgentChunk{Text: piece, Segmented: isSegmentable(piece)})
		}
		current = current[:0]
	}
	for _, line := range strings.SplitAfter(text, "\n") {
		lineRunes := []rune(line)
		for len(lineRunes) > models.ChunkCharacters {
			flush()
			current = append(current, lineRunes[:models.ChunkCharacters]...)
			lineRunes = lineRunes[models.ChunkCharacters:]
			flush()
		}
		if len(current)+len(lineRunes) > models.ChunkCharacters {
			flush()
		}
		current = append(current, lineRunes...)
	}
	flush()
	return chunks
}

// deletePhotoKnowledgeDocuments takes the documents of the photos out of
// whoever's knowledge they are filed in, and strikes the facts that cite
// them, so that what was said of a photo that is gone or no longer a
// document does not stay in the memory graph.
func (self *transaction) deletePhotoKnowledgeDocuments(photoIds []string) error {
	if len(photoIds) == 0 {
		return nil
	}
	externalIds := make([]string, 0, len(photoIds))
	for _, photoId := range photoIds {
		externalIds = append(externalIds, photoDocumentExternalId(photoId))
	}
	var documents []*agentDocumentModel
	if err := self.tx.Where(`"external_id" IN ? AND "source_id" IN (SELECT "id" FROM "agent_source" WHERE "kind" = ?)`, externalIds, models.SourcePhoto).Find(&documents).Error; err != nil {
		return err
	}
	documentIdsOf := map[string][]string{}
	for _, document := range documents {
		documentIdsOf[document.AgentID] = append(documentIdsOf[document.AgentID], document.ID)
	}
	for agentId, documentIds := range documentIdsOf {
		if err := self.reconcileDocuments(agentId, documentIds, "the photo this document was read from was removed or is no longer a document"); err != nil {
			return err
		}
		if err := self.tx.Where(`"agent_id" = ? AND "id" IN ?`, agentId, documentIds).Delete(&agentDocumentModel{}).Error; err != nil {
			return err
		}
	}
	return nil
}

// restorePhotoKnowledgeDocuments files the transcriptions again of the photos
// that were put back from the trash.
func (self *transaction) restorePhotoKnowledgeDocuments(userId string, photoIds []string) error {
	if len(photoIds) == 0 {
		return nil
	}
	var rows []photoModel
	if err := self.tx.Where("photo.user_id = ? AND photo.id IN ? AND photo.trashed_at IS NULL AND photo.document_kept_at IS NOT NULL", userId, photoIds).Find(&rows).Error; err != nil {
		return err
	}
	return self.putPhotoKnowledgeDocuments(userId, photosFromModels(rows), nil)
}
