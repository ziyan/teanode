package passwords

import (
	"os"
	"sync"
	"testing"
)

// The key of a passphrase takes seconds under the race detector, and most
// Passwords tests unlock the same person several times. Each key is derived
// once, by the real function.
func TestMain(m *testing.M) {
	type request struct {
		passphrase, salt string
		iterationCount   int
	}
	var lock sync.Mutex
	derived := map[request][]byte{}
	derive := derivePassphraseKey
	derivePassphraseKey = func(passphrase string, salt []byte, iterationCount int) ([]byte, error) {
		lock.Lock()
		defer lock.Unlock()
		asked := request{passphrase, string(salt), iterationCount}
		if key, isKnown := derived[asked]; isKnown {
			return append([]byte(nil), key...), nil
		}
		key, err := derive(passphrase, salt, iterationCount)
		if err == nil {
			derived[asked] = append([]byte(nil), key...)
		}
		return key, err
	}
	os.Exit(m.Run())
}
