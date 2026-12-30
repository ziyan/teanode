import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'

import { graphql } from '../api'
import { CodingAccountsOverview } from '../components/codingStatus'
import { activityHours, ProjectActivityGraph } from '../components/projectActivity'
import { CODING_TEAM_DOCUMENTS, runOnTeam } from '../components/codingTeam'
import { HERDR_DOCUMENTS } from '../components/herdrSessions'
import { ToastProvider } from '../components/toast'
import { TranslationProvider } from '../i18n/i18n'
import { CodingPage } from './coding'
import { CodingTeamPage } from './codingTeam'

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  graphql: vi.fn(),
}))

afterEach(cleanup)

it.each([
  ['week low', 25, 91, false, true, 'week'],
  ['five hours low', 94, 40, false, true, 'short'],
  ['both exhausted', 100, 100, true, false, 'week'],
  ['used up until', 100, 100, true, true, 'until'],
  ['nearly equal', 90.1, 90.2, false, false, 'week'],
] as const)('shows the local recovery day and time for %s', (_, shortUsed, weekUsed, isUsedUp, hasUntil, expected) => {
  const today = new Date()
  const short = new Date(today.getFullYear(), today.getMonth(), today.getDate(), 18, 15)
  const week = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 3, 12, 30)
  const until = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 7, 9, 45)
  render(
    <TranslationProvider>
      <MemoryRouter>
        <CodingAccountsOverview
          accounts={[
            {
              accountKey: 'paint',
              codingAgentKind: 'codex',
              accountEmail: '',
              organizationName: '',
              planName: '',
              computerNames: [],
              sessionCount: 0,
              isUsageLow: true,
              isUsedUp,
              usedUpUntil: hasUntil ? until.toISOString() : null,
              usageWindows: [
                { windowMinutes: 300, usedPercent: shortUsed, resetsAt: short.toISOString(), hasReset: false },
                { windowMinutes: 10080, usedPercent: weekUsed, resetsAt: week.toISOString(), hasReset: false },
              ],
            },
          ]}
        />
      </MemoryRouter>
    </TranslationProvider>,
  )
  const recovery = { short, week, until }[expected]
  const day: Intl.DateTimeFormatOptions =
    expected === 'short' ? {} : expected === 'week' ? { weekday: 'short' } : { month: 'short', day: 'numeric' }
  const label = screen.getByTitle(/^back /)
  expect(label.title).toBe('back ' + recovery.toLocaleTimeString('en', { ...day, hour: 'numeric', minute: '2-digit' }))
  expect(label.textContent).toBe('back ' + recovery.toLocaleTimeString('en', { ...day, hour: 'numeric' }))
})

it('reads the same project without merge details from an older server', async () => {
  const read = vi.mocked(graphql).mockRejectedValueOnce(new Error('Cannot query field "mergedItems" on type "ProjectActivity".'))
    .mockResolvedValueOnce({ GetCodingProject: { activity } })
  const variables = { project: 'garden' }
  expect(await runOnTeam('GetCodingProject', variables)).toEqual({ activity })
  expect(read).toHaveBeenLastCalledWith(expect.stringMatching(/mergedAts\s*}/), variables)
})

const activity = {
  activityStartsAt: '2026-01-01T00:00:00Z',
  activityStepMinutes: 30,
  workingSessionCounts: [2, null, 4, 8, null, null, 1],
  mergedAts: ['2026-01-01T01:00:00Z', '2026-01-01T01:12:00Z'],
}

it('counts every merge on a boundary once, even at equal times, and includes the partial hour', () => {
  vi.stubEnv('TZ', 'UTC')
  try {
    const hours = activityHours({ ...activity, mergedAts: [...Array(99).fill(activity.mergedAts[0]), '2026-01-01T03:12:00Z'] })
    expect(hours.map((hour) => hour.mergeCount)).toEqual([0, 99, 0, 1])
    expect(hours.map((hour) => hour.average)).toEqual([2, 6, null, 1])
    expect(hours[3].width).toBeCloseTo(1 / 7)
  } finally { vi.unstubAllEnvs() }
})

it('includes the current half hour in a full day of readings', () => {
  const finalAt = '2026-01-02T00:12:00Z'
  const hours = activityHours({ ...activity, workingSessionCounts: [...Array(48).fill(null), 3], mergedAts: [finalAt] })
  expect(hours).toHaveLength(25)
  expect(hours[24]).toMatchObject({ mergeCount: 1, average: 3 })
})

it.each([
  ['Asia/Kolkata', '2026-01-01T00:00:00Z', [2, 4, 8, 1]],
  ['America/New_York', '2026-11-01T05:00:00Z', [2, 6, null, 1]],
] as const)('uses distinct clock hours and local six-hour ticks in %s', (timeZone, activityStartsAt, averages) => {
  vi.stubEnv('TZ', timeZone)
  try {
    const hours = activityHours({ ...activity, activityStartsAt })
    expect(hours.map((hour) => hour.average)).toEqual(averages)
    if (timeZone === 'Asia/Kolkata') expect(hours.map((hour) => hour.isTick)).toEqual([false, true, false, false])
    else {
      expect(hours.slice(0, 2).map(({ hour }) => new Date(hour).getHours())).toEqual([1, 1])
      expect(hours[0].hour).not.toBe(hours[1].hour)
    }
  } finally { vi.unstubAllEnvs() }
})

it.each([
  [[4, 0], '0 now'],
  [[4, null], '4 now'],
  [[4, null, null], 'No reading'],
] as const)('uses only the most recent two project readings %j', (readings, expected) => {
  render(<TranslationProvider>
    <ProjectActivityGraph activity={{ ...activity, workingSessionCounts: [...readings] }} />
  </TranslationProvider>)
  expect(screen.getByText('Last 24 hours')).toBeTruthy()
  expect(screen.getByText(expected)).toBeTruthy()
})

it('labels Feed by posting time and distinguishes the same hour on two dates', () => {
  vi.useFakeTimers({ toFake: ['Date'] })
  try {
    const end = new Date(2025, 6, 8, 10, 0)
    const start = new Date(2025, 6, 7, 10, 0)
    vi.setSystemTime(end)
    const card = (postedAt: Date) => <TranslationProvider>
      <ProjectActivityGraph postedAt={postedAt.toISOString()} activity={{ ...activity,
        activityStartsAt: start.toISOString(), workingSessionCounts: Array(49).fill(6), mergedAts: [] }} />
    </TranslationProvider>
    const { rerender } = render(card(end))
    expect(screen.getByRole('heading').textContent).toMatch(/^24 hours until 10:00/)
    expect(screen.getByText('6 at the end')).toBeTruthy()
    const hours = screen.getAllByRole('button')
    fireEvent.click(hours[0])
    expect(screen.getByRole('heading').textContent).toMatch(/^Yesterday, 10:00/)
    fireEvent.click(hours[24])
    expect(screen.getByRole('heading').textContent).toMatch(/^Today, 10:00/)
    fireEvent.click(hours[24])
    rerender(card(start))
    expect(screen.getByRole('heading').textContent).toMatch(/^24 hours until Yesterday, 10:00/)
  } finally { vi.useRealTimers() }
})

it('leaves a long sideways drag to the Feed card', () => {
  const onMove = vi.fn()
  render(<TranslationProvider>
    <div onPointerMove={onMove}><ProjectActivityGraph postedAt={activity.mergedAts[0]} activity={activity} /></div>
  </TranslationProvider>)
  const target = screen.getAllByRole('button')[0]
  fireEvent.pointerOver(target, { pointerType: 'mouse', buttons: 1 })
  expect(screen.getByRole('heading').textContent).toMatch(/^24 hours until/)
  fireEvent.pointerDown(target, { clientX: 260, clientY: 80, pointerType: 'touch' })
  fireEvent.pointerMove(target, { clientX: 20, clientY: 80, buttons: 1, pointerType: 'touch' })
  fireEvent.click(target, { detail: 1 })
  expect(onMove).toHaveBeenCalledOnce()
  expect(screen.queryByRole('button', { pressed: true })).toBeNull()
})

it('keeps the chosen hour, lists newest merges first, and moves by keyboard', () => {
  const mergedItems = activity.mergedAts.map((mergedAt, index) => ({
    itemLabel: '#' + index, itemTitle: 'Garden path', itemUrl: 'https://example.org/' + index, mergedAt,
  }))
  const { container } = render(<TranslationProvider>
    <ProjectActivityGraph activity={{ ...activity, mergedItems }} />
  </TranslationProvider>)
  expect(container.querySelectorAll('polyline')).toHaveLength(3)
  expect(container.querySelectorAll('.activity-bar')).toHaveLength(1)
  const button = screen.getByRole('button', { name: /Merged 2/ })
  fireEvent.click(button)
  fireEvent.pointerLeave(button)
  expect(screen.getAllByRole('link').map((link) => link.textContent)).toEqual(['#1', '#0'])
  fireEvent.keyDown(button, { key: 'ArrowRight' })
  expect(screen.getByText('0 in this hour')).toBeTruthy()
  expect(screen.queryByRole('link')).toBeNull()
  fireEvent.click(document.activeElement!)
  expect(screen.getByText('2 in 24 hours')).toBeTruthy()
})

it('keeps Feed presses in the graph and omits the merge plot with no changes', () => {
  const open = vi.fn()
  const { container } = render(<TranslationProvider>
    <div onClick={open}><ProjectActivityGraph postedAt={activity.mergedAts[0]} activity={{ ...activity, mergedAts: [] }} /></div>
  </TranslationProvider>)
  expect(container.querySelector('.activity-bars')).toBeNull()
  fireEvent.click(screen.getAllByRole('button')[0])
  expect(open).not.toHaveBeenCalled()
})

it('returns to the project cards from a session opened there', async () => {
  const session = {
    computer: 'desk',
    paneId: 'w1:p1',
    paneName: 'Sketch',
    codingAgentKind: 'codex',
    codingSessionId: 'draft',
    herdrSessionState: 'working',
    herdrAgentStatus: 'working',
    paneTitle: '',
    workingDirectory: '',
    transcriptPath: '',
    isWatched: false,
  }
  const teamProject = {
    project: { id: 'studio', projectName: 'Studio', factRows: [] },
    sessions: [
      {
        computerName: session.computer,
        paneId: session.paneId,
        sessionName: session.paneName,
        herdrSessionState: session.herdrSessionState,
        isLead: false,
      },
    ],
    shownQuestions: [],
  }
  vi.mocked(graphql).mockImplementation(async (document) => {
    if (document === CODING_TEAM_DOCUMENTS.GetCodingTeam)
      return {
        GetCodingTeam: {
          projects: [teamProject],
          computers: [{ computerName: session.computer, isAnswering: true }],
          accounts: [],
          assignments: [],
          otherSessions: [],
          waitingQuestionCount: 0,
        },
      }
    if (document === CODING_TEAM_DOCUMENTS.GetCodingProject)
      return { GetCodingProject: { teamProject, sinceAt: new Date(0).toISOString() } }
    if (document === HERDR_DOCUMENTS.ListAgentHerdrSessions)
      return { ListAgentHerdrSessions: { computerNames: ['desk'], failedComputerNames: [], sessions: [session] } }
    if (document === HERDR_DOCUMENTS.ReadAgentHerdrScreen)
      return { ReadAgentHerdrScreen: { herdrSession: session, screenText: 'busy' } }
    return { ReadAgentHerdrSession: { herdrSession: session, turns: [], isTruncated: false } }
  })
  render(
    <TranslationProvider>
      <ToastProvider>
        <MemoryRouter initialEntries={['/coding']}>
          <Routes>
            <Route path="/coding" element={<CodingTeamPage />} />
            <Route path="/coding/sessions" element={<CodingPage />} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </TranslationProvider>,
  )
  fireEvent.click(await screen.findByRole('button', { name: /Sketch/ }))
  fireEvent.click(await screen.findByRole('button', { name: 'Show the screen' }))
  await screen.findByText('busy')
  fireEvent.click(await screen.findByRole('button', { name: /^Back\b/ }))
  expect(await screen.findByRole('button', { name: 'Studio' })).toBeTruthy()
})
