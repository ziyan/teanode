import { useEffect, useRef, useState } from 'react'
import { useAddressParameters } from '../hooks/useAddressParameters'
import { ErrorMessage, Loading } from '../components/common'
import { LineActionPill, type LineAction } from '../components/agentReactions'
import {
  CloseIcon,
  CopyIcon,
  GraphIcon,
  PencilIcon,
  PeopleIcon,
  PlayIcon,
  UnlinkIcon,
  UserIcon,
} from '../components/icons'
import { IconButton } from '../components/iconButton'
import { SegmentedControl } from '../components/segmentedControl'
import { SettingsEmpty } from '../components/settingsList'
import { SwipeableLine } from '../components/swipeableLine'
import { useToast } from '../components/toast'
import { Tooltip } from '../components/tooltip'
import { useQuery } from '../components/useQuery'
import { useTranslation } from '../i18n/i18n'
import { overlapsRecordingCitation, readRecordingCitation } from './citation'
import {
  distinctSpeakerCount,
  groupConversation,
  liveRangeOfPage,
  temporarySpeakerNumber,
  type ConversationGroup,
} from './conversation'
import { BubbleTextDialog } from './bubbleTextDialog'
import { PassageMemoryDialog } from './passageMemoryDialog'
import { RecordingEditDialog, type ProcessingDialog } from './editDialog'
import { formatRecordingLength } from './library'
import { type RecordingPassagePlayback } from './playback'
import { useTranscriptPages } from './transcriptPages'
import { recordingOperation, type LiveUtterance, type SpeakersView, type TranscriptSegment } from './processing'

// RecordingConversation is the transcript read as a chat: one bubble per run of
// passages by the same speaker, other people on the left with their name above,
// the account owner on the right in the accent color. The bubbles are the
// agent chat's (`agent-line`), swiped the same way: to the left plays the
// recording from the bubble, to the right copies it. The rest of what is done
// to a passage is behind the More button in the bubble's corner.
export function RecordingConversation({
  recordingId,
  userId,
  passagePlayback,
  reloadToken,
  isLive = false,
  onChanged,
  onSpeakerCount,
}: {
  recordingId: string
  userId: string
  passagePlayback: RecordingPassagePlayback
  reloadToken: number
  // isLive is a capture still in progress: the words heard so far are drawn
  // at the end, without a speaker, until the transcript with speakers covers them.
  isLive?: boolean
  onChanged: () => void
  onSpeakerCount?: (speakerCount: number) => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [parameters, setParameters] = useAddressParameters()
  const citation = readRecordingCitation(parameters)
  const olderRunId = citation.requestedRunId
  const citedElement = useRef<HTMLSpanElement>(null)
  const citationKey = `${recordingId}/${olderRunId}/${citation.passageStartMS}/${citation.passageEndMS}`

  const citationOffset = useQuery(
    () =>
      olderRunId && citation.passageStartMS !== null && citation.passageEndMS !== null
        ? recordingOperation<number>('ReadRecordingTranscriptPassageOffset', {
            recordingTranscriptRunId: olderRunId,
            passageStartMS: citation.passageStartMS,
            passageEndMS: citation.passageEndMS,
          })
        : Promise.resolve(null),
    [olderRunId, citation.passageStartMS, citation.passageEndMS, userId],
  )
  // The transcript is read a hundred passages at a time as the reader scrolls.
  // A citation to a passage further down is not scrolled to until it is read, so
  // pages are read one after another until the passage's offset is among them.
  // The unnamed speakers alone, for finding what is left to label. It is in the
  // address, so it stays when the page is reloaded or a passage is named.
  const canFilterUnnamed = !olderRunId && !isLive
  const isUnnamedOnly = canFilterUnnamed && parameters.get('speakers') === 'unnamed'
  const transcript = useTranscriptPages({
    recordingId,
    olderRunId: olderRunId ?? '',
    userId,
    reloadToken,
    isUnnamedOnly,
  })
  const timeline = { data: transcript.timeline, error: transcript.error, loading: transcript.isLoading }
  const { loadMore, loadAll } = transcript
  const loadedCount = transcript.timeline?.segments.length ?? 0
  const hasMoreSegments = transcript.timeline?.hasMoreSegments ?? false
  useEffect(() => {
    if (citation.passageStartMS === null) return
    if (citationOffset.data !== null && loadedCount <= citationOffset.data && hasMoreSegments && !transcript.isLoading)
      void loadMore()
  }, [citation.passageStartMS, citationOffset.data, loadedCount, hasMoreSegments, transcript.isLoading, loadMore])

  // Only the first page of the timeline carries the words heard live, so a
  // later page asks for them on their own.
  const liveTail = useQuery(
    () =>
      isLive
        ? recordingOperation<{ liveUtterances: LiveUtterance[] }>('ReadRecordingLiveTail', { recordingId })
        : Promise.resolve(null),
    [recordingId, isLive, userId, reloadToken],
  )
  const speakers = useQuery(
    () => recordingOperation<SpeakersView>('ReadRecordingSpeakers', { recordingId }),
    [recordingId, userId, reloadToken],
  )
  const generation = speakers.data?.sourceGeneration
  const isReadOnly = Boolean(olderRunId)
  const segments = timeline.data?.segments ?? []
  const liveUtterances = isLive && !isReadOnly ? (liveTail.data?.liveUtterances ?? []) : []
  const isLastPage = timeline.data ? !timeline.data.hasMoreSegments : false
  // The passages read so far are one list from the start, so the live words
  // stop where the last passage read does until the rest is read.
  const groups = groupConversation(segments, liveUtterances, liveRangeOfPage(segments, true, isLastPage))
  const speakerCount = distinctSpeakerCount(segments)
  // Counted from the unnamed passages alone, the header would say too few.
  useEffect(() => {
    if (!isUnnamedOnly) onSpeakerCount?.(speakerCount)
  }, [speakerCount, onSpeakerCount, isUnnamedOnly])
  const citedSegmentId =
    olderRunId && citationOffset.data !== null
      ? segments.find((segment) => overlapsRecordingCitation(segment.segmentStartMS, segment.segmentEndMS, citation))
          ?.id
      : undefined
  useEffect(() => {
    citedElement.current?.scrollIntoView?.({ block: 'center' })
  }, [citedSegmentId, citationKey])

  const [dialog, setDialog] = useState<ProcessingDialog | null>(null)
  const [actingOnGroupKey, setActingOnGroupKey] = useState<string | null>(null)
  const [editingGroup, setEditingGroup] = useState<ConversationGroup | null>(null)
  const [memoryGroup, setMemoryGroup] = useState<ConversationGroup | null>(null)

  // A capture in progress grows at the end. A reader who is looking at the
  // end is kept there as it grows; one who has scrolled up is left alone.
  const endOfConversation = useRef<HTMLDivElement>(null)
  const wasAtEnd = useRef(true)
  useEffect(() => {
    const keepTrack = () => {
      wasAtEnd.current = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 160
    }
    window.addEventListener('scroll', keepTrack, { passive: true })
    return () => window.removeEventListener('scroll', keepTrack)
  }, [])
  // The next page is read when the end of what is read comes near the screen.
  // Each page read makes a new observer, which reports at once whether the end
  // is still near, so a short page is followed by the next.
  const moreSentinel = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const sentinel = moreSentinel.current
    if (!sentinel || !hasMoreSegments) return
    if (typeof IntersectionObserver === 'undefined') {
      void loadAll()
      return
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) void loadMore()
      },
      { rootMargin: '600px 0px' },
    )
    observer.observe(sentinel)
    return () => observer.disconnect()
  }, [hasMoreSegments, loadedCount, loadMore, loadAll])
  const showLatestWords = async () => {
    wasAtEnd.current = true
    await loadAll()
  }
  const liveSignature = `${groups.length}/${liveUtterances.length}/${segments.length}`
  useEffect(() => {
    if (isLive && wasAtEnd.current) endOfConversation.current?.scrollIntoView?.({ block: 'end' })
  }, [isLive, liveSignature])

  // play plays one bubble on the recording's one player, from the start of its
  // first passage to the end of its last, and stops there.
  const play = (segments: TranscriptSegment[]) => {
    void passagePlayback
      .playRange(segments[0].segmentStartMS, segments[segments.length - 1].segmentEndMS)
      .catch((caught) => toast.failure(caught, t('recordings.playerUnavailable')))
  }
  const passageText = (segment: TranscriptSegment) => segment.effectiveTranscriptText || segment.transcriptText
  // copyText says whether the browser took the text, which the swipe needs to
  // show its tick, or to offer a button to tap when a swipe was not allowed to copy.
  const copyText = async (text: string): Promise<boolean> => {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      return false
    }
  }
  const speakerCorrectionVariables = (segment: TranscriptSegment) => ({
    recordingId,
    expectedSourceGeneration: generation,
    clientCorrectionId: crypto.randomUUID(),
    recordingTranscriptionAttemptId: segment.recordingTranscriptionAttemptId,
    localSpeakerId: segment.localSpeakerId,
  })
  // Naming a speaker names the voice: every passage it spoke in the same
  // transcription request (-1 and -1 select that group), not one span of time.
  const nameSpeaker = (segment: TranscriptSegment) =>
    setDialog({
      operationName: 'CorrectRecordingSpeaker',
      titleKey: 'nameSpeaker',
      variables: { ...speakerCorrectionVariables(segment), passageStartMS: -1, passageEndMS: -1 },
      fields: [
        {
          fieldName: 'confirmedName',
          labelKey: 'confirmedName',
          fieldValue: segment.hasUserConfirmedSpeaker ? segment.effectiveSpeakerName : '',
        },
      ],
    })
  const nameTemporarySpeaker = (speakerLabel: string) =>
    setDialog({
      operationName: 'NameRecordingTemporarySpeaker',
      titleKey: 'nameSpeaker',
      variables: { recordingId, speakerLabel, isAccountOwner: false },
      fields: [{ fieldName: 'confirmedName', labelKey: 'confirmedName', fieldValue: '' }],
    })
  const setTemporaryOwnership = async (speakerLabel: string) => {
    try {
      // Left empty so the server names the speaker after the person.
      await recordingOperation('NameRecordingTemporarySpeaker', {
        recordingId,
        speakerLabel,
        confirmedName: '',
        isAccountOwner: true,
      })
      toast.done(t('recordingProcessing.saved'))
      onChanged()
    } catch (caught) {
      toast.failure(caught, t('recordingProcessing.saved'))
    }
  }
  const setOwnership = async (segment: TranscriptSegment) => {
    try {
      await recordingOperation('CorrectRecordingSpeakerOwner', {
        ...speakerCorrectionVariables(segment),
        // Left empty so the server names the speaker after the person.
        confirmedName: '',
        passageStartMS: -1,
        passageEndMS: -1,
        isAccountOwner: true,
      })
      toast.done(t('recordingProcessing.saved'))
      onChanged()
    } catch (caught) {
      toast.failure(caught, t('recordingProcessing.saved'))
    }
  }

  // clearName undoes what named this bubble's speaker: each naming whole, so a
  // name given to a speaker leaves every passage it named and a name given to
  // one passage leaves that passage. Each undo advances the recording's
  // generation, so the next one reads it again first.
  const clearName = async (group: ConversationGroup) => {
    const correctionIds = [
      ...new Set(group.segments.map((segment) => segment.appliedSpeakerCorrectionId).filter(Boolean)),
    ]
    try {
      for (const recordingSpeakerCorrectionId of correctionIds) {
        const speakers = await recordingOperation<SpeakersView>('ReadRecordingSpeakers', { recordingId })
        await recordingOperation('UndoRecordingSpeakerNaming', {
          recordingId,
          expectedSourceGeneration: speakers.sourceGeneration,
          recordingSpeakerCorrectionId,
        })
      }
      toast.done(t('recordingProcessing.saved'))
    } catch (caught) {
      toast.failure(caught, t('recordingProcessing.saved'))
    }
    onChanged()
  }

  // The name a bubble shows over it: the confirmed name, or the speaker's
  // label said in the reader's language, or a letter.
  const shownSpeakerLabel = (group: ConversationGroup) => {
    const temporaryNumber = group.temporarySpeakerLabel ? temporarySpeakerNumber(group.temporarySpeakerLabel) : null
    return (
      group.speakerName ??
      (group.temporarySpeakerLabel
        ? temporaryNumber
          ? t('recordings.temporarySpeakerLabel', { speakerNumber: temporaryNumber })
          : group.temporarySpeakerLabel
        : t('recordings.speakerLabel', { speakerLetter: group.speakerLetter }))
    )
  }

  // separateSpeaker gives back the labels that were found to be the voice of
  // the speaker this bubble shows: each reads as its own speaker again.
  const separateSpeaker = async (mergedLabels: string[]) => {
    try {
      for (const speakerLabel of mergedLabels)
        await recordingOperation('SeparateRecordingTemporarySpeaker', { recordingId, speakerLabel })
      toast.done(t('recordingProcessing.saved'))
    } catch (caught) {
      toast.failure(caught, t('recordingProcessing.saved'))
    }
    onChanged()
  }

  // What can be done to a bubble, the same set in its corner under a mouse
  // and in the pill a tap opens on a touch screen, as the agent's messages
  // have: play it, copy it, and, unless this is a version read for its
  // citation, correct its words and say who spoke it, over the whole bubble.
  const bubbleActions = (group: ConversationGroup): LineAction[] => {
    const firstSegment = group.segments[0]
    const temporarySpeakerLabel = group.temporarySpeakerLabel
    const canEdit = !isReadOnly && generation !== undefined
    const canName = canEdit && Boolean(firstSegment.localSpeakerId) && !temporarySpeakerLabel
    const actions: LineAction[] = [
      {
        actionKey: 'play',
        label: t('recordings.playFromHere'),
        icon: <PlayIcon size={16} />,
        onAct: () => play(group.segments),
      },
      {
        actionKey: 'copy',
        label: t('common.copy'),
        icon: <CopyIcon size={16} />,
        onAct: () =>
          void copyText(group.segments.map(passageText).join(' ')).then((isCopied) =>
            isCopied ? toast.done(t('common.copied')) : toast.failed(t('common.copyFailed')),
          ),
      },
      // Which pages of the agent's memory this stretch of the recording is
      // linked to, for a recording that has finished being read: words heard
      // live have no passage to link yet.
      {
        actionKey: 'memory',
        label: t('memoryLinks.inMemory'),
        icon: <GraphIcon size={16} />,
        onAct: () => setMemoryGroup(group),
      },
    ]
    if (canEdit)
      actions.push({
        actionKey: 'edit',
        label: t('recordings.correctText'),
        icon: <PencilIcon size={16} />,
        onAct: () => setEditingGroup(group),
      })
    // A speaker heard while the recording is still going, not yet named, is
    // named for the whole recording at once.
    if (!isReadOnly && temporarySpeakerLabel)
      actions.push(
        {
          actionKey: 'name',
          label: t('recordingProcessing.nameSpeaker'),
          icon: <PeopleIcon size={16} />,
          onAct: () => nameTemporarySpeaker(temporarySpeakerLabel),
        },
        {
          actionKey: 'owner',
          label: t('recordings.thisIsMe'),
          icon: <UserIcon size={16} />,
          onAct: () => void setTemporaryOwnership(temporarySpeakerLabel),
        },
      )
    // A name someone gave can be taken back: Not me on your own bubble, Clear
    // name on anyone else's. Your voice recognized with no naming has nothing
    // to take back, so Not me there asks who it was instead.
    const hasNaming = group.segments.some((segment) => segment.appliedSpeakerCorrectionId)
    if (canName && firstSegment.isAccountOwner)
      actions.push({
        actionKey: 'owner',
        label: t('recordings.notMe'),
        icon: <UserIcon size={16} />,
        onAct: () => (hasNaming ? void clearName(group) : nameSpeaker(firstSegment)),
      })
    else if (canName && hasNaming)
      actions.push(
        {
          actionKey: 'name',
          label: t('recordingProcessing.nameSpeaker'),
          icon: <PeopleIcon size={16} />,
          onAct: () => nameSpeaker(firstSegment),
        },
        {
          actionKey: 'clear',
          label: t('recordings.clearName'),
          icon: <CloseIcon size={16} />,
          onAct: () => void clearName(group),
        },
      )
    else if (canName)
      actions.push(
        {
          actionKey: 'name',
          label: t('recordingProcessing.nameSpeaker'),
          icon: <PeopleIcon size={16} />,
          onAct: () => nameSpeaker(firstSegment),
        },
        {
          actionKey: 'owner',
          label: t('recordings.thisIsMe'),
          icon: <UserIcon size={16} />,
          onAct: () => void setOwnership(firstSegment),
        },
      )
    // A passage whose label was found to be another speaker's voice can be
    // given back its own label.
    const mergedLabels = [
      ...new Set(group.segments.map((segment) => segment.mergedTemporarySpeakerLabel).filter(Boolean)),
    ] as string[]
    if (!isReadOnly && mergedLabels.length > 0)
      actions.push({
        actionKey: 'separate',
        label: t('recordings.separateSpeaker', { speakerName: shownSpeakerLabel(group) }),
        icon: <UnlinkIcon size={16} />,
        onAct: () => void separateSpeaker(mergedLabels),
      })
    return actions
  }

  const bubble = (group: ConversationGroup) => {
    // Words heard live have no speaker yet: a bubble on the left with no name,
    // which turns into the speakers' own when the transcript covers it.
    if (group.isLive)
      return (
        <div key={group.groupKey} className="recording-turn live">
          <Tooltip label={formatRecordingLength(group.groupStartMS)}>
            <div className="agent-line assistant recording-live-line">
              {group.liveUtterances.map((utterance) => utterance.transcriptText).join(' ')}
            </div>
          </Tooltip>
        </div>
      )
    const speakerLabel = shownSpeakerLabel(group)
    const actions = bubbleActions(group)
    // Play and Copy are the swipe's own buttons in the corner; the rest follow.
    const cornerActions = actions.filter((action) => action.actionKey !== 'play' && action.actionKey !== 'copy')
    return (
      <div key={group.groupKey} className={group.isAccountOwner ? 'recording-turn own' : 'recording-turn'}>
        {!group.isAccountOwner ? (
          <div className={group.speakerName ? 'recording-turn-name' : 'recording-turn-name muted'}>{speakerLabel}</div>
        ) : null}
        <SwipeableLine
          className={group.isAccountOwner ? 'agent-line user' : 'agent-line assistant'}
          actionsLabel={formatRecordingLength(group.groupStartMS)}
          replyLabel={t('recordings.playFromHere')}
          copyLabel={t('common.copy')}
          replyIcon={PlayIcon}
          onReply={() => play(group.segments)}
          onCopy={() => copyText(group.segments.map(passageText).join(' '))}
          onCopyFailed={() => toast.failed(t('common.copyFailed'))}
          onTap={() => setActingOnGroupKey((previous) => (previous === group.groupKey ? null : group.groupKey))}
          extraActions={cornerActions.map((action) => (
            <IconButton
              key={action.actionKey}
              size="compact"
              label={action.label}
              icon={action.icon}
              onClick={action.onAct}
            />
          ))}
        >
          {group.segments.map((segment) => (
            <span
              key={segment.id}
              className={segment.id === citedSegmentId ? 'recording-passage cited' : 'recording-passage'}
            >
              {segment.id === citedSegmentId ? <span ref={citedElement} /> : null}
              {passageText(segment)}{' '}
            </span>
          ))}
          {actingOnGroupKey === group.groupKey ? (
            <LineActionPill
              label={t('recordings.passageActions')}
              actions={actions}
              onClose={() => setActingOnGroupKey(null)}
            />
          ) : null}
        </SwipeableLine>
      </div>
    )
  }

  return (
    <div className="recording-conversation">
      <ErrorMessage error={timeline.error} />
      {olderRunId ? (
        <div className="recording-earlier-notice muted">
          <span>{t('recordings.earlierTranscript')}</span>{' '}
          <button
            type="button"
            onClick={() =>
              setParameters((previous) => {
                const next = new URLSearchParams(previous)
                for (const name of ['version', 'run', 'startMS', 'endMS', 'transcriptPage']) next.delete(name)
                return next
              })
            }
          >
            {t('recordings.showLatestTranscript')}
          </button>
        </div>
      ) : null}
      {canFilterUnnamed && (isUnnamedOnly || segments.length > 0) ? (
        <div className="recording-conversation-filter">
          <SegmentedControl
            size="compact"
            label={t('recordings.unnamedOnly')}
            options={[{ key: 'unnamed', label: t('recordings.unnamedOnly') }]}
            selectedKey={isUnnamedOnly ? 'unnamed' : null}
            onSelect={() =>
              setParameters((previous) => {
                const next = new URLSearchParams(previous)
                if (isUnnamedOnly) next.delete('speakers')
                else next.set('speakers', 'unnamed')
                return next
              })
            }
          />
          {isUnnamedOnly && timeline.data ? (
            <span className="muted">
              {timeline.data.segmentCount === 1
                ? t('recordings.unnamedPassageCountOne')
                : t('recordings.unnamedPassageCount', { passageCount: String(timeline.data.segmentCount) })}
            </span>
          ) : null}
        </div>
      ) : null}
      {timeline.loading && !timeline.data ? <Loading /> : null}
      {timeline.data && groups.length === 0 ? (
        <SettingsEmpty>
          {t(
            isUnnamedOnly
              ? 'recordings.everySpeakerNamed'
              : isLive
                ? 'recordings.noWordsYet'
                : 'recordings.noTranscript',
          )}
        </SettingsEmpty>
      ) : null}
      {isLive && timeline.data?.hasMoreSegments ? (
        <div className="recording-earlier-notice muted">
          <button type="button" onClick={() => void showLatestWords()}>
            {t('recordings.showLatestWords')}
          </button>
        </div>
      ) : null}
      {groups.map(bubble)}
      <div ref={endOfConversation} />
      {transcript.timeline?.hasMoreSegments ? <div ref={moreSentinel} className="recording-more-sentinel" /> : null}
      {timeline.loading && timeline.data ? <Loading /> : null}
      {editingGroup ? (
        <BubbleTextDialog
          recordingId={recordingId}
          segments={editingGroup.segments}
          passageText={passageText}
          onClose={() => setEditingGroup(null)}
          onSaved={onChanged}
        />
      ) : null}
      {memoryGroup ? (
        <PassageMemoryDialog
          recordingId={recordingId}
          passageStartMS={memoryGroup.segments[0].segmentStartMS}
          passageEndMS={memoryGroup.segments[memoryGroup.segments.length - 1].segmentEndMS}
          onClose={() => setMemoryGroup(null)}
        />
      ) : null}
      {dialog ? (
        <RecordingEditDialog
          dialog={dialog}
          speakerNames={(speakers.data?.speakerIdentities ?? []).map((identity) => identity.confirmedName)}
          onClose={() => setDialog(null)}
          onSaved={async () => onChanged()}
        />
      ) : null}
    </div>
  )
}
