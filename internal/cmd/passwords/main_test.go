package passwords

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/ziyan/teanode/internal/passwords"
)

// Each setup uses a fresh salt. Keep the slow derivation for the passphrase change test.
func TestMain(m *testing.M) {
	derivePassphraseKey = func(passphrase string, salt []byte, iterationCount int) ([]byte, error) {
		if passwords.CheckIterationCount(iterationCount) != nil {
			return passwords.DerivePassphraseKey(passphrase, salt, iterationCount)
		}
		mac := hmac.New(sha256.New, []byte(norm.NFC.String(passphrase)))
		mac.Write(salt)
		mac.Write(binary.BigEndian.AppendUint64(nil, uint64(iterationCount)))
		return mac.Sum(nil), nil
	}
	os.Exit(m.Run())
}

func TestPassphraseKeyStandIn(test *testing.T) {
	const iterationCount = passwords.MinimumIterationCount
	keyFor := func(passphrase, salt string, iterations int) []byte {
		test.Helper()
		key, err := derivePassphraseKey(passphrase, []byte(salt), iterations)
		if err != nil || len(key) != passwords.KeyLength {
			test.Fatalf("got %d bytes, %v", len(key), err)
		}
		return key
	}
	key := keyFor("caf\u00e9", "salt", iterationCount)
	if !bytes.Equal(key, keyFor("cafe\u0301", "salt", iterationCount)) {
		test.Error("equivalent Unicode passphrases gave different keys")
	}
	if bytes.Equal(key, keyFor("wrong", "salt", iterationCount)) {
		test.Error("passphrase did not affect the key")
	}
	if bytes.Equal(key, keyFor("caf\u00e9", "other", iterationCount)) {
		test.Error("salt did not affect the key")
	}
	if bytes.Equal(key, keyFor("caf\u00e9", "salt", iterationCount+1)) {
		test.Error("iteration count did not affect the key")
	}
	for _, iterations := range []int{passwords.MinimumIterationCount - 1, passwords.MaximumIterationCount + 1} {
		if _, err := derivePassphraseKey("example", nil, iterations); err != passwords.CheckIterationCount(iterations) {
			test.Errorf("unexpected error for %d iterations: %v", iterations, err)
		}
	}
}
