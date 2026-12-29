import { describe, expect, it } from 'vitest'

import { parseFeedLayout } from './feedLayouts'
import { screenKeyName } from './herdrScreenKeys'
import { ProjectQuestion } from './codingStatus'
import { render, screen } from '@testing-library/react'
import { TranslationProvider } from '../i18n/i18n'
import { ToastProvider } from './toast'

describe('project feed layout', () => {
  it('reads a project when newer optional fields are absent', () => {
    const layout = parseFeedLayout('project', JSON.stringify({
      projectId: 'garden', projectName: 'Garden', projectSteps: [
        { stepLabel: 'Paths', stepState: 'done' },
      ],
    }))
    expect(layout?.kind).toBe('project')
    if (layout?.kind !== 'project') return
    expect(layout.project.progressFraction).toBeNull()
    expect(layout.project.projectSteps).toEqual([{ stepLabel: 'Paths', stepState: 'done' }])
    expect(layout.project.question).toBeNull()
  })

  it('falls back to the card body for malformed project data', () => {
    expect(parseFeedLayout('project', '{"projectName":"Garden"}')).toBeNull()
    expect(parseFeedLayout('project', '{broken')).toBeNull()
  })
})

describe('physical keys on a focused screen', () => {
  const key = (value: string, options: { ctrlKey?: boolean; shiftKey?: boolean } = {}) =>
    screenKeyName({ key: value, ctrlKey: options.ctrlKey ?? false, shiftKey: options.shiftKey ?? false,
      altKey: false, metaKey: false } as React.KeyboardEvent)

  it('uses herdr names for ordinary keys', () => {
    expect(key('Escape')).toBe('esc')
    expect(key('ArrowLeft')).toBe('left')
    expect(key('Tab', { shiftKey: true })).toBe('shift+tab')
  })

  it('leaves browser shortcuts alone', () => {
    expect(key('r', { ctrlKey: true })).toBeNull()
    expect(key('w', { ctrlKey: true })).toBeNull()
  })
})

it('shows a suggested answer even when it is absent from the options', () => {
  render(<TranslationProvider><ToastProvider><ProjectQuestion question={{
    questionId: 'question', questionLabel: 'Q-1', questionText: 'Which path?',
    suggestedAnswer: 'The garden path', answerOptions: ['The forest path'],
  }} /></ToastProvider></TranslationProvider>)
  expect(screen.getByRole('button', { name: 'The garden path' })).toBeTruthy()
  expect(screen.getByRole('button', { name: 'The forest path' })).toBeTruthy()
})
