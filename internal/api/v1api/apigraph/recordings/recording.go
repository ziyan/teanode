package recordings

import (
	"context"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/config"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/models"
)

// RecordingQuery exposes the owner's library and recoverable upload receipts.
type RecordingQuery interface {
	ListRecordings(context.Context, ListRecordingsArguments) ([]*models.Recording, error)
	ReadRecording(context.Context, RecordingArguments) (*RecordingView, error)
	ReadRecordingLimits(context.Context) (*RecordingLimitsView, error)
}

// RecordingMutation manages evidence metadata without submitting a user turn.
type RecordingMutation interface {
	CreateRecording(context.Context, CreateRecordingArguments) (*models.Recording, error)
	CreateRecordingMedia(context.Context, CreateRecordingMediaArguments) (*models.RecordingMedia, error)
	UpdateRecordingCapture(context.Context, UpdateRecordingCaptureArguments) (*models.Recording, error)
	DeleteRecording(context.Context, RecordingArguments) (bool, error)
}

// ListRecordingsArguments pages by the last server recording identifier.
type ListRecordingsArguments struct {
	BeforeRecordingID string `json:"beforeRecordingId"`
	PageSize          int    `json:"pageSize"`
	// SearchText keeps recordings whose title, summary or transcript contains it.
	SearchText string `json:"searchText" graphapi:"nullable"`
}

// RecordingArguments names one account-owned source.
type RecordingArguments struct {
	RecordingID string `json:"recordingId"`
}

// RecordingView includes media and durable receipts for upload recovery.
type RecordingView struct {
	Recording      *models.Recording                `json:"recording"`
	MediaFiles     []*models.RecordingMedia         `json:"mediaFiles"`
	UploadParts    []*models.RecordingMediaPart     `json:"uploadParts"`
	TranscriptRuns []*models.RecordingTranscriptRun `json:"transcriptRuns"`
}

// RecordingLimitsView gives clients transport and original-media limits.
type RecordingLimitsView struct {
	MaximumMediaBytes               int64  `json:"maximumMediaBytes"`
	MaximumAccountBytes             int64  `json:"maximumAccountBytes"`
	UploadPartBytes                 int64  `json:"uploadPartBytes"`
	IsTranscriptionAvailable        bool   `json:"isTranscriptionAvailable"`
	TranscriptionUnavailableMessage string `json:"transcriptionUnavailableMessage"`
	TranscriptionProviderModelName  string `json:"transcriptionProviderModelName"`
}

// CreateRecordingArguments uses a stable local identifier for lost-response retries.
type CreateRecordingArguments struct {
	ClientRecordingID string                 `json:"clientRecordingId"`
	RecordingTitle    string                 `json:"recordingTitle"`
	RecordingOrigin   models.RecordingOrigin `json:"recordingOrigin"`
}

// CreateRecordingMediaArguments declares unchanged bytes and their timeline.
type CreateRecordingMediaArguments struct {
	RecordingID         string `json:"recordingId"`
	ClientMediaID       string `json:"clientMediaId"`
	OriginalFilename    string `json:"originalFilename"`
	OriginalContentType string `json:"originalContentType"`
	OriginalSizeBytes   int64  `json:"originalSizeBytes"`
	OriginalSHA256      string `json:"originalSha256"`
	TimelineStartMS     int64  `json:"timelineStartMS"`
	MediaDurationMS     int64  `json:"mediaDurationMS"`
}

// UpdateRecordingCaptureArguments preserves capture history under a generation check.
type UpdateRecordingCaptureArguments struct {
	RecordingID           string                       `json:"recordingId"`
	ExpectedGeneration    int64                        `json:"expectedGeneration"`
	RecordingCaptureState models.RecordingCaptureState `json:"recordingCaptureState"`
	TimelineDurationMS    int64                        `json:"timelineDurationMS"`
	CaptureGaps           []models.RecordingGap        `json:"captureGaps"`
}

func (self *RecordingResolver) recordingLimits() (*RecordingLimitsView, error) {
	return &RecordingLimitsView{MaximumMediaBytes: config.MaxRecordingMediaBytes, MaximumAccountBytes: config.MaxRecordingAccountBytes, UploadPartBytes: models.RecordingUploadPartBytes}, nil
}

func (self *RecordingResolver) ListRecordings(ctx context.Context, arguments ListRecordingsArguments) ([]*models.Recording, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	pageSize := arguments.PageSize
	if pageSize == 0 {
		pageSize = 50
	}
	recordings, err := api.ContextTransaction(ctx).ListRecordings(principal.User.ID, arguments.BeforeRecordingID, arguments.SearchText, pageSize)
	return recordings, graphaccess.TranslateError(err)
}

func (self *RecordingResolver) ReadRecording(ctx context.Context, arguments RecordingArguments) (*RecordingView, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	transaction := api.ContextTransaction(ctx)
	source, err := transaction.GetRecording(principal.User.ID, arguments.RecordingID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	mediaFiles, err := transaction.ListRecordingMedia(principal.User.ID, source.ID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	uploadParts := []*models.RecordingMediaPart{}
	for _, media := range mediaFiles {
		parts, err := transaction.ListRecordingMediaParts(principal.User.ID, media.ID)
		if err != nil {
			return nil, graphaccess.TranslateError(err)
		}
		uploadParts = append(uploadParts, parts...)
	}
	transcriptRuns, err := transaction.ListRecordingTranscriptRuns(principal.User.ID, source.ID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	return &RecordingView{Recording: source, MediaFiles: mediaFiles, UploadParts: uploadParts, TranscriptRuns: transcriptRuns}, nil
}

func (self *RecordingResolver) ReadRecordingLimits(ctx context.Context) (*RecordingLimitsView, error) {
	if _, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse); err != nil {
		return nil, err
	}
	owner, err := self.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	limits, err := self.recordingLimits()
	if err != nil {
		return nil, err
	}
	limits.TranscriptionProviderModelName = self.Config.Current().Agent.Models.Transcription
	limits.TranscriptionUnavailableMessage = "Recording transcription is off. An operator can choose a model with speaker attribution."
	if worker := self.AgentWorker(); worker != nil {
		limits.IsTranscriptionAvailable, limits.TranscriptionUnavailableMessage, err = worker.Recordings().RecordingTranscriptionAvailability(api.ContextTransaction(ctx), owner.ID)
		if err != nil {
			return nil, graphaccess.TranslateError(err)
		}
	}
	return limits, nil
}

func (self *RecordingResolver) CreateRecording(ctx context.Context, arguments CreateRecordingArguments) (*models.Recording, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	source, err := api.ContextTransaction(ctx).CreateRecording(&models.Recording{UserID: principal.User.ID, ClientRecordingID: arguments.ClientRecordingID, RecordingTitle: arguments.RecordingTitle, RecordingOrigin: arguments.RecordingOrigin})
	return source, graphaccess.TranslateError(err)
}

func (self *RecordingResolver) CreateRecordingMedia(ctx context.Context, arguments CreateRecordingMediaArguments) (*models.RecordingMedia, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	limits, err := self.recordingLimits()
	if err != nil {
		return nil, err
	}
	media, err := api.ContextTransaction(ctx).CreateRecordingMedia(principal.User.ID, &models.RecordingMedia{RecordingID: arguments.RecordingID, ClientMediaID: arguments.ClientMediaID, OriginalFilename: arguments.OriginalFilename, OriginalContentType: arguments.OriginalContentType, OriginalSizeBytes: arguments.OriginalSizeBytes, OriginalSHA256: arguments.OriginalSHA256, TimelineStartMS: arguments.TimelineStartMS, MediaDurationMS: arguments.MediaDurationMS}, limits.MaximumMediaBytes, limits.MaximumAccountBytes)
	return media, graphaccess.TranslateError(err)
}

func (self *RecordingResolver) UpdateRecordingCapture(ctx context.Context, arguments UpdateRecordingCaptureArguments) (*models.Recording, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return nil, err
	}
	if principal.User == nil {
		return nil, api.ErrNotLoggedIn
	}
	previous, err := api.ContextTransaction(ctx).GetRecording(principal.User.ID, arguments.RecordingID)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	source, err := api.ContextTransaction(ctx).UpdateRecordingCapture(principal.User.ID, arguments.RecordingID, arguments.ExpectedGeneration, arguments.RecordingCaptureState, arguments.TimelineDurationMS, arguments.CaptureGaps)
	if err != nil {
		return nil, graphaccess.TranslateError(err)
	}
	if source.RecordingCaptureState == models.RecordingCaptureStopped && previous.RecordingCaptureState != models.RecordingCaptureStopped {
		if worker := self.AgentWorker(); worker != nil {
			if err := worker.Recordings().FinishRecordingCapture(api.ContextTransaction(ctx), principal.User.ID, source.ID); err != nil {
				return nil, graphaccess.TranslateError(err)
			}
		}
	}
	return source, nil
}

func (self *RecordingResolver) DeleteRecording(ctx context.Context, arguments RecordingArguments) (bool, error) {
	principal, err := graphaccess.RequirePermission(ctx, models.PermissionAgentUse)
	if err != nil {
		return false, err
	}
	if principal.User == nil {
		return false, api.ErrNotLoggedIn
	}
	err = api.ContextTransaction(ctx).DeleteRecording(principal.User.ID, arguments.RecordingID)
	return err == nil, graphaccess.TranslateError(err)
}
