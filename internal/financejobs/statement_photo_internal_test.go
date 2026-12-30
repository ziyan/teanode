package financejobs

import (
	"testing"

	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

func TestFinanceRowRefusalReasonKeepsTheOldText(test *testing.T) {
	err := errorprefix.Errorf("financejobs: %w: a row has no day", finance.ErrTransactionRowsRefused)
	if got := financeRowRefusalReason(err); got != "a row has no day" {
		test.Fatalf("row refusal reason = %q", got)
	}
}
