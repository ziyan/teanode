import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import { graphql } from '../api'
import { IconButton } from '../components/iconButton'
import { PageHeadingActions, useHeadingActionSlot } from '../components/breadcrumb'
import { Loading } from '../components/common'
import { announceHerdrAsking } from '../components/herdrPresence'
import { HerdrSubagentsView } from '../components/herdrSubagents'
import { ConfirmDialog } from '../components/dialog'
import {
  HERDR_DOCUMENTS,
  HERDR_SESSION_FILES_DOCUMENT,
  HerdrOpenDialog,
  HerdrQuestionAnswer,
  HerdrSendForm,
  type HerdrDraft,
  HerdrStateTag,
  HerdrTurnFiles,
  HerdrTurnsList,
  codingAgentName,
  forgetHerdrSessions,
  listHerdrSessions,
  paneNameOf,
  type HerdrList,
  type HerdrSession,
  type HerdrSubagentsRead,
  type HerdrTurn,
  type HerdrTurnFile,
} from '../components/herdrSessions'
import {
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  CheckIcon,
  ComputerIcon,
  DocumentIcon,
  FolderIcon,
  GraphIcon,
  ListIcon,
  MoreIcon,
  PlusIcon,
  TerminalIcon,
} from '../components/icons'
import { MenuButton } from '../components/menuButton'
import { SegmentedControl } from '../components/segmentedControl'
import { SettingsEmpty } from '../components/settingsList'
import { Tooltip } from '../components/tooltip'
import { TerminalText } from '../components/terminalText'
import { useToast } from '../components/toast'
import { useTranslation } from '../i18n/i18n'

// The Coding page: the Claude Code and Codex sessions in herdr on the
// person's computers, a list down the left and the selected one beside it,
// its transcript or screen above a box to type into. Which session is
// selected is in the address, so a reload and Back land where the person was.
//
// The transcript and the list are read again while the page is in view: every
// 3 seconds for a session that is working or asking, every 15 for one that is
// idle, and the list every 5. Switching tabs here only changes what is
// viewed; "Show on computer" is what moves herdr's own screen.

// CAPTURE_CODING_SESSION asks the sources reading a coding tool's transcripts
// on a computer to read again now: the call the hooks make after each answer.
export const CAPTURE_CODING_SESSION = `mutation ($computerName: String!, $assistant: String!) {
  CaptureAgentCodingSession(computerName: $computerName, assistant: $assistant)
}`

// codingAssistantOf is the source type reading a coding agent's transcripts;
// null for a pane herdr has not yet told apart.
function codingAssistantOf(codingAgentKind: string): string | null {
  if (codingAgentKind === 'claude') return 'claude-code'
  if (codingAgentKind === 'codex') return 'codex'
  return null
}

const LIST_EVERY_MS = 5_000
const BUSY_EVERY_MS = 3_000
const IDLE_EVERY_MS = 15_000
const FIRST_TURN_COUNT = 50
const SHOW_TOOL_CALLS_KEY = 'teanode.coding.showToolCalls'
// How near the end counts as at the end, for following new turns.
const AT_END_PX = 48

interface TurnPage {
  turns: HerdrTurn[]
  isTruncated: boolean
  nextOffset?: number
}

// SessionRead is what one look at a session brings back: its turns when the
// transcript or files are shown, its screen or its agents otherwise.
interface SessionRead extends TurnPage {
  herdrSession: HerdrSession
  screenText: string
  subagentsRead: HerdrSubagentsRead | null
}

interface ExpandedHistory extends TurnPage {
  historyKey: string
  newestPage: SessionRead
}

type CodingView = 'turns' | 'agents' | 'files' | 'screen'

// codingViewOf is the view the address asks for; anything else is the turns.
function codingViewOf(word: string | null): CodingView {
  return word === 'screen' || word === 'agents' || word === 'files' ? word : 'turns'
}

function showToolCallsByPreference(): boolean {
  try {
    return localStorage.getItem(SHOW_TOOL_CALLS_KEY) !== '0'
  } catch {
    return true
  }
}

// Keep the turns the person loaded before the newest page. When a live page
// has moved past the entire window, keep the earlier turns in view until the
// person jumps to the latest page.
function withNewestTurns(history: ExpandedHistory, newestPage: SessionRead): ExpandedHistory {
  if (history.newestPage === newestPage) return history
  const firstId = newestPage.turns[0]?.turnId
  const boundary = firstId ? history.turns.findIndex((turn) => turn.turnId === firstId) : -1
  if (boundary < 0) return history
  return {
    ...history,
    newestPage,
    turns: [...history.turns.slice(0, boundary), ...newestPage.turns],
    isTruncated: boundary > 0 ? history.isTruncated : newestPage.isTruncated,
    nextOffset: newestPage.nextOffset === undefined ? undefined : newestPage.nextOffset + boundary,
  }
}

function newestFiles(turns: HerdrTurn[]): HerdrTurnFile[] {
  const files = new Map<string, HerdrTurnFile>()
  for (const turn of [...turns].reverse()) {
    for (const file of turn.turnFiles ?? []) {
      const key = file.filePath || file.herdrFileReference
      if (!files.has(key)) files.set(key, file)
    }
  }
  return [...files.values()]
}

// useVisiblePolling runs load now and then every everyMS, only while the page
// is in view, and stops when the page unmounts. The answer is kept per
// resetKey: a new key shows nothing until its first answer. A new refreshKey
// reads again at once and keeps what was read until then. The error is
// cleared when the resetKey changes, and stays the same object until a
// read succeeds, so a computer that stays unreachable is said once.
function useVisiblePolling<Answer>(
  load: () => Promise<Answer>,
  everyMS: number,
  resetKey: string,
  refreshKey = '',
): { data: Answer | null; error: unknown; reload: () => void } {
  const [entry, setEntry] = useState<{ key: string; value: Answer } | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [reloadCount, setReloadCount] = useState(0)
  const loadRef = useRef(load)
  loadRef.current = load
  // What failed for the last key says nothing of this one; a reload or a
  // refresh of the same key keeps it, so a failure is said once.
  const errorKey = useRef(resetKey)
  useEffect(() => {
    if (errorKey.current !== resetKey) {
      errorKey.current = resetKey
      setError(null)
    }
    let isStopped = false
    let isRunning = false
    // The first read is made even in a tab in the background, so the page
    // has something when it is looked at; only the repeats wait for it.
    let isRead = false
    const run = async () => {
      if (isRunning || (isRead && document.visibilityState !== 'visible')) return
      isRunning = true
      try {
        const value = await loadRef.current()
        if (isStopped) return
        setEntry((previous) =>
          previous && previous.key === resetKey && JSON.stringify(previous.value) === JSON.stringify(value)
            ? previous
            : { key: resetKey, value },
        )
        setError(null)
      } catch (caught) {
        if (!isStopped) setError((previous: unknown) => previous ?? caught)
      } finally {
        isRunning = false
        isRead = true
      }
    }
    void run()
    const timer = window.setInterval(() => void run(), everyMS)
    const onVisible = () => void run()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      isStopped = true
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [everyMS, resetKey, refreshKey, reloadCount])
  return {
    data: entry && entry.key === resetKey ? entry.value : null,
    error,
    reload: () => setReloadCount((count) => count + 1),
  }
}

interface WorkspaceGroup {
  key: string
  label: string
  sessions: HerdrSession[]
}

interface ComputerGroup {
  computer: string
  workspaces: WorkspaceGroup[]
}

// byTabOrder is tabs as herdr numbers them, the pane id where it does not.
function byTabOrder(left: HerdrSession, right: HerdrSession): number {
  return (
    (left.tabNumber ?? 0) - (right.tabNumber ?? 0) ||
    left.paneId.localeCompare(right.paneId, undefined, { numeric: true })
  )
}

// groupSessions is the sessions by computer, as the computers are named, then
// by workspace in herdr's workspace order, each with its tabs in tab order.
export function groupSessions(list: HerdrList): ComputerGroup[] {
  const computers = [...list.computerNames]
  for (const session of list.sessions) if (!computers.includes(session.computer)) computers.push(session.computer)
  // Computers by name, so each stays where the person last saw it.
  computers.sort((left, right) => left.localeCompare(right, undefined, { sensitivity: 'base' }))
  return computers
    .map((computer) => {
      const workspaces = new Map<string, WorkspaceGroup & { number: number }>()
      for (const session of list.sessions.filter((each) => each.computer === computer)) {
        const key = session.workspaceId ?? ''
        const group = workspaces.get(key) ?? {
          key,
          label: session.workspaceLabel ?? '',
          number: session.workspaceNumber ?? 0,
          sessions: [],
        }
        group.sessions.push(session)
        workspaces.set(key, group)
      }
      return {
        computer,
        workspaces: [...workspaces.values()]
          .sort((left, right) => left.number - right.number || left.label.localeCompare(right.label))
          .map((group) => ({ ...group, sessions: group.sessions.sort(byTabOrder) })),
      }
    })
    .filter((group) => group.workspaces.length > 0)
}

// sessionTitleOf is what a session is about: the title its coding agent
// gave its pane, unless that is only the shell's prompt (user@host: path),
// the workspace's name or the coding agent's, which say nothing of it.
function sessionTitleOf(session: HerdrSession): string {
  const title = session.paneTitle.trim()
  if (title === '' || /^[^\s@]+@[^\s:]+:/.test(title) || title === session.workspaceLabel) return ''
  if (title.toLowerCase() === codingAgentName(session.codingAgentKind).toLowerCase()) return ''
  return title
}

// rowLabelsOf is a session's row in the list: what it is about first, then
// which tab and coding agent it is. Without herdr's tabs (an older program
// on the computer), the pane's name says where it is.
function rowLabelsOf(session: HerdrSession): { title: string; detail: string } {
  const agent = codingAgentName(session.codingAgentKind)
  const where = session.tabLabel ? tabWordsOf(session.tabLabel) : session.workspaceId ? '' : session.paneName
  const title = sessionTitleOf(session)
  if (title) return { title, detail: [where, agent].filter(Boolean).join(' · ') }
  return { title: where || agent, detail: where ? agent : '' }
}

// tabWordsOf names a tab: herdr numbers unnamed tabs, and a bare number
// reads better as "tab 2".
function tabWordsOf(tabLabel: string): string {
  return /^\d+$/.test(tabLabel) ? `tab ${tabLabel}` : tabLabel
}

// tabLabelOf is a session's tab in the tab strip: herdr's label for the tab,
// then what the session is about.
function tabLabelOf(session: HerdrSession): string {
  return (
    [session.tabLabel, sessionTitleOf(session)].filter(Boolean).join(' ') || codingAgentName(session.codingAgentKind)
  )
}

function isSameSession(left: { computer: string; paneId: string }, right: { computer: string; paneId: string }) {
  return left.computer === right.computer && left.paneId === right.paneId
}

export function CodingPage() {
  const { t, plural } = useTranslation()
  const toast = useToast()
  const [parameters, setParameters] = useSearchParams()
  const selectedComputer = parameters.get('computer') ?? ''
  const selectedPaneId = parameters.get('pane') ?? ''
  const [isOpening, setOpening] = useState(false)
  const headingActionSlot = useHeadingActionSlot()
  // A session just opened, which the list does not name yet.
  const [justOpened, setJustOpened] = useState<HerdrSession | null>(null)
  // What has been typed into each session's box and not sent, kept while the
  // person looks at other sessions, for the life of the page.
  const [drafts, setDrafts] = useState<Record<string, HerdrDraft>>({})
  // The last session seen for the selection, kept while its computer does not
  // answer, so one failed poll does not close the view.
  const lastSelected = useRef<HerdrSession | null>(null)
  const list = useVisiblePolling(() => listHerdrSessions(true), LIST_EVERY_MS, 'list')
  // A draft goes with its session: once the session's computer answers
  // without it, the pane is closed, and a new session herdr puts in a pane
  // of the same id starts with an empty box.
  const listedNow = list.data
  useEffect(() => {
    if (!listedNow) return
    setDrafts((previous) => {
      const kept = Object.fromEntries(
        Object.entries(previous).filter(([draftKey]) => {
          const computer = draftKey.slice(0, draftKey.indexOf('/'))
          if (listedNow.failedComputerNames.includes(computer)) return true
          if (justOpened && `${justOpened.computer}/${justOpened.paneId}` === draftKey) return true
          return listedNow.sessions.some((session) => `${session.computer}/${session.paneId}` === draftKey)
        }),
      )
      return Object.keys(kept).length === Object.keys(previous).length ? previous : kept
    })
  }, [listedNow, justOpened])
  // A session just opened stands in for the list's row until the list has
  // it; after that the list says whether it is still open.
  useEffect(() => {
    if (justOpened && listedNow?.sessions.some((session) => isSameSession(session, justOpened))) setJustOpened(null)
  }, [listedNow, justOpened])
  // The rail's Coding row counts the sessions that ask; this page reads them
  // more often, so it says the count as it reads it.
  const askingNow = listedNow
    ? listedNow.sessions.filter((session) => session.herdrSessionState === 'asking').length
    : null
  useEffect(() => {
    if (askingNow !== null) announceHerdrAsking(askingNow)
  }, [askingNow])
  useEffect(() => {
    if (list.error) toast.failure(list.error, t('herdr.listFailed'))
  }, [list.error, toast, t])
  const failedKey = list.data?.failedComputerNames.join(', ') ?? ''
  useEffect(() => {
    if (failedKey) toast.failure(null, t('herdr.notAnswering', { computers: failedKey }))
  }, [failedKey, toast, t])

  // The computers folded away in the list, in the address like the rest of
  // where the person is.
  const closedComputers = (parameters.get('closed') ?? '').split(',').filter(Boolean)
  const select = (session: HerdrSession | null) => {
    const changed: Record<string, string> = {}
    if (session) {
      changed.computer = session.computer
      changed.pane = session.paneId
      const view = codingViewOf(parameters.get('view'))
      if (view !== 'turns') changed.view = view
    }
    if (closedComputers.length > 0) changed.closed = closedComputers.join(',')
    setParameters(changed)
  }
  // Asks for the computer's new sessions to be read now, once for each coding
  // tool it has sessions of, so the latest answers are searchable in a minute.
  const readNewSessions = async (computer: string, computerSessions: HerdrSession[]) => {
    const assistants = [
      ...new Set(
        computerSessions.flatMap((session) => {
          const assistant = codingAssistantOf(session.codingAgentKind)
          return assistant ? [assistant] : []
        }),
      ),
    ]
    if (assistants.length === 0) {
      toast.failure(null, t('herdr.noSourceReads', { computer }))
      return
    }
    // Each coding tool on its own, so one refused does not hide another read.
    const answers = await Promise.allSettled(
      assistants.map((assistant) =>
        graphql<{ CaptureAgentCodingSession: boolean }>(CAPTURE_CODING_SESSION, {
          computerName: computer,
          assistant,
        }),
      ),
    )
    const refused = answers.find((answer) => answer.status === 'rejected')
    const isAnyAsked = answers.some((answer) => answer.status === 'fulfilled' && answer.value.CaptureAgentCodingSession)
    if (isAnyAsked) toast.done(t('herdr.readingNewSessions', { computer }))
    if (refused) toast.failure(refused.reason, t('herdr.readNewSessionsFailed'))
    else if (!isAnyAsked) toast.failure(null, t('herdr.noSourceReads', { computer }))
  }

  const toggleComputer = (computer: string) => {
    const closed = closedComputers.includes(computer)
      ? closedComputers.filter((each) => each !== computer)
      : [...closedComputers, computer]
    const changed = new URLSearchParams(parameters)
    if (closed.length > 0) changed.set('closed', closed.join(','))
    else changed.delete('closed')
    setParameters(changed)
  }
  const listed = list.data?.sessions.find(
    (session) => session.computer === selectedComputer && session.paneId === selectedPaneId,
  )
  const isSelectedFailed = (list.data?.failedComputerNames ?? []).includes(selectedComputer)
  const remembered = lastSelected.current
  const selected =
    listed ??
    (justOpened && justOpened.computer === selectedComputer && justOpened.paneId === selectedPaneId
      ? justOpened
      : null) ??
    (isSelectedFailed && remembered && isSameSession(remembered, { computer: selectedComputer, paneId: selectedPaneId })
      ? remembered
      : null)
  lastSelected.current = selected
  const isReading = selectedPaneId !== ''
  const computerNames = list.data?.computerNames ?? []

  let listColumn: React.ReactNode
  if (list.data === null) listColumn = list.error ? null : <Loading />
  else if (computerNames.length === 0) listColumn = <SettingsEmpty>{t('herdr.noComputer')}</SettingsEmpty>
  else if (list.data.sessions.length === 0) {
    listColumn = <SettingsEmpty>{t('herdr.none', { computers: computerNames.join(', ') })}</SettingsEmpty>
  } else {
    listColumn = groupSessions(list.data).map((group) => {
      const sessions = group.workspaces.flatMap((workspace) => workspace.sessions)
      const askingCount = sessions.filter((session) => session.herdrSessionState === 'asking').length
      const workingCount = sessions.filter((session) => session.herdrSessionState === 'working').length
      // Folded whenever the person folded it, the open session's computer
      // too: beside the list the session stays on screen either way.
      const isClosed = closedComputers.includes(group.computer)
      return (
        <section key={group.computer} className="coding-computer">
          <h3>
            <button
              type="button"
              className="coding-computer-head"
              aria-expanded={!isClosed}
              onClick={() => toggleComputer(group.computer)}
            >
              {isClosed ? <ChevronRightIcon size={14} /> : <ChevronDownIcon size={14} />}
              <ComputerIcon size={16} />
              <span className="coding-computer-name">{group.computer}</span>
              <span className="coding-computer-counts muted">
                {[
                  askingCount > 0 ? t('herdr.askingCount', { count: askingCount }) : '',
                  workingCount > 0 ? t('herdr.workingCount', { count: workingCount }) : '',
                  plural(sessions.length, { one: 'herdr.sessionCountOne', other: 'herdr.sessionCountOther' }),
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            </button>
            <MenuButton
              label={t('herdr.computerActions', { computer: group.computer })}
              className="icon-button"
              icon={<MoreIcon />}
              render={(closeMenu) => (
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    closeMenu()
                    void readNewSessions(group.computer, sessions)
                  }}
                >
                  {t('herdr.readNewSessions')}
                </button>
              )}
            />
          </h3>
          {isClosed
            ? null
            : group.workspaces.map((workspace) => (
                <div key={workspace.key} className="coding-workspace">
                  {workspace.label ? (
                    <h4>
                      <FolderIcon size={14} />
                      {workspace.label}
                    </h4>
                  ) : null}
                  {workspace.sessions.map((session) => (
                    <button
                      key={session.paneId}
                      type="button"
                      className={
                        isSameSession(session, { computer: selectedComputer, paneId: selectedPaneId })
                          ? 'coding-row active'
                          : 'coding-row'
                      }
                      aria-current={
                        isSameSession(session, { computer: selectedComputer, paneId: selectedPaneId })
                          ? 'true'
                          : undefined
                      }
                      onClick={() => select(session)}
                    >
                      <span className="coding-row-text">
                        <strong>{rowLabelsOf(session).title}</strong>
                        {rowLabelsOf(session).detail ? (
                          <span className="muted">{rowLabelsOf(session).detail}</span>
                        ) : null}
                      </span>
                      {session.question ? (
                        <span className="coding-question-mark" role="img" aria-label={t('herdr.hasQuestion')}>
                          ?
                        </span>
                      ) : null}
                      <HerdrStateTag session={session} />
                    </button>
                  ))}
                </div>
              ))}
        </section>
      )
    })
  }

  const openButton = (
    <button type="button" className="with-icon" onClick={() => setOpening(true)}>
      <PlusIcon size={16} />
      {t('herdr.open')}
    </button>
  )

  return (
    <div className="coding-frame">
      <div className={isReading ? 'coding-split reading' : 'coding-split'}>
        <div className="coding-list">
          {/* The page's one action, level with its title; on a phone, whose
              bar carries the title, at the top of the list it opens into. */}
          {computerNames.length > 0 ? (
            headingActionSlot ? (
              <PageHeadingActions>{openButton}</PageHeadingActions>
            ) : (
              <div className="coding-toolbar">{openButton}</div>
            )
          ) : null}
          <div className="coding-list-rows">{listColumn}</div>
        </div>
        <div className="coding-pane">
          {selected ? (
            <CodingSession
              key={`${selected.computer}/${selected.paneId}`}
              session={selected}
              siblings={(list.data?.sessions ?? []).filter(
                (each) =>
                  each.computer === selected.computer &&
                  (each.workspaceId ?? '') === (selected.workspaceId ?? '') &&
                  (selected.workspaceId ?? '') !== '',
              )}
              draft={drafts[`${selected.computer}/${selected.paneId}`]}
              onDraftChange={(draft) => {
                const draftKey = `${selected.computer}/${selected.paneId}`
                setDrafts((previous) => ({ ...previous, [draftKey]: draft }))
              }}
              onSelect={select}
              onBack={() => select(null)}
              onChanged={list.reload}
              onOpened={(session) => {
                setJustOpened(session)
                select(session)
                list.reload()
              }}
            />
          ) : isReading && list.data !== null ? (
            <div className="coding-gone">
              <IconButton
                className="coding-back"
                label={t('herdr.back')}
                icon={<ChevronLeftIcon />}
                onClick={() => select(null)}
              />
              <p className="muted">{t('herdr.sessionGone')}</p>
            </div>
          ) : isReading ? (
            <Loading />
          ) : computerNames.length > 0 ? (
            <div className="mailbox-pane-placeholder">
              <span>{t('herdr.chooseSession')}</span>
            </div>
          ) : null}
        </div>
      </div>
      {isOpening ? (
        <HerdrOpenDialog
          computerNames={computerNames}
          onOpened={(session) => {
            setOpening(false)
            setJustOpened(session)
            select(session)
            list.reload()
          }}
          onClose={() => setOpening(false)}
        />
      ) : null}
    </div>
  )
}

// CodingSession is one selected session: its header with what can be done
// to it, the tabs of its workspace, a choice of transcript or screen, the
// question it asks, and the box to type into.
function CodingSession({
  session,
  siblings,
  draft,
  onDraftChange,
  onSelect,
  onBack,
  onChanged,
  onOpened,
}: {
  session: HerdrSession
  siblings: HerdrSession[]
  draft: HerdrDraft | undefined
  onDraftChange: (draft: HerdrDraft) => void
  onSelect: (session: HerdrSession) => void
  onBack: () => void
  onChanged: () => void
  onOpened: (session: HerdrSession) => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [latest, setLatest] = useState(session)
  const [parameters, setParameters] = useSearchParams()
  const view = codingViewOf(parameters.get('view'))
  const setView = (next: CodingView) => {
    const changed = new URLSearchParams(parameters)
    if (next === 'turns') changed.delete('view')
    else changed.set('view', next)
    setParameters(changed)
  }
  const [shouldShowToolCalls, setShouldShowToolCalls] = useState(showToolCallsByPreference)
  const [expandedHistory, setExpandedHistory] = useState<ExpandedHistory | null>(null)
  const [olderRequestKey, setOlderRequestKey] = useState<string | null>(null)
  const olderRequest = useRef<AbortController | null>(null)
  const detailRequests = useRef<AbortController | null>(null)
  const isTranscriptView = view === 'turns' || view === 'files'
  const herdrTurnFilter =
    view === 'files' ? 'files' : view === 'turns' && !shouldShowToolCalls ? 'conversation' : undefined
  const historyDocument = view === 'files' ? HERDR_SESSION_FILES_DOCUMENT : HERDR_DOCUMENTS.ReadAgentHerdrSession
  const historyKey = `${session.computer}/${session.paneId}/${session.codingSessionId}:${view}:${herdrTurnFilter ?? ''}`
  const historyKeyRef = useRef(historyKey)
  historyKeyRef.current = historyKey
  useEffect(() => {
    const controller = new AbortController()
    detailRequests.current = controller
    return () => {
      controller.abort()
      olderRequest.current?.abort()
    }
  }, [historyKey])
  // Each tool call's input and result are most of a read's size, so they
  // are read only once the person opens a tool call.
  const [isToolDetailWanted, setToolDetailWanted] = useState(false)
  const [isClosing, setClosing] = useState(false)
  const [isClosingBusy, setClosingBusy] = useState(false)
  useEffect(() => setLatest(session), [session])
  const latestRef = useRef(latest)
  latestRef.current = latest
  // The chosen tab is scrolled into the strip's view: this view is drawn
  // anew for each session, so the strip would otherwise start at its first
  // tab, with the one chosen far along it out of sight.
  const tabStrip = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const strip = tabStrip.current
    const chosen = strip?.querySelector<HTMLElement>('[aria-selected="true"]')
    if (!strip || !chosen) return
    const stripBox = strip.getBoundingClientRect()
    const chosenBox = chosen.getBoundingClientRect()
    const margin = 24
    if (chosenBox.left < stripBox.left) strip.scrollLeft += chosenBox.left - stripBox.left - margin
    else if (chosenBox.right > stripBox.right) strip.scrollLeft += chosenBox.right - stripBox.right + margin
  }, [latest.computer, latest.paneId, siblings.length])

  // The agents change under an idle session too, as they finish.
  const everyMS =
    view === 'agents' ||
    (view !== 'files' && (latest.herdrSessionState === 'working' || latest.herdrSessionState === 'asking'))
      ? BUSY_EVERY_MS
      : IDLE_EVERY_MS
  const read = useVisiblePolling<SessionRead>(
    async () => {
      // A session that has not said anything yet has no history to read:
      // its transcript is empty, which is not a failure.
      if (isTranscriptView && !latestRef.current.transcriptPath) {
        return { herdrSession: latestRef.current, turns: [], isTruncated: false, screenText: '', subagentsRead: null }
      }
      if (view === 'agents') {
        const response = await graphql<{ ReadAgentHerdrSubagents: HerdrSubagentsRead }>(
          HERDR_DOCUMENTS.ReadAgentHerdrSubagents,
          { computer: session.computer, paneId: session.paneId },
        )
        const subagentsRead = response.ReadAgentHerdrSubagents
        return {
          herdrSession: subagentsRead.herdrSession,
          turns: [],
          isTruncated: false,
          screenText: '',
          subagentsRead,
        }
      }
      if (isTranscriptView) {
        const response = await graphql<{
          ReadAgentHerdrSession: TurnPage & { herdrSession: HerdrSession }
        }>(historyDocument, {
          computer: session.computer,
          paneId: session.paneId,
          turnCount: FIRST_TURN_COUNT,
          herdrTurnFilter,
          shouldIncludeToolDetail: view === 'turns' ? shouldShowToolCalls && isToolDetailWanted : undefined,
        })
        return { ...response.ReadAgentHerdrSession, screenText: '', subagentsRead: null }
      }
      const response = await graphql<{ ReadAgentHerdrScreen: { herdrSession: HerdrSession; screenText: string } }>(
        HERDR_DOCUMENTS.ReadAgentHerdrScreen,
        { computer: session.computer, paneId: session.paneId, shouldKeepColor: true },
      )
      return { ...response.ReadAgentHerdrScreen, turns: [], isTruncated: false, subagentsRead: null }
    },
    everyMS,
    historyKey,
    String(isToolDetailWanted),
  )
  const readSession = read.data?.herdrSession
  useEffect(() => {
    if (readSession) setLatest(readSession)
  }, [readSession])
  useEffect(() => {
    if (read.error) toast.failure(read.error, t('herdr.readFailed'))
  }, [read.error, toast, t])
  const reloadRead = read.reload

  // Follow the end of the transcript while the person is at it, and keep
  // their place when earlier turns are added above.
  const scroller = useRef<HTMLDivElement>(null)
  const isAtEnd = useRef(true)
  const placeToKeep = useRef<{ height: number; top: number } | null>(null)
  const shown = read.data
  const visibleExpandedHistory =
    expandedHistory?.historyKey === historyKey && shown && isTranscriptView
      ? withNewestTurns(expandedHistory, shown)
      : null
  const history = visibleExpandedHistory ?? shown
  const hasNewerTurns = Boolean(visibleExpandedHistory && visibleExpandedHistory.newestPage !== shown)
  const historyRef = useRef({ history, shown, visibleExpandedHistory })
  historyRef.current = { history, shown, visibleExpandedHistory }
  useEffect(() => {
    if (!shown || !isTranscriptView) return
    setExpandedHistory((previous) => (previous?.historyKey === historyKey ? withNewestTurns(previous, shown) : null))
  }, [shown, isTranscriptView, historyKey])
  useLayoutEffect(() => {
    placeToKeep.current = null
    isAtEnd.current = true
    if (scroller.current && view === 'files') scroller.current.scrollTop = 0
  }, [historyKey, view])
  // A question that arrives is scrolled to, wherever the person was.
  const questionFingerprint = latest.question?.questionFingerprint
  useLayoutEffect(() => {
    const element = scroller.current
    if (!element || !questionFingerprint || view === 'files') return
    element.scrollTop = element.scrollHeight
    isAtEnd.current = true
  }, [questionFingerprint, view])
  useLayoutEffect(() => {
    const element = scroller.current
    if (!element) return
    if (placeToKeep.current) {
      element.scrollTop = element.scrollHeight - placeToKeep.current.height + placeToKeep.current.top
      placeToKeep.current = null
    } else if (isAtEnd.current && !hasNewerTurns && view !== 'agents' && view !== 'files') {
      element.scrollTop = element.scrollHeight
    }
  }, [shown, expandedHistory, hasNewerTurns, latest.herdrSessionState, view])

  const showEarlier = async () => {
    if (!history?.isTruncated || !shown || olderRequest.current?.signal.aborted === false) return
    // Hold this window from the moment the person asks to go farther back.
    if (!visibleExpandedHistory) setExpandedHistory({ ...history, newestPage: shown, historyKey })
    const beforeTurnId = history.turns[0]?.turnId
    const controller = new AbortController()
    olderRequest.current = controller
    setOlderRequestKey(historyKey)
    try {
      const { ReadAgentHerdrSession: earlier } = await graphql<{ ReadAgentHerdrSession: TurnPage }>(
        historyDocument,
        {
          computer: session.computer,
          paneId: session.paneId,
          turnCount: FIRST_TURN_COUNT,
          beforeTurnId,
          offset: beforeTurnId
            ? undefined
            : (history.nextOffset ?? history.turns.filter((turn) => !turn.isQueued).length),
          herdrTurnFilter,
          shouldIncludeToolDetail: view === 'turns' ? shouldShowToolCalls && isToolDetailWanted : undefined,
        },
        controller.signal,
      )
      const { history: current, shown: newestPage, visibleExpandedHistory: visible } = historyRef.current
      if (controller.signal.aborted || historyKeyRef.current !== historyKey || !current || !newestPage) return
      // A very busy session can move past the anchor while the older page
      // is being read. The new window can be paged from its own anchor.
      if (beforeTurnId && current.turns[0]?.turnId !== beforeTurnId) return
      const element = scroller.current
      if (element && view === 'turns') {
        placeToKeep.current = { height: element.scrollHeight, top: element.scrollTop }
      }
      setExpandedHistory({
        historyKey,
        newestPage: visible?.newestPage ?? newestPage,
        turns: [...earlier.turns, ...current.turns],
        isTruncated: earlier.isTruncated,
        nextOffset: earlier.nextOffset,
      })
    } catch (caught) {
      if (!controller.signal.aborted && historyKeyRef.current === historyKey) {
        toast.failure(caught, t('herdr.readFailed'))
      }
    } finally {
      if (olderRequest.current === controller) {
        olderRequest.current = null
        setOlderRequestKey(null)
      }
    }
  }

  const showLatest = () => {
    olderRequest.current?.abort()
    placeToKeep.current = null
    isAtEnd.current = true
    setExpandedHistory(null)
    if (view === 'files' && scroller.current) scroller.current.scrollTop = 0
  }

  const showToolDetail = async (turn: HerdrTurn) => {
    if (!turn.turnId || shown?.turns.some((newest) => newest.turnId === turn.turnId)) {
      setToolDetailWanted(true)
      return
    }
    // Ask for the one older call, immediately before its successor.
    const turnIndex = history?.turns.findIndex((older) => older.turnId === turn.turnId) ?? -1
    const beforeTurnId = turnIndex >= 0 ? history?.turns[turnIndex + 1]?.turnId : undefined
    const signal = detailRequests.current?.signal
    if (!beforeTurnId || !signal) return
    try {
      const { ReadAgentHerdrSession: detail } = await graphql<{ ReadAgentHerdrSession: TurnPage }>(
        HERDR_DOCUMENTS.ReadAgentHerdrSession,
        {
          computer: session.computer,
          paneId: session.paneId,
          turnCount: 1,
          beforeTurnId,
          shouldIncludeToolDetail: true,
        },
        signal,
      )
      const answered = detail.turns.find((older) => older.turnId === turn.turnId)
      if (!answered || signal.aborted) return
      setExpandedHistory((previous) =>
        previous?.historyKey === historyKey
          ? { ...previous, turns: previous.turns.map((older) => (older.turnId === answered.turnId ? answered : older)) }
          : previous,
      )
    } catch (caught) {
      if (!signal.aborted) toast.failure(caught, t('herdr.readFailed'))
    }
  }

  const toggleToolCalls = () => {
    const shouldShow = !shouldShowToolCalls
    setShouldShowToolCalls(shouldShow)
    try {
      localStorage.setItem(SHOW_TOOL_CALLS_KEY, shouldShow ? '1' : '0')
    } catch {
      // The current page can still show the person's choice.
    }
  }

  const focus = async () => {
    try {
      const response = await graphql<{ FocusAgentHerdrSession: HerdrSession }>(HERDR_DOCUMENTS.FocusAgentHerdrSession, {
        computer: latest.computer,
        paneId: latest.paneId,
      })
      setLatest(response.FocusAgentHerdrSession)
      toast.done(t('herdr.shownOnComputer', { pane: paneNameOf(latest), computer: latest.computer }))
      onChanged()
    } catch (caught) {
      toast.failure(caught, t('herdr.focusFailed'))
    }
  }

  const watch = async () => {
    try {
      // No conversation named: the server wakes the main one.
      const response = await graphql<{ WatchAgentHerdrSession: HerdrSession }>(HERDR_DOCUMENTS.WatchAgentHerdrSession, {
        computer: latest.computer,
        paneId: latest.paneId,
      })
      setLatest(response.WatchAgentHerdrSession)
      toast.done(t('herdr.watching', { pane: paneNameOf(latest) }))
      onChanged()
    } catch (caught) {
      toast.failure(caught, t('herdr.watchFailed'))
    }
  }

  const close = async () => {
    setClosingBusy(true)
    try {
      await graphql(HERDR_DOCUMENTS.CloseAgentHerdrSession, { computer: latest.computer, paneId: latest.paneId })
      toast.done(t('herdr.closed', { pane: paneNameOf(latest) }))
      forgetHerdrSessions()
      onChanged()
      const next = siblings.find((each) => !isSameSession(each, latest))
      if (next) onSelect(next)
      else onBack()
    } catch (caught) {
      toast.failure(caught, t('herdr.closeFailed'))
      setClosing(false)
    } finally {
      setClosingBusy(false)
    }
  }

  const openBeside = async (codingAgentKind: 'claude' | 'codex') => {
    try {
      const response = await graphql<{ OpenAgentHerdrSession: HerdrSession }>(HERDR_DOCUMENTS.OpenAgentHerdrSession, {
        computer: latest.computer,
        paneId: latest.paneId,
        codingAgentKind,
      })
      forgetHerdrSessions()
      toast.done(t('herdr.opened', { pane: paneNameOf(response.OpenAgentHerdrSession) }))
      onOpened(response.OpenAgentHerdrSession)
    } catch (caught) {
      toast.failure(caught, t('herdr.openFailed'))
    }
  }

  const tabs = siblings.length > 0 ? [...siblings].sort(byTabOrder) : [latest]
  const agentKinds: ('claude' | 'codex')[] =
    latest.codingAgentKind === 'codex' ? ['codex', 'claude'] : ['claude', 'codex']
  const isWorking = latest.herdrSessionState === 'working'
  const viewChoices: { view: CodingView; label: string; icon: React.ReactNode }[] = [
    { view: 'turns', label: t('herdr.showTurns'), icon: <ListIcon size={16} /> },
    { view: 'agents', label: t('herdr.showAgents'), icon: <GraphIcon size={16} /> },
    { view: 'files', label: t('herdr.showFiles'), icon: <DocumentIcon size={16} /> },
    { view: 'screen', label: t('herdr.showScreen'), icon: <TerminalIcon size={16} /> },
  ]
  const files = view === 'files' && history ? newestFiles(history.turns) : []
  const isReadingOlder = olderRequestKey === historyKey

  return (
    <div className="coding-session">
      <header className="coding-header">
        <IconButton className="coding-back" label={t('herdr.back')} icon={<ChevronLeftIcon />} onClick={onBack} />
        <div className="coding-header-text">
          <h2>{latest.workspaceLabel || paneNameOf(latest)}</h2>
          {/* The state sits with where the session is, so the actions share
              the title's row and the header stays one row on a phone. */}
          <p className="muted">
            <HerdrStateTag session={latest} />
            <span>{latest.computer}</span>
            {latest.workingDirectory ? <span className="mono">{latest.workingDirectory}</span> : null}
          </p>
        </div>
        {/* Used now and then, so behind one button rather than a row. */}
        <Tooltip label={t('herdr.moreActions')}>
          <MenuButton
            label={t('herdr.moreActions')}
            className="icon-button"
            icon={<MoreIcon />}
            render={(closeMenu) => (
              <>
                <button
                  type="button"
                  role="menuitemcheckbox"
                  aria-checked={shouldShowToolCalls}
                  onClick={() => {
                    closeMenu()
                    toggleToolCalls()
                  }}
                >
                  <span className="menu-check" aria-hidden="true">
                    {shouldShowToolCalls ? <CheckIcon size={14} /> : null}
                  </span>
                  {t('agentDrawer.showTools')}
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    closeMenu()
                    void focus()
                  }}
                >
                  {t('herdr.showOnComputer')}
                </button>
                {latest.isWatched ? null : (
                  <button
                    type="button"
                    role="menuitem"
                    onClick={() => {
                      closeMenu()
                      void watch()
                    }}
                  >
                    {t('herdr.watch')}
                  </button>
                )}
                <button
                  type="button"
                  role="menuitem"
                  className="danger"
                  disabled={isWorking}
                  title={isWorking ? t('herdr.closeWhileWorking') : undefined}
                  onClick={() => {
                    closeMenu()
                    setClosing(true)
                  }}
                >
                  {t('herdr.closeSession')}
                </button>
              </>
            )}
          />
        </Tooltip>
      </header>
      <div className="coding-tabstrip">
        <div ref={tabStrip} className="tabs herdr-tabs" role="tablist">
          {tabs.map((tab) => (
            <button
              key={tab.paneId}
              type="button"
              role="tab"
              aria-selected={isSameSession(tab, latest)}
              className={isSameSession(tab, latest) ? 'active' : ''}
              title={tabLabelOf(tab)}
              onClick={() => onSelect(tab)}
            >
              <span className="herdr-tab-label">{tabLabelOf(tab)}</span>
              <span className={tab.isTabFocused ? 'herdr-onscreen' : 'herdr-onscreen reserved'}>
                {tab.isTabFocused ? <span className="visually-hidden">{t('herdr.onScreen')}</span> : null}
              </span>
            </button>
          ))}
        </div>
        <Tooltip label={t('herdr.newTab')}>
          <MenuButton
            label={t('herdr.newTab')}
            className="icon-button"
            icon={<PlusIcon />}
            disabled={!latest.workspaceId}
            render={(closeMenu) =>
              agentKinds.map((kind) => (
                <button
                  key={kind}
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    closeMenu()
                    void openBeside(kind)
                  }}
                >
                  {codingAgentName(kind)}
                </button>
              ))
            }
          />
        </Tooltip>
      </div>
      {/* Turns, agents, files or the screen, by one switch floating over the
          top right of what is shown, rather than a row of its own. */}
      <div className="coding-body">
        <SegmentedControl
          size="compact"
          className="coding-view-switch"
          label={t('herdr.viewGroup')}
          selectedKey={view}
          onSelect={setView}
          options={viewChoices.map((choice) => ({
            key: choice.view,
            label: choice.icon,
            accessibleLabel: choice.label,
            tooltip: choice.label,
          }))}
        />
        <div
          ref={scroller}
          className={
            view === 'screen'
              ? 'coding-scroll showing-screen'
              : view === 'agents'
                ? 'coding-scroll showing-agents'
                : view === 'files'
                  ? 'coding-scroll showing-files'
                  : 'coding-scroll showing-turns'
          }
          onScroll={(event) => {
            const element = event.currentTarget
            isAtEnd.current = element.scrollHeight - element.scrollTop - element.clientHeight < AT_END_PX
          }}
        >
          {shown === null ? (
            read.error ? null : (
              <Loading />
            )
          ) : view === 'screen' ? (
            <TerminalText className="herdr-screen" text={shown.screenText} />
          ) : view === 'agents' ? (
            shown.subagentsRead ? (
              <HerdrSubagentsView read={shown.subagentsRead} />
            ) : null
          ) : view === 'files' ? (
            <>
              {hasNewerTurns ? (
                <button type="button" className="coding-page-button" onClick={showLatest}>
                  {t('herdr.showLatest')}
                </button>
              ) : null}
              {files.length === 0 ? (
                <p className="coding-empty muted">{t('herdr.noFiles')}</p>
              ) : (
                <HerdrTurnFiles files={files} asRows />
              )}
              {history?.isTruncated ? (
                <button
                  type="button"
                  className="coding-page-button"
                  disabled={isReadingOlder}
                  onClick={() => void showEarlier()}
                >
                  {t('herdr.earlierFiles')}
                </button>
              ) : null}
            </>
          ) : (
            <>
              {history?.isTruncated ? (
                <button
                  type="button"
                  className="coding-page-button"
                  disabled={isReadingOlder}
                  onClick={() => void showEarlier()}
                >
                  {t('herdr.earlierTurns')}
                </button>
              ) : null}
              {history?.turns.length === 0 ? (
                <p className="coding-empty muted">{t('herdr.noTurns')}</p>
              ) : (
                <HerdrTurnsList turns={history?.turns ?? []} onWantToolDetail={(turn) => void showToolDetail(turn)} />
              )}
              {hasNewerTurns ? (
                <button type="button" className="coding-page-button" onClick={showLatest}>
                  {t('herdr.showLatest')}
                </button>
              ) : null}
              {/* As the agent drawer's dots while it answers, for as long
                as the session works. */}
              {isWorking ? (
                <Tooltip label={t('herdr.workingNow')}>
                  <div className="agent-line thinking coding-working" role="status" aria-label={t('herdr.workingNow')}>
                    <span className="agent-dots" aria-hidden="true">
                      <i />
                      <i />
                      <i />
                    </span>
                  </div>
                </Tooltip>
              ) : null}
            </>
          )}
          {/* The question is the end of the conversation, and scrolls with it,
            rather than a panel that leaves a phone's transcript a sliver. */}
          {latest.question ? (
            <div className="coding-question">
              <HerdrQuestionAnswer
                key={latest.question.questionFingerprint}
                session={latest}
                question={latest.question}
                onAnswered={(after) => {
                  if (after) setLatest(after)
                  if (hasNewerTurns) showLatest()
                  isAtEnd.current = true
                  reloadRead()
                  onChanged()
                }}
              />
            </div>
          ) : null}
        </div>
      </div>
      {/* Nothing can be sent while the session asks, and the question takes
          a typed answer of its own, so the box gives its room to it. */}
      <div className="coding-composer" hidden={Boolean(latest.question)}>
        <HerdrSendForm
          session={latest}
          draft={draft ?? { text: '', pending: [] }}
          onDraftChange={onDraftChange}
          onSent={(after) => {
            setLatest(after)
            if (hasNewerTurns) showLatest()
            isAtEnd.current = true
            reloadRead()
            onChanged()
          }}
        />
      </div>
      {isClosing ? (
        <ConfirmDialog
          title={t('herdr.closeTitle')}
          body={
            <p>
              {t('herdr.closeBody', {
                agent: codingAgentName(latest.codingAgentKind),
                pane: paneNameOf(latest),
                computer: latest.computer,
              })}
            </p>
          }
          confirmLabel={t('herdr.closeSession')}
          busy={isClosingBusy}
          onConfirm={() => void close()}
          onClose={() => setClosing(false)}
        />
      ) : null}
    </div>
  )
}
