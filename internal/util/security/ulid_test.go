package security_test

import (
	"testing"

	"github.com/ziyan/teanode/internal/util/security"
)

func BenchmarkNewULID(b *testing.B) {
	for iteration := 0; iteration < b.N; iteration++ {
		security.NewULID()
	}
}
