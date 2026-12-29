package agent

import (
	"crypto/hmac"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/util/security"
)

// The drawer framed into another site cannot put a header on a picture
// or a framed page. A signed address opens just that file until it expires.

// ShareToOpenFor is how long an address made to open a file now stays good:
// one the drawer draws, or one handed to a program over MCP to fetch. Short,
// because it is made afresh each time, and an address that opens a file
// without a sign-in should not outlive the moment it was made for.
const ShareToOpenFor = 6 * time.Hour

// ShareAttachment is the query value that opens the file until the time
// given, or "" when the server has no secret to sign with.
func (self *Agent) ShareAttachment(attachmentId string, until time.Time) string {
	secret := self.settings.Configuration().Secret()
	if len(secret) == 0 {
		return ""
	}
	expires := strconv.FormatInt(until.Unix(), 10)
	return expires + "." + hex.EncodeToString(security.SignString(attachmentId+"\n"+expires, secret))
}

// SharedAttachment says whether the query value opens the file now.
func (self *Agent) SharedAttachment(attachmentId, share string) bool {
	secret := self.settings.Configuration().Secret()
	expires, signature, ok := strings.Cut(share, ".")
	if !ok || len(secret) == 0 {
		return false
	}
	until, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || time.Now().Unix() > until {
		return false
	}
	given, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	return hmac.Equal(given, security.SignString(attachmentId+"\n"+expires, secret))
}
