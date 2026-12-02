import { useCallback, useEffect, useState } from 'react'

import { AGENT_TURNED_EVENT } from './agentPreferences'
import { AI_CONSENT_REQUIRED_EVENT, graphql } from './api'
import { formatTime } from './components/common'
import { ConfirmDialog, FormDialog } from './components/dialog'
import { SettingsRow, SettingsSection } from './components/settingsList'
import { useToast } from './components/toast'
import { useTranslation } from './i18n/i18n'
import { hasPermission, useOptionalSession } from './session'

// Whether the person agreed that their assistant may send what it works with
// to the AI service this server uses. The server keeps the answer on the
// account, so the dashboard and the phone apps ask once between them, and the
// server refuses every turn until it is given. This module is the asking: the
// words, the dialog, the one place that listens for the refusal.

// Announced by the drawer when it opens on an assistant, and by the page of
// chats, which are the places the assistant is first used. The dialog opens
// once for it, and not again until the page is reloaded after "Not now".
export const AI_CONSENT_WANTED_EVENT = 'teanode:ai-consent-wanted'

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

// AIConsentProviders lists the services this server sends to, each with what
// it is used for and, where there is one, a link to its privacy policy.
export function AIConsentProviders({ consent }: { consent: AIConsent }) {
  const { t } = useTranslation()
  const uses = useUseWords()
  return (
    <ul>
      {consent.providers.map((provider) => (
        <li key={`${provider.providerName}-${provider.isSelfHosted}`}>
          <strong>{provider.isSelfHosted ? t('aiConsent.selfHosted') : provider.providerName}</strong>
          {provider.isNew && consent.isConsentGiven ? ` (${t('aiConsent.new')})` : ''}
          {': '}
          {uses(provider.usedFor)}
          {provider.privacyUrl ? (
            <>
              {' · '}
              <a href={provider.privacyUrl} target="_blank" rel="noopener noreferrer">
                {t('aiConsent.privacyPolicy')}
              </a>
            </>
          ) : null}
        </li>
      ))}
    </ul>
  )
}

// AIConsentWords is what the person is asked to agree to, in plain words:
// which services and for what, what is sent, and that none of it is for
// advertising.
export function AIConsentWords({ consent }: { consent: AIConsent }) {
  const { t } = useTranslation()
  return (
    <>
      <p>{consent.isConsentGiven ? t('aiConsent.addedService') : t('aiConsent.providersIntro')}</p>
      <AIConsentProviders consent={consent} />
      <p>{t('aiConsent.whatIsSent')}</p>
      <p>{t('aiConsent.noAds')}</p>
    </>
  )
}

// AIConsentDialog asks once, with two ways out. "Not now" leaves everything as
// it was: the assistant asks again the next time somebody tries to use it.
export function AIConsentDialog({ consent, onClose }: { consent: AIConsent; onClose: () => void }) {
  const { t } = useTranslation()
  const toast = useToast()
  const [busy, setBusy] = useState(false)

  async function allow() {
    setBusy(true)
    try {
      await giveAIConsent()
      toast.done(t('aiConsent.allowed'))
      onClose()
    } catch (caught) {
      toast.failure(caught, t('aiConsent.failed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormDialog
      title={t('aiConsent.title')}
      submitLabel={t('aiConsent.allow')}
      closeLabel={t('aiConsent.notNow')}
      busy={busy}
      onSubmit={() => void allow()}
      onClose={onClose}
    >
      <AIConsentWords consent={consent} />
    </FormDialog>
  )
}

// AIConsentGate is mounted once, inside the signed-in shell. It shows the
// dialog when the assistant is about to be used and the person has not
// agreed: when the drawer or the chats page says so, and whenever any answer
// is the server's refusal.
export function AIConsentGate() {
  const session = useOptionalSession()
  const isAssistantPerson = Boolean(
    session?.authenticated && session.services?.isAssistantEnabled && hasPermission(session.permissions, 'agent:use'),
  )
  const { consent } = useAIConsent()
  const [isShown, setIsShown] = useState(false)
  // After "Not now" the proactive ask waits for the next page load; the
  // refusal of a turn that was actually sent still asks.
  const [isDeclined, setIsDeclined] = useState(false)
  const isMissing = isAssistantPerson && consent !== null && consent.isConsentNeeded

  useEffect(() => {
    if (!isMissing) return
    const onRequired = () => setIsShown(true)
    const onWanted = () => {
      if (!isDeclined) setIsShown(true)
    }
    window.addEventListener(AI_CONSENT_REQUIRED_EVENT, onRequired)
    window.addEventListener(AI_CONSENT_WANTED_EVENT, onWanted)
    return () => {
      window.removeEventListener(AI_CONSENT_REQUIRED_EVENT, onRequired)
      window.removeEventListener(AI_CONSENT_WANTED_EVENT, onWanted)
    }
  }, [isMissing, isDeclined])

  if (!isShown || !isMissing || !consent) return null
  return (
    <AIConsentDialog
      consent={consent}
      onClose={() => {
        setIsShown(false)
        setIsDeclined(true)
      }}
    />
  )
}

// useAskForAIConsent says that the assistant is in use, so that the dialog
// opens if the person has not agreed. Called by what opens the assistant.
export function useAskForAIConsent(isInUse: boolean) {
  useEffect(() => {
    if (isInUse) window.dispatchEvent(new Event(AI_CONSENT_WANTED_EVENT))
  }, [isInUse])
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
          onClose={() => {
            setIsAsking(false)
            onChanged?.()
          }}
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
