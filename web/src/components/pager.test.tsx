import { act, cleanup, render, screen } from '@testing-library/react'
import { useLayoutEffect, useState } from 'react'
import { MemoryRouter, useLocation, useSearchParams } from 'react-router-dom'
import { afterEach, expect, it } from 'vitest'

import { useKeepPageInRange, usePageInAddress } from './pager'

afterEach(cleanup)

let load: () => void = () => undefined

// A list that was asked for past its end, with somebody typing a search at
// the moment its rows appear.
function ListPage() {
  const [totalCount, setTotalCount] = useState<number | null>(null)
  const [, setParameters] = useSearchParams()
  const { pageIndex, pageSize, setPageIndex } = usePageInAddress()
  useKeepPageInRange(pageIndex, pageSize, totalCount, setPageIndex)
  load = () => setTotalCount(3)
  useLayoutEffect(() => {
    if (totalCount === null) return
    setParameters(
      (previous) => {
        const written = new URLSearchParams(previous)
        written.set('q', 'bread')
        written.delete('page')
        return written
      },
      { replace: true },
    )
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [totalCount])
  return <output data-testid="where">{useLocation().search}</output>
}

it('keeps a search typed as the list appears when the page asked for is past its end', () => {
  render(
    <MemoryRouter initialEntries={['/list?page=2']}>
      <ListPage />
    </MemoryRouter>,
  )
  act(() => load())
  expect(screen.getByTestId('where').textContent).toBe('?q=bread')
})
