import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'

import { AI_CONSENT_REQUIRED_EVENT, graphql } from './api'
import { AI_CONSENT_WANTED_EVENT, AIConsentGate, AIConsentSettings } from './aiConsent'
import { ToastProvider } from './components/toast'
import { TranslationProvider } from './i18n/i18n'
import { SessionProvider } from './session'

vi.mock('./api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./api')>()),
  graphql: vi.fn(),
}))
afterEach(() => {
  cleanup()
  vi.resetAllMocks()
})

const PROVIDERS = [
  {
    providerName: 'OpenAI',
    isSelfHosted: false,
    usedFor: ['conversation', 'background'],
    privacyUrl: 'https://openai.com/policies/privacy-policy',
    isNew: true,
  },
  { providerName: 'OpenAI', isSelfHosted: true, usedFor: ['embeddings'], privacyUrl: '', isNew: true },
]

// The server's answers: whether the person agreed changes with the calls.
function serve(isGivenAtStart: boolean) {
  let isGiven = isGivenAtStart
  vi.mocked(graphql).mockImplementation(async (document) => {
    if (document.includes('GiveAIConsent')) isGiven = true
    if (document.includes('WithdrawAIConsent')) isGiven = false
    const view = {
      isConsentGiven: isGiven,
      isConsentNeeded: !isGiven,
      consentedAt: isGiven ? '2026-01-02T03:04:05Z' : null,
      providers: PROVIDERS,
    }
    if (document.includes('GiveAIConsent')) return { GiveAIConsent: view } as never
    if (document.includes('WithdrawAIConsent')) return { WithdrawAIConsent: view } as never
    return { ReadAIConsent: view } as never
  })
}

function renderIn(children: React.ReactNode) {
  return render(
    <TranslationProvider>
      <ToastProvider>
        <SessionProvider
          value={{
            userId: 'person-a',
            authenticated: true,
            authenticationRequired: true,
            username: 'person-a-login',
            passkeysEnabled: false,
            permissions: { everywhere: ['agent:use'], byDomain: [] },
            services: { isAssistantEnabled: true } as never,
          }}
        >
          <MemoryRouter>{children}</MemoryRouter>
        </SessionProvider>
      </ToastProvider>
    </TranslationProvider>,
  )
}

// settled is the agreement read and drawn, so that what listens for it does.
async function settled() {
  await waitFor(() => expect(calls('ReadAIConsent').length).toBe(1))
  await act(async () => {
    await Promise.resolve()
  })
}

function calls(name: string) {
  return vi.mocked(graphql).mock.calls.filter(([document]) => document.includes(name))
}

it('asks once when the assistant is first used, naming the services and what is sent', async () => {
  serve(false)
  renderIn(<AIConsentGate />)
  await settled()

  act(() => void window.dispatchEvent(new Event(AI_CONSENT_WANTED_EVENT)))
  const dialog = await screen.findByRole('dialog', { name: 'Allow your assistant to use an AI service?' })
  expect(dialog.textContent).toContain('OpenAI: conversations, background work')
  expect(dialog.textContent).toContain("a model run by this server's operator: search by meaning")
  expect(within(dialog).getByRole('link', { name: 'Privacy policy' }).getAttribute('href')).toBe(
    'https://openai.com/policies/privacy-policy',
  )
  expect(dialog.textContent).toContain('mail, calendar, contacts, notes, documents, photos, finance records')
  expect(dialog.textContent).toContain('Nothing is sent for advertising')

  fireEvent.click(screen.getByRole('button', { name: 'Allow' }))
  await waitFor(() => expect(calls('GiveAIConsent').length).toBe(1))
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
})

it('leaves the person alone after Not now until a turn is actually refused', async () => {
  serve(false)
  renderIn(<AIConsentGate />)
  await settled()

  act(() => void window.dispatchEvent(new Event(AI_CONSENT_WANTED_EVENT)))
  fireEvent.click(await screen.findByRole('button', { name: 'Not now' }))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(calls('GiveAIConsent').length).toBe(0)

  act(() => void window.dispatchEvent(new Event(AI_CONSENT_WANTED_EVENT)))
  expect(screen.queryByRole('dialog')).toBeNull()

  act(() => void window.dispatchEvent(new Event(AI_CONSENT_REQUIRED_EVENT)))
  expect(await screen.findByRole('dialog')).toBeTruthy()
})

it('does not ask somebody who already agreed', async () => {
  serve(true)
  renderIn(<AIConsentGate />)
  await settled()
  act(() => void window.dispatchEvent(new Event(AI_CONSENT_WANTED_EVENT)))
  act(() => void window.dispatchEvent(new Event(AI_CONSENT_REQUIRED_EVENT)))
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('shows the agreement in settings and withdraws it after saying the assistant turns off', async () => {
  serve(true)
  renderIn(<AIConsentSettings />)
  expect(
    await screen.findByText(/Allowed on .* Your assistant sends your data to OpenAI, a model run by this server/),
  ).toBeTruthy()

  fireEvent.click(screen.getByRole('button', { name: 'Withdraw' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog.textContent).toContain('Your assistant is turned off')
  fireEvent.click(within(dialog).getByRole('button', { name: 'Withdraw' }))

  await waitFor(() => expect(calls('WithdrawAIConsent').length).toBe(1))
  expect(await screen.findByText(/Not allowed\. Nothing of yours is sent to/)).toBeTruthy()
  expect(screen.getByRole('button', { name: 'Allow' })).toBeTruthy()
})

it('asks again, naming the new service, when the server uses one the person has not agreed to', async () => {
  vi.mocked(graphql).mockImplementation(
    async () =>
      ({
        ReadAIConsent: {
          isConsentGiven: true,
          isConsentNeeded: true,
          consentedAt: '2026-01-02T03:04:05Z',
          providers: [PROVIDERS[0], { ...PROVIDERS[1], isNew: false }],
        },
      }) as never,
  )
  renderIn(<AIConsentGate />)
  await settled()
  act(() => void window.dispatchEvent(new Event(AI_CONSENT_REQUIRED_EVENT)))
  const dialog = await screen.findByRole('dialog')
  expect(dialog.textContent).toContain('now uses an AI service you have not agreed to')
  expect(dialog.textContent).toContain('OpenAI (new)')
})

it('shows nothing when the server uses no AI service', async () => {
  vi.mocked(graphql).mockImplementation(
    async () =>
      ({ ReadAIConsent: { isConsentGiven: false, isConsentNeeded: false, consentedAt: null, providers: [] } }) as never,
  )
  renderIn(<AIConsentGate />)
  await settled()
  act(() => void window.dispatchEvent(new Event(AI_CONSENT_REQUIRED_EVENT)))
  expect(screen.queryByRole('dialog')).toBeNull()
})
