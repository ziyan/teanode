package db

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"mime"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/ziyan/teanode/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrRecordingDeleted prevents an offline retry from recreating a deleted capture.
var ErrRecordingDeleted = errors.New("db: recording was deleted")

// RecordingOperation owns recording manifests and durable part receipts.
type RecordingOperation interface {
	CreateRecording(*models.Recording) (*models.Recording, error)
	GetRecording(userId, recordingId string) (*models.Recording, error)
	LockRecording(userId, recordingId string) (*models.Recording, error)
	ListRecordings(userId, beforeId, searchText string, limit int) ([]*models.Recording, error)

	// ListRecordingsBetween is the person's recordings that were made from
	// from up to but not including until (by recordedAt, else by when it
	// arrived), earliest first and at most limit, not counting deleted ones.
	ListRecordingsBetween(userId string, from, until time.Time, limit int) ([]*models.Recording, error)
	UpdateRecordingCapture(userId, recordingId string, expectedGeneration int64, captureState models.RecordingCaptureState, durationMS int64, gaps []models.RecordingGap) (*models.Recording, error)
	CreateRecordingMedia(userId string, media *models.RecordingMedia, maximumMediaBytes, maximumAccountBytes int64) (*models.RecordingMedia, error)
	GetRecordingMedia(userId, mediaId string) (*models.RecordingMedia, error)
	ListRecordingMedia(userId, recordingId string) ([]*models.RecordingMedia, error)
	ListRecordingMediaParts(userId, mediaId string) ([]*models.RecordingMediaPart, error)
	PutRecordingMediaPart(userId string, part *models.RecordingMediaPart) (*models.RecordingMediaPart, error)
	CompleteRecordingMedia(userId, mediaId, verifiedSha256 string) (*models.RecordingMedia, bool, error)
	DeleteRecording(userId, recordingId string) error
	ListRecordingsForCleanup(limit int) ([]*models.Recording, error)
	ListRecordingMediaForCleanup(recordingId string) ([]*models.RecordingMedia, error)
	AdvanceRecordingMediaCleanup(recordingId, mediaId string, expectedPartIndex int) error
	FinishRecordingCleanup(recordingId string) error
}

type recordingModel struct {
	ID                   string
	UserID               *string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	RecordedAt           *time.Time
	ClientRecordingID    string
	RecordingTitle       string
	RecordingTitleSource models.RecordingTitleSource
	RecordingSummary     string
	// RecordingSummaryQueuedAt is when generation was last queued; recordings
	// without it are the ones the startup sweep still has to offer once.
	RecordingSummaryQueuedAt *time.Time
	RecordingOrigin          models.RecordingOrigin
	RecordingCaptureState    models.RecordingCaptureState
	TimelineDurationMS       int64
	CaptureGaps              []models.RecordingGap `gorm:"serializer:json"`
	SourceGeneration         int64
	// KnowledgeSyncedGeneration is the source generation the recording's
	// knowledge was last synced at. It is null until a change asks for a sync.
	KnowledgeSyncedGeneration *int64
	ChatCallID                *string
	DeletedAt                 *time.Time
	CleanupCompletedAt        *time.Time
}

func (recordingModel) TableName() string { return "recording" }

type recordingMediaModel models.RecordingMedia

func (recordingMediaModel) TableName() string { return "recording_media" }

type recordingPartModel models.RecordingMediaPart

func (recordingPartModel) TableName() string { return "recording_media_part" }

func recordingFromModel(row *recordingModel) *models.Recording {
	recordedAt := row.RecordedAt
	if recordedAt != nil {
		recordedAtUtc := recordedAt.UTC()
		recordedAt = &recordedAtUtc
	}
	return &models.Recording{ID: row.ID, UserID: optionalString(row.UserID), CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(), RecordedAt: recordedAt, ClientRecordingID: row.ClientRecordingID, RecordingTitle: row.RecordingTitle, RecordingTitleSource: row.RecordingTitleSource, RecordingSummary: row.RecordingSummary, RecordingOrigin: row.RecordingOrigin, RecordingCaptureState: row.RecordingCaptureState, TimelineDurationMS: row.TimelineDurationMS, CaptureGaps: row.CaptureGaps, SourceGeneration: row.SourceGeneration, ChatCallID: optionalString(row.ChatCallID), DeletedAt: row.DeletedAt}
}

func recordingMediaFromModel(row *recordingMediaModel) *models.RecordingMedia {
	media := models.RecordingMedia(*row)
	media.CreatedAt = media.CreatedAt.UTC()
	if media.VerifiedAt != nil {
		verifiedAt := media.VerifiedAt.UTC()
		media.VerifiedAt = &verifiedAt
	}
	return &media
}

func recordingPartFromModel(row *recordingPartModel) *models.RecordingMediaPart {
	part := models.RecordingMediaPart(*row)
	part.StoredAt = part.StoredAt.UTC()
	return &part
}

func (self *transaction) CreateRecording(recording *models.Recording) (*models.Recording, error) {
	if recording == nil || recording.UserID == "" || strings.TrimSpace(recording.ClientRecordingID) == "" || len(recording.ClientRecordingID) > 128 || len(recording.RecordingTitle) > 255 {
		return nil, ErrInvalidArguments
	}
	switch recording.RecordingOrigin {
	case models.RecordingOriginCapture, models.RecordingOriginAudioImport, models.RecordingOriginVideoImport:
	default:
		return nil, ErrInvalidArguments
	}
	var owner userModel
	if err := self.tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", recording.UserID).Take(&owner).Error; err != nil {
		return nil, err
	}
	var existing recordingModel
	err := self.tx.Where("user_id = ? AND client_recording_id = ?", recording.UserID, recording.ClientRecordingID).Take(&existing).Error
	if err == nil {
		if existing.DeletedAt != nil {
			return nil, ErrRecordingDeleted
		}
		if existing.RecordingOrigin != recording.RecordingOrigin {
			return nil, ErrAlreadyExists
		}
		return recordingFromModel(&existing), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var recordingCount int64
	if err := self.tx.Model(&recordingModel{}).Where("user_id = ? AND deleted_at IS NULL", recording.UserID).Count(&recordingCount).Error; err != nil {
		return nil, err
	}
	if recordingCount >= 5000 {
		return nil, ErrTooMuchAsked
	}
	captureState := models.RecordingCaptureImported
	if recording.RecordingOrigin == models.RecordingOriginCapture {
		captureState = models.RecordingCaptureActive
	}
	recordingTitle := strings.TrimSpace(recording.RecordingTitle)
	recordingTitleSource := models.RecordingTitleSourceNone
	if recordingTitle != "" {
		recordingTitleSource = models.RecordingTitleSourceUser
	}
	row := recordingModel{ID: newId(), UserID: new(recording.UserID), CreatedAt: time.Now().UTC().Truncate(time.Microsecond), UpdatedAt: time.Now().UTC().Truncate(time.Microsecond), ClientRecordingID: recording.ClientRecordingID, RecordingTitle: recordingTitle, RecordingTitleSource: recordingTitleSource, RecordedAt: recording.RecordedAt, RecordingOrigin: recording.RecordingOrigin, RecordingCaptureState: captureState, CaptureGaps: []models.RecordingGap{}, SourceGeneration: 1}
	if recording.ChatCallID != "" {
		row.ChatCallID = new(recording.ChatCallID)
	}
	if err := self.tx.Create(&row).Error; err != nil {
		return nil, err
	}
	return recordingFromModel(&row), nil
}

func (self *transaction) recordingOwned(userId, recordingId string, isLocked bool) (*models.Recording, error) {
	if userId == "" {
		return nil, ErrNotFound
	}
	query := self.tx.Where("id = ? AND user_id = ?", recordingId, userId)
	if isLocked {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var row recordingModel
	if err := query.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if row.DeletedAt != nil {
		return nil, ErrRecordingDeleted
	}
	return recordingFromModel(&row), nil
}
func (self *transaction) GetRecording(userId, recordingId string) (*models.Recording, error) {
	return self.recordingOwned(userId, recordingId, false)
}
func (self *transaction) LockRecording(userId, recordingId string) (*models.Recording, error) {
	if userId != "" {
		// A recording update can check its owner FK after locking the recording row.
		var lockedUserId string
		if err := self.tx.Raw(`SELECT id FROM "user" WHERE id = ? FOR KEY SHARE`, userId).Scan(&lockedUserId).Error; err != nil {
			return nil, err
		}
	}
	return self.recordingOwned(userId, recordingId, true)
}

// ListRecordings pages through the account's recordings, newest first. A
// search keeps those whose title, summary or transcribed or corrected text
// contains it, ignoring case. The transcribed text is the words a person reads
// in the latest completed version of each original: the accurate words where
// the second pass produced them, else the first pass's.
func (self *transaction) ListRecordings(userId, beforeId, searchText string, limit int) ([]*models.Recording, error) {
	if userId == "" {
		return nil, ErrNotFound
	}
	if limit < 1 || limit > 100 {
		return nil, ErrInvalidArguments
	}
	var rows []recordingModel
	query := self.tx.Where("user_id = ? AND deleted_at IS NULL", userId)
	if beforeId != "" {
		query = query.Where("id < ?", beforeId)
	}
	if searchText = strings.TrimSpace(searchText); searchText != "" {
		if len(searchText) > 200 {
			return nil, ErrInvalidArguments
		}
		pattern := "%" + escapeLike(searchText) + "%"
		query = query.Where(`recording_title ILIKE @pattern OR recording_summary ILIKE @pattern
			OR EXISTS (SELECT 1 FROM recording_transcript_segment JOIN recording_transcript_run ON recording_transcript_run.id = recording_transcript_segment.recording_transcript_run_id
				WHERE recording_transcript_run.recording_id = recording.id AND recording_transcript_run.recording_processing_state = @complete
					AND recording_transcript_run.id IN (SELECT DISTINCT ON (latest.recording_media_id) latest.id FROM recording_transcript_run latest
						WHERE latest.recording_id = recording.id AND latest.recording_processing_state = @complete ORDER BY latest.recording_media_id, latest.version_number DESC)
					AND COALESCE(NULLIF(recording_transcript_segment.accurate_transcript_text, ''), recording_transcript_segment.transcript_text) ILIKE @pattern)
			OR EXISTS (SELECT 1 FROM recording_transcript_text_correction
				WHERE recording_transcript_text_correction.recording_id = recording.id AND NOT recording_transcript_text_correction.is_removed AND recording_transcript_text_correction.corrected_transcript_text ILIKE @pattern)`,
			sql.Named("pattern", pattern), sql.Named("complete", models.RecordingProcessingComplete))
	}
	if err := query.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	recordings := make([]*models.Recording, 0, len(rows))
	for index := range rows {
		recordings = append(recordings, recordingFromModel(&rows[index]))
	}
	return recordings, nil
}

func (self *transaction) UpdateRecordingCapture(userId, recordingId string, expectedGeneration int64, captureState models.RecordingCaptureState, durationMS int64, gaps []models.RecordingGap) (*models.Recording, error) {
	recording, err := self.LockRecording(userId, recordingId)
	if err != nil {
		return nil, err
	}
	if recording.SourceGeneration != expectedGeneration {
		return nil, ErrAlreadyExists
	}
	switch captureState {
	case models.RecordingCaptureActive, models.RecordingCapturePaused, models.RecordingCaptureInterrupted, models.RecordingCaptureStopped, models.RecordingCaptureImported:
	default:
		return nil, ErrInvalidArguments
	}
	if durationMS < recording.TimelineDurationMS || len(gaps) > 10000 {
		return nil, ErrInvalidArguments
	}
	if recording.RecordingOrigin != models.RecordingOriginCapture {
		if captureState != models.RecordingCaptureImported || len(gaps) != 0 {
			return nil, ErrInvalidArguments
		}
	} else if captureState == models.RecordingCaptureImported || (recording.RecordingCaptureState == models.RecordingCaptureStopped && (captureState != models.RecordingCaptureStopped || durationMS != recording.TimelineDurationMS)) {
		return nil, ErrInvalidArguments
	}
	if len(gaps) < len(recording.CaptureGaps) {
		return nil, ErrInvalidArguments
	}
	for gapIndex, previousGap := range recording.CaptureGaps {
		nextGap := gaps[gapIndex]
		canExtendGap := gapIndex == len(recording.CaptureGaps)-1 && previousGap.GapEndMS == recording.TimelineDurationMS && (recording.RecordingCaptureState == models.RecordingCapturePaused || recording.RecordingCaptureState == models.RecordingCaptureInterrupted)
		if nextGap.GapID != previousGap.GapID || nextGap.GapStartMS != previousGap.GapStartMS || nextGap.RecordingGapReason != previousGap.RecordingGapReason || nextGap.GapEndMS < previousGap.GapEndMS || (!canExtendGap && nextGap.GapEndMS != previousGap.GapEndMS) {
			return nil, ErrInvalidArguments
		}
	}
	previousEndMS := int64(0)
	gapIds := map[string]bool{}
	for _, gap := range gaps {
		if gap.GapID == "" || len(gap.GapID) > 128 || gapIds[gap.GapID] || gap.GapStartMS < previousEndMS || gap.GapEndMS < gap.GapStartMS || gap.GapEndMS > durationMS || (gap.RecordingGapReason != models.RecordingGapPaused && gap.RecordingGapReason != models.RecordingGapInterrupted) {
			return nil, ErrInvalidArguments
		}
		gapIds[gap.GapID] = true
		previousEndMS = gap.GapEndMS
	}
	if gaps == nil {
		gaps = []models.RecordingGap{}
	}
	// Progress while the capture is still running (duration growing, a gap
	// extending, active and paused switching) leaves the generation alone: a
	// phone reports it every few seconds, and every speaker or text correction
	// refuses a stale generation, so bumping it would make naming a speaker
	// during capture fail. Only the move to stopped (or an import's own state)
	// changes what the transcript is built from.
	sourceGeneration := recording.SourceGeneration
	if captureState == models.RecordingCaptureImported || (captureState == models.RecordingCaptureStopped && recording.RecordingCaptureState != models.RecordingCaptureStopped) {
		sourceGeneration++
	}
	row := recordingModel{RecordingCaptureState: captureState, TimelineDurationMS: durationMS, CaptureGaps: gaps, SourceGeneration: sourceGeneration, UpdatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	if err := self.tx.Model(&recordingModel{}).Where("id = ?", recordingId).Select("recording_capture_state", "timeline_duration_ms", "capture_gaps", "source_generation", "updated_at").Updates(&row).Error; err != nil {
		return nil, err
	}
	return self.GetRecording(userId, recordingId)
}

func validRecordingSha256(digest string) bool {
	decoded, err := hex.DecodeString(digest)
	return err == nil && len(decoded) == 32 && digest == strings.ToLower(digest)
}

func (self *transaction) CreateRecordingMedia(userId string, media *models.RecordingMedia, maximumMediaBytes, maximumAccountBytes int64) (*models.RecordingMedia, error) {
	if media == nil || media.OriginalSizeBytes <= 0 || media.OriginalSizeBytes > maximumMediaBytes || maximumAccountBytes <= 0 || maximumMediaBytes <= 0 || media.OriginalSizeBytes > math.MaxInt64-models.RecordingUploadPartBytes || !validRecordingSha256(media.OriginalSHA256) || media.TimelineStartMS < 0 || media.MediaDurationMS < 0 || media.TimelineStartMS > math.MaxInt64-media.MediaDurationMS || media.ClientMediaID == "" || len(media.ClientMediaID) > 128 || media.OriginalFilename == "" || len(media.OriginalFilename) > 255 || (media.OriginalFilename == "." || media.OriginalFilename == ".." || filepath.Base(media.OriginalFilename) != media.OriginalFilename) || strings.ContainsAny(media.OriginalFilename, "\r\n\\") || len(media.OriginalContentType) > 128 || len(media.SpeakerUserID) > 32 || len(media.SpeakerName) > 100 || (media.SpeakerName != "" && media.SpeakerUserID == "") {
		return nil, ErrInvalidArguments
	}
	var owner userModel
	if err := self.tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userId).Take(&owner).Error; err != nil {
		return nil, err
	}
	recording, err := self.LockRecording(userId, media.RecordingID)
	if err != nil {
		return nil, err
	}
	mediaType, parameters, err := mime.ParseMediaType(media.OriginalContentType)
	if err != nil || len(parameters) != 0 || mediaType != media.OriginalContentType || strings.ContainsFunc(media.OriginalFilename, unicode.IsControl) {
		return nil, ErrInvalidArguments
	}
	if (recording.RecordingOrigin == models.RecordingOriginVideoImport && !strings.HasPrefix(mediaType, "video/")) || (recording.RecordingOrigin != models.RecordingOriginVideoImport && !strings.HasPrefix(mediaType, "audio/")) {
		return nil, ErrInvalidArguments
	}
	var previous recordingMediaModel
	err = self.tx.Where("recording_id = ? AND client_media_id = ?", media.RecordingID, media.ClientMediaID).Take(&previous).Error
	if err == nil {
		if previous.OriginalSHA256 != media.OriginalSHA256 || previous.OriginalSizeBytes != media.OriginalSizeBytes || previous.TimelineStartMS != media.TimelineStartMS || !sameRecordingMediaDuration(recording.RecordingOrigin, previous.MediaDurationMS, media.MediaDurationMS) || previous.OriginalContentType != media.OriginalContentType {
			return nil, ErrAlreadyExists
		}
		return recordingMediaFromModel(&previous), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var mediaCount int64
	if err := self.tx.Model(&recordingMediaModel{}).Where("recording_id = ?", media.RecordingID).Count(&mediaCount).Error; err != nil {
		return nil, err
	}
	if mediaCount >= 10000 {
		return nil, ErrTooMuchAsked
	}
	var reservedSizeBytes int64
	if err := self.tx.Table("recording_media").Select("COALESCE(SUM(original_size_bytes),0)").Joins("JOIN recording ON recording.id = recording_media.recording_id").Where("recording.user_id = ?", userId).Scan(&reservedSizeBytes).Error; err != nil {
		return nil, err
	}
	var derivedSizeBytes int64
	if err := self.tx.Table("recording_blob").Select("COALESCE(SUM(blob_size_bytes),0)").Joins("JOIN recording ON recording.id = recording_blob.recording_id").Where("recording.user_id = ?", userId).Scan(&derivedSizeBytes).Error; err != nil {
		return nil, err
	}
	if reservedSizeBytes > maximumAccountBytes-media.OriginalSizeBytes || derivedSizeBytes > maximumAccountBytes-media.OriginalSizeBytes-reservedSizeBytes {
		return nil, ErrTooMuchAsked
	}
	created := *media
	created.ID = newId()
	created.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	created.RecordingUploadState = models.RecordingUploadPending
	created.VerifiedAt = nil
	created.CleanupNextPartIndex = 0
	created.PartCount = int((media.OriginalSizeBytes + models.RecordingUploadPartBytes - 1) / models.RecordingUploadPartBytes)
	row := recordingMediaModel(created)
	if err := self.tx.Create(&row).Error; err != nil {
		return nil, err
	}
	return &created, nil
}

func (self *transaction) GetRecordingMedia(userId, mediaId string) (*models.RecordingMedia, error) {
	var row recordingMediaModel
	if err := self.tx.Where("id = ?", mediaId).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := self.GetRecording(userId, row.RecordingID); err != nil {
		return nil, err
	}
	return recordingMediaFromModel(&row), nil
}
func (self *transaction) ListRecordingMedia(userId, recordingId string) ([]*models.RecordingMedia, error) {
	if _, err := self.GetRecording(userId, recordingId); err != nil {
		return nil, err
	}
	return self.ListRecordingMediaForCleanup(recordingId)
}
func (self *transaction) ListRecordingMediaForCleanup(recordingId string) ([]*models.RecordingMedia, error) {
	var rows []recordingMediaModel
	if err := self.tx.Where("recording_id = ?", recordingId).Order("timeline_start_ms, created_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	media := make([]*models.RecordingMedia, 0, len(rows))
	for _, row := range rows {
		media = append(media, recordingMediaFromModel(&row))
	}
	return media, nil
}
func (self *transaction) ListRecordingMediaParts(userId, mediaId string) ([]*models.RecordingMediaPart, error) {
	if _, err := self.GetRecordingMedia(userId, mediaId); err != nil {
		return nil, err
	}
	var rows []recordingPartModel
	if err := self.tx.Where("recording_media_id = ?", mediaId).Order("part_index").Find(&rows).Error; err != nil {
		return nil, err
	}
	parts := make([]*models.RecordingMediaPart, 0, len(rows))
	for _, row := range rows {
		parts = append(parts, recordingPartFromModel(&row))
	}
	return parts, nil
}
func (self *transaction) PutRecordingMediaPart(userId string, part *models.RecordingMediaPart) (*models.RecordingMediaPart, error) {
	if part == nil || !validRecordingSha256(part.PartSHA256) {
		return nil, ErrInvalidArguments
	}
	media, err := self.GetRecordingMedia(userId, part.RecordingMediaID)
	if err != nil {
		return nil, err
	}
	if _, err := self.LockRecording(userId, media.RecordingID); err != nil {
		return nil, err
	}
	media, err = self.GetRecordingMedia(userId, part.RecordingMediaID)
	if err != nil {
		return nil, err
	}
	if part.PartSizeBytes <= 0 || media.PartSizeBytes(part.PartIndex) != part.PartSizeBytes {
		return nil, ErrInvalidArguments
	}
	var previous recordingPartModel
	err = self.tx.Where("recording_media_id = ? AND part_index = ?", media.ID, part.PartIndex).Take(&previous).Error
	if err == nil {
		if previous.PartSHA256 != part.PartSHA256 || previous.PartSizeBytes != part.PartSizeBytes {
			return nil, ErrAlreadyExists
		}
		return recordingPartFromModel(&previous), nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if media.RecordingUploadState != models.RecordingUploadPending {
		return nil, ErrAlreadyExists
	}
	created := *part
	created.StoredAt = time.Now().UTC().Truncate(time.Microsecond)
	row := recordingPartModel(created)
	if err := self.tx.Create(&row).Error; err != nil {
		return nil, err
	}
	return &created, nil
}
func (self *transaction) CompleteRecordingMedia(userId, mediaId, verifiedSha256 string) (*models.RecordingMedia, bool, error) {
	media, err := self.GetRecordingMedia(userId, mediaId)
	if err != nil {
		return nil, false, err
	}
	source, err := self.LockRecording(userId, media.RecordingID)
	if err != nil {
		return nil, false, err
	}
	media, err = self.GetRecordingMedia(userId, mediaId)
	if err != nil {
		return nil, false, err
	}
	if verifiedSha256 != media.OriginalSHA256 {
		return nil, false, ErrInvalidArguments
	}
	if media.RecordingUploadState == models.RecordingUploadComplete {
		return media, false, nil
	}
	parts, err := self.ListRecordingMediaParts(userId, mediaId)
	if err != nil {
		return nil, false, err
	}
	if len(parts) != media.PartCount {
		return nil, false, ErrInvalidArguments
	}
	for partIndex, part := range parts {
		if part.PartIndex != partIndex || part.PartSizeBytes != media.PartSizeBytes(partIndex) {
			return nil, false, ErrInvalidArguments
		}
	}
	verifiedAt := time.Now().UTC().Truncate(time.Microsecond)
	if err := self.tx.Model(&recordingMediaModel{}).Where("id = ?", mediaId).Updates(map[string]any{"recording_upload_state": models.RecordingUploadComplete, "verified_at": verifiedAt}).Error; err != nil {
		return nil, false, err
	}
	media.RecordingUploadState = models.RecordingUploadComplete
	media.VerifiedAt = &verifiedAt
	if err := self.extendImportedRecordingDuration(source); err != nil {
		return nil, false, err
	}
	return media, true, nil
}

// extendImportedRecordingDuration sets an imported recording's length to the
// end of its last verified original on the timeline, when that is longer than
// the stored length. Only a capture reports its own length, so without this an
// import would show no length at all. A capture is left alone.
func (self *transaction) extendImportedRecordingDuration(source *models.Recording) error {
	if source.RecordingOrigin == models.RecordingOriginCapture {
		return nil
	}
	var endMS int64
	if err := self.tx.Model(&recordingMediaModel{}).Where("recording_id = ? AND recording_upload_state = ?", source.ID, models.RecordingUploadComplete).Select("COALESCE(MAX(timeline_start_ms + media_duration_ms), 0)").Scan(&endMS).Error; err != nil {
		return err
	}
	if endMS <= source.TimelineDurationMS {
		return nil
	}
	// The length is filled in, not edited, so it does not advance the
	// source generation a person's edit is checked against.
	return self.tx.Model(&recordingModel{}).Where("id = ?", source.ID).Updates(map[string]any{"timeline_duration_ms": endMS, "updated_at": time.Now().UTC().Truncate(time.Microsecond)}).Error
}
func (self *transaction) DeleteRecording(userId, recordingId string) error {
	var owner userModel
	if err := self.tx.Raw("SELECT * FROM \"user\" WHERE id = ? FOR UPDATE", userId).Scan(&owner).Error; err != nil {
		return err
	}
	if err := self.lockRecordingReferenceDependents(userId, recordingId); err != nil {
		return err
	}
	recording, err := self.LockRecording(userId, recordingId)
	if errors.Is(err, ErrRecordingDeleted) {
		return nil
	}
	if err != nil {
		return err
	}
	references, err := self.ListRecordingVoiceReferences(userId, recordingId)
	if err != nil {
		return err
	}
	if err := self.invalidateRecordingVoiceReferences(userId, references, "The original voice-reference recording was deleted."); err != nil {
		return err
	}
	if err := self.tx.Model(&recordingVoiceReferenceModel{}).Where("recording_id = ?", recordingId).Update("is_revoked", true).Error; err != nil {
		return err
	}
	if err := self.ReconcileDeletedRecordingKnowledge(recordingId); err != nil {
		return err
	}
	// The speakers are forgotten now; their sample bytes are found by the
	// recording's blob rows, like every other derived byte.
	if err := self.tx.Where("recording_id = ?", recordingId).Delete(&recordingTemporarySpeakerModel{}).Error; err != nil {
		return err
	}
	if err := self.deleteRecordingLiveUtterances(recordingId); err != nil {
		return err
	}
	if err := self.deleteRecordingRunConversations(recordingId); err != nil {
		return err
	}
	// A deleted recording is shared with nobody; the reach query would not
	// find it, and a share row left behind would only be a name nobody can use.
	if err := self.tx.Where("recording_id = ?", recordingId).Delete(&recordingShareModel{}).Error; err != nil {
		return err
	}
	return self.tx.Model(&recordingModel{}).Where("id = ?", recordingId).Updates(map[string]any{"deleted_at": time.Now().UTC().Truncate(time.Microsecond), "source_generation": recording.SourceGeneration + 1}).Error
}

// deleteRecordingRunConversations deletes the run conversations of the model
// calls that read the recording's transcript: each stores the prompt it was
// given, and the prompt carries the transcript, which must not outlive the
// recording. A run conversation names the recording as its subject. Cleanup
// does this again, for a job that was still running when the recording was
// deleted and wrote its conversation after.
func (self *transaction) deleteRecordingRunConversations(recordingId string) error {
	var conversationIds []string
	if err := self.tx.Model(&agentConversationModel{}).
		Where("kind = ? AND subject_id = ? AND job_kind IN ?", string(models.AgentConversationRun), recordingId, []string{string(models.AgentJobRecordingTerms), string(models.AgentJobRecordingSummary)}).
		Pluck("id", &conversationIds).Error; err != nil {
		return err
	}
	for _, conversationId := range conversationIds {
		if err := self.DeleteAgentConversation(conversationId); err != nil {
			return err
		}
	}
	return nil
}

func (self *transaction) ListRecordingsForCleanup(limit int) ([]*models.Recording, error) {
	if limit < 1 || limit > 100 {
		return nil, ErrInvalidArguments
	}
	var rows []recordingModel
	if err := self.tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("user_id IS NULL OR (deleted_at IS NOT NULL AND cleanup_completed_at IS NULL)").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	recordings := make([]*models.Recording, 0, len(rows))
	for index := range rows {
		recordings = append(recordings, recordingFromModel(&rows[index]))
	}
	return recordings, nil
}
func (self *transaction) AdvanceRecordingMediaCleanup(recordingId, mediaId string, expectedPartIndex int) error {
	var recording recordingModel
	if err := self.tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND (deleted_at IS NOT NULL OR user_id IS NULL)", recordingId).Take(&recording).Error; err != nil {
		return err
	}
	updated := self.tx.Model(&recordingMediaModel{}).Where("id = ? AND recording_id = ? AND cleanup_next_part_index = ? AND cleanup_next_part_index < part_count", mediaId, recordingId, expectedPartIndex).Update("cleanup_next_part_index", expectedPartIndex+1)
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return ErrInvalidArguments
	}
	return nil
}

func (self *transaction) FinishRecordingCleanup(recordingId string) error {
	var row recordingModel
	if err := self.tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND (deleted_at IS NOT NULL OR user_id IS NULL)", recordingId).Take(&row).Error; err != nil {
		return err
	}
	if err := self.ReconcileDeletedRecordingKnowledge(recordingId); err != nil {
		return err
	}
	if err := self.deleteRecordingRunConversations(recordingId); err != nil {
		return err
	}
	var incompleteCount int64
	if err := self.tx.Model(&recordingMediaModel{}).Where("recording_id = ? AND cleanup_next_part_index < part_count", recordingId).Count(&incompleteCount).Error; err != nil {
		return err
	}
	var blobCount int64
	if err := self.tx.Model(&recordingBlobModel{}).Where("recording_id = ?", recordingId).Count(&blobCount).Error; err != nil {
		return err
	}
	if blobCount != 0 {
		return ErrInvalidArguments
	}
	if incompleteCount != 0 {
		return ErrInvalidArguments
	}
	if err := self.tx.Where("recording_id = ?", recordingId).Delete(&recordingKnowledgeDocumentModel{}).Error; err != nil {
		return err
	}
	if err := self.deleteRecordingLiveUtterances(recordingId); err != nil {
		return err
	}
	if err := self.tx.Where("recording_id = ?", recordingId).Delete(&recordingMediaModel{}).Error; err != nil {
		return err
	}
	if row.UserID == nil {
		return self.tx.Where("id = ?", recordingId).Delete(&row).Error
	}
	return self.tx.Model(&row).Updates(map[string]any{"recording_title": "", "capture_gaps": "[]", "cleanup_completed_at": time.Now().UTC().Truncate(time.Microsecond)}).Error
}

// RecordingPartFileID keeps even uncommitted part writes discoverable for cleanup.
func RecordingPartFileID(mediaId string, partIndex int) string {
	return fmt.Sprintf("recording-part-%d-%s", partIndex, mediaId)
}

// sameRecordingMediaDuration says whether a repeated media registration
// names the length already stored. An import is registered without a length
// and the server fills it in from the file, so a retry that still says zero
// is the same registration.
func sameRecordingMediaDuration(recordingOrigin models.RecordingOrigin, storedDurationMS, requestedDurationMS int64) bool {
	if storedDurationMS == requestedDurationMS {
		return true
	}
	return recordingOrigin != models.RecordingOriginCapture && requestedDurationMS == 0
}

func (self *transaction) ListRecordingsBetween(userId string, from, until time.Time, limit int) ([]*models.Recording, error) {
	if userId == "" {
		return nil, ErrNotFound
	}
	if limit < 1 || limit > 1000 || !from.Before(until) {
		return nil, ErrInvalidArguments
	}
	// A recording that says when it was made is placed there, one that does
	// not where it arrived, which is how the recording's own link dates it.
	var rows []recordingModel
	if err := self.tx.Where(`user_id = ? AND deleted_at IS NULL AND COALESCE(recorded_at, created_at) >= ? AND COALESCE(recorded_at, created_at) < ?`,
		userId, from, until).
		Order("COALESCE(recorded_at, created_at) ASC, id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	recordings := make([]*models.Recording, 0, len(rows))
	for index := range rows {
		recordings = append(recordings, recordingFromModel(&rows[index]))
	}
	return recordings, nil
}
