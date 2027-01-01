package recordings_test

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	recordingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/recordings"
	"github.com/ziyan/teanode/internal/models"
)

func TestRecordingOperationsRefuseAnonymousAndMissingGrant(test *testing.T) {
	test.Parallel()
	resolver := newResolver(test, nil, nil, nil, nil)
	operations := map[string]func(context.Context) error{
		"read-playback": func(ctx context.Context) error {
			_, err := resolver.ReadRecordingPlayback(ctx, recordingapi.RecordingPlaybackArguments{})
			return err
		},
		"prepare-playback": func(ctx context.Context) error {
			_, err := resolver.PrepareRecordingPlayback(ctx, recordingapi.RecordingPlaybackArguments{})
			return err
		},
		"timeline": func(ctx context.Context) error {
			_, err := resolver.ReadRecordingTranscriptTimeline(ctx, recordingapi.ReadRecordingTranscriptTimelineArguments{})
			return err
		},
		"text": func(ctx context.Context) error {
			_, err := resolver.CorrectRecordingTranscriptText(ctx, recordingapi.CorrectRecordingTranscriptTextArguments{})
			return err
		},
		"transcript": func(ctx context.Context) error {
			_, err := resolver.ReadRecordingTranscript(ctx, recordingapi.ReadRecordingTranscriptArguments{})
			return err
		},
		"request": func(ctx context.Context) error {
			_, err := resolver.RequestRecordingTranscription(ctx, recordingapi.RequestRecordingTranscriptionArguments{})
			return err
		},
		"cancel": func(ctx context.Context) error {
			_, err := resolver.CancelRecordingTranscription(ctx, recordingapi.RecordingTranscriptArguments{})
			return err
		},
		"retry": func(ctx context.Context) error {
			_, err := resolver.RetryRecordingTranscription(ctx, recordingapi.RecordingTranscriptArguments{})
			return err
		},
		"attachment": func(ctx context.Context) error {
			_, err := resolver.ImportRecordingAttachment(ctx, recordingapi.ImportRecordingAttachmentArguments{})
			return err
		},
		"metadata": func(ctx context.Context) error {
			_, err := resolver.UpdateRecordingMetadata(ctx, recordingapi.UpdateRecordingMetadataArguments{})
			return err
		},
		"speakers": func(ctx context.Context) error {
			_, err := resolver.ReadRecordingSpeakers(ctx, recordingapi.RecordingArguments{})
			return err
		},
		"learning": func(ctx context.Context) error {
			_, err := resolver.ReadRecordingLearning(ctx, recordingapi.RecordingArguments{})
			return err
		},
	}
	for operationName, operation := range operations {
		test.Run(operationName, func(test *testing.T) {
			for _, principal := range []*api.Principal{nil, {User: &models.User{ID: "fixture-owner"}, Permissions: models.NewEffectivePermissions(nil)}} {
				ctx := api.ContextWithPrincipal(test.Context(), principal)
				if err := operation(ctx); err == nil {
					test.Fatal("unauthorized recording operation reached worker or storage")
				}
			}
		})
	}
}
