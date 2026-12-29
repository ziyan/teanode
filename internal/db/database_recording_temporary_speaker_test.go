package db_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func temporarySpeakerSample(text string) *models.RecordingBlob {
	digest := sha256.Sum256([]byte(text))
	return &models.RecordingBlob{BlobSizeBytes: 64044, BlobSHA256: hex.EncodeToString(digest[:])}
}

func timelineOf(test *testing.T, transaction db.Transaction, userId, recordingId string) []*models.RecordingTranscriptSegment {
	test.Helper()
	segments, _, _, err := transaction.ReadRecordingTranscriptTimelinePage(userId, recordingId, 0, 250)
	if err != nil {
		test.Fatal(err)
	}
	if err := transaction.ProjectRecordingSpeakerCorrections(userId, segments); err != nil {
		test.Fatal(err)
	}
	return segments
}

// Speakers of a capture get a label of their own across pieces, the person can
// name one, and they leave with the recording.
func TestTemporarySpeakersAreLabeledNamedAndForgottenWithTheRecording(test *testing.T) {
	test.Parallel()
	fixture := newTranscriptFixtureOfOrigin(test, models.RecordingOriginCapture)
	chunk, blob := fixture.createChunk(test)
	attempt := fixture.beginAttempt(test, chunk, blob)
	recordingId := fixture.media.RecordingID
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, attempt.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{
			{LocalSpeakerID: "A", SegmentStartMS: 2000, SegmentEndMS: 2500, TranscriptText: "First speaker."},
			{LocalSpeakerID: "B", SegmentStartMS: 2500, SegmentEndMS: 3000, TranscriptText: "Second speaker."},
		}); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(fixture.userId, fixture.transcriptRun.ID, fixture.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
	})
	create := func(transaction db.Transaction, localSpeakerId, sample string) *models.RecordingTemporarySpeaker {
		speaker, err := transaction.CreateRecordingTemporarySpeaker(fixture.userId, &models.RecordingTemporarySpeaker{RecordingID: recordingId, SourceAttemptID: attempt.ID, SourceLocalSpeakerID: localSpeakerId, PassageStartMS: 2000, PassageEndMS: 4000}, temporarySpeakerSample(sample), 1<<20)
		if err != nil {
			test.Fatal(err)
		}
		return speaker
	}
	var first, second *models.RecordingTemporarySpeaker
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		first = create(transaction, "A", "first")
		second = create(transaction, "B", "second")
		if first.SpeakerLabel != "Speaker 1" || second.SpeakerLabel != "Speaker 2" {
			test.Fatal("speakers were not numbered in the order they were heard", first.SpeakerLabel, second.SpeakerLabel)
		}
		if again := create(transaction, "A", "first"); again.ID != first.ID || again.SpeakerLabel != "Speaker 1" {
			test.Fatal("repeating a request made another speaker")
		}
		segments := timelineOf(test, transaction, fixture.userId, recordingId)
		if len(segments) != 2 || segments[0].TemporarySpeakerLabel != "Speaker 1" || segments[0].EffectiveSpeakerName != "Speaker 1" || segments[1].TemporarySpeakerLabel != "Speaker 2" {
			test.Fatal("passages were not matched to their temporary speakers", segments)
		}
		blobRow, err := transaction.GetRecordingBlob(fixture.userId, first.RecordingBlobID)
		if err != nil || blobRow.IsStoredVerified || blobRow.RecordingBlobPurpose != models.RecordingBlobSpeakerReference {
			test.Fatal("the sample was not reserved as an unwritten speaker reference", err)
		}
	})
	err := fixture.database.Transaction(func(transaction db.Transaction) error {
		return transaction.NameRecordingTemporarySpeaker(fixture.userId, recordingId, "Speaker 9", "Nobody", false)
	})
	if !errors.Is(err, db.ErrNotFound) {
		test.Fatal("a speaker that does not exist was named", err)
	}
	otherOwnerId := dbtest.CreateUser(test, fixture.database, "temporary-other-owner")
	err = fixture.database.Transaction(func(transaction db.Transaction) error {
		return transaction.NameRecordingTemporarySpeaker(otherOwnerId, recordingId, "Speaker 1", "Intruder", false)
	})
	if !errors.Is(err, db.ErrNotFound) {
		test.Fatal("another account named a speaker", err)
	}
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if err := transaction.NameRecordingTemporarySpeaker(fixture.userId, recordingId, "Speaker 1", "Participant One", false); err != nil {
			test.Fatal(err)
		}
		// Naming again with the same name is harmless.
		if err := transaction.NameRecordingTemporarySpeaker(fixture.userId, recordingId, "Speaker 1", "Participant One", false); err != nil {
			test.Fatal(err)
		}
		segments := timelineOf(test, transaction, fixture.userId, recordingId)
		if segments[0].EffectiveSpeakerName != "Participant One" || !segments[0].HasUserConfirmedSpeaker || segments[0].TemporarySpeakerLabel != "" {
			test.Fatal("naming a speaker did not name its passages", segments[0])
		}
		if segments[1].TemporarySpeakerLabel != "Speaker 2" {
			test.Fatal("naming one speaker changed another")
		}
		speakers, err := transaction.ListRecordingTemporarySpeakers(fixture.userId, recordingId)
		if err != nil || len(speakers) != 2 || speakers[0].SpeakerIdentityID == "" || speakers[1].SpeakerIdentityID != "" {
			test.Fatal("the named speaker was not linked to its identity", err)
		}
		// The person says the second speaker is them; the name defaults to their own.
		if err := transaction.NameRecordingTemporarySpeaker(fixture.userId, recordingId, "Speaker 2", "", true); err != nil {
			test.Fatal(err)
		}
		segments = timelineOf(test, transaction, fixture.userId, recordingId)
		if !segments[1].IsAccountOwner || !segments[1].HasUserConfirmedSpeaker {
			test.Fatal("the person's own speaker was not marked", segments[1])
		}
	})
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if err := transaction.DeleteRecording(fixture.userId, recordingId); err != nil {
			test.Fatal(err)
		}
		blobs, err := transaction.ListRecordingBlobsForCleanup(recordingId, 100)
		if err != nil {
			test.Fatal(err)
		}
		hasSample := false
		for _, blobRow := range blobs {
			hasSample = hasSample || blobRow.ID == first.RecordingBlobID
		}
		if !hasSample {
			test.Fatal("the cleanup would not find the sample's bytes")
		}
	})
	if dbtest.QueryString(test, fixture.database, "SELECT COUNT(*)::text FROM recording_temporary_speaker") != "0" {
		test.Fatal("temporary speakers outlived their recording")
	}
}

// A sample is only sent for the recording it was cut from, and the number of
// speakers one recording can have is bounded.
func TestTemporarySpeakersAreBoundedAndBelongToOneRecording(test *testing.T) {
	test.Parallel()
	fixture := newTranscriptFixtureOfOrigin(test, models.RecordingOriginCapture)
	chunk, blob := fixture.createChunk(test)
	attempt := fixture.beginAttempt(test, chunk, blob)
	segments := []*models.RecordingTranscriptSegment{}
	for index := 0; index < 101; index++ {
		segments = append(segments, &models.RecordingTranscriptSegment{LocalSpeakerID: string(rune('A' + index)), SegmentStartMS: 2000, SegmentEndMS: 2100, TranscriptText: "Words."})
	}
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, attempt.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, segments); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(fixture.userId, fixture.transcriptRun.ID, fixture.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
	})
	var limitError error
	for index := 0; index < 101; index++ {
		limitError = fixture.database.Transaction(func(transaction db.Transaction) error {
			_, err := transaction.CreateRecordingTemporarySpeaker(fixture.userId, &models.RecordingTemporarySpeaker{RecordingID: fixture.media.RecordingID, SourceAttemptID: attempt.ID, SourceLocalSpeakerID: string(rune('A' + index)), PassageStartMS: 2000, PassageEndMS: 4000}, temporarySpeakerSample(string(rune('a'+index))), 1<<30)
			return err
		})
		if limitError != nil {
			break
		}
	}
	if !errors.Is(limitError, db.ErrTooMuchAsked) {
		test.Fatal("a recording could have an unbounded number of speakers", limitError)
	}
	// An import has no temporary speakers.
	imported := newTranscriptFixture(test)
	importedChunk, importedBlob := imported.createChunk(test)
	importedAttempt := imported.beginAttempt(test, importedChunk, importedBlob)
	dbtest.RunTransactionOn(test, imported.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishRecordingTranscriptionAttempt(imported.userId, importedAttempt.ID, imported.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{{LocalSpeakerID: "A", SegmentStartMS: 2000, SegmentEndMS: 2100, TranscriptText: "Words."}}); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(imported.userId, imported.transcriptRun.ID, imported.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
	})
	err := imported.database.Transaction(func(transaction db.Transaction) error {
		_, err := transaction.CreateRecordingTemporarySpeaker(imported.userId, &models.RecordingTemporarySpeaker{RecordingID: imported.media.RecordingID, SourceAttemptID: importedAttempt.ID, SourceLocalSpeakerID: "A", PassageStartMS: 2000, PassageEndMS: 4000}, temporarySpeakerSample("import"), 1<<20)
		return err
	})
	if !errors.Is(err, db.ErrNotFound) {
		test.Fatal("a speaker was made for a recording that is not a capture", err)
	}
}

// A voice with no passage clean enough for a sample still gets a label, reads
// as that label and can be named.
func TestATemporarySpeakerWithoutASampleIsLabeledAndNamed(test *testing.T) {
	test.Parallel()
	fixture := newTranscriptFixtureOfOrigin(test, models.RecordingOriginCapture)
	chunk, blob := fixture.createChunk(test)
	attempt := fixture.beginAttempt(test, chunk, blob)
	recordingId := fixture.media.RecordingID
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, attempt.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{
			{LocalSpeakerID: "C", SegmentStartMS: 2000, SegmentEndMS: 2600, TranscriptText: "A short remark."},
		}); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(fixture.userId, fixture.transcriptRun.ID, fixture.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
		speaker, err := transaction.CreateRecordingTemporarySpeaker(fixture.userId, &models.RecordingTemporarySpeaker{RecordingID: recordingId, SourceAttemptID: attempt.ID, SourceLocalSpeakerID: "C"}, nil, 1<<20)
		if err != nil || speaker.SpeakerLabel != "Speaker 1" || speaker.RecordingBlobID != "" {
			test.Fatal("a voice without a sample got no label", speaker, err)
		}
		segments := timelineOf(test, transaction, fixture.userId, recordingId)
		if len(segments) != 1 || segments[0].TemporarySpeakerLabel != "Speaker 1" {
			test.Fatal("the passage did not read as its label", segments)
		}
		if err := transaction.NameRecordingTemporarySpeaker(fixture.userId, recordingId, "Speaker 1", "Fixture Colleague", false); err != nil {
			test.Fatal("a speaker without a sample could not be named", err)
		}
		segments = timelineOf(test, transaction, fixture.userId, recordingId)
		if segments[0].EffectiveSpeakerName != "Fixture Colleague" {
			test.Fatal("naming did not reach the passage", segments[0].EffectiveSpeakerName)
		}
	})
}

// "This is me" without a name is the person's own identity under the name it
// has, and the same request sent again is answered with the same passages.
func TestThisIsMeRepeatedIsTheSameRequest(test *testing.T) {
	test.Parallel()
	fixture := newTranscriptFixtureOfOrigin(test, models.RecordingOriginCapture)
	chunk, blob := fixture.createChunk(test)
	attempt := fixture.beginAttempt(test, chunk, blob)
	recordingId := fixture.media.RecordingID
	var generation int64
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, attempt.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{
			{LocalSpeakerID: "A", SegmentStartMS: 2000, SegmentEndMS: 2600, TranscriptText: "A first remark."},
			{LocalSpeakerID: "B", SegmentStartMS: 2600, SegmentEndMS: 3000, TranscriptText: "A second remark."},
		}); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(fixture.userId, fixture.transcriptRun.ID, fixture.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
		source, err := transaction.GetRecording(fixture.userId, recordingId)
		if err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.CorrectRecordingSpeaker(fixture.userId, db.RecordingSpeakerCorrectionInput{RecordingID: recordingId, RecordingTranscriptionAttemptID: attempt.ID, ClientCorrectionID: "own-name", LocalSpeakerID: "B", ConfirmedName: "Fixture Self", IsAccountOwner: true, ExpectedSourceGeneration: source.SourceGeneration, PassageStartMS: -1, PassageEndMS: -1}); err != nil {
			test.Fatal(err)
		}
		source, err = transaction.GetRecording(fixture.userId, recordingId)
		if err != nil {
			test.Fatal(err)
		}
		generation = source.SourceGeneration
	})
	thisIsMe := func() ([]*models.RecordingSpeakerCorrection, error) {
		var corrected []*models.RecordingSpeakerCorrection
		err := fixture.database.Transaction(func(transaction db.Transaction) (err error) {
			corrected, err = transaction.CorrectRecordingSpeaker(fixture.userId, db.RecordingSpeakerCorrectionInput{RecordingID: recordingId, RecordingTranscriptionAttemptID: attempt.ID, ClientCorrectionID: "this-is-me", LocalSpeakerID: "A", IsAccountOwner: true, ExpectedSourceGeneration: generation, PassageStartMS: -1, PassageEndMS: -1})
			return err
		})
		return corrected, err
	}
	first, err := thisIsMe()
	if err != nil || len(first) != 1 {
		test.Fatal("this is me was refused", err)
	}
	again, err := thisIsMe()
	if err != nil || len(again) != 1 || again[0].ID != first[0].ID {
		test.Fatal("the same request sent again was refused", err)
	}
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		segments := timelineOf(test, transaction, fixture.userId, recordingId)
		if !segments[0].IsAccountOwner || segments[0].EffectiveSpeakerName != "Fixture Self" {
			test.Fatal("the passage did not become the person's own, under their name", segments[0])
		}
	})
}

// Undoing a naming takes the name off every passage it named, given any one of
// them; removing one correction takes it off that passage only.
func TestANamingCanBeUndoneWholeOrOnePassage(test *testing.T) {
	test.Parallel()
	fixture := newTranscriptFixtureOfOrigin(test, models.RecordingOriginCapture)
	chunk, blob := fixture.createChunk(test)
	attempt := fixture.beginAttempt(test, chunk, blob)
	recordingId := fixture.media.RecordingID
	name := func(transaction db.Transaction, key string) []*models.RecordingSpeakerCorrection {
		source, err := transaction.GetRecording(fixture.userId, recordingId)
		if err != nil {
			test.Fatal(err)
		}
		corrected, err := transaction.CorrectRecordingSpeaker(fixture.userId, db.RecordingSpeakerCorrectionInput{RecordingID: recordingId, RecordingTranscriptionAttemptID: attempt.ID, ClientCorrectionID: key, LocalSpeakerID: "A", ConfirmedName: "Fixture Colleague", ExpectedSourceGeneration: source.SourceGeneration, PassageStartMS: -1, PassageEndMS: -1})
		if err != nil || len(corrected) != 3 {
			test.Fatal("the speaker was not named on every passage", err)
		}
		return corrected
	}
	generation := func(transaction db.Transaction) int64 {
		source, err := transaction.GetRecording(fixture.userId, recordingId)
		if err != nil {
			test.Fatal(err)
		}
		return source.SourceGeneration
	}
	namedCount := func(transaction db.Transaction) int {
		count := 0
		for _, segment := range timelineOf(test, transaction, fixture.userId, recordingId) {
			if segment.HasUserConfirmedSpeaker {
				count++
			}
		}
		return count
	}
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, attempt.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{
			{LocalSpeakerID: "A", SegmentStartMS: 2000, SegmentEndMS: 2300, TranscriptText: "One."},
			{LocalSpeakerID: "A", SegmentStartMS: 2300, SegmentEndMS: 2600, TranscriptText: "Two."},
			{LocalSpeakerID: "A", SegmentStartMS: 2600, SegmentEndMS: 2900, TranscriptText: "Three."},
		}); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(fixture.userId, fixture.transcriptRun.ID, fixture.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
		corrected := name(transaction, "first-naming")
		if err := transaction.RemoveRecordingSpeakerCorrection(fixture.userId, recordingId, corrected[1].ID, generation(transaction)); err != nil {
			test.Fatal(err)
		}
		if namedCount(transaction) != 2 {
			test.Fatal("removing one passage's naming did not leave the others named")
		}
		isOffered := func() bool {
			identities, err := transaction.ListRecordingSpeakerIdentitiesInUse(fixture.userId)
			if err != nil {
				test.Fatal(err)
			}
			for _, identity := range identities {
				if identity.ConfirmedName == "Fixture Colleague" {
					return true
				}
			}
			return false
		}
		if !isOffered() {
			test.Fatal("a name in use was not offered")
		}
		undone, err := transaction.UndoRecordingSpeakerNaming(fixture.userId, recordingId, corrected[0].ID, generation(transaction))
		if err != nil || undone != 2 || namedCount(transaction) != 0 {
			test.Fatal("undoing the naming left passages named", undone, err)
		}
		// Every naming taken back, the name is no longer offered.
		if isOffered() {
			test.Fatal("a name no recording uses was still offered")
		}
		name(transaction, "second-naming")
		if namedCount(transaction) != 3 {
			test.Fatal("the speaker could not be named again after the undo")
		}
	})
}

// Undoing the naming of a temporary speaker takes the name off the passages in
// every piece it was named in, and a piece that comes later reads as the label.
func TestUndoingATemporarySpeakerNamingReachesEveryPieceAndLaterOnes(test *testing.T) {
	test.Parallel()
	fixture := newTranscriptFixtureOfOrigin(test, models.RecordingOriginCapture)
	chunk, blob := fixture.createChunk(test)
	pieceDigest := sha256.Sum256([]byte("second-wave-bytes"))
	secondBlob := &models.RecordingBlob{ID: db.RecordingAudioFileID(fixture.transcriptRun.ID, 1), BlobSizeBytes: 128, BlobSHA256: hex.EncodeToString(pieceDigest[:])}
	var secondChunk *models.RecordingAudioChunk
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		var err error
		secondChunk, err = transaction.CreateRecordingAudioChunk(fixture.userId, fixture.transcriptRun.ID, fixture.claim, &models.RecordingAudioChunk{ChunkIndex: 1, TimelineStartMS: 3000, AudioDurationMS: 1000}, secondBlob, 4096)
		if err != nil {
			test.Fatal(err)
		}
	})
	attempt := fixture.beginAttempt(test, chunk, blob)
	recordingId := fixture.media.RecordingID
	var speaker *models.RecordingTemporarySpeaker
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if err := transaction.VerifyRecordingBlob(fixture.userId, secondBlob.ID, secondBlob.BlobSHA256); err != nil {
			test.Fatal(err)
		}
		later, err := transaction.CreateRecordingTranscriptionAttempt(fixture.userId, fixture.transcriptRun.ID, secondChunk.ID, fixture.claim, "USD", nil)
		if err != nil {
			test.Fatal(err)
		}
		if err := transaction.SubmitRecordingTranscriptionAttempt(fixture.userId, later.ID, fixture.claim); err != nil {
			test.Fatal(err)
		}
		// The second piece hears the first piece's speaker under the label the first piece will give it.
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, later.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{
			{LocalSpeakerID: "Speaker 1", SegmentStartMS: 3000, SegmentEndMS: 3500, TranscriptText: "Second piece."},
		}); err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.FinishRecordingTranscriptionAttempt(fixture.userId, attempt.ID, fixture.claim, &models.RecordingTranscriptionAttempt{RecordingAttemptState: models.RecordingAttemptComplete}, []*models.RecordingTranscriptSegment{
			{LocalSpeakerID: "A", SegmentStartMS: 2000, SegmentEndMS: 2500, TranscriptText: "First piece."},
		}); err != nil {
			test.Fatal(err)
		}
		if err := transaction.UpdateRecordingTranscriptProgress(fixture.userId, fixture.transcriptRun.ID, fixture.claim, models.RecordingProcessingComplete, "", 1000); err != nil {
			test.Fatal(err)
		}
		speaker, err = transaction.CreateRecordingTemporarySpeaker(fixture.userId, &models.RecordingTemporarySpeaker{RecordingID: recordingId, SourceAttemptID: attempt.ID, SourceLocalSpeakerID: "A", PassageStartMS: 2000, PassageEndMS: 4000}, temporarySpeakerSample("sample"), 1<<20)
		if err != nil || speaker.SpeakerLabel != "Speaker 1" {
			test.Fatal(err)
		}
		// The sample is sent along with the second piece.
		if err := transaction.VerifyRecordingBlob(fixture.userId, speaker.RecordingBlobID, temporarySpeakerSample("sample").BlobSHA256); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, fixture.database, "UPDATE recording_transcription_attempt SET reference_blob_ids = jsonb_build_array('"+speaker.RecordingBlobID+"') WHERE recording_audio_chunk_id = '"+secondChunk.ID+"'")
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		if err := transaction.NameRecordingTemporarySpeaker(fixture.userId, recordingId, speaker.SpeakerLabel, "Participant One", false); err != nil {
			test.Fatal(err)
		}
		segments := timelineOf(test, transaction, fixture.userId, recordingId)
		if len(segments) != 2 || segments[0].EffectiveSpeakerName != "Participant One" || segments[1].EffectiveSpeakerName != "Participant One" {
			test.Fatal("naming did not reach both pieces", segments)
		}
	})
	correctionId := dbtest.QueryString(test, fixture.database, "SELECT id FROM recording_speaker_correction WHERE recording_id = '"+recordingId+"' ORDER BY id LIMIT 1")
	dbtest.RunTransactionOn(test, fixture.database, func(transaction db.Transaction) {
		source, err := transaction.GetRecording(fixture.userId, recordingId)
		if err != nil {
			test.Fatal(err)
		}
		undone, err := transaction.UndoRecordingSpeakerNaming(fixture.userId, recordingId, correctionId, source.SourceGeneration)
		if err != nil || undone != 2 {
			test.Fatal("undo did not take the name off both pieces", undone, err)
		}
		for _, segment := range timelineOf(test, transaction, fixture.userId, recordingId) {
			if segment.EffectiveSpeakerName != speaker.SpeakerLabel || segment.HasUserConfirmedSpeaker || segment.IsRecognizedSpeaker || segment.TemporarySpeakerLabel != speaker.SpeakerLabel {
				test.Fatalf("a passage kept the name after the undo: %+v", segment)
			}
		}
	})
}

func TestTemporarySpeakerNamingOfReadsBothKeyShapes(test *testing.T) {
	test.Parallel()
	for _, fixture := range []struct{ key, speakerId, nameDigest string }{
		{"temporary-speaker-s1-a1-1234abcd", "s1", "1234abcd"},
		{"temporary-speaker-s1-a1-s2-1234abcd", "s1", "1234abcd"},
		{"temporary-speaker-s1-a1", "", ""},
		{"temporary-speaker-s1--1234abcd", "", ""},
		{"temporary-speaker-s1-a1-s2-s3-1234abcd", "", ""},
		{"another-key", "", ""},
	} {
		if speakerId, nameDigest := db.TemporarySpeakerNamingOf(fixture.key); speakerId != fixture.speakerId || nameDigest != fixture.nameDigest {
			test.Fatal("a key was read wrong", fixture.key, speakerId, nameDigest)
		}
	}
}
