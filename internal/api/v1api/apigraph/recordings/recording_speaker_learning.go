package recordings

import (
	"context"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/models"
)

type ResumeRecordingLearningArguments struct {
	RecordingID              string `json:"recordingId"`
	ExpectedSourceGeneration int64  `json:"expectedSourceGeneration"`
}

func (self *RecordingResolver) ResumeRecordingLearning(ctx context.Context, arguments ResumeRecordingLearningArguments) (*models.RecordingLearningView, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return nil, err
	}
	learning, err := api.ContextTransaction(ctx).ResumeRecordingLearning(userId, arguments.RecordingID, arguments.ExpectedSourceGeneration)
	return learning, graphaccess.TranslateError(err)
}

func (self *RecordingResolver) ReadRecordingLearning(ctx context.Context, arguments RecordingArguments) (*models.RecordingLearningView, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return nil, err
	}
	learning, err := api.ContextTransaction(ctx).ReadRecordingLearning(userId, arguments.RecordingID)
	return learning, graphaccess.TranslateError(err)
}
