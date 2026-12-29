package security_test

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/ziyan/teanode/internal/util/security"
)

var passwords = []string{
	"password",
	"test123",
	"Pa$$w0rd!",
}

func TestPassword(t *testing.T) {
	t.Parallel()
	for _, password := range passwords {
		password := password
		t.Run(password, func(t *testing.T) {
			t.Parallel()
			passwordHash, err := security.HashPassword(password)
			if err != nil {
				t.Fatal(err)
			}

			ok, err := security.VerifyPassword(passwordHash, password)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				t.Fatalf("password should have passed verification")
			}

			ok, err = security.VerifyPassword(passwordHash, password+"1")
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				t.Fatalf("password should not have passed verification")
			}
		})
	}
}

// Nothing here turns on the cheap hash of the tests, so this is what a server
// stores.
func TestAPasswordIsHashedAtTheFullCost(t *testing.T) {
	hash, err := security.HashPassword("an invented password")
	if err != nil {
		t.Fatal(err)
	}
	if cost, err := bcrypt.Cost(hash); err != nil || cost != security.PasswordCost {
		t.Fatalf("hashed at cost %d (%v), want %d", cost, err, security.PasswordCost)
	}
}
