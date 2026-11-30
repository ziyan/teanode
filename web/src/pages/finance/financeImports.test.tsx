import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { graphql, openAgentConversation } from '../../api'
import { FinanceImport } from './financeApi'
import { FinanceImportsSection } from './financeImports'

vi.mock('../../api', () => ({
  graphql: vi.fn(),
  subscribe: vi.fn(() => () => undefined),
  openAgentConversation: vi.fn(() => true),
}))
vi.mock('../../i18n/i18n', () => ({
  useTranslation: () => ({
    t: (key: string, values?: Record<string, string>) => (values ? `${key} ${JSON.stringify(values)}` : key),
    plural: (count: number, forms: { one: string; other: string }) => (count === 1 ? forms.one : forms.other),
    language: 'en',
  }),
}))
vi.mock('../../components/toast', () => ({ useToast: () => ({ done: vi.fn(), failed: vi.fn(), failure: vi.fn() }) }))
const execute = vi.mocked(graphql)

beforeEach(() => {
  window.matchMedia = ((query: string) => ({
    matches: true,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  })) as unknown as typeof window.matchMedia
})
afterEach(() => {
  cleanup()
  execute.mockReset()
})

const longOutcome =
  'Added 12 transactions to Example Bank checking, 3 were already there. The running balance matched the last row, so nothing needed your check. This sentence keeps going so that a cut-off would show.'

const finished: FinanceImport = {
  agentJobId: 'job-1',
  financeImportKind: 'statement',
  financeImportSource: 'upload',
  agentJobStatus: 'done',
  fileName: 'picture-1.jpg',
  queuedAt: '2026-06-03T12:00:00Z',
  finishedAt: '2026-06-03T12:01:00Z',
  outcomeText: longOutcome,
  runConversationId: 'conversation-1',
  agentAttachmentId: '',
  attachmentContentType: '',
  mailboxItemId: '',
}
const waiting: FinanceImport = {
  agentJobId: 'job-2',
  financeImportKind: 'receipt',
  financeImportSource: 'photo',
  agentJobStatus: 'queued',
  fileName: '',
  queuedAt: '2026-06-03T12:05:00Z',
  finishedAt: '',
  outcomeText: '',
  runConversationId: '',
  agentAttachmentId: '',
  attachmentContentType: '',
  mailboxItemId: '',
}

function answerWith(financeImports: FinanceImport[], totalCount = financeImports.length) {
  execute.mockImplementation(async (_document, variables) => {
    const offset = Number(variables?.offset ?? 0)
    return {
      FinanceImports: {
        financeImports: financeImports.slice(offset, offset + Number(variables?.limit ?? 50)),
        hasMore: false,
        totalCount,
      },
    }
  })
}

function renderSection(address = '/finance/imports') {
  render(
    <MemoryRouter initialEntries={[address]}>
      <FinanceImportsSection />
    </MemoryRouter>,
  )
}

describe('the Imports section', () => {
  it('shows what each file was read as, where it came from and the whole outcome', async () => {
    answerWith([finished, waiting])
    renderSection()
    expect(await screen.findByText('picture-1.jpg')).toBeTruthy()
    expect(screen.getAllByText(/finance\.importKind\.statement/).length).toBeGreaterThan(0)
    expect(screen.getAllByText(/finance\.importSource\.upload/).length).toBeGreaterThan(0)
    // The outcome is whole, not cut with an ellipsis, and a file read into
    // Finance has no status beside it: the outcome says it.
    expect(screen.getByText(longOutcome)).toBeTruthy()
    expect(screen.queryByText('finance.importPhase.imported')).toBeNull()
    // A file with no name and nothing read yet says it is waiting.
    expect(screen.getByText('finance.importNoFileName')).toBeTruthy()
    expect(screen.getByText('finance.importPhase.waiting')).toBeTruthy()
  })

  it('marks a file that imported nothing and gives the reason without repeating it', async () => {
    answerWith([
      { ...finished, outcomeText: 'Imported nothing: the statement shows no account number' },
      { ...finished, agentJobId: 'job-dead', agentJobStatus: 'dead', outcomeText: 'The file could not be opened' },
    ])
    renderSection()
    expect(await screen.findByText('finance.importPhase.nothingImported')).toBeTruthy()
    expect(screen.getByText('The statement shows no account number')).toBeTruthy()
    expect(screen.getByText('finance.importPhase.failed').className).toContain('bad')
    expect(screen.getByText('The file could not be opened')).toBeTruthy()
  })

  it('reads a statement again after it imported nothing, and lists the new job', async () => {
    const failedStatement = {
      ...finished,
      agentAttachmentId: 'att-9',
      attachmentContentType: 'application/pdf',
      outcomeText: 'Imported nothing: the balance has no date',
    }
    const readAgainCalls: unknown[] = []
    execute.mockImplementation(async (document, variables) => {
      if (document.includes('ReadStatement(')) {
        readAgainCalls.push(variables)
        return { ReadStatement: { agentAttachmentId: 'att-9', agentJobId: 'job-new' } }
      }
      const rows =
        readAgainCalls.length > 0 ? [{ ...waiting, agentJobId: 'job-new' }, failedStatement] : [failedStatement]
      return { FinanceImports: { financeImports: rows, hasMore: false, totalCount: rows.length } }
    })
    renderSection()
    fireEvent.click(await screen.findByRole('button', { name: /finance\.importReadAgainOf/ }))
    await waitFor(() => expect(readAgainCalls).toEqual([{ agentAttachmentId: 'att-9' }]))
    expect(await screen.findByText('finance.importPhase.waiting')).toBeTruthy()
  })

  it('puts the actions of a row together at the end, in the same order on every row', async () => {
    answerWith([
      { ...finished, agentJobId: 'job-mail', financeImportSource: 'mail', mailboxItemId: 'item-1' },
      finished,
    ])
    renderSection()
    await screen.findAllByText('picture-1.jpg')
    const rows = Array.from(document.querySelectorAll('.finance-import-actions'))
    expect(rows).toHaveLength(2)
    // The row with a message has the message button, then the run button;
    // the row without one has only the run button, with no empty place kept.
    const first = Array.from(rows[0].querySelectorAll('.finance-import-action'))
    expect(first).toHaveLength(2)
    expect(first[1].querySelector('[aria-label*="finance.importOpenRunOf"]')).toBeTruthy()
    const second = Array.from(rows[1].querySelectorAll('.finance-import-action'))
    expect(second).toHaveLength(1)
    expect(second[0].querySelector('[aria-label*="finance.importOpenRunOf"]')).toBeTruthy()
  })

  it('opens the run of a file that has been read, and only of one', async () => {
    answerWith([finished, waiting])
    renderSection()
    await screen.findByText('picture-1.jpg')
    const buttons = screen.getAllByRole('button', { name: /finance\.importOpenRunOf/ })
    expect(buttons).toHaveLength(1)
    fireEvent.click(buttons[0])
    expect(vi.mocked(openAgentConversation)).toHaveBeenCalledWith('conversation-1')
  })

  it('shows a picture, a PDF and a mailed file', async () => {
    answerWith([
      {
        ...finished,
        agentJobId: 'job-a',
        fileName: 'one.jpg',
        agentAttachmentId: 'att-1',
        attachmentContentType: 'image/jpeg',
      },
      {
        ...finished,
        agentJobId: 'job-b',
        fileName: 'two.pdf',
        agentAttachmentId: 'att-2',
        attachmentContentType: 'application/pdf',
      },
      { ...waiting, agentJobId: 'job-c', fileName: 'three.pdf', financeImportSource: 'mail', mailboxItemId: 'item-3' },
    ])
    renderSection()
    await screen.findByText('one.jpg')
    const picture = document.querySelector('img.finance-import-thumbnail')
    expect(picture?.getAttribute('src')).toBe('/api/v1/agent/attachments/att-1')
    const fileLink = screen.getByRole('link', { name: /finance\.importOpenFileOf/ })
    expect(fileLink.getAttribute('href')).toBe('/api/v1/agent/attachments/att-2')
    expect(screen.getByRole('button', { name: /finance\.importOpenMessageOf/ })).toBeTruthy()
  })

  it('says so in one line when nothing has been read', async () => {
    answerWith([])
    renderSection()
    expect(await screen.findByText('finance.importsEmpty')).toBeTruthy()
  })

  it('asks for the page the address names', async () => {
    const many = Array.from({ length: 120 }, (_unused, index) => ({
      ...finished,
      agentJobId: `job-${index}`,
      fileName: `picture-${index}.jpg`,
    }))
    answerWith(many)
    renderSection('/finance/imports?page=2')
    await waitFor(() =>
      expect(execute).toHaveBeenCalledWith(expect.stringContaining('FinanceImports'), { limit: 50, offset: 50 }),
    )
    expect(await screen.findByText('picture-50.jpg')).toBeTruthy()
    expect(screen.queryByText('picture-0.jpg')).toBeNull()
  })

  it('moves to the next page and writes it in the address', async () => {
    const many = Array.from({ length: 120 }, (_unused, index) => ({
      ...finished,
      agentJobId: `job-${index}`,
      fileName: `picture-${index}.jpg`,
    }))
    answerWith(many)
    renderSection()
    await screen.findByText('picture-0.jpg')
    fireEvent.click(screen.getByRole('button', { name: /next/i }))
    expect(await screen.findByText('picture-50.jpg')).toBeTruthy()
  })
})
