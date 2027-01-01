import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'

import { graphql } from '../api'
import {
  HERDR_DOCUMENTS,
  HERDR_SESSION_FILES_DOCUMENT,
  type HerdrSession,
  type HerdrSubagent,
} from '../components/herdrSessions'
import { ToastProvider } from '../components/toast'
import { TranslationProvider } from '../i18n/i18n'
import { CAPTURE_CODING_SESSION, CodingPage, groupSessions } from './coding'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  graphql: vi.fn(),
}))
const execute = vi.mocked(graphql)

function sessionOf(fields: Partial<HerdrSession> & Pick<HerdrSession, 'computer' | 'paneId'>): HerdrSession {
  return {
    paneName: '',
    codingAgentKind: 'claude',
    codingSessionId: '',
    herdrSessionState: 'idle',
    herdrAgentStatus: 'idle',
    paneTitle: '',
    workingDirectory: '~/src/website',
    transcriptPath: '~/.claude/projects/website/session.jsonl',
    isWatched: false,
    ...fields,
  }
}

// Listed out of order on purpose: the page orders workspaces and tabs itself.
const sessions: HerdrSession[] = [
  sessionOf({
    computer: 'laptop',
    paneId: 'w2:p1',
    workspaceId: 'w2',
    workspaceLabel: 'notes',
    workspaceNumber: 2,
    tabId: 'w2:t1',
    tabLabel: 'drafts',
    tabNumber: 1,
  }),
  sessionOf({
    computer: 'laptop',
    paneId: 'w1:p2',
    codingAgentKind: 'codex',
    workspaceId: 'w1',
    workspaceLabel: 'website',
    workspaceNumber: 1,
    tabId: 'w1:t2',
    tabLabel: 'review',
    tabNumber: 2,
    isTabFocused: true,
  }),
  sessionOf({
    computer: 'laptop',
    paneId: 'w1:p1',
    herdrSessionState: 'working',
    currentTurnId: 'mixing',
    workspaceId: 'w1',
    workspaceLabel: 'website',
    workspaceNumber: 1,
    tabId: 'w1:t1',
    tabLabel: 'build',
    tabNumber: 1,
  }),
  sessionOf({
    computer: 'desk',
    paneId: 'w1:p1',
    workspaceId: 'w1',
    workspaceLabel: 'server',
    workspaceNumber: 1,
    tabId: 'w1:t1',
    tabLabel: 'logs',
    tabNumber: 1,
  }),
]

const list = { computerNames: ['laptop', 'desk'], failedComputerNames: [], sessions }

// An agent the session started, and one that agent started.
const subagents: HerdrSubagent[] = [
  {
    subagentId: 'agent-two',
    parentSubagentId: 'agent-one',
    subagentType: 'checker',
    taskText: 'check the footer links',
    modelName: 'model-small',
    subagentState: 'running',
    spawnDepth: 2,
    startedAt: '2026-01-01T10:00:30Z',
    toolNames: ['Read'],
    toolCallCount: 2,
  },
  {
    subagentId: 'agent-one',
    subagentType: 'researcher',
    taskText: 'list the pages of the site',
    modelName: 'model-large',
    subagentState: 'done',
    spawnDepth: 1,
    startedAt: '2026-01-01T10:00:00Z',
    endedAt: '2026-01-01T10:00:45Z',
    toolNames: ['Grep', 'Read'],
    toolCallCount: 7,
  },
]

function find(computer: string, paneId: string): HerdrSession {
  return sessions.find((each) => each.computer === computer && each.paneId === paneId) ?? sessions[0]
}

function Where() {
  return <p data-testid="where">{useLocation().search}</p>
}

function renderAt(address: string) {
  render(
    <TranslationProvider>
      <ToastProvider>
        <MemoryRouter initialEntries={[address]}>
          <Where />
          <Routes>
            <Route path="/coding/sessions" element={<CodingPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </TranslationProvider>,
  )
}

beforeEach(() => {
  localStorage.removeItem('teanode.coding.showToolCalls')
  execute.mockReset()
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) => {
    const target = find(String(variables?.computer ?? 'laptop'), String(variables?.paneId ?? ''))
    switch (document) {
      case HERDR_DOCUMENTS.ListAgentHerdrSessions:
        return { ListAgentHerdrSessions: list }
      case HERDR_DOCUMENTS.ReadAgentHerdrSession:
        return {
          ReadAgentHerdrSession: {
            herdrSession: target,
            turns: [{ herdrTurnRole: 'person', turnText: `hello ${target.paneId}` }],
            isTruncated: false,
          },
        }
      case HERDR_DOCUMENTS.ReadAgentHerdrSubagents:
        return {
          ReadAgentHerdrSubagents: {
            herdrSession: target,
            sessionModelName: 'model-session',
            isTruncated: false,
            subagents,
          },
        }
      case HERDR_DOCUMENTS.FocusAgentHerdrSession:
        return { FocusAgentHerdrSession: { ...target, isTabFocused: true } }
      case HERDR_DOCUMENTS.OpenAgentHerdrSession:
        return { OpenAgentHerdrSession: { ...target, paneId: 'w1:p9', tabLabel: 'scratch' } }
      case HERDR_DOCUMENTS.InterruptAgentHerdrSession:
        return { InterruptAgentHerdrSession: { ...target, herdrSessionState: 'idle', currentTurnId: '' } }
      case HERDR_DOCUMENTS.CloseAgentHerdrSession:
        return { CloseAgentHerdrSession: target }
      default:
        throw new Error(`unexpected document ${document}`)
    }
  })
})
afterEach(cleanup)

// chooseAction opens the session's menu of actions and chooses one.
function chooseAction(name: string) {
  fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
  fireEvent.click(screen.getByRole('menuitem', { name }))
}

it('groups sessions by computer, then workspace in number order, then tab in tab order', () => {
  const groups = groupSessions(list)
  // Computers by name; their workspaces by number, and tabs in tab order.
  expect(groups.map((group) => group.computer)).toEqual(['desk', 'laptop'])
  expect(groups[1].workspaces.map((workspace) => workspace.label)).toEqual(['website', 'notes'])
  expect(groups[1].workspaces[0].sessions.map((session) => session.tabLabel)).toEqual(['build', 'review'])
})

it('lists the sessions under their computers and workspaces', async () => {
  renderAt('/coding/sessions')
  const rows = await screen.findAllByRole('button', { name: /build|review|drafts|logs/ })
  expect(rows.map((row) => row.querySelector('strong')?.textContent)).toEqual(['logs', 'build', 'review', 'drafts'])
  const heads = screen.getAllByRole('heading', { level: 3 })
  expect(heads.map((heading) => heading.querySelector('.coding-computer-name')?.textContent)).toEqual([
    'desk',
    'laptop',
  ])
})

it('puts the selected session in the address and reads it', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  expect(execute).toHaveBeenCalledWith(
    HERDR_DOCUMENTS.ReadAgentHerdrSession,
    expect.objectContaining({ computer: 'laptop', paneId: 'w1:p1', turnCount: 50 }),
  )
})

it('keeps paging earlier turns before the oldest displayed turn', async () => {
  const pages = [
    [{ turnId: 'fourth', herdrTurnRole: 'person', turnText: 'Another note' }],
    [{ turnId: 'third', herdrTurnRole: 'agent', turnText: 'A previous answer' }],
    [{ turnId: 'first', herdrTurnRole: 'person', turnText: 'The original request' }],
  ]
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    const pageIndex = variables?.beforeTurnId === 'fourth' ? 1 : variables?.beforeTurnId === 'third' ? 2 : 0
    return {
      ReadAgentHerdrSession: {
        herdrSession: find('laptop', 'w1:p1'),
        turns: pages[pageIndex],
        isTruncated: pageIndex < 2,
        nextOffset: pageIndex + 1,
      },
    }
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('Another note')
  fireEvent.click(screen.getByRole('button', { name: 'Show earlier turns' }))
  await screen.findByText('A previous answer')
  fireEvent.click(screen.getByRole('button', { name: 'Show earlier turns' }))
  await screen.findByText('The original request')
  expect(screen.queryByRole('button', { name: 'Show earlier turns' })).toBeNull()
  expect(screen.getByText('Another note')).toBeTruthy()
})

it('keeps a reader on the first page when a poll pushes the oldest turn out', async () => {
  let turns = ['first', 'second']
  execute.mockImplementation(async (document: string) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    return {
      ReadAgentHerdrSession: {
        herdrSession: find('laptop', 'w1:p1'),
        turns: turns.map((turnId) => ({ turnId, herdrTurnRole: 'agent', turnText: turnId })),
        isTruncated: true,
      },
    }
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  const first = await screen.findByText('first')
  const scroller = first.closest('.coding-scroll')!
  Object.defineProperty(scroller, 'scrollHeight', { value: 1200 })
  fireEvent.scroll(scroller, { target: { scrollTop: 120 } })
  turns = ['second', 'third']
  fireEvent(window.document, new Event('visibilitychange'))
  await screen.findByText('third')
  expect(screen.getByText('first')).toBe(first)
  expect(scroller.scrollTop).toBe(120)

  fireEvent.scroll(scroller, { target: { scrollTop: 1200 } })
  turns = ['later', 'latest']
  fireEvent(window.document, new Event('visibilitychange'))
  await screen.findByText('latest')
  expect(screen.queryByRole('button', { name: 'Show the latest' })).toBeNull()
  expect(screen.queryByText('first')).toBeNull()
})

it('keeps older turns in view when the newest page moves past them', async () => {
  let newest = { turnId: 'newest', herdrTurnRole: 'agent', turnText: 'Here is the first revision.' }
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    const beforeTurnId = variables?.beforeTurnId
    const turn =
      beforeTurnId === 'newest'
        ? { turnId: 'previous', herdrTurnRole: 'person', turnText: 'Check the figures.' }
        : beforeTurnId === 'previous'
          ? { turnId: 'first', herdrTurnRole: 'person', turnText: 'Draft the report.' }
          : newest
    return {
      ReadAgentHerdrSession: {
        herdrSession: find('laptop', 'w1:p1'),
        turns: [turn],
        isTruncated: beforeTurnId !== 'previous',
      },
    }
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('Here is the first revision.')
  fireEvent.click(screen.getByRole('button', { name: 'Show earlier turns' }))
  await screen.findByText('Check the figures.')

  newest = { turnId: 'later', herdrTurnRole: 'agent', turnText: 'The final report is ready.' }
  fireEvent(window.document, new Event('visibilitychange'))
  const showLatest = await screen.findByRole('button', { name: 'Show the latest' })
  expect(screen.queryByText('The final report is ready.')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Show earlier turns' }))
  await screen.findByText('Draft the report.')
  expect(screen.getByText('Check the figures.')).toBeTruthy()

  fireEvent.click(showLatest)
  await screen.findByText('The final report is ready.')
  expect(screen.queryByText('Draft the report.')).toBeNull()
})

it('requests conversation turns when tool calls are hidden', async () => {
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    const isConversation = variables?.herdrTurnFilter === 'conversation'
    return {
      ReadAgentHerdrSession: {
        herdrSession: find('laptop', 'w1:p1'),
        turns: isConversation
          ? [{ turnId: 'earlier', herdrTurnRole: 'person', turnText: 'Earlier conversation' }]
          : [{ turnId: 'tool', herdrTurnRole: 'tool', turnText: 'Read inventory.txt' }],
        isTruncated: false,
      },
    }
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('Read inventory.txt')
  fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
  fireEvent.click(await screen.findByRole('menuitemcheckbox', { name: 'Show tool calls', checked: true }))
  await screen.findByText('Earlier conversation')
  expect(screen.queryByText('Read inventory.txt')).toBeNull()
  expect(localStorage.getItem('teanode.coding.showToolCalls')).toBe('0')
})

it('shows a hosted artifact and the newest reference to a file in the Files view', async () => {
  const diskFile = {
    fileName: 'chart.pdf',
    fileContentType: 'application/pdf',
    fileByteCount: 128,
    fileCreatedAt: '2026-04-06T14:12:00Z',
    fileModifiedAt: '2026-04-07T16:27:00Z',
    filePath: 'reports/chart.pdf',
    thumbnailUrl: '',
  }
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    return {
      ReadAgentHerdrSession: {
        herdrSession: find('laptop', 'w1:p1'),
        turns:
          variables?.herdrTurnFilter === 'files'
            ? [
                {
                  turnId: 'first',
                  herdrTurnRole: 'tool',
                  turnText: 'Read the chart',
                  turnFiles: [
                    {
                      ...diskFile,
                      herdrFileReference: 'old-chart',
                      fileUrl: '/api/v1/agent/herdr/file?reference=old-chart',
                    },
                  ],
                },
                {
                  turnId: 'other',
                  herdrTurnRole: 'agent',
                  turnText: 'Updated the chart',
                  turnFiles: [
                    {
                      ...diskFile,
                      herdrFileReference: 'new-chart',
                      fileUrl: '/api/v1/agent/herdr/file?reference=new-chart',
                    },
                  ],
                },
                {
                  turnId: 'last',
                  herdrTurnRole: 'tool',
                  turnText: 'Made a page',
                  turnFiles: [
                    {
                      herdrFileReference: 'artifact:fixture01',
                      fileName: 'report.html',
                      fileContentType: 'text/html',
                      fileByteCount: 256,
                      fileCreatedAt: '2026-04-08T18:43:00Z',
                      fileModifiedAt: null,
                      filePath: '',
                      fileUrl: '/api/v1/agent/attachments/fixture01',
                      thumbnailUrl: '',
                    },
                  ],
                },
              ]
            : [{ turnId: 'person', herdrTurnRole: 'person', turnText: 'Show the results' }],
        isTruncated: false,
      },
    }
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('Show the results')
  fireEvent.click(screen.getByRole('button', { name: 'Show recent files' }))
  await screen.findByText('report.html')
  expect(execute).toHaveBeenCalledWith(
    HERDR_SESSION_FILES_DOCUMENT,
    expect.objectContaining({ herdrTurnFilter: 'files' }),
  )
  const artifact = screen.getByText('report.html').closest('a')
  expect(artifact?.getAttribute('href')).toBe('/api/v1/agent/attachments/fixture01')
  expect(artifact?.getAttribute('target')).toBe('_blank')
  expect(artifact?.hasAttribute('download')).toBe(false)
  const chart = screen.getByText('chart.pdf').closest('a')
  expect(chart?.getAttribute('href')).toContain('new-chart')
  expect([...chart!.querySelectorAll('time')].map((time) => time.dateTime)).toEqual([
    diskFile.fileCreatedAt,
    diskFile.fileModifiedAt,
  ])
  expect(chart?.textContent).toContain('Created ')
  expect(chart?.textContent).toContain('Updated ')
  expect(artifact?.querySelectorAll('time')).toHaveLength(1)
  expect(artifact?.textContent).toContain('Created ')
  expect(artifact?.textContent).not.toContain('Updated ')
  expect(screen.getAllByText('chart.pdf')).toHaveLength(1)
  expect(screen.getByTestId('where').textContent).toContain('view=files')
})

it("reads the tool calls' detail only once one is opened", async () => {
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    const isDetailed = variables?.shouldIncludeToolDetail === true
    return {
      ReadAgentHerdrSession: {
        herdrSession: find('laptop', String(variables?.paneId)),
        turns: [
          {
            herdrTurnRole: 'tool',
            turnText: 'Read notes.txt',
            hasToolDetail: true,
            toolInputText: isDetailed ? 'notes.txt' : '',
            toolResultText: isDetailed ? 'remember the milk' : '',
          },
        ],
        isTruncated: false,
      },
    }
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  const line = await screen.findByText('Read notes.txt')
  expect(execute).not.toHaveBeenCalledWith(
    HERDR_DOCUMENTS.ReadAgentHerdrSession,
    expect.objectContaining({ shouldIncludeToolDetail: true }),
  )
  const details = line.closest('details') as HTMLDetailsElement
  details.open = true
  fireEvent(details, new Event('toggle'))
  await screen.findByText('remember the milk')
  expect(execute).toHaveBeenCalledWith(
    HERDR_DOCUMENTS.ReadAgentHerdrSession,
    expect.objectContaining({ paneId: 'w1:p1', shouldIncludeToolDetail: true }),
  )
})

it('switches tabs by changing the address and reading the other session', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  const strip = screen.getByRole('tablist')
  expect(
    within(strip)
      .getAllByRole('tab')
      .map((tab) => tab.textContent?.replace('On screen', '')),
  ).toEqual(['build', 'review'])
  // The tab on herdr's screen is named for a screen reader.
  expect(within(strip).getByRole('tab', { name: /review/ }).textContent).toContain('On screen')
  fireEvent.click(within(strip).getByRole('tab', { name: /review/ }))
  await screen.findByText('hello w1:p2')
  expect(screen.getByTestId('where').textContent).toBe('?computer=laptop&pane=w1%3Ap2')
  expect(execute).toHaveBeenCalledWith(
    HERDR_DOCUMENTS.ReadAgentHerdrSession,
    expect.objectContaining({ paneId: 'w1:p2' }),
  )
})

it('keeps the screen view in the address', async () => {
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) =>
    document === HERDR_DOCUMENTS.ListAgentHerdrSessions
      ? { ListAgentHerdrSessions: list }
      : { ReadAgentHerdrScreen: { herdrSession: find('laptop', String(variables?.paneId)), screenText: 'prompt>' } },
  )
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1&view=screen')
  await screen.findByText('prompt>')
  fireEvent.click(screen.getByRole('tab', { name: /review/ }))
  expect(screen.getByTestId('where').textContent).toContain('view=screen')
})

it('opens a new tab beside the session with the agent chosen', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  fireEvent.click(screen.getByRole('button', { name: 'New tab' }))
  fireEvent.click(await screen.findByRole('menuitem', { name: 'Codex' }))
  await waitFor(() =>
    expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.OpenAgentHerdrSession, {
      computer: 'laptop',
      paneId: 'w1:p1',
      codingAgentKind: 'codex',
    }),
  )
  await waitFor(() => expect(screen.getByTestId('where').textContent).toBe('?computer=laptop&pane=w1%3Ap9'))
})

it('shows the tab on the computer', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap2')
  await screen.findByText('hello w1:p2')
  chooseAction('Show on computer')
  await waitFor(() =>
    expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.FocusAgentHerdrSession, {
      computer: 'laptop',
      paneId: 'w1:p2',
    }),
  )
})

it('asks before closing a tab, then closes it', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap2')
  await screen.findByText('hello w1:p2')
  chooseAction('Close session')
  expect(execute).not.toHaveBeenCalledWith(HERDR_DOCUMENTS.CloseAgentHerdrSession, expect.anything())
  fireEvent.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Close session' }))
  await waitFor(() =>
    expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.CloseAgentHerdrSession, {
      computer: 'laptop',
      paneId: 'w1:p2',
    }),
  )
  // Its sibling is shown next.
  await waitFor(() => expect(screen.getByTestId('where').textContent).toBe('?computer=laptop&pane=w1%3Ap1'))
})

it('stops only the turn displayed on the session', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  fireEvent.click(screen.getByRole('button', { name: 'Stop this session' }))
  await waitFor(() => expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.InterruptAgentHerdrSession, {
    computer: 'laptop',
    paneId: 'w1:p1',
    expectedTurnId: 'mixing',
  }))
})

it('does not close a session that is working', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
  expect((screen.getByRole('menuitem', { name: 'Close session' }) as HTMLButtonElement).disabled).toBe(true)
})

it('shows the thinking dots under the turns while the session works, and not while it is idle', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  expect(screen.getByRole('status', { name: 'Working…' })).toBeTruthy()
  cleanup()
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap2')
  await screen.findByText('hello w1:p2')
  expect(screen.queryByRole('status', { name: 'Working…' })).toBeNull()
})

it('shows a session that has not said anything yet as empty, without asking for its history', async () => {
  const fresh = sessionOf({
    computer: 'laptop',
    paneId: 'w9:p1',
    transcriptPath: '',
    workspaceId: 'w9',
    workspaceLabel: 'scratch',
  })
  list.sessions.push(fresh)
  try {
    renderAt('/coding/sessions?computer=laptop&pane=w9%3Ap1')
    await screen.findByText('Nothing has been said in this session yet.')
    expect(execute).not.toHaveBeenCalledWith(
      HERDR_DOCUMENTS.ReadAgentHerdrSession,
      expect.objectContaining({ paneId: 'w9:p1' }),
    )
  } finally {
    list.sessions.pop()
  }
})

it('keeps what was typed in each session while switching tabs and back', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'half a thought' } })
  fireEvent.click(screen.getByRole('tab', { name: /review/ }))
  await screen.findByText('hello w1:p2')
  expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toBe('')
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'other draft' } })
  fireEvent.click(screen.getByRole('tab', { name: /build/ }))
  await screen.findByText('hello w1:p1')
  expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toBe('half a thought')
  fireEvent.click(screen.getByRole('tab', { name: /review/ }))
  await screen.findByText('hello w1:p2')
  expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toBe('other draft')
})

it('keeps the open session while its computer does not answer', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  const base = execute.getMockImplementation()!
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) =>
    document === HERDR_DOCUMENTS.ListAgentHerdrSessions
      ? {
          ListAgentHerdrSessions: {
            computerNames: ['laptop', 'desk'],
            failedComputerNames: ['laptop'],
            sessions: sessions.filter((each) => each.computer === 'desk'),
          },
        }
      : base(document, variables),
  )
  const listCount = () =>
    execute.mock.calls.filter(([document]) => document === HERDR_DOCUMENTS.ListAgentHerdrSessions).length
  const before = listCount()
  // Showing the tab on the computer reads the list again at once.
  chooseAction('Show on computer')
  await waitFor(() => expect(listCount()).toBeGreaterThan(before))
  await waitFor(() => expect(screen.getByText(/did not answer/)).toBeTruthy())
  expect(screen.queryByText('This session is no longer open.')).toBeNull()
  expect(screen.getByRole('tab', { name: /build/ })).toBeTruthy()
  expect(screen.getByText('hello w1:p1')).toBeTruthy()
})

it('folds a computer away and keeps it folded in the address', async () => {
  renderAt('/coding/sessions')
  const desk = await screen.findByRole('button', { name: /^desk/ })
  expect(desk.getAttribute('aria-expanded')).toBe('true')
  fireEvent.click(desk)
  expect(screen.getByTestId('where').textContent).toBe('?closed=desk')
  expect(screen.getByRole('button', { name: /^desk/ }).getAttribute('aria-expanded')).toBe('false')
  expect(screen.queryByRole('button', { name: /logs/ })).toBeNull()
  // Choosing a session keeps the fold.
  fireEvent.click(screen.getByRole('button', { name: /build/ }))
  expect(screen.getByTestId('where').textContent).toBe('?computer=laptop&pane=w1%3Ap1&closed=desk')
  // The open session's computer folds too, and its session stays open.
  fireEvent.click(screen.getByRole('button', { name: /^laptop/ }))
  expect(screen.getByRole('button', { name: /^laptop/ }).getAttribute('aria-expanded')).toBe('false')
  expect(screen.queryByRole('button', { name: /build/ })).toBeNull()
  expect(screen.getByTestId('where').textContent).toContain('closed=desk%2Claptop')
})

it('switches between the turns, the agents and the screen with one floating switch', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1')
  await screen.findByText('hello w1:p1')
  const turnsButton = screen.getByRole('button', { name: 'Show the turns' })
  expect(turnsButton.getAttribute('aria-pressed')).toBe('true')
  fireEvent.click(screen.getByRole('button', { name: 'Show the screen' }))
  expect(screen.getByTestId('where').textContent).toContain('view=screen')
  expect(screen.getByRole('button', { name: 'Show the screen' }).getAttribute('aria-pressed')).toBe('true')
  fireEvent.click(screen.getByRole('button', { name: 'Show the agents' }))
  expect(screen.getByTestId('where').textContent).toContain('view=agents')
  expect(screen.getByRole('button', { name: 'Show the agents' }).getAttribute('aria-pressed')).toBe('true')
  fireEvent.click(screen.getByRole('button', { name: 'Show the turns' }))
  expect(screen.getByTestId('where').textContent).toBe('?computer=laptop&pane=w1%3Ap1')
})

it('opens on the agents when the address asks, and reads them for the selected session', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1&view=agents')
  expect(await screen.findByText('2 agents · 1 running')).toBeTruthy()
  expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.ReadAgentHerdrSubagents, { computer: 'laptop', paneId: 'w1:p1' })
  expect(execute).not.toHaveBeenCalledWith(HERDR_DOCUMENTS.ReadAgentHerdrSession, expect.anything())
  expect(screen.getByText('researcher')).toBeTruthy()
  // The agent that another started is under it.
  const researcher = screen.getByText('researcher').closest('li') as HTMLElement
  expect(within(researcher).getByText('checker')).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Show the agents' }).getAttribute('aria-pressed')).toBe('true')
})

it('keeps the agents view in the address when another tab is chosen', async () => {
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1&view=agents')
  await screen.findByText('2 agents · 1 running')
  fireEvent.click(screen.getByRole('tab', { name: /review/ }))
  expect(screen.getByTestId('where').textContent).toBe('?computer=laptop&pane=w1%3Ap2&view=agents')
  await waitFor(() =>
    expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.ReadAgentHerdrSubagents, {
      computer: 'laptop',
      paneId: 'w1:p2',
    }),
  )
})

it('says Needs you on the session card of a session that asks', async () => {
  const asking = sessionOf({
    computer: 'laptop',
    paneId: 'w8:p1',
    herdrSessionState: 'asking',
    workspaceId: 'w8',
    workspaceLabel: 'docs',
  })
  list.sessions.push(asking)
  try {
    renderAt('/coding/sessions?computer=laptop&pane=w8%3Ap1&view=agents')
    await screen.findByText('2 agents · 1 running')
    const sessionCard = document.querySelector('.agent-card-session') as HTMLElement
    expect(within(sessionCard).getByText('Needs you')).toBeTruthy()
    expect(screen.getAllByText('Needs you')).toHaveLength(1)
  } finally {
    list.sessions.pop()
  }
})

it('says a session has started no agents', async () => {
  execute.mockImplementation(async (document: string, variables?: Record<string, unknown>) =>
    document === HERDR_DOCUMENTS.ListAgentHerdrSessions
      ? { ListAgentHerdrSessions: list }
      : {
          ReadAgentHerdrSubagents: {
            herdrSession: find('laptop', String(variables?.paneId)),
            sessionModelName: '',
            isTruncated: false,
            subagents: [],
          },
        },
  )
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap2&view=agents')
  expect(await screen.findByText('This session has not started any agents for this request.')).toBeTruthy()
})

it("says in a toast that the computer's program is too old to show agents", async () => {
  execute.mockImplementation(async (document: string) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    throw new Error("the program on laptop is too old to show a session's agents; update teanode there and restart it")
  })
  renderAt('/coding/sessions?computer=laptop&pane=w1%3Ap1&view=agents')
  expect(await screen.findByText(/too old to show a session's agents/)).toBeTruthy()
  expect(screen.queryByText(/agents ·/)).toBeNull()
})

it("reads a computer's new sessions for each coding tool it has sessions of", async () => {
  const allSessions = [
    ...sessions,
    sessionOf({ computer: 'laptop', paneId: 'w1:p4', codingAgentKind: 'agy' }),
    sessionOf({ computer: 'laptop', paneId: 'w1:p5', codingAgentKind: 'grok' }),
  ]
  execute.mockImplementation(async (document: string) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions)
      return { ListAgentHerdrSessions: { ...list, sessions: allSessions } }
    if (document === CAPTURE_CODING_SESSION) return { CaptureAgentCodingSession: true }
    throw new Error(`unexpected document ${document}`)
  })
  renderAt('/coding/sessions')
  await screen.findByText('laptop')
  fireEvent.click(screen.getByRole('button', { name: 'Actions for laptop' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'Read new sessions' }))
  await waitFor(() =>
    expect(execute).toHaveBeenCalledWith(CAPTURE_CODING_SESSION, { computerName: 'laptop', assistant: 'claude-code' }),
  )
  expect(execute).toHaveBeenCalledWith(CAPTURE_CODING_SESSION, { computerName: 'laptop', assistant: 'codex' })
  expect(execute).toHaveBeenCalledWith(CAPTURE_CODING_SESSION, { computerName: 'laptop', assistant: 'antigravity' })
  expect(execute).toHaveBeenCalledWith(CAPTURE_CODING_SESSION, { computerName: 'laptop', assistant: 'grok' })
  expect(execute).not.toHaveBeenCalledWith(CAPTURE_CODING_SESSION, { computerName: 'desk', assistant: 'claude-code' })
  expect(
    await screen.findByText('Reading the new sessions on laptop. They are searchable within a minute.'),
  ).toBeTruthy()
})

it('says so when no source reads the computer sessions', async () => {
  execute.mockImplementation(async (document: string) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    if (document === CAPTURE_CODING_SESSION) return { CaptureAgentCodingSession: false }
    throw new Error(`unexpected document ${document}`)
  })
  renderAt('/coding/sessions')
  await screen.findByText('desk')
  fireEvent.click(screen.getByRole('button', { name: 'Actions for desk' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'Read new sessions' }))
  expect(await screen.findByText('No source reads the coding sessions on desk.')).toBeTruthy()
  expect(execute).toHaveBeenCalledWith(CAPTURE_CODING_SESSION, { computerName: 'desk', assistant: 'claude-code' })
})

it('says both when one coding tool is read and another is refused', async () => {
  execute.mockImplementation(async (document: string, variables?: { assistant?: string }) => {
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions) return { ListAgentHerdrSessions: list }
    if (document === CAPTURE_CODING_SESSION) {
      if (variables?.assistant === 'codex') throw new Error('the computer is not attached')
      return { CaptureAgentCodingSession: true }
    }
    throw new Error(`unexpected document ${document}`)
  })
  renderAt('/coding/sessions')
  await screen.findByText('laptop')
  fireEvent.click(screen.getByRole('button', { name: 'Actions for laptop' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'Read new sessions' }))
  expect(
    await screen.findByText('Reading the new sessions on laptop. They are searchable within a minute.'),
  ).toBeTruthy()
  expect(await screen.findByText(/the computer is not attached/)).toBeTruthy()
})
