package recordings

import (
	"context"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/models"
)

func (self *RecordingResolver) ReadRecordingReferenceInvalidations(ctx context.Context, arguments RecordingArguments) ([]*models.RecordingReferenceInvalidation, error) {
	userId, err := self.recordingSpeakerOwner(ctx)
	if err != nil {
		return nil, err
	}
	invalidations, err := api.ContextTransaction(ctx).ListRecordingReferenceInvalidations(userId, arguments.RecordingID)
	return invalidations, graphaccess.TranslateError(err)
}
