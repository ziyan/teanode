package apigraph

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/util/errorprefix"
	"github.com/ziyan/teanode/internal/util/mailparse"
)

// multipartOverhead is room, beyond the files themselves, for the
// boundaries and headers of a multipart body of any sensible number of
// parts.
const multipartOverhead = 64 * 1024

var errTooLarge = errorprefix.New("apigraph: the files come to more than a message may be")

// readUploads reads every "file" part of a multipart body, up to the limit
// across all of them.
func readUploads(request *http.Request, limit uint64) ([]*mailparse.Attachment, error) {
	reader, err := request.MultipartReader()
	if err != nil {
		return nil, errorprefix.Errorf("apigraph: expected a multipart body: %w", err)
	}
	var uploads []*mailparse.Attachment
	var total uint64
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errorprefix.Errorf("apigraph: could not read the upload: %w", err)
		}
		if part.FormName() != "file" || part.FileName() == "" {
			_ = part.Close()
			continue
		}
		remaining := int64(-1)
		if limit > 0 {
			remaining = int64(limit-total) + 1
		}
		var content []byte
		if remaining >= 0 {
			content, err = io.ReadAll(io.LimitReader(part, remaining))
		} else {
			content, err = io.ReadAll(part)
		}
		_ = part.Close()
		if err != nil {
			return nil, errorprefix.Errorf("apigraph: could not read %q: %w", part.FileName(), err)
		}
		total += uint64(len(content))
		if limit > 0 && total > limit {
			return nil, errTooLarge
		}
		contentType := strings.TrimSpace(part.Header.Get("Content-Type"))
		if contentType == "application/octet-stream" {
			contentType = ""
		}
		uploads = append(uploads, &mailparse.Attachment{
			Filename:    part.FileName(),
			ContentType: contentType,
			Content:     content,
		})
	}
	if len(uploads) == 0 {
		return nil, errorprefix.New("apigraph: no file was sent")
	}
	return uploads, nil
}

func writeJson(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

// writeUploadError answers for what went wrong short of reading the files.
func writeUploadError(response http.ResponseWriter, username string, err error) {
	switch {
	case errors.Is(err, errTooLarge):
		writeJson(response, http.StatusRequestEntityTooLarge, map[string]string{"error": errorprefix.ForPerson(err)})
	case errors.Is(err, api.ErrNotFound):
		writeJson(response, http.StatusNotFound, map[string]string{"error": "no such draft or mailbox"})
	case errors.Is(err, api.ErrInvalidArguments):
		writeJson(response, http.StatusBadRequest, map[string]string{"error": errorprefix.ForPerson(err)})
	default:
		log.Errorf("attaching files to a draft for %q failed: %s", username, err)
		writeJson(response, http.StatusInternalServerError, map[string]string{"error": "the files could not be attached"})
	}
}
