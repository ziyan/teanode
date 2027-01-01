package graphtest

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// PasswordsDevice stands for a person's device: it makes the values the server
// stores and never opens, with a real P-256 public key, because the server
// checks that one is a point on the curve.
type PasswordsDevice struct {
	Person    *models.User
	PublicKey string
	// UnlockProof and RecoveryProof stand for the derived proofs a device sends.
	UnlockProof   string
	RecoveryProof string
	itemNumber    int
}

func NewPasswordsDevice(test *testing.T, person *models.User) *PasswordsDevice {
	test.Helper()
	return &PasswordsDevice{
		Person: person, PublicKey: NewPasswordsPublicKey(test),
		UnlockProof: "passphrase of " + person.Username, RecoveryProof: "recovery key of " + person.Username,
	}
}

func NewPasswordsPublicKey(test *testing.T) string {
	test.Helper()
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		test.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(privateKey.PublicKey().Bytes())
}

// ProofOf is the proof a device sends for a secret and the hash it stores.
func ProofOf(secret string) (string, string) {
	digest := sha256.Sum256([]byte(secret))
	return base64.StdEncoding.EncodeToString([]byte(secret)), base64.StdEncoding.EncodeToString(digest[:])
}

// SealedOf is a sealed value in the shape the server checks: version 1, a 12
// byte nonce and a ciphertext of at least the 16 byte tag, in canonical base64.
// The server never opens it, so the bytes only need to be those of the text.
func SealedOf(text string) string {
	return `{"version":1,"nonce":"` + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 12)) + `","ciphertext":"` +
		base64.StdEncoding.EncodeToString(append([]byte(text), make([]byte, 16)...)) + `"}`
}

// SealedForKeyPairOf is a key sealed for a key pair, in the shape the server
// checks: the shape of SealedOf with an ephemeral public key of 65 bytes
// starting with 04, and a ciphertext of exactly the sealed size of a 32 byte
// key (the 32 bytes and the 16 byte tag), which is all the server accepts for
// an item key sealed for a recipient or the agent. The 32 bytes are the hash of
// the text, so each text makes a different value.
func SealedForKeyPairOf(text string) string {
	return SealedForKeyPairOfSize(text, 32)
}

// SealedForKeyPairOfSize is SealedForKeyPairOf with a plaintext of a chosen
// number of bytes, for the cases where the size is the point.
func SealedForKeyPairOfSize(text string, plaintextBytes int) string {
	digest := sha256.Sum256([]byte(text))
	plaintext := bytes.Repeat(digest[:], plaintextBytes/len(digest)+1)[:plaintextBytes]
	ephemeralPublicKey := append([]byte{4}, bytes.Repeat([]byte{9}, 64)...)
	return `{"version":1,"ephemeralPublicKey":"` + base64.StdEncoding.EncodeToString(ephemeralPublicKey) + `","nonce":"` + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 12)) +
		`","ciphertext":"` + base64.StdEncoding.EncodeToString(append(plaintext, make([]byte, 16)...)) + `"}`
}

func (self *PasswordsDevice) SetupInput() map[string]any {
	_, passphraseHash := ProofOf(self.UnlockProof)
	_, recoveryHash := ProofOf(self.RecoveryProof)
	return map[string]any{
		"accountKeyByPassphrase": SealedOf("account key by passphrase"), "passphraseSalt": base64.StdEncoding.EncodeToString([]byte("0123456789abcdef")),
		"passphraseIterationCount": 600000, "passphraseProofHash": passphraseHash,
		"accountKeyByRecoveryKey": SealedOf("account key by recovery key"), "recoveryKeyProofHash": recoveryHash,
		"publicKey": self.PublicKey, "privateKeyByAccountKey": SealedOf("private key"),
	}
}

// ItemInput is the item a device saves: a new one with its own number.
func (self *PasswordsDevice) ItemInput(kind string, baseRevision any) map[string]any {
	self.itemNumber++
	return self.NamedItemInput(PasswordItemIDOfNumber(self.Person, self.itemNumber), kind, baseRevision)
}

// PasswordItemIDOfNumber is a lower case UUID that differs for each person and
// each number.
func PasswordItemIDOfNumber(person *models.User, number int) string {
	digest := sha256.Sum256([]byte(person.Username))
	return fmt.Sprintf("%x-0000-4000-8000-%012d", digest[:4], number)
}

func (self *PasswordsDevice) NamedItemInput(id, kind string, baseRevision any) map[string]any {
	return map[string]any{
		"id": id, "itemKind": kind, "encryptedFields": SealedOf("fields of " + id), "itemKey": SealedOf("item key of " + id),
		"baseRevision": baseRevision,
	}
}

func SharesInput(itemId string, grantees []any, keys []any) map[string]any {
	if grantees == nil {
		grantees = []any{}
	}
	if keys == nil {
		keys = []any{}
	}
	return map[string]any{"input": map[string]any{"itemId": itemId, "grantees": grantees, "keys": keys}}
}

const (
	PasswordsSetupFields = `isSetUp passphraseSalt passphraseIterationCount publicKey lockAfterMinutes itemCount`
	SetUpPasswordsQuery  = `mutation ($input: PasswordsSetupInput!) { SetUpPasswords(input: $input) { ` + PasswordsSetupFields + ` } }`
	PasswordItemFields   = `id ownerUserId ownerName ownerPublicKey itemKind encryptedFields itemKey isSharedWithMe revision isUsableByAgent lastUsedByAgentAt needsNewKey deletedAt createdAt updatedAt
  shares { id granteeUserId granteeCircleId granteeName recipients { userId name username publicKey hasKey } }`
	SavePasswordItemQuery      = `mutation ($input: PasswordItemInput!) { SavePasswordItem(input: $input) { ` + PasswordItemFields + ` } }`
	SetPasswordItemSharesQuery = `mutation ($input: PasswordItemSharesInput!) { SetPasswordItemShares(input: $input) { ` + PasswordItemFields + ` } }`
)

func GrantPasswords(test *testing.T, database db.Database, users ...*models.User) {
	test.Helper()
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		for _, user := range users {
			dbtest.GrantPermission(test, tx, user.ID, models.PermissionPasswordsUse)
		}
	})
}
