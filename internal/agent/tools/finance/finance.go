// Package finance is the person's money as the agent reads and keeps it for
// them: their finance sources (logins at banks, card issuers, brokerages and
// lenders, linked through a provider), finance accounts, transactions and
// trades, exchange rates, net worth, spending categories and rules, budgets and
// savings targets. Every operation calls the operation of the same name the
// dashboard's Finance page and teanode finance call, so the three agree;
// the tool has no logic of its own beyond saying where a browser is needed.
package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/agent/tools/mailbox"
	"github.com/ziyan/teanode/internal/client"
	financecore "github.com/ziyan/teanode/internal/finance"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// financeOperation is one operation of the tool: the finance area's
// operation it calls, what it costs, the arguments it passes on, and
// whether its answer carries text outsiders wrote.
type financeOperation struct {
	// graphqlOperation is the finance area's operation, empty for the
	// operations the tool answers itself or that act on a source.
	graphqlOperation string
	risk             tools.Risk
	arguments        []string
	required         []string

	// isMonthShorthand says the operation takes month as shorthand for
	// the first and last day of that month (or, for cash_flow, for both
	// ends of its range of months).
	isMonthShorthand bool

	// isUntrusted marks an answer with merchant names, descriptions,
	// account or institution names, notes or evidence in it: written by
	// whoever charged the account, the provider, or a web page.
	isUntrusted bool

	// preview is the confirmation card's line for a write. The lookup
	// names what the call acts on the way the person knows it.
	preview func(lookup *previewLookup, call map[string]any) string
}

// The arguments shared by several operations.
var (
	rangeArguments      = []string{"from", "to"}
	assetArguments      = []string{"asset_name", "asset_kind", "currency_code", "valuation_source"}
	spendingRuleFields  = []string{"match_text", "spending_category_id", "finance_account_id", "minimum_amount", "maximum_amount", "rule_priority"}
	savingsTargetFields = []string{"savings_target_name", "target_amount", "currency_code", "target_on", "target_measure", "starting_amount", "started_on", "asset_ids", "finance_account_ids"}
)

// PersonOnlyAssetArguments are the asset settings the tool does not take,
// though the dashboard and teanode finance do: allowing web estimates
// sends what the estimate searches for (often a home address) to a search
// provider and to the pages read, which is the person's choice alone.
var PersonOnlyAssetArguments = []string{"estimate_description", "is_estimate_allowed"}

// operations is every operation of the tool by its name: the finance
// area's operation in snake case, a leading Finance dropped, and the few
// that stand for more than one call.
var operations = map[string]*financeOperation{
	"providers":          {graphqlOperation: "FinanceProviders", risk: tools.RiskRead},
	"sources":            {graphqlOperation: "FinanceSources", risk: tools.RiskRead, isUntrusted: true},
	"accounts":           {graphqlOperation: "FinanceAccounts", risk: tools.RiskRead, arguments: []string{"currency_code"}, isUntrusted: true},
	"credit_usage":       {graphqlOperation: "CreditUsage", risk: tools.RiskRead, arguments: []string{"currency_code"}, isUntrusted: true},
	"reporting_currency": {graphqlOperation: "ReportingCurrency", risk: tools.RiskRead},
	"statement_import":   {graphqlOperation: "StatementImport", risk: tools.RiskRead, isUntrusted: true},
	"regenerate_statement_import_address": {
		graphqlOperation: "RegenerateStatementImportAddress", risk: tools.RiskWrite,
		preview: func(*previewLookup, map[string]any) string {
			return "Give the statement import address a new token; mail to the old address will be refused"
		},
	},
	"transactions": {
		graphqlOperation: "FinanceTransactions", risk: tools.RiskRead, isUntrusted: true, isMonthShorthand: true,
		arguments: append([]string{"finance_account_id", "text", "minimum_amount", "maximum_amount", "provider_category", "spending_category_id", "is_uncategorized", "duplicate_of_transaction_id", "is_duplicate_included", "finance_transaction_ids", "limit", "offset", "after"}, rangeArguments...),
	},
	"trades": {
		graphqlOperation: "FinanceTrades", risk: tools.RiskRead, isUntrusted: true, isMonthShorthand: true,
		arguments: append([]string{"finance_account_id", "finance_security_id", "limit", "offset", "after"}, rangeArguments...),
	},
	"spending_summary": {
		graphqlOperation: "FinanceSpendingSummary", risk: tools.RiskRead, isUntrusted: true, isMonthShorthand: true,
		arguments: append([]string{"group_by", "finance_account_id", "currency_code"}, rangeArguments...),
	},
	"exchange_rate": {
		graphqlOperation: "ExchangeRate", risk: tools.RiskRead,
		arguments: []string{"from_currency_code", "to_currency_code", "rate_on"}, required: []string{"from_currency_code", "to_currency_code"},
	},
	"convert_currency": {
		graphqlOperation: "ConvertCurrency", risk: tools.RiskRead,
		arguments: []string{"amount", "from_currency_code", "to_currency_code", "rate_on"}, required: []string{"amount", "from_currency_code", "to_currency_code"},
	},
	"tax_document_address": {graphqlOperation: "TaxDocumentAddress", risk: tools.RiskRead},
	"tax_year_setting":     {graphqlOperation: "TaxYearSetting", risk: tools.RiskRead, arguments: []string{"tax_year"}, required: []string{"tax_year"}},
	"set_tax_year_setting": {
		graphqlOperation: "SetTaxYearSetting", risk: tools.RiskWrite, required: []string{"tax_year"},
		arguments: []string{"tax_year", "child_count", "other_dependent_count", "dependent_care_expense_amount", "other_income_amount",
			"charitable_contribution_amount", "property_tax_amount", "state_income_tax_paid_amount", "estimated_short_term_gain_amount", "estimated_long_term_gain_amount",
			"estimated_gain_note", "is_estimated_gain_cleared"},
		preview: func(_ *previewLookup, call map[string]any) string {
			return fmt.Sprintf("Change the %d tax year settings", wholeNumber(call["tax_year"]))
		},
	},
	"regenerate_tax_document_address": {
		graphqlOperation: "RegenerateTaxDocumentAddress", risk: tools.RiskWrite,
		preview: func(_ *previewLookup, _ map[string]any) string {
			return "Give the tax document address a new token; mail to the old address will be refused"
		},
	},
	"set_tax_filing_status": {
		graphqlOperation: "SetTaxFilingStatus", risk: tools.RiskWrite, arguments: []string{"tax_filing_status"}, required: []string{"tax_filing_status"},
		preview: func(_ *previewLookup, call map[string]any) string {
			if text(call, "tax_filing_status") == "" {
				return "Forget the filing status kept for tax estimates"
			}
			return "Estimate taxes filing " + strings.ReplaceAll(text(call, "tax_filing_status"), "_", " ")
		},
	},
	"set_reporting_currency": {
		graphqlOperation: "SetReportingCurrency", risk: tools.RiskWrite, arguments: []string{"currency_code"}, required: []string{"currency_code"},
		preview: func(_ *previewLookup, call map[string]any) string {
			return "Show totals in " + text(call, "currency_code")
		},
	},
	"net_worth": {graphqlOperation: "NetWorth", risk: tools.RiskRead, isMonthShorthand: true, arguments: append([]string{"currency_code"}, rangeArguments...)},
	"assets": {
		graphqlOperation: "Assets", risk: tools.RiskRead, isUntrusted: true,
		arguments: []string{"asset_kind", "text", "finance_account_id", "is_holding"},
	},
	"asset_history": {graphqlOperation: "AssetHistory", risk: tools.RiskRead, arguments: []string{"asset_id"}, required: []string{"asset_id"}, isUntrusted: true},
	"create_asset": {
		graphqlOperation: "CreateAsset", risk: tools.RiskWrite, isUntrusted: true,
		arguments: append([]string{"value", "valued_on"}, assetArguments...), required: []string{"asset_name", "asset_kind", "currency_code"},
		preview: func(_ *previewLookup, call map[string]any) string {
			line := fmt.Sprintf("Add %s (%s, %s) to net worth", tools.Named(text(call, "asset_name"), "an asset"), text(call, "asset_kind"), text(call, "currency_code"))
			if value := text(call, "value"); value != "" {
				line += ", worth " + value + onSuffix(call, "valued_on")
			}
			return line
		},
	},
	"update_asset": {
		graphqlOperation: "UpdateAsset", risk: tools.RiskWrite, isUntrusted: true,
		arguments: append([]string{"asset_id"}, assetArguments...), required: []string{"asset_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Change the asset " + lookup.assetName(text(call, "asset_id")) + renamedSuffix(call, "asset_name")
		},
	},
	"close_asset": {
		graphqlOperation: "CloseAsset", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"asset_id", "closed_on", "should_reopen"}, required: []string{"asset_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			name := lookup.assetName(text(call, "asset_id"))
			if isTrue(call, "should_reopen") {
				return "Open the asset " + name + " again"
			}
			return "Record the asset " + name + " as sold or paid off" + onSuffix(call, "closed_on")
		},
	},
	"delete_asset": {
		graphqlOperation: "DeleteAsset", risk: tools.RiskDestructive, arguments: []string{"asset_id"}, required: []string{"asset_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Delete the asset " + lookup.assetName(text(call, "asset_id")) + " and its whole history"
		},
	},
	"record_valuation": {
		graphqlOperation: "RecordValuation", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"asset_id", "value", "valued_on", "valuation_source", "estimate_low", "estimate_high", "valuation_note", "evidence_urls"},
		required:  []string{"asset_id", "value"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			what := "a value"
			if text(call, "valuation_source") == "agent_estimate" {
				what = "an estimate"
			}
			return fmt.Sprintf("Record %s of %s for the asset %s%s", what, text(call, "value"), lookup.assetName(text(call, "asset_id")), onSuffix(call, "valued_on"))
		},
	},
	"delete_valuation": {
		graphqlOperation: "DeleteValuation", risk: tools.RiskDestructive, arguments: []string{"valuation_id"}, required: []string{"valuation_id"},
		preview: func(*previewLookup, map[string]any) string { return "Delete a value from an asset's history" },
	},
	"spending_categories": {graphqlOperation: "SpendingCategories", risk: tools.RiskRead},
	"create_spending_category": {
		graphqlOperation: "CreateSpendingCategory", risk: tools.RiskWrite,
		arguments: []string{"spending_category_name", "parent_spending_category_id", "is_income", "is_hidden"}, required: []string{"spending_category_name"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			line := "Add the spending category " + tools.Named(text(call, "spending_category_name"), "a spending category")
			if parentId := text(call, "parent_spending_category_id"); parentId != "" {
				line += " under " + lookup.spendingCategoryName(parentId)
			}
			return line
		},
	},
	"update_spending_category": {
		graphqlOperation: "UpdateSpendingCategory", risk: tools.RiskWrite,
		arguments: []string{"spending_category_id", "spending_category_name", "parent_spending_category_id", "is_income", "is_hidden"}, required: []string{"spending_category_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Change the spending category " + lookup.spendingCategoryName(text(call, "spending_category_id")) + renamedSuffix(call, "spending_category_name")
		},
	},
	"delete_spending_category": {
		graphqlOperation: "DeleteSpendingCategory", risk: tools.RiskDestructive, arguments: []string{"spending_category_id"}, required: []string{"spending_category_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Delete the spending category " + lookup.spendingCategoryName(text(call, "spending_category_id")) +
				", its budgets and its spending rules; its transactions become uncategorized"
		},
	},
	"spending_rules": {graphqlOperation: "SpendingRules", risk: tools.RiskRead, isUntrusted: true},
	"create_spending_rule": {
		graphqlOperation: "CreateSpendingRule", risk: tools.RiskWrite, arguments: spendingRuleFields, required: []string{"match_text", "spending_category_id"}, isUntrusted: true,
		preview: func(lookup *previewLookup, call map[string]any) string {
			return fmt.Sprintf("Add a spending rule for %q that %s, applied to past transactions too", text(call, "match_text"), lookup.ruleEffect(call))
		},
	},
	"update_spending_rule": {
		graphqlOperation: "UpdateSpendingRule", risk: tools.RiskWrite, arguments: append([]string{"spending_rule_id"}, spendingRuleFields...), required: []string{"spending_rule_id"}, isUntrusted: true,
		preview: func(lookup *previewLookup, call map[string]any) string {
			line := "Change the spending rule for " + lookup.spendingRuleMatch(text(call, "spending_rule_id"))
			if _, isGiven := call["spending_category_id"]; isGiven {
				line += " so it " + lookup.ruleEffect(call)
			}
			return line + ", applied again to past transactions"
		},
	},
	"delete_spending_rule": {
		graphqlOperation: "DeleteSpendingRule", risk: tools.RiskDestructive, arguments: []string{"spending_rule_id"}, required: []string{"spending_rule_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Delete the spending rule for " + lookup.spendingRuleMatch(text(call, "spending_rule_id"))
		},
	},
	"propose_spending_rules": {
		graphqlOperation: "ProposeSpendingRules", risk: tools.RiskRead, isUntrusted: true,
		arguments: []string{"finance_transaction_ids", "spending_category_id"}, required: []string{"finance_transaction_ids", "spending_category_id"},
	},
	// categorize_transaction stands for CategorizeTransaction, for one
	// finance transaction, and CategorizeTransactions, for several (run
	// tells them apart), so one word does both as on the command line.
	"categorize_transaction": {
		risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"finance_transaction_id", "finance_transaction_ids", "spending_category_id", "should_create_spending_rule"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			financeTransactionIds := transactionIds(call)
			if len(financeTransactionIds) > 1 {
				return categorizeSeveralPreview(lookup, call, financeTransactionIds)
			}
			transaction := lookup.transaction(text(call, "finance_transaction_id"))
			if len(financeTransactionIds) == 1 {
				transaction = lookup.transaction(financeTransactionIds[0])
			}
			line := "Categorize " + transaction + " as " + lookup.spendingCategoryName(text(call, "spending_category_id"))
			if lookup.isTransferSpendingCategory(text(call, "spending_category_id")) {
				line = "Mark " + transaction + " as a transfer between their own accounts, neither spending nor income"
			}
			if isTrue(call, "should_create_spending_rule") {
				line += ", and add a spending rule for its merchant, applied to past transactions too"
			}
			return line
		},
	},
	"count_transaction": {
		graphqlOperation: "CountTransaction", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"finance_transaction_id"}, required: []string{"finance_transaction_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Count " + lookup.transaction(text(call, "finance_transaction_id")) + " as a real charge of its own, not a mirrored copy of another account's"
		},
	},
	"undo_count_transaction": {
		graphqlOperation: "UndoCountTransaction", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"finance_transaction_id"}, required: []string{"finance_transaction_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Let mirror detection decide again whether " + lookup.transaction(text(call, "finance_transaction_id")) + " is a mirrored copy"
		},
	},
	"annotate_transaction": {
		graphqlOperation: "AnnotateTransaction", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"finance_transaction_id", "annotation"}, required: []string{"finance_transaction_id"},
		preview: annotateTransactionPreview,
	},
	"receipts": {
		graphqlOperation: "FinanceReceipts", risk: tools.RiskRead, isUntrusted: true, isMonthShorthand: true,
		arguments: append([]string{"receipt_id", "finance_transaction_id", "is_unmatched", "is_undated", "text", "limit", "offset", "after"}, rangeArguments...),
	},
	"receipt": {graphqlOperation: "FinanceReceipt", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"receipt_id"}, required: []string{"receipt_id"}},
	"propose_receipt_matches": {
		graphqlOperation: "ProposeReceiptMatches", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"receipt_id"}, required: []string{"receipt_id"},
	},
	// RecordReceipt with what the agent read, checked here first
	// (receipt.go) so the card says what was checked, and previewed by
	// the server so it says which charge it would be matched to.
	"record_receipt": {
		graphqlOperation: "RecordReceipt", risk: tools.RiskWrite, isUntrusted: true, arguments: receiptArguments,
		required: []string{"merchant_name", "currency_code", "total_amount", "receipt_lines"}, preview: recordReceiptPreview,
	},
	"preview_record_receipt": {
		graphqlOperation: "PreviewRecordReceipt", risk: tools.RiskRead, isUntrusted: true, arguments: receiptArguments,
		required: []string{"merchant_name", "currency_code", "total_amount", "receipt_lines"},
	},
	// ReadReceipt for a message only: a file handed over in conversation
	// carries no id the model is shown, so the tool takes the message,
	// which mail_search and mail_read name, as import_statement does.
	"read_receipt": {
		risk: tools.RiskWrite, arguments: []string{"mailbox_item_id"}, required: []string{"mailbox_item_id"},
		preview: func(*previewLookup, map[string]any) string {
			return "Have the receipt job read the receipt in a message, record it and match it"
		},
	},
	"match_receipt": {
		graphqlOperation: "MatchReceipt", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"receipt_id", "finance_transaction_id", "matched_amount"}, required: []string{"receipt_id", "finance_transaction_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			line := "Match " + lookup.receiptName(text(call, "receipt_id")) + " to " + lookup.transaction(text(call, "finance_transaction_id"))
			if matchedAmount := amountText(call["matched_amount"]); matchedAmount != "" {
				line += ", explaining " + matchedAmount + " of it"
			}
			return line
		},
	},
	"unmatch_receipt": {
		graphqlOperation: "UnmatchReceipt", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"receipt_id", "finance_transaction_id"}, required: []string{"receipt_id", "finance_transaction_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Take " + lookup.receiptName(text(call, "receipt_id")) + " off " + lookup.transaction(text(call, "finance_transaction_id"))
		},
	},
	"delete_receipt": {
		graphqlOperation: "DeleteReceipt", risk: tools.RiskDestructive, arguments: []string{"receipt_id"}, required: []string{"receipt_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Delete " + lookup.receiptName(text(call, "receipt_id")) + ", its lines and its matches, and the photo or PDF it was read from"
		},
	},
	// Paystubs and W-2s (tax.go). read_tax_document takes a file handed
	// over in the conversation, by the id the conversation names it with,
	// or a message whose files are each read.
	"read_tax_document": {
		graphqlOperation: "ReadTaxDocument", risk: tools.RiskWrite, arguments: []string{"agent_attachment_id", "mailbox_item_id"},
		preview: func(_ *previewLookup, call map[string]any) string {
			if text(call, "mailbox_item_id") != "" {
				return "Have the reading job read the paystubs, W-2s, 1099s or 1098s a message carries and record them"
			}
			return "Have the reading job read the paystub, W-2, 1099s or 1098 in the file and record them"
		},
	},
	"paystubs": {
		graphqlOperation: "FinancePaystubs", risk: tools.RiskRead, isUntrusted: true,
		arguments: []string{"tax_year", "from", "to", "limit", "offset"},
	},
	"paystub": {graphqlOperation: "FinancePaystub", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"paystub_id"}, required: []string{"paystub_id"}},
	"record_paystub": {
		graphqlOperation: "RecordPaystub", risk: tools.RiskWrite, isUntrusted: true, arguments: paystubArguments,
		// Only the file is required: the reading job reads the rest out of it.
		required: []string{"agent_attachment_id"},
		preview:  recordPaystubPreview,
	},
	"delete_paystub": {
		graphqlOperation: "DeletePaystub", risk: tools.RiskDestructive, arguments: []string{"paystub_id"}, required: []string{"paystub_id"},
		preview: func(_ *previewLookup, call map[string]any) string {
			return "Delete the paystub " + text(call, "paystub_id") + ", its lines and the file it was read from"
		},
	},
	"tax_forms": {graphqlOperation: "FinanceTaxForms", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"tax_year", "limit", "offset"}},
	"tax_form":  {graphqlOperation: "FinanceTaxForm", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"tax_form_id"}, required: []string{"tax_form_id"}},
	"record_tax_form": {
		graphqlOperation: "RecordTaxForm", risk: tools.RiskWrite, isUntrusted: true, arguments: taxFormArguments,
		required: []string{"agent_attachment_id"},
		preview:  recordTaxFormPreview,
	},
	"delete_tax_form": {
		graphqlOperation: "DeleteTaxForm", risk: tools.RiskDestructive, arguments: []string{"tax_form_id"}, required: []string{"tax_form_id"},
		preview: func(_ *previewLookup, call map[string]any) string {
			return "Delete the W-2 " + text(call, "tax_form_id") + ", its boxes and the file it was read from"
		},
	},
	"tax_year": {graphqlOperation: "TaxYear", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"tax_year", "tax_filing_status"}, required: []string{"tax_year"}},
	"budgets":  {graphqlOperation: "Budgets", risk: tools.RiskRead},
	"set_budget": {
		graphqlOperation: "SetBudget", risk: tools.RiskWrite,
		arguments: []string{"spending_category_id", "monthly_amount", "currency_code", "effective_from"}, required: []string{"spending_category_id", "monthly_amount"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			name := lookup.spendingCategoryName(text(call, "spending_category_id"))
			from := ""
			if month := text(call, "effective_from"); month != "" {
				from = " from " + month
			}
			isIncome := lookup.isIncomeSpendingCategory(text(call, "spending_category_id"))
			if text(call, "monthly_amount") == "0" {
				if isIncome {
					return "Stop expecting income in " + name + from
				}
				return "End the budget for " + name + from
			}
			if isIncome {
				return strings.TrimSpace("Expect a monthly income of "+text(call, "monthly_amount")+" "+text(call, "currency_code")) + " in " + name + from
			}
			return strings.TrimSpace("Set a monthly budget of "+text(call, "monthly_amount")+" "+text(call, "currency_code")) + " for " + name + from
		},
	},
	"budget_status":   {graphqlOperation: "BudgetStatus", risk: tools.RiskRead, arguments: []string{"month", "year"}},
	"saving_summary":  {graphqlOperation: "SavingSummary", risk: tools.RiskRead, arguments: []string{"month", "year", "currency_code"}},
	"spending_by_day": {graphqlOperation: "SpendingByDay", risk: tools.RiskRead, arguments: []string{"month", "compare_month", "currency_code"}},
	"cash_flow":       {graphqlOperation: "CashFlow", risk: tools.RiskRead, isMonthShorthand: true, arguments: []string{"from_month", "to_month", "currency_code"}},
	"savings_targets": {graphqlOperation: "SavingsTargets", risk: tools.RiskRead},
	"create_savings_target": {
		graphqlOperation: "CreateSavingsTarget", risk: tools.RiskWrite, arguments: savingsTargetFields, required: []string{"savings_target_name", "target_amount", "target_on"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return fmt.Sprintf("Add the savings target %s: %s by %s", tools.Named(text(call, "savings_target_name"), "a savings target"), text(call, "target_amount"), text(call, "target_on")) +
				lookup.targetMeasureSuffix(call)
		},
	},
	"update_savings_target": {
		graphqlOperation: "UpdateSavingsTarget", risk: tools.RiskWrite, arguments: append([]string{"savings_target_id"}, savingsTargetFields...), required: []string{"savings_target_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Change the savings target " + lookup.savingsTargetName(text(call, "savings_target_id")) + renamedSuffix(call, "savings_target_name") +
				lookup.targetMeasureSuffix(call)
		},
	},
	"close_savings_target": {
		graphqlOperation: "CloseSavingsTarget", risk: tools.RiskWrite, arguments: []string{"savings_target_id", "closed_on", "should_reopen"}, required: []string{"savings_target_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			name := lookup.savingsTargetName(text(call, "savings_target_id"))
			if isTrue(call, "should_reopen") {
				return "Open the savings target " + name + " again"
			}
			return "Close the savings target " + name + onSuffix(call, "closed_on")
		},
	},

	// The ones that stand for more than one call, act on a source, or
	// answer with where to go.
	"link_plaid":        {risk: tools.RiskRead},
	"repair":            {risk: tools.RiskRead, arguments: []string{"source_id"}, required: []string{"source_id"}},
	"link_simplefin":    {risk: tools.RiskRead},
	"import_credential": {risk: tools.RiskRead},
	// ImportStatement with a file the person hands over in conversation, by
	// the agent_attachment_id the conversation names it with, or with a
	// message's OFX attachments, which mail_search and mail_read name.
	"import_statement": {
		risk: tools.RiskWrite, arguments: []string{"agent_attachment_id", "mailbox_item_id"},
		preview: func(_ *previewLookup, call map[string]any) string {
			if text(call, "agent_attachment_id") != "" {
				return "Import the OFX statement sent in the chat into its finance account"
			}
			return "Import the OFX statements attached to a message into their finance accounts"
		},
	},
	// ReadStatement with a picture or a PDF the person hands over in
	// conversation: the reading job reads it and imports it, as the share
	// sheet's Import transactions does.
	"read_statement": {
		graphqlOperation: "ReadStatement", risk: tools.RiskWrite, arguments: []string{"agent_attachment_id"}, required: []string{"agent_attachment_id"},
		preview: func(_ *previewLookup, _ map[string]any) string {
			return "Have the reading job read the transactions in the picture or PDF and import them"
		},
	},
	"imports": {graphqlOperation: "FinanceImports", risk: tools.RiskRead, isUntrusted: true, arguments: []string{"limit", "offset"}},
	// ImportTransactions with what the agent read off pictures, checked
	// here first (transaction_rows.go) so the card says what was checked,
	// and previewed by the server so it says which account and which rows
	// are new. The number is not required: an account named by
	// finance_account_id needs none.
	"import_transactions": {
		graphqlOperation: "ImportTransactions", risk: tools.RiskWrite, isUntrusted: true, arguments: transactionRowsArguments,
		required: []string{"institution_name", "statement_account_kind", "currency_code", "transaction_rows"},
		preview:  importTransactionsPreview,
	},
	"preview_import_transactions": {
		graphqlOperation: "PreviewImportTransactions", risk: tools.RiskRead, isUntrusted: true, arguments: transactionRowsArguments,
		required: []string{"institution_name", "statement_account_kind", "currency_code", "transaction_rows"},
	},
	"rename_statement_account": {
		graphqlOperation: "RenameStatementAccount", risk: tools.RiskWrite, isUntrusted: true,
		arguments: []string{"finance_account_id", "account_name", "account_mask"}, required: []string{"finance_account_id"},
		preview: renameStatementAccountPreview,
	},
	// DeleteStatementAccount is the person's alone: it removes an account's
	// transactions and its net worth history for good, and a model that
	// misread which account a screenshot was of would delete the right one.
	// The tool only says where the person does it.
	"delete_statement_account": {risk: tools.RiskRead, arguments: []string{"finance_account_id"}},
	"sync": {
		risk: tools.RiskWrite, arguments: []string{"source_id"}, required: []string{"source_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Sync the finance source " + lookup.sourceName(text(call, "source_id")) + " now"
		},
	},
	"disable_source": {
		risk: tools.RiskWrite, arguments: []string{"source_id"}, required: []string{"source_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Stop the finance source " + lookup.sourceName(text(call, "source_id")) + " syncing, keeping what it holds"
		},
	},
	"enable_source": {
		risk: tools.RiskWrite, arguments: []string{"source_id"}, required: []string{"source_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Let the finance source " + lookup.sourceName(text(call, "source_id")) + " sync again"
		},
	},
	"delete_source": {
		risk: tools.RiskDestructive, arguments: []string{"source_id"}, required: []string{"source_id"},
		preview: func(lookup *previewLookup, call map[string]any) string {
			return "Delete the finance source " + lookup.sourceName(text(call, "source_id")) + " and its transactions, ending it at its provider"
		},
	},
}

// argumentInsteadOf is the argument a model means by one the tool does not
// take, said in the refusal so the retry is right.
var argumentInsteadOf = map[string]string{
	"to_currency_code":   "currency_code",
	"reporting_currency": "currency_code",
	"from_date":          "from",
	"to_date":            "to",
	"start_date":         "from",
	"end_date":           "to",
	"account_id":         "finance_account_id",
	"account_number":     "account_mask",
	"transaction_id":     "finance_transaction_id",
	"category_id":        "spending_category_id",
	"spending_category":  "spending_category_id",
	"valuation_date":     "valued_on",
	"is_transfer":        "spending_category_id",
	"note":               "annotation",
	"amount_matched":     "matched_amount",
	"lines":              "receipt_lines",
}

// valueInsteadOf is the value the argument argumentInsteadOf names takes in
// place of one the tool does not take. A transfer was once a flag beside
// the spending category (is_transfer on a spending rule or a transaction),
// and dropping it as unread let a model say a rule now marked transfers
// when nothing had changed.
var valueInsteadOf = map[string]string{
	"is_transfer": "transfer",
}

// operationNames is every operation's name, in order, for the schema.
func operationNames() []string {
	names := make([]string, 0, len(operations))
	for name := range operations {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// acceptedArguments is every argument an operation reads, in order.
func acceptedArguments(operation *financeOperation) []string {
	seen := map[string]bool{}
	accepted := []string{}
	for _, list := range [][]string{operation.required, operation.arguments} {
		for _, key := range list {
			if !seen[key] {
				seen[key] = true
				accepted = append(accepted, key)
			}
		}
	}
	if operation.isMonthShorthand {
		accepted = append(accepted, "month")
	}
	sort.Strings(accepted)
	return accepted
}

// dropUnreadArguments takes out the arguments the operation does not read,
// as if they had not been sent, except the two kinds checkArguments exists
// to refuse. Some models fill in every argument of the tool on every call:
// the ones they have nothing for as "", [], null, false or 0, an argument
// with a fixed list of values as the list's first value, and sometimes a
// guess (asset_kind vehicle for assets); refusing those refused every call
// such a model made, and it retried until it gave up. What is still refused:
// an argument named the way people misname one the operation does read
// (to_currency_code for currency_code), which once turned a month's
// spending into all of time, and a setting only the person may change, each
// when sent with something in it. An argument the operation reads keeps
// what was sent, since empty may mean something there (an empty spending
// category takes one away), except null, which says nothing anywhere.
func dropUnreadArguments(operation *financeOperation, asked map[string]any) {
	isAccepted := map[string]bool{"operation": true}
	for _, key := range acceptedArguments(operation) {
		isAccepted[key] = true
	}
	isPersonOnly := map[string]bool{}
	for _, key := range PersonOnlyAssetArguments {
		isPersonOnly[key] = true
	}
	for key, value := range asked {
		if value == nil {
			delete(asked, key)
			continue
		}
		if isAccepted[key] {
			continue
		}
		if meant, isKnown := argumentInsteadOf[key]; (isKnown && isAccepted[meant]) || isPersonOnly[key] {
			if !isEmptyArgument(value) {
				continue
			}
		}
		delete(asked, key)
	}
}

// isEmptyArgument says an argument was sent with nothing in it.
func isEmptyArgument(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case []string:
		return len(typed) == 0
	case bool:
		return !typed
	case float64:
		return typed == 0
	case int:
		return typed == 0
	}
	return false
}

// checkArguments refuses a call with an argument its operation does not
// read, naming it and the ones the operation takes. An argument quietly
// ignored gives an answer to a question that was not asked: a month's
// spending came back as all of time.
func checkArguments(name string, operation *financeOperation, asked map[string]any) error {
	accepted := acceptedArguments(operation)
	isAccepted := map[string]bool{"operation": true}
	for _, key := range accepted {
		isAccepted[key] = true
	}
	var unknown, instead []string
	for key := range asked {
		if isAccepted[key] {
			continue
		}
		unknown = append(unknown, key)
		if meant, isKnown := argumentInsteadOf[key]; isKnown && isAccepted[meant] {
			if value, hasValue := valueInsteadOf[key]; hasValue {
				meant += " " + value
			}
			instead = append(instead, fmt.Sprintf("%s instead of %s", meant, key))
		}
		for _, personOnly := range PersonOnlyAssetArguments {
			if key == personOnly {
				instead = append(instead, key+" is the person's to set, on the dashboard's Finance page or with teanode finance update-asset")
			}
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	sort.Strings(instead)
	takes := "no other arguments"
	if len(accepted) > 0 {
		takes = strings.Join(accepted, ", ")
	}
	refusal := fmt.Sprintf("%s does not take %s; it takes %s", name, strings.Join(unknown, ", "), takes)
	if len(instead) > 0 {
		refusal += " (" + strings.Join(instead, "; ") + ")"
	}
	return errorprefix.Errorf("finance: %s", refusal)
}

// monthRange is the first and last day of a month written 2006-01.
func monthRange(month string) (string, string, error) {
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return "", "", errorprefix.Errorf("finance: month %q is not a month written 2026-09", month)
	}
	return first.Format(time.DateOnly), first.AddDate(0, 1, -1).Format(time.DateOnly), nil
}

// spreadMonth turns month into the range arguments the operation reads,
// refusing it beside the range it stands for.
func spreadMonth(name string, asked map[string]any) error {
	month := text(asked, "month")
	if month == "" {
		delete(asked, "month")
		return nil
	}
	fromKey, toKey := "from", "to"
	if name == "cash_flow" {
		fromKey, toKey = "from_month", "to_month"
	}
	if text(asked, fromKey) != "" || text(asked, toKey) != "" {
		return errorprefix.Errorf("finance: give month or %s and %s, not both", fromKey, toKey)
	}
	from, to, err := monthRange(month)
	if err != nil {
		return err
	}
	if name == "cash_flow" {
		from, to = month, month
	}
	delete(asked, "month")
	asked[fromKey], asked[toKey] = from, to
	return nil
}

const description = "The person's money: their finance sources (logins at banks, card issuers, brokerages and lenders, linked through a provider), " +
	"finance accounts and transactions, trades in investment accounts, exchange rates, net worth (assets and their valuations), spending categories and rules, budgets and savings targets. " +
	"Pick one `operation` and give only the arguments it takes: an argument the operation does not read is refused with the list it does. Ids come from the listing operations. " +
	"Dates are 2026-09-01, months 2026-09; amounts are decimals, money out negative. " +
	"A holding in an investment account is an asset with a financeSecurity, and its valuations carry heldQuantity, unitPrice and costBasis; the account's own asset holds its cash. " +
	"`trades` lists buys, sells and securities moved in or out, which are never spending or income; dividends, interest, fees, deposits and withdrawals are finance transactions. " +
	"`transactions`, `trades` and `receipts` answer 15 rows when limit is left out, with totalCount and the offset of the next page in hint, and each row leaves out the fields that are empty, false or zero, and a providerCategoryPrimary that its providerCategoryDetailed begins with. " +
	"`assets` leaves the holdings out unless is_holding is true or finance_account_id is given, since each position is an asset and there can be hundreds; narrow it with asset_kind or text (words in the name). " +
	"`transactions`, `trades`, `spending_summary`, `net_worth` and `cash_flow` take `month` as shorthand for that whole month; without a range they cover all of time (net_worth the last thirty days, cash_flow twelve months). " +
	"Totals come per currency and converted into the reporting currency (`reporting_currency` says which), or into `currency_code` where given, each amount at its own day's exchange rate, naming any currency left out for want of a rate; never add different currencies yourself.\n" +
	"Linking: `providers` says what the server offers. `link_plaid` gives an address for the person to open in their browser, signed in to the dashboard; `repair` gives the address that signs a finance source in again when `sources` says isSignInRequired. " +
	"A SimpleFIN setup token, or the credential of an existing provider connection (a Plaid access token, a SimpleFIN access URL), is never taken in conversation: `link_simplefin` and `import_credential` say where to give it.`sync`, `disable_source`, `enable_source` and `delete_source` act on a finance source by source_id; a switched-off source is switched on with enable_source before it syncs.\n" +
	"Statements: for an account no provider reaches (a card that only exports OFX, .ofx, .qfx or .qbo), `statement_import` gives the person's statement import address, where mailing the exported file imports it (from a phone's wallet: Export Transactions, then share to Mail), and what the last import did. `import_statement` imports an OFX file the person sends in the chat (agent_attachment_id, as the conversation names the file) or the OFX attachments of a message in their mailbox (mailbox_item_id), one of the two; a transaction already imported is updated, never added twice. `regenerate_statement_import_address` ends the old address and makes a new one, only when the person asks.\n" +
	"Pictures of transactions: when the person shares screenshots of a bank's or card issuer's app (or a photo of a statement), `import_transactions` imports what you read, one account per call. " +
	"`read_statement` has the reading job read one account's transactions out of a picture or a PDF the person sent (agent_attachment_id) and import them in the background, as the share sheet's Import transactions does, posting what came of it to their feed; it starts an account when the transactions are of one not imported before. Read and import them yourself instead when they need your judgement: one account's rows spread over several screenshots, or an account the person must choose. " +
	"`imports` lists what was read into finance in the background, newest first (tax documents, statements, receipts), each with where it came from, how far it is and what came of it: the place to look when the person asks what happened to a file. " +
	"You see pictures only in the turn they are sent, so read and import in that turn. " +
	"Read every row of every picture yourself and send each transaction once, even where two screenshots overlap. " +
	"Choose the account first, every time: call `accounts`, and when one of the person's imported accounts (providerKind statement) is the account the pictures show, pass its id as finance_account_id. " +
	"A card's export often knows the card by an identifier that is not the card number, so its mask need not match the digits a picture shows; same institution, kind and currency is the sign. " +
	"When you are unsure which account it is, or whether it is one, ask the person before importing. " +
	"An account a provider syncs is refused: its transactions come from its sync. " +
	"Without finance_account_id, use the account number shown, masked digits as they appear (****1234) with is_account_number_partial when only some show; never invent one or put a word in its place. " +
	"The server then uses the account that number or its last digits match; it refuses, naming them, when several could match, or when the institution (or an account whose institution is not known) has an account the digits do not match: ask the person, then pass the id, or is_new_account true when the person says it is an account not imported before. is_new_account never passes over an account whose last digits match: the server names it, and only its id imports into it. " +
	"`preview_import_transactions` takes the same arguments and says, writing nothing, which account the rows would go into and which of them the account holds already. " +
	"Give running_balance_amount on every row that shows one, and monthly_totals exactly as a card's list shows them: the server checks that the balances chain row by row and that each month's rows come to its total, and refuses naming the first row or month that does not add up; read that picture again or ask the person. " +
	"Never guess a row that is cut off: import the months that are complete, leave out a month cut off at the bottom of a picture, and ask for the rest. " +
	"The ledger balance is the newest picture's, with its day and time zone. Send descriptions exactly as shown (the server normalizes half-width katakana, do not), days as 2026-09-30 (26.09.30 is 2026-09-30), amounts signed and without separators. " +
	"Only the rows the account does not hold already are added: the server matches the rows against every stored transaction of the account (from an OFX file or earlier pictures) by day and exact amount, not by description, so overlapping screenshots, or pictures of what a file imported, add only what is new. " +
	"Give each row's posted day as the export would date it; where a list shows both the day of use and the day it posted, use the posted one, since a row dated a day off is not taken as the same transaction (the confirmation card points such rows out). " +
	"The cost of matching by day and amount: a genuine repeat charge of the same amount on the same day as one already stored, sent in a later import, is taken as the stored one. " +
	"`rename_statement_account` renames an imported account, or with account_mask gives it the last 4 to 8 digits of its number the person names, for a statement that shows a word or nothing in its place (account_mask none takes them back); deleting one is the person's to do (`delete_statement_account` says where).\n" +
	"Recipes, followed the same way every time:\n" +
	"- Proposing budgets: `spending_summary` grouped by spendingCategory for each of the last three full months (month 2026-06, then 2026-07, then 2026-08); propose the median of each, rounded, as a list; `set_budget` only what the person accepts. Once they set their first budget, offer a monthly review schedule on the first of the month.\n" +
	"- Expected income: `set_budget` on an income spending category (isIncome) is the income expected each month, not a limit; `budget_status` lists those apart as incomeCategories, with incomePace behind, on_track or ahead.\n" +
	"- Explaining where a month is heading: a spending budget's projectedAmount is spendingAmount, plus fixedChargesDueAmount (repeat charges: merchants that charged the spending category in each of the last three full months and not yet this month, at their median, listed in expectedRepeatCharges), plus the rest of the spending at the rate it has come this month for the days left; name those three amounts and the merchants. An income budget's projectedAmount is the income expected, or what came in when that is more already, since income is not projected on a straight line. The saving summary's projected saving is projected income less projected spending.\n" +
	"- How a month's saving is going: `saving_summary` gives the expected saving (income budgets less spending budgets), the actual saving so far, the projected month-end saving and the difference, with savingPace; quote those numbers rather than working them out. With no income budget, offer to set one from the last three months of `cash_flow` income. " +
	"For a year, it counts only the months with a budget in force (budgetedMonths, budgetedMonthCount, budgetedMonthsElapsedCount): expected, so far and projected are all over those months, so say which months, as in \"over the 4 months with budgets, September to December\". With budgetedMonthCount 0 there were no budgets that year: give the income, spending and what was left, and say nothing was budgeted rather than quoting an expected saving or a pace.\n" +
	"- Credit card usage: `credit_usage` gives what the cards owe against their credit limits, overall (usageShare, 0.25 is 25%) and per card, highest first; quote it rather than working it out from `accounts`. " +
	"Each card's creditLimitSource says whether the limit is the provider's or derived (owed plus available credit); a card with an unknown limit is listed with what it owes and counted in leftOutCardCount, not in the overall share. " +
	"Common guidance: under 30% of the limit is good, 30% to 50% is worth watching, above 50% weighs on a credit score; name the cards that push the total up.\n" +
	"- A savings plan: `cash_flow` for what they save a month now, `savings_targets` for what a target needs a month, `budget_status` and `spending_summary` for which spending categories could close the gap, with numbers.\n" +
	"- A savings target on what they own: target_measure net_worth for everything, or asset_value with finance_account_ids for whole accounts (an investment account counts with every holding, those bought later too) and asset_ids only for assets outside a finance account.\n" +
	"- After the person corrects a transaction's spending category with `categorize_transaction`, offer a spending rule for that merchant (`should_create_spending_rule`), which applies to past transactions too, never over their own choices.\n" +
	"- Categorizing several at once: `categorize_transaction` with finance_transaction_ids (up to 500) gives them all the spending category as the person's choice, all or none; finance_transaction_id still takes one. " +
	"`propose_spending_rules` with the same ids (up to 5000) and spending category lists the spending rules should_create_spending_rule would add, at most 50: one per merchant (or description) unless the rule that applies first already files it there, each with aheadOfSpendingRule (the existing rule it goes ahead of so it takes effect) and changedTransactionCount (other transactions it would recategorize); " +
	"tooGenericMatchTextCount, changingNumberMatchTextCount and overLimitMatchTextCount count what was left out (under four letters or mostly digits, a long number or a date that changes each time, past 50). Name them, with those numbers, when offering; categorize_transaction saves exactly that list.\n" +
	"- Transfers: money moved between the person's own accounts (a card payment, savings) is the built-in spending category transfer (isTransfer in `spending_categories`), neither spending nor income; there is no separate transfer mark. " +
	"Mark one with `categorize_transaction` and spending_category_id transfer; any other spending category takes the mark away. " +
	"A spending rule can assign transfer like any spending category (`create_spending_rule` with match_text ONLINE PAYMENT and spending_category_id transfer), for past and future transactions. " +
	"Pairing a card payment with its checking withdrawal and the provider's own transfer categories assign it too (categorizedBy transfer_detection or provider_category_mapping), and a spending rule does not take those over; the person's choice beats both. " +
	"The transfer category cannot be deleted, made income or budgeted.\n" +
	"- Fits nothing: the built-in spending category other (isOther in `spending_categories`) is for a transaction that fits none of the others, counted as no spending category was: money out in it is spending, money in it is income, not a refund; give it with `categorize_transaction` and spending_category_id other. " +
	"No spending category is not a choice: it means not decided yet (is_uncategorized lists those), and categorize_transaction refuses to take a spending category away. " +
	"The other category cannot be deleted, made income, put under a parent or given children; it can be renamed, hidden or budgeted.\n" +
	"- Mirrored copies: some institutions report one charge, such as an account-level fee, once on every account of a connection. " +
	"Only investment accounts within one Plaid connection are grouped: the same day, amount, currency and description on two or more of them, pending or posted, is one charge (a posted copy counts before a pending one): one copy counts, and each other has duplicateOfTransactionId (the counted copy) and is left out of every total, like a transfer. " +
	"A genuinely identical fee on two such accounts (two retirement accounts charged the same fee the same day, say) is marked too, and `count_transaction` is the recourse; copies posted on different days are not matched. " +
	"`transactions` leaves them out unless is_duplicate_included is true, and says how many it left out in leftOutDuplicateCount; say so when it is not zero. When listing them, say they are copies rather than adding them up. `transactions` with duplicate_of_transaction_id lists a counted copy's duplicates. " +
	"When the person says a duplicate is a real charge of its own, `count_transaction` counts it (duplicateDecidedBy person) and detection leaves it alone; `undo_count_transaction` takes that back.\n" +
	"- Tracking an account reachable only through a connected server: `create_asset` with valuation_source agent_reading if there is none (a value read now can go in the same call), then a daily schedule whose prompt calls that server's tool for the account's total and records it with `record_valuation` (valuation_source agent_reading). Never over an asset valued by finance_sync.\n" +
	"- Estimating a house or a car: only for an asset with isEstimateAllowed, which only the person sets (on the dashboard's Finance page or with teanode finance update-asset). Search the web for its estimateDescription, read two to four pages that give a value or comparable sales, and `record_valuation` with valuation_source agent_estimate, estimate_low, estimate_high, the middle as value, the pages as evidence_urls and a valuation_note saying what it rests on. Where estimates are not allowed, say so and say where the person can allow them.\n" +
	"- Converting currencies: `convert_currency` or `exchange_rate`, with from_currency_code, to_currency_code and rate_on for another day; the answer names the published day the rate is from.\n" +
	"- Annotations: `annotate_transaction` writes what a transaction was for (annotation; empty takes it away); what you write is annotatedBy agent. One the person wrote (annotatedBy person) is theirs: change or remove it only when they ask you to in this conversation, and with nobody present (a schedule, a goal, mail) it is refused. A call from an MCP client counts as the person asking.\n" +
	"- Receipts: a receipt is one merchant's record of one purchase, kept line by line and matched to the charges it explains; for what somebody bought, read the receipts of the transactions (`receipts` with finance_transaction_id, a range or month). " +
	"`record_receipt` records one you read: from a message in their mailbox (mailbox_item_id, as mail_search gives it), a Gmail message read through the Gmail skill (gmail_message_id), or a photo or PDF the person uploaded (agent_attachment_id, as the conversation names the file: a receipt they send in the chat is recorded from that upload, never asked for again). " +
	"Send receipt_lines one per printed line, in order and exactly as printed: each item with its amount (and quantity, quantity_unit and unit_price_amount for a weighed or counted one); each discount as a line of its own, negative, with discounted_line_number the item it is printed under; each tax as a line of its own with the receipt's mark as tax_class_code (and the same mark on the items it covers); fees (shipping, delivery, bags), wherever printed, and tips as lines of their own. " +
	"Leave out what is not money paid: \"You Saved\" and savings totals, the subtotal and total lines (give them as subtotal_amount and total_amount), the payment line and change. payment_account_mask is the card's last digits. " +
	"The server checks every line comes to the total and the items and discounts to the subtotal, the fees counted in it or after it as the receipt prints them, to the cent; a receipt that does not add up is refused, naming the difference: read it again, and give is_unbalanced_accepted true only when the person says to record it as it is. " +
	"Recording the same message again replaces its receipt. It is matched to the one charge of its exact amount posted from three days before to seven after the purchase, when that charge shares a word of the merchant and no other receipt explains it; the card digits it prints only sort the candidates, and keep it off a charge only when they are the digits of another of the person's accounts; a charge other receipts explain in full is no candidate. Anything less sure is left unmatched with candidates, never guessed: ask, then `match_receipt` (matched_amount for an order charged in parts, one call per charge; a match beyond what the charge took, in another currency, or to money in is refused). " +
	"`read_receipt` has the receipt job read the receipt in a message (mailbox_item_id) in the background, record it and match it, as when sorting files a message as a receipt. " +
	"A receipt recorded before its charge arrives waits, and the sync that brings the charge matches it by the same rule, so say so rather than ask when there is no candidate yet. " +
	"`receipts` pages like `transactions` (limit, offset or after, and totalCount); with no range it lists every receipt, those that print no day last, and is_undated lists only those; text finds receipts by merchant, receipt number or a word of what was bought on any line. " +
	"`preview_record_receipt` says what recording would do, writing nothing; `receipt` reads one line by line; `propose_receipt_matches` lists the charges a stored one could explain; `unmatch_receipt` takes one off a charge, and nothing matches that receipt on its own again, neither a sync nor reading it again; `delete_receipt` deletes it.\n" +
	"- Paystubs, W-2s, 1099s (1099-INT, 1099-DIV and 1099-B, often one brokerage statement holding all three) and 1098s (mortgage interest), to get ready for a tax return: read_tax_document reads 1099s and 1098s too, recording each form a statement holds. When the person hands over a paystub or a W-2 (a PDF or a photo in the chat, by the agent_attachment_id the conversation names the file with, or a message by mailbox_item_id), `read_tax_document` has the reading job read it in the background and record it, as a paystub or a W-2, whichever it is; that is the way to record one, rather than reading it yourself: a file sent to `record_paystub` or `record_tax_form` is handed to that reading job as well, and the fields you read are dropped. " +
	"Only the last four digits of a taxpayer number (a Social Security number) are ever kept: never write more of one anywhere, in a call or an answer. " +
	"`paystubs` (tax_year, or from and to) lists them with their check (paystubCheckState: gross less taxes and deductions is take-home pay); `paystub` reads one line by line; `tax_forms` and `tax_form` list and read W-2s, 1099s and 1098s with taxFormFindings (a 1099-DIV's qualified dividends within its ordinary, a 1099-B's cost basis beside its proceeds) (Social Security tax 6.2% of its wages, Medicare 1.45% plus 0.9% above 200,000, wages within the year's wage base). " +
	"`tax_year` puts a year together per person and employer: figures from the W-2 when there is one (taxYearFigureSource w2), else the latest paystub's year to date, projectedFigures to December 31 at the latest paystub's amounts, taxYearComparisons setting each W-2 box beside the paystubs, and taxYearFindings (a paystub missing between two others, a W-2 not yet in, Social Security withheld beyond the year's maximum across employers, which comes back as a credit). `tax_document_address` gives the person's tax document address, where each PDF or picture mailed (or forwarded from a payroll email) is read as a paystub, a W-2, a 1099 or a 1098 on its own; `regenerate_tax_document_address` ends the old address and makes a new one, only when the person asks. `tax_year_setting` and `set_tax_year_setting` hold what a year's estimate needs that no document says: child_count (under 17), other_dependent_count, dependent_care_expense_amount (care for children under 13 paid so the parents could work), other_income_amount (household income no paystub or form shows, such as a spouse's pay), charitable_contribution_amount, property_tax_amount and state_income_tax_paid_amount (for itemizing, beside 1098s' mortgage interest and the state tax withheld), and for a year whose 1099-Bs have not come estimated_short_term_gain_amount and estimated_long_term_gain_amount (the gains realized so far, negative for a loss) with estimated_gain_note: when the person asks to count gains so far, read them from their brokerage (such as a Robinhood connection's realized profit and loss, split short and long term) and set them, saying where they came from; set only what the person said or a source gave, never a guess. The estimate also previews interest and dividends from the linked accounts (taxYearInvestmentPreview), leaving out IRAs, HSAs and other accounts whose income is not taxed, until 1099s come; it itemizes when itemizing beats the standard deduction (mortgage interest on debt up to the limit, 750,000 or 1,000,000 taken out before December 16, 2017; state and local taxes up to the year's cap; gifts, from 2026 those above 0.5% of income, or up to 1,000 or 2,000 beside the standard deduction), and takes the child tax credit and the dependent care credit, both only against the tax (the refundable part of the child tax credit is not counted). Projected retirement contributions stop at the year's limit (retirementDeferralLimitAmount; isRetirementDeferralCapped), the rest counted as wages. taxYearEstimate sets the tax owed beside what was withheld: federal income tax on wages and the 1099s' investment income less the standard deduction by the filing status the person keeps (set_tax_filing_status when they say how they file; isTaxFilingStatusAssumed when they have not, married filing jointly for two people and single otherwise), or tax_filing_status to try another, Social Security and Medicare as owed, state and local as withheld, then paidTaxAmount, upcomingWithheldTaxAmount, owingTaxAmount or refundAmount, and remainingIncomeAmount; it counts the documents read and the year's settings, so say so and ask about other income, itemized deductions and credits before calling it what the return will say. " +
	"taxYearInvestment adds the year's 1099s up (interest, dividends, qualified dividends, capital gain distributions, short- and long-term gain or loss), and the estimate taxes them: qualified dividends and net long-term gain at 0%, 15% or 20% (preferentialIncomeTaxAmount), a net loss against at most 3,000 of other income, the 3.8% net investment income tax above the threshold. Quote those figures rather than adding paystubs up yourself; the estimate leaves out a state's tax on investment income, credits other than those above and taxes the documents do not show, so say so when asked what will be owed. " +
	"`record_paystub` and `record_tax_form` record one you read yourself, from the file it was read out of (agent_attachment_id, which has the reading job read that file instead and records nothing from your fields, so for an uploaded file call `read_tax_document` and do not read it yourself), one line per printed line with an amount or one entry per box that prints something; `delete_paystub` and `delete_tax_form` delete one with its file."

func init() {
	tools.Register(func() []*tools.Tool {
		return []*tools.Tool{
			{
				Name: "finance", Family: tools.FamilyFinance, Risk: tools.RiskWrite,
				Description: description,
				Parameters: tools.Object(map[string]any{
					"operation":               tools.EnumProperty("what to do", operationNames()...),
					"source_id":               tools.StringProperty("a finance source, by the id sources gives"),
					"mailbox_item_id":         tools.StringProperty("for import_statement: the message whose OFX attachments (.ofx, .qfx, .qbo) to import; for record_receipt and preview_record_receipt: the message the receipt was read from; for read_receipt: the message to read it from; for read_tax_document: the message whose PDFs and pictures to read as paystubs, W-2s, 1099s or 1098s; by the item_id mail_search or mail_read gives"),
					"gmail_message_id":        tools.StringProperty("for record_receipt and preview_record_receipt: the Gmail message the receipt was read from, by the id the Gmail skill gives"),
					"agent_attachment_id":     tools.StringProperty("for import_statement: the OFX file (.ofx, .qfx, .qbo) the person sent in the chat; for record_receipt and preview_record_receipt: the uploaded photo or PDF the receipt was read from; for read_tax_document: the paystub, W-2, 1099 or 1098 to read; for read_statement: the picture or PDF of one account's transactions to read and import; for record_paystub and record_tax_form: the uploaded file, which the reading job reads instead of the fields; by the agent_attachment_id the conversation names the file with, never invented"),
					"annotation":              tools.StringProperty("for annotate_transaction: what the transaction was for, in the person's words; empty takes it away"),
					"receipt_id":              tools.StringProperty("a receipt, by the id receipts gives"),
					"is_unmatched":            tools.BooleanProperty("for receipts: only those matched to no transaction"),
					"is_undated":              tools.BooleanProperty("for receipts: only those that print no day of purchase; not with from, to or month"),
					"merchant_name":           tools.StringProperty("for record_receipt: the merchant as the receipt names it"),
					"merchant_receipt_number": tools.StringProperty("for record_receipt: the order or receipt number printed, when there is one"),
					"purchased_on":            tools.StringProperty("for record_receipt: the day of purchase, 2026-09-30"),
					"purchased_at":            tools.StringProperty("for record_receipt: the time printed, 2026-09-30T14:05:00-04:00, when there is one"),
					"subtotal_amount":         tools.StringProperty("for record_receipt: the subtotal as printed, left out when none is printed"),
					"total_amount":            tools.StringProperty("for record_receipt: the total as printed, what was paid"),
					"payment_account_mask":    tools.StringProperty("for record_receipt: the last digits of the card or account the receipt says paid, digits only"),
					"receipt_lines": tools.ArrayProperty("for record_receipt: every printed line that is money, one each, in order, exactly as printed", tools.Object(map[string]any{
						"line_number":            tools.IntegerProperty("its place on the receipt, from 1; the order given when left out"),
						"receipt_line_kind":      tools.EnumProperty("what the line is", "item", "discount", "tax", "fee", "tip"),
						"description":            tools.StringProperty("what the line says, as printed"),
						"quantity":               tools.StringProperty("the quantity printed (2.53 for a weighed item), when there is one"),
						"quantity_unit":          tools.StringProperty("the unit printed with the quantity (lb, kg), when there is one"),
						"unit_price_amount":      tools.StringProperty("the price of one unit printed (1.59 for 1.59/lb), when there is one"),
						"line_amount":            tools.StringProperty("the line's amount as printed, a decimal without separators; a discount negative"),
						"tax_class_code":         tools.StringProperty("the receipt's tax mark: on an item or discount the tax it falls under, on a tax line the mark it covers"),
						"discounted_line_number": tools.IntegerProperty("for a discount: the line_number of the item it is printed under"),
					}, "receipt_line_kind", "line_amount")),
					"is_unbalanced_accepted":           tools.BooleanProperty("for record_receipt and record_paystub: true only when the person said to record one whose lines do not add up, as it is"),
					"paystub_id":                       tools.StringProperty("a paystub, by the id paystubs gives"),
					"tax_form_id":                      tools.StringProperty("a W-2, by the id tax_forms gives"),
					"tax_year":                         tools.IntegerProperty("for tax_year, paystubs and tax_forms: the tax year, 2026; for record_tax_form: the year the W-2 is for"),
					"child_count":                      tools.IntegerProperty("for set_tax_year_setting: children under 17 at the year's end"),
					"other_dependent_count":            tools.IntegerProperty("for set_tax_year_setting: other dependents"),
					"dependent_care_expense_amount":    tools.StringProperty("for set_tax_year_setting: what was paid for the care of children under 13 so the parents could work"),
					"other_income_amount":              tools.StringProperty("for set_tax_year_setting: household income no paystub or form shows, such as a spouse's pay"),
					"charitable_contribution_amount":   tools.StringProperty("for set_tax_year_setting: charitable gifts, for itemizing"),
					"property_tax_amount":              tools.StringProperty("for set_tax_year_setting: property tax paid that no 1098 shows, for itemizing"),
					"state_income_tax_paid_amount":     tools.StringProperty("for set_tax_year_setting: state and local income tax paid besides withholding (an estimated payment, last year's balance due), for itemizing"),
					"estimated_short_term_gain_amount": tools.StringProperty("for set_tax_year_setting: short-term gain realized so far (negative for a loss), from a brokerage, for a year whose 1099-Bs have not come"),
					"estimated_long_term_gain_amount":  tools.StringProperty("for set_tax_year_setting: long-term gain realized so far, likewise"),
					"estimated_gain_note":              tools.StringProperty("for set_tax_year_setting: where the gains came from and as of when"),
					"is_estimated_gain_cleared":        tools.BooleanProperty("for set_tax_year_setting: true forgets the gains given"),
					"tax_filing_status":                tools.EnumProperty("for set_tax_filing_status: how the person files, to keep (empty clears it); for tax_year: another filing status to estimate for instead of the one kept", "", "single", "married_filing_jointly", "married_filing_separately", "head_of_household"),
					"employer_name":                    tools.StringProperty("for record_paystub: the employer as the paystub names it"),
					"employer_tax_id":                  tools.StringProperty("for record_paystub: the employer's identification number as printed, 12-3456789"),
					"employee_name":                    tools.StringProperty("for record_paystub: the employee as the paystub names them"),
					"employee_tax_id_mask":             tools.StringProperty("for record_paystub: the last four digits of the employee's taxpayer number, never more"),
					"pay_date":                         tools.StringProperty("for record_paystub: the day paid, 2026-09-30, not the end of the period"),
					"period_start_on":                  tools.StringProperty("for record_paystub: the first day of the pay period"),
					"period_end_on":                    tools.StringProperty("for record_paystub: the last day of the pay period"),
					"gross_amount":                     tools.StringProperty("for record_paystub: gross pay this period, as printed"),
					"year_to_date_gross_amount":        tools.StringProperty("for record_paystub: gross pay for the year to date, as printed"),
					"total_tax_amount":                 tools.StringProperty("for record_paystub: the taxes' total this period, as printed"),
					"total_deduction_amount":           tools.StringProperty("for record_paystub: the deductions' total this period (the employee's), as printed"),
					"net_amount":                       tools.StringProperty("for record_paystub: take-home pay this period, as printed"),
					"paystub_lines": tools.ArrayProperty("for record_paystub: every printed line with an amount, one each, in order: earnings, taxes, deductions; not totals, not hours alone", tools.Object(map[string]any{
						"paystub_line_kind":            tools.EnumProperty("what the line is: a reimbursement is money paid back outside gross pay, printed as a non-taxable earning", "earning", "tax", "deduction", "reimbursement"),
						"description":                  tools.StringProperty("what the line says, as printed"),
						"hours":                        tools.StringProperty("an earning's hours, when printed"),
						"rate_amount":                  tools.StringProperty("an earning's rate, when printed"),
						"current_amount":               tools.StringProperty("this period: the earning, the tax, or the employee's part of a deduction"),
						"year_to_date_amount":          tools.StringProperty("the same for the year to date"),
						"paystub_tax_kind":             tools.EnumProperty("for a tax: which", "federal_income", "social_security", "medicare", "medicare_additional", "state_income", "local_income", "state_disability", "other"),
						"tax_jurisdiction_code":        tools.StringProperty("for a state tax the state's two-letter code; for a local tax the locality"),
						"current_wages_amount":         tools.StringProperty("for a tax: the wages it was figured on this period, when printed"),
						"year_to_date_wages_amount":    tools.StringProperty("for a tax: the wages it was figured on for the year to date, when printed"),
						"paystub_deduction_kind":       tools.EnumProperty("for a deduction: what it pays for", "retirement_traditional", "retirement_roth", "hsa", "health_premium", "fsa_health", "fsa_dependent_care", "commuter", "insurance", "other"),
						"employer_current_amount":      tools.StringProperty("for a deduction: the employer's part this period, when printed"),
						"employer_year_to_date_amount": tools.StringProperty("for a deduction: the employer's part for the year to date, when printed"),
					}, "paystub_line_kind")),
					"tax_form_kind":         tools.EnumProperty("for record_tax_form: the form; a statement holding several is one call per form", "w2", "1099_int", "1099_div", "1099_b", "1098"),
					"is_corrected":          tools.BooleanProperty("for record_tax_form: true for a corrected form (a W-2c, a 1099 marked CORRECTED)"),
					"payer_name":            tools.StringProperty("for record_tax_form: the employer (box c), the bank or broker that sent the 1099, or the lender that sent the 1098"),
					"payer_tax_id":          tools.StringProperty("for record_tax_form: the employer's identification number (box b)"),
					"recipient_name":        tools.StringProperty("for record_tax_form: the employee (box e)"),
					"recipient_tax_id_mask": tools.StringProperty("for record_tax_form: the last four digits of the employee's taxpayer number (box a), never more"),
					"tax_form_entries": tools.ArrayProperty("for record_tax_form: every box that prints something, once, though the file repeats the form", tools.Object(map[string]any{
						"box_code":      tools.StringProperty("the box as printed: 1 to 20 on a W-2; 1a, 1b, 2a on a 1099-DIV; 1d proceeds, 1e cost basis, 1f, 1g wash sale on a 1099-B; 1 interest, 2 principal, 3 origination date (text), 4 refunded interest, 6 points, 10 other on a 1098; account for the account or loan number's last four (text)"),
						"box_qualifier": tools.StringProperty("box 12's code letter, box 13's checkbox (statutory_employee, retirement_plan, third_party_sick_pay), box 14's label or a 1098's box 10 label (such as Real estate taxes), the state's two-letter code in a state box, the locality in 18 to 20; on a 1099-B the total a box belongs to: short_covered, short_noncovered, long_covered, long_noncovered or unknown_term"),
						"amount":        tools.StringProperty("the box's amount, a decimal without separators"),
						"text_value":    tools.StringProperty("the box's text, as box 15's employer state id or a 1098's origination date (YYYY-MM-DD)"),
						"is_checked":    tools.BooleanProperty("for box 13: true for a checked box"),
					}, "box_code")),
					"matched_amount":              tools.StringProperty("for match_receipt: how much of the charge the receipt explains, for an order charged in parts; the charge or the receipt's total, whichever is less, when left out"),
					"finance_account_id":          tools.StringProperty("a finance account, by the id accounts gives; for assets, what it values: its own asset and its holdings; for import_transactions and preview_import_transactions: the imported account the rows are of"),
					"is_new_account":              tools.BooleanProperty("for import_transactions and preview_import_transactions: true only when the person said the rows are of an account not imported before, after the server named accounts at the same institution"),
					"is_holding":                  tools.BooleanProperty("for assets: true lists only the holdings of investment accounts (one asset per position); left out, assets leaves the holdings out unless finance_account_id is given"),
					"finance_transaction_id":      tools.StringProperty("a finance transaction, by the id transactions gives; for receipts, only its receipts; for record_receipt, the charge the person said the receipt is for, matched by hand"),
					"finance_transaction_ids":     tools.ArrayProperty("several finance transactions, by the ids transactions gives. For transactions: only these, to read one by its id (a duplicate's counted copy, say). For categorize_transaction: at most 500 categorized together. For propose_spending_rules: at most 5000", tools.StringProperty("a finance transaction id")),
					"finance_security_id":         tools.StringProperty("for trades: a security, by the financeSecurityId an asset or a trade gives"),
					"from":                        tools.StringProperty("for transactions, trades, spending_summary and net_worth: the first day, 2026-09-01; for receipts, the first day of purchase; for paystubs, the first pay date"),
					"to":                          tools.StringProperty("for transactions, trades, spending_summary and net_worth: the last day, 2026-09-30; for receipts, the last day of purchase; for paystubs, the last pay date"),
					"text":                        tools.StringProperty("for transactions: words within the description or merchant; for assets: words within the asset's name; for receipts: words within the merchant, the receipt number or a line's description, as what was bought"),
					"minimum_amount":              tools.StringProperty("the least signed amount; money out is negative"),
					"maximum_amount":              tools.StringProperty("the greatest signed amount"),
					"provider_category":           tools.StringProperty("for transactions: the provider's category"),
					"spending_category_id":        tools.StringProperty("a spending category, by its name or by the id spending_categories gives; transfer marks a transfer between the person's own accounts; other is the one for what fits none of the others; categorize_transaction never takes it away"),
					"is_uncategorized":            tools.BooleanProperty("for transactions: only the ones that need a spending category, not decided yet (a transfer has the transfer category, one that fits nothing the other category)"),
					"duplicate_of_transaction_id": tools.StringProperty("for transactions: only the mirrored copies of this finance transaction, its duplicates"),
					"is_duplicate_included":       tools.BooleanProperty("for transactions: list the mirrored copies too; left out, they are left out (and counted in leftOutDuplicateCount), as every total leaves them out"),
					"limit":                       tools.IntegerProperty("for transactions, trades and receipts: how many, 15 when left out and at most 200; for paystubs and tax_forms, 60 when left out; for imports, 50 when left out"),
					"offset":                      tools.IntegerProperty("for transactions, trades, receipts, paystubs, tax_forms and imports: how many to skip, for the next page (the offset of the page before plus the rows it gave)"),
					"after":                       tools.StringProperty("for transactions, trades and receipts: the nextCursor of the page before"),
					"group_by":                    tools.EnumProperty("for spending_summary", "spendingCategory", "providerCategory", "merchant", "month", "financeAccount"),
					"currency_code":               tools.StringProperty("a currency code like EUR. For accounts, credit_usage, spending_summary, net_worth, spending_by_day, cash_flow and saving_summary: convert totals into it instead of the reporting currency. For create_asset, update_asset, set_budget and savings targets: its currency. For set_reporting_currency: the currency to show totals in. For import_transactions: the account's currency. For record_receipt: the receipt's currency. For record_paystub: the paystub's currency, USD when left out"),
					"institution_name":            tools.StringProperty("for import_transactions: the bank or card issuer, as its app or list shows it"),
					"account_name":                tools.StringProperty("for import_transactions: the account's own name or label as shown (Savings, the card's product name), left out when none; for rename_statement_account: the new name, left out to keep the name"),
					"account_mask":                tools.StringProperty("for rename_statement_account: the last 4 to 8 digits of the account's number as the person gives them, shown and matched in place of the statement's; none takes the person's back so the statement's shows again; left out or empty leaves the number"),
					"account_number":              tools.StringProperty("for import_transactions: the account number as shown, digits only with masked ones as they appear (****1234); never invent one, and never put a word such as the card's brand in its place"),
					"is_account_number_partial":   tools.BooleanProperty("for import_transactions: true when only some digits of the account number are shown"),
					"statement_account_kind":      tools.EnumProperty("for import_transactions: bank (checking, savings), card (a credit card) or other (prepaid, electronic money)", "bank", "card", "other"),
					"bank_code":                   tools.StringProperty("for import_transactions: the bank's code or routing number where the list shows one; left out otherwise"),
					"transaction_rows": tools.ArrayProperty("for import_transactions: every row the pictures show, each once, as the list shows it, oldest first or newest first", tools.Object(map[string]any{
						"posted_on":              tools.StringProperty("the day, 2026-09-30 (a list's 26.09.30 is 2026-09-30)"),
						"description":            tools.StringProperty("the description exactly as shown, half-width katakana and all; the server normalizes it"),
						"amount":                 tools.StringProperty("the signed amount as a decimal string without separators: money out negative, money in positive; -4500, 12.34"),
						"transaction_kind":       tools.EnumProperty("what the row is, when the list says", financecore.TransactionKinds()...),
						"running_balance_amount": tools.StringProperty("the balance the list shows after this row, exactly as shown, when it shows one"),
						"total_month":            tools.StringProperty("the month heading the row is listed under, 2026-09, only when the list groups rows by a statement month rather than the day they posted"),
					}, "posted_on", "description", "amount")),
					"ledger_balance_amount":    tools.StringProperty("for import_transactions: the account's balance shown in the newest picture, signed (what a card owes is negative)"),
					"ledger_balance_on":        tools.StringProperty("for import_transactions: the day that balance is as of, 2026-09-30"),
					"ledger_balance_time_zone": tools.StringProperty("for import_transactions: the time zone of that day, Asia/Tokyo; the person's when left out"),
					"monthly_totals": tools.ArrayProperty("for import_transactions: the total a card's list shows for each month, exactly as shown; each month's rows are checked against it", tools.Object(map[string]any{
						"total_month":  tools.StringProperty("the month, 2026-09"),
						"total_amount": tools.StringProperty("the total as shown, a decimal string without separators"),
					}, "total_month", "total_amount")),
					"from_currency_code":          tools.StringProperty("for exchange_rate and convert_currency: the currency converted from"),
					"to_currency_code":            tools.StringProperty("for exchange_rate and convert_currency: the currency converted into"),
					"amount":                      tools.StringProperty("for convert_currency: the amount"),
					"rate_on":                     tools.StringProperty("for exchange_rate and convert_currency: the day of the exchange rate; today when left out"),
					"asset_id":                    tools.StringProperty("an asset, by the id assets gives"),
					"asset_name":                  tools.StringProperty("what the person calls the asset"),
					"asset_kind":                  tools.EnumProperty("what the asset is; the last four are owed. For assets, only this kind; empty is every kind", "", "cash", "investment", "retirement", "property", "vehicle", "other_asset", "credit_card", "loan", "mortgage", "other_liability"),
					"valuation_source":            tools.EnumProperty("for create_asset and update_asset, where its values come from (agent_reading when create_asset is given a value); for record_valuation, agent_reading (read from a connected server, the default) or agent_estimate", "manual", "agent_reading", "agent_estimate"),
					"closed_on":                   tools.StringProperty("the day an asset was sold or paid off, or a savings target closed"),
					"should_reopen":               tools.BooleanProperty("open the asset or savings target again instead of closing it"),
					"value":                       tools.StringProperty("for record_valuation, or create_asset's first value: what the asset is worth, positive for what is owed too"),
					"valued_on":                   tools.StringProperty("for record_valuation and create_asset: the day of the value; today when left out"),
					"estimate_low":                tools.StringProperty("for an estimate: the low end"),
					"estimate_high":               tools.StringProperty("for an estimate: the high end"),
					"valuation_note":              tools.StringProperty("for record_valuation: what the value rests on"),
					"evidence_urls":               tools.ArrayProperty("for an estimate: the pages it rests on", tools.StringProperty("a web address")),
					"valuation_id":                tools.StringProperty("a valuation, by the id asset_history gives"),
					"spending_category_name":      tools.StringProperty("a spending category's name"),
					"parent_spending_category_id": tools.StringProperty("the parent spending category, by its name or id; empty makes it top-level"),
					"is_income":                   tools.BooleanProperty("money in the spending category is income"),
					"is_hidden":                   tools.BooleanProperty("leave the spending category out of lists and charts"),
					"spending_rule_id":            tools.StringProperty("a spending rule, by the id spending_rules gives"),
					"match_text":                  tools.StringProperty("what a spending rule matches within the merchant, or the description when there is none"),
					"rule_priority":               tools.IntegerProperty("the order a spending rule is tried in, lowest first"),
					"should_create_spending_rule": tools.BooleanProperty("for categorize_transaction: also add a spending rule for its merchant, or for several, exactly the rules propose_spending_rules lists for the same ids and spending category; only when the person said yes"),
					"monthly_amount":              tools.StringProperty("for set_budget: the amount a month, or on an income spending category the income expected a month; 0 ends the budget"),
					"effective_from":              tools.StringProperty("for set_budget: the month it starts, 2026-10; this month when left out"),
					"month":                       tools.StringProperty("a month, 2026-09. For budget_status, saving_summary and spending_by_day: the month, this one when left out. For transactions, trades, receipts, spending_summary, net_worth and cash_flow: shorthand for that whole month, instead of from and to"),
					"year":                        tools.StringProperty("for budget_status and saving_summary: a calendar year, 2026, instead of month: each month's budgets as they were in force that month, added up, against the year's spending and income (the year to date for this one, with a projection to its end). saving_summary counts only the months with a budget, and says which; each budget_status row says its own months (budgetedMonthCount, firstBudgetedMonth, lastBudgetedMonth)"),
					"compare_month":               tools.StringProperty("for spending_by_day: the month to compare with; the one before when left out"),
					"from_month":                  tools.StringProperty("for cash_flow: the first month"),
					"to_month":                    tools.StringProperty("for cash_flow: the last month"),
					"savings_target_id":           tools.StringProperty("a savings target, by the id savings_targets gives"),
					"savings_target_name":         tools.StringProperty("what the person calls the savings target"),
					"target_amount":               tools.StringProperty("the amount to save"),
					"target_on":                   tools.StringProperty("the day to reach it by"),
					"target_measure":              tools.EnumProperty("how progress is measured: cash_flow (income less spending), asset_value (what asset_ids and finance_account_ids are worth) or net_worth", "cash_flow", "asset_value", "net_worth"),
					"starting_amount":             tools.StringProperty("for asset_value: what the assets were worth at the start; for net_worth: net worth at the start, recorded on started_on when left out"),
					"started_on":                  tools.StringProperty("the day the savings target starts; today when left out"),
					"asset_ids":                   tools.ArrayProperty("for asset_value: single assets it measures", tools.StringProperty("an asset id")),
					"finance_account_ids":         tools.ArrayProperty("for asset_value: finance accounts it measures whole, every asset each values (its cash and its holdings, those bought later too); prefer this to listing an investment account's holdings", tools.StringProperty("a finance account id")),
				}, "operation"),
				Guidance: "finance: for anything about the person's accounts, spending, budgets, savings, net worth or exchange rates, use this and quote its numbers; never add amounts in different currencies yourself. A SimpleFIN setup token or a provider credential pasted in conversation is not used: point to the Finance tab of their agent page in the dashboard, teanode finance link-simplefin or teanode finance import-credential.",
				RiskOf: func(arguments json.RawMessage) tools.Risk {
					var call struct {
						Operation string `json:"operation"`
					}
					if json.Unmarshal(arguments, &call) != nil {
						return ""
					}
					name := strings.ToLower(strings.TrimSpace(call.Operation))
					if name == "import_transactions" && isRefusedTransactionRows(arguments) {
						return tools.RiskRead
					}
					if name == "record_receipt" && isRefusedReceipt(arguments) {
						return tools.RiskRead
					}
					if name == "categorize_transaction" {
						categorizeCall := map[string]any{}
						if json.Unmarshal(arguments, &categorizeCall) == nil && isNoSpendingCategory(categorizeCall) {
							return tools.RiskRead
						}
					}
					if operation, isKnown := operations[name]; isKnown {
						return operation.risk
					}
					if name == "mark_transfer" {
						// Answered with how a transfer is marked now,
						// acting on nothing, so it is not put to the person.
						return tools.RiskRead
					}
					return ""
				},
				PreviewIn: func(ctx context.Context, arguments json.RawMessage) string {
					call := map[string]any{}
					_ = json.Unmarshal(arguments, &call)
					name := strings.ToLower(text(call, "operation"))
					if operation, isKnown := operations[name]; isKnown && operation.preview != nil {
						return operation.preview(newPreviewLookup(ctx), call)
					}
					return "Read their finances: " + strings.ReplaceAll(name, "_", " ")
				},
				Run: run,
			},
		}
	})
}

// text is a string argument, trimmed; empty when absent or not a string.
func text(call map[string]any, key string) string {
	value, _ := call[key].(string)
	return strings.TrimSpace(value)
}

// texts is a list argument's strings, trimmed, blanks left out; nil when
// absent or not a list.
func texts(call map[string]any, key string) []string {
	var found []string
	switch typed := call[key].(type) {
	case []any:
		for _, element := range typed {
			if value, isString := element.(string); isString && strings.TrimSpace(value) != "" {
				found = append(found, strings.TrimSpace(value))
			}
		}
	case []string:
		for _, value := range typed {
			if strings.TrimSpace(value) != "" {
				found = append(found, strings.TrimSpace(value))
			}
		}
	}
	return found
}

// transactionIds is the finance transactions a call names, by
// finance_transaction_ids and finance_transaction_id, each once.
func transactionIds(call map[string]any) []string {
	var financeTransactionIds []string
	isNamed := map[string]bool{}
	for _, financeTransactionId := range append(texts(call, "finance_transaction_ids"), text(call, "finance_transaction_id")) {
		if financeTransactionId != "" && !isNamed[financeTransactionId] {
			isNamed[financeTransactionId] = true
			financeTransactionIds = append(financeTransactionIds, financeTransactionId)
		}
	}
	return financeTransactionIds
}

// previewExampleCount is how many of the finance transactions a call
// categorizes together its confirmation card names.
const previewExampleCount = 3

// categorizeSeveralPreview is the confirmation card's line for
// categorizing several finance transactions together: how many, a few of
// them, and the spending rules that would be added.
func categorizeSeveralPreview(lookup *previewLookup, call map[string]any, financeTransactionIds []string) string {
	transactionCount := len(financeTransactionIds)
	spendingCategoryId := text(call, "spending_category_id")
	line := fmt.Sprintf("Categorize %d transactions as %s", transactionCount, lookup.spendingCategoryName(spendingCategoryId))
	if lookup.isTransferSpendingCategory(spendingCategoryId) {
		line = fmt.Sprintf("Mark %d transactions as transfers between their own accounts, neither spending nor income", transactionCount)
	}
	examples := lookup.transactionLines(financeTransactionIds[:min(previewExampleCount, transactionCount)])
	if len(examples) > 0 {
		line += ": " + strings.Join(examples, "; ")
		if remainingCount := transactionCount - len(examples); remainingCount > 0 {
			line += fmt.Sprintf("; and %d more", remainingCount)
		}
	}
	if !isTrue(call, "should_create_spending_rule") {
		return line
	}
	proposals, leftOutReasons, isRead := lookup.spendingRuleProposals(financeTransactionIds, spendingCategoryId)
	switch {
	case !isRead:
		return line + ", and add a spending rule for each merchant no spending rule already files there, applied to past transactions too"
	case len(proposals) == 0 && len(leftOutReasons) == 0:
		return line + "; no new spending rule, since theirs already file these there"
	case len(proposals) == 0:
		line += "; no new spending rule"
	default:
		line += fmt.Sprintf(", and add %d spending rules, applied to past transactions too: %s", len(proposals), strings.Join(proposals, ", "))
	}
	for _, reason := range leftOutReasons {
		line += "; " + reason
	}
	return line
}

// isNoSpendingCategory says a categorize_transaction call gives no
// spending category, or the word none for one. Neither is a choice: no
// spending category is the state of a transaction not decided yet, and
// what fits nothing is the other category. The call is refused before
// the person is asked to confirm it, since it would be refused after.
// A spending category the person named none is still theirs by its id.
func isNoSpendingCategory(call map[string]any) bool {
	spendingCategoryId := text(call, "spending_category_id")
	return spendingCategoryId == "" || strings.EqualFold(spendingCategoryId, "none")
}

// categorizeTransactions is categorize_transaction: CategorizeTransaction
// for one finance transaction, as it always was, and
// CategorizeTransactions for several, all or none.
func categorizeTransactions(ctx context.Context, executor tools.Operations, name string, asked map[string]any) (*tools.Result, error) {
	financeTransactionIds := transactionIds(asked)
	if len(financeTransactionIds) == 0 {
		return nil, errorprefix.Errorf("finance: %s needs finance_transaction_id, or finance_transaction_ids for several", name)
	}
	variables := map[string]any{"spendingCategoryId": text(asked, "spending_category_id")}
	graphqlOperation := "CategorizeTransaction"
	if len(financeTransactionIds) == 1 {
		variables["financeTransactionId"] = financeTransactionIds[0]
		if shouldCreate, isGiven := asked["should_create_spending_rule"]; isGiven {
			variables["shouldCreateSpendingRule"] = shouldCreate
		}
	} else {
		graphqlOperation = "CategorizeTransactions"
		variables["financeTransactionIds"] = financeTransactionIds
		// The rules saved are the ones ProposeSpendingRules proposes, the
		// list the confirmation card showed, sent back to be saved as they
		// are.
		if isTrue(asked, "should_create_spending_rule") {
			var proposals *client.SpendingRuleProposals
			proposeVariables := map[string]any{"financeTransactionIds": financeTransactionIds, "spendingCategoryId": variables["spendingCategoryId"]}
			if err := client.RunFinance(ctx, executor, "ProposeSpendingRules", proposeVariables, &proposals); err != nil {
				return nil, err
			}
			variables["spendingRules"] = proposals.Confirmed()
		}
	}
	var answered any
	if err := client.RunFinance(ctx, executor, graphqlOperation, variables, &answered); err != nil {
		return nil, err
	}
	result, err := tools.JSONResult(map[string]any{name: answered})
	if err != nil {
		return nil, err
	}
	result.Untrusted = true
	result.Note = strings.ReplaceAll(name, "_", " ")
	return result, nil
}

// isTrue says a boolean argument is true.
func isTrue(call map[string]any, key string) bool {
	value, _ := call[key].(bool)
	return value
}

// accountMaskNone is the account_mask that takes back the digits the
// person gave an imported account. A word rather than an empty string,
// since some models send every argument they have nothing for as "", and
// an empty account_mask read as taking the digits back would clear them on
// a rename that only meant to change the name.
const accountMaskNone = "none"

// renameAccountMask is what a rename_statement_account call asks of the
// account's number: isGiven is false when account_mask is absent or blank,
// which leaves the number as it is, and accountMask is empty when it is
// none, which takes back the person's digits.
func renameAccountMask(call map[string]any) (accountMask string, isGiven bool) {
	accountMask = text(call, "account_mask")
	if accountMask == "" {
		return "", false
	}
	if strings.EqualFold(accountMask, accountMaskNone) {
		return "", true
	}
	return accountMask, true
}

// renameStatementAccountPreview names what a rename of an imported account
// changes: its name, the end of its number, or both. account_mask none is
// said as taking the person's number back, and a blank one is not
// mentioned, since it leaves the number.
func renameStatementAccountPreview(lookup *previewLookup, call map[string]any) string {
	accountName := lookup.financeAccountName(text(call, "finance_account_id"))
	changes := []string{}
	suffix := ""
	if newName := text(call, "account_name"); newName != "" {
		changes = append(changes, "rename the imported account "+accountName+" to "+tools.Named(newName, ""))
		suffix = "; later imports keep it"
	}
	if accountMask, isGiven := renameAccountMask(call); isGiven {
		target := "the imported account " + accountName
		if len(changes) > 0 {
			target = "it"
		}
		if accountMask != "" {
			changes = append(changes, "give "+target+" the number ending "+tools.Named(accountMask, ""))
			suffix = "; later imports keep it"
		} else {
			changes = append(changes, "take back the number given to "+target+", so the statement's shows again")
		}
	}
	if len(changes) == 0 {
		return "Rename the imported account " + accountName
	}
	line := strings.Join(changes, " and ")
	return strings.ToUpper(line[:1]) + line[1:] + suffix
}

// renamedSuffix is ", renaming it <name>" when a new name is given.
func renamedSuffix(call map[string]any, key string) string {
	if name := text(call, key); name != "" {
		return ", renaming it " + tools.Named(name, "")
	}
	return ""
}

// onSuffix is " on <day>" when the argument is given.
func onSuffix(call map[string]any, key string) string {
	if day := text(call, key); day != "" {
		return " on " + day
	}
	return ""
}

// camelCase is an argument's name as the finance area spells it:
// finance_account_id is financeAccountId.
func camelCase(snake string) string {
	var builder strings.Builder
	isUpperNext := false
	for _, letter := range snake {
		if letter == '_' {
			isUpperNext = true
			continue
		}
		if isUpperNext {
			builder.WriteRune(unicode.ToUpper(letter))
			isUpperNext = false
			continue
		}
		builder.WriteRune(letter)
	}
	return builder.String()
}

func run(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	asked := map[string]any{}
	if err := json.Unmarshal(tools.SettledArguments(call.Arguments), &asked); err != nil {
		return nil, errorprefix.Errorf("finance: the arguments are not a JSON object: %w", err)
	}
	current, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.ToLower(text(asked, "operation"))
	if name == "mark_transfer" {
		// An operation from before transfer was a spending category, still
		// asked for by a model that learned it then. Whatever came with it
		// is not acted on: the answer says how a transfer is marked now.
		return tools.TextResult("mark_transfer is gone: a transfer is a spending category now. " +
			"Mark a transaction a transfer with categorize_transaction and spending_category_id transfer; " +
			"any other spending category takes the mark away. A spending rule marks transfers with spending_category_id transfer too."), nil
	}
	operation, isKnown := operations[name]
	if !isKnown {
		return nil, errorprefix.Errorf("finance: %q is not an operation; the operations are %s", name, strings.Join(operationNames(), ", "))
	}
	if name == "link_simplefin" {
		// Whatever came with it, a setup token included, is neither used
		// nor repeated back: the answer only says where to paste it.
		return tools.TextResult("A SimpleFIN setup token is never taken in a conversation: it would stay in the transcript and go to the model provider. " +
			"The person pastes it on the Finance tab of their agent page in the dashboard, or runs `teanode finance link-simplefin`, which reads it without echoing. " +
			"They make the token on the SimpleFIN Bridge's website."), nil
	}
	if name == "delete_statement_account" {
		return tools.TextResult("Deleting an account of imported statements removes its transactions and its net worth history for good, so it is the person's to do: " +
			"on the dashboard's Finance page, under Accounts, with the trash icon on the account's row, or with `teanode finance delete-statement-account <finance-account-id>`. " +
			"`rename_statement_account` renames one, which needs no delete."), nil
	}
	if name == "import_credential" {
		// Likewise for the credential of a connection made elsewhere,
		// which opens the person's accounts for as long as it lives.
		return tools.TextResult("A provider credential (a Plaid access token or a SimpleFIN access URL) is never taken in a conversation: it would stay in the transcript and go to the model provider. " +
			"To bring an existing connection in instead of linking again, the person uses Bring an existing connection in the Link an institution dialog on the Finance tab of their agent page, " +
			"or runs `teanode finance import-credential --provider plaid` (or `simplefin`), which reads it from a file or without echoing. " +
			"For Plaid, only a link made with this server's Plaid keys can be brought in."), nil
	}
	dropUnreadArguments(operation, asked)
	if name == "assets" {
		if _, isAsked := asked["is_holding"]; !isAsked && text(asked, "finance_account_id") == "" {
			asked["is_holding"] = false
		}
	}
	if err := checkArguments(name, operation, asked); err != nil {
		return nil, err
	}
	if operation.isMonthShorthand {
		if err := spreadMonth(name, asked); err != nil {
			return nil, err
		}
	}
	for _, key := range operation.required {
		if value, isGiven := asked[key]; !isGiven || value == nil || value == "" {
			return nil, errorprefix.Errorf("finance: %s needs %s", name, key)
		}
	}
	// Before the names are read, so the word none is refused as RiskOf
	// judged it, whatever the person has named a spending category.
	if name == "categorize_transaction" && isNoSpendingCategory(asked) {
		return nil, errorprefix.Errorf("finance: %s needs a spending category: no spending category means not decided yet and is not a choice; for one that fits none of them, give spending_category_id other", name)
	}
	// A spending category may be named rather than given by id, as on the
	// command line. A name that is none of the person's is passed on as
	// given, for the API to refuse as it refuses an unknown id.
	lookup := newPreviewLookup(ctx)
	for _, key := range []string{"spending_category_id", "parent_spending_category_id"} {
		if spendingCategory := lookup.spendingCategoryFor(text(asked, key)); spendingCategory != nil {
			asked[key] = spendingCategory.ID
		}
	}
	executor := current.Operations()
	switch name {
	case "link_plaid":
		return linkAddress(current, "", "Give the person this address to open in their browser, signed in to the dashboard, to link an institution through Plaid. The new finance source appears in sources once they finish, and syncs within minutes."), nil
	case "repair":
		return linkAddress(current, text(asked, "source_id"), "Give the person this address to open in their browser, signed in to the dashboard, to sign in to the institution again. The same finance source syncs again once they finish."), nil
	case "sync", "disable_source", "enable_source", "delete_source":
		return sourceOperation(ctx, executor, name, text(asked, "source_id"))
	case "categorize_transaction":
		return categorizeTransactions(ctx, executor, name, asked)
	case "import_transactions", "preview_import_transactions":
		return importTransactions(ctx, executor, name, asked)
	case "record_receipt", "preview_record_receipt":
		return recordReceipt(ctx, executor, name, asked)
	case "read_receipt":
		return readReceipt(ctx, executor, name, asked)
	case "record_paystub", "record_tax_form":
		return recordTaxDocument(ctx, executor, name, asked)
	case "read_tax_document":
		return readTaxDocument(ctx, executor, name, asked)
	case "import_statement":
		// A file sent in the chat, which the server finds among this
		// agent's own uploads, or a message in a mailbox the person granted,
		// as mail_read reads: a mailbox kept back from the agent stays kept
		// back.
		attachmentId := text(asked, "agent_attachment_id")
		itemId := text(asked, "mailbox_item_id")
		if (attachmentId == "") == (itemId == "") {
			return nil, errorprefix.Errorf("finance: %s needs the file sent in the chat (agent_attachment_id) or the message it came on (mailbox_item_id), one of the two", name)
		}
		variables := map[string]any{"agentAttachmentId": attachmentId}
		if itemId != "" {
			views, err := mailbox.GrantedMailboxes(ctx, executor)
			if err != nil {
				return nil, err
			}
			if _, _, err := mailbox.MailboxOfItem(ctx, executor, views, itemId); err != nil {
				return nil, err
			}
			variables = map[string]any{"mailboxItemId": itemId}
		}
		var imported any
		if err := client.RunFinance(ctx, executor, "ImportStatement", variables, &imported); err != nil {
			return nil, err
		}
		result, err := tools.JSONResult(map[string]any{name: imported})
		if err != nil {
			return nil, err
		}
		result.Untrusted = true
		result.Note = "import statement"
		return result, nil
	}

	variables := map[string]any{}
	for _, key := range operation.arguments {
		if value, isGiven := asked[key]; isGiven && value != nil {
			variables[camelCase(key)] = value
		}
	}
	if limit, isNumber := variables["limit"].(float64); isNumber {
		variables["limit"] = int(limit)
	}
	if offset, isNumber := variables["offset"].(float64); isNumber {
		variables["offset"] = int(offset)
	}
	if taxYear, isNumber := variables["taxYear"].(float64); isNumber {
		variables["taxYear"] = int(taxYear)
	}
	if priority, isNumber := variables["rulePriority"].(float64); isNumber {
		variables["rulePriority"] = int(priority)
	}
	switch name {
	case "annotate_transaction":
		// Set from the run, never from the model: whether the person is
		// there to have asked, which is what lets the agent replace an
		// annotation they wrote.
		variables["isAskedByPerson"] = isPersonPresent(current, call)
	case "rename_statement_account":
		// A blank account_mask is left out rather than sent, since the
		// server reads an empty one as taking the person's digits back;
		// none is what asks for that.
		delete(variables, "accountMask")
		accountMask, isMaskGiven := renameAccountMask(asked)
		if isMaskGiven {
			variables["accountMask"] = accountMask
		}
		if text(asked, "account_name") == "" && !isMaskGiven {
			return nil, errorprefix.Errorf("finance: %s needs account_name, account_mask, or both; account_mask %s takes back the digits the person gave", name, accountMaskNone)
		}
	case "record_valuation":
		// What the agent records is a reading or an estimate, never the
		// person's own value, which wins over both on the same day.
		if err := agentValuationSource(name, text(asked, "valuation_source"), variables); err != nil {
			return nil, err
		}
	case "create_asset":
		// A first value given here is the agent's too: a reading, unless
		// the asset is one the agent estimates.
		if text(asked, "value") != "" {
			if err := agentValuationSource(name, text(asked, "valuation_source"), variables); err != nil {
				return nil, err
			}
		}
	}
	listKey := pagedListKeys[name]
	// A limit of zero or less is none given, as the API reads it, and
	// takes the tool's page rather than the API's.
	if limit, _ := variables["limit"].(int); listKey != "" && limit <= 0 {
		variables["limit"] = pageRows
	}
	var answered any
	if err := client.RunFinance(ctx, executor, operation.graphqlOperation, variables, &answered); err != nil {
		return nil, err
	}
	if page, isPage := answered.(map[string]any); isPage && listKey != "" {
		// totalCount stays even when it is zero: a page that says it holds
		// none of none is an answer.
		totalCount, hasTotalCount := page["totalCount"]
		page, _ = withoutEmpty(page).(map[string]any)
		if hasTotalCount {
			page["totalCount"] = totalCount
		}
		if rows, isRows := page["financeTransactions"].([]any); isRows {
			withoutRepeatedProviderCategory(rows)
		}
		answered = page
	}
	payload := map[string]any{name: answered}
	if hint := emptyHint(name, answered); hint != "" {
		payload["hint"] = hint
	}
	if hint := pageHint(name, variables, answered); hint != "" {
		payload["hint"] = hint
	}
	result, err := tools.JSONResult(payload)
	if err != nil {
		return nil, err
	}
	result.Untrusted = operation.isUntrusted
	if operation.risk != tools.RiskRead {
		result.Note = strings.ReplaceAll(name, "_", " ")
	}
	return result, nil
}

// isPersonPresent says the person is there in the conversation this call
// is made from, to have asked for it and to see what it does: a run that
// can put a card to them, not one started by mail, a schedule or
// research, and not a call let through by what they allow the agent when
// they are away.
func isPersonPresent(current tools.Run, call *tools.Call) bool {
	switch current.Surface() {
	case "mail", "goal", "schedule", "research":
		return false
	}
	return current.CanAsk() && !call.IsConfirmedUnattended
}

// agentValuationSource sets the valuation source of a value the agent
// records: agent_reading when none is given, agent_estimate when asked,
// and never manual, which is the person's own.
func agentValuationSource(name, valuationSource string, variables map[string]any) error {
	switch valuationSource {
	case "":
		variables["valuationSource"] = "agent_reading"
	case "agent_reading", "agent_estimate":
	default:
		return errorprefix.Errorf("finance: %s with a value from here is agent_reading or agent_estimate; a value the person gives is theirs to record on the dashboard's Finance page or with teanode finance record-valuation", name)
	}
	return nil
}

// emptyHint is what to tell the person when a listing came back empty
// because nothing is linked or set up yet.
func emptyHint(name string, answered any) string {
	list, isList := answered.([]any)
	if !isList || len(list) > 0 {
		return ""
	}
	switch name {
	case "providers":
		return "this server offers no provider to link an institution through; the operator turns them on in the agent settings"
	case "sources", "accounts":
		return "nothing is linked yet: providers says what the server offers, link_plaid gives the address to link through Plaid, and a SimpleFIN setup token goes on the Finance tab of their agent page in the dashboard or teanode finance link-simplefin"
	case "assets":
		return "no assets yet; create_asset adds one, and linking a finance source adds one per finance account"
	case "budgets":
		return "no budgets yet; propose some from the last three months, and set only what the person accepts"
	}
	return ""
}

// pagedListKeys are the operations that answer a page of rows, and where
// in the answer the rows are.
var pagedListKeys = map[string]string{"transactions": "financeTransactions", "trades": "financeTrades", "receipts": "financeReceipts"}

// pageRows is how many rows a page of transactions, trades or receipts
// holds when the model gives no limit. The API's own fifty came to thirty
// thousand characters, which clients over MCP cut short without a word, and
// twenty of rows with real merchant names and memos still ran past one part.
const pageRows = 15

// withoutEmpty is rows with the fields that hold nothing left out: null,
// an empty string or list, false and zero, in the rows and in what they
// hold. A transaction carried a dozen of them, most of every row.
func withoutEmpty(value any) any {
	switch value := value.(type) {
	case []any:
		kept := make([]any, 0, len(value))
		for _, element := range value {
			kept = append(kept, withoutEmpty(element))
		}
		return kept
	case map[string]any:
		kept := make(map[string]any, len(value))
		for key, field := range value {
			field = withoutEmpty(field)
			switch field := field.(type) {
			case nil:
				continue
			case string:
				if field == "" {
					continue
				}
			case bool:
				if !field {
					continue
				}
			case float64:
				if field == 0 {
					continue
				}
			case []any:
				if len(field) == 0 {
					continue
				}
			case map[string]any:
				if len(field) == 0 {
					continue
				}
			}
			kept[key] = field
		}
		return kept
	}
	return value
}

// withoutRepeatedProviderCategory leaves a transaction's primary provider
// category out where its detailed one starts with it, as a provider's
// detailed categories do ("FOOD_AND_DRINK" and "FOOD_AND_DRINK_GROCERIES"):
// the detailed one says both.
func withoutRepeatedProviderCategory(rows []any) {
	for _, row := range rows {
		transaction, isObject := row.(map[string]any)
		if !isObject {
			continue
		}
		primary, _ := transaction["providerCategoryPrimary"].(string)
		detailed, _ := transaction["providerCategoryDetailed"].(string)
		if primary != "" && strings.HasPrefix(detailed, primary+"_") {
			delete(transaction, "providerCategoryPrimary")
		}
	}
}

// pageHint says which rows of how many a page of transactions, trades or
// receipts holds, so the answer can say "15 of 1,234" rather than leave
// the rest unmentioned, and how to read the next page. Empty when the
// page holds every row.
func pageHint(name string, variables map[string]any, answered any) string {
	listKey := pagedListKeys[name]
	page, isPage := answered.(map[string]any)
	if listKey == "" || !isPage {
		return ""
	}
	rows, _ := page[listKey].([]any)
	totalCount, _ := page["totalCount"].(float64)
	offset, _ := variables["offset"].(int)
	if offset == 0 && len(rows) >= int(totalCount) {
		return ""
	}
	limit, _ := variables["limit"].(int)
	limitClause := ""
	if limit != pageRows {
		limitClause = fmt.Sprintf(" with limit %d", limit)
	}
	if _, isAfterGiven := variables["after"]; isAfterGiven {
		hint := fmt.Sprintf("%d of %d shown, read from the cursor given; tell the person both numbers", len(rows), int(totalCount))
		if nextCursor, _ := page["nextCursor"].(string); nextCursor != "" {
			hint += fmt.Sprintf(", and after %s%s reads the next page", nextCursor, limitClause)
		}
		return hint
	}
	// An offset past the last row holds nothing, and "rows 1001 to 1000"
	// would say a range that is not there.
	if len(rows) == 0 && offset >= int(totalCount) {
		return fmt.Sprintf("offset %d is past the end, there are %d in all; tell the person how many there are", offset, int(totalCount))
	}
	hint := fmt.Sprintf("rows %d to %d of %d shown; tell the person both numbers", offset+1, offset+len(rows), int(totalCount))
	if offset+len(rows) < int(totalCount) {
		hint += fmt.Sprintf(", %d more, and offset %d%s reads the next page", int(totalCount)-offset-len(rows), offset+len(rows), limitClause)
	}
	return hint
}

// linkAddress is the dashboard's linking page for the person to open.
func linkAddress(current tools.Run, sourceId, instruction string) *tools.Result {
	address := client.FinanceLinkPagePath
	if base := current.Configuration().DashboardBase(); base != "" {
		address = base + client.FinanceLinkPagePath
	}
	if sourceId != "" {
		address += "?source=" + sourceId
	}
	result, err := tools.JSONResult(map[string]any{"linkAddress": address, "instruction": instruction})
	if err != nil {
		return tools.TextResult("%s: %s", instruction, address)
	}
	return result
}

// sourceOperation syncs, switches or deletes a finance source through the
// operations every source has, after checking it is one of the person's
// finance sources: the finance tool acts on nothing else. What it answers
// names the source, which is the institution's name, so it is untrusted.
func sourceOperation(ctx context.Context, executor tools.Operations, name, sourceId string) (*tools.Result, error) {
	var sources []*client.FinanceSource
	if err := client.RunFinance(ctx, executor, "FinanceSources", nil, &sources); err != nil {
		return nil, err
	}
	var source *client.FinanceSource
	for _, candidate := range sources {
		if candidate.ID == sourceId {
			source = candidate
		}
	}
	if source == nil {
		return nil, errorprefix.Errorf("finance: there is no finance source %q; sources lists them", sourceId)
	}
	switch name {
	case "sync":
		if source.ProviderKind == "statement" {
			return nil, errorprefix.Errorf("finance: the finance source %q holds imported statements and has nothing to sync; import_statement imports a statement mailed to the person", sourceId)
		}
		// Syncing a switched-off source would switch it on again, which
		// is its own decision.
		if !source.IsEnabled {
			return nil, errorprefix.Errorf("finance: the finance source %q is switched off; switch it on with enable_source first, which syncs it", sourceId)
		}
		if err := executor.Execute(ctx, client.DocumentSyncAgentKnowledgeSource, map[string]any{"sourceId": sourceId}, nil); err != nil {
			return nil, err
		}
		return noted("syncing "+source.Name+"; it starts within the minute", "syncing "+source.Name), nil
	case "disable_source", "enable_source":
		isEnabled := name == "enable_source"
		if err := executor.Execute(ctx, client.DocumentSaveAgentKnowledgeSource, map[string]any{"sourceId": sourceId, "enabled": isEnabled}, nil); err != nil {
			return nil, err
		}
		if isEnabled {
			return noted(source.Name+" is on again and syncs within the minute", "switched on "+source.Name), nil
		}
		return noted(source.Name+" is off; what it holds is kept", "switched off "+source.Name), nil
	default:
		if err := executor.Execute(ctx, client.DocumentDeleteAgentKnowledgeSource, map[string]any{"sourceId": sourceId}, nil); err != nil {
			return nil, err
		}
		return noted("deleted "+source.Name+" and its transactions, and ended it at its provider; its assets keep their history as manual ones and no longer count from today", "deleted "+source.Name), nil
	}
}

// noted is an untrusted text result with a line for the drawer.
func noted(content, note string) *tools.Result {
	result := tools.TextResult("%s", content)
	result.Note = note
	result.Untrusted = true
	return result
}
