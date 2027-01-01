package apigraph

import (
	"context"

	locationapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/location"
	photoapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/photos"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializePhotos() {
	self.PhotoResolver = &photoapi.PhotoResolver{
		Database:           self.database,
		Config:             self.config,
		Storage:            self.storage,
		Settings:           self.settings,
		PhoneNotifier:      self.phoneNotifier,
		TellAboutShare:     self.tellAboutShare,
		AgentWorker:        self.agentWorker,
		CirclePeopleOf:     self.circlePeopleOf,
		OwnContact:         self.ownContact,
		ImpersonatorOf:     self.impersonatorOf,
		AuditPrincipal:     self.auditPrincipal,
		InShortTransaction: self.inShortTransaction,
		IsServiceEnabled:   self.isServiceEnabled,
		RequireService:     self.requireService,
		NewPlaceProvider:   self.newPlaceProvider,
		DescribePlace:      locationapi.DescribePlace,
	}
}

func (self *graph) withFilesAndPreviews(ctx context.Context, userId string, photos []*models.Photo, placeShownOfUserId string) error {
	return photoapi.WithFilesAndPreviews(ctx, self.PhotoResolver, userId, photos, placeShownOfUserId)
}

type CreatePhotoAlbumArguments = photoapi.CreatePhotoAlbumArguments
type DescribePhotoArguments = photoapi.DescribePhotoArguments
type FindPhotosArguments = photoapi.FindPhotosArguments
type HidePhotoFaceGroupArguments = photoapi.HidePhotoFaceGroupArguments
type ListPhotoAlbumsArguments = photoapi.ListPhotoAlbumsArguments
type ListPhotoFaceGroupsArguments = photoapi.ListPhotoFaceGroupsArguments
type ListPhotosArguments = photoapi.ListPhotosArguments
type MergePhotoFaceGroupsArguments = photoapi.MergePhotoFaceGroupsArguments
type NamePhotoFaceGroupArguments = photoapi.NamePhotoFaceGroupArguments
type NamedPhotoFaceGroup = photoapi.NamedPhotoFaceGroup
type PhotoAlbumArguments = photoapi.PhotoAlbumArguments
type PhotoAlbumMutation = photoapi.PhotoAlbumMutation
type PhotoAlbumPhotosArguments = photoapi.PhotoAlbumPhotosArguments
type PhotoAlbumQuery = photoapi.PhotoAlbumQuery
type PhotoAlbumShareArguments = photoapi.PhotoAlbumShareArguments
type PhotoAlbumShareView = photoapi.PhotoAlbumShareView
type PhotoArguments = photoapi.PhotoArguments
type PhotoFaceArguments = photoapi.PhotoFaceArguments
type PhotoFaceGroupArguments = photoapi.PhotoFaceGroupArguments
type PhotoFaceMutation = photoapi.PhotoFaceMutation
type PhotoFaceQuery = photoapi.PhotoFaceQuery
type PhotoIDsArguments = photoapi.PhotoIDsArguments
type PhotoLibraryView = photoapi.PhotoLibraryView
type PhotoMutation = photoapi.PhotoMutation
type PhotoPlace = photoapi.PhotoPlace
type PhotoPlaceQuery = photoapi.PhotoPlaceQuery
type PhotoPlaybackAddressArguments = photoapi.PhotoPlaybackAddressArguments
type PhotoPositionPlaceView = photoapi.PhotoPositionPlaceView
type PhotoQuery = photoapi.PhotoQuery
type PhotoView = photoapi.PhotoView
type RenamePhotoAlbumArguments = photoapi.RenamePhotoAlbumArguments
type SavePhotoFromAttachmentArguments = photoapi.SavePhotoFromAttachmentArguments
type SearchPhotoPlacesArguments = photoapi.SearchPhotoPlacesArguments
type SetPhotoAlbumCoverArguments = photoapi.SetPhotoAlbumCoverArguments
type SetPhotoFaceRecognitionArguments = photoapi.SetPhotoFaceRecognitionArguments
type SetPhotoLocationArguments = photoapi.SetPhotoLocationArguments
type SetPhotoReadingArguments = photoapi.SetPhotoReadingArguments
type SharePhotoAlbumArguments = photoapi.SharePhotoAlbumArguments
type SuggestPhotoAlbumsArguments = photoapi.SuggestPhotoAlbumsArguments
type UpdatePhotoAlbumShareArguments = photoapi.UpdatePhotoAlbumShareArguments
type UpdatePhotoArguments = photoapi.UpdatePhotoArguments
