package ingest

import (
	"context"
	"testing"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestScanErrorKeepsSentinelsWhenRedacting(t *testing.T) {
	t.Parallel()
	for _, sentinel := range []error{ErrSourceChanged, context.Canceled, context.DeadlineExceeded} {
		wrapped := errorprefix.Errorf("ingest: reading a private path: %w", sentinel)
		secrets := map[string]string{"token": errorprefix.ForPerson(sentinel)}
		if scanError(wrapped, secrets) != sentinel {
			t.Errorf("expected the bare sentinel for %v", sentinel)
		}
	}
}
