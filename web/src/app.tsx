import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { RedirectKeepingQuery } from './components/redirectKeepingQuery'

import { Session, framedDrawer, getSession, signInWithToken } from './api'
import { signOutDashboard } from './appSession'
import { forgetHandedToken, listenForHandedToken, peekHandedToken, whenTokenIsHanded } from './handedToken'
import { LoginPage } from './pages/login'
import { AuthorizePage } from './pages/authorize'
import { ConnectPage } from './pages/connect'
import { WelcomePage } from './pages/welcome'
import { MailPage } from './pages/mail'
import { MailboxPage } from './pages/mailbox'
import { SetupAccountPage } from './pages/setupAccount'
import { SETTINGS_LANDING } from './pages/settings/nav'
import { Loading } from './components/common'
import { FINANCE_LINK_PATH } from './components/dashboardPath'
import { IdeasRedirect } from './components/goalIdeas'
import { lazyPage } from './lazyPage'
import { lockPasswords } from './pages/passwords/passwordsLock'
import { ThemeToggle } from './components/theme'
import { LanguagePicker, useTranslation } from './i18n/i18n'
import { AccountMenu } from './components/accountMenu'
import { CircleInvitationMark } from './components/circleInvitationMark'
import { useLabelWithInvitationCount } from './components/circleInvitations'
import { Sidebar, useIsDesktop, useSidebar } from './components/sidebar'
import { useEdgeSwipe } from './components/edgeSwipe'
import { MenuIcon, ShieldIcon } from './components/icons'
import { Breadcrumb, BreadcrumbProvider, PageHeading } from './components/breadcrumb'
import { PasskeyNudge } from './components/passkeyNudge'
import { SessionProvider, hasAnywhere } from './session'
import { firstManagementPath } from './components/sidebar'
import { AgentDrawer } from './components/agentDrawer'
import { NavigationShortcuts } from './components/navigationShortcuts'
import { RecordingBar } from './recording/recordingBar'
import { ChatCallProvider } from './calls/chatCallProvider'
import { MailboxesProvider } from './mailboxes'
import { homePath } from './services'
import { RouteErrorBoundary } from './components/errorBoundary'
import { ServiceGate } from './components/serviceGate'
import { Tooltip } from './components/tooltip'

// Ready for the extension's side panel as soon as the bundle runs, before the
// page has rendered anything to wait for: it posts the token once the frame
// has loaded.
if (framedDrawer) listenForHandedToken()

// The pages somebody may never open are fetched when they do. What is left in
// the first download is the shell, the way in, and the two pages a session
// starts on -- the mailbox, or for an account without one, the mail it is
// allowed to audit.
//
// Pages that are opened in the same breath share a file, so that going from a
// domain to one of its templates is not two waits. The names are the four
// parts of the dashboard: the rest of the mailbox, the calendar, what belongs
// to a domain, what runs the server, and what belongs to the person.
const MailboxComposePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "mailbox" */ './pages/mailboxCompose')).MailboxComposePage,
}))
const MailboxItemPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "mailbox" */ './pages/mailboxItem')).MailboxItemPage,
}))
const AddressBookPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "mailbox" */ './pages/addressBook')).AddressBookPage,
}))
const MailboxSubscriptionsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "mailbox" */ './pages/mailboxSubscriptions')).MailboxSubscriptionsPage,
}))
const MailboxSettingsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "mailbox" */ './pages/mailboxSettings')).MailboxSettingsPage,
}))
const CalendarPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "calendar" */ './pages/calendar')).CalendarPage,
}))
const LocationPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "location" */ './pages/location')).LocationPage,
}))
const HealthPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "health" */ './pages/health/healthPage')).HealthPage,
}))
const JournalTimelinePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "journal" */ './pages/journal/journalTimeline')).JournalTimelinePage,
}))
const JournalDayPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "journal" */ './pages/journal/journalDay')).JournalDayPage,
}))
const JournalWeekPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "journal" */ './pages/journal/journalPeriods')).JournalWeekPage,
}))
const JournalMonthPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "journal" */ './pages/journal/journalPeriods')).JournalMonthPage,
}))
const JournalYearPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "journal" */ './pages/journal/journalPeriods')).JournalYearPage,
}))
const PasswordsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "passwords" */ './pages/passwords/passwordsPage')).PasswordsPage,
}))
const ShoppingLayout = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "shopping" */ './pages/shopping/shoppingLayout')).ShoppingLayout,
}))
const ShoppingHome = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "shopping" */ './pages/shopping/shoppingLayout')).ShoppingHome,
}))
const ShoppingListPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "shopping" */ './pages/shopping/shoppingList')).ShoppingListPage,
}))
const ShoppingStorePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "shopping" */ './pages/shopping/shoppingStore')).ShoppingStorePage,
}))
const ShoppingReceiptPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "shopping" */ './pages/shopping/shoppingReceipt')).ShoppingReceiptPage,
}))
const MailDetailPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "operations" */ './pages/mailDetail')).MailDetailPage,
}))
const ComposePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "operations" */ './pages/compose')).ComposePage,
}))
const QueuePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "operations" */ './pages/queue')).QueuePage,
}))
const ReportsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "operations" */ './pages/reports')).ReportsPage,
}))
const ReportDetailPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "operations" */ './pages/reportDetail')).ReportDetailPage,
}))
const DomainsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "domains" */ './pages/domains')).DomainsPage,
}))
const DomainTabsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "domains" */ './pages/domainTabs')).DomainTabsPage,
}))
const TemplateEditorPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "domains" */ './pages/templateEditor')).TemplateEditorPage,
}))
const LayoutEditorPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "domains" */ './pages/layoutEditor')).LayoutEditorPage,
}))
const AccessPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "server" */ './pages/access')).AccessPage,
}))
const ServerPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "server" */ './pages/server')).ServerPage,
}))
const AgentAdminPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "server" */ './pages/agentAdmin')).AgentAdminPage,
}))
const AgentPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/agent')).AgentPage,
}))
const FeedPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/feed')).FeedPage,
}))
const UnreadFeedPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/feed')).UnreadFeedPage,
}))
const DismissedFeedPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/feed')).DismissedFeedPage,
}))
const AgentConversationsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/agentConversations')).AgentConversationsPage,
}))
const SearchPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/search')).SearchPage,
}))
const RecordingsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "recordings" */ './pages/recordings')).RecordingsPage,
}))
const SharedRecordingPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "recordings" */ './recording/sharedPage')).SharedRecordingPage,
}))
const CodingPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "coding" */ './pages/coding')).CodingPage,
}))
const CodingTeamPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "coding" */ './pages/codingTeam')).CodingTeamPage,
}))
const CodingAccountsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "coding" */ './pages/codingTeam')).CodingAccountsPage,
}))
const CodingComputersPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "coding" */ './pages/codingTeam')).CodingComputersPage,
}))
const CodingProjectPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "coding" */ './pages/codingProject')).CodingProjectPage,
}))
const BrowserPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "browser" */ './pages/browser')).BrowserPage,
}))
const PhotosLayout = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "photos" */ './pages/photos/layout')).PhotosLayout,
}))
const PhotosPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "photos" */ './pages/photos/library')).PhotosPage,
}))
const PhotoAlbumsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "photos" */ './pages/photos/albums')).PhotoAlbumsPage,
}))
const PhotoPeoplePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "photos" */ './pages/photos/people')).PhotoPeoplePage,
}))
const KnowledgePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/knowledge')).KnowledgePage,
}))
// The Finance page's sections are charts and tables nobody without finance
// opens, so they are a file of their own.
const FinancePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "finance" */ './pages/financePage')).FinancePage,
}))
const KnowledgeExplorePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/knowledgeExplore')).KnowledgeExplorePage,
}))
const ProfilePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/settings/profile')).ProfilePage,
}))
const ChangePasswordPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/changePasswordPage')).ChangePasswordPage,
}))
const PasskeysPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/settings/passkeys')).PasskeysPage,
}))
const TokensPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/settings/tokens')).TokensPage,
}))
const DevicesPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/settings/devices')).DevicesPage,
}))
const AppsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/settings/apps')).AppsPage,
}))
const SessionsPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/settings/sessions')).SessionsPage,
}))
const CommandLinePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/cli')).CommandLinePage,
}))
const CirclesPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/circles')).CirclesPage,
}))
const CirclePage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/circles')).CirclePage,
}))
const SharingPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/sharing')).SharingPage,
}))
const PersonPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/person')).PersonPage,
}))
const FinanceLinkPage = lazyPage(async () => ({
  default: (await import(/* webpackChunkName: "account" */ './pages/financeLink')).FinanceLinkPage,
}))

// MenuToggleButton opens the rail on a phone. The rail, and the account
// button with whose account this is, is behind it, so the marks that belong on
// the account button are on it too: signed in as somebody else, and
// invitations waiting for an answer.
function MenuToggleButton({
  isOpen,
  onClick,
  impersonatedUsername,
}: {
  isOpen: boolean
  onClick: () => void
  impersonatedUsername?: string
}) {
  const { t } = useTranslation()
  const label = useLabelWithInvitationCount(
    impersonatedUsername
      ? `${t('nav.toggle')}: ${t('impersonation.signedInAs', { username: impersonatedUsername })}`
      : t('nav.toggle'),
  )
  return (
    <Tooltip label={t('nav.toggle')}>
      <button
        type="button"
        className={impersonatedUsername ? 'icon-button menu-marked menu-impersonated' : 'icon-button menu-marked'}
        aria-label={label}
        aria-expanded={isOpen}
        onClick={onClick}
      >
        <MenuIcon />
        {impersonatedUsername && (
          <span className="avatar-badge" aria-hidden="true">
            <ShieldIcon size={10} />
          </span>
        )}
        <CircleInvitationMark />
      </button>
    </Tooltip>
  )
}

export function App() {
  const { t } = useTranslation()
  const [collapsed, toggleSidebar] = useSidebar()
  const desktop = useIsDesktop()
  const [drawerOpen, setDrawerOpen] = useState(false)
  // On a phone the side menu also opens with a swipe in from the left edge.
  useEdgeSwipe(
    !desktop,
    drawerOpen,
    () => setDrawerOpen(true),
    () => setDrawerOpen(false),
  )
  const [session, setSession] = useState<Session | null>(null)
  const location = useLocation()

  // The drawer on a page of its own, framed by the browser extension's side
  // panel. It has no session: it signs in with the token the side panel posts
  // to it (see handedToken.ts), which is in no address, and which it takes
  // only from a chrome-extension:// parent, once.
  const framed = framedDrawer
  const [framedToken, setFramedToken] = useState(() => {
    if (!framed) return ''
    const handed = peekHandedToken()
    if (handed) signInWithToken(handed)
    return handed
  })
  useEffect(() => {
    if (!framed) return
    if (framedToken) {
      forgetHandedToken()
      return
    }
    // The token may have come between the first render and this effect, with
    // nobody yet waiting for it: it is kept, and taken from there.
    const handed = peekHandedToken()
    if (handed) {
      signInWithToken(handed)
      setFramedToken(handed)
      return
    }
    return whenTokenIsHanded((token) => {
      signInWithToken(token)
      setFramedToken(token)
    })
  }, [framed, framedToken])

  const refresh = useCallback(async () => {
    try {
      setSession(await getSession())
    } catch {
      // The server is unreachable. Show the login form rather than a blank
      // page; trying again is the only useful thing a reader can do. Without
      // a server there is nobody to answer a passkey, so none is offered.
      // Somebody already signed in keeps their page: a server restarting
      // under it is away for a moment, and the page waiting for it would
      // otherwise give way to a login form.
      setSession(
        (previous) =>
          (previous?.authenticated ? previous : null) ?? {
            authenticated: false,
            authenticationRequired: true,
            username: '',
            passkeysEnabled: false,
          },
      )
    }
  }, [])

  useEffect(() => {
    if (framed && !framedToken) return
    void refresh()
  }, [refresh, framed, framedToken])

  // The side panel around the frame is told who this drawer is signed in as,
  // so that it can tell a frame somebody else navigated. Told to the
  // page framing it and no other: the browser names that page's origin.
  useEffect(() => {
    if (!framed || !session?.authenticated) return
    const parentOrigin = window.location.ancestorOrigins?.[0]
    if (!parentOrigin || parentOrigin === 'null') return
    window.parent.postMessage({ teanode: 'signedIn', username: session.username }, parentOrigin)
  }, [framed, session])

  // Passwords is closed whenever the signed-in person changes or signs out, so
  // what one person had open is never there for the next one on this browser.
  // Nobody to somebody (the page loading, a sign-in) closes nothing: the copy
  // kept for a reload must outlive the reload, and it opens only for the
  // person who kept it.
  const signedInUserId = session?.authenticated ? (session.userId ?? '') : ''
  const lastSignedInUserId = useRef(signedInUserId)
  useEffect(() => {
    if (lastSignedInUserId.current !== '' && lastSignedInUserId.current !== signedInUserId) lockPasswords()
    lastSignedInUserId.current = signedInUserId
  }, [signedInUserId])

  useEffect(() => {
    const refreshVisible = () => {
      if (document.visibilityState === 'visible') void refresh()
    }
    const timer = window.setInterval(refreshVisible, 30000)
    window.addEventListener('focus', refreshVisible)
    return () => {
      window.clearInterval(timer)
      window.removeEventListener('focus', refreshVisible)
    }
  }, [refresh])

  if (session === null) {
    // Nothing, not a word. Asking the server who you are takes a few
    // milliseconds, and "loading…" that appears and vanishes in that time is
    // a flicker on top of every page load.
    return <div className="content" />
  }

  if (framed) {
    if (!session.authenticated) {
      return <div className="drawer-page muted">{t('agentDrawer.framedNotSignedIn')}</div>
    }
    return (
      <SessionProvider value={session}>
        <MailboxesProvider>
          <div className="drawer-page">
            <AgentDrawer standalone />
          </div>
        </MailboxesProvider>
      </SessionProvider>
    )
  }

  // The language and appearance controls follow onto the pages that have no
  // shell to hold them, so somebody who cannot read the login form can fix
  // that before logging in.
  const corner = (
    <div className="page-corner">
      <LanguagePicker />
      <ThemeToggle />
    </div>
  )

  // A server with no account has never been set up. Ask the first arrival to
  // create one rather than showing a login form for credentials that do not
  // exist yet.
  if (!session.authenticationRequired) {
    return (
      <div className="auth-page">
        {corner}
        <SetupAccountPage onCreated={refresh} />
      </div>
    )
  }

  if (!session.authenticated) {
    return (
      <div className="auth-page">
        {corner}
        <LoginPage onLoggedIn={refresh} passkeysEnabled={session.passkeysEnabled} ssoProviders={session.ssoProviders} />
      </div>
    )
  }

  // The page "teanode auth login" opens is drawn like the login form — one
  // card and nothing else — because the reader was brought here to answer
  // one question, and the rail would be a list of other places to go.
  // Approving a program, for the same reason /cli is drawn this way: one
  // question, brought here by something else. Served from this shell rather
  // than by the server so that somebody who is not signed in meets the login
  // form above, with passkeys and single sign-on, instead of a second form
  // written beside it.
  if (location.pathname === '/oauth/authorize') {
    return (
      <div className="auth-page">
        {corner}
        <Suspense fallback={<Loading />}>
          <AuthorizePage />
        </Suspense>
      </div>
    )
  }

  // Starting the assistant on a new server: one question and one button,
  // drawn the same way, so the first thing a new operator sees is not every
  // page there is.
  if (location.pathname === '/welcome') {
    return (
      <div className="auth-page">
        {corner}
        <Suspense fallback={<Loading />}>
          <WelcomePage />
        </Suspense>
      </div>
    )
  }

  // The code the TeaNode phone app scans to connect: one thing to do, drawn
  // the same way.
  if (location.pathname === '/connect') {
    return (
      <div className="auth-page">
        {corner}
        <Suspense fallback={<Loading />}>
          <ConnectPage />
        </Suspense>
      </div>
    )
  }

  if (location.pathname === '/cli') {
    return (
      <div className="auth-page">
        {corner}
        <Suspense fallback={<Loading />}>
          <CommandLinePage username={session.username} />
        </Suspense>
      </div>
    )
  }

  // Plaid's window, drawn the same way for the same reason: one thing to
  // do, opened by the Finance tab in a window of its own. The server gives
  // this path alone a policy that lets Plaid's script and frame in.
  if (location.pathname === FINANCE_LINK_PATH) {
    return (
      <div className="auth-page">
        {corner}
        <Suspense fallback={<Loading />}>
          <FinanceLinkPage />
        </Suspense>
      </div>
    )
  }

  // The rail runs the full height of the window and the bar sits beside it,
  // rather than the bar running across the top of both: the rail is the
  // product's own furniture, and the bar belongs to the page it is above.
  return (
    <SessionProvider value={session}>
      <MailboxesProvider>
        <BreadcrumbProvider>
          <div className="layout">
            <Sidebar
              collapsed={desktop && collapsed}
              onToggle={desktop ? toggleSidebar : undefined}
              open={!desktop && drawerOpen}
              onOpen={() => setDrawerOpen(true)}
              onClose={() => setDrawerOpen(false)}
              account={
                session.username ? (
                  <AccountMenu
                    username={session.username}
                    name={session.name}
                    avatarUrl={session.avatarUrl}
                    avatarColorIndex={session.avatarColorIndex}
                    collapsed={desktop && collapsed}
                    onToggleSidebar={desktop ? toggleSidebar : undefined}
                    onLogout={() => signOutDashboard(refresh)}
                  />
                ) : undefined
              }
            />

            <div className="main-column">
              {/* No bar across the top. What was on it was a control to collapse
              the rail, which belongs to the rail, and two menus about the
              reader, which belong with the reader's own name at its foot —
              leaving a 56-pixel band with a rule under it and nothing in it.
              On a phone the rail is an overlay, so the button that opens it
              has nowhere else to be and this comes back. */}
              {!desktop && (
                <header className="topbar">
                  <MenuToggleButton
                    isOpen={drawerOpen}
                    onClick={() => setDrawerOpen((previous) => !previous)}
                    impersonatedUsername={session.impersonatorUsername ? session.username : undefined}
                  />
                  {/* The way back up sits on the bar rather than on the page.
                      The bar is otherwise empty here, and on a phone a line
                      of its own for two words is a line the calendar or the
                      message could have had. */}
                  <Breadcrumb current />
                  <div className="topbar-controls">
                    {!session.username && <span className="muted">{t('nav.noAuthentication')}</span>}
                  </div>
                </header>
              )}

              <main className="content">
                {/* Above everything, and on every page, until it is acted on or
                dismissed: a suggestion is only a suggestion if it can be
                declined. The console has no username and no passkeys, so it
                is never asked. */}
                {/* Not while signed in as somebody else: their passkeys are
                    theirs to add, and the server refuses it anyway. */}
                {session.username && !session.impersonatorUsername && <PasskeyNudge username={session.username} />}
                {/* The way back up, then the name of where you are. Together
                on a wide screen: they answer the same question, and split
                apart neither of them reads as an answer. On a phone the
                breadcrumb goes to the bar instead -- there is a bar there
                already, with room on it, and the page has none to spare. */}
                {desktop && <Breadcrumb />}
                {/* On a phone the bar above already names the page, and a
                    second copy of it in 30px is a third of the screen spent
                    saying the same word twice. */}
                {desktop && <PageHeading />}
                {/* A page that is not in the first download arrives in the
                    time it takes to ask for it, which on this server is the
                    time it takes to read a file. Loading says nothing at all
                    until that has taken long enough to be worth a word. */}
                <Suspense fallback={<Loading />}>
                  <ServiceGate>
                    <Routes>
                      {/* Home is the mailbox, for anyone who has one. The console
                  and an account without mail:read land on the first
                  management page instead. */}
                      <Route path="/" element={<Navigate to={homePath(session)} replace />} />
                      <Route path="/mailbox" element={<MailboxPage />} />
                      <Route path="/mailbox/compose" element={<MailboxComposePage />} />
                      <Route path="/contacts" element={<AddressBookPage />} />
                      <Route path="/calendar" element={<CalendarPage />} />
                      <Route path="/reminders" element={<CalendarPage />} />
                      <Route path="/location" element={<LocationPage />} />
                      <Route path="/health" element={<HealthPage />} />
                      {/* The journal: the timeline, a day, and the week, month
                      and year above the days. A day is /journal/YYYY-MM-DD. */}
                      <Route path="/journal" element={<JournalTimelinePage />} />
                      <Route path="/journal/week/:day" element={<JournalWeekPage />} />
                      <Route path="/journal/month/:month" element={<JournalMonthPage />} />
                      <Route path="/journal/year/:year" element={<JournalYearPage />} />
                      <Route path="/journal/:day" element={<JournalDayPage />} />
                      <Route
                        path="/passwords"
                        element={
                          <RouteErrorBoundary>
                            <PasswordsPage />
                          </RouteErrorBoundary>
                        }
                      />
                      {/* A list, a store and a receipt are inside one layout, which
                      holds the person's lists beside them. */}
                      <Route element={<ShoppingLayout />}>
                        <Route path="/shopping" element={<ShoppingHome />} />
                        <Route path="/shopping/lists/:shoppingListId" element={<ShoppingListPage />} />
                        <Route path="/shopping/stores/:storeName" element={<ShoppingStorePage />} />
                        <Route path="/shopping/receipts/:financeReceiptId" element={<ShoppingReceiptPage />} />
                      </Route>
                      <Route path="/mailbox/contacts" element={<AddressBookPage />} />
                      <Route path="/mailbox/calendar" element={<CalendarPage />} />
                      <Route path="/mailbox/subscriptions" element={<MailboxSubscriptionsPage />} />
                      <Route path="/mailbox/subscriptions/:key" element={<MailboxSubscriptionsPage />} />
                      <Route path="/mailbox/item/:itemId" element={<MailboxItemPage />} />
                      <Route path="/mailbox/:folderId" element={<MailboxPage />} />
                      <Route path="/mailbox/:folderId/:itemId" element={<MailboxPage />} />
                      {/* What the agent posted unasked, first in the rail. */}
                      <Route path="/feed" element={<FeedPage />} />
                      {/* The cards dismissed, put back by a swipe or a button. */}
                      <Route path="/feed/unread" element={<UnreadFeedPage />} />
                      <Route path="/feed/dismissed" element={<DismissedFeedPage />} />
                      {/* The chats: the person's conversations with their agent
                      and with people, as tiles. /agent was its address before,
                      and links the server and the phone still make use it. */}
                      <Route path="/chat" element={<AgentConversationsPage />} />
                      <Route path="/agent" element={<RedirectKeepingQuery to="/chat" />} />
                      {/* What the search box at the top of the rail found: the words
                      are in the address (?q=). */}
                      <Route path="/search" element={<SearchPage />} />

                      {/* The operator's pages, all under /manage: /settings is
                      the signed-in person's own, and /manage configures the
                      server and other people. /manage on its own is the
                      first of them this person may open. */}
                      <Route
                        path="/manage"
                        element={
                          <Navigate to={firstManagementPath(session.permissions, session.services) ?? '/'} replace />
                        }
                      />
                      {/* The operator's view of every message needs mail:audit;
                  without it this is not a page, and the mailbox is. */}
                      <Route
                        path="/manage/mail"
                        element={
                          hasAnywhere(session.permissions, 'mail:audit') ? (
                            <MailPage />
                          ) : (
                            <Navigate to="/mailbox" replace />
                          )
                        }
                      />
                      {/* Before the message route: "compose" is not a message
                  identifier, and the router should never treat it as one. */}
                      <Route path="/manage/mail/compose" element={<ComposePage />} />
                      <Route path="/manage/mail/:mailId" element={<MailDetailPage />} />
                      <Route path="/manage/queue" element={<QueuePage />} />
                      <Route path="/manage/reports" element={<ReportsPage />} />
                      <Route path="/manage/reports/:reportId" element={<ReportDetailPage />} />

                      <Route path="/manage/domains" element={<DomainsPage />} />
                      <Route path="/manage/domains/:domainId" element={<Navigate to="overview" replace />} />
                      {/* Everything a domain has is a tab of one page, and the two
                  item pages below are not tabs. They are declared first so
                  that "templates/<id>" reaches the editor rather than being
                  read as the name of a tab. */}
                      <Route path="/manage/domains/:domainId/templates/:templateId" element={<TemplateEditorPage />} />
                      <Route path="/manage/domains/:domainId/layouts/:layoutId" element={<LayoutEditorPage />} />
                      <Route path="/manage/domains/:domainId/:tab" element={<DomainTabsPage />} />

                      {/* /settings on its own is not a page: the rail and the account
                  menu are the menu, and a page of cards pointing at the same
                  seven places was a page whose only content was that menu. */}
                      {/* Everything about this server, under one row in the rail and
                  one path: what it is, what it talks to, and which version it
                  is running. Three rows made somebody choose between them
                  before knowing which one held the thing they wanted. */}
                      <Route path="/manage/access" element={<AccessPage />} />
                      <Route path="/manage/access/:tab" element={<AccessPage />} />
                      {/* The row a tab is showing, in the path beside the tab: it
                      is a place, so it can be linked to and gone back to. */}
                      <Route path="/manage/access/:tab/:selected" element={<AccessPage />} />
                      <Route path="/manage/server" element={<ServerPage />} />
                      <Route path="/manage/server/:tab" element={<ServerPage />} />
                      {/* Everyone's agents: their own row in the rail, with tabs,
                      rather than one long tab of the server page. */}
                      <Route path="/manage/agent" element={<AgentAdminPage />} />
                      <Route path="/manage/agent/:tab" element={<AgentAdminPage />} />

                      {/* What configures the person signed in, which is a place you
                  go into from your own name at the foot of the rail. */}
                      {/* Phones and Device setup were two pages; they are the sections of
                      Devices now. The old paths stay for bookmarks and for links already
                      sent (a chat reply from the agent, an older app), and carry the
                      query along: ?setup=1&mailboxId= opens the setup dialog. */}
                      <Route path="/settings/sync" element={<RedirectKeepingQuery to="/settings/devices" />} />
                      <Route path="/settings/phones" element={<RedirectKeepingQuery to="/settings/devices" />} />
                      <Route path="/settings" element={<Navigate to={SETTINGS_LANDING} replace />} />
                      <Route path="/settings/preference" element={<ProfilePage onSaved={refresh} />} />
                      {/* The person's own agent, in tabs of its own: a link that
                      names no tab is answered by the page with the first. */}
                      <Route path="/settings/agent" element={<AgentPage />} />
                      <Route path="/settings/agent/ideas" element={<IdeasRedirect />} />
                      <Route path="/settings/agent/:tab" element={<AgentPage />} />
                      {/* The mailbox's own settings, in tabs: the person's, so
                      in the account's rail with the rest of what is theirs. */}
                      <Route path="/settings/mailbox" element={<MailboxSettingsPage />} />
                      <Route path="/settings/mailbox/:tab" element={<MailboxSettingsPage />} />
                      {/* Before the graph's own paths below: "explore" is the
                      drawing of the whole graph, not a folder in it, and the
                      splat route would read it as one. */}
                      <Route path="/knowledge/explore" element={<KnowledgeExplorePage />} />
                      <Route path="/knowledge/*" element={<KnowledgePage />} />
                      {/* Every page of Photos is inside one layout, which holds what
                      outlives a page: the upload tray and what it says. */}
                      <Route element={<PhotosLayout />}>
                        <Route path="/photos" element={<PhotosPage />} />
                        <Route path="/photos/albums" element={<PhotoAlbumsPage />} />
                        <Route path="/photos/albums/:photoAlbumId" element={<PhotosPage />} />
                        <Route path="/photos/albums/:photoAlbumId/:photoId" element={<PhotosPage />} />
                        <Route path="/photos/people" element={<PhotoPeoplePage />} />
                        <Route path="/photos/people/:photoFaceGroupId" element={<PhotosPage />} />
                        <Route path="/photos/people/:photoFaceGroupId/:photoId" element={<PhotosPage />} />
                        <Route path="/photos/:photoId" element={<PhotosPage />} />
                      </Route>
                      <Route path="/recordings" element={<RecordingsPage />} />
                      <Route path="/recordings/shared/:recordingId" element={<SharedRecordingPage />} />
                      <Route path="/recordings/:recordingId" element={<RecordingsPage />} />
                      <Route path="/coding" element={<CodingTeamPage />} />
                      <Route path="/coding/accounts" element={<CodingAccountsPage />} />
                      <Route path="/coding/computers" element={<CodingComputersPage />} />
                      <Route path="/coding/sessions" element={<CodingPage />} />
                      <Route path="/coding/projects/:projectId" element={<CodingProjectPage />} />
                      {/* The person's browser tab live, reached from the
                      agent drawer's tab menu: no row in the rail. */}
                      <Route path="/browser" element={<BrowserPage />} />
                      {/* What the linked institutions report, a page of its own
                      in the account's rail after Knowledge; linking them is
                      the agent page's Finance tab. */}
                      <Route path="/finance" element={<FinancePage />} />
                      <Route path="/finance/:section" element={<FinancePage />} />
                      {/* The people this person shares the server with, reached
                      from the account menu rather than the rail. */}
                      <Route path="/circles" element={<CirclesPage />} />
                      <Route path="/circles/:circleId" element={<CirclePage />} />
                      {/* Everything this person shares and everything shared
                      with them, in tabs; reached from Circles and the account
                      menu, so no row in the rail. */}
                      <Route path="/sharing" element={<SharingPage />} />
                      <Route path="/sharing/:tab" element={<SharingPage />} />
                      {/* A person's card, opened from a chat's author, a row of
                      Circles or Location and a contact: an account that
                      shares a circle with this person, or one of their own
                      contacts. */}
                      <Route path="/people/contact/:addressBookId/:contactId" element={<PersonPage />} />
                      <Route path="/people/:userId" element={<PersonPage />} />
                      <Route path="/settings/password" element={<ChangePasswordPage username={session.username} />} />
                      <Route path="/settings/passkeys" element={<PasskeysPage />} />
                      <Route path="/settings/tokens" element={<TokensPage />} />
                      <Route path="/settings/devices" element={<DevicesPage />} />
                      <Route path="/settings/apps" element={<AppsPage />} />
                      <Route path="/settings/sessions" element={<SessionsPage onSignedOut={refresh} />} />

                      <Route path="*" element={<p className="muted">{t('common.notFound')}</p>} />
                    </Routes>
                  </ServiceGate>
                </Suspense>
              </main>
            </div>
            {/* The calls of the dashboard live with the drawer, which starts and
                joins them: a ringing card on any page and the call screen
                over it are fixed to the window, wherever they are drawn. */}
            {session.username && (
              <ChatCallProvider>
                <AgentDrawer />
              </ChatCallProvider>
            )}
            {/* Above the agent's button while a recording is made or sent. */}
            {session.username && <RecordingBar />}
            {/* The keys that work on every page, and the list of them on ?. */}
            <NavigationShortcuts onToggleSidebar={desktop ? toggleSidebar : undefined} />
          </div>
        </BreadcrumbProvider>
      </MailboxesProvider>
    </SessionProvider>
  )
}
