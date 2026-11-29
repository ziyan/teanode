import { Fragment, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'

import { graphql, isNotFound, subscribe } from '../api'
import { Avatar } from '../components/avatar'
import { PageHeadingActions } from '../components/breadcrumb'
import { ErrorMessage, Loading, Tag } from '../components/common'
import { ConfirmDialog, FormDialog } from '../components/dialog'
import { BellOffIcon, MapIcon, MoreIcon, PauseIcon, PencilIcon } from '../components/icons'
import { isLocationPermissionGranted, readFreshBrowserLocation } from '../components/browserLocation'
import { LocationAddressChooser } from '../components/locationAddressChooser'
import { LocationCheckInDialog } from '../components/locationCheckIn'
import {
  anHourAfter,
  dayKeyOf,
  dayRange,
  durationText,
  LABEL_KEYS,
  LocationNotificationMute,
  LocationPause,
  LocationPoint,
  LocationView,
  MAXIMUM_PAUSE_DAYS,
  PAUSE_FIELDS,
  pauseDurationSeconds,
  PERSON_FIELDS,
  Place,
  PLACE_FIELDS,
  PlaceVisit,
  parseDayKey,
  pathThroughVisits,
  placeSubtitle,
  placeTitle,
  tomorrowMorning,
  LocationSharingLimit,
  SHARE_LEVEL_RANKS,
  TRAVEL_MODES,
  TRAVEL_PERIODS,
  TRAVEL_TOTAL_FIELDS,
  TravelPeriod,
  TravelTotal,
  travelDistanceText,
  travelRange,
  Trip,
  TripLeg,
  TRIP_FIELDS,
  VISIT_FIELDS,
  visitDurationText,
} from '../components/locationData'
import { LocationMap, MapPerson, MapPlace } from '../components/locationMap'
import { LocationSetup } from '../components/locationSetup'
import { LocationSharing } from '../components/locationShare'
import { MenuButton } from '../components/menuButton'
import { Pager, useKeepPageInRange, usePageInAddress } from '../components/pager'
import { PLACE_LABELS, PlaceLabelIcon } from '../components/placeLabelIcon'
import { personName } from '../components/personLabel'
import { RelativeTime } from '../components/relativeTime'
import { SettingsEmpty, SettingsSection } from '../components/settingsList'
import { Select } from '../components/select'
import { Tabs } from '../components/tabs'
import { useToast } from '../components/toast'
import { TravelModeIcon } from '../components/travelModeIcon'
import { useQuery } from '../components/useQuery'
import { Key, useTranslation } from '../i18n/i18n'
import { personPath } from '../lib/circlePeople'
import { LOCATION_TABS } from '../pageTabs'
import { useIsImperial } from './journal/journalApi'
import { hasPermission, useSession } from '../session'

// Where the person is and has been, and who shares it with them: a map, the
// visit in progress under it, and four tabs. Visits are by day, newest first,
// in pages, with the trips between them; Places are the ones the person named
// or labeled first; Travel is the distance traveled by each way of travel per
// day, week, month or year; Sharing is who sees where they are. The tab and the day are in the address.

// The tabs are in pageTabs.ts, so the search box offers the same ones.
// While somebody else is looked at: Sharing is only ever the person's own.
const OTHERS_TABS = LOCATION_TABS.filter((each) => each.id !== 'sharing')

// How often the people on the map are read again when the live feed says
// nothing: a feed that dropped, or a person who moved while it was down.
const PEOPLE_FALLBACK_REFRESH_MS = 60_000

// A timer cannot be set further ahead than this; a pause that ends later is
// waited for in steps. Read again a moment after the end, in case this
// browser's clock is a little ahead of the server's.
const LONGEST_TIMER_MS = 2 ** 31 - 1
const PAUSE_END_GRACE_MS = 1000

// Where the pauses of a list with no day begin: before any position was
// recorded.
const PAUSES_FROM = '2000-01-01T00:00:00Z'

// Remembered in this browser once the person has said "Not now" to the setup.
const SETUP_DISMISSED_KEY = 'teanode.location.setupDismissed'

function readIsSetupDismissed(): boolean {
  try {
    return window.localStorage.getItem(SETUP_DISMISSED_KEY) === 'true'
  } catch {
    return false
  }
}

const MINIMUM_RADIUS_METERS = 25
const MAXIMUM_RADIUS_METERS = 2000

const GET_LOCATION = `query ($userId: String) { GetLocation(userId: $userId) { ${PERSON_FIELDS} } }`
const LOCATION_EVENTS = `subscription { LocationEvents { userId } }`
const LIST_SHARED_LOCATIONS = `query { ListSharedLocations { ${PERSON_FIELDS} grantedShareLevel } }`
const READ_LOCATION_SHARING_LIMIT = `query {
  ReadLocationSharingLimit { shareLevelLimit sharingLimitReason phonePermission isRecordingOn reportedAt }
}`
// The people named in the banner about what the person shares back, before
// "and N more".
const MAXIMUM_REDUCED_PEOPLE_SHOWN = 3
const LIST_VISITS = `query ($userId: String, $from: DateTime, $until: DateTime, $placeId: String,
  $offset: Int, $limitCount: Int) {
  ListLocationVisits(userId: $userId, from: $from, until: $until, placeId: $placeId,
    offset: $offset, limitCount: $limitCount) {
    placeVisits { ${VISIT_FIELDS} photoCount photosTakenBefore photos { id smallPreviewUrl } } nextOffset
  }
}`
// The place an address names, when it is not on the loaded page.
const READ_PLACE = `query ($userId: String, $placeId: String!) {
  ReadPlace(userId: $userId, placeId: $placeId) { ${PLACE_FIELDS} }
}`
const LIST_POINTS = `query ($userId: String, $from: DateTime!, $until: DateTime!) {
  ListLocationPoints(userId: $userId, from: $from, until: $until) { latitudeDegrees longitudeDegrees accuracyMeters measuredAt }
}`
const LIST_PLACES = `query ($userId: String, $placeLabel: String, $query: String, $offset: Int, $limitCount: Int) {
  ListPlaces(userId: $userId, placeLabel: $placeLabel, query: $query, offset: $offset, limitCount: $limitCount) {
    places { ${PLACE_FIELDS} } nextOffset
  }
}`
const SAVE_PLACE = `mutation ($placeId: String, $placeName: String, $placeLabel: String, $radiusMeters: Float,
  $latitudeDegrees: Float, $longitudeDegrees: Float, $addressText: String) {
  SavePlace(placeId: $placeId, placeName: $placeName, placeLabel: $placeLabel, radiusMeters: $radiusMeters,
    latitudeDegrees: $latitudeDegrees, longitudeDegrees: $longitudeDegrees, addressText: $addressText) { id }
}`
const FORGET_PLACE = `mutation ($placeId: String!) { ForgetPlace(placeId: $placeId) }`
const FORGET_PLACE_VISIT = `mutation ($placeVisitId: String!) { ForgetPlaceVisit(placeVisitId: $placeVisitId) }`
const LIST_PAUSES = `query ($userId: String, $from: DateTime!, $until: DateTime!) {
  ListLocationPauses(userId: $userId, from: $from, until: $until) { ${PAUSE_FIELDS} }
}`
const PAUSE_LOCATION = `mutation ($endedAt: DateTime) { PauseLocation(endedAt: $endedAt) { ${PAUSE_FIELDS} } }`
const RESUME_LOCATION = `mutation { ResumeLocation }`
const MUTE_LOCATION_NOTIFICATIONS = `mutation ($userId: String!, $mutedUntil: DateTime) {
  MuteLocationNotifications(userId: $userId, mutedUntil: $mutedUntil) { mutedUntil }
}`
const UNMUTE_LOCATION_NOTIFICATIONS = `mutation ($userId: String!) { UnmuteLocationNotifications(userId: $userId) }`
const LIST_TRIPS = `query ($userId: String, $from: DateTime!, $until: DateTime!, $offset: Int, $limitCount: Int) {
  ListTrips(userId: $userId, from: $from, until: $until, offset: $offset, limitCount: $limitCount) { trips { ${TRIP_FIELDS} } nextOffset }
}`
const SET_TRIP_LEG_TRAVEL_MODE = `mutation ($tripLegId: String!, $travelMode: String) {
  SetTripLegTravelMode(tripLegId: $tripLegId, travelMode: $travelMode) { id travelMode isTravelModeCorrected }
}`
const LIST_TRAVEL_TOTALS = `query ($userId: String, $period: String!, $from: DateTime!, $until: DateTime!) {
  ListTravelTotals(userId: $userId, period: $period, from: $from, until: $until) { ${TRAVEL_TOTAL_FIELDS} }
}`
const ERASE_LOCATION_HISTORY = `mutation ($from: DateTime, $until: DateTime) {
  EraseLocationHistory(from: $from, until: $until) { pointCount visitCount placeCount }
}`

type VisitPage = { placeVisits: PlaceVisit[]; nextOffset: number | null }
type PlacePage = { places: Place[]; nextOffset: number | null }
// The trips are read this many to a page, and no more pages than the maximum
// are followed, so a very long span of visits cannot ask without end.
const TRIPS_PAGE_SIZE = 200
const MAXIMUM_TRIPS_PAGES = 10

type TripPage = { trips: Trip[]; nextOffset: number | null }
type DayRange = { from: string; until: string }

// A row of the timeline: a visit, a stretch of time recording was paused, or
// the trip from one visit to the next.
type TimelineRow =
  | { kind: 'visit'; key: string; dayKey: string; momentMS: number; visit: PlaceVisit }
  | { kind: 'pause'; key: string; dayKey: string; momentMS: number; pause: LocationPause }
  | { kind: 'trip'; key: string; dayKey: string; momentMS: number; trip: Trip }

// The words for each way of travel.
const TRAVEL_MODE_KEYS: Record<string, Key> = {
  walk: 'location.travelMode.walk',
  run: 'location.travelMode.run',
  bike: 'location.travelMode.bike',
  car: 'location.travelMode.car',
  bus: 'location.travelMode.bus',
  train: 'location.travelMode.train',
  boat: 'location.travelMode.boat',
  plane: 'location.travelMode.plane',
}

const DEFAULT_TRAVEL_PERIOD: TravelPeriod = 'day'
const TRAVEL_PERIOD_KEYS: Record<TravelPeriod, Key> = {
  day: 'location.travelPeriodDay',
  week: 'location.travelPeriodWeek',
  month: 'location.travelPeriodMonth',
  year: 'location.travelPeriodYear',
}

// How long after the last keystroke the words typed to find a place are asked
// about, so the server is not asked for every letter.
const SEARCH_PATIENCE_MS = 300

// How many of a place's visits its editor lists.
const PLACE_VISITS_SHOWN_COUNT = 10

// What a query was asked, kept with its answer: a query keeps the previous
// answer while the next is on its way, and rows of another person, day or page
// must not stand under the new heading.
type Answered<Answer> = { requestKey: string; answer: Answer }
function answeredFor<Answer>(data: Answered<Answer> | null, requestKey: string): Answer | null {
  return data && data.requestKey === requestKey ? data.answer : null
}

// LabelFilter is the choice of one label, or all of them.
function LabelFilter({ value, onChange }: { value: string; onChange: (placeLabel: string) => void }) {
  const { t } = useTranslation()
  return (
    <label>
      <span>{t('location.placeLabel')}</span>
      <Select
        value={value}
        label={t('location.placeLabel')}
        options={[
          { value: '', label: t('location.filterAllLabels') },
          ...PLACE_LABELS.map((each) => ({ value: each, label: t(LABEL_KEYS[each] as Key) })),
        ]}
        onChange={onChange}
      />
    </label>
  )
}

// LocationPage is /location.
export function LocationPage() {
  const session = useSession()
  const { t } = useTranslation()
  if (!hasPermission(session.permissions, 'location:use')) {
    return (
      <SettingsSection card title={t('location.title')}>
        <SettingsEmpty>{t('location.off')}</SettingsEmpty>
      </SettingsSection>
    )
  }
  return <LocationContent key={session.userId ?? ''} userId={session.userId ?? ''} />
}

// A place nobody has (or the viewer may not read) is null; any other failure
// is thrown, so a dropped connection does not take the place out of the
// address.
async function readLinkedPlace(userId: string | null, placeId: string): Promise<Place | null> {
  try {
    return (await graphql<{ ReadPlace: Place }>(READ_PLACE, { userId, placeId })).ReadPlace
  } catch (caught) {
    if (isNotFound(caught)) return null
    throw caught
  }
}

function LocationContent({ userId }: { userId: string }) {
  const { t, plural, language } = useTranslation()
  const isImperial = useIsImperial()
  const toast = useToast()
  const [parameters, setParameters] = useSearchParams()
  const requestedTab = parameters.get('tab')
  // Somebody else named in the address: their visits and places are shown,
  // and what is the person's own (sharing, checking in) is not offered.
  const isViewingOther = Boolean(parameters.get('person'))
  const shownTab = LOCATION_TABS.find((each) => each.id === requestedTab)?.id ?? 'visits'
  const tab = isViewingOther && shownTab === 'sharing' ? 'visits' : shownTab
  const dayStart = parseDayKey(parameters.get('day'))
  const dayKey = dayStart ? dayKeyOf(dayStart) : null
  const visitsPaging = usePageInAddress()
  const placesPaging = usePageInAddress({ pageParameter: 'placesPage', pageSizeParameter: 'placesRows' })
  // The filters of the places, in the address with the page: a label and
  // some words.
  const isKnownLabel = (value: string | null) => PLACE_LABELS.some((each) => each === value)
  const placesLabel = isKnownLabel(parameters.get('placesLabel')) ? (parameters.get('placesLabel') ?? '') : ''
  const placesQuery = parameters.get('placesQuery') ?? ''
  // The Travel tab's period and how many pages back from the newest it is,
  // in the address.
  const requestedPeriod = TRAVEL_PERIODS.find((each) => each === parameters.get('travelPeriod'))
  const travelPeriod: TravelPeriod = requestedPeriod ?? DEFAULT_TRAVEL_PERIOD
  const travelPageIndex = Math.max(0, Math.floor(Number(parameters.get('travelPage'))) || 0)

  // The person whose visits and places are shown, in the address, when it is
  // somebody sharing with this person. The person themselves is not in it.
  const requestedPersonId = parameters.get('person')
  const [selectedUserId, setSelectedUserId] = useState<string | null>(null)
  const [isSetupDismissed, setIsSetupDismissed] = useState(readIsSetupDismissed)
  // What the live feed has read again about people who moved, until the next
  // full reading of everybody replaces it.
  const [movedViews, setMovedViews] = useState<Record<string, LocationView>>({})
  // The selected place is in the address (`place`), so a link from a photo's
  // details lands on it.
  const selectedPlaceId = parameters.get('place')
  const [isCheckingIn, setIsCheckingIn] = useState(false)
  // Where this browser is, for a viewer with no recorded position. It is only
  // drawn: nothing is stored, and it is gone when the page is.
  const [browserPosition, setBrowserPosition] = useState<MapPerson | null>(null)
  const [isReadingBrowser, setIsReadingBrowser] = useState(false)
  const [editingPlace, setEditingPlace] = useState<Place | null>(null)
  const [forgettingPlace, setForgettingPlace] = useState<Place | null>(null)
  const [forgettingVisit, setForgettingVisit] = useState<PlaceVisit | null>(null)
  const [addressPlace, setAddressPlace] = useState<Place | null>(null)
  // What the person is asked to erase: one day, or everything.
  const [erasing, setErasing] = useState<{ range: DayRange | null } | null>(null)
  const [placesSearchText, setPlacesSearchText] = useState(placesQuery)
  const [isBusy, setIsBusy] = useState(false)
  // Whether the person's own pause is being set or ended.
  const [isChangingPause, setIsChangingPause] = useState(false)
  // Whether the mute of the chosen person's notices is being set or ended.
  const [isChangingMute, setIsChangingMute] = useState(false)
  // The leg whose way of travel is being corrected.
  const [changingTripLegId, setChangingTripLegId] = useState<string | null>(null)
  // Bumped when a timer for the end of a pause ran out before the end itself.
  const [pauseEndCheck, setPauseEndCheck] = useState(0)
  // Why the open dialog's work failed, shown in the dialog with what was typed
  // still in it.
  const [dialogProblem, setDialogProblem] = useState<string | null>(null)

  function changeParameters(changes: Record<string, string | null>, options?: { replace: boolean }) {
    setParameters((previous) => {
      const written = new URLSearchParams(previous)
      for (const [name, value] of Object.entries(changes)) {
        if (value === null) written.delete(name)
        else written.set(name, value)
      }
      return written
    }, options)
  }
  // Choosing a place replaces the address entry, so Back leaves the page
  // instead of stepping through every place that was clicked.
  const setSelectedPlaceId = (placeId: string | null) => changeParameters({ place: placeId }, { replace: true })
  const selectTab = (id: string) => changeParameters({ tab: id === 'visits' ? null : id })
  // A different period is a different table: back to the newest page.
  const selectTravelPeriod = (nextPeriod: TravelPeriod) =>
    changeParameters({ travelPeriod: nextPeriod === DEFAULT_TRAVEL_PERIOD ? null : nextPeriod, travelPage: null })
  const selectTravelPage = (pageIndex: number) =>
    changeParameters({ travelPage: pageIndex <= 0 ? null : String(pageIndex) })
  // A different day is a different list: back to its first page.
  const selectDay = (nextDayKey: string | null) => changeParameters({ day: nextDayKey, page: null })

  const range = useMemo(() => (dayStart ? dayRange(dayStart) : null), [dayStart])

  // Read again by the live feed and every minute, not by the page's default
  // ten-second timer.
  const me = useQuery(() => graphql<{ GetLocation: LocationView | null }>(GET_LOCATION), [userId], {
    refresh: false,
  })
  // The people sharing with this person. A failed first reading is shown above
  // the map, and a failed quiet one keeps what is on the map.
  const shared = useQuery(
    async () =>
      (await graphql<{ ListSharedLocations: LocationView[] | null }>(LIST_SHARED_LOCATIONS)).ListSharedLocations ?? [],
    [userId],
    { refresh: false },
  )
  // Why the person sees less of everybody, if they do. A failed reading only
  // leaves the banner out.
  const sharingLimit = useQuery(
    async () =>
      (await graphql<{ ReadLocationSharingLimit: LocationSharingLimit | null }>(READ_LOCATION_SHARING_LIMIT))
        .ReadLocationSharingLimit,
    [userId],
    { refresh: false },
  )
  // Somebody else's visits and places are read only when they share their
  // history; at "where I am now" there is nothing of theirs to list. Until the
  // people are read, a person in the address is not known to be sharing.
  const views = useMemo(
    () => [
      ...(me.data?.GetLocation ? [me.data.GetLocation] : []),
      ...(shared.data ?? []).map((view) => movedViews[view.userId] ?? view),
    ],
    [me.data, shared.data, movedViews],
  )
  const isPersonPending = requestedPersonId !== null && shared.data === null
  const isPersonUnreadable = isPersonPending && shared.error !== null && shared.error !== undefined
  const viewedPerson = useMemo(
    () => views.find((view) => view.userId === requestedPersonId && view.shareLevel !== 'owner') ?? null,
    [views, requestedPersonId],
  )
  const viewedUserId = viewedPerson?.userId ?? null
  const isReadOnly = viewedPerson !== null
  const canReadHistory = !isPersonPending && (viewedPerson === null || viewedPerson.shareLevel === 'history')

  // A person in the address who is not sharing (a stale link, or they stopped)
  // is taken out of it once the people are read, and the person is told, rather
  // than their own visits standing under a link that named somebody else.
  const isPersonGone = requestedPersonId !== null && shared.data !== null && viewedPerson === null
  useEffect(() => {
    if (!isPersonGone) return
    if (requestedPersonId !== userId) toast.failed(t('location.personNotSharing'))
    setParameters(
      (previous) => {
        const written = new URLSearchParams(previous)
        written.delete('person')
        written.delete('place')
        written.delete('page')
        written.delete('placesPage')
        return written
      },
      { replace: true },
    )
    // Once per link that is found stale.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isPersonGone, requestedPersonId])

  // Each answer carries what it was asked (the person, the day, the filters and
  // the page), so the rows of a different person, day or page are not shown
  // under the heading of the new one while its answer is on the way.
  const visitsRequestKey = JSON.stringify([
    viewedUserId,
    range?.from ?? null,
    visitsPaging.offset,
    visitsPaging.pageSize,
  ])
  const visits = useQuery(
    async (): Promise<Answered<VisitPage> | null> =>
      tab === 'visits' && canReadHistory
        ? {
            requestKey: visitsRequestKey,
            answer: (
              await graphql<{ ListLocationVisits: VisitPage }>(LIST_VISITS, {
                userId: viewedUserId,
                from: range?.from ?? null,
                until: range?.until ?? null,
                offset: visitsPaging.offset,
                limitCount: visitsPaging.pageSize,
              })
            ).ListLocationVisits,
          }
        : null,
    [tab, visitsRequestKey, userId, canReadHistory],
  )
  // The day whose path the map draws: the day chosen, or, with somebody
  // sharing chosen, today, so choosing them shows where they went, as the
  // iPhone's map does.
  const todayKey = dayKeyOf(new Date())
  const pathRange = useMemo(() => {
    if (range) return range
    const todayStart = parseDayKey(todayKey)
    return viewedUserId && todayStart ? dayRange(todayStart) : null
  }, [range, viewedUserId, todayKey])
  // The day's path is read when the day, the person or the page is, and again
  // when the live feed says the viewed person moved; not on a timer, since a
  // day holds thousands of positions and a day in the past does not change.
  const pointsRequestKey = JSON.stringify([viewedUserId, pathRange?.from ?? null])
  const points = useQuery(
    async (): Promise<Answered<LocationPoint[]>> => ({
      requestKey: pointsRequestKey,
      answer:
        pathRange && canReadHistory
          ? (
              await graphql<{ ListLocationPoints: LocationPoint[] }>(LIST_POINTS, {
                userId: viewedUserId,
                ...pathRange,
              })
            ).ListLocationPoints
          : [],
    }),
    [pointsRequestKey, userId, canReadHistory],
    { refresh: false },
  )
  const placesRequestKey = JSON.stringify([
    viewedUserId,
    placesLabel,
    placesQuery,
    placesPaging.offset,
    placesPaging.pageSize,
  ])
  const places = useQuery(
    async (): Promise<Answered<PlacePage> | null> =>
      tab === 'places' && canReadHistory
        ? {
            requestKey: placesRequestKey,
            answer: (
              await graphql<{ ListPlaces: PlacePage }>(LIST_PLACES, {
                userId: viewedUserId,
                placeLabel: placesLabel || null,
                query: placesQuery || null,
                offset: placesPaging.offset,
                limitCount: placesPaging.pageSize,
              })
            ).ListPlaces,
          }
        : null,
    [tab, placesRequestKey, userId, canReadHistory],
  )
  const visitPage = answeredFor(visits.data, visitsRequestKey)
  const placePage = answeredFor(places.data, placesRequestKey)
  const pointList = answeredFor(points.data, pointsRequestKey)

  // A page past the end, from a copied link or from the last row of the last
  // page having gone, steps back to the page before: an empty page is known
  // to be past the end, so the list holds no more than the rows before it.
  useKeepPageInRange(
    visitsPaging.pageIndex,
    visitsPaging.pageSize,
    visitPage && visitPage.placeVisits.length === 0 ? visitsPaging.offset : null,
    visitsPaging.setPageIndex,
  )
  useKeepPageInRange(
    placesPaging.pageIndex,
    placesPaging.pageSize,
    placePage && placePage.places.length === 0 ? placesPaging.offset : null,
    placesPaging.setPageIndex,
  )

  // The words typed to find a place are written to the address a moment after
  // the last keystroke, and start that list again from its first page.
  useEffect(() => {
    if (placesSearchText.trim() === placesQuery) return
    const timer = window.setTimeout(
      () => changeParameters({ placesQuery: placesSearchText.trim() || null, placesPage: null }),
      SEARCH_PATIENCE_MS,
    )
    return () => window.clearTimeout(timer)
    // changeParameters is new at every render and only writes the address.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [placesSearchText, placesQuery])

  const visitRows = useMemo(() => visitPage?.placeVisits ?? [], [visitPage])
  // The pauses among the visits shown: those that overlap the day, or the
  // span of the page of visits (the first page reaches to the longest a pause
  // can run ahead, the last back to before any position). A pause that falls
  // between two pages shows on neither.
  const pausesSpan = useMemo((): { from: string; until: string | null } | null => {
    if (range) return { from: range.from, until: range.until }
    if (!visitPage) return null
    const momentsMS = visitRows.flatMap((visit) =>
      [visit.arrivedAt, visit.departedAt].flatMap((moment) => (moment ? [new Date(moment).getTime()] : [])),
    )
    const hasOlderPage = visitPage.nextOffset != null
    return {
      from: hasOlderPage && momentsMS.length > 0 ? new Date(Math.min(...momentsMS)).toISOString() : PAUSES_FROM,
      until:
        visitsPaging.pageIndex === 0 || momentsMS.length === 0 ? null : new Date(Math.max(...momentsMS)).toISOString(),
    }
  }, [range, visitPage, visitRows, visitsPaging.pageIndex])
  const pausesRequestKey = JSON.stringify([viewedUserId, pausesSpan])
  const pauses = useQuery(
    async (): Promise<Answered<LocationPause[]> | null> =>
      tab === 'visits' && canReadHistory && pausesSpan
        ? {
            requestKey: pausesRequestKey,
            answer:
              (
                await graphql<{ ListLocationPauses: LocationPause[] | null }>(LIST_PAUSES, {
                  userId: viewedUserId,
                  from: pausesSpan.from,
                  until:
                    pausesSpan.until ??
                    new Date(Date.now() + (MAXIMUM_PAUSE_DAYS + 1) * 24 * 60 * 60 * 1000).toISOString(),
                })
              ).ListLocationPauses ?? [],
          }
        : null,
    [tab, pausesRequestKey, userId, canReadHistory],
    { refresh: false },
  )
  const pauseList = answeredFor(pauses.data, pausesRequestKey)
  // The trips among the visits shown: those in the day, or in the span of the
  // page of visits (from its oldest visit to its newest departure, the first
  // page reaching to tomorrow so a trip begun just now is in it).
  const tripsSpan = useMemo((): { from: string; until: string } | null => {
    if (range) return range
    if (!visitPage) return null
    const momentsMS = visitRows.flatMap((visit) =>
      [visit.arrivedAt, visit.departedAt].flatMap((moment) => (moment ? [new Date(moment).getTime()] : [])),
    )
    if (momentsMS.length === 0) return null
    return {
      from: new Date(Math.min(...momentsMS)).toISOString(),
      until: new Date(
        visitsPaging.pageIndex === 0 ? Date.now() + 24 * 60 * 60 * 1000 : Math.max(...momentsMS) + 60 * 1000,
      ).toISOString(),
    }
  }, [range, visitPage, visitRows, visitsPaging.pageIndex])
  // Every page of the trips in the span, up to the maximum pages.
  async function listAllTrips(userId: string | null, from: string, until: string): Promise<Trip[]> {
    const allTrips: Trip[] = []
    let offset: number | null = 0
    for (let pageIndex = 0; offset !== null && pageIndex < MAXIMUM_TRIPS_PAGES; pageIndex++) {
      const page: TripPage = (
        await graphql<{ ListTrips: TripPage }>(LIST_TRIPS, { userId, from, until, offset, limitCount: TRIPS_PAGE_SIZE })
      ).ListTrips
      allTrips.push(...page.trips)
      offset = page.nextOffset
    }
    return allTrips
  }
  const tripsRequestKey = JSON.stringify([viewedUserId, tripsSpan?.from ?? null, tripsSpan?.until ?? null])
  const trips = useQuery(
    async (): Promise<Answered<Trip[]> | null> =>
      tab === 'visits' && canReadHistory && tripsSpan
        ? {
            requestKey: tripsRequestKey,
            answer: await listAllTrips(viewedUserId, tripsSpan.from, tripsSpan.until),
          }
        : null,
    [tab, tripsRequestKey, userId, canReadHistory],
  )
  const tripList = answeredFor(trips.data, tripsRequestKey)

  // The Travel tab: the totals of one page of periods, for the person shown.
  const travelRequestKey = JSON.stringify([viewedUserId, travelPeriod, travelPageIndex])
  const travelTotals = useQuery(async (): Promise<Answered<TravelTotal[]> | null> => {
    if (tab !== 'travel' || !canReadHistory) return null
    const span = travelRange(travelPeriod, travelPageIndex, new Date())
    return {
      requestKey: travelRequestKey,
      answer:
        (
          await graphql<{ ListTravelTotals: TravelTotal[] | null }>(LIST_TRAVEL_TOTALS, {
            userId: viewedUserId,
            period: travelPeriod,
            from: span.from,
            until: span.until,
          })
        ).ListTravelTotals ?? [],
    }
  }, [tab, travelRequestKey, userId, canReadHistory])
  const travelTotalList = answeredFor(travelTotals.data, travelRequestKey)
  // The visits in the server's order, each pause put before the first visit
  // that began earlier than it. In a day's list a pause that began on an
  // earlier day stands at the day's start.
  const timelineRows = useMemo((): TimelineRow[] => {
    const rows: TimelineRow[] = visitRows.map((visit) => {
      const moment = visit.arrivedAt ?? visit.departedAt
      return {
        kind: 'visit',
        key: visit.id,
        dayKey: moment ? dayKeyOf(moment) : '',
        momentMS: moment ? new Date(moment).getTime() : 0,
        visit,
      }
    })
    const dayStartMS = range ? new Date(range.from).getTime() : 0
    // Pauses and trips, newest first, so between two visits the rows come out
    // newest first whatever their kinds. The list is newest first, so a row
    // stands in front of the first visit that began earlier than it did.
    const inserted: { startedAt: string; row: (momentMS: number) => TimelineRow }[] = [
      ...(pauseList ?? []).map((pause) => ({
        startedAt: pause.startedAt,
        row: (momentMS: number): TimelineRow => ({
          kind: 'pause',
          key: `pause-${pause.id}`,
          dayKey: dayKeyOf(new Date(momentMS)),
          momentMS,
          pause,
        }),
      })),
      ...(tripList ?? []).flatMap((trip) =>
        trip.legs.length === 0
          ? []
          : [
              {
                startedAt: trip.startedAt,
                row: (momentMS: number): TimelineRow => ({
                  kind: 'trip',
                  key: `trip-${trip.id}`,
                  dayKey: dayKeyOf(new Date(momentMS)),
                  momentMS,
                  trip,
                }),
              },
            ],
      ),
    ].sort((first, second) => new Date(second.startedAt).getTime() - new Date(first.startedAt).getTime())
    // Each goes right before the first visit that began earlier, or at the
    // same moment: a visit known only by its departure is placed at that
    // departure, which is when the trip leaving it starts. So it lands after
    // the newer rows already placed in front of that visit.
    for (const each of inserted) {
      const momentMS = Math.max(new Date(each.startedAt).getTime(), dayStartMS)
      const index = rows.findIndex((existing) => existing.kind === 'visit' && existing.momentMS <= momentMS)
      rows.splice(index < 0 ? rows.length : index, 0, each.row(momentMS))
    }
    return rows
  }, [visitRows, pauseList, tripList, range])
  // Where an open visit's window of photos ends: the moment its visits arrived,
  // not each render, so the links of a row do not change while it is shown.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const openVisitEndedAt = useMemo(() => Date.now(), [visitPage])
  // The places a person named or labeled come first, then the ones the map
  // named; within each the server's order stands. A page is sorted as it
  // comes, so a labeled place on a later page waits for its page.
  const placeRows = useMemo(() => {
    const rank = (place: Place) => (place.placeLabel ? 0 : place.isNamedByPerson ? 1 : 2)
    return [...(placePage?.places ?? [])].sort((first, second) => rank(first) - rank(second))
  }, [placePage])

  // A place named in the address that is not on the loaded page, or is filtered
  // out of it, is read by its id once the list has answered, so a link lands on
  // it whatever the page. An id nobody has is taken out of the address.
  const isSelectedPlaceListed =
    placeRows.some((each) => each.id === selectedPlaceId) || visitRows.some((each) => each.place.id === selectedPlaceId)
  const isListAnswered = tab === 'visits' ? visitPage !== null : tab === 'places' ? placePage !== null : true
  const shouldReadLinkedPlace = selectedPlaceId !== null && canReadHistory && isListAnswered && !isSelectedPlaceListed
  const linkedPlace = useQuery(
    async (): Promise<{ placeId: string; place: Place | null } | null> =>
      shouldReadLinkedPlace && selectedPlaceId !== null
        ? {
            placeId: selectedPlaceId,
            place: await readLinkedPlace(viewedUserId, selectedPlaceId),
          }
        : null,
    [shouldReadLinkedPlace, selectedPlaceId, viewedUserId],
    { refresh: false },
  )
  const linkedPlaceFound = linkedPlace.data?.placeId === selectedPlaceId ? linkedPlace.data.place : null
  const isLinkedPlaceUnknown = linkedPlace.data?.placeId === selectedPlaceId && linkedPlace.data.place === null
  useEffect(() => {
    if (!isLinkedPlaceUnknown) return
    changeParameters({ place: null }, { replace: true })
    // changeParameters is new at every render and only writes the address.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLinkedPlaceUnknown, selectedPlaceId])

  // A viewer with no recorded position sees where this browser is, once the
  // person has allowed it or asks for it.
  const hasNoOwnPosition = me.data !== null && !me.data.GetLocation?.latestPoint
  // The person's own pause in effect: it is what the notice under the map says.
  const ownPause = me.data?.GetLocation?.pause ?? null

  const mapPeople: MapPerson[] = useMemo(
    () => [
      ...(hasNoOwnPosition && browserPosition ? [browserPosition] : []),
      ...views.flatMap((view) => {
        // Somebody who paused has no pin, whatever the page last read of
        // them: the person's own is still where their phone last was.
        if (view.pause && view.shareLevel !== 'owner') return []
        // Somebody the person sees nothing of has no pin either.
        if (view.shareLevel === '') return []
        // The browser's position is the person's pin when it is drawn, not a
        // second one beside the place their visit is at.
        if (view.shareLevel === 'owner' && hasNoOwnPosition && browserPosition) return []
        // Where they are: their latest position, or, for somebody who shares
        // the place they are at and not their position, the middle of that
        // place, as the iPhone's map draws them.
        const place = view.openVisit?.place
        const position = view.latestPoint
          ? view.latestPoint
          : place
            ? { latitudeDegrees: place.latitudeDegrees, longitudeDegrees: place.longitudeDegrees, accuracyMeters: 0 }
            : null
        if (!position) return []
        return [
          {
            userId: view.userId,
            name: personName(view),
            avatarUrl: view.avatarUrl,
            avatarColorIndex: view.avatarColorIndex,
            latitudeDegrees: position.latitudeDegrees,
            longitudeDegrees: position.longitudeDegrees,
            accuracyMeters: position.accuracyMeters,
            isSelected: view.userId === (viewedUserId ?? selectedUserId),
          },
        ]
      }),
    ],
    [views, selectedUserId, viewedUserId, hasNoOwnPosition, browserPosition],
  )
  // The same places whatever the tab: the places of the list and of the
  // visits shown, once each. A map that changed with the tab redrew itself and
  // moved on every switch.
  const mapPlaces: MapPlace[] = useMemo(() => {
    const shown = [
      ...new Map(
        [...placeRows, ...visitRows.map((visit) => visit.place), ...(linkedPlaceFound ? [linkedPlaceFound] : [])].map(
          (place) => [place.id, place],
        ),
      ).values(),
    ]
    return shown.map((place) => ({
      id: place.id,
      placeName: placeTitle(place, t),
      placeLabel: place.placeLabel,
      latitudeDegrees: place.latitudeDegrees,
      longitudeDegrees: place.longitudeDegrees,
      radiusMeters: place.radiusMeters,
      isSelected: place.id === selectedPlaceId,
    }))
  }, [placeRows, visitRows, linkedPlaceFound, selectedPlaceId, t])
  const path = useMemo(
    () => (pathRange ? pathThroughVisits(pointList ?? [], visitRows, pathRange) : []),
    [pointList, visitRows, pathRange],
  )

  const timeFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { hour: 'numeric', minute: '2-digit' }),
    [language],
  )
  const dayFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' }),
    [language],
  )
  const weekdayTimeFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { weekday: 'short', hour: 'numeric', minute: '2-digit' }),
    [language],
  )
  const shortDayFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { month: 'short', day: 'numeric' }),
    [language],
  )
  const timeOf = (moment: string) => timeFormat.format(new Date(moment))
  const travelDayFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { weekday: 'short', month: 'short', day: 'numeric' }),
    [language],
  )
  const travelMonthFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { year: 'numeric', month: 'long' }),
    [language],
  )
  const travelYearFormat = useMemo(() => new Intl.DateTimeFormat(language, { year: 'numeric' }), [language])
  // The heading of a row of the totals: the day, "Week of Oct 20", "October
  // 2030" or "2030".
  const travelPeriodText = (periodStartDay: string): string => {
    const start = parseDayKey(periodStartDay) ?? new Date()
    if (travelPeriod === 'week') return t('location.travelWeekOf', { day: shortDayFormat.format(start) })
    if (travelPeriod === 'month') return travelMonthFormat.format(start)
    if (travelPeriod === 'year') return travelYearFormat.format(start)
    return travelDayFormat.format(start)
  }
  // The rows of the totals, newest period first, and a column for each way of
  // travel with any distance in them, in the usual order, any way this
  // dashboard does not know after them.
  const travelTable = useMemo(() => {
    const periods = new Map<string, Record<string, number>>()
    for (const total of travelTotalList ?? []) {
      const distances = periods.get(total.periodStartDay) ?? {}
      distances[total.travelMode] = (distances[total.travelMode] ?? 0) + total.distanceMeters
      periods.set(total.periodStartDay, distances)
    }
    const usedModes = new Set([...periods.values()].flatMap((distances) => Object.keys(distances)))
    const knownModes: string[] = TRAVEL_MODES.filter((each) => usedModes.has(each))
    const otherModes = [...usedModes].filter((each) => !knownModes.includes(each)).sort()
    return {
      modes: [...knownModes, ...otherModes],
      rows: [...periods.entries()]
        .sort(([first], [second]) => (first < second ? 1 : first > second ? -1 : 0))
        .map(([periodStartDay, distances]) => ({
          periodStartDay,
          distances,
          totalMeters: Object.values(distances).reduce((sum, each) => sum + each, 0),
        })),
    }
  }, [travelTotalList])
  // A person's arrival with its day when it was not today, so a visit begun
  // days ago does not read as this evening's: the weekday within the week,
  // the date alone beyond it, short enough to stay on one line on a phone.
  // The week reaches both ways, so the end of a pause set days ahead reads
  // the same as an arrival that long ago.
  const arrivalOf = (moment: string) => {
    if (dayKeyOf(moment) === dayKeyOf(new Date())) return timeOf(moment)
    const arrivedAt = new Date(moment)
    const isThisWeek = Math.abs(Date.now() - arrivedAt.getTime()) < 6 * 24 * 60 * 60 * 1000
    return isThisWeek ? weekdayTimeFormat.format(arrivedAt) : shortDayFormat.format(arrivedAt)
  }

  // Choosing a person centers the map on them. Somebody else is put in the
  // address, with their visits and places; the person themselves is not.
  function selectPerson(view: LocationView) {
    // A place belongs to whoever's list it was chosen from, so it is dropped
    // in the same address change that names the person.
    if (view.shareLevel === 'owner') {
      setSelectedUserId(view.userId)
      changeParameters({ person: null, place: null, page: null, placesPage: null })
    } else {
      setSelectedUserId(null)
      // Sharing is the person's own, so somebody chosen from it opens on
      // their visits, and the address says so.
      changeParameters({
        person: view.userId,
        place: null,
        page: null,
        placesPage: null,
        ...(shownTab === 'sharing' ? { tab: null } : {}),
      })
    }
  }

  function selectPlaceOnMap(placeId: string) {
    setSelectedPlaceId(placeId)
    setSelectedUserId(null)
    const place = placeRows.find((each) => each.id === placeId)
    if (tab === 'places' && place && !isReadOnly) setEditingPlace(place)
  }

  function reloadAll() {
    void me.reload()
    void visits.reload()
    void trips.reload()
    void places.reload()
    void pauses.reload()
  }

  // Everybody on the map is read again: the person and the people sharing with
  // them. Quietly, so the page does not go back to loading. What the live feed
  // read is dropped only once both answers are in, or every person would step
  // back to the older position for as long as the requests take.
  async function refreshPeople() {
    await Promise.all([me.reload(true), shared.reload(true)])
    setMovedViews({})
  }

  // A person the live feed says moved is read again by themselves, and the
  // person (the viewer) with the page's own reading. Somebody the page does not
  // know yet, who started sharing after the last full reading, and a person who
  // can no longer be read, because they stopped sharing, are each a reason to
  // read everybody again. The day's path is read again when it is the moved
  // person's.
  async function refreshMovedPerson(movedUserId: string) {
    if (movedUserId === (viewedUserId ?? userId)) {
      void points.reload(true)
      void pauses.reload(true)
    }
    if (movedUserId === userId) {
      await me.reload(true)
      return
    }
    if (!(shared.data ?? []).some((view) => view.userId === movedUserId)) {
      await refreshPeople()
      return
    }
    try {
      const answer = await graphql<{ GetLocation: LocationView | null }>(GET_LOCATION, { userId: movedUserId })
      const moved = answer.GetLocation
      if (moved) setMovedViews((previous) => ({ ...previous, [movedUserId]: moved }))
    } catch {
      await refreshPeople()
    }
  }

  // The latest of both, read by the feed without it starting again at every
  // render.
  const feedHandlers = useRef({ refreshMovedPerson, refreshPeople })
  feedHandlers.current = { refreshMovedPerson, refreshPeople }

  useEffect(() => {
    const stop = subscribe<{ LocationEvents: { userId: string } }>(
      LOCATION_EVENTS,
      {},
      (data) => void feedHandlers.current.refreshMovedPerson(data.LocationEvents.userId),
      // A feed that ended is covered by the minute refresh below.
      undefined,
      {
        // What happened while the socket was down is read again before the
        // feed resumes.
        beforeStart: async (isReconnecting) => {
          if (isReconnecting) await feedHandlers.current.refreshPeople()
        },
      },
    )
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') void feedHandlers.current.refreshPeople()
    }, PEOPLE_FALLBACK_REFRESH_MS)
    return () => {
      stop()
      window.clearInterval(timer)
    }
  }, [userId])

  // A timed pause that ends while the page is open: the people are read again
  // when it does, so its notice and its "Location paused" go without a reload.
  const pauseEndMS = useMemo(() => {
    const nowMS = Date.now()
    const endsMS = views.flatMap((view) =>
      view.pause?.endedAt ? [new Date(view.pause.endedAt).getTime()].filter((endMS) => endMS > nowMS) : [],
    )
    return endsMS.length > 0 ? Math.min(...endsMS) : null
    // pauseEndCheck makes the next end be looked for again after a step.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [views, pauseEndCheck])
  useEffect(() => {
    if (pauseEndMS === null) return
    const delayMS = Math.min(Math.max(pauseEndMS - Date.now(), 0) + PAUSE_END_GRACE_MS, LONGEST_TIMER_MS)
    const timer = window.setTimeout(() => {
      void feedHandlers.current.refreshPeople()
      void pauses.reload(true)
      setPauseEndCheck((previous) => previous + 1)
    }, delayMS)
    return () => window.clearTimeout(timer)
    // pauseEndCheck arms the timer again when it ran out before the end
    // itself (an end further ahead than a timer can wait), though the end is
    // the same. pauses.reload is new at every render and only reads the list
    // again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pauseEndMS, pauseEndCheck])

  // The words for a pause of the person's own.
  function ownPauseText(pause: LocationPause): string {
    return pause.endedAt
      ? t('location.pausedOwnUntil', { time: arrivalOf(pause.endedAt) })
      : t('location.pausedOwnOpen')
  }

  // Stops recording from now until the given moment, or until the person
  // resumes. The result is a toast; the page reads the person again.
  async function pauseRecording(endedAt: Date | null) {
    setIsChangingPause(true)
    try {
      const answer = await graphql<{ PauseLocation: LocationPause }>(PAUSE_LOCATION, {
        endedAt: endedAt ? endedAt.toISOString() : null,
      })
      toast.done(ownPauseText(answer.PauseLocation))
      void me.reload(true)
      void pauses.reload(true)
    } catch (failure) {
      toast.failed(failure instanceof Error && failure.message ? failure.message : t('location.pauseFailed'))
    } finally {
      setIsChangingPause(false)
    }
  }

  // The banner over the people: the person's own limit first, else the people
  // they see less of because of what they share back.
  const sharingBanner = useMemo(() => {
    const limit = sharingLimit.data
    if (limit && limit.sharingLimitReason) {
      const reason = limit.sharingLimitReason
      const keys: Record<string, { title: Key; body: Key } | undefined> = {
        paused: { title: 'location.limitNoneTitle', body: 'location.limitPausedBody' },
        recording_off: { title: 'location.limitNoneTitle', body: 'location.limitRecordingOffBody' },
        phone_location_off: { title: 'location.limitNoneTitle', body: 'location.limitPhoneOffBody' },
        phone_while_using: { title: 'location.limitVisitsTitle', body: 'location.limitWhileUsingBody' },
      }
      const found = keys[reason]
      if (!found) return null
      return {
        title: t(found.title),
        lines: [t(found.body)],
        // A pause has its own row with Resume right above the banner.
        action: null,
      }
    }
    const limitRank = SHARE_LEVEL_RANKS[limit?.shareLevelLimit ?? 'history'] ?? SHARE_LEVEL_RANKS.history
    const reduced = (shared.data ?? []).filter((view) => {
      if (view.shareLevel === 'owner' || view.grantedShareLevel === undefined) return false
      const grantedRank = SHARE_LEVEL_RANKS[view.grantedShareLevel] ?? 0
      return (SHARE_LEVEL_RANKS[view.shareLevel] ?? 0) < Math.min(grantedRank, limitRank)
    })
    if (reduced.length === 0) return null
    const lines = reduced
      .slice(0, MAXIMUM_REDUCED_PEOPLE_SHOWN)
      .map((view) =>
        view.shareLevel === ''
          ? t('location.reducedNoShare', { name: personName(view) })
          : t('location.reducedCurrentOnly', { name: personName(view) }),
      )
    if (reduced.length > MAXIMUM_REDUCED_PEOPLE_SHOWN) {
      lines.push(t('location.reducedMore', { moreCount: reduced.length - MAXIMUM_REDUCED_PEOPLE_SHOWN }))
    }
    return { title: t('location.reducedTitle'), lines, action: 'sharing' as const }
  }, [sharingLimit.data, shared.data, t])

  async function resumeRecording() {
    setIsChangingPause(true)
    try {
      await graphql<{ ResumeLocation: boolean }>(RESUME_LOCATION)
      toast.done(t('location.resumed'))
      void me.reload(true)
      void pauses.reload(true)
      void sharingLimit.reload(true)
      void shared.reload(true)
    } catch (failure) {
      toast.failed(failure instanceof Error && failure.message ? failure.message : t('location.resumeFailed'))
    } finally {
      setIsChangingPause(false)
    }
  }

  // The words for a mute of a person's arrived and left notices.
  function notificationMuteText(mute: LocationNotificationMute): string {
    return mute.mutedUntil
      ? t('location.notificationsMutedUntil', { time: arrivalOf(mute.mutedUntil) })
      : t('location.notificationsMutedOpen')
  }

  // Mutes the chosen person's arrived and left notices until the given moment,
  // or until the caller unmutes. The result is a toast; the people are read
  // again so the page shows the new state.
  async function muteNotifications(mutedUntil: Date | null) {
    if (!viewedUserId) return
    setIsChangingMute(true)
    try {
      const answer = await graphql<{ MuteLocationNotifications: LocationNotificationMute }>(
        MUTE_LOCATION_NOTIFICATIONS,
        { userId: viewedUserId, mutedUntil: mutedUntil ? mutedUntil.toISOString() : null },
      )
      toast.done(notificationMuteText(answer.MuteLocationNotifications))
      void shared.reload(true)
    } catch (failure) {
      toast.failed(failure instanceof Error && failure.message ? failure.message : t('location.muteFailed'))
    } finally {
      setIsChangingMute(false)
    }
  }

  async function unmuteNotifications() {
    if (!viewedUserId) return
    setIsChangingMute(true)
    try {
      await graphql<{ UnmuteLocationNotifications: boolean }>(UNMUTE_LOCATION_NOTIFICATIONS, {
        userId: viewedUserId,
      })
      toast.done(t('location.unmuted'))
      void shared.reload(true)
    } catch (failure) {
      toast.failed(failure instanceof Error && failure.message ? failure.message : t('location.unmuteFailed'))
    } finally {
      setIsChangingMute(false)
    }
  }

  // The words for a way of travel; one the dashboard does not know is shown
  // as the server wrote it.
  function travelModeName(travelMode: string): string {
    return TRAVEL_MODE_KEYS[travelMode] ? t(TRAVEL_MODE_KEYS[travelMode]) : travelMode
  }

  // Corrects the way of travel of one leg of the person's own trips, or, with
  // null, goes back to the detected one. The result is a toast; the trips are
  // read again so the row shows the new way.
  async function changeTravelMode(leg: TripLeg, travelMode: string | null) {
    setChangingTripLegId(leg.id)
    try {
      await graphql<{ SetTripLegTravelMode: { id: string } }>(SET_TRIP_LEG_TRAVEL_MODE, {
        tripLegId: leg.id,
        travelMode,
      })
      toast.done(
        travelMode
          ? t('location.tripLegChanged', { mode: travelModeName(travelMode) })
          : t('location.tripLegAsDetected', { mode: travelModeName(leg.detectedTravelMode) }),
      )
      void trips.reload(true)
    } catch (failure) {
      toast.failed(failure instanceof Error && failure.message ? failure.message : t('location.tripLegFailed'))
    } finally {
      setChangingTripLegId(null)
    }
  }

  // Work done from a dialog. A failure stays in the dialog.
  async function act(work: () => Promise<unknown>, done: string, failed: string): Promise<boolean> {
    setIsBusy(true)
    setDialogProblem(null)
    try {
      await work()
      toast.done(done)
      reloadAll()
      return true
    } catch (failure) {
      setDialogProblem(failure instanceof Error && failure.message ? failure.message : failed)
      return false
    } finally {
      setIsBusy(false)
    }
  }

  // Erases everything, or the day when a range is given.
  async function erase(erasedRange: DayRange | null) {
    setIsBusy(true)
    setDialogProblem(null)
    try {
      const answer = await graphql<{
        EraseLocationHistory: { pointCount: number; visitCount: number; placeCount: number }
      }>(ERASE_LOCATION_HISTORY, erasedRange ?? {})
      toast.done(t('location.erased', answer.EraseLocationHistory))
      setErasing(null)
      setSelectedPlaceId(null)
      reloadAll()
      void points.reload()
    } catch (failure) {
      setDialogProblem(failure instanceof Error && failure.message ? failure.message : t('location.eraseFailed'))
    } finally {
      setIsBusy(false)
    }
  }

  function rangeText(visit: PlaceVisit): string {
    if (visit.arrivedAt && visit.departedAt) {
      return t('location.timeRange', { from: timeOf(visit.arrivedAt), until: timeOf(visit.departedAt) })
    }
    if (visit.arrivedAt) return t('location.timeSince', { from: timeOf(visit.arrivedAt) })
    if (visit.departedAt) return t('location.timeUntil', { until: timeOf(visit.departedAt) })
    return ''
  }

  // How long a pause lasted, or that it is on.
  function pauseLengthText(pause: LocationPause): string {
    const durationSeconds = pauseDurationSeconds(pause, Date.now())
    return durationSeconds === null
      ? t('location.pausedNow')
      : visitDurationText({ durationSeconds, departedAt: pause.endedAt }, t)
  }

  // When a pause began and ended, or that it began and has no end. A pause
  // that ends on another day than it began gives both with their days.
  function pauseRangeText(pause: LocationPause): string {
    if (pause.endedAt) {
      if (dayKeyOf(pause.startedAt) === dayKeyOf(pause.endedAt)) {
        return t('location.timeRange', { from: timeOf(pause.startedAt), until: timeOf(pause.endedAt) })
      }
      return t('location.timeRange', { from: arrivalOf(pause.startedAt), until: arrivalOf(pause.endedAt) })
    }
    return t('location.timeSince', { from: timeOf(pause.startedAt) })
  }

  // The pictures taken during a visit, in its card under the place's name: up
  // to four, and the number of the rest when there are more. They open the
  // Photos library over the visit's own window of time.
  function photoStrip(visit: PlaceVisit) {
    const photos = visit.photos ?? []
    if (!visit.photoCount || photos.length === 0 || !visit.arrivedAt) return null
    const windowQuery = new URLSearchParams({
      after: new Date(visit.arrivedAt).toISOString(),
      before: new Date(visit.photosTakenBefore ?? visit.departedAt ?? openVisitEndedAt).toISOString(),
    }).toString()
    const title = placeTitle(visit.place, t)
    const moreCount = visit.photoCount - photos.length
    return (
      <div className="location-visit-photos">
        {photos.map((photo) => (
          <Link
            key={photo.id}
            to={`/photos/${encodeURIComponent(photo.id)}?${windowQuery}`}
            className="location-visit-photo"
            aria-label={t('location.visitPhoto', { place: title, time: rangeText(visit) })}
          >
            <img src={photo.smallPreviewUrl} alt="" loading="lazy" draggable={false} />
          </Link>
        ))}
        {moreCount > 0 && (
          <Link
            to={`/photos?${windowQuery}`}
            className="location-visit-photo location-visit-photo-more"
            aria-label={t('location.visitPhotosAll', { place: title, time: rangeText(visit), count: visit.photoCount })}
          >
            {`+${moreCount}`}
          </Link>
        )}
      </div>
    )
  }

  // The first time, with no position recorded yet, a short setup stands under
  // the map, until it is dismissed, as on the iPhone. Someone who joins a
  // family that already shares needs it most: the family stays on the map
  // above it.
  const isSetupShown = me.data !== null && !me.data.GetLocation?.latestPoint && !isSetupDismissed

  async function showBrowserPosition(isAsked: boolean) {
    setIsReadingBrowser(true)
    try {
      const answer = await readFreshBrowserLocation()
      if (answer.latitudeDegrees === undefined || answer.longitudeDegrees === undefined) {
        if (isAsked) toast.failed(t('location.checkInNoPosition'))
        return
      }
      // Drawn as the viewer, with their own picture or initial.
      const ownView = views.find((view) => view.userId === userId)
      setBrowserPosition({
        userId: 'browser',
        name: ownView?.name || t('location.you'),
        avatarUrl: ownView?.avatarUrl ?? undefined,
        avatarColorIndex: ownView?.avatarColorIndex ?? 3,
        latitudeDegrees: answer.latitudeDegrees,
        longitudeDegrees: answer.longitudeDegrees,
        accuracyMeters: answer.accuracyMeters ?? 0,
        isSelected: false,
      })
    } finally {
      setIsReadingBrowser(false)
    }
  }
  useEffect(() => {
    if (!hasNoOwnPosition) return
    let isCurrent = true
    void isLocationPermissionGranted().then((isGranted) => {
      if (isCurrent && isGranted) void showBrowserPosition(false)
    })
    return () => {
      isCurrent = false
    }
    // Asked when the page learns the person has no position of their own.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasNoOwnPosition])
  const viewedName = viewedPerson ? personName(viewedPerson) : ''
  const notSharedHistoryText = viewedPerson ? t('location.personSharesNowOnly', { name: viewedName }) : ''

  return (
    <>
      <PageHeadingActions>
        {viewedPerson && (
          <Link className="button" to={personPath(viewedPerson.userId)}>
            {t('person.profile')}
          </Link>
        )}
        {viewedPerson && !viewedPerson.notificationMute && (
          <MenuButton
            label={t('location.muteNotifications')}
            icon={
              <>
                <BellOffIcon size={14} />
                {t('location.muteNotifications')}
              </>
            }
            disabled={isChangingMute}
            render={(close) => (
              <>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    close()
                    void muteNotifications(anHourAfter(new Date()))
                  }}
                >
                  {t('location.muteForHour')}
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    close()
                    void muteNotifications(tomorrowMorning(new Date()))
                  }}
                >
                  {t('location.muteUntilTomorrow')}
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    close()
                    void muteNotifications(null)
                  }}
                >
                  {t('location.muteUntilUnmuted')}
                </button>
              </>
            )}
          />
        )}
        {!isViewingOther && !ownPause && (
          <MenuButton
            label={t('location.pause')}
            icon={
              <>
                <PauseIcon size={14} />
                {t('location.pause')}
              </>
            }
            disabled={isChangingPause}
            render={(close) => (
              <>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    close()
                    void pauseRecording(anHourAfter(new Date()))
                  }}
                >
                  {t('location.pauseForHour')}
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    close()
                    void pauseRecording(tomorrowMorning(new Date()))
                  }}
                >
                  {t('location.pauseUntilTomorrow')}
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    close()
                    void pauseRecording(null)
                  }}
                >
                  {t('location.pauseUntilResumed')}
                </button>
              </>
            )}
          />
        )}
        {!isViewingOther && (
          <button type="button" className="primary" onClick={() => setIsCheckingIn(true)}>
            {t('location.checkIn')}
          </button>
        )}
      </PageHeadingActions>

      <ErrorMessage error={me.error} />
      <ErrorMessage error={shared.error} />

      <section className="card location-map-card">
        <LocationMap
          people={mapPeople}
          places={mapPlaces}
          path={path}
          onSelectPerson={(selected) => {
            const view = views.find((each) => each.userId === selected)
            if (view) selectPerson(view)
          }}
          onSelectPlace={selectPlaceOnMap}
        />
        {hasNoOwnPosition && !browserPosition && (
          <div className="location-here">
            <span className="muted">{t('location.mapNoPosition')}</span>
            <button type="button" disabled={isReadingBrowser} onClick={() => void showBrowserPosition(true)}>
              {t('location.showWhereIAm')}
            </button>
          </div>
        )}
        {ownPause && (
          <div className="location-here">
            <PauseIcon size={16} />
            <span>{ownPauseText(ownPause)}</span>
            <button type="button" disabled={isChangingPause} onClick={() => void resumeRecording()}>
              {t('location.resume')}
            </button>
          </div>
        )}
        {viewedPerson?.notificationMute && (
          <div className="location-here">
            <BellOffIcon size={16} />
            <span>{notificationMuteText(viewedPerson.notificationMute)}</span>
            <button type="button" disabled={isChangingMute} onClick={() => void unmuteNotifications()}>
              {t('location.unmute')}
            </button>
          </div>
        )}
        {sharingBanner && (
          <div className="notice" role="status">
            <strong>{sharingBanner.title}</strong>
            {sharingBanner.lines.map((line) => (
              <p key={line} className="muted">
                {line}
              </p>
            ))}
            {sharingBanner.action === 'sharing' && (
              <button type="button" onClick={() => changeParameters({ tab: 'sharing', person: null, place: null })}>
                {t('location.sharingButton')}
              </button>
            )}
          </div>
        )}
        <div className="location-people">
          {views.map((view) => {
            const name = personName(view)
            const isOwner = view.shareLevel === 'owner'
            return (
              <button
                key={view.userId}
                type="button"
                className={
                  view.userId === (viewedUserId ?? selectedUserId) ? 'location-row is-selected' : 'location-row'
                }
                onClick={() => selectPerson(view)}
              >
                <span className="location-row-icon">
                  <Avatar name={name} avatarUrl={view.avatarUrl} colorIndex={view.avatarColorIndex} size={28} />
                </span>
                <span className="location-row-body">
                  <strong>{name}</strong>
                  <span className="muted">
                    {view.shareLevel === '' ? (
                      t('location.shareToSee')
                    ) : view.pause && !isOwner ? (
                      view.pause.endedAt ? (
                        t('location.pausedOtherUntil', { time: arrivalOf(view.pause.endedAt) })
                      ) : (
                        t('location.pausedOther')
                      )
                    ) : view.openVisit ? (
                      t('location.atSince', {
                        place: placeTitle(view.openVisit.place, t),
                        time: view.openVisit.arrivedAt ? arrivalOf(view.openVisit.arrivedAt) : '',
                      })
                    ) : view.latestPoint ? (
                      <>
                        {t('location.lastSeen')} <RelativeTime value={view.latestPoint.measuredAt} />
                      </>
                    ) : isOwner && browserPosition ? (
                      t('location.browserHere', { meters: Math.round(browserPosition.accuracyMeters) })
                    ) : (
                      t(isOwner ? 'location.nowhere' : 'location.nowhereOther')
                    )}
                  </span>
                </span>
                {isOwner && (
                  <span className="location-row-meta">
                    <Tag value={t('location.you')} />
                  </span>
                )}
              </button>
            )
          })}
        </div>
      </section>

      {isSetupShown && (
        <LocationSetup
          onDismiss={() => {
            try {
              window.localStorage.setItem(SETUP_DISMISSED_KEY, 'true')
            } catch {
              // Dismissed for this visit only.
            }
            setIsSetupDismissed(true)
          }}
        />
      )}

      <Tabs items={isViewingOther ? OTHERS_TABS : LOCATION_TABS} active={tab} onSelect={selectTab} />

      {tab === 'visits' && (
        <SettingsSection
          card
          title={viewedPerson ? t('location.personVisits', { name: viewedName }) : t('location.visits')}
          action={
            isReadOnly ? undefined : (
              <MenuButton
                className="icon-action"
                label={t('location.moreMenu')}
                icon={<MoreIcon size={16} />}
                render={(close) => (
                  <>
                    {range && (
                      <button
                        type="button"
                        role="menuitem"
                        onClick={() => {
                          close()
                          setErasing({ range })
                        }}
                      >
                        {t('location.eraseDay')}
                      </button>
                    )}
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        close()
                        setErasing({ range: null })
                      }}
                    >
                      {t('location.eraseHistory')}
                    </button>
                  </>
                )}
              />
            )
          }
        >
          <div className="location-day-picker">
            <label>
              <span>{t('location.day')}</span>
              <input
                type="date"
                value={dayKey ?? ''}
                onChange={(event) => selectDay(parseDayKey(event.target.value) ? event.target.value : null)}
              />
            </label>
            {dayKey && (
              <button type="button" onClick={() => selectDay(null)}>
                {t('location.allDays')}
              </button>
            )}
          </div>
          <ErrorMessage error={visits.error} />
          {viewedPerson && !canReadHistory && <SettingsEmpty>{notSharedHistoryText}</SettingsEmpty>}
          {isPersonPending &&
            (isPersonUnreadable ? <SettingsEmpty>{t('location.personNotRead')}</SettingsEmpty> : <Loading />)}
          {canReadHistory && !visitPage && visits.loading && <Loading />}
          <ErrorMessage error={pauses.error} />
          <ErrorMessage error={trips.error} />
          {visitPage && timelineRows.length === 0 && (pauseList !== null || Boolean(pauses.error)) && (
            <SettingsEmpty>
              {dayKey
                ? t('location.visitsEmptyDay')
                : t(isReadOnly ? 'location.personVisitsEmpty' : 'location.visitsEmpty')}
            </SettingsEmpty>
          )}
          {timelineRows.map((row, index) => {
            const key = row.dayKey
            const isFirstOfDay = index === 0 || timelineRows[index - 1].dayKey !== key
            return (
              <Fragment key={row.key}>
                {isFirstOfDay && key && (
                  <div className="location-day-head">
                    <h4>{dayFormat.format(parseDayKey(key) ?? new Date())}</h4>
                    {dayKey !== key && (
                      <button
                        type="button"
                        className="icon-action"
                        title={t('location.dayMap')}
                        aria-label={t('location.showDay', { day: dayFormat.format(parseDayKey(key) ?? new Date()) })}
                        onClick={() => selectDay(key)}
                      >
                        <MapIcon size={16} />
                      </button>
                    )}
                  </div>
                )}
                {row.kind === 'trip' ? (
                  <div className="location-row location-trip">
                    {row.trip.legs.map((leg) => (
                      <div key={leg.id} className="location-trip-leg">
                        <span className="location-row-icon">
                          <TravelModeIcon travelMode={leg.travelMode} />
                        </span>
                        <span className="location-row-body">
                          <span>
                            <strong>{travelModeName(leg.travelMode)}</strong>{' '}
                            <span className="muted">
                              {travelDistanceText(leg.distanceMeters, isImperial, language)} ·{' '}
                              {durationText(leg.durationSeconds, t)}
                            </span>
                            {leg.isTravelModeCorrected && (
                              <>
                                {' '}
                                <Tag value={t('location.travelModeCorrected')} />
                              </>
                            )}
                          </span>
                        </span>
                        {!isReadOnly && (
                          <MenuButton
                            className="icon-action"
                            label={t('location.tripLegMenu', { mode: travelModeName(leg.travelMode) })}
                            icon={<MoreIcon size={16} />}
                            disabled={changingTripLegId === leg.id}
                            render={(close) => (
                              <>
                                {TRAVEL_MODES.map((travelMode) => (
                                  <button
                                    key={travelMode}
                                    type="button"
                                    role="menuitem"
                                    aria-current={leg.travelMode === travelMode || undefined}
                                    onClick={() => {
                                      close()
                                      void changeTravelMode(leg, travelMode)
                                    }}
                                  >
                                    {travelModeName(travelMode)}
                                  </button>
                                ))}
                                <button
                                  type="button"
                                  role="menuitem"
                                  onClick={() => {
                                    close()
                                    void changeTravelMode(leg, null)
                                  }}
                                >
                                  {t('location.travelModeAsDetected', { mode: travelModeName(leg.detectedTravelMode) })}
                                </button>
                              </>
                            )}
                          />
                        )}
                      </div>
                    ))}
                  </div>
                ) : row.kind === 'pause' ? (
                  <div className="location-row">
                    <span className="location-row-icon">
                      <PauseIcon size={16} />
                    </span>
                    <span className="location-row-body">
                      <strong>{t('location.pauseRow')}</strong>
                      <span className="muted">{pauseRangeText(row.pause)}</span>
                    </span>
                    <span className="muted location-row-meta">{pauseLengthText(row.pause)}</span>
                  </div>
                ) : (
                  <div
                    className={
                      row.visit.place.id === selectedPlaceId
                        ? 'location-row location-visit is-selected'
                        : 'location-row location-visit'
                    }
                  >
                    <div className="location-visit-head">
                      <button
                        type="button"
                        className="location-visit-select"
                        onClick={() => {
                          setSelectedPlaceId(row.visit.place.id)
                          setSelectedUserId(null)
                        }}
                      >
                        <span className="location-row-icon">
                          <PlaceLabelIcon placeLabel={row.visit.place.placeLabel} />
                        </span>
                        <span className="location-row-body">
                          <strong>{placeTitle(row.visit.place, t)}</strong>
                          <span className="muted">{rangeText(row.visit)}</span>
                        </span>
                        <span className="muted location-row-meta">{visitDurationText(row.visit, t)}</span>
                      </button>
                      {/* A visit in progress is ended by a check-in before it
                          can be forgotten, so it has no menu; the space keeps
                          the rows' times in one column. */}
                      {!isReadOnly && !row.visit.departedAt && (
                        <span className="location-visit-menu-space" aria-hidden="true" />
                      )}
                      {!isReadOnly && row.visit.departedAt && (
                        <MenuButton
                          className="icon-action"
                          label={t('location.visitMenu', {
                            place: placeTitle(row.visit.place, t),
                            time: rangeText(row.visit),
                          })}
                          icon={<MoreIcon size={16} />}
                          render={(close) => (
                            <button
                              type="button"
                              role="menuitem"
                              onClick={() => {
                                close()
                                setForgettingVisit(row.visit)
                              }}
                            >
                              {t('location.forgetVisit')}
                            </button>
                          )}
                        />
                      )}
                    </div>
                    {photoStrip(row.visit)}
                  </div>
                )}
              </Fragment>
            )
          })}
          {(visitsPaging.pageIndex > 0 || visitPage?.nextOffset != null) && (
            <div className="list-foot">
              <Pager
                pageIndex={visitsPaging.pageIndex}
                pageSize={visitsPaging.pageSize}
                shownCount={visitRows.length}
                totalCount={visitsPaging.offset + visitRows.length + (visitPage?.nextOffset != null ? 1 : 0)}
                isTotalCountLowerBound={visitPage?.nextOffset != null}
                hasNextPage={visitPage?.nextOffset != null}
                isLoading={visits.loading && !visitPage}
                onPageIndex={visitsPaging.setPageIndex}
                onPageSize={visitsPaging.setPageSize}
              />
            </div>
          )}
          <p className="muted location-credit">{t('location.credit')}</p>
        </SettingsSection>
      )}

      {tab === 'places' && (
        <SettingsSection
          card
          title={viewedPerson ? t('location.personPlaces', { name: viewedName }) : t('location.places')}
        >
          <div className="location-day-picker">
            <label>
              <span>{t('location.searchPlaces')}</span>
              <input
                type="search"
                value={placesSearchText}
                placeholder={t('location.searchPlaces')}
                onChange={(event) => setPlacesSearchText(event.target.value)}
              />
            </label>
            <LabelFilter
              value={placesLabel}
              onChange={(placeLabel) => changeParameters({ placesLabel: placeLabel || null, placesPage: null })}
            />
          </div>
          <ErrorMessage error={places.error} />
          {viewedPerson && !canReadHistory && <SettingsEmpty>{notSharedHistoryText}</SettingsEmpty>}
          {isPersonPending &&
            (isPersonUnreadable ? <SettingsEmpty>{t('location.personNotRead')}</SettingsEmpty> : <Loading />)}
          {canReadHistory && !placePage && places.loading && <Loading />}
          {placePage && placeRows.length === 0 && (
            <SettingsEmpty>
              {placesLabel || placesQuery
                ? t('location.placesNoMatch')
                : t(isReadOnly ? 'location.personPlacesEmpty' : 'location.placesEmpty')}
            </SettingsEmpty>
          )}
          {placeRows.map((place) => (
            <button
              key={place.id}
              type="button"
              className={place.id === selectedPlaceId ? 'location-row is-selected' : 'location-row'}
              onClick={() => {
                setSelectedPlaceId(place.id)
                setSelectedUserId(null)
                if (!isReadOnly) setEditingPlace(place)
              }}
            >
              <span className="location-row-icon">
                <PlaceLabelIcon placeLabel={place.placeLabel} />
              </span>
              <span className="location-row-body">
                <strong>{placeTitle(place, t)}</strong>
                {placeSubtitle(place, t) && <span className="muted">{placeSubtitle(place, t)}</span>}
                <span className="muted">
                  {plural(
                    place.visitCount,
                    { one: 'location.visitCountOne', other: 'location.visitCount' },
                    { count: place.visitCount },
                  )}
                  {place.lastVisitAt && (
                    <>
                      {' · '}
                      {t('location.lastVisit')} <RelativeTime value={place.lastVisitAt} />
                    </>
                  )}
                </span>
              </span>
              <span className="location-row-meta">
                {LABEL_KEYS[place.placeLabel] && placeTitle(place, t) !== t(LABEL_KEYS[place.placeLabel]) && (
                  <Tag value={t(LABEL_KEYS[place.placeLabel])} />
                )}
              </span>
            </button>
          ))}
          {(placesPaging.pageIndex > 0 || placePage?.nextOffset != null) && (
            <div className="list-foot">
              <Pager
                pageIndex={placesPaging.pageIndex}
                pageSize={placesPaging.pageSize}
                shownCount={placeRows.length}
                totalCount={placesPaging.offset + placeRows.length + (placePage?.nextOffset != null ? 1 : 0)}
                isTotalCountLowerBound={placePage?.nextOffset != null}
                hasNextPage={placePage?.nextOffset != null}
                isLoading={places.loading && !placePage}
                onPageIndex={placesPaging.setPageIndex}
                onPageSize={placesPaging.setPageSize}
              />
            </div>
          )}
          <p className="muted location-credit">{t('location.credit')}</p>
        </SettingsSection>
      )}

      {tab === 'travel' && (
        <SettingsSection
          card
          title={viewedPerson ? t('location.personTravel', { name: viewedName }) : t('location.travel')}
          description={t('location.travelHint')}
          action={
            <div className="segmented" role="group" aria-label={t('location.travelPeriods')}>
              {TRAVEL_PERIODS.map((candidate) => (
                <button
                  key={candidate}
                  type="button"
                  className={travelPeriod === candidate ? 'active' : ''}
                  aria-pressed={travelPeriod === candidate}
                  onClick={() => selectTravelPeriod(candidate)}
                >
                  {t(TRAVEL_PERIOD_KEYS[candidate])}
                </button>
              ))}
            </div>
          }
        >
          <ErrorMessage error={travelTotals.error} />
          {viewedPerson && !canReadHistory && <SettingsEmpty>{notSharedHistoryText}</SettingsEmpty>}
          {isPersonPending &&
            (isPersonUnreadable ? <SettingsEmpty>{t('location.personNotRead')}</SettingsEmpty> : <Loading />)}
          {canReadHistory && !travelTotalList && travelTotals.loading && <Loading />}
          {travelTotalList && travelTable.rows.length === 0 && (
            <SettingsEmpty>{t('location.travelEmpty')}</SettingsEmpty>
          )}
          {travelTable.rows.length > 0 && (
            <div className="table-wrap">
              <table className="numbers-table">
                <thead>
                  <tr>
                    <th>{t('location.travelPeriodColumn')}</th>
                    {travelTable.modes.map((travelMode) => (
                      <th key={travelMode} className="numeric">
                        {travelModeName(travelMode)}
                      </th>
                    ))}
                    <th className="numeric">{t('location.travelTotal')}</th>
                  </tr>
                </thead>
                <tbody>
                  {travelTable.rows.map((each) => (
                    <tr key={each.periodStartDay}>
                      <th scope="row">{travelPeriodText(each.periodStartDay)}</th>
                      {travelTable.modes.map((travelMode) => (
                        <td key={travelMode} className="numeric">
                          {each.distances[travelMode]
                            ? travelDistanceText(each.distances[travelMode], isImperial, language)
                            : '-'}
                        </td>
                      ))}
                      <td className="numeric">{travelDistanceText(each.totalMeters, isImperial, language)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {canReadHistory && (
            <div className="list-foot location-travel-paging">
              <button type="button" onClick={() => selectTravelPage(travelPageIndex + 1)}>
                {t('location.travelPrevious')}
              </button>
              <button
                type="button"
                disabled={travelPageIndex === 0}
                onClick={() => selectTravelPage(travelPageIndex - 1)}
              >
                {t('location.travelNext')}
              </button>
            </div>
          )}
        </SettingsSection>
      )}

      {tab === 'sharing' && <LocationSharing />}

      {isCheckingIn && <LocationCheckInDialog onClose={() => setIsCheckingIn(false)} onCheckedIn={reloadAll} />}

      {editingPlace && (
        <PlaceEditor
          key={editingPlace.id}
          place={editingPlace}
          isBusy={isBusy}
          error={dialogProblem}
          onClose={() => {
            setDialogProblem(null)
            setEditingPlace(null)
          }}
          onForget={() => {
            setDialogProblem(null)
            setForgettingPlace(editingPlace)
            setEditingPlace(null)
          }}
          onChangeAddress={() => {
            setDialogProblem(null)
            setAddressPlace(editingPlace)
            setEditingPlace(null)
          }}
          onUseMapAddress={async () => {
            const isDone = await act(
              () => graphql(SAVE_PLACE, { placeId: editingPlace.id, addressText: '' }),
              t('location.mapAddressBack'),
              t('location.placeFailed'),
            )
            if (isDone) setEditingPlace(null)
          }}
          onSave={async (variables) => {
            const isDone = await act(
              () => graphql(SAVE_PLACE, { placeId: editingPlace.id, ...variables }),
              t('location.placeSaved', {
                place: placeTitle({ ...editingPlace, placeName: variables.placeName ?? editingPlace.placeName }, t),
              }),
              t('location.placeFailed'),
            )
            if (isDone) setEditingPlace(null)
          }}
        />
      )}

      {addressPlace && (
        <LocationAddressChooser
          title={t('location.changeAddress')}
          placeId={addressPlace.id}
          onClose={() => setAddressPlace(null)}
          onKeepTyped={async (addressText) => {
            // Only the words change: the place stays where it is.
            await graphql(SAVE_PLACE, { placeId: addressPlace.id, addressText })
            toast.done(t('location.addressKept', { address: addressText }))
            setAddressPlace(null)
            reloadAll()
          }}
          onChoose={async (match) => {
            await graphql(SAVE_PLACE, {
              placeId: addressPlace.id,
              latitudeDegrees: match.latitudeDegrees,
              longitudeDegrees: match.longitudeDegrees,
              addressText: match.addressText,
            })
            toast.done(t('location.addressMoved', { address: match.addressText }))
            setAddressPlace(null)
            reloadAll()
          }}
        />
      )}

      {forgettingPlace && (
        <ConfirmDialog
          title={t('location.forgetTitle')}
          body={t('location.forgetBody', { place: placeTitle(forgettingPlace, t) })}
          confirmLabel={t('location.forget')}
          busy={isBusy}
          error={dialogProblem}
          onClose={() => {
            setDialogProblem(null)
            setForgettingPlace(null)
          }}
          onConfirm={() =>
            void act(
              () => graphql(FORGET_PLACE, { placeId: forgettingPlace.id }),
              t('location.forgotten', { place: placeTitle(forgettingPlace, t) }),
              t('location.forgetFailed'),
            ).then((isDone) => {
              if (!isDone) return
              if (selectedPlaceId === forgettingPlace.id) setSelectedPlaceId(null)
              setForgettingPlace(null)
            })
          }
        />
      )}

      {forgettingVisit && (
        <ConfirmDialog
          title={t('location.forgetVisitTitle')}
          body={t('location.forgetVisitBody', {
            place: placeTitle(forgettingVisit.place, t),
            time: rangeText(forgettingVisit),
          })}
          confirmLabel={t('location.forget')}
          busy={isBusy}
          error={dialogProblem}
          onClose={() => {
            setDialogProblem(null)
            setForgettingVisit(null)
          }}
          onConfirm={() =>
            void act(
              () => graphql(FORGET_PLACE_VISIT, { placeVisitId: forgettingVisit.id }),
              t('location.visitForgotten'),
              t('location.forgetVisitFailed'),
            ).then((isDone) => {
              if (isDone) setForgettingVisit(null)
            })
          }
        />
      )}

      {erasing && (
        <ConfirmDialog
          title={t(erasing.range ? 'location.eraseDayTitle' : 'location.eraseTitle')}
          body={
            erasing.range
              ? t('location.eraseDayBody', { day: dayFormat.format(dayStart ?? new Date()) })
              : t('location.eraseBody')
          }
          confirmLabel={t('location.eraseConfirm')}
          busy={isBusy}
          error={dialogProblem}
          onClose={() => {
            setDialogProblem(null)
            setErasing(null)
          }}
          onConfirm={() => void erase(erasing.range)}
        />
      )}
    </>
  )
}

type PlaceChanges = {
  placeName?: string
  placeLabel?: string
  radiusMeters?: number
  latitudeDegrees?: number
  longitudeDegrees?: number
}

const NO_MAP_PEOPLE: MapPerson[] = []

// PlaceEditor changes one place: what it is called, the label that gives it an
// icon and a meaning ("home"), and how far from its point still counts as
// being there. A small map shows the place with its radius: the pin is
// dragged, or the map clicked, to put the place exactly where it is, which
// matters where OpenStreetMap does not know the street. Only what the person
// changed is sent, so a name the map chose is not turned into one the person
// gave by saving the radius.
function PlaceEditor({
  place,
  isBusy,
  error,
  onClose,
  onForget,
  onChangeAddress,
  onUseMapAddress,
  onSave,
}: {
  place: Place
  isBusy: boolean
  error: string | null
  onClose: () => void
  onForget: () => void
  onChangeAddress: () => void
  onUseMapAddress: () => void
  onSave: (changes: PlaceChanges) => Promise<void>
}) {
  const { t } = useTranslation()
  const [placeName, setPlaceName] = useState(place.placeName)
  const [placeLabel, setPlaceLabel] = useState(place.placeLabel)
  const [radiusText, setRadiusText] = useState(String(Math.round(place.radiusMeters)))
  const [position, setPosition] = useState({
    latitudeDegrees: place.latitudeDegrees,
    longitudeDegrees: place.longitudeDegrees,
  })
  const radiusMeters = Number(radiusText)
  const isRadiusValid =
    radiusText.trim() !== '' && radiusMeters >= MINIMUM_RADIUS_METERS && radiusMeters <= MAXIMUM_RADIUS_METERS

  const changes: PlaceChanges = {}
  if (placeName.trim() !== place.placeName.trim()) changes.placeName = placeName.trim()
  if (placeLabel !== place.placeLabel) changes.placeLabel = placeLabel
  if (isRadiusValid && radiusMeters !== Math.round(place.radiusMeters)) changes.radiusMeters = radiusMeters
  if (position.latitudeDegrees !== place.latitudeDegrees || position.longitudeDegrees !== place.longitudeDegrees) {
    changes.latitudeDegrees = position.latitudeDegrees
    changes.longitudeDegrees = position.longitudeDegrees
  }
  // Changing the address closes the editor, which would throw these away.
  const hasPendingChanges = Object.keys(changes).length > 0
  const mapPlaces = useMemo(
    (): MapPlace[] => [
      {
        id: place.id,
        placeName: placeTitle(place, t),
        placeLabel,
        latitudeDegrees: position.latitudeDegrees,
        longitudeDegrees: position.longitudeDegrees,
        radiusMeters: isRadiusValid ? radiusMeters : place.radiusMeters,
        isSelected: true,
      },
    ],
    [place, placeLabel, position, isRadiusValid, radiusMeters, t],
  )

  return (
    <FormDialog
      title={t('location.editPlace')}
      submitLabel={t('common.save')}
      busy={isBusy}
      error={error}
      canSubmit={isRadiusValid && hasPendingChanges}
      onClose={onClose}
      onSubmit={() => void onSave(changes)}
      otherAction={
        <button type="button" className="danger" onClick={onForget}>
          {t('location.forget')}
        </button>
      }
    >
      <div className="location-place-editor">
        <label>
          {t('location.placeName')}
          <input
            type="text"
            value={placeName}
            placeholder={place.osmName}
            onChange={(event) => setPlaceName(event.target.value)}
          />
        </label>
        <div className="location-place-editor-group">
          <LocationMap
            isCompact
            people={NO_MAP_PEOPLE}
            places={mapPlaces}
            onPlaceMoved={(latitudeDegrees, longitudeDegrees) => setPosition({ latitudeDegrees, longitudeDegrees })}
          />
          <p className="muted">{t('location.placeMapHint')}</p>
        </div>
        <div className="location-place-editor-group">
          <span>{t('location.address')}</span>
          <div className="location-address-row">
            <span className="location-address-text">{place.addressText.trim() || t('location.noAddress')}</span>
            <button
              type="button"
              className="icon-button"
              aria-label={t('location.changeAddress')}
              title={t('location.changeAddress')}
              disabled={isBusy || hasPendingChanges}
              onClick={onChangeAddress}
            >
              <PencilIcon size={16} />
            </button>
          </div>
          {place.isAddressTyped && (
            <div>
              <button
                type="button"
                className="button-quiet"
                disabled={isBusy || hasPendingChanges}
                onClick={onUseMapAddress}
              >
                {t('location.useMapAddress')}
              </button>
            </div>
          )}
          {hasPendingChanges && <p className="muted">{t('location.saveBeforeAddress')}</p>}
        </div>
        <label>
          {t('location.placeLabel')}
          <Select
            block
            value={placeLabel}
            label={t('location.placeLabel')}
            options={[
              { value: '', label: t('location.label.none') },
              ...PLACE_LABELS.map((each) => ({ value: each, label: t(LABEL_KEYS[each] as Key) })),
            ]}
            onChange={setPlaceLabel}
          />
        </label>
        <div className="location-place-editor-group">
          <label htmlFor="location-place-radius">{t('location.placeRadius')}</label>
          <div className="location-radius-row">
            <input
              id="location-place-radius"
              type="number"
              min={MINIMUM_RADIUS_METERS}
              max={MAXIMUM_RADIUS_METERS}
              step={5}
              value={radiusText}
              onChange={(event) => setRadiusText(event.target.value)}
            />
            <input
              type="range"
              min={MINIMUM_RADIUS_METERS}
              max={MAXIMUM_RADIUS_METERS}
              step={25}
              value={isRadiusValid ? radiusMeters : MINIMUM_RADIUS_METERS}
              aria-label={t('location.placeRadius')}
              onChange={(event) => setRadiusText(event.target.value)}
            />
          </div>
        </div>
        <PlaceVisits placeId={place.id} />
      </div>
    </FormDialog>
  )
}

// PlaceVisits lists the latest visits to one place, in the editor of the place.
function PlaceVisits({ placeId }: { placeId: string }) {
  const { t, language } = useTranslation()
  const visits = useQuery(
    async () =>
      (
        await graphql<{ ListLocationVisits: VisitPage }>(LIST_VISITS, {
          placeId,
          limitCount: PLACE_VISITS_SHOWN_COUNT,
        })
      ).ListLocationVisits,
    [placeId],
    { refresh: false },
  )
  const momentFormat = useMemo(
    () => new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' }),
    [language],
  )
  const visitRows = visits.data?.placeVisits ?? []
  return (
    <section>
      <ErrorMessage error={visits.error} />
      <h4>{t('location.placeVisits')}</h4>
      {visits.data && visitRows.length === 0 && <p className="muted">{t('location.personVisitsEmpty')}</p>}
      {visitRows.length > 0 && (
        <ul className="location-place-visits">
          {visitRows.map((visit) => {
            const moment = visit.arrivedAt ?? visit.departedAt
            const duration = visitDurationText(visit, t)
            return (
              <li key={visit.id}>
                {moment ? momentFormat.format(new Date(moment)) : ''}
                {duration && <span className="muted"> · {duration}</span>}
              </li>
            )
          })}
        </ul>
      )}
      {visits.data?.nextOffset != null && (
        <p className="muted">{t('location.placeVisitsLatest', { visitCount: PLACE_VISITS_SHOWN_COUNT })}</p>
      )}
    </section>
  )
}
