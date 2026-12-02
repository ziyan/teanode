import { useCallback, useEffect, useRef, useState } from 'react'

import { AGENT_TURNED_EVENT } from './agentPreferences'
import { AI_CONSENT_REQUIRED_EVENT, graphql } from './api'
import { formatTime } from './components/common'
import { ConfirmDialog } from './components/dialog'
import { GlobeIcon, ServerIcon, ShieldIcon } from './components/icons'
import { SettingsRow, SettingsSection } from './components/settingsList'
import { useToast } from './components/toast'
import { useTranslation } from './i18n/i18n'
import { hasPermission, useOptionalSession } from './session'

// Whether the person agreed that their assistant may send what it works with
// to the AI service this server uses. The server keeps the answer on the
// account, so the dashboard and the phone apps ask once between them, and the
// server refuses every turn until it is given. This module is the asking: the
// words, the dialog, the one place that listens for the refusal.

// Announced after the agreement was given or withdrawn, so that the dialog
// and the settings row follow it at once.
export const AI_CONSENT_CHANGED_EVENT = 'teanode:ai-consent-changed'

export interface AIConsentProvider {
  providerName: string
  isSelfHosted: boolean
  // What this server uses it for, as codes: conversation, background,
  // decisions, embeddings, transcription, voice.
  usedFor: string[]
  privacyUrl: string
  // Added after the person agreed, or they have not agreed at all.
  isNew: boolean
}

export interface AIConsent {
  isConsentGiven: boolean
  // The server uses a service the person has not agreed to; false while it
  // uses none, and then nobody is asked.
  isConsentNeeded: boolean
  consentedAt: string | null
  providers: AIConsentProvider[]
}

const FIELDS =
  '{ isConsentGiven isConsentNeeded consentedAt providers { providerName isSelfHosted usedFor privacyUrl isNew } }'

export async function readAIConsent(): Promise<AIConsent> {
  const data = await graphql<{ ReadAIConsent: AIConsent }>(`query { ReadAIConsent ${FIELDS} }`)
  return data.ReadAIConsent
}

export async function giveAIConsent(): Promise<AIConsent> {
  const data = await graphql<{ GiveAIConsent: AIConsent }>(`mutation { GiveAIConsent ${FIELDS} }`)
  window.dispatchEvent(new Event(AI_CONSENT_CHANGED_EVENT))
  return data.GiveAIConsent
}

export async function withdrawAIConsent(): Promise<AIConsent> {
  const data = await graphql<{ WithdrawAIConsent: AIConsent }>(`mutation { WithdrawAIConsent ${FIELDS} }`)
  window.dispatchEvent(new Event(AI_CONSENT_CHANGED_EVENT))
  return data.WithdrawAIConsent
}

// providerNames is the services as a list in a sentence: each by its name,
// and a model the operator runs as that.
export function useProviderNames(): (providers: AIConsentProvider[]) => string {
  const { t } = useTranslation()
  return useCallback(
    (providers: AIConsentProvider[]) =>
      providers
        .map((provider) => (provider.isSelfHosted ? t('aiConsent.selfHosted') : provider.providerName))
        .join(', '),
    [t],
  )
}

// useAIConsent is the agreement as the server has it, read again whenever
// somebody gives or withdraws it. Null until it has been read, and when it
// cannot be, which asks nothing of anybody.
export function useAIConsent(): { consent: AIConsent | null; reload: () => void } {
  const [consent, setConsent] = useState<AIConsent | null>(null)
  const reload = useCallback(() => {
    readAIConsent()
      .then((answer) => setConsent(answer ?? null))
      .catch(() => setConsent(null))
  }, [])
  useEffect(() => {
    reload()
    window.addEventListener(AI_CONSENT_CHANGED_EVENT, reload)
    return () => window.removeEventListener(AI_CONSENT_CHANGED_EVENT, reload)
  }, [reload])
  return { consent, reload }
}

// useUseWords says what a service is used for, in the person's language.
function useUseWords(): (codes: string[]) => string {
  const { t } = useTranslation()
  return useCallback(
    (codes: string[]) =>
      codes
        .map((code) => {
          switch (code) {
            case 'conversation':
              return t('aiConsent.useConversation')
            case 'background':
              return t('aiConsent.useBackground')
            case 'decisions':
              return t('aiConsent.useDecisions')
            case 'embeddings':
              return t('aiConsent.useEmbeddings')
            case 'transcription':
              return t('aiConsent.useTranscription')
            case 'voice':
              return t('aiConsent.useVoice')
            default:
              return code
          }
        })
        .join(', '),
    [t],
  )
}

// AIConsentProviders lists the services this server sends to, one row for
// each in the manner of a welcome screen: a symbol, the name, what it is used
// for and, where one is configured, a link to its privacy policy. The list
// scrolls in a box of its own, so the title, the small print and Continue
// stay in view however many services a server uses.
export function AIConsentProviders({ consent }: { consent: AIConsent }) {
  const { t } = useTranslation()
  const uses = useUseWords()
  return (
    <ul className="ai-consent-providers">
      {consent.providers.map((provider) => (
        <li key={`${provider.providerName}-${provider.isSelfHosted}`}>
          <span className="ai-consent-provider-symbol">
            {provider.isSelfHosted ? <ServerIcon size={28} /> : <GlobeIcon size={28} />}
          </span>
          <span className="ai-consent-provider-words">
            <strong>
              {provider.isSelfHosted ? t('aiConsent.selfHosted') : provider.providerName}
              {provider.isNew && consent.isConsentGiven ? ` (${t('aiConsent.new')})` : ''}
            </strong>
            <span className="muted">{uses(provider.usedFor)}</span>
            {provider.privacyUrl ? (
              <a href={provider.privacyUrl} target="_blank" rel="noopener noreferrer">
                {t('aiConsent.privacyPolicy')}
              </a>
            ) : null}
          </span>
        </li>
      ))}
    </ul>
  )
}

// AIConsentDialog asks whether the assistant may send the person's data to
// the AI services, as a welcome screen does: a title in two lines, one row
// for each service, what is sent in small print, and Continue. Asked by the
// dashboard itself it has no other way out, since the assistant is most of
// the dashboard: a person who does not agree leaves, or withdraws later in
// Settings, which turns the assistant off. Opened from Settings, onDismiss
// lets Escape and a click beside it close it again.
export function AIConsentDialog({
  consent,
  onDone,
  onDismiss,
}: {
  consent: AIConsent
  onDone: () => void
  onDismiss?: () => void
}) {
  const { t } = useTranslation()
  const toast = useToast()
  const [busy, setBusy] = useState(false)
  const dismissRef = useRef(onDismiss)
  dismissRef.current = onDismiss
  const continueRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    continueRef.current?.focus()
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape' && !event.defaultPrevented) dismissRef.current?.()
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [])

  async function allow() {
    setBusy(true)
    try {
      await giveAIConsent()
      toast.done(t('aiConsent.allowed'))
      onDone()
    } catch (caught) {
      toast.failure(caught, t('aiConsent.failed'))
    } finally {
      setBusy(false)
    }
  }

  const isAskedAgain = consent.isConsentGiven
  return (
    <div className="dialog-scrim" onMouseDown={(event) => event.target === event.currentTarget && onDismiss?.()}>
      <div className="dialog ai-consent-dialog" role="dialog" aria-modal="true" aria-labelledby="ai-consent-title">
        <h2 id="ai-consent-title" className="ai-consent-title">
          <span className="ai-consent-title-lead">
            {t(isAskedAgain ? 'aiConsent.titleAgainLead' : 'aiConsent.titleLead')}
          </span>{' '}
          <span>{t(isAskedAgain ? 'aiConsent.titleAgainRest' : 'aiConsent.titleRest')}</span>
        </h2>
        <AIConsentProviders consent={consent} />
        <div className="ai-consent-small-print">
          <ShieldIcon size={22} />
          <p>{t('aiConsent.whatIsSent')}</p>
          <p>
            {t('aiConsent.noAds')} {t('aiConsent.continueAllows')}
          </p>
        </div>
        <button
          ref={continueRef}
          type="button"
          className="primary ai-consent-continue"
          disabled={busy}
          onClick={() => void allow()}
        >
          {t('aiConsent.continue')}
        </button>
      </div>
    </div>
  )
}

// AIConsentGate is mounted once, inside the signed-in shell. It shows the
// dialog as soon as the dashboard opens on somebody who has not agreed and
// whose assistant is on (the server says which), since nearly every page uses
// the assistant, and whenever any answer is the server's refusal.
export function AIConsentGate() {
  const session = useOptionalSession()
  const isAssistantPerson = Boolean(
    session?.authenticated && session.services?.isAssistantEnabled && hasPermission(session.permissions, 'agent:use'),
  )
  const { consent, reload } = useAIConsent()
  const isMissing = isAssistantPerson && consent !== null && consent.isConsentNeeded

  // A refusal means what was read may be out of date (the operator added a
  // service since): read it again, and the dialog follows.
  useEffect(() => {
    window.addEventListener(AI_CONSENT_REQUIRED_EVENT, reload)
    return () => window.removeEventListener(AI_CONSENT_REQUIRED_EVENT, reload)
  }, [reload])

  if (!isMissing || !consent) return null
  return <AIConsentDialog consent={consent} onDone={reload} />
}

// AIConsentSettings is the row in the agent's settings: what was agreed and
// when, with the one button that undoes it. Withdrawing turns the assistant
// off, which the dialog says before it does.
export function AIConsentSettings({ onChanged }: { onChanged?: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const names = useProviderNames()
  const { consent } = useAIConsent()
  const [isAsking, setIsAsking] = useState(false)
  const [isWithdrawing, setIsWithdrawing] = useState(false)
  const [busy, setBusy] = useState(false)
  // A server that uses no AI service has nothing to agree to or withdraw.
  if (!consent || consent.providers.length === 0) return null

  const providers = names(consent.providers)
  async function withdraw() {
    setBusy(true)
    try {
      await withdrawAIConsent()
      toast.done(t('aiConsent.withdrawn'))
      setIsWithdrawing(false)
      // The agent was turned off with it: the page and the drawer read that.
      window.dispatchEvent(new Event(AGENT_TURNED_EVENT))
      onChanged?.()
    } catch (caught) {
      toast.failure(caught, t('aiConsent.failed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <SettingsSection card>
      <SettingsRow
        title={t('aiConsent.settingsTitle')}
        subtitle={
          consent.isConsentGiven && !consent.isConsentNeeded && consent.consentedAt
            ? t('aiConsent.settingsAllowed', { date: formatTime(consent.consentedAt), providers })
            : consent.isConsentGiven
              ? t('aiConsent.settingsAskAgain', { providers })
              : t('aiConsent.settingsNotAllowed', { providers })
        }
        actions={
          consent.isConsentGiven && !consent.isConsentNeeded ? (
            <button type="button" className="danger" disabled={busy} onClick={() => setIsWithdrawing(true)}>
              {t('aiConsent.withdraw')}
            </button>
          ) : (
            <button type="button" className="primary" disabled={busy} onClick={() => setIsAsking(true)}>
              {t('aiConsent.allow')}
            </button>
          )
        }
      />
      {isAsking && (
        <AIConsentDialog
          consent={consent}
          onDone={() => {
            setIsAsking(false)
            onChanged?.()
          }}
          onDismiss={() => setIsAsking(false)}
        />
      )}
      {isWithdrawing && (
        <ConfirmDialog
          title={t('aiConsent.withdrawTitle')}
          body={t('aiConsent.withdrawBody')}
          confirmLabel={t('aiConsent.withdraw')}
          busy={busy}
          onConfirm={() => void withdraw()}
          onClose={() => setIsWithdrawing(false)}
        />
      )}
    </SettingsSection>
  )
}
