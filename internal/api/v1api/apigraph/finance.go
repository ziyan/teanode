package apigraph

import (
	"context"

	"github.com/ziyan/teanode/internal/api"
	financeapi "github.com/ziyan/teanode/internal/api/v1api/apigraph/finance"
	"github.com/ziyan/teanode/internal/models"
)

func (self *graph) initializeFinance() {
	self.FinanceResolver = &financeapi.FinanceResolver{
		Database:           self.database,
		Config:             self.config,
		Storage:            self.storage,
		AgentWorker:        self.agentWorker,
		RequireAgentPerson: self.requireAgentPerson,
		RequireShareOwner:  self.requireShareOwner,
		RequireItems:       self.requireItems,
		TellAboutShare:     self.tellAboutShare,
		Writing:            self.writing,
	}
}

func (self *graph) requireFinanceReader(ctx context.Context) (*api.Principal, error) {
	return financeapi.RequireFinanceReader(ctx, self.FinanceResolver)
}

func (self *graph) requireFinanceOffered() error {
	return financeapi.RequireFinanceOffered(self.FinanceResolver)
}

func requireFinanceNotAgent(ctx context.Context) error { return financeapi.RequireFinanceNotAgent(ctx) }
func financeError(err error) error                     { return financeapi.FinanceError(err) }
func describeSharedFinanceAccount(reached *models.ReachedFinanceAccount) (*SharedFinanceAccountView, error) {
	return financeapi.DescribeSharedFinanceAccount(reached)
}

func personYesterday(principal *api.Principal) string { return financeapi.PersonYesterday(principal) }

type (
	AnnotateTransactionArguments           = financeapi.AnnotateTransactionArguments
	AssetArguments                         = financeapi.AssetArguments
	AssetHistoryView                       = financeapi.AssetHistoryView
	AssetsArguments                        = financeapi.AssetsArguments
	BudgetStatusArguments                  = financeapi.BudgetStatusArguments
	CashFlowArguments                      = financeapi.CashFlowArguments
	CashFlowMonthView                      = financeapi.CashFlowMonthView
	CashFlowView                           = financeapi.CashFlowView
	CategorizeTransactionArguments         = financeapi.CategorizeTransactionArguments
	CategorizeTransactionView              = financeapi.CategorizeTransactionView
	CategorizeTransactionsArguments        = financeapi.CategorizeTransactionsArguments
	CategorizeTransactionsView             = financeapi.CategorizeTransactionsView
	CloseAssetArguments                    = financeapi.CloseAssetArguments
	CloseSavingsTargetArguments            = financeapi.CloseSavingsTargetArguments
	CompleteFinanceLinkArguments           = financeapi.CompleteFinanceLinkArguments
	ConfirmedSpendingRule                  = financeapi.ConfirmedSpendingRule
	ConvertCurrencyArguments               = financeapi.ConvertCurrencyArguments
	ConvertedNetWorthPoint                 = financeapi.ConvertedNetWorthPoint
	CountTransactionArguments              = financeapi.CountTransactionArguments
	CreateAssetArguments                   = financeapi.CreateAssetArguments
	CreateFinanceLinkTokenArguments        = financeapi.CreateFinanceLinkTokenArguments
	CreateSavingsTargetArguments           = financeapi.CreateSavingsTargetArguments
	CreateSpendingCategoryArguments        = financeapi.CreateSpendingCategoryArguments
	CreateSpendingRuleArguments            = financeapi.CreateSpendingRuleArguments
	CreditCardUsageView                    = financeapi.CreditCardUsageView
	CreditUsageArguments                   = financeapi.CreditUsageArguments
	CreditUsageView                        = financeapi.CreditUsageView
	CurrencyCashFlowMonthView              = financeapi.CurrencyCashFlowMonthView
	CurrencyConversionView                 = financeapi.CurrencyConversionView
	ExchangeRateArguments                  = financeapi.ExchangeRateArguments
	FinanceAccountView                     = financeapi.FinanceAccountView
	FinanceAccountsArguments               = financeapi.FinanceAccountsArguments
	FinanceConvertedSummaryRow             = financeapi.FinanceConvertedSummaryRow
	FinanceCurrencyTotal                   = financeapi.FinanceCurrencyTotal
	FinanceImport                          = financeapi.FinanceImport
	FinanceImportKind                      = financeapi.FinanceImportKind
	FinanceImportPage                      = financeapi.FinanceImportPage
	FinanceImportSource                    = financeapi.FinanceImportSource
	FinanceImportsArguments                = financeapi.FinanceImportsArguments
	FinanceLinkTokenView                   = financeapi.FinanceLinkTokenView
	FinanceMutation                        = financeapi.FinanceMutation
	FinanceProviderView                    = financeapi.FinanceProviderView
	FinanceQuery                           = financeapi.FinanceQuery
	FinanceReceiptPageView                 = financeapi.FinanceReceiptPageView
	FinanceReceiptsArguments               = financeapi.FinanceReceiptsArguments
	FinanceShareAllView                    = financeapi.FinanceShareAllView
	FinanceShareMutation                   = financeapi.FinanceShareMutation
	FinanceShareQuery                      = financeapi.FinanceShareQuery
	FinanceShareView                       = financeapi.FinanceShareView
	FinanceSourceArguments                 = financeapi.FinanceSourceArguments
	FinanceSourceView                      = financeapi.FinanceSourceView
	FinanceSpendingSummaryArguments        = financeapi.FinanceSpendingSummaryArguments
	FinanceSpendingSummaryView             = financeapi.FinanceSpendingSummaryView
	FinanceTradePageView                   = financeapi.FinanceTradePageView
	FinanceTradesArguments                 = financeapi.FinanceTradesArguments
	FinanceTransactionPageView             = financeapi.FinanceTransactionPageView
	FinanceTransactionsArguments           = financeapi.FinanceTransactionsArguments
	ImportFinanceCredentialArguments       = financeapi.ImportFinanceCredentialArguments
	ImportStatementArguments               = financeapi.ImportStatementArguments
	ImportTransactionsArguments            = financeapi.ImportTransactionsArguments
	LinkSimpleFINArguments                 = financeapi.LinkSimpleFINArguments
	ListFinanceAccountSharesArguments      = financeapi.ListFinanceAccountSharesArguments
	ListSharedFinanceAccountsArguments     = financeapi.ListSharedFinanceAccountsArguments
	ListSharedFinanceArguments             = financeapi.ListSharedFinanceArguments
	ListSharedFinanceSpendingArguments     = financeapi.ListSharedFinanceSpendingArguments
	ListSharedFinanceTransactionsArguments = financeapi.ListSharedFinanceTransactionsArguments
	MatchReceiptArguments                  = financeapi.MatchReceiptArguments
	MonthlyTotal                           = financeapi.MonthlyTotal
	NetWorthArguments                      = financeapi.NetWorthArguments
	NetWorthView                           = financeapi.NetWorthView
	PaystubArguments                       = financeapi.PaystubArguments
	PaystubLine                            = financeapi.PaystubLine
	PaystubPageView                        = financeapi.PaystubPageView
	PaystubsArguments                      = financeapi.PaystubsArguments
	ProposeSpendingRulesArguments          = financeapi.ProposeSpendingRulesArguments
	ReadReceiptArguments                   = financeapi.ReadReceiptArguments
	ReadStatementArguments                 = financeapi.ReadStatementArguments
	ReadTaxDocumentArguments               = financeapi.ReadTaxDocumentArguments
	ReceiptArguments                       = financeapi.ReceiptArguments
	ReceiptLine                            = financeapi.ReceiptLine
	ReceiptMatchCandidateView              = financeapi.ReceiptMatchCandidateView
	ReceiptPreviewView                     = financeapi.ReceiptPreviewView
	ReceiptReadingView                     = financeapi.ReceiptReadingView
	RecordPaystubArguments                 = financeapi.RecordPaystubArguments
	RecordReceiptArguments                 = financeapi.RecordReceiptArguments
	RecordTaxFormArguments                 = financeapi.RecordTaxFormArguments
	RecordValuationArguments               = financeapi.RecordValuationArguments
	RecordedReceiptView                    = financeapi.RecordedReceiptView
	RenameStatementAccountArguments        = financeapi.RenameStatementAccountArguments
	ReportingCurrencyView                  = financeapi.ReportingCurrencyView
	SavingSummaryArguments                 = financeapi.SavingSummaryArguments
	SavingsTargetArguments                 = financeapi.SavingsTargetArguments
	SavingsTargetView                      = financeapi.SavingsTargetView
	SetBudgetArguments                     = financeapi.SetBudgetArguments
	SetReportingCurrencyArguments          = financeapi.SetReportingCurrencyArguments
	SetTaxFilingStatusArguments            = financeapi.SetTaxFilingStatusArguments
	SetTaxYearSettingArguments             = financeapi.SetTaxYearSettingArguments
	ShareFinanceAccountArguments           = financeapi.ShareFinanceAccountArguments
	ShareFinanceArguments                  = financeapi.ShareFinanceArguments
	SharedFinanceTransactionPageView       = financeapi.SharedFinanceTransactionPageView
	SharedFinanceView                      = financeapi.SharedFinanceView
	SpendingByDayArguments                 = financeapi.SpendingByDayArguments
	SpendingByDayView                      = financeapi.SpendingByDayView
	SpendingCategoryArguments              = financeapi.SpendingCategoryArguments
	SpendingDayView                        = financeapi.SpendingDayView
	SpendingRuleArguments                  = financeapi.SpendingRuleArguments
	SpendingRuleProposalView               = financeapi.SpendingRuleProposalView
	SpendingRuleProposalsView              = financeapi.SpendingRuleProposalsView
	StatementAccountArguments              = financeapi.StatementAccountArguments
	StatementAccountDeletedView            = financeapi.StatementAccountDeletedView
	StatementImportView                    = financeapi.StatementImportView
	StatementReadingView                   = financeapi.StatementReadingView
	TaxDocumentAddressView                 = financeapi.TaxDocumentAddressView
	TaxDocumentReadingView                 = financeapi.TaxDocumentReadingView
	TaxFormArguments                       = financeapi.TaxFormArguments
	TaxFormEntry                           = financeapi.TaxFormEntry
	TaxFormPageView                        = financeapi.TaxFormPageView
	TaxFormView                            = financeapi.TaxFormView
	TaxFormsArguments                      = financeapi.TaxFormsArguments
	TaxYearArguments                       = financeapi.TaxYearArguments
	TaxYearSettingArguments                = financeapi.TaxYearSettingArguments
	TransactionRow                         = financeapi.TransactionRow
	TransactionRowPreview                  = financeapi.TransactionRowPreview
	TransactionRowsPreviewView             = financeapi.TransactionRowsPreviewView
	UnmatchReceiptArguments                = financeapi.UnmatchReceiptArguments
	UnshareFinanceAccountArguments         = financeapi.UnshareFinanceAccountArguments
	UnshareFinanceArguments                = financeapi.UnshareFinanceArguments
	UpdateAssetArguments                   = financeapi.UpdateAssetArguments
	UpdateSavingsTargetArguments           = financeapi.UpdateSavingsTargetArguments
	UpdateSpendingCategoryArguments        = financeapi.UpdateSpendingCategoryArguments
	UpdateSpendingRuleArguments            = financeapi.UpdateSpendingRuleArguments
	ValuationArguments                     = financeapi.ValuationArguments
)
