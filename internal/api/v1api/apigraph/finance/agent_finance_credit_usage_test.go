package finance_test

import (
	"context"
	"strings"
	"testing"
	"time"

	financeapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/finance"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/models"
)

// Through the API, from what syncs stored: a card whose institution writes
// what is owed as negative, a limit the provider gave, a card in another
// currency converted at today's rate, and a card with no limit to find.
// Another person sees none of the owner's cards.
func TestCreditUsageThroughTheAPI(test *testing.T) {
	fixture := newFinanceFixture(test, true)
	source, _, _ := fixture.seedFinanceSource(test)
	balanceAt := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if _, err := tx.ApplyFinanceSync(fixture.ownerAgent.ID, source.ID, &finance.SyncResult{Accounts: []finance.Account{
			{ProviderAccountID: "card-derived", AccountName: "Example Rewards Card", AccountKind: "credit", CurrencyCode: "USD",
				CurrentBalance: "-250", AvailableBalance: "750", BalanceAt: balanceAt},
			{ProviderAccountID: "card-limited", AccountName: "Example Travel Card", AccountKind: "credit", CurrencyCode: "USD",
				CurrentBalance: "-600", AvailableBalance: "100", CreditLimitAmount: "1000", BalanceAt: balanceAt},
			{ProviderAccountID: "card-euro", AccountName: "Example Euro Card", AccountKind: "credit", CurrencyCode: "EUR",
				CurrentBalance: "-100", AvailableBalance: "400", BalanceAt: balanceAt},
			{ProviderAccountID: "card-unknown", AccountName: "Example Store Card", AccountKind: "credit", CurrencyCode: "USD",
				CurrentBalance: "-80", BalanceAt: balanceAt},
		}}, "2026-09-20"); err != nil {
			test.Fatal(err)
		}
		// Converted at today's rate, and a rate is used up to a week after
		// its day, so the rate is dated from the clock.
		if _, err := tx.UpsertExchangeRates([]models.ExchangeRate{
			{RateOn: time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly), CurrencyCode: "USD", EuroRate: "1.2500000000", RateSource: models.RateSourceECB},
		}); err != nil {
			test.Fatal(err)
		}
	})
	fixture.as(test, fixture.owner, func(ctx context.Context, tx db.Transaction) {
		usage, err := fixture.resolver.CreditUsage(ctx, financeapi.CreditUsageArguments{})
		if err != nil {
			test.Fatal(err)
		}
		// The checking account the fixture seeds makes USD the reporting
		// currency. 250 + 600 + 125, against 1000 + 1000 + 625.
		if usage.ReportingCurrencyCode != "USD" || usage.TotalOwedAmount != "975.0000" || usage.TotalCreditLimitAmount != "2625.0000" ||
			usage.UsageShare == nil || *usage.UsageShare != 0.3714 {
			test.Errorf("usage %+v share %v", usage, usage.UsageShare)
		}
		if len(usage.CreditCards) != 4 || usage.LeftOutCardCount != 1 || usage.LeftOutOwedAmount != "80.0000" {
			test.Fatalf("cards %+v", usage)
		}
		first := usage.CreditCards[0]
		if first.AccountName != "Example Travel Card" || first.CreditLimitSource != models.CreditLimitSourceProvider || first.OwedAmount != "600.0000" {
			test.Errorf("the highest usage first: %+v", first)
		}
		if last := usage.CreditCards[3]; last.AccountName != "Example Store Card" || last.CreditLimitSource != models.CreditLimitSourceUnknown {
			test.Errorf("the unknown limit last: %+v", last)
		}

		// Into a currency nobody publishes, nothing adds up and both are
		// named, while each card keeps its own share.
		usage, err = fixture.resolver.CreditUsage(ctx, financeapi.CreditUsageArguments{CurrencyCode: "ZZZ"})
		if err != nil {
			test.Fatal(err)
		}
		if usage.UsageShare != nil || strings.Join(usage.UnconvertedCurrencyCodes, ",") != "EUR,USD" || usage.CreditCards[0].UsageShare == nil {
			test.Errorf("unconverted %+v", usage)
		}
		// The card with no limit is named by its currency, not said to be
		// left out owing nothing.
		if usage.LeftOutCardCount != 0 || usage.LeftOutOwedAmount != "0.0000" {
			test.Errorf("left out %d owing %s into a currency with no rate", usage.LeftOutCardCount, usage.LeftOutOwedAmount)
		}

		accounts, err := fixture.resolver.FinanceAccounts(ctx, financeapi.FinanceAccountsArguments{})
		if err != nil {
			test.Fatal(err)
		}
		for _, account := range accounts {
			if account.AccountName == "Example Travel Card" && account.CreditLimitAmount != "1000.0000" {
				test.Errorf("the account carries the provider's limit: %+v", account)
			}
		}
	})
	fixture.as(test, fixture.stranger, func(ctx context.Context, tx db.Transaction) {
		usage, err := fixture.resolver.CreditUsage(ctx, financeapi.CreditUsageArguments{})
		if err != nil {
			test.Fatal(err)
		}
		if len(usage.CreditCards) != 0 || usage.UsageShare != nil {
			test.Errorf("a stranger sees %+v", usage)
		}
	})
}
