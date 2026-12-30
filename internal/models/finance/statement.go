package finance

import (
	"encoding/json"
	"strings"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// ProviderKindStatement is the finance source that holds the accounts of
// imported statements: OFX files a person mails in or uploads. It has no
// credential and nothing to poll; it changes only when a statement arrives.
const ProviderKindStatement ProviderKind = "statement"

// The provider categories a statement's transactions carry. The detailed
// one is the OFX transaction type, written "ofx:DEBIT"; the primary one is
// the side of the account it was on, because a PAYMENT means paying the
// card on a card's statement and paying a bill on a bank's.
const (
	StatementCategoryPrefix             = "ofx:"
	StatementCategoryPrimaryCreditCard  = "ofx:creditcard"
	StatementCategoryPrimaryBankAccount = "ofx:bank"
)

// StatementPersonAccountNameField is the account metadata field that keeps
// the name the person gave a statement account, which every later import
// keeps instead of the name its file or rows give.
const StatementPersonAccountNameField = "personAccountName"

// StatementPersonAccountMaskField is the account metadata field that keeps
// the last digits of the account's number as the person gave them, which
// every later import keeps instead of the end of the number its file or
// rows give: a source can give a word in place of the number, or nothing.
const StatementPersonAccountMaskField = "personAccountMask"

// StatementImportedAccountMask is the end of the account's number as the
// last statement or set of rows gave it, which the account shows again
// when the person takes back the number they gave.
func StatementImportedAccountMask(providerMetadata json.RawMessage) string {
	var metadata struct {
		AccountMask string `json:"accountMask"`
	}
	if len(providerMetadata) == 0 || json.Unmarshal(providerMetadata, &metadata) != nil {
		return ""
	}
	return strings.TrimSpace(metadata.AccountMask)
}

// The fewest and the most digits the person may give as the end of an
// account's number. Screenshots find an account by the digits they show
// ending with these, so two or three would also catch screenshots of
// another account at the same institution whose number happens to end the
// same way; four is what a statement or a card shows. Eight are more than
// a statement shows while staying short of a whole number.
const (
	minimumPersonAccountMaskLength = 4
	maximumPersonAccountMaskLength = 8
)

// NormalizePersonAccountMask is the end of an account's number as the
// person typed it, trimmed, or a refusal saying what it must be: digits
// only, four to eight of them. Empty stays empty, which takes back the
// number given before.
func NormalizePersonAccountMask(accountMask string) (string, error) {
	accountMask = strings.TrimSpace(accountMask)
	if accountMask == "" {
		return "", nil
	}
	for _, character := range accountMask {
		if character < '0' || character > '9' {
			return "", errorprefix.Errorf("finance: the account number is its last digits only, %d to %d of them, such as 1234",
				minimumPersonAccountMaskLength, maximumPersonAccountMaskLength)
		}
	}
	if digitCount := len(accountMask); digitCount < minimumPersonAccountMaskLength || digitCount > maximumPersonAccountMaskLength {
		return "", errorprefix.Errorf("finance: the account number is its last %d to %d digits, and %s has %d",
			minimumPersonAccountMaskLength, maximumPersonAccountMaskLength, accountMask, digitCount)
	}
	return accountMask, nil
}
