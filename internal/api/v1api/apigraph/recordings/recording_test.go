package recordings_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/ziyan/teanode/internal/api"
	recordingapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/recordings"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/recording"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/web"
)

type unreadRecordingBody struct{}

func (unreadRecordingBody) Read([]byte) (int, error) {
	panic("apigraph: unauthorized recording body was read")
}
func (unreadRecordingBody) Close() error { return nil }

func TestRecordingUploadAuthorizesBeforeReadingMedia(test *testing.T) {
	test.Parallel()
	resolver := newResolver(test, nil, nil, nil, nil)
	request := mux.SetURLVars(httptest.NewRequest(http.MethodPut, "/", nil), map[string]string{"mediaId": "invented", "partIndex": "0"})
	request.Body = unreadRecordingBody{}
	response := httptest.NewRecorder()
	recordingapi.RecordingPartView(resolver)(response, request)
	if response.Code != http.StatusUnauthorized {
		test.Fatal("anonymous upload was not refused")
	}
}

func TestRecordingHTTPUploadReceiptsPlaybackAndCookieProtection(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	spool, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = spool.Close() }()
	ownerId := dbtest.CreateUser(test, database, "recording-owner")
	otherId := dbtest.CreateUser(test, database, "recording-other")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		role, err := transaction.CreateRole(&models.Role{Name: "Recording access", Permissions: []models.Permission{models.PermissionAgentUse}})
		if err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.CreateGroup(&models.Group{Name: "Recording people", RoleIDs: []string{role.ID}, UserIDs: []string{ownerId, otherId}}); err != nil {
			test.Fatal(err)
		}
	})
	resolver := newResolver(test, database, config.NewMemoryStore(config.Default()), spool, nil)
	owner, err := database.GetUserByUsername("recording-owner")
	if err != nil {
		test.Fatal(err)
	}
	var source *models.Recording
	var media *models.RecordingMedia
	content := []byte("original-recording-bytes")
	digest := sha256.Sum256(content)
	sha256Text := hex.EncodeToString(digest[:])
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), &api.Principal{User: owner, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}), transaction)
		source, err = resolver.CreateRecording(ctx, recordingapi.CreateRecordingArguments{ClientRecordingID: "local-source", RecordingOrigin: models.RecordingOriginAudioImport})
		if err != nil {
			test.Fatal(err)
		}
		media, err = resolver.CreateRecordingMedia(ctx, recordingapi.CreateRecordingMediaArguments{RecordingID: source.ID, ClientMediaID: "local-file", OriginalFilename: "fixture.wav", OriginalContentType: "audio/wav", OriginalSizeBytes: int64(len(content)), OriginalSHA256: sha256Text})
		if err != nil {
			test.Fatal(err)
		}
		limits, err := resolver.ReadRecordingLimits(ctx)
		if err != nil || limits.MaximumMediaBytes != 2<<30 || limits.MaximumAccountBytes != 64<<30 {
			test.Fatal("recording limits borrowed the chat-file limit", err)
		}
		if limits.IsTranscriptionAvailable || limits.TranscriptionUnavailableMessage == "" || limits.TranscriptionProviderModelName != "" {
			test.Fatal("disabled processing was not visible while raw uploads remained available")
		}
	})
	requestAs := func(username, method string, body io.Reader) *http.Request {
		request := httptest.NewRequest(method, "/", body)
		request.Header.Set(api.AuthenticatedUsernameHeader, username)
		request = mux.SetURLVars(request, map[string]string{"mediaId": media.ID, "partIndex": "0"})
		return request
	}
	for _, testCase := range []struct {
		uploadBytes    []byte
		expectedStatus int
	}{
		{append(append([]byte{}, content...), 'x'), http.StatusRequestEntityTooLarge},
		{content[:len(content)-1], http.StatusBadRequest},
		{bytes.Repeat([]byte("x"), len(content)), http.StatusBadRequest},
	} {
		request := requestAs("recording-owner", http.MethodPut, bytes.NewReader(testCase.uploadBytes))
		request.Header.Set("Content-Type", "application/octet-stream")
		request.Header.Set("X-Recording-Part-SHA256", sha256Text)
		response := httptest.NewRecorder()
		recordingapi.RecordingPartView(resolver)(response, request)
		if response.Code != testCase.expectedStatus {
			test.Fatal("invalid upload part was accepted", response.Code)
		}
	}
	upload := requestAs("recording-owner", http.MethodPut, bytes.NewReader(content))
	upload.Header.Set("Content-Type", "application/octet-stream")
	upload.Header.Set("X-Recording-Part-SHA256", sha256Text)
	response := httptest.NewRecorder()
	recordingapi.RecordingPartView(resolver)(response, upload)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "storedAt") {
		test.Fatal("durable upload failed", response.Code, response.Body.String())
	}
	otherUpload := requestAs("recording-other", http.MethodPut, nil)
	otherUpload.Body = unreadRecordingBody{}
	response = httptest.NewRecorder()
	recordingapi.RecordingPartView(resolver)(response, otherUpload)
	if response.Code != http.StatusNotFound {
		test.Fatal("cross-account upload read the body or exposed media", response.Code)
	}
	cookieRequest := requestAs("recording-owner", http.MethodPost, nil)
	cookieRequest.AddCookie(&http.Cookie{Name: web.SessionCookieName, Value: "fixture-cookie"})
	cookieRequest.Header.Set("Content-Type", "text/plain")
	response = httptest.NewRecorder()
	recordingapi.RecordingCompleteView(resolver)(response, cookieRequest)
	if response.Code != http.StatusUnsupportedMediaType || response.Body.String() != "this address takes application/json\n" {
		test.Fatalf("cross-origin cookie answer: status %d, text %q", response.Code, response.Body.String())
	}
	complete := requestAs("recording-owner", http.MethodPost, nil)
	complete.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	recordingapi.RecordingCompleteView(resolver)(response, complete)
	if response.Code != http.StatusOK {
		test.Fatal("media completion failed", response.Code, response.Body.String())
	}
	completionJson := response.Body.String()
	retryResponse := httptest.NewRecorder()
	recordingapi.RecordingCompleteView(resolver)(retryResponse, complete)
	if retryResponse.Code != http.StatusOK || retryResponse.Body.String() != completionJson {
		test.Fatal("completion retry changed the durable receipt", retryResponse.Body.String())
	}
	playback := requestAs("recording-owner", http.MethodGet, nil)
	playback.Header.Set("Range", "bytes=3-8")
	response = httptest.NewRecorder()
	recordingapi.RecordingMediaView(resolver)(response, playback)
	if response.Code != http.StatusPartialContent || response.Body.String() != string(content[3:9]) || response.Header().Get("Content-Range") != fmt.Sprintf("bytes 3-8/%d", len(content)) || response.Header().Get("Cache-Control") != "private, no-store" {
		test.Fatal("private range playback failed", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	recordingapi.RecordingMediaView(resolver)(response, requestAs("recording-other", http.MethodGet, nil))
	if response.Code != http.StatusNotFound {
		test.Fatal("cross-account playback was accepted", response.Code)
	}
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		if err := transaction.DeleteRecording(ownerId, source.ID); err != nil {
			test.Fatal(err)
		}
	})
	response = httptest.NewRecorder()
	recordingapi.RecordingMediaView(resolver)(response, playback)
	if response.Code != http.StatusGone {
		test.Fatal("deleted source stayed playable", response.Code)
	}
	if err := recording.New(database, spool.(storage.StreamFiles)).Cleanup(test.Context(), 10); err != nil {
		test.Fatal(err)
	}
}

func TestRecordingByteRangesAreBounded(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		rangeHeader            string
		offsetBytes, sizeBytes int64
	}{
		{"bytes=0-9", 0, 10}, {"bytes=9-", 9, 1}, {"bytes=-4", 6, 4}, {"bytes=-40", 0, 10}, {"bytes=2-100", 2, 8},
	} {
		offsetBytes, sizeBytes, err := graphaccess.ByteRange(testCase.rangeHeader, 10)
		if err != nil || offsetBytes != testCase.offsetBytes || sizeBytes != testCase.sizeBytes {
			test.Fatal("incorrect media range", testCase.rangeHeader, err)
		}
	}
	for _, rangeHeader := range []string{"bytes=10-", "bytes=4-2", "bytes=0-1,4-5", "bytes=-0", "bytes=--1", "items=0-2", "bytes=0-9223372036854775808"} {
		if _, _, err := graphaccess.ByteRange(rangeHeader, 10); !errors.Is(err, db.ErrInvalidArguments) {
			test.Fatal("invalid range was accepted", rangeHeader, err)
		}
	}
}

func TestRecordingAttachmentImportIsOwnedDurableAndIdempotent(test *testing.T) {
	test.Parallel()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	defer closeDatabase()
	files, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = files.Close() }()
	ownerId := dbtest.CreateUser(test, database, "attachment-owner")
	otherId := dbtest.CreateUser(test, database, "attachment-other")
	var attachment *models.AgentAttachment
	content := []byte("synthetic original audio bytes")
	dbtest.RunTransactionOn(test, database, func(transaction db.Transaction) {
		assistant, err := transaction.CreateAgent(&models.Agent{UserID: ownerId, Name: "Attachment assistant", Enabled: false})
		if err != nil {
			test.Fatal(err)
		}
		attachment, err = transaction.CreateAgentAttachment(&models.AgentAttachment{AgentID: assistant.ID, Name: "fixture.wav", ContentType: "audio/wav", Size: int64(len(content))})
		if err != nil {
			test.Fatal(err)
		}
		if err := files.PutFile(test.Context(), attachment.ID, content); err != nil {
			test.Fatal(err)
		}
	})
	resolver := newResolver(test, database, config.NewMemoryStore(config.Default()), files, nil)
	importAs := func(userId string) (*recordingapi.RecordingView, error) {
		var recordingView *recordingapi.RecordingView
		err := database.Transaction(func(transaction db.Transaction) error {
			owner, err := transaction.GetUser(userId)
			if err != nil {
				return err
			}
			ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), &api.Principal{User: owner, Permissions: models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionAgentUse}})}), transaction)
			recordingView, err = resolver.ImportRecordingAttachment(ctx, recordingapi.ImportRecordingAttachmentArguments{AgentAttachmentID: attachment.ID, ClientRecordingID: "stable-attachment", RecordingTitle: "Imported fixture"})
			return err
		})
		return recordingView, err
	}
	if _, err := importAs(otherId); err == nil {
		test.Fatal("foreign attachment imported")
	}
	first, err := importAs(ownerId)
	if err != nil {
		test.Fatal(err)
	}
	second, err := importAs(ownerId)
	if err != nil {
		test.Fatal(err)
	}
	if first.Recording.ID != second.Recording.ID || len(first.MediaFiles) != 1 || len(second.MediaFiles) != 1 || first.MediaFiles[0].ID != second.MediaFiles[0].ID {
		test.Fatal("retry duplicated original")
	}
	media := second.MediaFiles[0]
	digest := sha256.Sum256(content)
	if media.RecordingUploadState != models.RecordingUploadComplete || media.VerifiedAt == nil || media.OriginalSHA256 != hex.EncodeToString(digest[:]) {
		test.Fatal("import returned an unverified receipt")
	}
	var playback bytes.Buffer
	if err := recording.New(database, files.(storage.StreamFiles)).CopyRange(test.Context(), ownerId, media.ID, &playback, 0, int64(len(content))); err != nil || !bytes.Equal(playback.Bytes(), content) {
		test.Fatal("attachment changed during import", err)
	}
}
