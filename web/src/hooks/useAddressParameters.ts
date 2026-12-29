import { useCallback, useContext } from 'react'
import { type Location, type Navigator, UNSAFE_NavigationContext, useLocation, useSearchParams } from 'react-router-dom'

// BrowserRouter and MemoryRouter update history before React renders the new
// location. Two writers in one event must start from what the last one wrote.
export function useAddressParameters(): ReturnType<typeof useSearchParams> {
  const [parameters, setParameters] = useSearchParams()
  const { pathname } = useLocation()
  const history: Navigator & { location?: Location } = useContext(UNSAFE_NavigationContext).navigator
  const write = useCallback<typeof setParameters>(
    (next, options) => {
      const current = history.location
      if (current && current.pathname !== pathname) return
      if (current && typeof next === 'function') {
        setParameters(next(new URLSearchParams(current.search)), options)
      } else {
        setParameters(next, options)
      }
    },
    [history, pathname, setParameters],
  )
  return [parameters, write]
}
