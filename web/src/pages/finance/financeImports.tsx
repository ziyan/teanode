import { useCallback, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { graphql, openAgentConversation } from '../../api'
import { ErrorMessage, Tag } from '../../components/common'
import { Column, DataTable, Range } from '../../components/dataTable'
import { ChatIcon, DocumentIcon, ExternalIcon, MailIcon, ReceiptIcon, RefreshIcon } from '../../components/icons'
import { ZoomablePicture } from '../../components/lightbox'
import { usePageInAddress } from '../../components/pager'
import { RelativeTime } from '../../components/relativeTime'
import { SettingsSection } from '../../components/settingsList'
import { useToast } from '../../components/toast'
import { Tooltip } from '../../components/tooltip'
import { useQuery } from '../../components/useQuery'
import { Key, useTranslation } from '../../i18n/i18n'
import {
  AGENT_ATTACHMENTS_PATH,
  FINANCE_IMPORTS,
  FinanceImport,
  FinanceImportPage,
  READ_STATEMENT,
  READ_TAX_DOCUMENT,
} from './financeApi'
import { transactionsPath } from './financeFilters'

// FinanceImportPhase is how an import stands, as the iPhone and Android apps
// say it: a job that finished but imported nothing is a problem to look
// into, even though the job itself did not fail.
export type FinanceImportPhase = 'waiting' | 'reading' | 'imported' | 'nothingImported' | 'failed' | 'cancelled'

export function financeImportPhase(financeImport: FinanceImport): FinanceImportPhase {
  switch (financeImport.agentJobStatus) {
    case 'running':
      return 'reading'
    case 'done':
      // The server says whether it made anything, for every shape of
      // outcome the same way.
      return financeImport.isNothingImported ? 'nothingImported' : 'imported'
    case 'dead':
      return 'failed'
    case 'cancelled':
      return 'cancelled'
    default:
      return 'waiting'
  }
}

// The reason the server gives, without the file's name or the words its
// status already says: "Imported nothing: it shows no account number" is
// "It shows no account number" beside a status of Imported nothing.
export function financeImportReason(financeImport: FinanceImport): string {
  return financeImport.outcomeReason?.trim() || financeImport.outcomeText.trim()
}

// Where a row opens what its job created: the receipt (the receipts list
// opens its dialog, with the others of the job listed beside it), else the
// year of its tax form, else the transactions of the account it imported
// into. Empty when it created none of those, and the row is not openable.
export function financeImportDestination(financeImport: FinanceImport): string {
  const [receiptId] = financeImport.financeReceiptIds ?? []
  if (receiptId) return `/finance/receipts?receipt=${encodeURIComponent(receiptId)}`
  if ((financeImport.financeTaxFormIds ?? []).length > 0) {
    return financeImport.taxYear > 0 ? `/finance/taxes?year=${financeImport.taxYear}` : '/finance/taxes'
  }
  const [financeAccountId] = financeImport.financeAccountIds ?? []
  if (financeAccountId) return transactionsPath({ financeAccountId })
  return ''
}

const PHASE_WORDS: Record<FinanceImportPhase, Key> = {
  waiting: 'finance.importPhase.waiting',
  reading: 'finance.importPhase.reading',
  imported: 'finance.importPhase.imported',
  nothingImported: 'finance.importPhase.nothingImported',
  failed: 'finance.importPhase.failed',
  cancelled: 'finance.importPhase.cancelled',
}

const PHASE_TONES: Partial<Record<FinanceImportPhase, 'bad' | 'warn'>> = {
  nothingImported: 'warn',
  failed: 'bad',
}

// The actions a row can have, always in this order, each in its own place
// at the end of the row, so one action sits at the same spot on every row of
// the page whichever others a row has: the file's source (the message it came
// in, else the file itself when it is not a picture, which opens from its
// thumbnail), reading it again, and the run that read it, last.
type ImportAction = 'openSource' | 'readAgain' | 'openRun'
const IMPORT_ACTIONS: ImportAction[] = ['openSource', 'readAgain', 'openRun']

function attachmentSource(financeImport: FinanceImport): string {
  return financeImport.agentAttachmentId
    ? `${AGENT_ATTACHMENTS_PATH}/${encodeURIComponent(financeImport.agentAttachmentId)}`
    : ''
}

function isPicture(financeImport: FinanceImport): boolean {
  return Boolean(financeImport.agentAttachmentId) && financeImport.attachmentContentType.startsWith('image/')
}

// Whether it can be read again: a statement or a tax document whose file is
// still there, after it failed or imported nothing, as on the phone.
function canReadAgain(financeImport: FinanceImport): boolean {
  const phase = financeImportPhase(financeImport)
  if (!financeImport.agentAttachmentId || (phase !== 'failed' && phase !== 'nothingImported')) return false
  return financeImport.financeImportKind === 'statement' || financeImport.financeImportKind === 'tax_document'
}

function actionsOf(financeImport: FinanceImport): Set<ImportAction> {
  const actions = new Set<ImportAction>()
  if (financeImport.mailboxItemId || (financeImport.agentAttachmentId && !isPicture(financeImport))) {
    actions.add('openSource')
  }
  if (canReadAgain(financeImport)) actions.add('readAgain')
  if (financeImport.runConversationId) actions.add('openRun')
  return actions
}

// ImportPreview is the square at the start of a row: the picture an import
// read, which opens large on a click, or a mark for what it was read as.
function ImportPreview({ financeImport, name }: { financeImport: FinanceImport; name: string }) {
  const { t } = useTranslation()
  if (isPicture(financeImport)) {
    return (
      <span className="finance-import-preview">
        <ZoomablePicture
          source={attachmentSource(financeImport)}
          name={name}
          imageClassName="finance-import-thumbnail"
          openTitle={t('finance.importZoomPicture')}
        />
      </span>
    )
  }
  return (
    <span className="finance-import-preview finance-import-mark" aria-hidden="true">
      {financeImport.financeImportKind === 'receipt' ? <ReceiptIcon size={18} /> : <DocumentIcon size={18} />}
    </span>
  )
}

// The Imports section: every file read into Finance in the background,
// newest first, as teanode finance imports lists them. A file is read as a
// tax document, a statement or a receipt, and arrives uploaded, picked out
// of the backed-up photos, or attached to mail. The server pages them: the
// page is in the address (?page=), as in the other lists. Each row is the
// file (its picture, name, kind, source and when it came), what came of it,
// and its actions at the end: read it again, open the file or the message
// it came in, and open the run that read it, in the conversation drawer.
export function FinanceImportsSection() {
  const { t, plural, language } = useTranslation()
  const toast = useToast()
  const navigate = useNavigate()
  const { pageIndex } = usePageInAddress()
  // The table says which page and how many rows to ask for once it is drawn.
  const [range, setRange] = useState<Range | null>(null)
  const onRange = useCallback((next: Range) => setRange(next), [])
  const offset = range === null ? null : pageIndex * range.limit
  const [readingAgainIds, setReadingAgainIds] = useState<Set<string>>(new Set())
  const importsQuery = useQuery(
    async () => {
      if (!range || offset === null) return null
      const answer = await graphql<{ FinanceImports?: FinanceImportPage | null }>(FINANCE_IMPORTS, {
        limit: range.limit,
        offset,
      })
      return answer?.FinanceImports ?? { financeImports: [], hasMore: false, totalCount: 0 }
    },
    [offset, range?.limit],
    { refresh: false },
  )
  const shownPage = importsQuery.data ?? null
  const financeImports = useMemo(() => shownPage?.financeImports ?? [], [shownPage])
  const totalCount = shownPage?.totalCount ?? 0
  const fallbackName = useRef(t('finance.importNoFileName'))
  fallbackName.current = t('finance.importNoFileName')

  // Only the actions some row of this page has take a place, so a page of
  // pictures read from uploads has no empty room kept for a message button.
  const shownActions = useMemo(() => {
    const used = new Set<ImportAction>()
    for (const financeImport of financeImports) for (const action of actionsOf(financeImport)) used.add(action)
    return IMPORT_ACTIONS.filter((action) => used.has(action))
  }, [financeImports])

  const importName = (financeImport: FinanceImport) => financeImport.fileName || fallbackName.current
  const countWords = (count: number) =>
    plural(
      count,
      { one: 'finance.importCountOne', other: 'finance.importCountOther' },
      { count: count.toLocaleString(language) },
    )

  // A message moves between folders, so its folder is asked for when it is
  // opened, as the receipts list does.
  const openMessage = async (financeImport: FinanceImport) => {
    try {
      const answer = await graphql<{ GetMailboxItem: { id: string; folderId: string } }>(
        'query ($itemId: String!) { GetMailboxItem(itemId: $itemId) { id folderId } }',
        { itemId: financeImport.mailboxItemId },
      )
      navigate(`/mailbox/${answer.GetMailboxItem.folderId}/${answer.GetMailboxItem.id}`)
    } catch (caught) {
      toast.failure(caught, t('finance.failed'))
    }
  }

  // Has the file read again; the new job is the newest import, so the list
  // is read again to show it waiting at the top.
  const readAgain = async (financeImport: FinanceImport) => {
    const agentAttachmentId = financeImport.agentAttachmentId
    setReadingAgainIds((previous) => new Set(previous).add(financeImport.agentJobId))
    try {
      if (financeImport.financeImportKind === 'tax_document') {
        await graphql(READ_TAX_DOCUMENT, { agentAttachmentId })
      } else {
        await graphql(READ_STATEMENT, { agentAttachmentId })
      }
      toast.done(t('finance.importReadingAgain', { name: importName(financeImport) }))
      await importsQuery.reload()
    } catch (caught) {
      toast.failure(caught, t('finance.failed'))
    } finally {
      setReadingAgainIds((previous) => {
        const next = new Set(previous)
        next.delete(financeImport.agentJobId)
        return next
      })
    }
  }

  const actionButton = (financeImport: FinanceImport, action: ImportAction) => {
    const name = importName(financeImport)
    switch (action) {
      case 'readAgain':
        return (
          <Tooltip label={t('finance.importReadAgain')}>
            <button
              type="button"
              className="icon-action"
              aria-label={t('finance.importReadAgainOf', { name })}
              disabled={readingAgainIds.has(financeImport.agentJobId)}
              onClick={() => void readAgain(financeImport)}
            >
              <RefreshIcon size={16} />
            </button>
          </Tooltip>
        )
      case 'openSource':
        if (financeImport.mailboxItemId) {
          return (
            <Tooltip label={t('finance.importOpenMessage')}>
              <button
                type="button"
                className="icon-action"
                aria-label={t('finance.importOpenMessageOf', { name })}
                onClick={() => void openMessage(financeImport)}
              >
                <MailIcon size={16} />
              </button>
            </Tooltip>
          )
        }
        return (
          <Tooltip label={t('finance.importOpenFile')}>
            <a
              className="icon-action"
              href={attachmentSource(financeImport)}
              target="_blank"
              rel="noopener noreferrer"
              aria-label={t('finance.importOpenFileOf', { name })}
            >
              <ExternalIcon size={16} />
            </a>
          </Tooltip>
        )
      case 'openRun':
        return (
          <Tooltip label={t('finance.importOpenRun')}>
            <button
              type="button"
              className="icon-action"
              aria-label={t('finance.importOpenRunOf', { name })}
              onClick={() => openAgentConversation(financeImport.runConversationId)}
            >
              <ChatIcon size={16} />
            </button>
          </Tooltip>
        )
    }
  }

  const columns: Column<FinanceImport>[] = [
    {
      key: 'file',
      header: t('finance.importFile'),
      render: (financeImport) => (
        <div className="finance-import-file">
          <ImportPreview financeImport={financeImport} name={importName(financeImport)} />
          <div className="finance-import-file-words">
            <div className="finance-import-name" title={importName(financeImport)}>
              {importName(financeImport)}
            </div>
            <div className="muted finance-import-meta">
              {t(`finance.importKind.${financeImport.financeImportKind}`)}
              {' · '}
              {t(`finance.importSource.${financeImport.financeImportSource}`)}
              {' · '}
              <RelativeTime value={financeImport.queuedAt} />
            </div>
          </div>
        </div>
      ),
    },
    {
      key: 'outcome',
      header: t('finance.importOutcome'),
      wrap: true,
      render: (financeImport) => {
        const phase = financeImportPhase(financeImport)
        const reason = financeImportReason(financeImport)
        // A file read into Finance says what came of it and needs no status
        // beside it; any other says its status first.
        if (phase === 'imported') {
          const words = reason || t(PHASE_WORDS.imported)
          return (
            <div className="finance-import-outcome">
              <span className="finance-import-reason" title={words}>
                {words}
              </span>
            </div>
          )
        }
        return (
          <div className="finance-import-outcome">
            <Tag value={t(PHASE_WORDS[phase])} tone={PHASE_TONES[phase]} />
            {reason ? (
              <span className="finance-import-reason" title={reason}>
                {reason}
              </span>
            ) : null}
          </div>
        )
      },
    },
  ]
  if (shownActions.length > 0) {
    columns.push({
      key: 'actions',
      header: '',
      // Room for the most buttons a row of this page has, 28px each with 4px
      // between them; the cell's padding is added to that.
      width: `${shownActions.length * 28 + (shownActions.length - 1) * 4}px`,
      render: (financeImport) => {
        const actions = actionsOf(financeImport)
        // A row's own buttons, together at the end of the cell and evenly
        // spaced, in the same order on every row. Empty places kept for a
        // button another row has left gaps that read as uneven spacing.
        return (
          <div className="finance-import-actions">
            {IMPORT_ACTIONS.filter((action) => actions.has(action)).map((action) => (
              <span key={action} className="finance-import-action">
                {actionButton(financeImport, action)}
              </span>
            ))}
          </div>
        )
      },
    })
  }

  return (
    <SettingsSection card title={t('finance.importsTitle')} description={t('finance.importsHint')}>
      {shownPage ? <p className="muted finance-transaction-count">{countWords(totalCount)}</p> : null}
      <ErrorMessage error={importsQuery.error} />
      <div className="finance-imports-table">
        <DataTable
          columns={columns}
          rows={financeImports}
          rowKey={(financeImport) => financeImport.agentJobId}
          loading={!shownPage}
          remote={{ total: totalCount, onRange }}
          onRowOpen={(financeImport) => navigate(financeImportDestination(financeImport))}
          canRowOpen={(financeImport) => financeImportDestination(financeImport) !== ''}
          rowOpenLabel={(financeImport) => t('finance.importOpenRecordsOf', { name: importName(financeImport) })}
          emptyMessage={t('finance.importsEmpty')}
          countLabel={countWords}
        />
      </div>
    </SettingsSection>
  )
}
