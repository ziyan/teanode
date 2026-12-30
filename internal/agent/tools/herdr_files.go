package tools

import (
	"context"
	"slices"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// ResolveHerdrArtifacts checks the ownership and metadata of hosted files
// named in a coding transcript. The attached computer does not decide
// what the person can read from the server.
func ResolveHerdrArtifacts(ctx context.Context, database db.Database, agentId string, turns []*computer.HerdrTurn) error {
	var artifactIds []string
	for _, turn := range turns {
		for _, file := range turn.TurnFiles {
			if artifactId := computer.HerdrArtifactID(file.HerdrFileReference); artifactId != "" {
				artifactIds = append(artifactIds, artifactId)
			}
		}
	}
	if len(artifactIds) == 0 {
		return nil
	}
	artifacts := map[string]*models.AgentAttachment{}
	if err := database.TransactionContext(ctx, func(transaction db.Transaction) error {
		attachments, err := transaction.GetAgentAttachments(artifactIds)
		for _, attachment := range attachments {
			if isOwnedHerdrArtifact(attachment, agentId) {
				artifacts[attachment.ID] = attachment
			}
		}
		return err
	}); err != nil {
		return err
	}
	for _, turn := range turns {
		turn.TurnFiles = slices.DeleteFunc(turn.TurnFiles, func(file *computer.HerdrTurnFile) bool {
			artifactId := computer.HerdrArtifactID(file.HerdrFileReference)
			if artifactId == "" {
				return false
			}
			attachment := artifacts[artifactId]
			if attachment == nil {
				return true
			}
			file.FileName, file.FileContentType, file.FileByteCount = attachment.Name, attachment.ContentType, attachment.Size
			file.FilePath, file.HasThumbnail = "", false
			file.FileCreatedAt = &attachment.CreatedAt
			file.FileModifiedAt = nil
			return false
		})
	}
	return nil
}

// ReadHerdrArtifact reads one of the person's hosted artifacts.
func ReadHerdrArtifact(ctx context.Context, database db.Database, store storage.Storage, agentId, artifactId string) (*computer.HerdrFileResult, error) {
	var attachment *models.AgentAttachment
	if err := database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		attachment, err = transaction.GetAgentAttachment(artifactId)
		return err
	}); err != nil {
		return nil, err
	}
	if !isOwnedHerdrArtifact(attachment, agentId) || store == nil {
		return nil, errorprefix.Errorf("tools: no such coding artifact")
	}
	content, err := store.GetFile(ctx, attachment.ID)
	if err != nil {
		return nil, err
	}
	return &computer.HerdrFileResult{
		FileName: attachment.Name, FileContentType: attachment.ContentType, FileByteCount: int64(len(content)),
		FileContent: content, IsUnchanging: true,
	}, nil
}

func isOwnedHerdrArtifact(attachment *models.AgentAttachment, agentId string) bool {
	return attachment != nil && attachment.AgentID == agentId && attachment.MessageID == "artifact"
}
