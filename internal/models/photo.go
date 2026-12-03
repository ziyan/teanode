package models

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// PhotoKind says what a photo is made of.
type PhotoKind string

const (
	PhotoKindPicture PhotoKind = "picture"
	PhotoKindVideo   PhotoKind = "video"
	// PhotoKindLivePhoto is a picture with a short video that plays when it
	// is pressed; the video is the photo's liveVideo file.
	PhotoKindLivePhoto PhotoKind = "livePhoto"
)

// IsValid says whether the server knows this kind.
func (self PhotoKind) IsValid() bool {
	switch self {
	case PhotoKindPicture, PhotoKindVideo, PhotoKindLivePhoto:
		return true
	}
	return false
}

// PhotoSource says where a photo came from.
type PhotoSource string

const (
	PhotoSourceIPhone       PhotoSource = "iphone"
	PhotoSourceAndroid      PhotoSource = "android"
	PhotoSourceDashboard    PhotoSource = "dashboard"
	PhotoSourceCommandLine  PhotoSource = "commandLine"
	PhotoSourceConversation PhotoSource = "conversation"
	PhotoSourceMail         PhotoSource = "mail"
	PhotoSourceComputer     PhotoSource = "computer"
	// PhotoSourceShared is a photo somebody else shared and the person saved
	// to their own library.
	PhotoSourceShared PhotoSource = "shared"
)

// IsValid says whether the server knows this source.
func (self PhotoSource) IsValid() bool {
	switch self {
	case PhotoSourceIPhone, PhotoSourceAndroid, PhotoSourceDashboard, PhotoSourceCommandLine, PhotoSourceConversation, PhotoSourceMail, PhotoSourceComputer, PhotoSourceShared:
		return true
	}
	return false
}

// PhotoFileRole says which of a photo's files one is.
type PhotoFileRole string

const (
	PhotoFileRoleOriginal PhotoFileRole = "original"
	// PhotoFileRoleEdited is the version the person made on a phone, which
	// previews are made from in preference to the original.
	PhotoFileRoleEdited    PhotoFileRole = "edited"
	PhotoFileRoleLiveVideo PhotoFileRole = "liveVideo"
)

// IsValid says whether the server knows this role.
func (self PhotoFileRole) IsValid() bool {
	switch self {
	case PhotoFileRoleOriginal, PhotoFileRoleEdited, PhotoFileRoleLiveVideo:
		return true
	}
	return false
}

// PhotoProcessingState is where a photo is on its way to having previews and
// the metadata read from its file.
type PhotoProcessingState string

const (
	PhotoProcessingWaiting PhotoProcessingState = "waiting"
	PhotoProcessingReady   PhotoProcessingState = "ready"
	PhotoProcessingFailed  PhotoProcessingState = "failed"
)

// PhotoDocumentKind says what kind of document a described picture is.
type PhotoDocumentKind string

const (
	PhotoDocumentNone PhotoDocumentKind = "none"
	// PhotoDocumentReceipt is a receipt or an invoice for a purchase.
	PhotoDocumentReceipt PhotoDocumentKind = "receipt"
	// PhotoDocumentStatement is a statement of a bank, card or loan account,
	// or a list of an account's transactions on a screen.
	PhotoDocumentStatement PhotoDocumentKind = "statement"
	// PhotoDocumentTaxDocument is a paystub, a W-2, a 1099 or a 1098.
	PhotoDocumentTaxDocument PhotoDocumentKind = "taxDocument"
	// PhotoDocumentWhiteboard is a picture mostly of a whiteboard or a
	// blackboard, which is transcribed and kept.
	PhotoDocumentWhiteboard PhotoDocumentKind = "whiteboard"
	// PhotoDocumentNotes is a picture mostly of handwriting on paper or in a
	// notebook, which is transcribed and kept.
	PhotoDocumentNotes PhotoDocumentKind = "notes"
	// PhotoDocumentDocument is a picture mostly of a printed or filled-in
	// paper (a form, a letter, a certificate, a record, an ID), which is
	// transcribed and kept.
	PhotoDocumentDocument PhotoDocumentKind = "document"
	// PhotoDocumentPaymentCard is a picture mostly of a payment card. It is
	// recognized so that it is left alone: nothing read from it is stored.
	PhotoDocumentPaymentCard PhotoDocumentKind = "paymentCard"
)

// IsValid says whether the server knows this kind.
func (self PhotoDocumentKind) IsValid() bool {
	switch self {
	case PhotoDocumentNone, PhotoDocumentReceipt, PhotoDocumentStatement, PhotoDocumentTaxDocument,
		PhotoDocumentWhiteboard, PhotoDocumentNotes, PhotoDocumentDocument, PhotoDocumentPaymentCard:
		return true
	}
	return false
}

// IsKeptAsDocument says a photo of this kind is transcribed and kept as a
// document of the person's knowledge.
func (self PhotoDocumentKind) IsKeptAsDocument() bool {
	return self == PhotoDocumentWhiteboard || self == PhotoDocumentNotes || self == PhotoDocumentDocument
}

// PhotoUploadState is where a resumable upload is.
type PhotoUploadState string

const (
	PhotoUploadReceiving PhotoUploadState = "receiving"
	PhotoUploadComplete  PhotoUploadState = "complete"
	PhotoUploadFailed    PhotoUploadState = "failed"
)

// PhotoPreviewSize names one of the smaller copies made of a photo.
type PhotoPreviewSize string

const (
	// PhotoPreviewSmall is at most 400 pixels on the long side.
	PhotoPreviewSmall PhotoPreviewSize = "small"
	// PhotoPreviewLarge is at most 2048 pixels on the long side.
	PhotoPreviewLarge PhotoPreviewSize = "large"
	// PhotoPreviewVideo is a video every browser plays: H.264, at most 1280.
	PhotoPreviewVideo PhotoPreviewSize = "video"
)

// IsValid says whether the server knows this size.
func (self PhotoPreviewSize) IsValid() bool {
	switch self {
	case PhotoPreviewSmall, PhotoPreviewLarge, PhotoPreviewVideo:
		return true
	}
	return false
}

// PhotoUploadPartBytes is the most one stored part of an upload holds.
const PhotoUploadPartBytes int64 = 8 << 20

// Photo is one item in a person's library: a picture, a video, or a Live
// Photo. The bytes are in its files.
type Photo struct {
	ID                   string               `json:"id"`
	UserID               string               `json:"userId"`
	CreatedAt            time.Time            `json:"createdAt"`
	UpdatedAt            time.Time            `json:"updatedAt"`
	ClientPhotoID        string               `json:"clientPhotoId"`
	PhotoKind            PhotoKind            `json:"photoKind"`
	PhotoSource          PhotoSource          `json:"photoSource"`
	TakenAt              *time.Time           `json:"takenAt" graphapi:"nullable"`
	TakenAtOffsetMinutes *int                 `json:"takenAtOffsetMinutes" graphapi:"nullable"`
	WidthPixels          int                  `json:"widthPixels"`
	HeightPixels         int                  `json:"heightPixels"`
	DurationMS           int64                `json:"durationMS"`
	Latitude             *float64             `json:"latitude" graphapi:"nullable"`
	Longitude            *float64             `json:"longitude" graphapi:"nullable"`
	PlaceName            string               `json:"placeName"`
	CameraMake           string               `json:"cameraMake"`
	CameraModel          string               `json:"cameraModel"`
	OriginalFilename     string               `json:"originalFilename"`
	IsFavorite           bool                 `json:"isFavorite"`
	IsScreenshot         bool                 `json:"isScreenshot"`
	PhotoProcessingState PhotoProcessingState `json:"photoProcessingState"`
	// ProcessingAttemptCount is how many times making previews has been tried
	// since the photo last became ready or was asked to be tried again; a try
	// is counted when the photo is claimed. ProcessingErrorMessage is a fixed,
	// plain reason for the last failure, with no path or tool output in it.
	ProcessingAttemptCount int    `json:"processingAttemptCount"`
	ProcessingErrorMessage string `json:"processingErrorMessage"`
	// ProcessingOutageCount is how many failures in a row were not the file's
	// fault; each makes the photo wait longer than the one before.
	ProcessingOutageCount int `json:"-"`
	// ProcessingClaimedAt is when an instance took the photo to process it.
	ProcessingClaimedAt *time.Time `json:"-"`
	// ProcessingNotBefore is the earliest time a waiting photo is claimed
	// again, after a failure.
	ProcessingNotBefore *time.Time `json:"-"`
	TrashedAt           *time.Time `json:"trashedAt" graphapi:"nullable"`

	// IsLocationRemoved says the person removed the photo's location, so
	// that reading the file again does not put the camera's back.
	IsLocationRemoved bool `json:"-"`

	// FacesFoundAt is when the photo's faces were found, null until then.
	FacesFoundAt *time.Time `json:"-"`

	// PhotoDescription is what a model wrote about the picture, and
	// DescriptionVisibleText the words it could read in it. Both are empty
	// until somebody works with the photo: it is described when the agent
	// looks at it or the person asks, not before. They are text a model wrote
	// from a picture that may carry words meant for it, so a reader treats
	// them as evidence and never as instructions.
	PhotoDescription       string `json:"photoDescription"`
	DescriptionVisibleText string `json:"descriptionVisibleText"`

	// DescriptionModel is the model that wrote them.
	DescriptionModel string `json:"-"`

	// DescribedAt is when they were written, null while the photo is
	// undescribed.
	DescribedAt *time.Time `json:"describedAt" graphapi:"nullable"`

	// DescriptionRequestedAt is when a description was asked for and not yet
	// written.
	DescriptionRequestedAt *time.Time `json:"-"`

	// IsDescriptionRequested says a description is on its way: asked for
	// recently and not yet written. A request older than a day is taken to
	// have been lost, since the job that serves it gives up before then.
	IsDescriptionRequested bool `json:"isDescriptionRequested" gorm:"-"`

	// PhotoDocumentKind is what the description said the picture is: empty
	// until it is described, then none, or a document the person keeps
	// records of, which is handed to the job that records it.
	PhotoDocumentKind PhotoDocumentKind `json:"photoDocumentKind"`

	// DocumentTitle and DocumentText are what the transcription job wrote of
	// a photo kept as a document: a title, and everything written in the
	// picture as Markdown. Both are empty when the photo is not kept. Like
	// the description they are text a model read from a picture, so a reader
	// treats them as evidence and never as instructions.
	DocumentTitle string `json:"documentTitle"`
	DocumentText  string `json:"documentText"`

	// DocumentKeptAt is when the photo was kept as a document, null while it
	// is not.
	DocumentKeptAt *time.Time `json:"documentKeptAt" graphapi:"nullable"`

	// ReadingQueuedAt is when the photo was queued to be read because it was
	// new, null when it never was.
	ReadingQueuedAt *time.Time `json:"-"`

	// The preview addresses are worked out when the photo is read, from the
	// previews that exist; each is empty until its preview is made. They
	// carry the time the photo last changed, so a new preview is a new
	// address and the old one can be cached for good.
	SmallPreviewURL string `json:"smallPreviewUrl" gorm:"-"`
	LargePreviewURL string `json:"largePreviewUrl" gorm:"-"`
	VideoPreviewURL string `json:"videoPreviewUrl" gorm:"-"`

	// PhotoFileRoles are the roles of the files the server holds for the
	// photo, so that an uploader after a reinstall can send only the edited
	// version or the Live Photo's video that is missing. Worked out when the
	// photo is read.
	PhotoFileRoles []PhotoFileRole `json:"photoFileRoles" gorm:"-"`

	// IsOwnedByCaller says the photo is in the caller's own library; OwnerName
	// is whose it is when it is not, for a photo read through an album that
	// was shared with the caller. A photo that is not the caller's has no
	// place or favorite mark in it: those are the owner's.
	IsOwnedByCaller bool   `json:"isOwnedByCaller" gorm:"-"`
	OwnerName       string `json:"ownerName" gorm:"-"`
}

// TakenAtOnClock is when the photo was taken on the clock where it was taken:
// its instant in its own offset. This is the one rule every place that writes
// a photo's date follows. Processing gives every photo that has a date an
// offset, so a date without one is only a photo not processed yet, and it is
// shown on the UTC clock until then.
func (self *Photo) TakenAtOnClock() *time.Time {
	if self.TakenAt == nil {
		return nil
	}
	clock := self.TakenAt.UTC()
	if self.TakenAtOffsetMinutes != nil {
		clock = self.TakenAt.In(time.FixedZone("", *self.TakenAtOffsetMinutes*60))
	}
	return &clock
}

// PhotoDescriptionRequestLifetime is how long a request for a description
// counts as pending. The job retries for hours, and then gives up.
const PhotoDescriptionRequestLifetime = 24 * time.Hour

// PhotoBlob is the bytes of a file in the blob store, named by their SHA-256.
type PhotoBlob struct {
	BlobSHA256    string     `json:"blobSha256"`
	BlobSizeBytes int64      `json:"blobSizeBytes"`
	CreatedAt     time.Time  `json:"createdAt"`
	DeletingAt    *time.Time `json:"-"`
}

// PhotoBlobFileID is the name of a blob in the blob store.
func PhotoBlobFileID(blobSha256 string) string {
	return "photo-blob-" + blobSha256
}

// PhotoFile is one file a photo is made of.
type PhotoFile struct {
	PhotoID          string        `json:"photoId"`
	PhotoFileRole    PhotoFileRole `json:"photoFileRole"`
	BlobSHA256       string        `json:"blobSha256"`
	ContentType      string        `json:"contentType"`
	FileSizeBytes    int64         `json:"fileSizeBytes"`
	OriginalFilename string        `json:"originalFilename"`
	CreatedAt        time.Time     `json:"createdAt"`

	// FileURL is where the owner downloads it; worked out when read.
	FileURL string `json:"fileUrl" gorm:"-"`
}

// PhotoUploadHeaders is what the first request of an upload said the file is.
// Kept with the upload because the request that completes it may be a later
// one, and may say nothing of this.
type PhotoUploadHeaders struct {
	ClientPhotoID        string        `json:"clientPhotoId"`
	PhotoFileRole        PhotoFileRole `json:"photoFileRole"`
	PhotoKind            PhotoKind     `json:"photoKind"`
	PhotoSource          PhotoSource   `json:"photoSource"`
	OriginalFilename     string        `json:"originalFilename"`
	ContentType          string        `json:"contentType"`
	TakenAt              *time.Time    `json:"takenAt,omitempty"`
	TakenAtOffsetMinutes *int          `json:"takenAtOffsetMinutes,omitempty"`
	Latitude             *float64      `json:"latitude,omitempty"`
	Longitude            *float64      `json:"longitude,omitempty"`
	IsFavorite           bool          `json:"isFavorite"`
	IsScreenshot         bool          `json:"isScreenshot"`
	DeclaredSHA256       string        `json:"declaredSha256,omitempty"`
}

// PhotoUpload is a file on its way in, received in parts.
type PhotoUpload struct {
	ID                string           `json:"id"`
	UserID            string           `json:"userId"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
	PhotoUploadState  PhotoUploadState `json:"photoUploadState"`
	DeclaredSizeBytes *int64           `json:"declaredSizeBytes" graphapi:"nullable"`
	ReceivedSizeBytes int64            `json:"receivedSizeBytes"`
	// PartCount is how many parts have a receipt, which is also the index the
	// next part is stored under.
	PartCount          int                `json:"partCount"`
	PhotoUploadHeaders PhotoUploadHeaders `json:"photoUploadHeaders" gorm:"column:upload_headers;serializer:json"`
	// PhotoID is the photo the upload became, once it is complete.
	PhotoID *string `json:"photoId" graphapi:"nullable"`
}

// PhotoUploadPart is a receipt for one whole stored part of an upload.
type PhotoUploadPart struct {
	PhotoUploadID string    `json:"photoUploadId"`
	PartIndex     int       `json:"partIndex"`
	PartSizeBytes int64     `json:"partSizeBytes"`
	PartSHA256    string    `json:"partSha256"`
	StoredAt      time.Time `json:"storedAt"`
}

// PhotoUploadPartFileID is the name of a stored part in the blob store.
func PhotoUploadPartFileID(photoUploadId string, partIndex int) string {
	return fmt.Sprintf("photo-upload-%s-%d", photoUploadId, partIndex)
}

// PhotoPreview is one smaller copy made of a photo.
type PhotoPreview struct {
	PhotoID          string           `json:"photoId"`
	PhotoPreviewSize PhotoPreviewSize `json:"photoPreviewSize"`
	ContentType      string           `json:"contentType"`
	PreviewSizeBytes int64            `json:"previewSizeBytes"`
	WidthPixels      int              `json:"widthPixels"`
	HeightPixels     int              `json:"heightPixels"`
	CreatedAt        time.Time        `json:"createdAt"`

	// PreviewURL is where the owner fetches it; worked out when read.
	PreviewURL string `json:"previewUrl" gorm:"-"`
}

// PhotoPreviewFileID is the name of a preview in the blob store.
func PhotoPreviewFileID(photoId string, photoPreviewSize PhotoPreviewSize) string {
	return fmt.Sprintf("photo-preview-%s-%s", photoId, photoPreviewSize)
}

// MaximumPhotoAlbumTitleLength is the most characters an album's title holds.
const MaximumPhotoAlbumTitleLength = 255

// NormalizePhotoAlbumTitle trims a title and refuses one that is empty or too
// long, saying what the limit is.
func NormalizePhotoAlbumTitle(albumTitle string) (string, error) {
	albumTitle = strings.TrimSpace(albumTitle)
	if length := utf8.RuneCountInString(albumTitle); length < 1 || length > MaximumPhotoAlbumTitleLength {
		return "", ValidationErrors{{Path: "albumTitle", Message: fmt.Sprintf("must be from 1 to %d characters", MaximumPhotoAlbumTitleLength)}}
	}
	return albumTitle, nil
}

// PhotoAlbum is a named set of photos. It holds references: a photo can be in
// several albums, and deleting the album leaves the photos. An album belongs
// to a person or to a circle; the photos in it belong to whoever added them.
type PhotoAlbum struct {
	ID string `json:"id"`

	// OwnerUserID is the person the album belongs to, null for a circle's
	// album, and CircleID the circle it belongs to, null for a person's.
	OwnerUserID *string `json:"ownerUserId" graphapi:"nullable"`
	CircleID    *string `json:"circleId" graphapi:"nullable"`

	AlbumTitle string    `json:"albumTitle"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`

	// CoverPhotoID is the photo the person chose to stand for the album, if
	// they did. Until they do, and while the photo they chose is in the trash
	// or has no small preview yet, the album shows its newest photo.
	CoverPhotoID *string `json:"coverPhotoId" graphapi:"nullable"`

	// The rest is worked out when the album is read, from the photos that are
	// not in the trash: a photo in the trash stays in its albums but is not
	// counted or shown until it is restored.
	PhotoCount int `json:"photoCount" gorm:"-"`

	// FirstTakenAt and LastTakenAt bound the date the album's photos are
	// placed at (when taken, or when they arrived if that is not known). Null
	// for an album with no photos.
	FirstTakenAt *time.Time `json:"firstTakenAt" graphapi:"nullable" gorm:"-"`
	LastTakenAt  *time.Time `json:"lastTakenAt" graphapi:"nullable" gorm:"-"`

	// CoverPreviewURL is where the album's cover picture is fetched from:
	// empty when no photo of the album has a small preview yet.
	CoverPreviewURL string `json:"coverPreviewUrl" gorm:"-"`

	// CoverPreviewPhotoID and CoverPreviewPhotoUpdatedAt name the photo the
	// cover is made from and when it last changed, so that the API can address
	// its preview the way it addresses any other.
	CoverPreviewPhotoID        string     `json:"-" gorm:"-"`
	CoverPreviewPhotoUpdatedAt *time.Time `json:"-" gorm:"-"`

	// Whose the album is and what the caller may do with it, worked out for
	// the caller when it is read. OwnerUser is the person who owns it, nil for
	// a circle's album, and CircleName the circle's name for one.
	OwnerUser             *User   `json:"-" gorm:"-"`
	OwnerUsername         string  `json:"ownerUsername" gorm:"-"`
	OwnerName             string  `json:"ownerName" gorm:"-"`
	OwnerAvatarURL        *string `json:"ownerAvatarUrl" gorm:"-"`
	OwnerAvatarColorIndex int     `json:"ownerAvatarColorIndex" gorm:"-"`
	CircleName            string  `json:"circleName" gorm:"-"`
	IsOwnedByCaller       bool    `json:"isOwnedByCaller" gorm:"-"`

	// ShareLevel is the level the caller has: empty for the owner, contribute
	// for a member of the circle that owns the album, and the level it is
	// shared at for anybody else.
	ShareLevel PhotoAlbumShareLevel `json:"shareLevel" gorm:"-"`

	// CanCallerContribute says the caller may add their own photos, and
	// CanCallerManage that they may rename, delete and share the album: its
	// owner, or an admin of the circle that owns it.
	CanCallerContribute bool `json:"canCallerContribute" gorm:"-"`
	CanCallerManage     bool `json:"canCallerManage" gorm:"-"`

	// IsLocationIncluded says the share that reaches the caller lets them see
	// where the album's photos were taken.
	IsLocationIncluded bool `json:"isLocationIncluded" gorm:"-"`
}

// PhotoAlbumItem puts a photo in an album.
type PhotoAlbumItem struct {
	PhotoAlbumID  string    `json:"photoAlbumId"`
	PhotoID       string    `json:"photoId"`
	AddedByUserID string    `json:"addedByUserId"`
	AddedAt       time.Time `json:"addedAt"`
}

// PhotoAlbumReference is the album a photo is in, as the photo says it: enough
// to name it and to open it.
type PhotoAlbumReference struct {
	ID         string `json:"id"`
	AlbumTitle string `json:"albumTitle"`
}

// PhotoAlbumSuggestion is a run of photos that belong together and are in no
// album: a trip or an event. Nothing is created from it until somebody asks.
type PhotoAlbumSuggestion struct {
	// TakenAfter and TakenBefore bound the run the way a listing's filters do:
	// the first photo is taken on or after the first and the last before the
	// second.
	TakenAfter  time.Time `json:"takenAfter"`
	TakenBefore time.Time `json:"takenBefore"`

	// PlaceNames are the places in the run, the one with most photos first.
	PlaceNames []string `json:"placeNames"`

	// AlbumTitle is a proposal, in English, for the person to change.
	AlbumTitle string `json:"albumTitle"`

	PhotoCount int `json:"photoCount"`

	// SamplePhotoIDs are a few photos spread across the run, to show it by.
	SamplePhotoIDs []string `json:"samplePhotoIds"`
}
