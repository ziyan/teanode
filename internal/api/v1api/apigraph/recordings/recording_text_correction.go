package recordings

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

type RecordingTextCorrectionQuery interface {
	ReadRecordingTranscriptTextCorrections(context.Context, RecordingArguments) ([]*models.RecordingTranscriptTextCorrection, error)
}
type RecordingTextCorrectionMutation interface {
	CorrectRecordingTranscriptText(context.Context, CorrectRecordingTranscriptTextArguments) (*models.RecordingTranscriptTextCorrection, error)
	RemoveRecordingTranscriptTextCorrection(context.Context, RemoveRecordingTranscriptTextCorrectionArguments) (bool, error)
}
type CorrectRecordingTranscriptTextArguments struct {
	RecordingID                  string `json:"recordingId"`
	RecordingTranscriptSegmentID string `json:"recordingTranscriptSegmentId"`
	ExpectedSourceGeneration     int64  `json:"expectedSourceGeneration"`
	ClientCorrectionID           string `json:"clientCorrectionId"`
	CorrectedTranscriptText      string `json:"correctedTranscriptText"`
}
type RemoveRecordingTranscriptTextCorrectionArguments struct {
	RecordingID                         string `json:"recordingId"`
	RecordingTranscriptTextCorrectionID string `json:"recordingTranscriptTextCorrectionId"`
	ExpectedSourceGeneration            int64  `json:"expectedSourceGeneration"`
}

func (self *RecordingResolver) ReadRecordingTranscriptTextCorrections(ctx context.Context, arguments RecordingArguments) ([]*models.RecordingTranscriptTextCorrection, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return nil, err
	}
	corrections, err := api.ContextTransaction(ctx).ListRecordingTranscriptTextCorrections(userId, arguments.RecordingID)
	return corrections, graphaccess.TranslateError(err)
}
func (self *RecordingResolver) CorrectRecordingTranscriptText(ctx context.Context, arguments CorrectRecordingTranscriptTextArguments) (*models.RecordingTranscriptTextCorrection, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return nil, err
	}
	correction, err := api.ContextTransaction(ctx).CorrectRecordingTranscriptText(userId, db.RecordingTranscriptTextCorrectionInput{RecordingID: arguments.RecordingID, RecordingTranscriptSegmentID: arguments.RecordingTranscriptSegmentID, ClientCorrectionID: arguments.ClientCorrectionID, CorrectedTranscriptText: arguments.CorrectedTranscriptText, ExpectedSourceGeneration: arguments.ExpectedSourceGeneration})
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	if err := self.queueRecordingSummaryAfterEdit(ctx, userId, arguments.RecordingID); err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	return correction, nil
}
func (self *RecordingResolver) RemoveRecordingTranscriptTextCorrection(ctx context.Context, arguments RemoveRecordingTranscriptTextCorrectionArguments) (bool, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return false, err
	}
	err = api.ContextTransaction(ctx).RemoveRecordingTranscriptTextCorrection(userId, arguments.RecordingID, arguments.RecordingTranscriptTextCorrectionID, arguments.ExpectedSourceGeneration)
	if err != nil {
		return false, graphaccess.TranslateError(err)
	}
	if err := self.queueRecordingSummaryAfterEdit(ctx, userId, arguments.RecordingID); err != nil {
		return false, graphaccess.TranslateError(err)
	}
	return true, nil
}
