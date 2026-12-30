package apigraph

import (
	"testing"

	"github.com/ziyan/teanode/internal/finance"
)

func TestFinanceRefusalCopiesKeepTheirOldText(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		copy   func(error) error
		source error
		want   string
	}{
		{"receipt", receiptError, finance.ErrReceiptRefused, "api: invalid arguments: the receipt was not recorded"},
		{"tax document", taxDocumentError, finance.ErrTaxDocumentRefused, "api: invalid arguments: the tax document was not recorded"},
		{"transaction rows", transactionRowsError, finance.ErrTransactionRowsRefused, "api: invalid arguments: the transactions were not imported"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.copy(testCase.source); got == nil || got.Error() != testCase.want {
				t.Fatalf("copied refusal = %v, want %q", got, testCase.want)
			}
		})
	}
}
