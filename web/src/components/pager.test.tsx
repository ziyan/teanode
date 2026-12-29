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

it('keeps the filter when the page reset is the second write in one click', () => {
  function FilteredList() {
    const [, setParameters] = useSearchParams()
    const { setPageIndex } = usePageInAddress()
    const search = useLocation().search
    function filterList() {
      setParameters((previous) => {
        previous.set('q', 'bread')
        return previous
      })
      setPageIndex(0, { replace: true })
    }
    return <button onClick={filterList}>{search}</button>
  }
  render(
    <MemoryRouter initialEntries={['/list?tab=in-cart&page=2']}>
      <FilteredList />
    </MemoryRouter>,
  )
  const button = screen.getByRole('button')
  act(() => button.click())
  expect(button.textContent).toBe('?tab=in-cart&q=bread')
})

it('keeps both corrections when two lists shrink together', () => {
  function TwoLists({ loaded }: { loaded: boolean }) {
    const visits = usePageInAddress()
    const places = usePageInAddress({ pageParameter: 'placesPage' })
    useKeepPageInRange(visits.pageIndex, visits.pageSize, loaded ? 1 : null, visits.setPageIndex)
    useKeepPageInRange(places.pageIndex, places.pageSize, loaded ? 60 : null, places.setPageIndex)
    return <output>{useLocation().search}</output>
  }
  const lists = (loaded: boolean) => (
    <MemoryRouter initialEntries={['/list?page=4&placesPage=5&q=park']}>
      <TwoLists loaded={loaded} />
    </MemoryRouter>
  )
  const view = render(lists(false))
  view.rerender(lists(true))
  expect(screen.getByRole('status').textContent).toBe('?placesPage=2&q=park')
})
