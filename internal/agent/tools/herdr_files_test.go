package tools

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type herdrArtifactDatabase struct {
	db.Database
	transaction *herdrArtifactTransaction
}

func (self herdrArtifactDatabase) TransactionContext(_ context.Context, read func(db.Transaction) error) error {
	return read(self.transaction)
}

type herdrArtifactTransaction struct {
	db.Transaction
	attachments []*models.AgentAttachment
}

func (self *herdrArtifactTransaction) GetAgentAttachments(_ []string) ([]*models.AgentAttachment, error) {
	return self.attachments, nil
}

func TestHerdrOnlyListsOwnedArtifacts(t *testing.T) {
	const ownedId = "01aaaaaaaaaaaaaaaaaaaaaaaa"
	const foreignId = "01bbbbbbbbbbbbbbbbbbbbbbbb"
	const uploadId = "01cccccccccccccccccccccccc"
	database := herdrArtifactDatabase{transaction: &herdrArtifactTransaction{attachments: []*models.AgentAttachment{
		{ID: ownedId, AgentID: "agent-one", MessageID: "artifact", Name: "layout.html", ContentType: "text/html", Size: 512},
		{ID: foreignId, AgentID: "agent-two", MessageID: "artifact"},
		{ID: uploadId, AgentID: "agent-one", MessageID: "message-one"},
	}}}
	turns := []*computer.HerdrTurn{
		{TurnID: "0:0", TurnFiles: []*computer.HerdrTurnFile{
			{HerdrFileReference: "artifact:" + ownedId, FileName: "unverified-name", FilePath: "/example/layout.html", HasThumbnail: true},
			{HerdrFileReference: "artifact:" + uploadId},
		}},
		{TurnID: "12:0", TurnFiles: []*computer.HerdrTurnFile{{HerdrFileReference: "artifact:" + foreignId}}},
	}
	if err := ResolveHerdrArtifacts(context.Background(), database, "agent-one", turns); err != nil {
		t.Fatal(err)
	}
	if len(turns[0].TurnFiles) != 1 || len(turns[1].TurnFiles) != 0 || turns[1].TurnID != "12:0" {
		t.Fatalf("unexpected files or missing page anchor: %+v", turns)
	}
	file := turns[0].TurnFiles[0]
	if file.FileName != "layout.html" || file.FileByteCount != 512 || file.FilePath != "" || file.HasThumbnail {
		t.Fatalf("artifact metadata did not come from the attachment: %+v", file)
	}
}
