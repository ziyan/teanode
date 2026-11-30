import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'

import { IconButton } from './iconButton'
import { TrashIcon } from './icons'
import { PageToolbar } from './pageToolbar'
import { SearchField } from './searchField'
import { SegmentedControl } from './segmentedControl'

vi.mock('../i18n/i18n', () => ({
  useTranslation: () => ({ t: (key: string) => (key === 'common.clearSearch' ? 'Clear the search' : key) }),
}))

afterEach(cleanup)

it('names an icon button by its label, and draws it at one of two sizes', () => {
  const onClick = vi.fn()
  render(
    <IconButton
      label="Delete the list"
      icon={<TrashIcon size={12} />}
      size="compact"
      tone="danger"
      onClick={onClick}
    />,
  )
  const button = screen.getByRole('button', { name: 'Delete the list' })
  expect(button.className).toBe('icon-button is-compact is-danger')
  fireEvent.click(button)
  expect(onClick).toHaveBeenCalledTimes(1)
})

it('says a toggling icon button is pressed, and only when it toggles', () => {
  const { rerender } = render(<IconButton label="Listen" icon={<TrashIcon />} isPressed />)
  expect(screen.getByRole('button', { name: 'Listen' }).getAttribute('aria-pressed')).toBe('true')
  expect(screen.getByRole('button', { name: 'Listen' }).className).toContain('is-pressed')
  rerender(<IconButton label="Listen" icon={<TrashIcon />} />)
  expect(screen.getByRole('button', { name: 'Listen' }).hasAttribute('aria-pressed')).toBe(false)
})

it('is a link when it goes somewhere, and a button that cannot be pressed when that is disabled', () => {
  const { rerender } = render(
    <MemoryRouter>
      <IconButton label="The week after" icon={<TrashIcon />} to="/journal/week/2026-12-07" />
    </MemoryRouter>,
  )
  expect(screen.getByRole('link', { name: 'The week after' }).getAttribute('href')).toBe('/journal/week/2026-12-07')
  rerender(
    <MemoryRouter>
      <IconButton label="The week after" icon={<TrashIcon />} to="/journal/week/2026-12-07" disabled />
    </MemoryRouter>,
  )
  expect(screen.queryByRole('link')).toBeNull()
  expect((screen.getByRole('button', { name: 'The week after' }) as HTMLButtonElement).disabled).toBe(true)
})

it('passes a handler and attributes to a link as it would to a button', () => {
  const onClick = vi.fn()
  render(
    <MemoryRouter>
      <IconButton label="Open the page" icon={<TrashIcon />} to="/journal" onClick={onClick} data-kind="pager" />
    </MemoryRouter>,
  )
  const link = screen.getByRole('link', { name: 'Open the page' })
  expect(link.getAttribute('data-kind')).toBe('pager')
  fireEvent.click(link)
  expect(onClick).toHaveBeenCalledTimes(1)
})

it('follows typing in a search field, and offers to clear it once something is in it', () => {
  const onChange = vi.fn()
  const { rerender } = render(<SearchField value="" onChange={onChange} label="Search the lists" />)
  const box = screen.getByRole('searchbox', { name: 'Search the lists' })
  expect(box.getAttribute('placeholder')).toBe('Search the lists')
  expect(screen.queryByRole('button', { name: 'Clear the search' })).toBeNull()
  fireEvent.change(box, { target: { value: 'milk' } })
  expect(onChange).toHaveBeenLastCalledWith('milk')
  rerender(<SearchField value="milk" onChange={onChange} label="Search the lists" />)
  fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }))
  expect(onChange).toHaveBeenLastCalledWith('')
  expect(document.activeElement).toBe(box)
})

it('submits a search on Enter, and clearing a submitted one submits nothing', () => {
  const onSubmit = vi.fn()
  render(<SearchField value="  rain " onChange={() => {}} onSubmit={onSubmit} label="Search the journal" />)
  fireEvent.submit(screen.getByRole('search'))
  expect(onSubmit).toHaveBeenLastCalledWith('rain')
  fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }))
  expect(onSubmit).toHaveBeenLastCalledWith('')
})

it('marks the chosen segment, as pressed for a button and as the page for a link', () => {
  const onSelect = vi.fn()
  render(
    <MemoryRouter>
      <SegmentedControl
        label="Which cards"
        options={[
          { key: 'all', label: 'All' },
          { key: 'unread', label: 'Unread' },
        ]}
        selectedKey="unread"
        onSelect={onSelect}
      />
      <SegmentedControl
        label="How long a period"
        options={[
          { key: 'day', label: 'Day', to: '/journal/2026-12-01' },
          { key: 'week', label: 'Week', to: '/journal/week/2026-12-01' },
        ]}
        selectedKey="week"
      />
    </MemoryRouter>,
  )
  expect(screen.getByRole('button', { name: 'Unread' }).getAttribute('aria-pressed')).toBe('true')
  expect(screen.getByRole('button', { name: 'All' }).getAttribute('aria-pressed')).toBe('false')
  fireEvent.click(screen.getByRole('button', { name: 'All' }))
  expect(onSelect).toHaveBeenLastCalledWith('all')
  const week = screen.getByRole('link', { name: 'Week' })
  expect(week.getAttribute('aria-current')).toBe('page')
  expect(week.className).toBe('active')
  expect(screen.getByRole('link', { name: 'Day' }).hasAttribute('aria-current')).toBe(false)
  expect(screen.getByRole('group', { name: 'How long a period' }).className).toBe('segmented')
})

it('says why one segment cannot be chosen on that segment alone', () => {
  const { container } = render(
    <SegmentedControl
      label="How to show it"
      options={[
        { key: 'plain', label: 'Plain' },
        { key: 'dark', label: 'Dark', isDisabled: true, tooltip: 'It is dark already' },
      ]}
      selectedKey="plain"
    />,
  )
  const anchors = container.querySelectorAll('.segmented > .tooltip-anchor')
  expect(anchors).toHaveLength(1)
  expect(anchors[0].textContent).toBe('Dark')
})

it('puts what goes at the far end of a toolbar in its own group', () => {
  const { container } = render(<PageToolbar end={<button type="button">New list</button>}>Search</PageToolbar>)
  expect(container.querySelector('.page-toolbar > .page-toolbar-end')?.textContent).toBe('New list')
})
