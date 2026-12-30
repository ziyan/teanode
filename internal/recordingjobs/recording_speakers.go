package recordingjobs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/recording"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// CurateRecordingSpeakers derives clean references only from explicit confirmed intervals.
// Lack of suitable audio is a successful result with no new references.
func (self *Agent) CurateRecordingSpeakers(ctx context.Context, userId, recordingId string) error {
	files, hasStreaming := self.settings.Storage.(storage.StreamFiles)
	if !hasStreaming {
		return errorprefix.Errorf("agent: recording reference storage does not support streaming")
	}
	if err := self.curateRecordingTemporarySpeakers(ctx, userId, recordingId, files); err != nil {
		return err
	}
	var source *models.Recording
	var corrections []*models.RecordingSpeakerCorrection
	var references []*models.RecordingVoiceReference
	var temporarySpeakers []*models.RecordingTemporarySpeaker
	if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
		source, err = transaction.GetRecording(userId, recordingId)
		if err != nil {
			return err
		}
		corrections, err = transaction.ListRecordingSpeakerCorrections(userId, recordingId)
		if err != nil {
			return err
		}
		references, err = transaction.ListRecordingVoiceReferences(userId, recordingId)
		if err != nil {
			return err
		}
		temporarySpeakers, err = transaction.ListRecordingTemporarySpeakers(userId, recordingId)
		return err
	}); err != nil {
		return err
	}
	// Revoked rows remain as a durable refusal to select the same sample again.
	for _, reference := range references {
		if !reference.IsRevoked || reference.RecordingBlobID == "" {
			continue
		}
		if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) error {
			lockedReference, err := transaction.LockRevokedRecordingVoiceReferenceForCleanup(userId, recordingId, reference.ID)
			if errors.Is(err, db.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := files.DeleteFileEverywhere(ctx, lockedReference.RecordingBlobID); err != nil {
				return err
			}
			return transaction.DeleteRevokedRecordingVoiceReference(userId, recordingId, reference.ID)
		}); err != nil {
			return err
		}
	}
	maximumAccountBytes := int64(config.MaxRecordingAccountBytes)
	referenceCountByIdentity := map[string]int{}
	for _, reference := range references {
		if !reference.IsRevoked {
			referenceCountByIdentity[reference.SpeakerIdentityID]++
		}
	}
	for _, correction := range corrections {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if correction.IsRemoved || referenceCountByIdentity[correction.SpeakerIdentityID] >= 6 || correction.PassageEndMS-correction.PassageStartMS < 2400 {
			continue
		}
		if !isConfirmedAsOneSpeaker(correction, temporarySpeakers) {
			continue
		}
		hasOverride := false
		for _, later := range corrections {
			if later.RecordingMediaID == correction.RecordingMediaID && later.SourceGeneration > correction.SourceGeneration && later.PassageStartMS < correction.PassageEndMS && later.PassageEndMS > correction.PassageStartMS {
				hasOverride = true
				break
			}
		}
		if hasOverride {
			continue
		}
		var selectedRun *models.RecordingTranscriptRun
		var selectedAttempt *models.RecordingTranscriptionAttempt
		if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
			selectedRun, selectedAttempt, err = transaction.GetRecordingSpeakerEvidence(userId, recordingId, correction.RecordingTranscriptionAttemptID)
			return err
		}); err != nil {
			return err
		}
		if selectedRun == nil || selectedAttempt == nil || selectedRun.RecordingProcessingState != models.RecordingProcessingComplete || selectedAttempt.RecordingAttemptState != models.RecordingAttemptComplete {
			continue
		}
		clipStartMS := correction.PassageStartMS + 200
		clipEndMS := min(correction.PassageEndMS-200, clipStartMS+6000)
		canReuseVerifiedReference := false
		for _, existingReference := range references {
			if existingReference.IsRevoked || existingReference.RecordingBlobID == "" || existingReference.RecordingSpeakerCorrectionID != correction.ID || existingReference.PassageStartMS != clipStartMS || existingReference.PassageEndMS != clipEndMS {
				continue
			}
			if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) error {
				blob, err := transaction.GetRecordingBlob(userId, existingReference.RecordingBlobID)
				if err != nil {
					return err
				}
				canReuseVerifiedReference = blob.IsStoredVerified
				return nil
			}); err != nil {
				return err
			}
			if canReuseVerifiedReference {
				break
			}
		}
		if canReuseVerifiedReference {
			continue
		}
		var chunks []*models.RecordingAudioChunk
		hasOverlap := false
		if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
			hasOverlap, err = transaction.HasRecordingSpeakerOverlap(userId, selectedRun.ID, selectedAttempt.ID, correction.LocalSpeakerID, clipStartMS-200, clipEndMS+200)
			if err != nil {
				return err
			}
			chunks, err = transaction.ListRecordingAudioChunks(userId, selectedRun.ID)
			return err
		}); err != nil {
			return err
		}
		if hasOverlap {
			continue
		}
		var audioChunk *models.RecordingAudioChunk
		for _, chunk := range chunks {
			if chunk.ID == selectedAttempt.RecordingAudioChunkID && clipStartMS >= chunk.TimelineStartMS && clipEndMS <= chunk.TimelineStartMS+chunk.AudioDurationMS {
				audioChunk = chunk
				break
			}
		}
		if audioChunk == nil {
			continue
		}
		var audioBlob *models.RecordingBlob
		if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
			audioBlob, err = transaction.GetRecordingBlob(userId, audioChunk.RecordingBlobID)
			return err
		}); err != nil {
			return err
		}
		if !audioBlob.IsStoredVerified {
			continue
		}
		sampleOffsetBytes := 44 + (clipStartMS-audioChunk.TimelineStartMS)*recording.AudioSampleRateHz*2/1000
		clipSizeBytes := (clipEndMS - clipStartMS) * recording.AudioSampleRateHz * 2 / 1000
		samples, err := readRecordingPcm(ctx, files, audioBlob, sampleOffsetBytes, clipSizeBytes)
		if err != nil {
			return err
		}
		if !isCleanRecordingVoice(samples) {
			continue
		}
		waveBytes := recordingReferenceWave(samples)
		digest := sha256.Sum256(waveBytes)
		reference := &models.RecordingVoiceReference{RecordingID: recordingId, RecordingMediaID: correction.RecordingMediaID, RecordingTranscriptRunID: selectedRun.ID, RecordingSpeakerCorrectionID: correction.ID, SpeakerIdentityID: correction.SpeakerIdentityID, PassageStartMS: clipStartMS, PassageEndMS: clipEndMS, SourceGeneration: source.SourceGeneration}
		if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) (err error) {
			reference, err = transaction.CreateRecordingVoiceReference(userId, reference, &models.RecordingBlob{BlobSHA256: hex.EncodeToString(digest[:]), BlobSizeBytes: int64(len(waveBytes))}, int64(maximumAccountBytes))
			return err
		}); err != nil {
			if err == db.ErrTooMuchAsked {
				referenceCountByIdentity[correction.SpeakerIdentityID] = 6
				continue
			}
			return err
		}
		if reference.IsRevoked || reference.RecordingBlobID == "" {
			continue
		}
		referenceCountByIdentity[correction.SpeakerIdentityID]++
		// Reservation commits before bytes; a failed storage write retains a cleanup reference.
		if err := self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) error {
			// Revalidate the reservation with the same owner-before-source order as
			// paid admission and user reference mutations before locking blob rows.
			verificationReference := *reference
			verificationReference.SourceGeneration = source.SourceGeneration
			currentReference, err := transaction.CreateRecordingVoiceReference(userId, &verificationReference, &models.RecordingBlob{BlobSHA256: hex.EncodeToString(digest[:]), BlobSizeBytes: int64(len(waveBytes))}, int64(maximumAccountBytes))
			if err != nil {
				return err
			}
			if currentReference.IsRevoked || currentReference.RecordingBlobID != reference.RecordingBlobID {
				return db.ErrAlreadyExists
			}
			if err := files.PutFileStream(ctx, reference.RecordingBlobID, bytes.NewReader(waveBytes), int64(len(waveBytes))); err != nil {
				return err
			}
			return transaction.VerifyRecordingBlob(userId, reference.RecordingBlobID, hex.EncodeToString(digest[:]))
		}); err != nil {
			return err
		}
	}
	return self.settings.Database.TransactionContext(ctx, func(transaction db.Transaction) error {
		return transaction.MarkRecordingSpeakerCuration(userId, recordingId, source.SourceGeneration)
	})
}

// isConfirmedAsOneSpeaker says whether a correction names passages the person
// saw as one voice, so a sample may be cut from them. Naming a temporary
// speaker also names every later piece where the provider answered with that
// label, and the provider gives a label to whoever sounds closest to its
// sample, which in a large meeting is often someone else. A sample cut there
// teaches every later recording the wrong voice under the name, so only the
// passages the label was first heard in, where its own sample came from,
// qualify.
func isConfirmedAsOneSpeaker(correction *models.RecordingSpeakerCorrection, temporarySpeakers []*models.RecordingTemporarySpeaker) bool {
	temporarySpeakerId, _ := db.TemporarySpeakerNamingOf(correction.ClientCorrectionID)
	if temporarySpeakerId == "" {
		return true
	}
	for _, temporarySpeaker := range temporarySpeakers {
		if temporarySpeaker.ID == temporarySpeakerId {
			return correction.RecordingTranscriptionAttemptID == temporarySpeaker.SourceAttemptID && correction.LocalSpeakerID == temporarySpeaker.SourceLocalSpeakerID
		}
	}
	return false
}

// The fixed normalized PCM format comes from TeaNode's own decoder. Conservative
// gates reject clipping, nearly silent speech and high measured background noise.
// Noise is measured as the spread between the quietest frames, where the floor
// shows between syllables, and the louder ones: speech rises well above its
// floor, steady noise does not. A clip need not contain a pause, since one
// sentence spoken without stopping is the clip a person most often confirms.
// This is sample screening, not a promise that a model's diarization is correct.
func isCleanRecordingVoice(samples []byte) bool {
	if len(samples) < 64000 || len(samples)%2 != 0 {
		return false
	}
	frameSamples := 320
	var frameLevels []float64
	clippedSamples := 0
	for start := 0; start+frameSamples*2 <= len(samples); start += frameSamples * 2 {
		energy := float64(0)
		for offset := start; offset < start+frameSamples*2; offset += 2 {
			sample := float64(int16(binary.LittleEndian.Uint16(samples[offset:]))) / 32768
			energy += sample * sample
			if math.Abs(sample) > 0.98 {
				clippedSamples++
			}
		}
		frameLevels = append(frameLevels, math.Sqrt(energy/float64(frameSamples)))
	}
	if len(frameLevels) == 0 || clippedSamples*1000 >= len(samples)/2 {
		return false
	}
	voicedFrames := 0
	for _, frameLevel := range frameLevels {
		if frameLevel > 0.025 {
			voicedFrames++
		}
	}
	sortedLevels := slices.Clone(frameLevels)
	slices.Sort(sortedLevels)
	floorLevel := sortedLevels[len(sortedLevels)/20]
	loudLevel := sortedLevels[len(sortedLevels)*9/10]
	// Speech at least 12 dB above its floor: four times the amplitude.
	return voicedFrames*100 >= len(frameLevels)*30 && loudLevel >= floorLevel*4
}
func recordingReferenceWave(samples []byte) []byte {
	waveBytes := make([]byte, 44+len(samples))
	copy(waveBytes, "RIFF")
	binary.LittleEndian.PutUint32(waveBytes[4:], uint32(len(waveBytes)-8))
	copy(waveBytes[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(waveBytes[16:], 16)
	binary.LittleEndian.PutUint16(waveBytes[20:], 1)
	binary.LittleEndian.PutUint16(waveBytes[22:], 1)
	binary.LittleEndian.PutUint32(waveBytes[24:], 16000)
	binary.LittleEndian.PutUint32(waveBytes[28:], 32000)
	binary.LittleEndian.PutUint16(waveBytes[32:], 2)
	binary.LittleEndian.PutUint16(waveBytes[34:], 16)
	copy(waveBytes[36:], "data")
	binary.LittleEndian.PutUint32(waveBytes[40:], uint32(len(samples)))
	copy(waveBytes[44:], samples)
	return waveBytes
}

type recordingCurationKey struct {
	Worker      *Agent
	RecordingID string
}

var recordingCurationInFlight sync.Map

// WakeRecordingSpeakerCuration coalesces bounded local work after a committed confirmation.
// Persistent generation markers let the periodic worker recover missed wakeups.
func (self *Agent) WakeRecordingSpeakerCuration(userId, recordingId string) {
	if self.ctx == nil || self.ctx.Err() != nil {
		return
	}
	curationKey := recordingCurationKey{Worker: self, RecordingID: recordingId}
	if _, isRunning := recordingCurationInFlight.LoadOrStore(curationKey, true); isRunning {
		return
	}
	self.waitGroup.Add(1)
	go func() {
		defer self.waitGroup.Done()
		defer deferutil.Recover()
		defer recordingCurationInFlight.Delete(curationKey)
		ctx, cancel := context.WithTimeout(self.ctx, 2*time.Minute)
		defer cancel()
		if err := self.CurateRecordingSpeakers(ctx, userId, recordingId); err != nil && ctx.Err() == nil {
			log.Warningf("cannot curate confirmed recording speakers: %s", err)
		}
	}()
}
