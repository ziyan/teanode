import { describe, expect, it } from 'vitest'

import { plainText, suggestedRepliesOf, withoutHiddenComments, withoutPartialMarker } from './suggestions'

describe('suggestedRepliesOf', () => {
  it('leaves an answer without the line alone', () => {
    expect(suggestedRepliesOf('How can I help?')).toEqual({ displayText: 'How can I help?', suggestions: [] })
  })

  it('reads the replies and takes the line off', () => {
    expect(suggestedRepliesOf('Which one?\n<!--suggestions:["The red one","The blue one"]-->')).toEqual({
      displayText: 'Which one?',
      suggestions: ['The red one', 'The blue one'],
    })
  })

  it('takes off a line it cannot use, and offers nothing', () => {
    for (const line of [
      '<!--suggestions:["Only one"]-->',
      '<!--suggestions:["A","B","C","D","E","F","G"]-->',
      '<!--suggestions:["Fine",""]-->',
      '<!--suggestions:[not json]-->',
    ]) {
      expect(suggestedRepliesOf('Which one?\n' + line)).toEqual({ displayText: 'Which one?', suggestions: [] })
    }
  })
})

describe('withoutPartialMarker', () => {
  it('hides a line still being written', () => {
    expect(withoutPartialMarker('Which one?\n<!--sugg')).toBe('Which one?')
    expect(withoutPartialMarker('Which one?\n<!--suggestions:["The red')).toBe('Which one?')
  })

  it('hides a finished line too', () => {
    expect(withoutPartialMarker('Which one?\n<!--suggestions:["A","B"]-->')).toBe('Which one?')
  })

  it('leaves other comments alone', () => {
    expect(withoutPartialMarker('A note <!-- kept -->')).toBe('A note <!-- kept -->')
    expect(withoutPartialMarker('A note <!-- kept')).toBe('A note <!-- kept')
  })
})

describe('withoutHiddenComments', () => {
  it('takes off every comment, whole or cut off', () => {
    expect(withoutHiddenComments('Saved. <!-- kept: 3 --> Anything else?')).toBe('Saved.  Anything else?')
    expect(withoutHiddenComments('Done.\n<!--\nnote\n-->\nBye.')).toBe('Done.\n\nBye.')
    expect(withoutHiddenComments('Working on it <!--sugg')).toBe('Working on it ')
  })

  it('leaves a comment shown as code alone', () => {
    const fenced = 'Use:\n```html\n<!-- a note -->\n```\nOkay.'
    expect(withoutHiddenComments(fenced)).toBe(fenced)
    expect(withoutHiddenComments('Write `<!-- a note -->` to comment.')).toBe('Write `<!-- a note -->` to comment.')
  })
})

describe('plainText', () => {
  it('takes the marks off an answer', () => {
    expect(plainText('Got it, the **tea set is ready**, see [the list](https://example.com/list) and `code`.')).toBe(
      'Got it, the tea set is ready, see the list and code.',
    )
  })

  it('reads a picture as its words and drops the hidden line', () => {
    expect(
      plainText('![a kettle](https://example.com/kettle.png) __Boiled__\n<!--suggestions:["Thanks","Later"]-->'),
    ).toBe('a kettle Boiled')
  })
})
