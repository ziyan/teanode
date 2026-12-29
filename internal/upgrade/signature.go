package upgrade

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/util/signingkey"
)

// signatureAsset is the signature of checksumsAsset, in base64.
//
// It is made by scripts/sign-release.sh with a key that the place releases are
// published at does not have, after a second build gave the same binaries. So a
// release somebody changed there, or made there, is not installed.
const signatureAsset = checksumsAsset + ".sig"

//go:embed keys/teanode-releases-ed25519-public.pem
var releaseKeyPEM []byte

// signedText is what a release's signature covers: the checksums, and which
// version they are of, so that an older release cannot be passed off as a newer.
func signedText(version string, checksums []byte) []byte {
	return append([]byte("teanode release "+version+"\n"), checksums...)
}

// verifySignature says why a release's checksums are not to be trusted, or nil.
func (self *manager) verifySignature(version string, checksums, signature []byte) error {
	key := self.releaseKey
	if key == nil {
		builtin, err := signingkey.Parse(releaseKeyPEM)
		if err != nil {
			return fmt.Errorf("upgrade: the built-in key: %w", err)
		}
		key = builtin
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || !ed25519.Verify(key, signedText(version, checksums), decoded) {
		return fmt.Errorf("upgrade: the signature of release %s is not valid, so it is not installed", version)
	}
	return nil
}
