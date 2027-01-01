package recordings_test

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	recordingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/recordings"
	"github.com/ziyan/teanode/internal/models"
)

func TestRecordingWorkerOperationsRequireAccountGrant(test *testing.T) {
	test.Parallel()
	resolver := newResolver(test, nil, nil, nil, nil)
	operations := []func(context.Context) error{
		func(ctx context.Context) error {
			_, err := resolver.ReadRecordingTranscript(ctx, recordingapi.ReadRecordingTranscriptArguments{})
			return err
		},
		func(ctx context.Context) error {
			_, err := resolver.RequestRecordingTranscription(ctx, recordingapi.RequestRecordingTranscriptionArguments{})
			return err
		},
		func(ctx context.Context) error {
			_, err := resolver.CancelRecordingTranscription(ctx, recordingapi.RecordingTranscriptArguments{})
			return err
		},
		func(ctx context.Context) error {
			_, err := resolver.ImportRecordingAttachment(ctx, recordingapi.ImportRecordingAttachmentArguments{})
			return err
		},
	}
	for _, principal := range []*api.Principal{nil, {User: &models.User{ID: "fixture-owner"}, Permissions: models.NewEffectivePermissions(nil)}} {
		ctx := api.ContextWithPrincipal(test.Context(), principal)
		for _, operation := range operations {
			if err := operation(ctx); err == nil {
				test.Fatal("unauthorized recording operation reached worker or storage")
			}
		}
	}
}
