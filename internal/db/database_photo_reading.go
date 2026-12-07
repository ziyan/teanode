package db

import (
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// PhotoReadingOperation is reading new photos as they arrive: the person's
// switch, and the photos waiting to be queued.
type PhotoReadingOperation interface {
	// IsPhotoReadingEnabled is the person's own switch for having their new
	// photos read; on until they turn it off.
	IsPhotoReadingEnabled(userId string) (bool, error)

	// SetPhotoReading switches it on or off. Off leaves what was read.
	SetPhotoReading(userId string, isEnabled bool) error

	// ListPhotosToRead lists up to limit pictures and videos of the person's
	// library, newest first, that are ready, were taken (or added, when they
	// carry no date) at or after since, and have been neither described,
	// asked to be, nor queued to be read. Photos saved from somebody else's
	// share are not read.
	ListPhotosToRead(userId string, since time.Time, limit int) ([]*models.Photo, error)

	// ListDescribedPhotosWithoutVector lists up to limit photos of the person,
	// newest first, that were described and have no vector under the model,
	// with the words the vector is made from in the description fields. A
	// photo whose vector could not be made when it was described (the
	// embedding model was out of allowance or not answering) is found here.
	ListDescribedPhotosWithoutVector(userId, model string, limit int) ([]*models.Photo, error)

	// MarkPhotoReadingQueued records that a photo was queued to be read.
	MarkPhotoReadingQueued(userId, photoId string) error

	// GetPhotoDocumentsBackfilledAt answers when the one-time pass over the
	// person's described photos began (see ClaimPhotoDocumentsBackfill), nil
	// when it has not.
	GetPhotoDocumentsBackfilledAt(userId string) (*time.Time, error)

	// ClaimPhotoDocumentsBackfill records that the one-time pass over the
	// person's photos described before documents were kept begins at the
	// time. It answers whether this call made the claim: a person is claimed
	// once, however many instances ask.
	ClaimPhotoDocumentsBackfill(userId string, at time.Time) (bool, error)

	// ListPhotosToReadAgainAsDocuments lists up to limit pictures of the
	// person's library that were described before the time and might be a
	// whiteboard, notes or a paper document: their kind is none or unknown
	// and the words read in them are at least PhotoDocumentCandidateWordsLength
	// characters, or their description names such a thing. Newest first,
	// continuing after the photo afterPhotoId when it is given. Photos that
	// are waiting for a description, are in the trash, were saved from
	// somebody else's share or are videos are not listed.
	ListPhotosToReadAgainAsDocuments(userId string, describedBefore time.Time, afterPhotoId string, limit int) ([]*models.Photo, error)
}

// PhotoDocumentCandidateWordsLength is how many characters of words read in a
// picture make it a candidate to be read again as a document.
const PhotoDocumentCandidateWordsLength = 80

// photoDocumentCandidateWords matches a description that names something
// that is kept as a document.
const photoDocumentCandidateWords = `\m(whiteboards?|blackboards?|handwriting|handwritten|notes?|notebooks?|forms?|letters?|certificates?|records?|documents?)\M`

func (self *transaction) IsPhotoReadingEnabled(userId string) (bool, error) {
	if userId == "" {
		return false, ErrNotFound
	}
	var rows []bool
	if err := self.tx.Raw(`SELECT is_photo_reading_enabled FROM "user" WHERE id = ?`, userId).Scan(&rows).Error; err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, ErrNotFound
	}
	return rows[0], nil
}

func (self *transaction) SetPhotoReading(userId string, isEnabled bool) error {
	if userId == "" {
		return ErrNotFound
	}
	changed := self.tx.Exec(`UPDATE "user" SET is_photo_reading_enabled = ? WHERE id = ?`, isEnabled, userId)
	if changed.Error != nil {
		return changed.Error
	}
	if changed.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (self *transaction) ListPhotosToRead(userId string, since time.Time, limit int) ([]*models.Photo, error) {
	if userId == "" || limit <= 0 {
		return nil, nil
	}
	var rows []*photoModel
	if err := self.tx.Where("photo.user_id = ? AND photo.trashed_at IS NULL AND photo.reading_queued_at IS NULL AND photo.described_at IS NULL"+
		" AND photo.description_requested_at IS NULL AND photo.photo_processing_state = ? AND photo.photo_kind IN ? AND photo.photo_source <> ?"+
		" AND "+photoTimelineExpression+" >= ?",
		userId, models.PhotoProcessingReady, []models.PhotoKind{models.PhotoKindPicture, models.PhotoKindLivePhoto, models.PhotoKindVideo}, models.PhotoSourceShared, since).
		Order(photoTimelineExpression + " DESC, photo.id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	photos := make([]*models.Photo, 0, len(rows))
	for _, row := range rows {
		photos = append(photos, photoFromModel(row))
	}
	return photos, nil
}

func (self *transaction) MarkPhotoReadingQueued(userId, photoId string) error {
	if userId == "" || photoId == "" {
		return ErrNotFound
	}
	// updated_at is left alone: it is part of the address of every preview.
	marked := self.tx.Model(&photoModel{}).Where("photo.id = ? AND photo.user_id = ?", photoId, userId).Update("reading_queued_at", photoNow())
	if marked.Error != nil {
		return marked.Error
	}
	if marked.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (self *transaction) GetPhotoDocumentsBackfilledAt(userId string) (*time.Time, error) {
	if userId == "" {
		return nil, ErrNotFound
	}
	var rows []struct {
		BackfilledAt *time.Time `gorm:"column:photo_documents_backfilled_at"`
	}
	if err := self.tx.Raw(`SELECT photo_documents_backfilled_at FROM "user" WHERE id = ?`, userId).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return utcTime(rows[0].BackfilledAt), nil
}

func (self *transaction) ClaimPhotoDocumentsBackfill(userId string, at time.Time) (bool, error) {
	if userId == "" {
		return false, ErrNotFound
	}
	claimed := self.tx.Exec(`UPDATE "user" SET photo_documents_backfilled_at = ? WHERE id = ? AND photo_documents_backfilled_at IS NULL`, at.UTC().Truncate(time.Microsecond), userId)
	return claimed.RowsAffected > 0, claimed.Error
}

func (self *transaction) ListPhotosToReadAgainAsDocuments(userId string, describedBefore time.Time, afterPhotoId string, limit int) ([]*models.Photo, error) {
	if userId == "" || limit <= 0 {
		return nil, nil
	}
	query := self.tx.Where("photo.user_id = ? AND photo.trashed_at IS NULL AND photo.described_at IS NOT NULL AND photo.described_at < ?"+
		" AND photo.description_requested_at IS NULL AND photo.photo_processing_state = ? AND photo.photo_kind IN ? AND photo.photo_source <> ?"+
		" AND photo.photo_document_kind IN ('', ?)"+
		" AND (char_length(photo.description_visible_text) >= ? OR photo.photo_description ~* ?)",
		userId, describedBefore, models.PhotoProcessingReady, []models.PhotoKind{models.PhotoKindPicture, models.PhotoKindLivePhoto}, models.PhotoSourceShared,
		models.PhotoDocumentNone, PhotoDocumentCandidateWordsLength, photoDocumentCandidateWords)
	if afterPhotoId != "" {
		query = query.Where("("+photoTimelineExpression+", photo.id) < (SELECT COALESCE(anchor.taken_at, anchor.created_at), anchor.id FROM photo anchor WHERE anchor.id = ?)", afterPhotoId)
	}
	var rows []*photoModel
	if err := query.Order(photoTimelineExpression + " DESC, photo.id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	photos := make([]*models.Photo, 0, len(rows))
	for _, row := range rows {
		photos = append(photos, photoFromModel(row))
	}
	return photos, nil
}

func (self *transaction) ListDescribedPhotosWithoutVector(userId, model string, limit int) ([]*models.Photo, error) {
	if userId == "" || model == "" || limit <= 0 {
		return nil, nil
	}
	var rows []*photoModel
	// A photo described with no words has nothing to make a vector of.
	if err := self.tx.Where("photo.user_id = ? AND "+photoIsReadable+" AND photo.described_at IS NOT NULL"+
		" AND (photo.photo_description <> '' OR photo.description_visible_text <> '')"+
		" AND NOT EXISTS (SELECT 1 FROM photo_vector WHERE photo_vector.photo_id = photo.id AND photo_vector.model = ?)",
		userId, photoMarkedForDeletion, model).
		Order(photoTimelineExpression + " DESC, photo.id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	photos := make([]*models.Photo, 0, len(rows))
	for _, row := range rows {
		photos = append(photos, photoFromModel(row))
	}
	return photos, nil
}
