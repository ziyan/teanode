import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { graphql } from '../api'
import { Loading, Tag, formatBytes } from './common'
import { isSendKey } from './composerKeys'
import { ArrowUpIcon, CheckIcon, CloseIcon, DocumentIcon, MicrophoneIcon, PaperclipIcon, PictureIcon, StopIcon } from './icons'
import { fileTypeLabelOf } from './feedMediaLayout'
import { FilePreviewLink } from './filePreview'
import { ConfirmDialog, FormDialog } from './dialog'
import { Markdown } from './markdown'
import { SettingsEmpty, SettingsSection } from './settingsList'
import { useQuestionDraft } from './codingQuestionDrafts'
import { useToast } from './toast'
import { useQuery } from './useQuery'
import { useTranslation } from '../i18n/i18n'
import { uploadFiles } from '../upload'
import { useDictation, useVoiceAvailability } from '../voice/useDictation'
import { IconButton } from './iconButton'

// The person's herdr sessions: the Claude Code and Codex sessions they keep
// in herdr's panes, on each attached computer, which their agent works in
// beside them. The same operations as the agent's herdr tool and as
// `teanode computer herdr`, through the documents below, which a test checks
// name the operations the command line uses.
//
// The program on each computer decides each session's state and recognizes
// the question it waits on; this shows them, and answers a question with the
// option the person taps. An answer carries the question's fingerprint, so
// one tapped after the question was answered at the keyboard is refused
// rather than pressed into whatever came next.

export type HerdrSessionState = 'idle' | 'working' | 'asking' | 'unknown'

export interface HerdrQuestionOption {
  optionNumber: number
  optionLabel: string
  optionDescription: string
  // choice, freeText (it takes typed text) or chat.
  herdrOptionKind: 'choice' | 'freeText' | 'chat'
}

export interface HerdrQuestion {
  questionFingerprint: string
  herdrQuestionKind: 'question' | 'toolApproval' | 'planApproval'
  questionText: string
  isMultipleChoice: boolean
  isFromTranscript: boolean
  options: HerdrQuestionOption[]
}

export interface HerdrSession {
  computer: string
  paneId: string
  // The pane as the person finds it in herdr: workspace, tab, agent.
  paneName: string
  codingAgentKind: string
  codingSessionId: string
  currentTurnId?: string
  herdrSessionState: HerdrSessionState
  herdrAgentStatus: string
  paneTitle: string
  workingDirectory: string
  transcriptPath: string
  isWatched: boolean
  // Where herdr keeps the pane: its workspace and its tab, numbered as herdr
  // numbers them. Left out by a computer whose program does not report them.
  workspaceId?: string
  workspaceLabel?: string
  workspaceNumber?: number
  tabId?: string
  tabLabel?: string
  tabNumber?: number
  // Herdr shows this session's tab on the computer's screen now.
  isTabFocused?: boolean
  // What the coding agent suggests to say next, while it is idle.
  suggestedText?: string
  question?: HerdrQuestion | null
}

export interface HerdrList {
  computerNames: string[]
  // The computers that did not answer, whose sessions are not listed.
  failedComputerNames: string[]
  sessions: HerdrSession[]
  // The questions of the coding projects that wait on the person now.
  shownQuestionCount?: number
}

export interface HerdrTurn {
  turnId?: string
  herdrTurnRole: 'person' | 'agent' | 'tool'
  turnText: string
  turnAt?: string | null
  // A tool call's whole input and what the tool answered, when the read
  // asked for them.
  toolInputText?: string
  toolResultText?: string
  // Whether a tool call has an input or a result, which a read asking for
  // the detail brings.
  hasToolDetail?: boolean
  // The pictures the turn holds and the files on its computer it named,
  // without their bytes; left out by a computer whose program predates them.
  turnFiles?: HerdrTurnFile[]
  // A prompt typed through TeaNode that the session has not taken yet.
  isQueued?: boolean
}

// HerdrTurnFile is a picture a turn holds or a file it names. fileUrl reads
// it whole from its computer, served to be looked at; thumbnailUrl, for a
// picture, a small preview.
export interface HerdrTurnFile {
  herdrFileReference: string
  fileName: string
  fileContentType: string
  fileByteCount: number
  fileCreatedAt?: string | null
  fileModifiedAt?: string | null
  // Where the file is on the computer; empty for a picture the history holds.
  filePath: string
  fileUrl: string
  thumbnailUrl: string
}

export type HerdrSubagentState = 'running' | 'done' | 'stopped'

// HerdrSubagent is one agent a session started, or one an agent started.
export interface HerdrSubagent {
  subagentId: string
  // Empty when the session itself started it.
  parentSubagentId?: string | null
  subagentType: string
  subagentName?: string | null
  taskText: string
  modelName: string
  subagentState: HerdrSubagentState
  spawnDepth: number
  startedAt?: string | null
  endedAt?: string | null
  // Most used first.
  toolNames: string[]
  toolCallCount: number
}

// HerdrSubagentsRead is the agents of a session's current request.
export interface HerdrSubagentsRead {
  herdrSession: HerdrSession
  sessionModelName: string
  requestStartedAt?: string | null
  isTruncated: boolean
  subagents: HerdrSubagent[]
}

// The fields of a session, the same as the command line's
// client.HerdrSessionFields.
const SESSION_FIELDS = `computer paneId paneName codingAgentKind codingSessionId currentTurnId herdrSessionState herdrAgentStatus paneTitle workingDirectory transcriptPath isWatched suggestedText workspaceId workspaceLabel workspaceNumber tabId tabLabel tabNumber isTabFocused
  question { questionFingerprint herdrQuestionKind questionText isMultipleChoice isFromTranscript options { optionNumber optionLabel optionDescription herdrOptionKind } }`

// The Files view asks for filesystem dates independently of ordinary turns.
export const HERDR_SESSION_FILES_DOCUMENT = `query ($computer: String, $paneId: String!, $turnCount: Int, $offset: Int, $beforeTurnId: String, $herdrTurnFilter: String) {
  ReadAgentHerdrSession(computer: $computer, paneId: $paneId, turnCount: $turnCount, offset: $offset, beforeTurnId: $beforeTurnId, herdrTurnFilter: $herdrTurnFilter) {
    herdrSession { ${SESSION_FIELDS} } turns { turnId herdrTurnRole turnText turnAt isQueued
      turnFiles { herdrFileReference fileName fileContentType fileByteCount fileCreatedAt fileModifiedAt filePath fileUrl thumbnailUrl } } isTruncated nextOffset
  }
}`

export const HERDR_DOCUMENTS = {
  ListAgentHerdrSessions: `query ($computer: String) {
    ListAgentHerdrSessions(computer: $computer) { computerNames failedComputerNames shownQuestionCount sessions { ${SESSION_FIELDS} } }
  }`,
  ReadAgentHerdrSession: `query ($computer: String, $paneId: String!, $turnCount: Int, $offset: Int, $beforeTurnId: String, $herdrTurnFilter: String, $shouldIncludeToolDetail: Boolean) {
    ReadAgentHerdrSession(computer: $computer, paneId: $paneId, turnCount: $turnCount, offset: $offset, beforeTurnId: $beforeTurnId, herdrTurnFilter: $herdrTurnFilter, shouldIncludeToolDetail: $shouldIncludeToolDetail) {
      herdrSession { ${SESSION_FIELDS} } turns { turnId herdrTurnRole turnText turnAt toolInputText toolResultText hasToolDetail isQueued
        turnFiles { herdrFileReference fileName fileContentType fileByteCount filePath fileUrl thumbnailUrl } } isTruncated nextOffset
    }
  }`,
  // The page loads a turn's files from their fileUrl and thumbnailUrl; this
  // is the same file for a caller that wants its bytes in an answer.
  ReadAgentHerdrFile: `query ($computer: String, $paneId: String!, $herdrFileReference: String!, $isThumbnail: Boolean) {
    ReadAgentHerdrFile(computer: $computer, paneId: $paneId, herdrFileReference: $herdrFileReference, isThumbnail: $isThumbnail) {
      fileName fileContentType fileByteCount fileContentBase64
    }
  }`,
  ReadAgentHerdrScreen: `query ($computer: String, $paneId: String!, $lineCount: Int, $shouldKeepColor: Boolean) {
    ReadAgentHerdrScreen(computer: $computer, paneId: $paneId, lineCount: $lineCount, shouldKeepColor: $shouldKeepColor) { herdrSession { ${SESSION_FIELDS} } screenText }
  }`,
  ReadAgentHerdrSubagents: `query ($computer: String!, $paneId: String!) {
    ReadAgentHerdrSubagents(computer: $computer, paneId: $paneId) {
      herdrSession { ${SESSION_FIELDS} } sessionModelName requestStartedAt isTruncated
      subagents { subagentId parentSubagentId subagentType subagentName taskText modelName subagentState spawnDepth startedAt endedAt toolNames toolCallCount }
    }
  }`,
  SendAgentHerdrSession: `mutation ($computer: String, $paneId: String!, $text: String, $attachmentIds: [String!]) {
    SendAgentHerdrSession(computer: $computer, paneId: $paneId, text: $text, attachmentIds: $attachmentIds) { ${SESSION_FIELDS} }
  }`,
  WaitAgentHerdrSession: `query ($computer: String, $paneId: String!, $waitSeconds: Int) {
    WaitAgentHerdrSession(computer: $computer, paneId: $paneId, waitSeconds: $waitSeconds) { herdrSession { ${SESSION_FIELDS} } isTimedOut }
  }`,
  AnswerAgentHerdrQuestion: `mutation ($computer: String, $paneId: String!, $questionFingerprint: String!, $optionNumbers: [Int!], $optionLabels: [String!], $freeText: String) {
    AnswerAgentHerdrQuestion(computer: $computer, paneId: $paneId, questionFingerprint: $questionFingerprint, optionNumbers: $optionNumbers, optionLabels: $optionLabels, freeText: $freeText) {
      herdrSession { ${SESSION_FIELDS} } isAnswerAccepted answeredWith
    }
  }`,
  WatchAgentHerdrSession: `mutation ($computer: String, $paneId: String!, $conversationId: String) {
    WatchAgentHerdrSession(computer: $computer, paneId: $paneId, conversationId: $conversationId) { ${SESSION_FIELDS} }
  }`,
  OpenAgentHerdrSession: `mutation ($computer: String, $directory: String, $codingAgentKind: String, $agentName: String, $shouldSkipPermissions: Boolean, $paneId: String) {
    OpenAgentHerdrSession(computer: $computer, directory: $directory, codingAgentKind: $codingAgentKind, agentName: $agentName, shouldSkipPermissions: $shouldSkipPermissions, paneId: $paneId) { ${SESSION_FIELDS} }
  }`,
  FocusAgentHerdrSession: `mutation ($computer: String, $paneId: String!) {
    FocusAgentHerdrSession(computer: $computer, paneId: $paneId) { ${SESSION_FIELDS} }
  }`,
  InterruptAgentHerdrSession: `mutation ($computer: String, $paneId: String!, $expectedTurnId: String) {
    InterruptAgentHerdrSession(computer: $computer, paneId: $paneId, expectedTurnId: $expectedTurnId) { ${SESSION_FIELDS} }
  }`,
  PressAgentHerdrKeys: `mutation ($computer: String, $paneId: String!, $keyNames: [String!]!, $shouldKeepColor: Boolean) {
    PressAgentHerdrKeys(computer: $computer, paneId: $paneId, keyNames: $keyNames, shouldKeepColor: $shouldKeepColor) { herdrSession { ${SESSION_FIELDS} } screenText }
  }`,
  CloseAgentHerdrSession: `mutation ($computer: String, $paneId: String!) {
    CloseAgentHerdrSession(computer: $computer, paneId: $paneId) { ${SESSION_FIELDS} }
  }`,
  SetUpAgentHerdrHooks: `mutation ($computer: String, $isRemoval: Boolean) {
    SetUpAgentHerdrHooks(computer: $computer, isRemoval: $isRemoval) { computer isInstalled settingsPath scriptPath backupPath hookEventNames }
  }`,
} as const

/** Opens a session for a project: one of the team's operations, answered with a session as herdr's are. */
export const OPEN_CODING_SESSION_DOCUMENT = `mutation ($project: String!, $computer: String, $directory: String, $codingAgentKind: String, $agentName: String, $shouldSkipPermissions: Boolean) {
    OpenCodingSession(project: $project, computer: $computer, directory: $directory, codingAgentKind: $codingAgentKind, agentName: $agentName, shouldSkipPermissions: $shouldSkipPermissions) { ${SESSION_FIELDS} }
  }`

// SHARED_LIST_MS is how long one list of the sessions answers every card
// that asks: a conversation with many questions in it asks once, not once
// a question.
const SHARED_LIST_MS = 3_000

let sharedList: { at: number; answer: Promise<HerdrList> } | null = null

// listHerdrSessions is every session on every computer, shared by the
// callers of the same few seconds. fresh asks again regardless.
export function listHerdrSessions(fresh = false): Promise<HerdrList> {
  if (!fresh && sharedList && Date.now() - sharedList.at < SHARED_LIST_MS) return sharedList.answer
  const answer = graphql<{ ListAgentHerdrSessions: HerdrList }>(HERDR_DOCUMENTS.ListAgentHerdrSessions, {}).then(
    (response) => response.ListAgentHerdrSessions,
  )
  sharedList = { at: Date.now(), answer }
  answer.catch(() => {
    if (sharedList?.answer === answer) sharedList = null
  })
  return answer
}

// forgetHerdrSessions drops the shared list, so the next caller asks again:
// for after something changed a session.
export function forgetHerdrSessions() {
  sharedList = null
}

// paneNameOf is a pane as the person knows it in herdr, or its id where
// herdr gave it no name.
export function paneNameOf(session: HerdrSession): string {
  return session.paneName || session.paneId
}

// CODING_AGENTS are the coding agents TeaNode opens, in the order they are
// offered, and the flag each takes to start without asking before it acts.
export const CODING_AGENTS = [
  { kind: 'claude', name: 'Claude Code', skipPermissionsFlag: '--dangerously-skip-permissions' },
  { kind: 'codex', name: 'Codex', skipPermissionsFlag: '--yolo' },
  { kind: 'agy', name: 'Antigravity', skipPermissionsFlag: '--dangerously-skip-permissions' },
  { kind: 'grok', name: 'Grok', skipPermissionsFlag: '--always-approve' },
]

// codingAgentName is what a coding agent is called. One TeaNode does not know
// keeps the name herdr has for it.
export function codingAgentName(codingAgentKind: string): string {
  return CODING_AGENTS.find((agent) => agent.kind === codingAgentKind)?.name ?? codingAgentKind
}

// HerdrStateTag is a session's state as a word.
export function HerdrStateTag({ session }: { session: HerdrSession }) {
  const { t } = useTranslation()
  const herdrSessionState = session.herdrSessionState
  const tone = herdrSessionState === 'asking' ? 'warn' : herdrSessionState === 'working' ? 'good' : undefined
  return <Tag value={t(`herdr.state.${herdrSessionState}` as 'herdr.state.idle')} tone={tone} />
}

// HerdrQuestionAnswer is a question with its options as buttons: a tap
// answers a question that takes one, ticks one of several, and a text box
// takes what an option that takes text is to type. onAnswered is told the
// session as it stands after.
export function HerdrQuestionAnswer({
  session,
  question,
  isQuestionShown = true,
  answeredWith,
  onAnswered,
}: {
  session: HerdrSession
  question: HerdrQuestion
  // Left out where a heading above says it already.
  isQuestionShown?: boolean
  // Given once the question was answered: the options are drawn as they
  // were, nothing can be pressed, and the ones chosen are marked. Empty
  // when the answer is not known.
  answeredWith?: string
  onAnswered?: (after: HerdrSession | null, answeredWith?: string) => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const isFrozen = answeredWith !== undefined
  const { chosenNumbers, typedAnswer } = chosenOf(question, answeredWith ?? '')
  const { draft: { choices: ticked, text: freeText, isBusy }, update, clear } = useQuestionDraft(
    JSON.stringify([session.computer, session.paneId, question.questionFingerprint]),
  )
  const freeTextOption = question.options.find((option) => option.herdrOptionKind === 'freeText')
  // A question that takes several answers takes only its choices: the way
  // out into a conversation is one answer on its own.
  const choices = question.options.filter((option) =>
    question.isMultipleChoice ? option.herdrOptionKind === 'choice' : option.herdrOptionKind !== 'freeText',
  )

  const answer = async (optionNumbers: number[], text: string) => {
    update({ isBusy: true })
    try {
      const response = await graphql<{
        AnswerAgentHerdrQuestion: { herdrSession: HerdrSession; isAnswerAccepted: boolean; answeredWith: string }
      }>(HERDR_DOCUMENTS.AnswerAgentHerdrQuestion, {
        computer: session.computer,
        paneId: session.paneId,
        questionFingerprint: question.questionFingerprint,
        optionNumbers,
        // The labels as shown, so a question that changed under the same
        // numbers is refused rather than answered.
        optionLabels: optionNumbers.map(
          (number) => question.options.find((option) => option.optionNumber === number)?.optionLabel ?? '',
        ),
        freeText: text || null,
      })
      const answered = response.AnswerAgentHerdrQuestion
      if (answered.isAnswerAccepted) {
        clear()
        toast.done(t('herdr.answered', { answer: answered.answeredWith, pane: paneNameOf(session) }))
      } else {
        update({ isBusy: false })
        toast.failure(null, t('herdr.answerStillThere', { pane: paneNameOf(session) }))
      }
      sharedList = null
      onAnswered?.(answered.herdrSession, answered.answeredWith)
    } catch (caught) {
      toast.failure(caught, t('herdr.answerFailed'))
      sharedList = null
      onAnswered?.(null)
      update({ isBusy: false })
    }
  }

  return (
    <div className={isFrozen ? 'herdr-question frozen' : 'herdr-question'}>
      {isQuestionShown ? (
        <>
          <p className="herdr-question-kind muted">
            {t(`herdr.kind.${question.herdrQuestionKind}` as 'herdr.kind.question')}
          </p>
          <pre className="herdr-question-text">{question.questionText}</pre>
        </>
      ) : null}
      <div className="herdr-question-options">
        {choices.map((option) =>
          question.isMultipleChoice ? (
            <label
              key={option.optionNumber}
              className={
                chosenNumbers.includes(option.optionNumber)
                  ? 'herdr-question-option tick chosen'
                  : 'herdr-question-option tick'
              }
            >
              <input
                type="checkbox"
                checked={isFrozen ? chosenNumbers.includes(option.optionNumber) : ticked.includes(option.optionNumber)}
                disabled={isBusy || isFrozen}
                onChange={(event) =>
                  update({
                    choices: event.target.checked
                      ? [...ticked, option.optionNumber]
                      : ticked.filter((number) => number !== option.optionNumber),
                  })
                }
              />
              <span>
                <strong>{option.optionLabel}</strong>
                {option.optionDescription ? <span className="muted"> {option.optionDescription}</span> : null}
              </span>
            </label>
          ) : (
            <button
              key={option.optionNumber}
              type="button"
              className={
                chosenNumbers.includes(option.optionNumber) ? 'herdr-question-option chosen' : 'herdr-question-option'
              }
              disabled={isBusy || isFrozen}
              aria-pressed={isFrozen ? chosenNumbers.includes(option.optionNumber) : undefined}
              onClick={() => void answer([option.optionNumber], '')}
            >
              <strong>
                {chosenNumbers.includes(option.optionNumber) ? <CheckIcon size={14} /> : null}
                {option.optionNumber}. {option.optionLabel}
              </strong>
              {option.optionDescription ? <span className="muted">{option.optionDescription}</span> : null}
            </button>
          ),
        )}
      </div>
      {isFrozen && typedAnswer ? <p className="herdr-question-typed">{typedAnswer}</p> : null}
      {isFrozen && !answeredWith ? <p className="herdr-question-unknown muted">{t('herdr.answerUnknown')}</p> : null}
      {question.isMultipleChoice && !isFrozen ? (
        <button
          type="button"
          className="primary"
          disabled={isBusy || ticked.length === 0}
          onClick={() =>
            void answer(
              [...ticked].sort((left, right) => left - right),
              '',
            )
          }
        >
          {t('herdr.submitChoices')}
        </button>
      ) : null}
      {freeTextOption && !question.isMultipleChoice && !isFrozen ? (
        <form
          className="herdr-question-free"
          onSubmit={(event) => {
            event.preventDefault()
            if (freeText.trim()) void answer([freeTextOption.optionNumber], freeText.trim())
          }}
        >
          <input
            type="text"
            value={freeText}
            disabled={isBusy}
            placeholder={t('herdr.typeAnswer')}
            aria-label={t('herdr.typeAnswer')}
            onChange={(event) => update({ text: event.target.value })}
          />
          <button type="submit" disabled={isBusy || !freeText.trim()}>
            {t('herdr.sendAnswer')}
          </button>
        </form>
      ) : null}
    </div>
  )
}

// isListed says an answer of several, joined by ", ", holds one item whole.
// An item's own commas ("Yes, and don't ask again") are kept: the item is
// looked for, rather than the answer split.
function isListed(answer: string, item: string): boolean {
  return (
    answer === item || answer.startsWith(`${item}, `) || answer.endsWith(`, ${item}`) || answer.includes(`, ${item}, `)
  )
}

// chosenOf reads an answer back onto a question's options: the ones it
// names, by label or as "number. label", and what was typed, when it names
// none.
function chosenOf(question: HerdrQuestion, answeredWith: string): { chosenNumbers: number[]; typedAnswer: string } {
  const answer = answeredWith.trim()
  if (!answer) return { chosenNumbers: [], typedAnswer: '' }
  const chosenNumbers = question.options
    .filter((option) => option.herdrOptionKind !== 'freeText')
    .filter(
      (option) =>
        isListed(answer, option.optionLabel) || isListed(answer, `${option.optionNumber}. ${option.optionLabel}`),
    )
    .map((option) => option.optionNumber)
  return { chosenNumbers, typedAnswer: chosenNumbers.length > 0 ? '' : answer.replace(/^"(.*)"$/, '$1') }
}

// The file name endings for the kinds of picture a clipboard holds.
const PICTURE_EXTENSIONS: Record<string, string> = {
  'image/png': 'png',
  'image/jpeg': 'jpg',
  'image/gif': 'gif',
  'image/webp': 'webp',
  'image/heic': 'heic',
  'image/svg+xml': 'svg',
}

// PICTURE_STAND_IN is what the history's reader writes for a picture the
// person sent (internal/computer/herdr_transcript.go); the picture itself is
// shown instead.
const PICTURE_STAND_IN = '(a picture)'

// HerdrTurnsList is what a session said and was told, as the conversation
// page draws a conversation: what the person typed as bubbles on the right,
// what the agent wrote as text, and each tool call as one muted line. A
// prompt the session has not taken yet is a paler bubble marked queued. The
// pictures and files of a turn are under it.
export function HerdrTurnsList({
  turns,
  onWantToolDetail,
}: {
  turns: HerdrTurn[]
  // Asks for the tool calls' detail, when one is opened before it came.
  onWantToolDetail?: (turn: HerdrTurn) => void
}) {
  const { t } = useTranslation()
  return (
    <ol className="herdr-turns">
      {turns.map((turn, index) => {
        const files = turn.turnFiles ?? []
        const isTextShown = turn.turnText !== '' && !(turn.turnText === PICTURE_STAND_IN && files.length > 0)
        return (
          <li key={turn.turnId || index} className={`herdr-turn ${turn.herdrTurnRole}`}>
            {turn.herdrTurnRole === 'person' ? (
              isTextShown ? (
                <div className={turn.isQueued ? 'agent-line user is-queued' : 'agent-line user'}>{turn.turnText}</div>
              ) : null
            ) : turn.herdrTurnRole === 'agent' ? (
              <div className="agent-line assistant">
                <Markdown text={turn.turnText} />
              </div>
            ) : turn.hasToolDetail || turn.toolInputText || turn.toolResultText ? (
              // A tool call opens to its whole input and what it answered.
              <details
                className="herdr-tool"
                onToggle={(event) => {
                  if (event.currentTarget.open && !turn.toolInputText && !turn.toolResultText) onWantToolDetail?.(turn)
                }}
              >
                <summary className="agent-line tool herdr-tool-line">{turn.turnText}</summary>
                <div className="herdr-tool-detail">
                  {!turn.toolInputText && !turn.toolResultText ? <Loading /> : null}
                  {turn.toolInputText ? (
                    <>
                      <h5>{t('herdr.toolInput')}</h5>
                      <pre>{turn.toolInputText}</pre>
                    </>
                  ) : null}
                  {turn.toolResultText ? (
                    <>
                      <h5>{t('herdr.toolResult')}</h5>
                      <pre>{turn.toolResultText}</pre>
                    </>
                  ) : null}
                </div>
              </details>
            ) : (
              <div className="agent-line tool herdr-tool-line">{turn.turnText}</div>
            )}
            {files.length > 0 ? <HerdrTurnFiles files={files} /> : null}
            {turn.isQueued ? <span className="muted herdr-queued">{t('herdr.queued')}</span> : null}
          </li>
        )
      })}
    </ol>
  )
}

// HerdrTurnFiles are a turn's pictures, as previews that open in the
// lightbox, and its files, as rows that open in place (a PDF in the
// browser's viewer, a video in a player, text as its words). Only the
// previews load with the turn, each as it scrolls into view; a file is read
// from its computer when it is opened.
export function HerdrTurnFiles({ files, asRows = false }: { files: HerdrTurnFile[]; asRows?: boolean }) {
  const { t, language } = useTranslation()
  const fileDateFormat = useMemo(
    () =>
      asRows
        ? new Intl.DateTimeFormat(language, {
            year: 'numeric',
            month: 'short',
            day: 'numeric',
            hour: 'numeric',
            minute: '2-digit',
            timeZoneName: 'short',
          })
        : null,
    [asRows, language],
  )
  const pictures = asRows ? [] : files.filter((file) => file.thumbnailUrl)
  const others = asRows ? files : files.filter((file) => !file.thumbnailUrl)
  return (
    <div className="herdr-turn-files">
      {pictures.length > 0 ? (
        <div className="herdr-turn-pictures">
          {pictures.map((file) => (
            <FilePreviewLink
              key={file.herdrFileReference}
              className="herdr-turn-picture"
              address={file.fileUrl}
              name={file.fileName}
              contentType={file.fileContentType}
              ariaLabel={t('feed.openFile', { name: file.fileName })}
            >
              <HerdrThumbnail file={file} />
            </FilePreviewLink>
          ))}
        </div>
      ) : null}
      {others.map((file) => {
        const fileDates = [
          { label: 'herdr.fileCreatedAt', timestamp: file.fileCreatedAt },
          { label: 'herdr.fileModifiedAt', timestamp: file.fileModifiedAt },
        ] as const
        const dates = fileDates.flatMap(({ label, timestamp }) => {
          if (!fileDateFormat || !timestamp) return []
          const date = new Date(timestamp)
          if (Number.isNaN(date.getTime())) return []
          return [{ label, timestamp, text: t(label, { time: fileDateFormat.format(date) }) }]
        })
        const label = [t('feed.openFile', { name: file.fileName }), ...dates.map((date) => date.text)].join(', ')
        const contents = (
          <>
            <span className="feed-file-icon" aria-hidden="true">
              {file.thumbnailUrl ? <PictureIcon size={22} /> : <DocumentIcon size={22} />}
            </span>
            <span className="feed-file-words">
              <span className="feed-file-name">{file.fileName}</span>
              <span className="muted feed-file-detail">
                {[
                  fileTypeLabelOf(file.fileName, file.fileContentType) || t('feed.fileTypeUnknown'),
                  formatBytes(file.fileByteCount),
                ]
                  .filter(Boolean)
                  .join(', ')}
              </span>
              {dates.map((date) => (
                <time
                  key={date.label}
                  className="muted feed-file-detail herdr-file-date"
                  dateTime={date.timestamp}
                  title={date.timestamp}
                >
                  {date.text}
                </time>
              ))}
            </span>
          </>
        )
        // Open hosted artifacts with the server's sandbox so HTML shows as a page.
        if (/^\/api\/v1\/agent\/attachments\/[0-9a-z]+$/i.test(file.fileUrl)) {
          return (
            <a
              key={file.herdrFileReference}
              className="feed-file-row herdr-turn-file"
              href={file.fileUrl}
              aria-label={label}
              target="_blank"
              rel="noopener noreferrer"
            >
              {contents}
            </a>
          )
        }
        return (
          <FilePreviewLink
            key={file.herdrFileReference}
            className="feed-file-row herdr-turn-file"
            address={file.fileUrl}
            name={file.fileName}
            contentType={file.fileContentType}
            ariaLabel={label}
            isDownloadedOtherwise
          >
            {contents}
          </FilePreviewLink>
        )
      })}
    </div>
  )
}

// HerdrThumbnail is a picture's preview, loaded as it scrolls into view; one
// that cannot be read (its computer gone, the history moved on) is a tile with
// the picture symbol, still a link to the picture.
function HerdrThumbnail({ file }: { file: HerdrTurnFile }) {
  const [isBroken, setIsBroken] = useState(false)
  if (isBroken) {
    return (
      <span className="herdr-turn-picture-missing" aria-hidden="true">
        <PictureIcon size={22} />
      </span>
    )
  }
  return <img src={file.thumbnailUrl} alt="" loading="lazy" onError={() => setIsBroken(true)} />
}

// HerdrDraft is what has been typed into a send form and not sent yet.
export interface HerdrDraft {
  text: string
  pending: File[]
}

// HerdrSendForm types into a session: text, and files to hand it, which are
// written on its computer with their paths typed before the text. The box
// grows with what is typed and is drawn with the agent drawer's classes; it
// sends on Enter and takes a new line on Shift with Enter, as the drawer's
// does. onSent is told the session as it stands after. The draft is kept here
// unless the caller passes draft and onDraftChange, to keep it somewhere that
// outlives this form. While a send is under way the box is read-only, not
// disabled, so it keeps the cursor. The microphone beside send dictates into
// the box at the cursor, as the drawer's does, when the server offers voice.
export function HerdrSendForm({
  session,
  onSent,
  draft,
  onDraftChange,
}: {
  session: HerdrSession
  onSent: (after: HerdrSession) => void
  draft?: HerdrDraft
  onDraftChange?: (draft: HerdrDraft) => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [ownDraft, setOwnDraft] = useState<HerdrDraft>({ text: '', pending: [] })
  const { text, pending } = draft ?? ownDraft
  const changeDraft = onDraftChange ?? setOwnDraft
  const setText = (next: string) => changeDraft({ text: next, pending })
  const setPending = (update: (previous: File[]) => File[]) => changeDraft({ text, pending: update(pending) })
  const filePicker = useRef<HTMLInputElement>(null)
  const box = useRef<HTMLTextAreaElement>(null)
  const [isSending, setSending] = useState(false)
  const [isInterrupting, setInterrupting] = useState(false)
  // Anything but a session that asks, which is answered first.
  const isSendable = session.herdrSessionState !== 'asking'
  const isSendReady = text.trim() !== '' || pending.length > 0
  const voice = useVoiceAvailability()
  const dictation = useDictation({
    place: 'coding',
    input: box,
    value: text,
    sampleRate: voice.sampleRate,
    onInsert: setText,
  })
  // A question arriving or another session opened in this form ends
  // dictating: its words would go where they were not meant.
  const { abort: abortDictation } = dictation
  useEffect(() => {
    if (!isSendable) abortDictation()
  }, [isSendable, abortDictation])
  useEffect(() => abortDictation, [session.computer, session.paneId, abortDictation])

  useLayoutEffect(() => {
    const element = box.current
    if (!element) return
    // Measured from nothing, then set to the words' height, the border
    // included; past the tallest the box allows it scrolls, and not before.
    element.style.height = '0px'
    const border = element.offsetHeight - element.clientHeight
    const wanted = element.scrollHeight + border
    const tallest = parseFloat(getComputedStyle(element).maxHeight) || Infinity
    element.style.height = `${Math.min(wanted, tallest)}px`
    element.classList.toggle('is-overflowing', wanted > tallest)
  }, [text])

  const send = async () => {
    dictation.abort()
    setSending(true)
    try {
      let attachmentIds: string[] = []
      if (pending.length > 0) {
        const uploaded = (await uploadFiles('POST', '/api/v1/agent/attachments', pending, () => undefined).promise) as {
          attachments: { id: string }[]
        }
        attachmentIds = uploaded.attachments.map((attachment) => attachment.id)
      }
      const response = await graphql<{ SendAgentHerdrSession: HerdrSession }>(HERDR_DOCUMENTS.SendAgentHerdrSession, {
        computer: session.computer,
        paneId: session.paneId,
        text,
        attachmentIds,
      })
      changeDraft({ text: '', pending: [] })
      toast.done(t('herdr.sent', { pane: paneNameOf(session) }))
      sharedList = null
      onSent(response.SendAgentHerdrSession)
    } catch (caught) {
      toast.failure(caught, t('herdr.sendFailed'))
    } finally {
      setSending(false)
    }
  }

  const interrupt = async () => {
    setInterrupting(true)
    try {
      const response = await graphql<{ InterruptAgentHerdrSession: HerdrSession }>(
        HERDR_DOCUMENTS.InterruptAgentHerdrSession,
        { computer: session.computer, paneId: session.paneId, expectedTurnId: session.currentTurnId },
      )
      forgetHerdrSessions()
      onSent(response.InterruptAgentHerdrSession)
    } catch (caught) {
      toast.failure(caught, t('herdr.interruptFailed'))
    } finally {
      setInterrupting(false)
    }
  }

  return (
    <>
      {pending.length > 0 && (
        <div className="agent-drawer-pending">
          <div className="agent-attachments">
            {pending.map((file, index) => (
              <span key={`${file.name}-${index}`} className="agent-attachment-chip">
                <PaperclipIcon size={12} /> {file.name} <span className="muted">{formatBytes(file.size)}</span>
                <IconButton
                  size="compact"
                  label={t('agentDrawer.remove')}
                  accessibleLabel={`${file.name}: ${t('agentDrawer.remove')}`}
                  icon={<CloseIcon />}
                  onClick={() => setPending((previous) => previous.filter((_, at) => at !== index))}
                />
              </span>
            ))}
          </div>
        </div>
      )}
      {dictation.state !== 'off' && (
        <div className="agent-dictation-caption muted" role="status" aria-live="polite">
          {dictation.captionText ||
            (dictation.state === 'starting' ? t('dictation.starting') : t('dictation.listening'))}
        </div>
      )}
      {/* What Claude Code suggests in its own box: pressed, it stands in this
          one, to be changed or sent. */}
      {session.suggestedText && isSendable && !isSending && text === '' ? (
        <div className="agent-suggested-replies herdr-suggested" role="group" aria-label={t('herdr.suggested')}>
          <button
            type="button"
            onClick={() => {
              setText(session.suggestedText ?? '')
              box.current?.focus()
            }}
          >
            {session.suggestedText}
          </button>
        </div>
      ) : null}
      <form
        className="agent-drawer-input herdr-send"
        onSubmit={(event) => {
          event.preventDefault()
          if (isSendable && !isSending && isSendReady) void send()
        }}
      >
        <input
          ref={filePicker}
          type="file"
          multiple
          hidden
          onChange={(event) => {
            const chosen = Array.from(event.target.files ?? [])
            setPending((previous) => [...previous, ...chosen])
            event.target.value = ''
          }}
        />
        <IconButton
          label={t('herdr.attach')}
          icon={<PaperclipIcon />}
          disabled={!isSendable || isSending}
          onClick={() => filePicker.current?.click()}
        />
        <textarea
          ref={box}
          rows={1}
          value={text}
          disabled={!isSendable}
          readOnly={isSending}
          placeholder={isSendable ? t('herdr.sendPlaceholder') : t('herdr.sendDisabled')}
          aria-label={t('herdr.sendPlaceholder')}
          onChange={(event) => setText(event.target.value)}
          // A pasted picture, a screenshot say, is attached as the paperclip
          // would; pasted text is typed as usual. Each is named afresh, as a
          // clipboard calls every picture image.png.
          onPaste={(event) => {
            // Read-only while sending: a picture pasted then would be added
            // and wiped when the box clears after the send.
            if (isSending) {
              event.preventDefault()
              return
            }
            const pictures = Array.from(event.clipboardData.files).filter((file) => file.type.startsWith('image/'))
            if (pictures.length === 0) return
            event.preventDefault()
            const stamp = Date.now()
            setPending((previous) => [
              ...previous,
              ...pictures.map(
                (picture, index) =>
                  new File([picture], `pasted-${stamp}-${index + 1}.${PICTURE_EXTENSIONS[picture.type] ?? 'png'}`, {
                    type: picture.type,
                  }),
              ),
            ])
          }}
          onKeyDown={(event) => {
            if (isSendKey(event)) {
              event.preventDefault()
              if (isSendable && !isSending && isSendReady) void send()
            }
          }}
        />
        {voice.isDictationAvailable && (
          <IconButton
            className={['agent-dictate', dictation.state !== 'off' ? 'is-listening' : ''].filter(Boolean).join(' ')}
            label={dictation.state === 'off' ? t('dictation.start') : t('dictation.stop')}
            icon={<MicrophoneIcon />}
            isPressed={dictation.state !== 'off'}
            disabled={!isSendable || isSending}
            onClick={dictation.toggle}
          />
        )}
        {session.herdrSessionState === 'working' ? (
          <IconButton
            className="agent-send herdr-interrupt"
            label={t('herdr.interrupt')}
            icon={isInterrupting ? <span className="agent-spinner" aria-hidden="true" /> : <StopIcon />}
            disabled={isInterrupting}
            onClick={() => void interrupt()}
          />
        ) : null}
        <IconButton
          type="submit"
          className="agent-send"
          label={t('herdr.send')}
          icon={<ArrowUpIcon />}
          disabled={!isSendable || isSending || !isSendReady}
        />
      </form>
    </>
  )
}

// HerdrHooksDialog puts TeaNode's reporting hooks into Claude Code on a
// computer, or takes them out.
function HerdrHooksDialog({ computerNames, onClose }: { computerNames: string[]; onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const [busyComputerName, setBusyComputerName] = useState('')
  // Taking the hooks out rewrites the person's settings, so it is asked
  // first; putting them in keeps a copy of the file.
  const [removingComputerName, setRemovingComputerName] = useState('')
  const setUp = async (computer: string, isRemoval: boolean) => {
    setBusyComputerName(computer)
    try {
      const response = await graphql<{
        SetUpAgentHerdrHooks: { computer: string; isInstalled: boolean; settingsPath: string; backupPath: string }
      }>(HERDR_DOCUMENTS.SetUpAgentHerdrHooks, { computer, isRemoval })
      const setup = response.SetUpAgentHerdrHooks
      toast.done(
        setup.isInstalled
          ? t('herdr.hooksInstalled', { computer: setup.computer, path: setup.settingsPath })
          : t('herdr.hooksRemoved', { computer: setup.computer, path: setup.settingsPath }),
      )
    } catch (caught) {
      toast.failure(caught, t('herdr.hooksFailed'))
    } finally {
      setBusyComputerName('')
    }
  }
  if (removingComputerName) {
    return (
      <ConfirmDialog
        title={t('herdr.hooksRemoveTitle')}
        body={<p>{t('herdr.hooksRemoveBody', { computer: removingComputerName })}</p>}
        confirmLabel={t('herdr.hooksRemove')}
        busy={busyComputerName !== ''}
        onConfirm={() => void setUp(removingComputerName, true).then(() => setRemovingComputerName(''))}
        onClose={() => setRemovingComputerName('')}
      />
    )
  }
  return (
    <ConfirmDialog
      title={t('herdr.hooksTitle')}
      onClose={onClose}
      body={
        <div className="herdr-hooks">
          <p>{t('herdr.hooksHint')}</p>
          <table>
            <tbody>
              {computerNames.map((computer) => (
                <tr key={computer}>
                  <td>{computer}</td>
                  <td className="herdr-hooks-actions">
                    <button
                      type="button"
                      disabled={busyComputerName !== ''}
                      onClick={() => void setUp(computer, false)}
                    >
                      {t('herdr.hooksInstall')}
                    </button>
                    <button
                      type="button"
                      className="danger"
                      disabled={busyComputerName !== ''}
                      onClick={() => setRemovingComputerName(computer)}
                    >
                      {t('herdr.hooksRemove')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      }
    />
  )
}

// HerdrOpenDialog starts a coding agent in a new herdr pane, in a
// directory on one of the person's computers.
export function HerdrOpenDialog({
  computerNames,
  project,
  onOpened,
  onClose,
}: {
  computerNames: string[]
  // A session of a project is opened in one of the folders its sessions work
  // in, without typing it, and its lead is told.
  project?: { projectId: string; folders: { computerName: string; workingDirectory: string; sessionCount: number }[] }
  onOpened: (session: HerdrSession) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [computer, setComputer] = useState(computerNames[0] ?? '')
  const [codingAgentKind, setCodingAgentKind] = useState('claude')
  const [directory, setDirectory] = useState('')
  const folders = project?.folders ?? []
  // The place in folders, or that many for another one.
  const [folderIndex, setFolderIndex] = useState(0)
  const chosenFolder = folders[folderIndex]
  const isFolderTyped = chosenFolder === undefined
  const [agentName, setAgentName] = useState('')
  const [shouldSkipPermissions, setShouldSkipPermissions] = useState(false)
  const [isBusy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const open = async () => {
    setBusy(true)
    setError(null)
    try {
      const variables = {
        computer: chosenFolder?.computerName ?? computer,
        directory: chosenFolder?.workingDirectory ?? directory.trim(),
        codingAgentKind,
        agentName: agentName.trim() || null,
        shouldSkipPermissions,
      }
      const opened = project
        ? (
            await graphql<{ OpenCodingSession: HerdrSession }>(OPEN_CODING_SESSION_DOCUMENT, {
              ...variables,
              project: project.projectId,
            })
          ).OpenCodingSession
        : (await graphql<{ OpenAgentHerdrSession: HerdrSession }>(HERDR_DOCUMENTS.OpenAgentHerdrSession, variables))
            .OpenAgentHerdrSession
      sharedList = null
      toast.done(t('herdr.opened', { pane: paneNameOf(opened) }))
      onOpened(opened)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught))
    } finally {
      setBusy(false)
    }
  }
  return (
    <FormDialog
      title={t('herdr.openTitle')}
      submitLabel={t('herdr.open')}
      busy={isBusy}
      error={error}
      canSubmit={!isFolderTyped || (directory.trim() !== '' && computer !== '')}
      onSubmit={() => void open()}
      onClose={onClose}
    >
      {folders.length > 0 ? (
        <label>
          <span>{t('herdr.folder')}</span>
          <select value={folderIndex} onChange={(event) => setFolderIndex(Number(event.target.value))}>
            {folders.map((folder, index) => (
              <option key={`${folder.computerName}/${folder.workingDirectory}`} value={index}>
                {`${folder.computerName}: ${folder.workingDirectory}`}
              </option>
            ))}
            <option value={folders.length}>{t('herdr.anotherFolder')}</option>
          </select>
        </label>
      ) : null}
      {isFolderTyped && computerNames.length > 1 ? (
        <label>
          <span>{t('herdr.computer')}</span>
          <select value={computer} onChange={(event) => setComputer(event.target.value)}>
            {computerNames.map((name) => (
              <option key={name} value={name}>
                {name}
              </option>
            ))}
          </select>
        </label>
      ) : null}
      <label>
        <span>{t('herdr.codingAgent')}</span>
        <select
          value={codingAgentKind}
          onChange={(event) => setCodingAgentKind(event.target.value)}
        >
          {CODING_AGENTS.map((agent) => (
            <option key={agent.kind} value={agent.kind}>
              {agent.name}
            </option>
          ))}
        </select>
      </label>
      {isFolderTyped ? (
        <label>
          <span>{t('herdr.directory')}</span>
          <input
            type="text"
            value={directory}
            placeholder="~/src/example"
            autoFocus
            onChange={(event) => setDirectory(event.target.value)}
          />
        </label>
      ) : null}
      <label>
        <span>{t('herdr.agentNameField')}</span>
        <input
          type="text"
          value={agentName}
          placeholder={t('herdr.agentNameHint')}
          onChange={(event) => setAgentName(event.target.value)}
        />
      </label>
      <label>
        <input
          type="checkbox"
          checked={shouldSkipPermissions}
          onChange={(event) => setShouldSkipPermissions(event.target.checked)}
        />
        {codingAgentKind === 'codex'
          ? t('herdr.skipPermissionsCodex')
          : t('herdr.skipPermissions', {
              flag: CODING_AGENTS.find((agent) => agent.kind === codingAgentKind)?.skipPermissionsFlag ?? '',
            })}
      </label>
    </FormDialog>
  )
}

// codingPagePath is where a session is read and typed into: the Coding page
// with the session in its address.
export function codingPagePath(session: { computer: string; paneId: string }): string {
  return `/coding/sessions?${new URLSearchParams({ computer: session.computer, pane: session.paneId })}`
}

// HerdrSessionsCard is every session on every computer, for the agent page:
// a row each, which opens it on the Coding page.
export function HerdrSessionsCard() {
  const { t } = useTranslation()
  const toast = useToast()
  const navigate = useNavigate()
  const { data, error, reload } = useQuery(() => listHerdrSessions(true), [])
  const [isSettingUp, setSettingUp] = useState(false)
  const [isOpening, setOpening] = useState(false)
  useEffect(() => {
    if (error) toast.failure(error, t('herdr.listFailed'))
  }, [error, toast, t])
  const computerNames = data?.computerNames ?? []
  const failedComputerNames = data?.failedComputerNames ?? []
  return (
    <SettingsSection
      card
      title={t('herdr.title')}
      description={t('herdr.hint')}
      action={
        computerNames.length > 0 ? (
          <div className="row-actions">
            <button type="button" className="primary" onClick={() => setOpening(true)}>
              {t('herdr.open')}
            </button>
            <button type="button" onClick={() => setSettingUp(true)}>
              {t('herdr.hooks')}
            </button>
          </div>
        ) : undefined
      }
    >
      {data === null && error ? null : data === null ? (
        <Loading />
      ) : computerNames.length === 0 ? (
        <SettingsEmpty>{t('herdr.noComputer')}</SettingsEmpty>
      ) : data.sessions.length === 0 && failedComputerNames.length === 0 ? (
        <SettingsEmpty>{t('herdr.none', { computers: computerNames.join(', ') })}</SettingsEmpty>
      ) : (
        <>
          {failedComputerNames.length > 0 ? (
            <p className="muted">{t('herdr.notAnswering', { computers: failedComputerNames.join(', ') })}</p>
          ) : null}
          <div className="table-wrap">
            <table className="herdr-sessions">
              <thead>
                <tr>
                  <th>{t('herdr.pane')}</th>
                  <th>{t('herdr.stateHeading')}</th>
                  <th>{t('herdr.agent')}</th>
                  <th>{t('herdr.computer')}</th>
                  <th>{t('herdr.directory')}</th>
                  <th>{t('herdr.paneTitle')}</th>
                </tr>
              </thead>
              <tbody>
                {data.sessions.map((session) => (
                  <tr key={`${session.computer}/${session.paneId}`}>
                    <td>
                      <Link to={codingPagePath(session)} state={{ hasSessionOrigin: true }} title={session.paneId}>
                        {paneNameOf(session)}
                      </Link>
                    </td>
                    <td>
                      <HerdrStateTag session={session} />
                    </td>
                    <td>{codingAgentName(session.codingAgentKind)}</td>
                    <td>{session.computer}</td>
                    <td className="mono">{session.workingDirectory}</td>
                    <td>{session.paneTitle}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
      {isSettingUp ? <HerdrHooksDialog computerNames={computerNames} onClose={() => setSettingUp(false)} /> : null}
      {isOpening ? (
        <HerdrOpenDialog
          computerNames={computerNames}
          onOpened={(session) => {
            setOpening(false)
            void reload(true)
            navigate(codingPagePath(session), { state: { hasSessionOrigin: true } })
          }}
          onClose={() => setOpening(false)}
        />
      ) : null}
    </SettingsSection>
  )
}

// HerdrQuestionCard is a question as the drawer shows it under the line it
// was written under: its options while the session still asks it, and the
// word that it was answered once it does not. QUESTION_EVERY is how often
// it looks again while it waits; a question is called answered only when
// its computer answered the list twice in a row without it, so one slow
// computer or one screen read mid-redraw does not take the buttons away.
// A computer that is not attached is looked for QUESTION_ABSENT_LOOKS
// times, then left: an old line in a long transcript asks nothing more.
const QUESTION_EVERY = 5_000
const QUESTION_RECHECK = 1_500
const QUESTION_ABSENT_LOOKS = 6

export function HerdrQuestionCard({
  computer,
  paneId,
  questionFingerprint,
  initial,
  isHeaderShown = true,
  isQuestionShown = false,
  onAnswered,
  onUnreachable,
}: {
  computer: string
  paneId: string
  questionFingerprint: string
  // The session and its question as they were when it was asked, to draw
  // at once while the computer is asked whether it still waits.
  initial?: HerdrSession
  isHeaderShown?: boolean
  isQuestionShown?: boolean
  // Told once the question is found answered, with what it was answered
  // with when this card answered it, or its computer gone, so what holds
  // the card can fold it away.
  onAnswered?: (answeredWith?: string) => void
  onUnreachable?: () => void
}) {
  const { t } = useTranslation()
  const [found, setFound] = useState<{ session: HerdrSession; question: HerdrQuestion } | null>(
    initial?.question ? { session: initial, question: initial.question } : null,
  )
  const [questionState, setQuestionState] = useState<'waiting' | 'answered' | 'unreachable'>('waiting')
  const [lookCount, setLookCount] = useState(0)
  const answeredWithHere = useRef<string | undefined>(undefined)
  const missCount = useRef(0)
  const absentCount = useRef(0)
  useEffect(() => {
    if (questionState !== 'waiting') return
    let isStopped = false
    let recheck: number | undefined
    // The first look is made however the page stands, so a drawer drawn
    // in a tab out of sight has its options when it is looked at; the
    // ones after wait for the page to be seen.
    const look = (fresh: boolean, isFirst = false) => {
      if (document.hidden && !fresh && !isFirst) return
      listHerdrSessions(fresh)
        .then((listed) => {
          if (isStopped) return
          if (!listed.computerNames.includes(computer)) {
            absentCount.current += 1
            if (absentCount.current >= QUESTION_ABSENT_LOOKS) setQuestionState('unreachable')
            return
          }
          absentCount.current = 0
          if (listed.failedComputerNames.includes(computer)) return
          const session = listed.sessions.find((each) => each.computer === computer && each.paneId === paneId)
          if (session?.question?.questionFingerprint === questionFingerprint) {
            missCount.current = 0
            setFound({ session, question: session.question })
            return
          }
          missCount.current += 1
          if (missCount.current >= 2) {
            setQuestionState('answered')
            return
          }
          // A second look soon after the first miss, rather than at the
          // next round: a question already answered says so in a moment
          // when the page opens, not after a round of waiting.
          recheck = window.setTimeout(() => look(true), QUESTION_RECHECK)
        })
        .catch(() => undefined)
    }
    look(lookCount > 0, true)
    const every = window.setInterval(() => look(false), QUESTION_EVERY)
    const seen = () => {
      if (!document.hidden) look(false)
    }
    document.addEventListener('visibilitychange', seen)
    return () => {
      isStopped = true
      window.clearInterval(every)
      window.clearTimeout(recheck)
      document.removeEventListener('visibilitychange', seen)
    }
  }, [computer, paneId, questionFingerprint, questionState, lookCount])
  useEffect(() => {
    if (questionState === 'answered') onAnswered?.(answeredWithHere.current)
    if (questionState === 'unreachable') onUnreachable?.()
    // The callbacks are the holder's, and only the change of state matters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [questionState])
  if (questionState !== 'waiting') return null
  // Until the computer says, a line rather than the question: a question
  // drawn whole and then folded a moment later is the flicker this avoids.
  if (!found) return <p className="herdr-question-checking muted">{t('herdr.checking')}</p>
  const { session } = found
  return (
    <div className="herdr-question-card">
      {isHeaderShown ? (
        <p className="herdr-question-who">
          <strong>{codingAgentName(session.codingAgentKind)}</strong>
          <span>{paneNameOf(session)}</span>
          <span>{session.computer}</span>
        </p>
      ) : null}
      <HerdrQuestionAnswer
        session={found.session}
        question={found.question}
        isQuestionShown={isQuestionShown}
        // An answer this card gave, taken by the session, is known at once.
        onAnswered={(after, answeredWith) => {
          if (after && after.question?.questionFingerprint !== questionFingerprint) {
            answeredWithHere.current = answeredWith
            setQuestionState('answered')
          } else setLookCount((count) => count + 1)
        }}
      />
    </div>
  )
}
