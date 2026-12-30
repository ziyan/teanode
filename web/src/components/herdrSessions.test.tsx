import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { uploadFiles } from '../upload'
import type { DictationCallbacks } from '../voice/dictation'
import { forgetCodingProjectCache } from './codingProjectCache'
import { ProjectQuestion } from './codingStatus'
import { TeamQuestionRow } from './codingTeam'
import {
  HERDR_DOCUMENTS,
  HerdrQuestionAnswer,
  HerdrSendForm,
  HerdrTurnsList,
  type HerdrQuestion,
  type HerdrSession,
} from './herdrSessions'

const notices = vi.hoisted(() => ({ done: vi.fn(), failed: vi.fn(), failure: vi.fn() }))
// The server's voice is answered here, off by default, so that the calls a
// test reads are the session's own.
const voice = vi.hoisted(() => ({ isVoiceAvailable: false }))
const execute = vi.hoisted(() => vi.fn())
vi.mock('../api', () => ({
  framedDrawer: false,
  graphql: (document: string, variables?: unknown) =>
    document.includes('ReadAgentVoice')
      ? Promise.resolve({
          ReadAgentVoice: {
            isVoiceAvailable: voice.isVoiceAvailable,
            isVoiceMessageAvailable: false,
            sampleRate: voice.isVoiceAvailable ? 24000 : 0,
          },
        })
      : execute(document, variables),
}))
// The socket is Dictation's own, tested apart: here it is told words.
const dictations: { callbacks: DictationCallbacks; place: string; abort: ReturnType<typeof vi.fn> }[] = []
vi.mock('../voice/dictation', () => ({
  Dictation: class {
    callbacks: DictationCallbacks
    place = ''
    start = vi.fn(async (_sampleRate: number, place: string) => {
      this.place = place
    })
    stop = vi.fn()
    abort = vi.fn()
    constructor(callbacks: DictationCallbacks) {
      this.callbacks = callbacks
      dictations.push(this)
    }
  },
}))
vi.mock('../i18n/i18n', () => ({
  useTranslation: () => ({ t: (key: string) => key, language: 'en' }),
  Trans: ({ k }: { k: string }) => k,
}))
vi.mock('./toast', () => ({ useToast: () => notices }))
vi.mock('../upload', () => ({ uploadFiles: vi.fn() }))
const upload = vi.mocked(uploadFiles)

beforeEach(() => {
  forgetCodingProjectCache()
  voice.isVoiceAvailable = false
  dictations.length = 0
  execute.mockReset()
  upload.mockReset()
  notices.done.mockClear()
  notices.failure.mockClear()
})
afterEach(cleanup)

// Each document calls the operation it is named for. That these are every
// operation the agent's tool and the command line have, and no other, is
// checked from the server's side, by TestHerdrParity, which reads this
// component's documents.
it('names each document after the operation it calls', () => {
  for (const [operation, document] of Object.entries(HERDR_DOCUMENTS)) {
    expect(document).toContain(`${operation}(`)
  }
})

const session: HerdrSession = {
  computer: 'laptop',
  paneId: 'w1:p2',
  paneName: 'example › Claude Code',
  codingAgentKind: 'claude',
  codingSessionId: 'example',
  herdrSessionState: 'asking',
  herdrAgentStatus: 'idle',
  paneTitle: 'Example',
  workingDirectory: '~/src/example',
  transcriptPath: '',
  isWatched: false,
}

const question: HerdrQuestion = {
  questionFingerprint: 'abc123',
  herdrQuestionKind: 'question',
  questionText: 'Which fruit should we pick?',
  isMultipleChoice: false,
  isFromTranscript: false,
  options: [
    { optionNumber: 1, optionLabel: 'Apple', optionDescription: '', herdrOptionKind: 'choice' },
    { optionNumber: 2, optionLabel: 'Banana', optionDescription: 'Soft', herdrOptionKind: 'choice' },
    { optionNumber: 3, optionLabel: 'Type something', optionDescription: '', herdrOptionKind: 'freeText' },
  ],
}

it('answers with the option tapped and the question it was shown', async () => {
  execute.mockResolvedValue({
    AnswerAgentHerdrQuestion: {
      herdrSession: { ...session, question: null },
      isAnswerAccepted: true,
      answeredWith: '2. Banana',
    },
  })
  const answered = vi.fn()
  render(<HerdrQuestionAnswer session={session} question={question} onAnswered={answered} />)
  fireEvent.click(screen.getByRole('button', { name: /Banana/ }))
  await waitFor(() => expect(answered).toHaveBeenCalled())
  expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.AnswerAgentHerdrQuestion, {
    computer: 'laptop',
    paneId: 'w1:p2',
    questionFingerprint: 'abc123',
    optionNumbers: [2],
    optionLabels: ['Banana'],
    freeText: null,
  })
  expect(notices.done).toHaveBeenCalled()
})

it('types an answer into the option that takes text', async () => {
  execute.mockResolvedValue({
    AnswerAgentHerdrQuestion: { herdrSession: session, isAnswerAccepted: true, answeredWith: '"a pear"' },
  })
  render(<HerdrQuestionAnswer session={session} question={question} onAnswered={vi.fn()} />)
  fireEvent.change(screen.getByLabelText('herdr.typeAnswer'), { target: { value: 'a pear' } })
  fireEvent.click(screen.getByRole('button', { name: 'herdr.sendAnswer' }))
  await waitFor(() => expect(execute).toHaveBeenCalled())
  expect(execute.mock.calls[0][1]).toMatchObject({ optionNumbers: [3], freeText: 'a pear' })
})

it('says so when the question was answered elsewhere first', async () => {
  execute.mockRejectedValue(new Error('this question was already answered or has changed'))
  const answered = vi.fn()
  render(<HerdrQuestionAnswer session={session} question={question} onAnswered={answered} />)
  fireEvent.click(screen.getByRole('button', { name: /Apple/ }))
  await waitFor(() => expect(notices.failure).toHaveBeenCalled())
  expect(answered).toHaveBeenCalledWith(null)
})

it('marks the option answered even when its label holds a comma', () => {
  const approval: HerdrQuestion = {
    ...question,
    questionText: 'Do you want to proceed?',
    options: [
      { optionNumber: 1, optionLabel: 'Yes', optionDescription: '', herdrOptionKind: 'choice' },
      { optionNumber: 2, optionLabel: "Yes, and don't ask again", optionDescription: '', herdrOptionKind: 'choice' },
      { optionNumber: 3, optionLabel: 'No', optionDescription: '', herdrOptionKind: 'choice' },
    ],
  }
  render(<HerdrQuestionAnswer session={session} question={approval} answeredWith="2. Yes, and don't ask again" />)
  const pressed = screen.getAllByRole('button').filter((button) => button.getAttribute('aria-pressed') === 'true')
  expect(pressed.map((button) => button.textContent)).toEqual(["2. Yes, and don't ask again"])
})

it('uploads the files chosen and sends them with the text', async () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  upload.mockReturnValue({
    promise: Promise.resolve({ attachments: [{ id: 'attachment-1' }] }),
    abort: vi.fn(),
  } as unknown as ReturnType<typeof uploadFiles>)
  execute.mockResolvedValue({ SendAgentHerdrSession: idle })
  const sent = vi.fn()
  const { container } = render(<HerdrSendForm session={idle} onSent={sent} />)
  const picture = new File(['picture'], 'error.png', { type: 'image/png' })
  const picker = container.ownerDocument.querySelector('.herdr-send input[type="file"]') as HTMLInputElement
  fireEvent.change(picker, { target: { files: [picture] } })
  expect(screen.getByText('error.png')).toBeTruthy()
  // A file alone is something to send.
  fireEvent.click(screen.getByRole('button', { name: 'herdr.send' }))
  await waitFor(() => expect(notices.done).toHaveBeenCalled())
  expect(upload).toHaveBeenCalledWith('POST', '/api/v1/agent/attachments', [picture], expect.any(Function))
  expect(execute).toHaveBeenCalledWith(HERDR_DOCUMENTS.SendAgentHerdrSession, {
    computer: 'laptop',
    paneId: 'w1:p2',
    text: '',
    attachmentIds: ['attachment-1'],
  })
  expect(sent).toHaveBeenCalledWith(idle)
  expect(screen.queryByText('error.png')).toBeNull()
})

it('puts what the session suggests in the box, to be changed or sent', () => {
  const suggesting: HerdrSession = { ...session, herdrSessionState: 'idle', suggestedText: 'Water the beds' }
  const { rerender } = render(<HerdrSendForm session={suggesting} onSent={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: 'Water the beds' }))
  expect((screen.getByRole('textbox') as HTMLTextAreaElement).value).toBe('Water the beds')
  expect(screen.queryByRole('button', { name: 'Water the beds' })).toBeNull()
  expect(execute).not.toHaveBeenCalled()
  fireEvent.change(screen.getByRole('textbox'), { target: { value: '' } })
  rerender(<HerdrSendForm session={{ ...suggesting, herdrSessionState: 'asking' }} onSent={vi.fn()} />)
  expect(screen.queryByRole('button', { name: 'Water the beds' })).toBeNull()
})

it('sends on Enter, and not while the session asks', async () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  execute.mockResolvedValue({ SendAgentHerdrSession: idle })
  const { rerender } = render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  const box = screen.getByLabelText('herdr.sendPlaceholder') as HTMLTextAreaElement
  box.focus()
  fireEvent.change(box, { target: { value: 'run the tests' } })
  fireEvent.keyDown(box, { key: 'Enter' })
  await waitFor(() => expect(execute).toHaveBeenCalled())
  expect(execute.mock.calls[0][1]).toMatchObject({ text: 'run the tests' })
  // The box is emptied, and still the one with the cursor in it.
  await waitFor(() => expect(box.value).toBe(''))
  expect(document.activeElement).toBe(box)
  rerender(<HerdrSendForm session={session} onSent={vi.fn()} />)
  expect((screen.getByLabelText('herdr.sendPlaceholder') as HTMLTextAreaElement).disabled).toBe(true)
})

it('still sends on Ctrl with Enter', async () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  execute.mockResolvedValue({ SendAgentHerdrSession: idle })
  render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  const box = screen.getByLabelText('herdr.sendPlaceholder')
  fireEvent.change(box, { target: { value: 'run the tests' } })
  fireEvent.keyDown(box, { key: 'Enter', ctrlKey: true })
  await waitFor(() => expect(execute).toHaveBeenCalled())
})

it('takes a new line on Shift with Enter, and does not send while text is being composed', () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  const box = screen.getByLabelText('herdr.sendPlaceholder')
  fireEvent.change(box, { target: { value: 'run the tests' } })
  // Shift with Enter is left to the box, which makes the new line.
  expect(fireEvent.keyDown(box, { key: 'Enter', shiftKey: true })).toBe(true)
  // Enter that picks a candidate in an input method, in either of the two
  // ways a browser reports it, is not a send.
  fireEvent.keyDown(box, { key: 'Enter', isComposing: true })
  fireEvent.keyDown(box, { key: 'Enter', keyCode: 229 })
  expect(execute).not.toHaveBeenCalled()
})

it('does not send an empty box on Enter', () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  fireEvent.keyDown(screen.getByLabelText('herdr.sendPlaceholder'), { key: 'Enter' })
  expect(execute).not.toHaveBeenCalled()
})

it('draws person turns as bubbles, agent turns as text and tool turns as one line', () => {
  const { container } = render(
    <HerdrTurnsList
      turns={[
        { herdrTurnRole: 'person', turnText: 'fix the build' },
        { herdrTurnRole: 'agent', turnText: 'Looking at **it** now' },
        { herdrTurnRole: 'tool', turnText: 'Edit(main.go)' },
      ]}
    />,
  )
  expect(container.querySelector('.agent-line.user')?.textContent).toBe('fix the build')
  expect(container.querySelector('.agent-line.assistant strong')?.textContent).toBe('it')
  expect(container.querySelector('.agent-line.tool')?.textContent).toBe('Edit(main.go)')
})

it('opens a tool call to its whole input and what it answered', () => {
  const { container } = render(
    <HerdrTurnsList
      turns={[
        {
          herdrTurnRole: 'tool',
          turnText: 'Bash: npm test',
          toolInputText: '{\n  "command": "npm test"\n}',
          toolResultText: '4 passed',
        },
      ]}
    />,
  )
  const details = container.querySelector('details.herdr-tool') as HTMLDetailsElement
  expect(details.querySelector('summary')?.textContent).toBe('Bash: npm test')
  expect(details.open).toBe(false)
  fireEvent.click(details.querySelector('summary') as HTMLElement)
  expect([...details.querySelectorAll('pre')].map((pre) => pre.textContent)).toEqual([
    '{\n  "command": "npm test"\n}',
    '4 passed',
  ])
})

it("shows a turn's pictures as previews and its files as rows that open in place", () => {
  const { container } = render(
    <HerdrTurnsList
      turns={[
        {
          herdrTurnRole: 'tool',
          turnText: 'Read: shot.png',
          turnFiles: [
            {
              herdrFileReference: 'picture-reference',
              fileName: 'picture-1.png',
              fileContentType: 'image/png',
              fileByteCount: 2048,
              filePath: '',
              fileUrl: '/api/v1/agent/herdr/file?reference=picture-reference',
              thumbnailUrl: '/api/v1/agent/herdr/file?reference=picture-reference&thumbnail=1',
            },
          ],
        },
        {
          herdrTurnRole: 'agent',
          turnText: 'The report is at out/report.pdf.',
          turnFiles: [
            {
              herdrFileReference: 'report-reference',
              fileName: 'report.pdf',
              fileContentType: 'application/pdf',
              fileByteCount: 1536,
              filePath: '~/project/out/report.pdf',
              fileUrl: '/api/v1/agent/herdr/file?reference=report-reference',
              thumbnailUrl: '',
            },
          ],
        },
      ]}
    />,
  )
  const preview = container.querySelector('.herdr-turn-picture img') as HTMLImageElement
  expect(preview.getAttribute('src')).toBe('/api/v1/agent/herdr/file?reference=picture-reference&thumbnail=1')
  expect(preview.getAttribute('loading')).toBe('lazy')
  fireEvent.click(container.querySelector('.herdr-turn-picture') as HTMLElement)
  expect(document.querySelector('.lightbox')).toBeTruthy()

  const row = container.querySelector('a.herdr-turn-file') as HTMLAnchorElement
  expect(row.getAttribute('href')).toBe('/api/v1/agent/herdr/file?reference=report-reference')
  expect(row.textContent).toContain('report.pdf')
  expect(row.textContent).toContain('PDF')
  fireEvent.click(row)
  expect(document.querySelector('.file-preview iframe')?.getAttribute('src')).toBe(
    '/api/v1/agent/herdr/file?reference=report-reference',
  )
})

it('shows a prompt the session has not taken yet as queued, and a sent picture as itself', () => {
  const { container } = render(
    <HerdrTurnsList
      turns={[
        {
          herdrTurnRole: 'person',
          turnText: '(a picture)',
          turnFiles: [
            {
              herdrFileReference: 'pasted-reference',
              fileName: 'picture-1.png',
              fileContentType: 'image/png',
              fileByteCount: 10,
              filePath: '',
              fileUrl: '/api/v1/agent/herdr/file?reference=pasted-reference',
              thumbnailUrl: '/api/v1/agent/herdr/file?reference=pasted-reference&thumbnail=1',
            },
          ],
        },
        { herdrTurnRole: 'person', turnText: 'and the header too', isQueued: true },
      ]}
    />,
  )
  const bubbles = [...container.querySelectorAll('.agent-line.user')]
  expect(bubbles.map((bubble) => bubble.textContent)).toEqual(['and the header too'])
  expect(bubbles[0].classList.contains('is-queued')).toBe(true)
  expect(screen.getByText('herdr.queued')).toBeTruthy()
  expect(container.querySelectorAll('.herdr-turn-picture img')).toHaveLength(1)
})

it('attaches a pasted picture, and leaves pasted text to the box', () => {
  render(<HerdrSendForm session={session} onSent={vi.fn()} />)
  const box = screen.getByLabelText('herdr.sendPlaceholder')
  const picture = new File(['png bytes'], 'image.png', { type: 'image/png' })
  fireEvent.paste(box, { clipboardData: { files: [picture], getData: () => '' } })
  expect(screen.getByText(/^pasted-\d+-1\.png$/)).toBeTruthy()
  fireEvent.paste(box, { clipboardData: { files: [], getData: () => 'some text' } })
  expect(screen.getAllByText(/^pasted-/)).toHaveLength(1)
})

it('is read-only while a send is under way: a second Enter or a pasted picture does nothing', async () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  execute.mockImplementation(() => new Promise(() => {}))
  render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  const box = screen.getByLabelText('herdr.sendPlaceholder') as HTMLTextAreaElement
  fireEvent.change(box, { target: { value: 'run the tests' } })
  fireEvent.keyDown(box, { key: 'Enter' })
  await waitFor(() => expect(box.readOnly).toBe(true))
  fireEvent.keyDown(box, { key: 'Enter' })
  const picture = new File(['png bytes'], 'image.png', { type: 'image/png' })
  fireEvent.paste(box, { clipboardData: { files: [picture], getData: () => '' } })
  expect(execute).toHaveBeenCalledTimes(1)
  expect(screen.queryByText(/^pasted-/)).toBeNull()
  expect(box.disabled).toBe(false)
})

it('dictates an instruction into the box at the cursor, and sending stops it', async () => {
  voice.isVoiceAvailable = true
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  execute.mockResolvedValue({ SendAgentHerdrSession: idle })
  render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  const box = screen.getByLabelText('herdr.sendPlaceholder') as HTMLTextAreaElement
  fireEvent.change(box, { target: { value: 'run the tests' } })
  box.setSelectionRange(3, 3)
  fireEvent.click(await screen.findByRole('button', { name: 'dictation.start' }))
  await waitFor(() => expect(dictations[0]?.place).toBe('coding'))
  act(() => dictations[0].callbacks.onWords('only the unit'))
  // Inserted at the cursor, not sent.
  expect(box.value).toBe('run only the unit the tests')
  expect(execute).not.toHaveBeenCalled()

  fireEvent.keyDown(box, { key: 'Enter' })
  await waitFor(() => expect(execute).toHaveBeenCalled())
  expect(dictations[0].abort).toHaveBeenCalled()
  expect(execute.mock.calls[0][1]).toMatchObject({ text: 'run only the unit the tests' })
})

it('stops dictating when the session starts asking', async () => {
  voice.isVoiceAvailable = true
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  const { rerender } = render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  fireEvent.click(await screen.findByRole('button', { name: 'dictation.start' }))
  await waitFor(() => expect(dictations).toHaveLength(1))
  rerender(<HerdrSendForm session={session} onSent={vi.fn()} />)
  expect(dictations[0].abort).toHaveBeenCalled()
})

it('shows no microphone when the server has no voice', async () => {
  const idle: HerdrSession = { ...session, herdrSessionState: 'idle' }
  render(<HerdrSendForm session={idle} onSent={vi.fn()} />)
  await screen.findByLabelText('herdr.sendPlaceholder')
  await act(async () => undefined)
  expect(screen.queryByRole('button', { name: 'dictation.start' })).toBeNull()
})

it('keeps a postponed project reply when the next question mounts', async () => {
  const row = (id: string) => <TeamQuestionRow key={id} teamQuestion={{
    projectName: 'Garden', questionLabel: id,
    question: { id, questionText: id, questionDetail: '', suggestedAnswer: '', answerOptions: [], isUrgent: false,
      askerName: '', askerComputerName: '', createdAt: new Date().toISOString() },
  }} isProjectNamed onDone={finished} />
  const finished = vi.fn()
  execute.mockResolvedValue({ PostponeCodingQuestion: { deliveryText: '' } })
  const view = render(row('gate'))
  fireEvent.click(screen.getByText('coding.reply'))
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Repair it' } })
  fireEvent.click(screen.getByText('coding.later'))
  await waitFor(() => expect(finished).toHaveBeenCalledWith(true))
  view.rerender(row('fence'))
  expect(screen.queryByRole('textbox')).toBeNull()
  fireEvent.click(screen.getByText('coding.reply'))
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Paint it' } })
  view.rerender(row('gate'))
  expect(screen.getByDisplayValue('Repair it')).toBeTruthy()
  view.rerender(<ProjectQuestion question={{ questionId: 'gate', questionLabel: 'Gate', questionText: 'Gate', answerOptions: [] }} />)
  expect(screen.getByDisplayValue('Repair it')).toBeTruthy()
  act(() => forgetCodingProjectCache())
  expect(screen.queryByDisplayValue('Repair it')).toBeNull()
})

it('restores a failed session reply only for the original pane and fingerprint', async () => {
  const renderQuestion = (paneId: string, fingerprint: string) =>
    <HerdrQuestionAnswer session={{ ...session, paneId }} question={{ ...question, questionFingerprint: fingerprint }} />
  const view = render(renderQuestion('left', 'fruit'))
  fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Plum' } })
  execute.mockRejectedValue(new Error('offline'))
  fireEvent.click(screen.getByText('herdr.sendAnswer'))
  await waitFor(() => expect(notices.failure).toHaveBeenCalled())
  view.rerender(renderQuestion('left', 'color'))
  expect(screen.queryByDisplayValue('Plum')).toBeNull()
  view.rerender(renderQuestion('right', 'fruit'))
  expect(screen.queryByDisplayValue('Plum')).toBeNull()
  view.rerender(renderQuestion('left', 'fruit'))
  expect(screen.getByDisplayValue('Plum')).toBeTruthy()
})

it('keeps choices and a pending send with the original session question', async () => {
  const card = (fingerprint: string) => <HerdrQuestionAnswer key={fingerprint} session={session}
    question={{ ...question, isMultipleChoice: true, questionFingerprint: fingerprint }} />
  let rejectAnswer: (error: Error) => void = () => {}
  execute.mockReturnValue(new Promise((_, reject) => { rejectAnswer = reject }))
  const view = render(card('fruit'))
  fireEvent.click(screen.getAllByRole('checkbox')[0])
  fireEvent.click(screen.getByText('herdr.submitChoices'))
  view.rerender(card('color'))
  const first = () => screen.getAllByRole('checkbox')[0] as HTMLInputElement
  expect(first().checked).toBe(false)
  expect(first().disabled).toBe(false)
  view.rerender(card('fruit'))
  expect(first().checked).toBe(true)
  expect(first().disabled).toBe(true)
  await act(async () => rejectAnswer(new Error('Offline')))
  expect(first().checked).toBe(true)
  expect(first().disabled).toBe(false)
})
