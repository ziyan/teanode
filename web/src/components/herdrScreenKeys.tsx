import { useEffect, useRef, useState } from 'react'

import { graphql } from '../api'
import { useTranslation } from '../i18n/i18n'
import { HERDR_DOCUMENTS, type HerdrSession } from './herdrSessions'
import { useToast } from './toast'

const quickKeys = [
  ['esc', 'Esc'], ['enter', 'Enter'], ['ctrl+c', 'Ctrl+C'],
  ['tab', 'Tab'], ['shift+tab', 'Shift+Tab'],
  ['up', '↑'], ['down', '↓'], ['left', '←'], ['right', '→'],
  ['backspace', 'Backspace'],
]

export function screenKeyName(event: React.KeyboardEvent): string | null {
  if (event.metaKey || event.altKey || event.nativeEvent?.isComposing) return null
  if (event.ctrlKey) {
    return !event.shiftKey && event.key.toLowerCase() === 'c' && !window.getSelection()?.toString() ? 'ctrl+c' : null
  }
  if (event.key === 'Tab') return event.shiftKey ? 'shift+tab' : 'tab'
  if (event.key === ' ') return 'space'
  if (Array.from(event.key).length === 1) return event.key
  if (event.shiftKey) return null
  const named: Record<string, string> = {
    Escape: 'esc', Enter: 'enter', ArrowUp: 'up', ArrowDown: 'down',
    ArrowLeft: 'left', ArrowRight: 'right', Backspace: 'backspace',
  }
  return named[event.key] ?? null
}

export function HerdrScreenKeys({ session, onPressed, children }: {
  session: HerdrSession
  onPressed: (screenText: string, after: HerdrSession) => void
  children: React.ReactNode
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const screen = useRef<HTMLDivElement>(null)
  const queue = useRef(Promise.resolve())
  const pendingCount = useRef(0)
  const [isFocused, setFocused] = useState(false)
  const [isMoreOpen, setMoreOpen] = useState(false)
  const [isBusy, setBusy] = useState(false)
  const [hasPressedIdleInterrupt, setPressedIdleInterrupt] = useState(false)
  const [character, setCharacter] = useState('')
  const [selectedKey, setSelectedKey] = useState('')
  const [hasCtrl, setCtrl] = useState(false)
  const [hasAlt, setAlt] = useState(false)
  const [hasShift, setShift] = useState(false)

  useEffect(() => {
    if (!isFocused) return
    const releaseFocus = (event: PointerEvent) => {
      if (event.target instanceof Node && !screen.current?.contains(event.target)) screen.current?.blur()
    }
    document.addEventListener('pointerdown', releaseFocus)
    return () => document.removeEventListener('pointerdown', releaseFocus)
  }, [isFocused])

  const press = (keyName: string) => {
    if (keyName === 'ctrl+c' && session.herdrSessionState === 'idle') setPressedIdleInterrupt(true)
    else setPressedIdleInterrupt(false)
    pendingCount.current += 1
    setBusy(true)
    queue.current = queue.current.catch(() => undefined).then(async () => {
      try {
        const response = await graphql<{ PressAgentHerdrKeys: { herdrSession: HerdrSession; screenText: string } }>(
          HERDR_DOCUMENTS.PressAgentHerdrKeys,
          { computer: session.computer, paneId: session.paneId, keyNames: [keyName], shouldKeepColor: true },
        )
        onPressed(response.PressAgentHerdrKeys.screenText, response.PressAgentHerdrKeys.herdrSession)
      } catch (caught) {
        toast.failure(caught, t('herdr.pressFailed'))
      } finally {
        pendingCount.current -= 1
        if (pendingCount.current === 0) setBusy(false)
      }
    })
  }
  const custom = selectedKey || character.slice(0, 1)
  const combined = [hasCtrl ? 'ctrl' : '', hasAlt ? 'alt' : '', hasShift ? 'shift' : '', custom].filter(Boolean).join('+')
  return <div className="herdr-screen-controls">
    <div ref={screen} tabIndex={0} role="region" className={isFocused ? 'herdr-screen-focus is-focused' : 'herdr-screen-focus'}
      aria-label={t('herdr.screenFocus')}
      onClick={() => screen.current?.focus()}
      onFocus={() => setFocused(true)} onBlur={() => setFocused(false)}
      onKeyDown={(event) => {
        if (event.target !== screen.current) return
        const keyName = screenKeyName(event)
        if (!keyName) return
        event.preventDefault()
        press(keyName)
      }}>{children}</div>
    <div className="herdr-key-row" role="group" aria-label={t('herdr.screenKeys')}>
      {quickKeys.map(([keyName, label]) => <button key={keyName} type="button" onClick={() => press(keyName)}>{label}</button>)}
      <button type="button" aria-expanded={isMoreOpen} onClick={() => setMoreOpen(!isMoreOpen)}>{t('herdr.moreKeys')}</button>
      {isFocused ? <button type="button" onClick={() => { setFocused(false); screen.current?.blur() }}>{t('herdr.stopTyping')}</button> : null}
    </div>
    {isMoreOpen ? <div className="herdr-key-more">
      <label><span>{t('herdr.keyCharacter')}</span><input maxLength={1} value={character}
        onChange={(event) => { setCharacter(event.target.value); setSelectedKey('') }} /></label>
      <label><span>{t('herdr.keyNamed')}</span><select value={selectedKey} onChange={(event) => { setSelectedKey(event.target.value); setCharacter('') }}>
        <option value=""></option>
        <option value="space">Space</option>
        {Array.from({ length: 12 }, (_, index) => <option key={index} value={`f${index + 1}`}>{`F${index + 1}`}</option>)}
      </select></label>
      {[[hasCtrl, setCtrl, 'Ctrl'], [hasAlt, setAlt, 'Alt'], [hasShift, setShift, 'Shift']].map(([checked, setChecked, label]) =>
        <label key={label as string} className="checkbox"><input type="checkbox" checked={checked as boolean}
          onChange={(event) => (setChecked as (value: boolean) => void)(event.target.checked)} />{label as string}</label>)}
      <button type="button" disabled={!custom} onClick={() => press(combined)}>{t('herdr.pressKey')}</button>
    </div> : null}
    {hasPressedIdleInterrupt ? <p className="warn">{t('herdr.secondInterruptEnds')}</p> : null}
    {isBusy ? <span className="visually-hidden" role="status">{t('herdr.pressingKey')}</span> : null}
  </div>
}
