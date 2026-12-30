package finance

import (
	"math/big"
	"strings"

	"github.com/ziyan/teanode/internal/models"
)

// FormatReceiptValue writes an amount with as many places as its
// currency has.
func FormatReceiptValue(amountValue *big.Rat, currencyCode string) string {
	return amountValue.FloatString(CurrencyMinorUnits(currencyCode))
}

// FormatReceiptAmount writes a stored amount with as many places as its
// currency has: 0.1000 is 0.10 in dollars.
func FormatReceiptAmount(amount, currencyCode string) string {
	amountValue, err := parseDecimal(amount)
	if err != nil {
		return amount
	}
	return FormatReceiptValue(amountValue, currencyCode)
}

// IsFeeAfterSubtotal says the fees are printed after the subtotal: there
// is one, the fees come to something, and the items and discounts alone
// come to it. Fees in part before and in part after are not looked for;
// which side each sits on would need saying line by line, and a receipt
// that does it would show as unbalanced rather than be guessed at.
func IsFeeAfterSubtotal(itemsAmount, feesAmount, subtotalAmount *big.Rat) bool {
	return subtotalAmount != nil && feesAmount.Sign() != 0 && itemsAmount.Cmp(subtotalAmount) == 0
}

// IsReceiptFeeAfterSubtotal says whether a stored receipt prints its fees
// after its subtotal, with its taxes and tips, rather than among the
// items it adds up; it is worked out from the lines and the subtotal each
// time a receipt is read, never stored. An amount that cannot be read
// counts as nothing, since a stored receipt was checked when written.
func IsReceiptFeeAfterSubtotal(receipt *models.FinanceReceipt) bool {
	if receipt == nil || strings.TrimSpace(receipt.SubtotalAmount) == "" {
		return false
	}
	subtotalAmount, err := parseDecimal(strings.TrimSpace(receipt.SubtotalAmount))
	if err != nil {
		return false
	}
	itemsAmount, feesAmount := new(big.Rat), new(big.Rat)
	for _, line := range receipt.ReceiptLines {
		if line == nil {
			continue
		}
		lineAmount, err := parseDecimal(strings.TrimSpace(line.LineAmount))
		if err != nil {
			continue
		}
		switch line.ReceiptLineKind {
		case models.ReceiptLineKindItem, models.ReceiptLineKindDiscount:
			itemsAmount.Add(itemsAmount, lineAmount)
		case models.ReceiptLineKindFee:
			feesAmount.Add(feesAmount, lineAmount)
		}
	}
	return IsFeeAfterSubtotal(itemsAmount, feesAmount, subtotalAmount)
}

// ReceiptMatchCoverage is what receipts already explain of one charge:
// MatchedAmount from every receipt, OtherMatchedAmount from receipts other
// than the one being matched, and HasOtherReceipt whether any other
// receipt is matched to it at all.
type ReceiptMatchCoverage struct {
	MatchedAmount      string
	OtherMatchedAmount string
	HasOtherReceipt    bool
}
