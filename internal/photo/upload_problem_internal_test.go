package photo

import (
	"fmt"
	"image"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestAnUploadTheServerHasNoRoomForIsAnsweredWithAWait(test *testing.T) {
	recorder := httptest.NewRecorder()
	full := fmt.Errorf("photo: storage: cannot upload fixture: %w", &fs.PathError{Op: "write", Path: "blobs/fixture", Err: syscall.ENOSPC})
	(&Store{}).writeProblem(recorder, full)
	if recorder.Code != http.StatusInsufficientStorage {
		test.Fatalf("status = %d, want %d", recorder.Code, http.StatusInsufficientStorage)
	}
	if retryAfter := recorder.Header().Get("Retry-After"); retryAfter != "900" {
		test.Errorf("Retry-After = %q, want 900", retryAfter)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "out of storage space") {
		test.Errorf("body = %q, want it to say the server is out of storage space", body)
	}
}

func TestUploadProblemKeepsTheOldPhotoText(test *testing.T) {
	recorder := httptest.NewRecorder()
	(&Store{}).writeProblem(recorder, errorprefix.Errorf("photo: %w", ErrWrongSize))
	want := headerUploadLength + ": " + ErrWrongSize.Error() + "\n"
	if recorder.Code != http.StatusBadRequest || recorder.Body.String() != want {
		test.Fatalf("upload problem = %d %q, want %q", recorder.Code, recorder.Body.String(), want)
	}
}

func TestEmptyFacePictureKeepsTheOldErrorText(test *testing.T) {
	_, err := FacePicture(image.NewRGBA(image.Rect(0, 0, 0, 0)), &models.PhotoFace{})
	if err == nil || errorprefix.ForPerson(err) != "the preview is empty" {
		test.Fatalf("empty face picture = %v", err)
	}
}
