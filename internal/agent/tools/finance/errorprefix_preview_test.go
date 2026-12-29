package finance_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestFinancePreviewsKeepTheirOldRefusalText(t *testing.T) {
	tool := financeTool(t)
	rows := strings.Replace(inventedBankRows, `"amount":"-4500"`, `"amount":"1,000"`, 1)
	receipt := strings.Replace(inventedReceiptCall, `"total_amount":"16.97"`, `"total_amount":""`, 1)
	for _, testCase := range []struct {
		name      string
		arguments string
		want      string
	}{
		{"rows", rows, `Import transactions read from pictures; they do not add up and will be refused: row 1 (2026-09-30, デンキダイ): the amount "1,000" cannot be read: write it without thousands separators`},
		{"receipt", receipt, "Record a receipt; it cannot be as printed and will be refused: give the total the receipt prints"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := tool.PreviewLine(context.Background(), json.RawMessage(testCase.arguments)); got != testCase.want {
				t.Fatalf("preview = %q, want %q", got, testCase.want)
			}
		})
	}
}
