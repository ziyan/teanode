import { afterEach, describe, expect, it } from 'vitest'
import { setImpersonating } from '../api'
import {
  IMPERSONATION_LOCATION_MESSAGE,
  isAskedOfThisDrawer,
  isLocationPermissionGranted,
  readBrowserLocation,
  readFreshBrowserLocation,
  RECENTLY_SENT_MS,
} from './browserLocation'

afterEach(() => setImpersonating(false))

function geolocationThat(answer: (success: PositionCallback, failure: PositionErrorCallback) => void): Geolocation {
  return {
    getCurrentPosition: (success: PositionCallback, failure?: PositionErrorCallback | null) =>
      answer(success, failure ?? (() => undefined)),
    watchPosition: () => 0,
    clearWatch: () => undefined,
  } as Geolocation
}

describe('readBrowserLocation', () => {
  it('says where the browser is', async () => {
    const geolocation = geolocationThat((success) =>
      success({
        coords: { latitude: 12.34, longitude: -56.78, accuracy: 35 } as GeolocationCoordinates,
        timestamp: Date.UTC(2026, 0, 2, 3, 4, 5),
      } as GeolocationPosition),
    )
    await expect(readBrowserLocation(geolocation, true)).resolves.toEqual({
      latitudeDegrees: 12.34,
      longitudeDegrees: -56.78,
      accuracyMeters: 35,
      measuredAt: '2026-01-02T03:04:05.000Z',
    })
  })

  it('never reads where the browser is while an operator is signed in as the person', async () => {
    setImpersonating(true)
    const geolocation = geolocationThat(() => {
      throw new Error('asked')
    })
    expect(await readBrowserLocation(geolocation, true)).toEqual({ errorMessage: IMPERSONATION_LOCATION_MESSAGE })
    expect(await readFreshBrowserLocation(geolocation, true)).toEqual({ errorMessage: IMPERSONATION_LOCATION_MESSAGE })
    expect(await isLocationPermissionGranted()).toBe(false)
  })

  it('says why when the person did not allow it', async () => {
    const geolocation = geolocationThat((_, failure) => failure({ code: 1 } as GeolocationPositionError))
    const answer = await readBrowserLocation(geolocation, true)
    expect(answer.latitudeDegrees).toBeUndefined()
    expect(answer.errorMessage).toMatch(/not allowed/)
  })

  it('does not ask on a page that is not secure, or a browser without geolocation', async () => {
    expect((await readBrowserLocation(undefined, true)).errorMessage).toMatch(/cannot share/)
    const geolocation = geolocationThat(() => {
      throw new Error('asked')
    })
    expect((await readBrowserLocation(geolocation, false)).errorMessage).toMatch(/https/)
  })
})

describe('readFreshBrowserLocation', () => {
  function optionsAskedBy(read: typeof readBrowserLocation): Promise<PositionOptions | undefined> {
    return new Promise((resolve) => {
      const geolocation = {
        getCurrentPosition: (success: PositionCallback, _failure: unknown, options?: PositionOptions) => {
          success({ coords: { latitude: 1, longitude: 2, accuracy: 3 }, timestamp: 0 } as GeolocationPosition)
          resolve(options)
        },
      } as unknown as Geolocation
      void read(geolocation, true)
    })
  }

  it('never takes a fix the browser kept, and asks for the precise one', async () => {
    expect(await optionsAskedBy(readFreshBrowserLocation)).toEqual({
      enableHighAccuracy: true,
      timeout: 30_000,
      maximumAge: 0,
    })
  })

  it('leaves the agent answer able to take a fix up to five minutes old', async () => {
    expect(await optionsAskedBy(readBrowserLocation)).toMatchObject({ enableHighAccuracy: true, maximumAge: 300_000 })
  })
})

describe('isAskedOfThisDrawer', () => {
  const now = 1_000_000_000
  it('answers a turn that names it, and only that drawer answers', () => {
    const asked = { askedDrawerId: 'drawer-a', lastSentAt: now - 60_000, now, isVisible: true }
    expect(isAskedOfThisDrawer({ ...asked, drawerId: 'drawer-a', isVisible: false })).toBe(true)
    expect(isAskedOfThisDrawer({ ...asked, drawerId: 'drawer-b' })).toBe(false)
  })

  it('answers a turn no drawer sent only when the person sent from here lately and is looking', () => {
    const unnamed = { askedDrawerId: undefined, drawerId: 'drawer-a', now }
    expect(isAskedOfThisDrawer({ ...unnamed, lastSentAt: now - 60_000, isVisible: true })).toBe(true)
    expect(isAskedOfThisDrawer({ ...unnamed, lastSentAt: now - 60_000, isVisible: false })).toBe(false)
    expect(isAskedOfThisDrawer({ ...unnamed, lastSentAt: now - RECENTLY_SENT_MS - 1, isVisible: true })).toBe(false)
    expect(isAskedOfThisDrawer({ ...unnamed, lastSentAt: 0, isVisible: true })).toBe(false)
  })
})
