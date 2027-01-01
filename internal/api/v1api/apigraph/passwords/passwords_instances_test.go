package passwords_test

import (
	passwordapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/passwords"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"strings"
	"testing"
)

// The wrong proofs given to unlock Passwords are counted in the database, so a
// second instance of the server shares the tries the first one has spent.
func TestWrongProofsAreCountedAcrossInstances(test *testing.T) {
	test.Parallel()
	world := newPasswordsWorld(test)
	ada := graphtest.NewPasswordsDevice(test, world.ada)
	world.setUp(test, ada)
	wrongProof, _ := graphtest.ProofOf("a wrong secret")
	rightProof, _ := graphtest.ProofOf(ada.UnlockProof)

	for range passwordapi.PasswordUnlockFailuresBurst {
		_, failures := world.CallWith(test, world.ada, unlockPasswordsQuery, map[string]any{"proof": wrongProof})
		if message := strings.Join(failures, "; "); !strings.Contains(message, "That passphrase is not right.") {
			test.Fatalf("a wrong proof: %s", message)
		}
	}

	first := *world
	world.connect(test)
	defer func() { *world = first }()
	if message := world.Refusal(test, world.ada, unlockPasswordsQuery, map[string]any{"proof": rightProof}); !strings.Contains(message, "too many attempts") {
		test.Fatalf("the right proof on a second instance after the tries were spent on the first: %s", message)
	}
}
