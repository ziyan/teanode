import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it } from 'vitest'

import { TranslationProvider } from '../i18n/i18n'
import { AppPromoCard, PHONE_APP_LINKS, readAppPromoDismissed, setAppPromoDismissed } from './appPromoCard'

beforeEach(() => window.localStorage.clear())
afterEach(cleanup)

it('offers both apps with their install links, and can be hidden', () => {
  let isDismissed = false
  render(
    <TranslationProvider>
      <AppPromoCard onDismiss={() => (isDismissed = true)} />
    </TranslationProvider>,
  )
  expect(screen.getByRole('heading', { name: 'TeaNode on your phone' })).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Join the iPhone test' }).getAttribute('href')).toBe(
    PHONE_APP_LINKS.iphone.installUrl,
  )
  expect(screen.getByRole('link', { name: 'Join the Android test' }).getAttribute('href')).toBe(
    PHONE_APP_LINKS.android.installUrl,
  )
  fireEvent.click(screen.getByRole('button', { name: 'TeaNode on your phone: Dismiss' }))
  expect(isDismissed).toBe(true)
})

it('has Restore in place of Dismiss among the dismissed cards', () => {
  let isRestored = false
  render(
    <TranslationProvider>
      <AppPromoCard onRestore={() => (isRestored = true)} />
    </TranslationProvider>,
  )
  expect(screen.queryByRole('button', { name: 'TeaNode on your phone: Dismiss' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'TeaNode on your phone: Restore' }))
  expect(isRestored).toBe(true)
})

it('remembers that the card was hidden in this browser', () => {
  expect(readAppPromoDismissed()).toBe(false)
  setAppPromoDismissed()
  expect(readAppPromoDismissed()).toBe(true)
  setAppPromoDismissed(false)
  expect(readAppPromoDismissed()).toBe(false)
})
