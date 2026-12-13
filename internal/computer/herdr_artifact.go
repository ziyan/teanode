package computer

import (
	"encoding/json"
	"strings"

	"github.com/ziyan/teanode/internal/util/security"
)

const herdrArtifactReferencePrefix = "artifact:"

// HerdrArtifactID is the hosted attachment named by a turn's artifact reference.
func HerdrArtifactID(reference string) string {
	attachmentId, isArtifact := strings.CutPrefix(reference, herdrArtifactReferencePrefix)
	if !isArtifact || security.ValidateULID(attachmentId) != nil {
		return ""
	}
	return attachmentId
}

func herdrArtifactOf(text string) *HerdrTurnFile {
	var artifact struct {
		ArtifactID string `json:"artifact_id"`
		Title      string `json:"title"`
		Kind       string `json:"kind"`
		URL        string `json:"url"`
	}
	if json.Unmarshal([]byte(text), &artifact) != nil || security.ValidateULID(artifact.ArtifactID) != nil ||
		artifact.URL != "/api/v1/agent/attachments/"+artifact.ArtifactID {
		return nil
	}
	var contentType string
	switch artifact.Kind {
	case "html":
		contentType = "text/html"
	case "svg":
		contentType = "image/svg+xml"
	case "markdown":
		contentType = "text/markdown"
	default:
		return nil
	}
	return &HerdrTurnFile{
		HerdrFileReference: herdrArtifactReferencePrefix + artifact.ArtifactID,
		FileName:           firstCharacters(artifact.Title, 200),
		FileContentType:    contentType,
	}
}
