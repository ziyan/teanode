package apigraph

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The objects the previews and the upload parts of an account are go with the
// account; the files' blobs stay for the cleanup of blobs.
func TestDeletingAnAccountDeletesItsPreviewsAndUploadParts(test *testing.T) {
	test.Parallel()
	world := graphtest.NewMedia(test)
	component, err := New(world.Database, world.Config, world.Files, nil, nil, nil, nil, nil, nil, &api.Settings{})
	if err != nil {
		test.Fatal(err)
	}
	world.Serve(component)
	resolver := component.(*graph)
	adminId := world.Person("account-admin", models.PermissionUserManage)
	ownerId := world.Person("account-owner", models.PermissionPhotosUse)
	otherId := world.Person("account-other", models.PermissionPhotosUse)
	mine := world.StorePhoto(ownerId, "mine", "mine.jpg", []byte("mine original"), map[models.PhotoPreviewSize][]byte{models.PhotoPreviewSmall: []byte("small mine"), models.PhotoPreviewVideo: []byte("video mine")})
	theirs := world.StorePhoto(otherId, "theirs", "theirs.jpg", []byte("theirs original"), map[models.PhotoPreviewSize][]byte{models.PhotoPreviewSmall: []byte("small theirs")})
	var upload *models.PhotoUpload
	dbtest.RunTransactionOn(test, world.Database, func(transaction db.Transaction) {
		var err error
		if upload, err = transaction.CreatePhotoUpload(&models.PhotoUpload{UserID: ownerId, PhotoUploadHeaders: models.PhotoUploadHeaders{ClientPhotoID: "unfinished", PhotoFileRole: models.PhotoFileRoleOriginal, PhotoKind: models.PhotoKindPicture, PhotoSource: models.PhotoSourceCommandLine}}); err != nil {
			test.Fatal(err)
		}
		if _, err := transaction.AppendPhotoUploadPart(ownerId, &models.PhotoUploadPart{PhotoUploadID: upload.ID, PartIndex: 0, PartSizeBytes: 4, PartSHA256: strings.Repeat("a", 64)}, 0); err != nil {
			test.Fatal(err)
		}
	})
	files := world.Files.(storage.StreamFiles)
	partName := models.PhotoUploadPartFileID(upload.ID, 0)
	if err := files.PutFileStream(test.Context(), partName, strings.NewReader("part"), 4); err != nil {
		test.Fatal(err)
	}
	exists := func(name string) bool {
		content, err := world.Files.GetFile(test.Context(), name)
		return err == nil && len(content) > 0
	}
	mineSmall, mineVideo := models.PhotoPreviewFileID(mine.ID, models.PhotoPreviewSmall), models.PhotoPreviewFileID(mine.ID, models.PhotoPreviewVideo)
	theirSmall := models.PhotoPreviewFileID(theirs.ID, models.PhotoPreviewSmall)
	for _, name := range []string{mineSmall, mineVideo, theirSmall, partName} {
		if !exists(name) {
			test.Fatalf("%s was not stored", name)
		}
	}

	// The objects are deleted after the account is, and not before: an account
	// whose deletion fails or is rolled back keeps its previews.
	rolledBack := errorprefix.New("apigraph: the deletion was rolled back")
	if err := world.Database.TransactionContext(test.Context(), func(transaction db.Transaction) error {
		admin, err := transaction.GetUser(adminId)
		if err != nil {
			return err
		}
		grants := []models.Grant{{Permission: models.PermissionUserManage}}
		ctx := api.ContextWithTransaction(api.ContextWithPrincipal(test.Context(), &api.Principal{User: admin, Permissions: models.NewEffectivePermissions(grants)}), transaction)
		if err := resolver.DeleteUser(ctx, DeleteUserArguments{UserID: ownerId}); err != nil {
			return err
		}
		return rolledBack
	}); !errors.Is(err, rolledBack) {
		test.Fatal(err)
	}
	for _, name := range []string{mineSmall, mineVideo, partName} {
		if !exists(name) {
			test.Fatalf("%s was deleted with an account that was not", name)
		}
	}
	if rows := dbtest.QueryString(test, world.Database, "SELECT count(*) FROM photo WHERE user_id = '"+ownerId+"'"); rows != "1" {
		test.Fatalf("the rolled back deletion left %s photos", rows)
	}

	world.Ask(adminId, []models.Permission{models.PermissionUserManage}, func(ctx context.Context) {
		if err := resolver.DeleteUser(ctx, DeleteUserArguments{UserID: ownerId}); err != nil {
			test.Fatal(err)
		}
		for _, name := range []string{mineSmall, mineVideo, partName} {
			if !exists(name) {
				test.Errorf("%s was deleted before the account was", name)
			}
		}
	})
	for _, name := range []string{mineSmall, mineVideo, partName} {
		if exists(name) {
			test.Errorf("%s is still in the store after its account went", name)
		}
	}
	if !exists(theirSmall) {
		test.Error("another account's preview was deleted")
	}
	if rows := dbtest.QueryString(test, world.Database, "SELECT count(*) FROM photo WHERE user_id = '"+ownerId+"'"); rows != "0" {
		test.Errorf("%s photos of the account are left", rows)
	}
	// The blobs of the files are still there, for the cleanup of blobs.
	if rows := dbtest.QueryString(test, world.Database, "SELECT count(*) FROM photo_blob"); rows != "2" {
		test.Errorf("%s blobs, want both", rows)
	}
}
