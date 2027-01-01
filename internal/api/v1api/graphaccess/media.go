package graphaccess

import (
	"strconv"
	"strings"

	"github.com/ziyan/teanode/internal/db"
)

// MatchesTag says whether an If-None-Match names the version being served.
//
// The header may be a list, and a proxy may have weakened the validator by
// marking it W/; comparing the whole string against one tag made every one of
// those revalidate in full, every time.
func MatchesTag(given, tag string) bool {
	given = strings.TrimSpace(given)
	if given == "" {
		return false
	}
	if given == "*" {
		return true
	}
	for _, candidate := range strings.Split(given, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == tag {
			return true
		}
	}
	return false
}

// ByteRange accepts one playback range. Multipart ranges would create
// extra unbounded reads without improving sequential player seek behavior.
func ByteRange(rangeHeader string, totalBytes int64) (int64, int64, error) {
	if totalBytes <= 0 || !strings.HasPrefix(rangeHeader, "bytes=") || strings.Contains(rangeHeader, ",") {
		return 0, 0, db.ErrInvalidArguments
	}
	bounds := strings.Split(strings.TrimPrefix(rangeHeader, "bytes="), "-")
	if len(bounds) != 2 {
		return 0, 0, db.ErrInvalidArguments
	}
	if bounds[0] == "" {
		suffixBytes, err := strconv.ParseInt(bounds[1], 10, 64)
		if err != nil || suffixBytes <= 0 {
			return 0, 0, db.ErrInvalidArguments
		}
		suffixBytes = min(suffixBytes, totalBytes)
		return totalBytes - suffixBytes, suffixBytes, nil
	}
	offsetBytes, err := strconv.ParseInt(bounds[0], 10, 64)
	if err != nil || offsetBytes < 0 || offsetBytes >= totalBytes {
		return 0, 0, db.ErrInvalidArguments
	}
	lastByte := totalBytes - 1
	if bounds[1] != "" {
		lastByte, err = strconv.ParseInt(bounds[1], 10, 64)
		if err != nil || lastByte < offsetBytes {
			return 0, 0, db.ErrInvalidArguments
		}
		lastByte = min(lastByte, totalBytes-1)
	}
	return offsetBytes, lastByte - offsetBytes + 1, nil
}
