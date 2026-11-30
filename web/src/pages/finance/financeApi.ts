// The questions the Finance page and the agent page's Finance tab ask the
// server, and the shapes of the answers.
// Every one is an operation of FinanceQuery or FinanceMutation, the same
// ones the command line's teanode finance and the agent's finance tool
// call, so the three show the same numbers. Amounts arrive as decimal
// strings, exact as the database keeps them; they become numbers only to
// be drawn or formatted.

// 'statement' is the finance source of imported statements: OFX files
// mailed in or uploaded, for the accounts no provider reaches.
export type ProviderKind = 'plaid' | 'simplefin' | 'statement'

// A provider people may link through. One that needs a browser (Plaid) is
// linked on /finance-link; the other (SimpleFIN) by pasting a setup token.
export type FinanceProvider = { providerKind: ProviderKind; isBrowserRequired: boolean }

export type FinanceAccount = {
  id: string
  sourceId: string
  providerKind: ProviderKind
  institutionName?: string | null
  accountName: string
  accountMask?: string | null
  accountKind: string
  currencyCode: string
  currentBalance?: string | null
  availableBalance?: string | null
  balanceAt?: string | null
  isSignInRequired: boolean
  reportingCurrencyCode?: string | null
  convertedCurrentBalance?: string | null
}

export type FinanceSource = {
  id: string
  name: string
  providerKind: ProviderKind
  institutionName?: string | null
  isEnabled: boolean
  lastRunAt?: string | null
  nextRunAt?: string | null
  lastError?: string | null
  isSignInRequired: boolean
  financeAccounts: FinanceAccount[]
}

export type FinanceTransaction = {
  id: string
  financeAccountId: string
  providerTransactionId: string
  postedOn: string
  transactedAt?: string | null
  amount: string
  currencyCode: string
  description: string
  merchantName?: string | null
  providerCategoryPrimary?: string | null
  providerCategoryDetailed?: string | null
  isPending: boolean
  pendingProviderTransactionId?: string | null
  // The provider's whole object for the transaction, as it arrived: text
  // from outside, to be shown and never interpreted.
  providerMetadata?: unknown
  // A transaction is a transfer between the person's own accounts when its
  // spending category is the transfer category (isTransfer on it), and
  // categorizedBy says what put it there.
  spendingCategoryId?: string | null
  categorizedBy?: string | null
  categorizationConfidence?: string | null
  // A mirrored copy: the same charge reported again on another account of
  // the same finance source. It names the copy that is counted and is
  // itself left out of every total. duplicateDecidedBy says what decided,
  // mirror_detection or person (the person counted it).
  duplicateOfTransactionId?: string | null
  duplicateDecidedBy?: string | null
  // What the person or their agent wrote on it, and which of them
  // (person or agent); both empty when nobody has. How many receipts are
  // matched to it.
  annotation?: string | null
  annotatedBy?: 'person' | 'agent' | '' | null
  receiptCount?: number
  createdAt: string
  modifiedAt: string
}

// FinanceTransactionPage is one page of finance transactions: how many
// match the filters on every page, and how many mirrored copies matched
// too but were left out because they were not asked for.
export type FinanceTransactionPage = {
  financeTransactions: FinanceTransaction[]
  nextCursor?: string | null
  totalCount: number
  leftOutDuplicateCount: number
}

export type SpendingCategory = {
  id: string
  spendingCategoryName: string
  parentSpendingCategoryId?: string | null
  isIncome: boolean
  isHidden: boolean
  // The built-in transfer category: neither spending nor income, and it
  // cannot be deleted.
  isTransfer: boolean
  // The built-in other category: spending that fits none of the others,
  // which a person picks where they once picked no spending category. It
  // cannot be deleted, be income or have a parent or children.
  isOther: boolean
}

export type SpendingRule = {
  id: string
  matchText: string
  financeAccountId?: string | null
  minimumAmount?: string | null
  maximumAmount?: string | null
  spendingCategoryId: string
  rulePriority: number
}

export type Budget = {
  id: string
  spendingCategoryId: string
  monthlyAmount: string
  currencyCode: string
  effectiveFrom: string
}

export type BudgetPace = 'under' | 'on_track' | 'at_risk' | 'over'

export type CurrencyAmount = { currencyCode: string; amount: string }

export type SpendingCategoryBudgetStatus = {
  spendingCategoryId: string
  spendingCategoryName: string
  budgetAmount: string
  currencyCode: string
  // The part of the budget for the days so far, and how many months it was
  // in force: one for a month, and for a year the months that had it,
  // which budgetAmount adds up, the first and last of them "2006-01".
  budgetToDateAmount: string
  budgetedMonthCount: number
  firstBudgetedMonth: string
  lastBudgetedMonth: string
  spendingAmount: string
  spendingBySameDayLastMonthAmount: string
  fixedChargesDueAmount: string
  expectedRepeatCharges: ExpectedRepeatCharge[]
  projectedAmount: string
  budgetPace: BudgetPace
  unconvertedSpending: CurrencyAmount[]
}

// A merchant that charged a spending category in each of the last three
// full months and has not yet this month, at the amount it is expected to
// charge: what fixedChargesDueAmount adds up.
export type ExpectedRepeatCharge = { merchantName: string; expectedAmount: string; currencyCode: string }

// How an income budget is going: falling short is the bad direction, so it
// has words of its own rather than a BudgetPace.
export type IncomePace = 'behind' | 'on_track' | 'ahead'

export type IncomeCategoryBudgetStatus = {
  spendingCategoryId: string
  spendingCategoryName: string
  budgetAmount: string
  currencyCode: string
  budgetedMonthCount: number
  firstBudgetedMonth: string
  lastBudgetedMonth: string
  incomeAmount: string
  incomeBySameDayLastMonthAmount: string
  expectedByTodayAmount: string
  projectedAmount: string
  incomePace: IncomePace
  unconvertedIncome: CurrencyAmount[]
}

// A month's budgets, or a year's: then month is empty, year is set, and
// each row adds up the months of the year that had its budget.
export type BudgetStatus = {
  month: string
  asOf: string
  dayOfMonth: number
  daysInMonth: number
  year: string
  monthsElapsedCount: number
  dayOfYear: number
  daysInYear: number
  spendingCategories: SpendingCategoryBudgetStatus[]
  incomeCategories: IncomeCategoryBudgetStatus[]
}

export type SavingPace = 'behind' | 'on_track' | 'ahead'

// A month's saving in the reporting currency: income budgets less spending
// budgets, against income less spending so far and where it is heading.
export type SavingSummary = {
  month: string
  asOf: string
  dayOfMonth: number
  daysInMonth: number
  year: string
  monthsElapsedCount: number
  dayOfYear: number
  daysInYear: number
  // The months with a budget in force, which a year's saving counts alone.
  budgetedMonths: string[]
  budgetedMonthCount: number
  budgetedMonthsElapsedCount: number
  reportingCurrencyCode: string
  incomeBudgetCount: number
  spendingBudgetCount: number
  expectedIncomeAmount: string
  expectedSpendingAmount: string
  expectedSavingAmount: string
  incomeAmount: string
  spendingAmount: string
  savingAmount: string
  projectedIncomeAmount: string
  projectedSpendingAmount: string
  projectedSavingAmount: string
  savingDifferenceAmount: string
  savingPace: SavingPace
  unconvertedCurrencyCodes: string[]
}

// A spending summary's figures are money out and money in, both positive.
export type SpendingSummaryRow = {
  groupKey: string
  groupLabel: string
  currencyCode: string
  moneyOut: string
  moneyIn: string
  financeTransactionCount: number
}

export type CurrencyTotal = {
  currencyCode: string
  moneyOut: string
  moneyIn: string
  financeTransactionCount: number
}

export type ConvertedSummaryRow = { groupKey: string; groupLabel: string; moneyOut: string; moneyIn: string }

export type SpendingSummary = {
  groupBy: string
  spendingSummaryRows: SpendingSummaryRow[]
  currencyTotals: CurrencyTotal[]
  reportingCurrencyCode?: string | null
  convertedSpendingSummaryRows: ConvertedSummaryRow[]
  convertedMoneyOut?: string | null
  convertedMoneyIn?: string | null
  unconvertedCurrencyCodes: string[]
}

export type SpendingDay = { spentOn: string; spendingAmount: string; cumulativeSpendingAmount: string }

export type SpendingByDay = {
  month: string
  compareMonth: string
  reportingCurrencyCode?: string | null
  monthDays: SpendingDay[]
  compareMonthDays: SpendingDay[]
  unconvertedCurrencyCodes: string[]
}

export type CashFlowMonth = {
  cashFlowMonth: string
  incomeAmount: string
  spendingAmount: string
  netAmount: string
}

export type CashFlow = {
  fromMonth: string
  toMonth: string
  reportingCurrencyCode?: string | null
  cashFlowMonths: CashFlowMonth[]
  unconvertedCurrencyCodes: string[]
}

export type AssetValuation = {
  id: string
  assetId: string
  valuedOn: string
  value: string
  currencyCode: string
  valuationSource: string
  estimateLow?: string | null
  estimateHigh?: string | null
  valuationNote?: string | null
  evidenceUrls: string[]
  // A holding's quantity, the price of one and what the whole cost, as the
  // provider reported them on the day; none on anything else.
  heldQuantity?: string | null
  unitPrice?: string | null
  costBasis?: string | null
}

export type SecurityKind =
  'cash' | 'cryptocurrency' | 'derivative' | 'equity' | 'etf' | 'fixed_income' | 'loan' | 'mutual_fund' | 'other'

// FinanceSecurity is something an investment account can hold, as the
// provider that reported it describes it.
export type FinanceSecurity = {
  id: string
  tickerSymbol?: string | null
  securityName: string
  securityKind: SecurityKind | string
  currencyCode?: string | null
  closePrice?: string | null
  closePriceOn?: string | null
}

export type Asset = {
  id: string
  assetName: string
  assetKind: string
  isLiability: boolean
  currencyCode: string
  financeAccountId?: string | null
  // Set on a holding: an asset a finance account values for one security.
  financeSecurityId?: string | null
  financeSecurity?: FinanceSecurity | null
  valuationSource: string
  estimateDescription?: string | null
  isEstimateAllowed: boolean
  closedOn?: string | null
  latestValuation?: AssetValuation | null
}

export type AssetHistory = { asset: Asset; assetValuations: AssetValuation[] }

export type TradeKind = 'buy' | 'sell' | 'cancel' | 'transfer'

// FinanceTrade is one trade in an investment account. Its amount is the
// cash the trade moved in the account: negative when cash left it, as it
// does for a buy.
export type FinanceTrade = {
  id: string
  financeAccountId: string
  financeSecurityId?: string | null
  financeSecurity?: FinanceSecurity | null
  providerTradeId: string
  tradedOn: string
  tradeKind: TradeKind | string
  tradeSubkind?: string | null
  tradedQuantity?: string | null
  unitPrice?: string | null
  tradeAmount: string
  feeAmount?: string | null
  currencyCode: string
  description: string
}

export type FinanceTradePage = {
  financeTrades: FinanceTrade[]
  nextCursor?: string | null
  totalCount: number
}

export type NetWorthPoint = { netWorthOn: string; netWorthAmount: string }

export type NetWorth = {
  from: string
  to: string
  reportingCurrencyCode?: string | null
  convertedNetWorthPoints: NetWorthPoint[]
  unconvertedCurrencyCodes: string[]
}

export type SavingsTarget = {
  id: string
  savingsTargetName: string
  targetAmount: string
  currencyCode: string
  targetOn: string
  targetMeasure: 'cash_flow' | 'asset_value' | 'net_worth'
  startingAmount?: string | null
  startedOn: string
  closedOn?: string | null
  assetIds: string[]
  // Finance accounts counted whole: every asset each values, holdings
  // bought after the target started included.
  financeAccountIds: string[]
}

export type SavingsTargetProgress = {
  savedAmount: string
  remainingAmount: string
  monthsLeftCount: number
  requiredMonthlyAmount: string
  isBehind: boolean
  unconvertedCurrencyCodes: string[]
}

export type SavingsTargetView = { savingsTarget: SavingsTarget; savingsTargetProgress?: SavingsTargetProgress | null }

export type CurrencyConversion = {
  amount: string
  fromCurrencyCode: string
  convertedAmount: string
  toCurrencyCode: string
  rate: string
  rateOn: string
  rateSource: string
}

// --- linking and the finance sources ---------------------------------------

export const FINANCE_PROVIDERS = `query { FinanceProviders { providerKind isBrowserRequired } }`

const ACCOUNT_FIELDS = `id sourceId providerKind institutionName accountName accountMask accountKind currencyCode
  currentBalance availableBalance balanceAt isSignInRequired reportingCurrencyCode convertedCurrentBalance`

export const FINANCE_SOURCES = `query {
  FinanceSources { id name providerKind institutionName isEnabled lastRunAt nextRunAt lastError isSignInRequired
    financeAccounts { ${ACCOUNT_FIELDS} } }
}`

// Whether the tab is shown: something to link through, or something
// linked already (a provider the operator stopped offering still leaves
// the person's finance sources to look at and delete).
export const LINK_SIMPLEFIN = `mutation ($setupToken: String!) { LinkSimpleFIN(setupToken: $setupToken) { id } }`

// Bring in a provider connection made elsewhere: a Plaid access token of a
// link made with this server's Plaid keys, or a SimpleFIN access URL
// already claimed.
export const IMPORT_FINANCE_CREDENTIAL = `mutation ($providerKind: String!, $credential: String!, $institutionName: String) {
  ImportFinanceCredential(providerKind: $providerKind, credential: $credential, institutionName: $institutionName) { id }
}`

export const CREATE_FINANCE_LINK_TOKEN = `mutation ($sourceId: String) {
  CreateFinanceLinkToken(sourceId: $sourceId) { linkToken sourceId }
}`

export const COMPLETE_FINANCE_LINK = `mutation ($publicToken: String!, $institutionId: String, $institutionName: String) {
  CompleteFinanceLink(publicToken: $publicToken, institutionId: $institutionId, institutionName: $institutionName) { id }
}`

export const COMPLETE_FINANCE_REPAIR = `mutation ($sourceId: String!) { CompleteFinanceRepair(sourceId: $sourceId) { id } }`

// The operations every agent source has, which a finance source is.
export const SYNC_SOURCE = `mutation ($sourceId: String!) { SyncAgentKnowledgeSource(sourceId: $sourceId) }`
export const DELETE_SOURCE = `mutation ($sourceId: String!) { DeleteAgentKnowledgeSource(sourceId: $sourceId) }`
export const SWITCH_SOURCE = `mutation ($sourceId: String, $enabled: Boolean) {
  SaveAgentKnowledgeSource(sourceId: $sourceId, enabled: $enabled) { id }
}`

// --- imported statements -------------------------------------------------

// What one import of statement files did.
export type FinanceStatementImport = {
  importedAt: string
  // transaction_rows: rows the agent read off screenshots, sent with
  // ImportTransactions rather than as a file.
  statementImportOrigin: 'mail' | 'upload' | 'message' | 'transaction_rows'
  statementFileNames: string[]
  addedTransactionCount: number
  updatedTransactionCount: number
  unchangedTransactionCount: number
  skippedTransactionCount: number
  transactionWithoutFitIdCount: number
  financeAccountIds: string[]
  financeAccountNames: string[]
  importErrorMessage?: string | null
}

// The address to mail statements to, whether importing is on, and the
// last import. Asking makes the address the first time.
export type StatementImport = {
  sourceId: string
  importAddress?: string | null
  isEnabled: boolean
  maximumStatementBytes: number
  lastStatementImport?: FinanceStatementImport | null
}

const STATEMENT_IMPORT_RESULT_FIELDS = `importedAt statementImportOrigin statementFileNames addedTransactionCount
  updatedTransactionCount unchangedTransactionCount skippedTransactionCount transactionWithoutFitIdCount
  financeAccountIds financeAccountNames importErrorMessage`

const STATEMENT_IMPORT_FIELDS = `sourceId importAddress isEnabled maximumStatementBytes
  lastStatementImport { ${STATEMENT_IMPORT_RESULT_FIELDS} }`

export const STATEMENT_IMPORT = `query { StatementImport { ${STATEMENT_IMPORT_FIELDS} } }`

// A file reaches the import the way a file reaches the agent: uploaded to
// its attachments, then named by id.
export const IMPORT_STATEMENT = `mutation ($agentAttachmentId: String) {
  ImportStatement(agentAttachmentId: $agentAttachmentId) { ${STATEMENT_IMPORT_RESULT_FIELDS} }
}`

// A picture or PDF of an account's transactions is uploaded the same way,
// then read in the background; what came of it is posted to the feed and
// listed by FINANCE_IMPORTS.
export const READ_STATEMENT = `mutation ($agentAttachmentId: String!) {
  ReadStatement(agentAttachmentId: $agentAttachmentId) { agentAttachmentId agentJobId }
}`

export type ReadStatementQueued = { agentAttachmentId: string; agentJobId: string }

export type FinanceImportKind = 'tax_document' | 'statement' | 'receipt'
export type FinanceImportSource = 'upload' | 'photo' | 'mail'
export type FinanceImportJobStatus = 'queued' | 'running' | 'done' | 'dead' | 'cancelled'

// One file read into finance in the background. outcomeText is empty while
// the file is queued, and runConversationId until a run has read it.
export type FinanceImport = {
  agentJobId: string
  financeImportKind: FinanceImportKind
  financeImportSource: FinanceImportSource
  agentJobStatus: FinanceImportJobStatus
  fileName: string
  queuedAt: string
  finishedAt: string
  outcomeText: string
  runConversationId: string
  // The uploaded file, empty for mail or once it is gone, its type, and the
  // message a mailed file came in (empty otherwise).
  agentAttachmentId: string
  attachmentContentType: string
  mailboxItemId: string
  // What the job created, as the server counts it: receipts, tax forms and
  // transactions together, the ids to open the receipts and tax forms, the
  // accounts the transactions are on, and the year of the first tax form.
  // Zero and empty for an import from before records remembered theirs.
  importedRecordCount: number
  financeReceiptIds: string[]
  financeTaxFormIds: string[]
  financeAccountIds: string[]
  taxYear: number
  // The job finished and made nothing, and the outcome without the file's
  // name: why it made nothing, or what came of it.
  isNothingImported: boolean
  outcomeReason: string
}

export type FinanceImportPage = { financeImports: FinanceImport[]; hasMore: boolean; totalCount: number }

// The files read into finance in the background, newest first. At most 200
// a page, 50 when no limit is given.
export const FINANCE_IMPORTS = `query ($limit: Int, $offset: Int) {
  FinanceImports(limit: $limit, offset: $offset) {
    financeImports { agentJobId financeImportKind financeImportSource agentJobStatus fileName queuedAt finishedAt outcomeText runConversationId agentAttachmentId attachmentContentType mailboxItemId importedRecordCount financeReceiptIds financeTaxFormIds financeAccountIds taxYear isNothingImported outcomeReason }
    hasMore
    totalCount
  }
}`

export const REGENERATE_STATEMENT_IMPORT_ADDRESS = `mutation { RegenerateStatementImportAddress { ${STATEMENT_IMPORT_FIELDS} } }`

export const AGENT_ATTACHMENTS_PATH = '/api/v1/agent/attachments'

// An account of imported statements takes the person's own name, which
// later imports keep, and can be deleted with its transactions and its
// net worth history. A provider's account cannot: its next sync would
// bring it back.
export const RENAME_STATEMENT_ACCOUNT = `mutation ($financeAccountId: String!, $accountName: String, $accountMask: String) {
  RenameStatementAccount(financeAccountId: $financeAccountId, accountName: $accountName, accountMask: $accountMask) { id accountName accountMask }
}`

export type StatementAccountDeleted = {
  financeAccountId: string
  deletedTransactionCount: number
  deletedAssetCount: number
}

export const DELETE_STATEMENT_ACCOUNT = `mutation ($financeAccountId: String!) {
  DeleteStatementAccount(financeAccountId: $financeAccountId) { financeAccountId deletedTransactionCount deletedAssetCount }
}`

// --- accounts and transactions ---------------------------------------------

export const FINANCE_ACCOUNTS = `query { FinanceAccounts { ${ACCOUNT_FIELDS} } }`

// Where the limit a card's usage is measured against comes from: the
// provider, what is owed plus the credit available, or nowhere.
export type CreditLimitSource = 'provider' | 'derived' | 'unknown'

// One credit card's owed amount against its credit limit, in its own
// currency and in the reporting currency. A usage share is a fraction:
// 0.25 is a quarter of the limit used.
export type CreditCardUsage = {
  financeAccountId: string
  accountName: string
  accountMask?: string | null
  institutionName?: string | null
  currencyCode: string
  owedAmount?: string | null
  creditLimitAmount?: string | null
  creditLimitSource: CreditLimitSource
  usageShare?: number | null
  convertedOwedAmount?: string | null
  convertedCreditLimitAmount?: string | null
}

// What the credit cards owe against their limits. The totals count only
// the cards whose limit and balance are known, in the reporting currency;
// the rest are counted in leftOutCardCount.
export type CreditUsage = {
  reportingCurrencyCode?: string | null
  unconvertedCurrencyCodes: string[]
  totalOwedAmount: string
  totalCreditLimitAmount: string
  usageShare?: number | null
  leftOutCardCount: number
  leftOutOwedAmount: string
  creditCards: CreditCardUsage[]
}

export const CREDIT_USAGE = `query {
  CreditUsage { reportingCurrencyCode unconvertedCurrencyCodes totalOwedAmount totalCreditLimitAmount usageShare
    leftOutCardCount leftOutOwedAmount
    creditCards { financeAccountId accountName accountMask institutionName currencyCode owedAmount creditLimitAmount
      creditLimitSource usageShare convertedOwedAmount convertedCreditLimitAmount } }
}`

// Everything about a finance transaction, the provider's own object too:
// the details dialog shows it all, and there is no query for one
// transaction to fetch it with when the dialog opens.
const TRANSACTION_FIELDS = `id financeAccountId providerTransactionId postedOn transactedAt amount currencyCode
  description merchantName providerCategoryPrimary providerCategoryDetailed isPending pendingProviderTransactionId
  providerMetadata spendingCategoryId categorizedBy categorizationConfidence
  duplicateOfTransactionId duplicateDecidedBy annotation annotatedBy receiptCount createdAt modifiedAt`

// FINANCE_TRANSACTIONS is a page of finance transactions by its offset,
// and how many there are on every page. The mirrored copies are left out
// unless isDuplicateIncluded, except when asked for by their counted copy
// or by id, which is how a transaction's details reach them.
export const FINANCE_TRANSACTIONS = `query ($from: String, $to: String, $financeAccountId: String, $text: String,
  $spendingCategoryId: String, $isUncategorized: Boolean, $duplicateOfTransactionId: String,
  $isDuplicateIncluded: Boolean, $financeTransactionIds: [String!], $limit: Int, $offset: Int) {
  FinanceTransactions(from: $from, to: $to, financeAccountId: $financeAccountId, text: $text,
    spendingCategoryId: $spendingCategoryId, isUncategorized: $isUncategorized,
    duplicateOfTransactionId: $duplicateOfTransactionId, isDuplicateIncluded: $isDuplicateIncluded,
    financeTransactionIds: $financeTransactionIds, limit: $limit, offset: $offset) {
    financeTransactions { ${TRANSACTION_FIELDS} }
    totalCount
    leftOutDuplicateCount
  }
}`

// FINANCE_TRANSACTION_IDS is the ids alone of a page of the finance
// transactions the filters match, read from where the last page ended,
// for choosing every one of them across pages.
export const FINANCE_TRANSACTION_IDS = `query ($from: String, $to: String, $financeAccountId: String, $text: String,
  $spendingCategoryId: String, $isUncategorized: Boolean, $isDuplicateIncluded: Boolean, $limit: Int, $after: String) {
  FinanceTransactions(from: $from, to: $to, financeAccountId: $financeAccountId, text: $text,
    spendingCategoryId: $spendingCategoryId, isUncategorized: $isUncategorized,
    isDuplicateIncluded: $isDuplicateIncluded, limit: $limit, after: $after) {
    financeTransactions { id }
    nextCursor
  }
}`

// The most finance transactions one read gives, which is what the ids of
// every one are read in pieces of.
export const MAXIMUM_LISTED_TRANSACTION_COUNT = 200

export const CATEGORIZE_TRANSACTION = `mutation ($financeTransactionId: String!, $spendingCategoryId: String,
  $shouldCreateSpendingRule: Boolean) {
  CategorizeTransaction(financeTransactionId: $financeTransactionId, spendingCategoryId: $spendingCategoryId,
    shouldCreateSpendingRule: $shouldCreateSpendingRule) {
    financeTransaction { ${TRANSACTION_FIELDS} }
    spendingRule { id matchText }
  }
}`

// CATEGORIZE_TRANSACTIONS gives several transactions one spending category
// as the person's choice, all or none, at most MAXIMUM_CATEGORIZED_TRANSACTION_COUNT
// at a time, and saves exactly the spending rules given: the ones
// PROPOSE_SPENDING_RULES proposed and the person confirmed.
export const CATEGORIZE_TRANSACTIONS = `mutation ($financeTransactionIds: [String!]!, $spendingCategoryId: String,
  $spendingRules: [ConfirmedSpendingRuleInput!]) {
  CategorizeTransactions(financeTransactionIds: $financeTransactionIds, spendingCategoryId: $spendingCategoryId,
    spendingRules: $spendingRules) {
    financeTransactions { ${TRANSACTION_FIELDS} }
    spendingRules { id matchText }
  }
}`

// PROPOSE_SPENDING_RULES is the spending rules to offer for a whole
// selection at once, at most MAXIMUM_PROPOSED_TRANSACTION_COUNT
// transactions, and what it left out.
export const PROPOSE_SPENDING_RULES = `query ($financeTransactionIds: [String!]!, $spendingCategoryId: String!) {
  ProposeSpendingRules(financeTransactionIds: $financeTransactionIds, spendingCategoryId: $spendingCategoryId) {
    spendingRuleProposals {
      matchText spendingCategoryId financeTransactionCount changedTransactionCount
      aheadOfSpendingRule { id matchText spendingCategoryId }
    }
    tooGenericMatchTextCount changingNumberMatchTextCount overLimitMatchTextCount
  }
}`

// The server's limit on one CATEGORIZE_TRANSACTIONS.
export const MAXIMUM_CATEGORIZED_TRANSACTION_COUNT = 500

// The server's limit on one PROPOSE_SPENDING_RULES, which saves nothing and
// so takes a whole selection.
export const MAXIMUM_PROPOSED_TRANSACTION_COUNT = 5000

// The most spending rules one PROPOSE_SPENDING_RULES offers.
export const MAXIMUM_SPENDING_RULE_PROPOSAL_COUNT = 50

export type SpendingRuleProposal = {
  matchText: string
  spendingCategoryId: string
  financeTransactionCount: number
  changedTransactionCount: number
  aheadOfSpendingRule?: { id: string; matchText: string; spendingCategoryId: string } | null
}

export type SpendingRuleProposals = {
  spendingRuleProposals: SpendingRuleProposal[]
  tooGenericMatchTextCount: number
  changingNumberMatchTextCount: number
  overLimitMatchTextCount: number
}

// A proposed spending rule as CATEGORIZE_TRANSACTIONS takes it back.
export type ConfirmedSpendingRule = { matchText: string; spendingCategoryId: string; aheadOfSpendingRuleId?: string }

export const COUNT_TRANSACTION = `mutation ($financeTransactionId: String!) {
  CountTransaction(financeTransactionId: $financeTransactionId) { ${TRANSACTION_FIELDS} }
}`

export const UNDO_COUNT_TRANSACTION = `mutation ($financeTransactionId: String!) {
  UndoCountTransaction(financeTransactionId: $financeTransactionId) { ${TRANSACTION_FIELDS} }
}`

// --- receipts and annotations ----------------------------------------------

// ANNOTATE_TRANSACTION writes the person's words on a finance transaction;
// empty takes them away.
export const ANNOTATE_TRANSACTION = `mutation ($financeTransactionId: String!, $annotation: String) {
  AnnotateTransaction(financeTransactionId: $financeTransactionId, annotation: $annotation) { ${TRANSACTION_FIELDS} }
}`

// One printed line of a receipt, as printed: a discount is negative, a
// tax is a line of its own carrying the mark it covers.
export type FinanceReceiptLine = {
  id: string
  lineNumber: number
  receiptLineKind: 'item' | 'discount' | 'tax' | 'fee' | 'tip'
  description: string
  quantity?: string | null
  quantityUnit?: string | null
  unitPriceAmount?: string | null
  lineAmount: string
  taxClassCode?: string | null
  discountedLineNumber?: number | null
  discountedLineId?: string | null
}

// How much of one charge a receipt explains, a positive decimal, and what
// matched them: the receipt matcher or the person.
export type FinanceReceiptMatch = {
  receiptId: string
  financeTransactionId: string
  matchedAmount: string
  receiptMatchSource: 'receipt_matcher' | 'person'
  matchConfidence?: string | null
  createdAt: string
}

// A merchant's record of one purchase. It was read from a message in the
// person's mailbox (mailboxItemId is where that message is now, empty when
// it is gone), a Gmail message, or an uploaded photo or file.
export type FinanceReceipt = {
  id: string
  receiptSourceKind: 'mail' | 'gmail_message' | 'attachment'
  mailId?: string | null
  gmailMessageId?: string | null
  agentAttachmentId?: string | null
  mailboxItemId?: string | null
  merchantName: string
  merchantReceiptNumber?: string | null
  purchasedOn?: string | null
  purchasedAt?: string | null
  currencyCode: string
  subtotalAmount?: string | null
  totalAmount: string
  paymentAccountMask?: string | null
  receiptCheckState: 'balanced' | 'unbalanced'
  checkDifferenceAmount: string
  // isFeeAfterSubtotal says the receipt prints its fees after the subtotal,
  // with the taxes and tips, rather than among the items it adds up.
  isFeeAfterSubtotal: boolean
  receiptLines: FinanceReceiptLine[]
  receiptMatches: FinanceReceiptMatch[]
}

const RECEIPT_FIELDS = `id receiptSourceKind mailId gmailMessageId agentAttachmentId mailboxItemId merchantName
  merchantReceiptNumber purchasedOn purchasedAt currencyCode subtotalAmount totalAmount paymentAccountMask
  receiptCheckState checkDifferenceAmount isFeeAfterSubtotal
  receiptLines { id lineNumber receiptLineKind description quantity quantityUnit unitPriceAmount lineAmount
    taxClassCode discountedLineNumber discountedLineId }
  receiptMatches { receiptId financeTransactionId matchedAmount receiptMatchSource matchConfidence createdAt }`

// FinanceReceiptPage is one page of receipts, newest purchase first and
// those that print no day last: the cursor for the next page (empty on
// the last) and how many match the filters on every page.
export type FinanceReceiptPage = {
  financeReceipts: FinanceReceipt[]
  nextCursor?: string | null
  totalCount: number
}

// FINANCE_RECEIPTS is one page of receipts: one by its id (receiptId, which is
// how a link from the agent's memory opens it), those matched to one finance
// transaction, purchased within a range of days, printing no day
// (isUndated, not with a range), matched to none, or holding words (text)
// in the merchant, the receipt number or a line. It pages like
// FinanceTransactions: limit (at most 200), offset, or after with the
// nextCursor of the page before.
export const FINANCE_RECEIPTS = `query ($receiptId: String, $financeTransactionId: String, $from: String, $to: String,
  $isUndated: Boolean, $isUnmatched: Boolean, $text: String, $limit: Int, $after: String, $offset: Int) {
  FinanceReceipts(receiptId: $receiptId, financeTransactionId: $financeTransactionId, from: $from, to: $to, isUndated: $isUndated,
    isUnmatched: $isUnmatched, text: $text, limit: $limit, after: $after, offset: $offset) {
    financeReceipts { ${RECEIPT_FIELDS} }
    nextCursor
    totalCount
  }
}`

// The most receipts one page holds (the server's own limit): what a
// transaction's details read of the receipts matched to it.
export const MAXIMUM_LISTED_RECEIPT_COUNT = 200

// A charge a receipt could explain, with what agrees between them.
export type ReceiptMatchCandidate = {
  financeTransactionId: string
  financeTransaction?: FinanceTransaction | null
  matchedAmount: string
  isExactAmount: boolean
  isSameAccount: boolean
  isMerchantNameShared: boolean
  dayDistanceCount: number
  isAutomatic: boolean
  matchConfidence?: string | null
}

export const PROPOSE_RECEIPT_MATCHES = `query ($receiptId: String!) {
  ProposeReceiptMatches(receiptId: $receiptId) {
    financeTransactionId matchedAmount isExactAmount isSameAccount isMerchantNameShared dayDistanceCount
    isAutomatic matchConfidence financeTransaction { ${TRANSACTION_FIELDS} }
  }
}`

export const MATCH_RECEIPT = `mutation ($receiptId: String!, $financeTransactionId: String!, $matchedAmount: String) {
  MatchReceipt(receiptId: $receiptId, financeTransactionId: $financeTransactionId, matchedAmount: $matchedAmount) {
    ${RECEIPT_FIELDS}
  }
}`

export const UNMATCH_RECEIPT = `mutation ($receiptId: String!, $financeTransactionId: String!) {
  UnmatchReceipt(receiptId: $receiptId, financeTransactionId: $financeTransactionId) { ${RECEIPT_FIELDS} }
}`

export const DELETE_RECEIPT = `mutation ($receiptId: String!) { DeleteReceipt(receiptId: $receiptId) }`

// READ_RECEIPT queues the receipt job to read an uploaded photo (or a
// message), matching what it reads to the finance transaction given.
export const READ_RECEIPT = `mutation ($agentAttachmentId: String, $mailboxItemId: String, $financeTransactionId: String) {
  ReadReceipt(agentAttachmentId: $agentAttachmentId, mailboxItemId: $mailboxItemId,
    financeTransactionId: $financeTransactionId) { agentJobId }
}`

// --- paystubs and W-2s -----------------------------------------------------

// One printed line of a paystub that has an amount: an earning, a tax with
// the wages it was figured on, or a deduction with the employer's part
// beside the employee's. Amounts are decimals, positive as printed.
export type FinancePaystubLine = {
  id: string
  lineNumber: number
  paystubLineKind: 'earning' | 'tax' | 'deduction' | 'reimbursement'
  description: string
  hours?: string | null
  rateAmount?: string | null
  currentAmount?: string | null
  yearToDateAmount?: string | null
  paystubTaxKind?: string | null
  taxJurisdictionCode?: string | null
  currentWagesAmount?: string | null
  yearToDateWagesAmount?: string | null
  paystubDeductionKind?: string | null
  employerCurrentAmount?: string | null
  employerYearToDateAmount?: string | null
}

// A paycheck's pay statement, read from an upload, and whether gross pay
// less its taxes and deductions comes to the take-home pay printed.
export type FinancePaystub = {
  id: string
  agentAttachmentId: string
  employerName: string
  employerTaxId?: string | null
  employeeName: string
  employeeTaxIdMask?: string | null
  payDate: string
  periodStartOn?: string | null
  periodEndOn?: string | null
  currencyCode: string
  grossAmount: string
  yearToDateGrossAmount?: string | null
  totalTaxAmount?: string | null
  totalDeductionAmount?: string | null
  netAmount: string
  paystubCheckState: 'balanced' | 'unbalanced'
  checkDifferenceAmount: string
  paystubLines: FinancePaystubLine[]
  createdAt: string
  modifiedAt: string
}

const PAYSTUB_FIELDS = `id agentAttachmentId employerName employerTaxId employeeName employeeTaxIdMask payDate
  periodStartOn periodEndOn currencyCode grossAmount yearToDateGrossAmount totalTaxAmount totalDeductionAmount
  netAmount paystubCheckState checkDifferenceAmount createdAt modifiedAt
  paystubLines { id lineNumber paystubLineKind description hours rateAmount currentAmount yearToDateAmount
    paystubTaxKind taxJurisdictionCode currentWagesAmount yearToDateWagesAmount paystubDeductionKind
    employerCurrentAmount employerYearToDateAmount }`

// FinancePaystubPage is one page of paystubs, the latest pay date first.
export type FinancePaystubPage = {
  financePaystubs: FinancePaystub[]
  hasMore: boolean
  totalCount: number
}

// FINANCE_PAYSTUBS is one page of paystubs: those paid in a tax year, or
// between two days. limit is at most MAXIMUM_LISTED_TAX_DOCUMENT_COUNT.
export const FINANCE_PAYSTUBS = `query ($taxYear: Int, $from: String, $to: String, $limit: Int, $offset: Int) {
  FinancePaystubs(taxYear: $taxYear, from: $from, to: $to, limit: $limit, offset: $offset) {
    financePaystubs { ${PAYSTUB_FIELDS} }
    hasMore
    totalCount
  }
}`

export const FINANCE_PAYSTUB = `query ($paystubId: String!) { FinancePaystub(paystubId: $paystubId) { ${PAYSTUB_FIELDS} } }`

// The most paystubs or tax forms one page holds (the server's own limit).
export const MAXIMUM_LISTED_TAX_DOCUMENT_COUNT = 200

// One box of a tax form: box 12's letter, a state's code in boxes 15 to
// 17, a locality in 18 to 20, box 14's label or box 13's checkbox is the
// qualifier; the box holds an amount, a text or a mark.
export type FinanceTaxFormEntry = {
  id: string
  entryNumber: number
  boxCode: string
  boxQualifier?: string | null
  amount?: string | null
  textValue?: string | null
  isChecked: boolean
}

export type FinanceTaxForm = {
  id: string
  agentAttachmentId: string
  taxFormKind: 'w2' | '1099_int' | '1099_div' | '1099_b' | '1098'
  taxYear: number
  isCorrected: boolean
  payerName: string
  payerTaxId?: string | null
  recipientName: string
  recipientTaxIdMask?: string | null
  taxFormEntries: FinanceTaxFormEntry[]
  createdAt: string
  modifiedAt: string
}

// taxFormKindName is a form's kind as it is titled: W-2, 1099-INT.
export function taxFormKindName(taxFormKind: string): string {
  return TAX_FORM_KIND_NAMES[taxFormKind] ?? taxFormKind
}

const TAX_FORM_KIND_NAMES: Record<string, string> = {
  w2: 'W-2',
  '1099_int': '1099-INT',
  '1099_div': '1099-DIV',
  '1099_b': '1099-B',
  '1098': '1098',
}

// One of a tax form's checks of itself: Social Security tax against its
// wages, Medicare tax against its wages, the wage base.
export type TaxFormFinding = {
  taxFormFindingCode: string
  isAgreeing: boolean
  expectedAmount: string
  printedAmount: string
  findingText: string
}

// A tax form with what its checks of itself found.
export type TaxFormView = {
  financeTaxForm: FinanceTaxForm
  taxFormFindings: TaxFormFinding[]
}

const TAX_FORM_VIEW_FIELDS = `financeTaxForm { id agentAttachmentId taxFormKind taxYear isCorrected payerName payerTaxId
    recipientName recipientTaxIdMask createdAt modifiedAt
    taxFormEntries { id entryNumber boxCode boxQualifier amount textValue isChecked } }
  taxFormFindings { taxFormFindingCode isAgreeing expectedAmount printedAmount findingText }`

export type TaxFormPage = {
  taxForms: TaxFormView[]
  hasMore: boolean
  totalCount: number
}

export const FINANCE_TAX_FORMS = `query ($taxYear: Int, $limit: Int, $offset: Int) {
  FinanceTaxForms(taxYear: $taxYear, limit: $limit, offset: $offset) {
    taxForms { ${TAX_FORM_VIEW_FIELDS} }
    hasMore
    totalCount
  }
}`

export const FINANCE_TAX_FORM = `query ($taxFormId: String!) { FinanceTaxForm(taxFormId: $taxFormId) { ${TAX_FORM_VIEW_FIELDS} } }`

// One state's wages and income tax withheld.
export type TaxYearStateFigures = {
  stateCode: string
  stateWagesAmount: string
  stateIncomeTaxAmount: string
}

// A year's wages and withholding as a W-2 names them, in dollars.
export type TaxYearFigures = {
  wagesAmount: string
  federalIncomeTaxAmount: string
  socialSecurityWagesAmount: string
  socialSecurityTaxAmount: string
  medicareWagesAmount: string
  medicareTaxAmount: string
  dependentCareAmount: string
  retirementTraditionalAmount: string
  retirementRothAmount: string
  hsaAmount: string
  healthCoverageAmount: string
  localIncomeTaxAmount: string
  taxYearStateFigures: TaxYearStateFigures[]
}

// One W-2 box beside the paystubs' figure for it.
export type TaxYearComparison = {
  boxCode: string
  boxQualifier?: string | null
  boxLabel: string
  w2Amount: string
  paystubAmount: string
  differenceAmount: string
  isMatching: boolean
}

// One person's work for one employer in the year: the W-2's figures, or
// the latest paystub's year to date with a projection to December 31.
export type TaxYearEmployment = {
  employeeName: string
  employerName: string
  employerTaxId?: string | null
  taxYearFigureSource: 'w2' | 'paystubs'
  taxFormId?: string | null
  latestPayDate?: string | null
  paystubCount: number
  payCadenceDayCount?: number | null
  isPaystubYearComplete: boolean
  remainingPayCount: number
  // The projection stops retirement contributions at the year's limit.
  isRetirementDeferralCapped: boolean
  figures: TaxYearFigures
  paystubFigures?: TaxYearFigures | null
  projectedFigures?: TaxYearFigures | null
  taxYearComparisons: TaxYearComparison[]
}

export type TaxYearPerson = {
  employeeName: string
  excessSocialSecurityTaxAmount: string
  figures: TaxYearFigures
  projectedFigures?: TaxYearFigures | null
}

// One thing worth knowing about the year, in a sentence, and the paystubs
// it is about.
export type TaxYearFinding = {
  taxYearFindingCode: string
  employeeName: string
  employerName?: string | null
  findingText: string
  paystubIds: string[]
}

export type TaxFilingStatus = 'single' | 'married_filing_jointly' | 'married_filing_separately' | 'head_of_household'

export const TAX_FILING_STATUSES: TaxFilingStatus[] = [
  'single',
  'married_filing_jointly',
  'married_filing_separately',
  'head_of_household',
]

// The year's tax on its wages beside what was withheld, the household's,
// to December 31 when the year is projected. paid, upcoming withheld,
// owing and remaining add up to pay; a refund is inside what was withheld.
export type TaxYearEstimate = {
  taxFilingStatus: TaxFilingStatus
  // The person has not said how they file, and this one is assumed.
  isTaxFilingStatusAssumed: boolean
  isProjected: boolean
  payAmount: string
  // Interest, ordinary dividends and the capital result from 1099s; pay
  // and it together are the ring's whole.
  investmentIncomeAmount: string
  incomeAmount: string
  adjustedGrossIncomeAmount: string
  // Qualified dividends and net long-term gain, and their tax at 0%, 15%
  // or 20%, part of the federal income tax.
  preferentialIncomeAmount: string
  preferentialIncomeTaxAmount: string
  capitalLossDeductionAmount: string
  foreignTaxCreditAmount: string
  netInvestmentIncomeTaxAmount: string
  // Investment income counted from the accounts or the gains given, until
  // the 1099s come.
  isInvestmentIncomePreviewed: boolean
  otherIncomeAmount: string
  // The deduction taken, the larger of the standard and the itemized.
  deductionAmount: string
  isItemized: boolean
  itemizedDeductionAmount: string
  mortgageInterestAmount: string
  stateAndLocalTaxDeductionAmount: string
  charitableContributionAmount: string
  childTaxCreditAmount: string
  dependentCareCreditAmount: string
  standardDeductionAmount: string
  taxableIncomeAmount: string
  federalIncomeTaxAmount: string
  socialSecurityTaxAmount: string
  medicareTaxAmount: string
  stateIncomeTaxAmount: string
  localIncomeTaxAmount: string
  totalTaxAmount: string
  paidTaxAmount: string
  upcomingWithheldTaxAmount: string
  owingTaxAmount: string
  refundAmount: string
  remainingIncomeAmount: string
}

export type TaxYearSummary = {
  taxYear: number
  socialSecurityWageBaseAmount?: string | null
  retirementDeferralLimitAmount?: string | null
  isYearOver: boolean
  paystubCount: number
  taxFormCount: number
  figures: TaxYearFigures
  projectedFigures?: TaxYearFigures | null
  taxYearEmployments: TaxYearEmployment[]
  taxYearPeople: TaxYearPerson[]
  taxYearFindings: TaxYearFinding[]
  taxYearEstimate?: TaxYearEstimate | null
  taxYearInvestment?: TaxYearInvestment | null
  taxYearInvestmentPreview?: TaxYearInvestmentPreview | null
  taxYearSetting?: TaxYearSetting | null
}

// The year's interest and dividends as the linked accounts were paid them,
// projected to December 31; counted where no 1099 of the kind is read.
export type TaxYearInvestmentPreview = {
  interestAmount: string
  dividendsAmount: string
  projectedInterestAmount: string
  projectedDividendsAmount: string
  isInterestCounted: boolean
  isDividendsCounted: boolean
  taxAdvantagedAmount: string
  taxYearAccountIncomes: {
    financeAccountId: string
    accountName: string
    incomeKind: 'interest' | 'dividend'
    amount: string
    isTaxAdvantaged: boolean
  }[]
}

// What a year's estimate takes that no document says.
export type TaxYearSetting = {
  taxYear: number
  childCount: number
  otherDependentCount: number
  dependentCareExpenseAmount: string
  otherIncomeAmount: string
  charitableContributionAmount: string
  propertyTaxAmount: string
  stateIncomeTaxPaidAmount: string
  estimatedShortTermGainAmount?: string | null
  estimatedLongTermGainAmount?: string | null
  estimatedGainNote: string
  modifiedAt?: string | null
}

const TAX_YEAR_SETTING_FIELDS = `taxYear childCount otherDependentCount dependentCareExpenseAmount otherIncomeAmount
  charitableContributionAmount propertyTaxAmount stateIncomeTaxPaidAmount estimatedShortTermGainAmount
  estimatedLongTermGainAmount estimatedGainNote modifiedAt`

// SET_TAX_YEAR_SETTING changes a year's settings; what is left out stays.
export const SET_TAX_YEAR_SETTING = `mutation ($taxYear: Int!, $childCount: Int, $otherDependentCount: Int,
  $dependentCareExpenseAmount: String, $otherIncomeAmount: String, $charitableContributionAmount: String,
  $propertyTaxAmount: String, $stateIncomeTaxPaidAmount: String, $estimatedShortTermGainAmount: String,
  $estimatedLongTermGainAmount: String, $estimatedGainNote: String, $isEstimatedGainCleared: Boolean) {
  SetTaxYearSetting(taxYear: $taxYear, childCount: $childCount, otherDependentCount: $otherDependentCount,
    dependentCareExpenseAmount: $dependentCareExpenseAmount, otherIncomeAmount: $otherIncomeAmount,
    charitableContributionAmount: $charitableContributionAmount, propertyTaxAmount: $propertyTaxAmount,
    stateIncomeTaxPaidAmount: $stateIncomeTaxPaidAmount, estimatedShortTermGainAmount: $estimatedShortTermGainAmount,
    estimatedLongTermGainAmount: $estimatedLongTermGainAmount, estimatedGainNote: $estimatedGainNote,
    isEstimatedGainCleared: $isEstimatedGainCleared) { ${TAX_YEAR_SETTING_FIELDS} }
}`

// The year's investment income from its 1099s, the household's.
export type TaxYearInvestment = {
  interestAmount: string
  taxExemptInterestAmount: string
  ordinaryDividendsAmount: string
  qualifiedDividendsAmount: string
  capitalGainDistributionsAmount: string
  shortTermGainAmount: string
  longTermGainAmount: string
  federalIncomeTaxWithheldAmount: string
  foreignTaxPaidAmount: string
  isCostBasisMissing: boolean
  taxFormIds: string[]
}

const TAX_YEAR_FIGURES_FIELDS = `wagesAmount federalIncomeTaxAmount socialSecurityWagesAmount socialSecurityTaxAmount
  medicareWagesAmount medicareTaxAmount dependentCareAmount retirementTraditionalAmount retirementRothAmount hsaAmount
  healthCoverageAmount localIncomeTaxAmount taxYearStateFigures { stateCode stateWagesAmount stateIncomeTaxAmount }`

export const TAX_YEAR = `query ($taxYear: Int!) {
  TaxYear(taxYear: $taxYear) {
    taxYear socialSecurityWageBaseAmount retirementDeferralLimitAmount isYearOver paystubCount taxFormCount
    figures { ${TAX_YEAR_FIGURES_FIELDS} } projectedFigures { ${TAX_YEAR_FIGURES_FIELDS} }
    taxYearEmployments { employeeName employerName employerTaxId taxYearFigureSource taxFormId latestPayDate
      paystubCount payCadenceDayCount isPaystubYearComplete remainingPayCount isRetirementDeferralCapped
      figures { ${TAX_YEAR_FIGURES_FIELDS} } paystubFigures { ${TAX_YEAR_FIGURES_FIELDS} } projectedFigures { ${TAX_YEAR_FIGURES_FIELDS} }
      taxYearComparisons { boxCode boxQualifier boxLabel w2Amount paystubAmount differenceAmount isMatching } }
    taxYearPeople { employeeName excessSocialSecurityTaxAmount figures { ${TAX_YEAR_FIGURES_FIELDS} }
      projectedFigures { ${TAX_YEAR_FIGURES_FIELDS} } }
    taxYearFindings { taxYearFindingCode employeeName employerName findingText paystubIds }
    taxYearInvestmentPreview { interestAmount dividendsAmount projectedInterestAmount projectedDividendsAmount
      isInterestCounted isDividendsCounted taxAdvantagedAmount
      taxYearAccountIncomes { financeAccountId accountName incomeKind amount isTaxAdvantaged } }
    taxYearSetting { ${TAX_YEAR_SETTING_FIELDS} }
    taxYearInvestment { interestAmount taxExemptInterestAmount ordinaryDividendsAmount qualifiedDividendsAmount
      capitalGainDistributionsAmount shortTermGainAmount longTermGainAmount federalIncomeTaxWithheldAmount
      foreignTaxPaidAmount isCostBasisMissing taxFormIds }
    taxYearEstimate { taxFilingStatus isTaxFilingStatusAssumed isProjected payAmount investmentIncomeAmount incomeAmount
      adjustedGrossIncomeAmount preferentialIncomeAmount preferentialIncomeTaxAmount capitalLossDeductionAmount
      foreignTaxCreditAmount netInvestmentIncomeTaxAmount isInvestmentIncomePreviewed otherIncomeAmount deductionAmount
      isItemized itemizedDeductionAmount mortgageInterestAmount stateAndLocalTaxDeductionAmount
      charitableContributionAmount childTaxCreditAmount dependentCareCreditAmount standardDeductionAmount taxableIncomeAmount
      federalIncomeTaxAmount socialSecurityTaxAmount medicareTaxAmount stateIncomeTaxAmount localIncomeTaxAmount
      totalTaxAmount paidTaxAmount upcomingWithheldTaxAmount owingTaxAmount refundAmount remainingIncomeAmount }
  }
}`

// The address paystubs and W-2s are mailed to, empty without a mailbox
// address, and whether the server reads PDFs.
export type TaxDocumentAddress = {
  taxDocumentAddress: string
  canReadPdfs: boolean
}

export const TAX_DOCUMENT_ADDRESS = `query { TaxDocumentAddress { taxDocumentAddress canReadPdfs } }`

export const REGENERATE_TAX_DOCUMENT_ADDRESS = `mutation { RegenerateTaxDocumentAddress { taxDocumentAddress canReadPdfs } }`

// SET_TAX_FILING_STATUS keeps how the person files, which the estimate
// works the federal tax out for; empty clears it.
export const SET_TAX_FILING_STATUS = `mutation ($taxFilingStatus: String!) { SetTaxFilingStatus(taxFilingStatus: $taxFilingStatus) }`

// READ_TAX_DOCUMENT queues the tax document job to read an upload, or each
// PDF and picture a message in the mailbox carries, as a paystub or a W-2.
export const READ_TAX_DOCUMENT = `mutation ($agentAttachmentId: String, $mailboxItemId: String) {
  ReadTaxDocument(agentAttachmentId: $agentAttachmentId, mailboxItemId: $mailboxItemId) { agentAttachmentIds agentJobIds }
}`

export type TaxDocumentReading = { agentAttachmentIds: string[]; agentJobIds: string[] }

export const DELETE_PAYSTUB = `mutation ($paystubId: String!) { DeletePaystub(paystubId: $paystubId) }`

export const DELETE_TAX_FORM = `mutation ($taxFormId: String!) { DeleteTaxForm(taxFormId: $taxFormId) }`

// The query string that marks an upload as a tax document, so the server
// keeps none of its text (api.AgentAttachmentTaxDocumentParameter).
export const TAX_DOCUMENT_UPLOAD_PATH = `${AGENT_ATTACHMENTS_PATH}?isTaxDocument=true`

// --- spending --------------------------------------------------------------

export const SPENDING_SUMMARY = `query ($from: String, $to: String, $groupBy: String, $financeAccountId: String) {
  FinanceSpendingSummary(from: $from, to: $to, groupBy: $groupBy, financeAccountId: $financeAccountId) {
    groupBy
    spendingSummaryRows { groupKey groupLabel currencyCode moneyOut moneyIn financeTransactionCount }
    currencyTotals { currencyCode moneyOut moneyIn financeTransactionCount }
    reportingCurrencyCode convertedMoneyOut convertedMoneyIn unconvertedCurrencyCodes
    convertedSpendingSummaryRows { groupKey groupLabel moneyOut moneyIn }
  }
}`

export const SPENDING_BY_DAY = `query ($month: String, $compareMonth: String) {
  SpendingByDay(month: $month, compareMonth: $compareMonth) {
    month compareMonth reportingCurrencyCode unconvertedCurrencyCodes
    monthDays { spentOn spendingAmount cumulativeSpendingAmount }
    compareMonthDays { spentOn spendingAmount cumulativeSpendingAmount }
  }
}`

export const BUDGET_STATUS = `query ($month: String, $year: String) {
  BudgetStatus(month: $month, year: $year) { month asOf dayOfMonth daysInMonth year monthsElapsedCount dayOfYear daysInYear
    spendingCategories { spendingCategoryId spendingCategoryName budgetAmount currencyCode budgetToDateAmount
      budgetedMonthCount firstBudgetedMonth lastBudgetedMonth spendingAmount
      spendingBySameDayLastMonthAmount fixedChargesDueAmount projectedAmount budgetPace
      expectedRepeatCharges { merchantName expectedAmount currencyCode }
      unconvertedSpending { currencyCode amount } }
    incomeCategories { spendingCategoryId spendingCategoryName budgetAmount currencyCode budgetedMonthCount
      firstBudgetedMonth lastBudgetedMonth incomeAmount incomeBySameDayLastMonthAmount expectedByTodayAmount projectedAmount incomePace
      unconvertedIncome { currencyCode amount } } }
}`

export const SAVING_SUMMARY = `query ($month: String, $year: String) {
  SavingSummary(month: $month, year: $year) { month asOf dayOfMonth daysInMonth year monthsElapsedCount dayOfYear
    daysInYear budgetedMonths budgetedMonthCount budgetedMonthsElapsedCount reportingCurrencyCode incomeBudgetCount
    spendingBudgetCount expectedIncomeAmount expectedSpendingAmount expectedSavingAmount incomeAmount spendingAmount
    savingAmount projectedIncomeAmount projectedSpendingAmount projectedSavingAmount savingDifferenceAmount savingPace
    unconvertedCurrencyCodes }
}`

export const CASH_FLOW = `query ($fromMonth: String, $toMonth: String) {
  CashFlow(fromMonth: $fromMonth, toMonth: $toMonth) { fromMonth toMonth reportingCurrencyCode unconvertedCurrencyCodes
    cashFlowMonths { cashFlowMonth incomeAmount spendingAmount netAmount } }
}`

// --- budgets, spending categories and spending rules ------------------------

export const SPENDING_CATEGORIES = `query {
  SpendingCategories { id spendingCategoryName parentSpendingCategoryId isIncome isHidden isTransfer isOther }
}`

export const CREATE_SPENDING_CATEGORY = `mutation ($spendingCategoryName: String!, $parentSpendingCategoryId: String,
  $isIncome: Boolean, $isHidden: Boolean) {
  CreateSpendingCategory(spendingCategoryName: $spendingCategoryName, parentSpendingCategoryId: $parentSpendingCategoryId,
    isIncome: $isIncome, isHidden: $isHidden) { id }
}`

export const UPDATE_SPENDING_CATEGORY = `mutation ($spendingCategoryId: String!, $spendingCategoryName: String,
  $parentSpendingCategoryId: String, $isIncome: Boolean, $isHidden: Boolean) {
  UpdateSpendingCategory(spendingCategoryId: $spendingCategoryId, spendingCategoryName: $spendingCategoryName,
    parentSpendingCategoryId: $parentSpendingCategoryId, isIncome: $isIncome, isHidden: $isHidden) { id }
}`

export const DELETE_SPENDING_CATEGORY = `mutation ($spendingCategoryId: String!) {
  DeleteSpendingCategory(spendingCategoryId: $spendingCategoryId)
}`

export const SPENDING_RULES = `query {
  SpendingRules { id matchText financeAccountId minimumAmount maximumAmount spendingCategoryId rulePriority }
}`

export const CREATE_SPENDING_RULE = `mutation ($matchText: String!, $financeAccountId: String, $minimumAmount: String,
  $maximumAmount: String, $spendingCategoryId: String!, $rulePriority: Int) {
  CreateSpendingRule(matchText: $matchText, financeAccountId: $financeAccountId, minimumAmount: $minimumAmount,
    maximumAmount: $maximumAmount, spendingCategoryId: $spendingCategoryId, rulePriority: $rulePriority) { id }
}`

export const UPDATE_SPENDING_RULE = `mutation ($spendingRuleId: String!, $matchText: String, $financeAccountId: String,
  $minimumAmount: String, $maximumAmount: String, $spendingCategoryId: String, $rulePriority: Int) {
  UpdateSpendingRule(spendingRuleId: $spendingRuleId, matchText: $matchText, financeAccountId: $financeAccountId,
    minimumAmount: $minimumAmount, maximumAmount: $maximumAmount, spendingCategoryId: $spendingCategoryId,
    rulePriority: $rulePriority) { id }
}`

export const DELETE_SPENDING_RULE = `mutation ($spendingRuleId: String!) { DeleteSpendingRule(spendingRuleId: $spendingRuleId) }`

export const BUDGETS = `query { Budgets { id spendingCategoryId monthlyAmount currencyCode effectiveFrom } }`

export const SET_BUDGET = `mutation ($spendingCategoryId: String!, $monthlyAmount: String!, $currencyCode: String,
  $effectiveFrom: String) {
  SetBudget(spendingCategoryId: $spendingCategoryId, monthlyAmount: $monthlyAmount, currencyCode: $currencyCode,
    effectiveFrom: $effectiveFrom) { id }
}`

// --- net worth -------------------------------------------------------------

const VALUATION_FIELDS = `id assetId valuedOn value currencyCode valuationSource estimateLow estimateHigh valuationNote
  evidenceUrls heldQuantity unitPrice costBasis`

const SECURITY_FIELDS = `id tickerSymbol securityName securityKind currencyCode closePrice closePriceOn`

const ASSET_FIELDS = `id assetName assetKind isLiability currencyCode financeAccountId financeSecurityId
  financeSecurity { ${SECURITY_FIELDS} } valuationSource estimateDescription isEstimateAllowed closedOn`

export const NET_WORTH = `query ($from: String, $to: String) {
  NetWorth(from: $from, to: $to) { from to reportingCurrencyCode unconvertedCurrencyCodes
    convertedNetWorthPoints { netWorthOn netWorthAmount } }
}`

export const ASSETS = `query { Assets { ${ASSET_FIELDS} latestValuation { ${VALUATION_FIELDS} } } }`

export const ASSET_HISTORY = `query ($assetId: String!) {
  AssetHistory(assetId: $assetId) { asset { ${ASSET_FIELDS} } assetValuations { ${VALUATION_FIELDS} } }
}`

// An asset is made with its first value, when one is given, in the same
// operation: the value is recorded with the asset's valuation source.
export const CREATE_ASSET = `mutation ($assetName: String!, $assetKind: String!, $currencyCode: String!,
  $valuationSource: String, $estimateDescription: String, $isEstimateAllowed: Boolean, $value: String,
  $valuedOn: String) {
  CreateAsset(assetName: $assetName, assetKind: $assetKind, currencyCode: $currencyCode,
    valuationSource: $valuationSource, estimateDescription: $estimateDescription,
    isEstimateAllowed: $isEstimateAllowed, value: $value, valuedOn: $valuedOn) { id }
}`

export const UPDATE_ASSET = `mutation ($assetId: String!, $assetName: String, $assetKind: String, $currencyCode: String,
  $valuationSource: String, $estimateDescription: String, $isEstimateAllowed: Boolean) {
  UpdateAsset(assetId: $assetId, assetName: $assetName, assetKind: $assetKind, currencyCode: $currencyCode,
    valuationSource: $valuationSource, estimateDescription: $estimateDescription,
    isEstimateAllowed: $isEstimateAllowed) { id }
}`

export const CLOSE_ASSET = `mutation ($assetId: String!, $closedOn: String, $shouldReopen: Boolean) {
  CloseAsset(assetId: $assetId, closedOn: $closedOn, shouldReopen: $shouldReopen) { id }
}`

export const DELETE_ASSET = `mutation ($assetId: String!) { DeleteAsset(assetId: $assetId) }`

export const RECORD_VALUATION = `mutation ($assetId: String!, $value: String!, $valuedOn: String, $valuationNote: String) {
  RecordValuation(assetId: $assetId, value: $value, valuedOn: $valuedOn, valuationNote: $valuationNote) { id }
}`

export const DELETE_VALUATION = `mutation ($valuationId: String!) { DeleteValuation(valuationId: $valuationId) }`

// --- trades ----------------------------------------------------------------

const TRADE_FIELDS = `id financeAccountId financeSecurityId financeSecurity { ${SECURITY_FIELDS} } providerTradeId tradedOn
  tradeKind tradeSubkind tradedQuantity unitPrice tradeAmount feeAmount currencyCode description`

export const FINANCE_TRADES = `query ($from: String, $to: String, $financeAccountId: String, $financeSecurityId: String,
  $limit: Int, $offset: Int) {
  FinanceTrades(from: $from, to: $to, financeAccountId: $financeAccountId, financeSecurityId: $financeSecurityId,
    limit: $limit, offset: $offset) {
    financeTrades { ${TRADE_FIELDS} }
    totalCount
  }
}`

// --- savings targets -------------------------------------------------------

export const SAVINGS_TARGETS = `query {
  SavingsTargets {
    savingsTarget { id savingsTargetName targetAmount currencyCode targetOn targetMeasure startingAmount startedOn
      closedOn assetIds financeAccountIds }
    savingsTargetProgress { savedAmount remainingAmount monthsLeftCount requiredMonthlyAmount isBehind
      unconvertedCurrencyCodes }
  }
}`

export const CREATE_SAVINGS_TARGET = `mutation ($savingsTargetName: String!, $targetAmount: String!, $currencyCode: String,
  $targetOn: String!, $targetMeasure: String, $startingAmount: String, $startedOn: String, $assetIds: [String!],
  $financeAccountIds: [String!]) {
  CreateSavingsTarget(savingsTargetName: $savingsTargetName, targetAmount: $targetAmount, currencyCode: $currencyCode,
    targetOn: $targetOn, targetMeasure: $targetMeasure, startingAmount: $startingAmount, startedOn: $startedOn,
    assetIds: $assetIds, financeAccountIds: $financeAccountIds) { savingsTarget { id } }
}`

export const UPDATE_SAVINGS_TARGET = `mutation ($savingsTargetId: String!, $savingsTargetName: String,
  $targetAmount: String, $targetOn: String, $targetMeasure: String, $startingAmount: String, $assetIds: [String!],
  $financeAccountIds: [String!]) {
  UpdateSavingsTarget(savingsTargetId: $savingsTargetId, savingsTargetName: $savingsTargetName,
    targetAmount: $targetAmount, targetOn: $targetOn, targetMeasure: $targetMeasure, startingAmount: $startingAmount,
    assetIds: $assetIds, financeAccountIds: $financeAccountIds) {
    savingsTarget { id } }
}`

export const CLOSE_SAVINGS_TARGET = `mutation ($savingsTargetId: String!, $shouldReopen: Boolean) {
  CloseSavingsTarget(savingsTargetId: $savingsTargetId, shouldReopen: $shouldReopen) { savingsTarget { id } }
}`

// --- settings --------------------------------------------------------------

// The currency totals are shown in: the person's choice, or when they made
// none the currency of their first finance account, else of their first
// asset. Empty only when there is nothing to take one from.
export const REPORTING_CURRENCY = `query { ReportingCurrency { reportingCurrencyCode isChosen } }`

export type ReportingCurrencyAnswer = { ReportingCurrency: { reportingCurrencyCode: string; isChosen: boolean } }

// The person's own time zone, from their agent: a month on the Finance page
// is the person's month, whatever zone the browser is in.
export const PERSON_ZONE = `query { ReadAgent { timezone } }`

export type PersonZoneAnswer = { ReadAgent: { timezone?: string | null } | null }

// An empty currency code clears the choice.
export const SET_REPORTING_CURRENCY = `mutation ($currencyCode: String!) { SetReportingCurrency(currencyCode: $currencyCode) }`

export const CONVERT_CURRENCY = `query ($amount: String!, $fromCurrencyCode: String!, $toCurrencyCode: String!, $rateOn: String) {
  ConvertCurrency(amount: $amount, fromCurrencyCode: $fromCurrencyCode, toCurrencyCode: $toCurrencyCode, rateOn: $rateOn) {
    amount fromCurrencyCode convertedAmount toCurrencyCode rate rateOn rateSource }
}`

// --- helpers ---------------------------------------------------------------

// amountOf turns a decimal string into a number for drawing and
// formatting. Nothing, or something that is not a number, is zero.
export function amountOf(decimal?: string | null): number {
  if (decimal === undefined || decimal === null || decimal === '') return 0
  const parsed = Number(decimal)
  return Number.isFinite(parsed) ? parsed : 0
}

// hasAmount says a decimal string holds a value at all: a balance the
// provider did not report is not a balance of zero.
export function hasAmount(decimal?: string | null): boolean {
  return decimal !== undefined && decimal !== null && decimal !== '' && Number.isFinite(Number(decimal))
}

// isHolding says an asset is a holding: one a finance account values for
// one security, with a quantity and a price on each day.
export function isHolding(asset: Pick<Asset, 'financeSecurityId'>): boolean {
  return Boolean(asset.financeSecurityId)
}

// formatQuantity is a number of shares or units the way a person reads
// one: grouped, and to four places, since the eight the server keeps are
// noise on a share count. Under one unit, as a fraction of a coin often
// is, it keeps all eight so the quantity does not read as zero. Nothing,
// or something that is not a number, is a dash.
export function formatQuantity(decimal?: string | null, locale?: string): string {
  if (!hasAmount(decimal)) return '—'
  const quantity = Number(decimal)
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: 0,
    maximumFractionDigits: quantity !== 0 && Math.abs(quantity) < 1 ? 8 : 4,
  }).format(quantity)
}

// isDecimal says what somebody typed is an amount the server will take.
export function isDecimal(typed: string): boolean {
  return /^-?\d+(\.\d{1,4})?$/.test(typed.trim())
}

// The zone the Finance page's days and months are in: the person's own,
// which their agent keeps, set by the page once it has read it. Empty until
// then, which is the browser's zone. The server answers "this month" in the
// person's zone too, so a default range drawn in the browser's would be a
// different month for somebody travelling.
let personZone = ''

export function setPersonZone(zone: string) {
  personZone = zone
}

// isoDay is a calendar date as the server writes it, from its parts as
// they stand; for calendar arithmetic, not for "now".
export function isoDay(day: Date): string {
  const month = String(day.getMonth() + 1).padStart(2, '0')
  const date = String(day.getDate()).padStart(2, '0')
  return `${day.getFullYear()}-${month}-${date}`
}

export function isoMonth(day: Date): string {
  return isoDay(day).slice(0, 7)
}

// personToday is today in the person's zone, 2006-01-02.
export function personToday(): string {
  if (personZone) {
    try {
      // The Canadian English form is the one written year first.
      return new Intl.DateTimeFormat('en-CA', {
        timeZone: personZone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
      }).format(new Date())
    } catch {
      // A zone the browser does not know: the browser's own.
    }
  }
  return isoDay(new Date())
}

// personMonth is this month in the person's zone, 2006-01.
export function personMonth(): string {
  return personToday().slice(0, 7)
}

// daysBefore is the day a number of days before another, both 2006-01-02.
export function daysBefore(day: string, count: number): string {
  const [year, month, date] = day.split('-').map(Number)
  return isoDay(new Date(year, month - 1, date - count))
}

// monthBefore is the month a number of months before another, 2006-01.
export function monthBefore(month: string, count: number): string {
  const [year, number] = month.split('-').map(Number)
  return isoMonth(new Date(year, number - 1 - count, 1))
}

export function monthLabel(month: string, style: 'short' | 'long' = 'short'): string {
  const day = new Date(`${month.slice(0, 7)}-01T00:00:00`)
  if (Number.isNaN(day.getTime())) return month
  return day.toLocaleDateString(undefined, style === 'short' ? { month: 'short' } : { month: 'long', year: 'numeric' })
}

export function formatDay(day?: string | null): string {
  if (!day) return '—'
  const parsed = new Date(`${day.slice(0, 10)}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) return day
  return parsed.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
}

// The currencies offered where one is chosen: the ones the European
// Central Bank publishes a rate for, which are the ones that convert.
// Anything else can still be typed.
export const CURRENCY_CODES = [
  'USD',
  'EUR',
  'JPY',
  'GBP',
  'CNY',
  'CAD',
  'AUD',
  'CHF',
  'HKD',
  'SGD',
  'NZD',
  'SEK',
  'NOK',
  'DKK',
  'KRW',
  'INR',
  'BRL',
  'MXN',
  'ZAR',
  'PLN',
  'CZK',
  'HUF',
  'RON',
  'BGN',
  'ISK',
  'TRY',
  'ILS',
  'IDR',
  'MYR',
  'PHP',
  'THB',
]
