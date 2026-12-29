import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'

import { graphql } from '../api'
import { CodingOverviewStrip, ProjectActivityGraph } from '../components/codingStatus'
import { CODING_TEAM_DOCUMENTS } from '../components/codingTeam'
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

it('shows when the last exhausted window resets', () => {
  const shortReset = new Date(0)
  const weekReset = new Date(6 * 3_600_000)
  render(
    <TranslationProvider>
      <MemoryRouter>
        <CodingOverviewStrip
          computers={[]}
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
              isUsedUp: true,
              usedUpUntil: weekReset.toISOString(),
              usageWindows: [
                { windowMinutes: 300, usedPercent: 100, resetsAt: shortReset.toISOString(), hasReset: false },
                { windowMinutes: 10080, usedPercent: 100, resetsAt: weekReset.toISOString(), hasReset: false },
              ],
            },
          ]}
        />
      </MemoryRouter>
    </TranslationProvider>,
  )
  expect(screen.getByTitle(/^back /).title).toBe(
    'back ' + weekReset.toLocaleTimeString('en', { hour: 'numeric', minute: '2-digit' }),
  )
})

it('places two merges in the final half hour at their respective times', () => {
  const { container } = render(
    <TranslationProvider>
      <ProjectActivityGraph
        activity={{
          activityStartsAt: new Date(0).toISOString(),
          activityStepMinutes: 30,
          workingSessionCounts: Array(48).fill(2),
          mergedAts: [1414, 1436].map((minutes) => new Date(minutes * 60_000).toISOString()),
        }}
      />
    </TranslationProvider>,
  )
  const markers = container.querySelectorAll<HTMLElement>('.project-status-merge')
  expect(markers).toHaveLength(2)
  expect(parseFloat(markers[0].style.left)).toBeCloseTo((1414 / 1440) * 100)
  expect(parseFloat(markers[1].style.left)).toBeCloseTo((1436 / 1440) * 100)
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
