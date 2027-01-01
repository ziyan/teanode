package graphtest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

func (self *Media) Do(method, path string, configure func(*http.Request), body []byte) *http.Response {
	self.Test.Helper()
	request, err := http.NewRequestWithContext(self.Test.Context(), method, self.Server.URL+path, bytes.NewReader(body))
	if err != nil {
		self.Test.Fatal(err)
	}
	if configure != nil {
		configure(request)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		self.Test.Fatal(err)
	}
	return response
}

// StorePhoto puts a photo with an original file and the previews named into
// the database and the blob store.
func (self *Media) StorePhoto(userId, clientPhotoId, filename string, original []byte, previews map[models.PhotoPreviewSize][]byte) *models.Photo {
	self.Test.Helper()
	files := self.Files.(storage.StreamFiles)
	digest := sha256.Sum256(original)
	digestText := hex.EncodeToString(digest[:])
	if err := files.PutFileStream(self.Test.Context(), models.PhotoBlobFileID(digestText), bytes.NewReader(original), int64(len(original))); err != nil {
		self.Test.Fatal(err)
	}
	var stored *models.Photo
	dbtest.RunTransactionOn(self.Test, self.Database, func(transaction db.Transaction) {
		var err error
		stored, _, err = transaction.CreatePhoto(&models.Photo{UserID: userId, ClientPhotoID: clientPhotoId, PhotoKind: models.PhotoKindPicture, PhotoSource: models.PhotoSourceDashboard})
		if err != nil {
			self.Test.Fatal(err)
		}
		if _, err := transaction.InsertPhotoBlobIfAbsent(&models.PhotoBlob{BlobSHA256: digestText, BlobSizeBytes: int64(len(original))}); err != nil {
			self.Test.Fatal(err)
		}
		if _, err := transaction.SetPhotoFile(userId, stored.ID, &models.PhotoFile{PhotoFileRole: models.PhotoFileRoleOriginal, BlobSHA256: digestText, ContentType: "image/jpeg", FileSizeBytes: int64(len(original)), OriginalFilename: filename}, 0); err != nil {
			self.Test.Fatal(err)
		}
		for size, content := range previews {
			contentType := "image/jpeg"
			if size == models.PhotoPreviewVideo {
				contentType = "video/mp4"
			}
			if err := files.PutFileStream(self.Test.Context(), models.PhotoPreviewFileID(stored.ID, size), bytes.NewReader(content), int64(len(content))); err != nil {
				self.Test.Fatal(err)
			}
			if _, err := transaction.UpsertPhotoPreview(userId, &models.PhotoPreview{PhotoID: stored.ID, PhotoPreviewSize: size, ContentType: contentType, PreviewSizeBytes: int64(len(content))}); err != nil {
				self.Test.Fatal(err)
			}
		}
		// Recording the file moved the photo's update time on, into a later
		// second when the clock ticked over meanwhile. A preview's address
		// carries that time, so the photo handed back is read again, after
		// the writes, and says the time the database holds.
		stored, err = transaction.GetPhoto(userId, stored.ID)
		if err != nil {
			self.Test.Fatal(err)
		}
	})
	return stored
}

func AsSession(username string) func(*http.Request) {
	return func(request *http.Request) { request.Header.Set(TestUserHeader, username) }
}

func ReadBody(test *testing.T, response *http.Response) string {
	test.Helper()
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		test.Fatal(err)
	}
	return string(content)
}

func (self *Media) Ask(userId string, permissions []models.Permission, run func(ctx context.Context)) {
	self.Test.Helper()
	dbtest.RunTransactionOn(self.Test, self.Database, func(transaction db.Transaction) {
		user, err := transaction.GetUser(userId)
		if err != nil {
			self.Test.Fatal(err)
		}
		grants := make([]models.Grant, 0, len(permissions))
		for _, permission := range permissions {
			grants = append(grants, models.Grant{Permission: permission})
		}
		run(api.ContextWithTransaction(api.ContextWithPrincipal(self.Test.Context(), &api.Principal{User: user, Permissions: models.NewEffectivePermissions(grants)}), transaction))
	})
}
