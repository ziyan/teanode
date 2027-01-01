package recordings

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
)

type ReadRecordingTranscriptPassageOffsetArguments struct {
	RecordingTranscriptRunID string `json:"recordingTranscriptRunId"`
	PassageStartMS           int64  `json:"passageStartMS"`
	PassageEndMS             int64  `json:"passageEndMS"`
}

func (self *RecordingResolver) ReadRecordingTranscriptPassageOffset(ctx context.Context, arguments ReadRecordingTranscriptPassageOffsetArguments) (int, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return 0, err
	}
	segmentOffset, err := api.ContextTransaction(ctx).ReadRecordingTranscriptPassageOffset(userId, arguments.RecordingTranscriptRunID, arguments.PassageStartMS, arguments.PassageEndMS)
	return segmentOffset, graphaccess.TranslateError(err)
}
