package security

import (
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// PasswordCost is deliberately above the bcrypt default. A login happens
// rarely, so spending a fraction of a second on it costs nothing, while it
// makes an offline attack on a leaked configuration file costlier.
const PasswordCost = 12

// passwordCost is PasswordCost everywhere but in tests.
var passwordCost = PasswordCost

// HashPasswordsCheaplyInTests makes HashPassword take a millisecond, for tests
// that are not about hashing: under the race detector one hash takes seconds.
// It panics outside a test, so that no program can weaken a password.
func HashPasswordsCheaplyInTests() {
	if !testing.Testing() {
		panic("security: passwords are hashed cheaply only in tests")
	}
	passwordCost = bcrypt.MinCost
}

// HashPassword returns a bcrypt hash of a password.
func HashPassword(password string) ([]byte, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	if err != nil {
		return nil, err
	}
	return hash, nil
}

// VerifyPassword reports whether a password matches a hash. A mismatch is not
// an error, so that a caller cannot accidentally treat one as a success.
func VerifyPassword(hash []byte, password string) (bool, error) {
	err := bcrypt.CompareHashAndPassword(hash, []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
