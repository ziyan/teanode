// The dashboard talks to the server over the same GraphQL endpoint the API
// exposes. There is no client library: one fetch wrapper is all a handful of
// screens needs, and a self-hosted server should not ship a megabyte of
// dependency to display a list of messages.

import { detectLanguage, translateNow } from './i18n/i18n'

// What a refused turn's message begins with (models.AIConsentRequiredToken),
// and what is announced on the window when any answer carries it; see
// aiConsent.tsx.
export const AI_CONSENT_REQUIRED_TOKEN = 'ai_consent_required'
export const AI_CONSENT_REQUIRED_EVENT = 'teanode:ai-consent-required'

export class APIError extends Error {
  readonly unauthenticated: boolean
  // The HTTP status of an answer that was not one, so that a caller can tell
  // a gateway's 502 from a refusal without reading the translated message.
  readonly httpStatusCode: number | null

  constructor(message: string, unauthenticated = false, httpStatusCode: number | null = null) {
    super(message)
    this.name = 'APIError'
    this.unauthenticated = unauthenticated
    this.httpStatusCode = httpStatusCode
  }
}

// Where this browser is and the language the dashboard is shown in, sent
// with every call so the server can tell time and write in the person's own
// terms when nobody is looking: a scheduled brief, a held reply's
// notification. The language is the one chosen here, which the browser's
// own Accept-Language knows nothing about.
//
// Not while an operator is signed in as the person: the zone and language
// would be the operator's browser's. The server ignores them then too.
function locationHeaders(): Record<string, string> {
  if (isImpersonating) return {}
  const headers: Record<string, string> = { 'X-Language': detectLanguage() }
  try {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
    if (zone) headers['X-Timezone'] = zone
  } catch {
    // A browser that cannot say its zone leaves the account's as it was.
  }
  return headers
}

// A page framed by the browser extension's side panel (the drawer) has no
// session cookie of this origin to send. It signs in with the token the side
// panel posts to it, sent as an Authorization header on every call and in the
// websocket's first message.
let bearerToken = ''

export function signInWithToken(token: string) {
  bearerToken = token
}

// framedDrawer says whether this document is the drawer framed by the
// browser extension's side panel, decided once when it loaded: a
// route change never turns the frame into the whole dashboard.
export const framedDrawer =
  typeof window !== 'undefined' && window.self !== window.top && window.location.pathname === '/drawer'

export function authorization(): Record<string, string> {
  return bearerToken ? { Authorization: `Bearer ${bearerToken}` } : {}
}

// A picture in the transcript and a page the agent made are fetched by the
// browser itself, which cannot be told to send a header. On the dashboard
// the session cookie carries them. Framed into another site there is no
// cookie of this origin, so the server signs an address for that one file,
// good for a few hours: the person's own token never goes into an address,
// where it would be written into every access log on the way and into
// whatever they copied the link into.
const sharedAddresses = new Map<string, Promise<string>>()

export function sharedAttachment(attachmentId: string): Promise<string> {
  const known = sharedAddresses.get(attachmentId)
  if (known) return known
  const asking = graphql<{ ShareAgentAttachment: string }>(
    'query ($attachmentId: String!) { ShareAgentAttachment(attachmentId: $attachmentId) }',
    { attachmentId },
  )
    .then((answer) => answer.ShareAgentAttachment)
    .catch((reason) => {
      // Asked for again next time rather than remembered as broken.
      sharedAddresses.delete(attachmentId)
      throw reason
    })
  sharedAddresses.set(attachmentId, asking)
  return asking
}

// A lost response does not prove that the server did not act. Only retry
// documents identified as queries; mutations need durable submission identity
// before they can be repeated safely. This client sends no operationName, so a
// document with multiple operations is rejected by the server. Documents that
// start with comments or fragments conservatively receive no automatic retry.
async function send(
  query: string,
  variables: Record<string, unknown>,
  signal: AbortSignal | undefined,
): Promise<Response> {
  const request = () =>
    fetch('/api/v1/graphql', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...locationHeaders(), ...authorization() },
      body: JSON.stringify({ query, variables }),
      // Given by useQuery, so a request nobody is waiting for any more is
      // dropped rather than left to finish and report.
      signal,
    })

  try {
    return await request()
  } catch (caught) {
    // A request dropped on purpose is not a connection that failed.
    if (signal?.aborted || (caught instanceof DOMException && caught.name === 'AbortError')) {
      throw caught
    }
    if (!/^\s*(?:query\b|\{)/.test(query)) throw caught
    return await request()
  }
}

// Whether this browser is signed in as somebody else, set whenever the
// session is read. The operator can do whatever the person can; what the page
// says on its own about the person being here is left unsaid, since it is
// not them.
let isImpersonating = false

// signedInAsSomebodyElse says whether an operator is signed in as the
// account this page shows.
export function signedInAsSomebodyElse(): boolean {
  return isImpersonating
}

// setImpersonating is for tests; the session read sets it otherwise.
export function setImpersonating(value: boolean) {
  isImpersonating = value
}

export async function graphql<T>(
  query: string,
  variables: Record<string, unknown> = {},
  signal?: AbortSignal,
): Promise<T> {
  const response = await send(query, variables, signal)

  if (response.status === 401) {
    throw new APIError(translateNow('api.notSignedIn'), true, response.status)
  }
  if (!response.ok) {
    throw new APIError(translateNow('api.serverReturned', { statusCode: response.status }), false, response.status)
  }

  const body = await response.json()
  if (body.errors && body.errors.length > 0) {
    const message = body.errors.map((error: { message: string }) => error.message).join('; ')
    // The server refuses every turn of an assistant its person has not
    // agreed to send data to the AI service. Said on the window so that the
    // dialog that asks is not the business of whichever page sent the turn.
    if (message.includes(AI_CONSENT_REQUIRED_TOKEN)) {
      window.dispatchEvent(new Event(AI_CONSENT_REQUIRED_EVENT))
    }
    throw new APIError(message)
  }
  return body.data as T
}

export interface ServiceCapabilities {
  isMailRoutingEnabled: boolean
  isMailboxEnabled: boolean
  isCalendarEnabled: boolean
  isRemindersEnabled: boolean
  isContactsEnabled: boolean
  isPhotosEnabled: boolean
  // True when an operator turned Photos on in setup; false when it is on only
  // because nothing was chosen, which is every new server.
  isPhotosChosen: boolean
  isAssistantEnabled: boolean
  hasPendingServiceRestart: boolean
  hasCompletedSetup: boolean
  hasModelProvider?: boolean
}

export interface Session {
  services?: ServiceCapabilities

  authenticated: boolean
  authenticationRequired: boolean
  username: string

  // What to call this person, when they have said. Empty otherwise, and the
  // username stands in.
  name?: string

  // Their picture, a path to fetch with the session, and the color their
  // initial is drawn on when they have none.
  avatarUrl?: string | null
  avatarColorIndex?: number

  // The units they read measurements in: metric, us, or empty to follow the
  // browser's region. Told here so a page that writes a temperature knows it
  // on its first paint.
  measurementSystem?: string

  // Whether this server offers passkeys. The sign-in form shows the passkey
  // button only when it does.
  passkeysEnabled: boolean

  // ID of the account; empty for the console and for nobody.
  userId?: string

  // What the caller may do, resolved from their groups.
  permissions?: Permissions | null

  // Whether the caller holds any permission that opens the management side.
  manages?: boolean

  // Identity providers to offer on the sign-in page, one button each.
  ssoProviders?: { id: string; name: string }[]

  // The operator signed in as this account, when one is.
  impersonatorUsername?: string
}

// Permissions is what a request may do: server and all-domains permissions
// everywhere, and domain permissions by domain.
export interface Permissions {
  everywhere: string[]
  byDomain: { domainId: string; permissions: string[] }[]
}

// Logging in goes through the same GraphQL endpoint as everything else. It
// used to have REST endpoints of its own, which meant two protocols to keep
// consistent for no reason beyond the one awkward detail: a browser's
// credential is a cookie, so the reply has to set a header. The server does
// that from the resolver.

const SESSION_FIELDS =
  '{ authenticated authenticationRequired username name avatarUrl avatarColorIndex measurementSystem passkeysEnabled userId manages ssoProviders { id name } permissions { everywhere byDomain { domainId permissions } } impersonatorUsername services { isMailRoutingEnabled isMailboxEnabled isCalendarEnabled isRemindersEnabled isContactsEnabled isPhotosEnabled isPhotosChosen isAssistantEnabled hasPendingServiceRestart hasCompletedSetup hasModelProvider } }'

export async function getSession(): Promise<Session> {
  const data = await graphql<{ GetSession: Session }>(`query { GetSession ${SESSION_FIELDS} }`)
  isImpersonating = Boolean(data.GetSession.impersonatorUsername)
  return data.GetSession
}

export async function login(username: string, password: string): Promise<Session> {
  const data = await graphql<{ Login: Session }>(
    `mutation ($username: String!, $password: String!) {
       Login(username: $username, password: $password) ${SESSION_FIELDS}
     }`,
    { username, password },
  )
  return data.Login
}

// Signing in with a passkey: two round trips, the browser doing the middle bit.
//
// The options and the response are strings on purpose. They are the
// specification's own JSON, handed to the browser and handed back untouched;
// giving them a shape here would mean tracking a specification this dashboard
// has no part in.
export interface PasskeyCeremony {
  ceremonyId: string
  options: string
}

export interface PasskeyPolicy {
  enabled: boolean
  maximumPerUser: number
}

export interface Passkey {
  id: string
  name: string
  createdAt?: string
  usedAt?: string
  ip?: string
  backupEligible?: boolean
  backupState?: boolean
  transports?: string[]
}

export async function beginPasskeyAssertion(): Promise<PasskeyCeremony> {
  const data = await graphql<{ BeginPasskeyAssertion: PasskeyCeremony }>(`
    mutation {
      BeginPasskeyAssertion {
        ceremonyId
        options
      }
    }
  `)
  return data.BeginPasskeyAssertion
}

export async function finishPasskeyAssertion(ceremonyId: string, response: string): Promise<Session> {
  const data = await graphql<{ FinishPasskeyAssertion: Session }>(
    `mutation ($ceremonyId: String!, $response: String!) {
       FinishPasskeyAssertion(ceremonyId: $ceremonyId, response: $response) ${SESSION_FIELDS}
     }`,
    { ceremonyId, response },
  )
  return data.FinishPasskeyAssertion
}

// createFirstAccount claims a server that has no account yet. The server
// refuses once one exists, so this cannot be used to add a second.
export async function createFirstAccount(username: string, password: string): Promise<Session> {
  const data = await graphql<{ CreateFirstAccount: Session }>(
    `mutation ($username: String!, $password: String!) {
       CreateFirstAccount(username: $username, password: $password) ${SESSION_FIELDS}
     }`,
    { username, password },
  )
  return data.CreateFirstAccount
}

export async function changePassword(currentPassword: string, newPassword: string): Promise<Session> {
  const data = await graphql<{ ChangePassword: Session }>(
    `mutation ($currentPassword: String!, $newPassword: String!) {
       ChangePassword(currentPassword: $currentPassword, newPassword: $newPassword) ${SESSION_FIELDS}
     }`,
    { currentPassword, newPassword },
  )
  return data.ChangePassword
}

export async function logout(): Promise<void> {
  await graphql(`mutation { Logout ${SESSION_FIELDS} }`)
}

// Signing in as somebody else: the server keeps the operator's
// own session aside and sets the cookie for the person's. The page reloads
// afterwards, since everything on it was the operator's.
export async function startImpersonation(userId: string): Promise<Session> {
  const data = await graphql<{ StartImpersonation: Session }>(
    `mutation ($userId: String!) { StartImpersonation(userId: $userId) ${SESSION_FIELDS} }`,
    { userId },
  )
  isImpersonating = Boolean(data.StartImpersonation.impersonatorUsername)
  return data.StartImpersonation
}

// Coming back to one's own account.
export async function endImpersonation(): Promise<Session> {
  const data = await graphql<{ EndImpersonation: Session }>(`mutation { EndImpersonation ${SESSION_FIELDS} }`)
  isImpersonating = Boolean(data.EndImpersonation.impersonatorUsername)
  return data.EndImpersonation
}

// --- the shapes the server returns -----------------------------------------

export interface DNSRecord {
  type: string
  name: string
  expected: string
  // Set for MX records only; the preference to publish the host at.
  priority?: number
  // Worth publishing, but nothing breaks without it — an AAAA, typically.
  optional?: boolean
  found?: string[]
  verified: boolean
  purpose: string
  // What has to be true elsewhere before this record does anything, when it
  // is not: a BIMI record is ignored by every receiver while the domain's
  // DMARC policy is none.
  blocked?: string
}

export interface RecordSet {
  domain: string
  records: DNSRecord[]
  checkedAt: string
  error?: string
}

export interface Alias {
  id: string
  pattern: string
  comment?: string
  kind: string
  email?: string
  webhook?: string
  mailServer?: { host: string; port: number; username?: string }
  disabled: boolean

  // Where an alias of kind "mailbox" delivers.
  mailboxId?: string
}

export interface Credential {
  id: string
  comment?: string
  alias?: string
  disabled: boolean
}

export interface ServerAddresses {
  ipv4?: string
  ipv6?: string
  error?: string
}

export interface Domain {
  id: string
  domain: string
  subdomain: string
  comment?: string
  spamFilterScoreThreshold: number
  aliases: Alias[]
  credentials: Credential[]
  records?: RecordSet
  mailServers?: string[]
  mailHosts?: string[]
  // The name written into addresses this server puts in sent mail, and the
  // name actually used once the default is applied.
  linkHost?: string
  linkHostname?: string
  dkimSelector?: string
  hasDkimKey: boolean
  // The mark this server publishes for the domain, when one has been
  // uploaded: what the BIMI record points at.
  logo?: DomainLogo
}

export interface DomainLogo {
  filename: string
  title: string
  // Where the dashboard reads it: inside the API, behind the session.
  url: string
  // Where a receiver following the DNS record finds it.
  publicUrl: string
  uploadedAt: string
}

export interface Location {
  latitude?: number
  longitude?: number
  country?: string
  city?: string
}

export interface Mail {
  id: string
  domainId?: string
  sender?: string
  from?: string
  fromName?: string
  subject?: string
  // The mailing list this message came from, when it named one: what the
  // subscriptions page groups by, and what the button that leaves it needs.
  listKey?: string
  listName?: string
  listOneClick?: boolean
  // The sending domain whose published logo this server holds, set only when
  // the message proved it came from that domain.
  logoDomain?: string
  recipients?: string[]
  status?: string
  kind?: string
  size?: number
  receivedAt?: string
  ip?: string
  rdns?: string
  hello?: string
  messageId?: string
  envelopeId?: string
  tlsVersion?: string
  tlsCipherSuite?: string
  location?: Location
  authenticationResults?: AuthenticationResults
}

export interface AuthenticationResults {
  // Where the domains this message claims actually receive mail. A sender
  // claiming to be a large provider whose domain has no mail servers is the
  // shape most forgeries have.
  senderMx?: { domain?: string; mailServers?: string[] }
  fromMx?: { domain?: string; mailServers?: string[] }
  spf?: { domain?: string; ip?: string; result?: string }
  dmarc?: {
    domain?: string
    policy?: string
    subdomainPolicy?: string
    dkimAlignment?: string
    spfAlignment?: string
    result?: string
    passedAtForwarderDomain?: string
  }
  dkims?: { domain?: string; selector?: string; identifier?: string; result?: string }[]
  arc?: { result?: string; instances?: number }
  spamFilter?: {
    score: number
    result?: string
    symbols?: string[]
    // The per-check breakdown, which only the built-in filter can produce:
    // the daemon's protocol reports names without the points each contributed.
    checks?: { symbol: string; score: number; description?: string }[]
  }
  antivirus?: { viruses?: string[] }
  contentFilter?: { unsafeExtensions?: string[] }
  errors?: string[]
}

// What the far end said when a delivery was attempted. Parsed out of the DSN
// it bounced with, which is where the actual reason lives.
export interface RecipientStatus {
  originalRecipient?: string
  finalRecipient?: string
  action?: string
  status?: string
  remoteMta?: string
  diagnosticCode?: string
  lastAttemptDate?: string
}

export interface DeliveryStatus {
  reportingMta?: string
  recipientStatuses?: RecipientStatus[]
}

export interface Delivery {
  // How the message is handed on, and where — derived from the alias.
  method?: 'email' | 'mailServer' | 'webhook' | 'smtp'
  destination?: string
  id: string
  mailId?: string
  domainId?: string
  aliasId?: string
  recipient?: string
  kind?: string
  status?: string
  size?: number
  attempts?: number
  error?: string
  attemptedAt?: string
  retryAt?: string
  deliveredAt?: string
  droppedAt?: string
  notifiedAt?: string
  deliveryStatuses?: DeliveryStatus[]
}

// A DMARC aggregate report: somebody else telling you what they did with mail
// that claimed to come from one of your domains.
export interface Report {
  id: string
  domainId?: string
  mailId?: string
  beginAt?: string
  endAt?: string
  count?: number
  ip?: string
  rdns?: string
  fromDomain?: string
  senderDomain?: string
  disposition?: string
  dkimAligned?: boolean
  spfAligned?: boolean
  location?: Location
  // The report as it arrived, once one row is opened. Who sent it, what
  // policy they saw, and what they actually did about each batch of mail.
  feedback?: Feedback
}

export interface Feedback {
  organizationName?: string
  email?: string
  extraContactInfo?: string
  reportId?: string
  begin?: number
  end?: number
  errors?: string[]
  domain?: string
  dkimAlignment?: string
  spfAlignment?: string
  policy?: string
  subdomainPolicy?: string
  percent?: number
  failureOptions?: string
  records?: FeedbackRecord[]
}

export interface FeedbackRecord {
  sourceIp?: string
  count?: number
  disposition?: string
  dkim?: string
  spf?: string
  reasonType?: string
  reasonComment?: string
  headerFrom?: string
  envelopeFrom?: string
  envelopeTo?: string
  dkims?: { domain?: string; selector?: string; result?: string; humanResult?: string }[]
  spfs?: { domain?: string; scope?: string; result?: string }[]
}

export interface Attachment {
  index: number
  filename: string
  contentType: string
  size: number
  inline: boolean
}

export interface MailContent {
  mailId: string
  available: boolean
  text?: string
  html?: string
  hasRemoteContent: boolean
  // The reader has already said to load them — for this message, or for the
  // list it came from.
  imagesAllowed?: boolean
  attachments?: Attachment[]
  headers?: { key: string; value: string }[]
  rawHeaders?: string
  size: number
}

// What is known about a sent message having been looked at.
//
// A floor with false positives in it, not a measurement. It counts fetches of
// the pictures this server put in the message: Apple Mail fetches every one
// before the recipient sees anything, and most mail programs fetch none until
// the reader asks. Never show the number without saying so.
export interface MailOpens {
  // Set when several messages are asked about at once, so an answer can be
  // matched to the row that asked.
  mailId?: string
  // Whether the message carries a picture that could be fetched at all. False
  // for a message without one, where "not opened" means nothing.
  trackable: boolean
  opened: boolean
  openedAt?: string
  lastOpenedAt?: string
  openCount?: number
  ip?: string
  userAgent?: string
}

// A template's subject and content in one locale, and the template that
// carries them. The default content is on the template itself; a translation
// is the same three fields in another language.
export interface TemplateTranslation {
  locale: string
  subject?: string
  htmlContent?: string
  textContent?: string
}

export interface Template {
  id: string
  domainId?: string
  layoutId?: string
  name: string
  comment?: string
  locale?: string
  subject?: string
  htmlContent?: string
  textContent?: string
  translations?: TemplateTranslation[]
  // What the template reads when rendered. Derived by the server from the
  // content, in every locale, and its layout's.
  variables?: string[]
  createdAt?: string
  modifiedAt?: string
}

export interface LayoutTranslation {
  locale: string
  htmlContent?: string
  textContent?: string
}

export interface Layout {
  id: string
  domainId?: string
  comment?: string
  locale?: string
  htmlContent?: string
  textContent?: string
  translations?: LayoutTranslation[]
  createdAt?: string
  modifiedAt?: string
}

// A template rendered with values filled in, by the same code that sends it.
export interface Rendered {
  subject: string
  htmlContent: string
  textContent: string
  locale: string
  variables?: string[]
}

// --- mailboxes --------------------------------------------------------------

export interface MailboxAddress {
  aliasId: string
  domainId: string
  domain: string
  localPart: string
  address: string
}

export interface MailboxRuleCondition {
  field: string
  header?: string
  operator: string
  value?: string
}

export interface MailboxRuleAction {
  kind: string
  folderId?: string
  address?: string
}

export interface MailboxRule {
  name: string
  enabled: boolean
  conditions: MailboxRuleCondition[]
  actions: MailboxRuleAction[]
  stop: boolean
}

export interface MailboxAutoReply {
  enabled: boolean
  from?: string | null
  until?: string | null
  subject: string
  text: string
  html?: string
  sameDomainOnly?: boolean
}

export interface Mailbox {
  id: string
  userId: string
  name: string
  signatureHtml?: string
  signatureText?: string
  rules?: MailboxRule[]
  autoReply?: MailboxAutoReply | null
  addresses?: MailboxAddress[]
  // What the owner's agent may do with this mailbox, when it has been
  // granted access; null when it never was.
  agent?: MailboxAgentGrant | null
}

// The parts of a mailbox's grant to the agent that the reader needs: whether
// there is one, and whether sorting is on, which is what puts the Priority
// view in the rail.
export interface MailboxAgentGrant {
  granted: boolean
  draftReplies?: boolean
  triage?: { enabled: boolean } | null
}

// What the agent worked out about a message for this mailbox.
export interface MailInsight {
  category: string
  priority: string
  needsReply: boolean
  summary: string
  actionItems?: string[]
  notes?: string
  proposals?: MailProposal[]

  // What decided it, and the run that did. The run is a conversation of its
  // own, so the reader can open the working rather than only the verdict.
  model?: string
  runId?: string
}

// Something a message carries that belongs somewhere else: an appointment in
// its words, or a person's details in a signature. An offer, never a write.
export interface MailProposal {
  kind: 'event' | 'contact'
  because?: string
  status?: string
  summary?: string
  starts?: string
  ends?: string
  location?: string
  allDay?: boolean
  name?: string
  organization?: string
  title?: string
  emails?: string[]
  phones?: string[]
  note?: string
  contactId?: string
}

export interface MailboxFolder {
  id: string
  mailboxId: string
  parentId?: string
  name: string
  kind?: string
  pinnedAt?: string
  unread: number
  total: number
  // How many of the items are a phone's notes: a folder holding nothing
  // else is shown as notes.
  noteCount?: number
}

// MailboxView is a mailbox with its folder tree, as ListMailboxes returns it.
export interface MailboxView {
  mailbox: Mailbox
  folders: MailboxFolder[]
  unread: number
  starredUnread: number
  priorityUnread: number
  // The most a message may be, in bytes; zero when there is no limit.
  maxMessageSize?: number
}

export interface MailboxItem {
  id: string
  folderId: string
  mailId: string
  mail?: Mail | null
  uid: number
  seen: boolean
  flagged: boolean
  answered: boolean
  forwarded: boolean
  draft: boolean
  addedAt: string
  // The list this arrived from, when it arrived from one.
  subscriptionId?: string
  // What the agent worked out about it, once it has.
  insight?: MailInsight | null
}

export interface MailboxItemPage {
  items: MailboxItem[]
  total: number
}

// A conversation as a folder's list shows one: the newest of its messages in
// that folder, how many there are, and who has written.
export interface MailboxThread {
  threadId: string
  item: MailboxItem
  count: number
  unread: number
  flagged: boolean
  participants: string[]
  itemIds: string[]
  hasDraft: boolean
}

export interface MailboxThreadPage {
  threads: MailboxThread[]
  total: number
}

// One message of a conversation, and the folder it is filed in.
export interface MailboxThreadItem {
  item: MailboxItem
  folderId: string
  folderName: string
  folderKind: string
}

// A conversation as it is read: every message of it in this mailbox, newest
// first, whatever folder each is in.
export interface MailboxThreadView {
  threadId: string
  subject: string
  items: MailboxThreadItem[]
  truncated: boolean
  // The agent's summary of the conversation, where the agent summarizes
  // this mailbox.
  summary?: ThreadSummary | null
  // The reply the agent is holding for this conversation, if any.
  heldReply?: AgentReply | null
}

// A reply the agent wrote on the person's behalf, and where it stands.
export interface AgentReply {
  id: string
  createdAt: string
  mailboxId: string
  mailId: string
  threadId?: string
  draftItemId?: string
  status: 'held' | 'sent' | 'cancelled' | 'refused' | 'failed'
  reason?: string
  subject: string
  from: string
  to: string
  text: string
  sendAfter?: string | null
  sentAt?: string | null
}

// A conversation's summary: the text, how far it reads, and whether a
// fresher one is being written.
export interface ThreadSummary {
  summary: string
  throughMailId: string
  messageCount: number
  createdAt: string
  stale: boolean
  pending: boolean
}

// subscribe follows a GraphQL subscription over the websocket the API
// serves on the same path, and calls back with each result. The returned
// function stops it. The socket speaks the same small protocol the server
// does: connection_init with the CSRF token, start with the document, data
// per result, ka to keep alive, stop to end.
//
// A socket that drops — a laptop lid, a phone in a pocket, a server
// restarted — comes back on its own, a little later each time, and at
// once when the network or the tab returns. Before each start, the first
// included, `beforeStart` runs and is waited for: a chance to read what
// was missed while away, so that what the subscription then replays
// lands on a fresh picture. The subscription ends for good only when the
// server says so — an error for the document, or complete — or when the
// returned function is called.
export interface SubscribeOptions {
  beforeStart?: (reconnecting: boolean) => Promise<void> | void
}

// A socket that says nothing for this long — the server says "ka" every
// second — is dead, whatever the browser thinks, and is replaced.
const SUBSCRIBE_SILENCE = 15000

export function subscribe<T>(
  query: string,
  variables: Record<string, unknown>,
  onData: (data: T) => void,
  onEnd?: (error?: Error) => void,
  options?: SubscribeOptions,
): () => void {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const address = `${protocol}//${window.location.host}/api/v1/graphql`
  let ended = false
  let socket: WebSocket | null = null
  let retry: number | undefined
  let silence: number | undefined
  let attempts = 0
  let connections = 0
  let started = ''
  const end = (error?: Error) => {
    if (ended) {
      return
    }
    ended = true
    window.removeEventListener('online', wake)
    document.removeEventListener('visibilitychange', wake)
    window.clearTimeout(retry)
    window.clearTimeout(silence)
    onEnd?.(error)
  }
  const csrf = () => {
    const match = document.cookie.match(/(?:^|; )csrftoken=([^;]*)/)
    return match ? decodeURIComponent(match[1]) : ''
  }
  const connect = () => {
    if (ended) {
      return
    }
    retry = undefined
    const id = String(Date.now()) + Math.random().toString(36).slice(2)
    const current = new WebSocket(address)
    socket = current
    connections += 1
    const reconnecting = connections > 1
    const heard = () => {
      window.clearTimeout(silence)
      silence = window.setTimeout(() => {
        if (socket === current) current.close()
      }, SUBSCRIBE_SILENCE)
    }
    current.onopen = () => {
      heard()
      current.send(
        JSON.stringify({
          type: 'connection_init',
          payload: { 'X-CSRFToken': csrf(), ...locationHeaders(), ...authorization() },
        }),
      )
    }
    current.onmessage = async (event) => {
      heard()
      let message: {
        id?: string
        type?: string
        payload?: { data?: T; errors?: { message: string }[]; message?: string }
      }
      try {
        message = JSON.parse(String(event.data))
      } catch {
        return
      }
      switch (message.type) {
        case 'connection_ack':
          attempts = 0
          try {
            await options?.beforeStart?.(reconnecting)
          } catch {
            // What could not be read now is read when the next event
            // asks for it; the subscription starts regardless.
          }
          if (ended || socket !== current || current.readyState !== WebSocket.OPEN) return
          started = id
          current.send(JSON.stringify({ id, type: 'start', payload: { query, variables } }))
          break
        case 'data':
          // Nothing reaches a subscriber that has been stopped. Closing a
          // socket does not unqueue the frames the browser has already
          // taken off it, so an event could still be handed to a caller
          // that had torn its subscription down -- which in the agent
          // drawer meant the last tool line of the conversation somebody
          // had just left appearing at the top of the one they had just
          // opened, as though it had happened there.
          if (ended || socket !== current) {
            return
          }
          if (message.payload?.errors && message.payload.errors.length > 0) {
            end(new APIError(message.payload.errors.map((error) => error.message).join('; ')))
            current.close()
            return
          }
          if (message.payload?.data) {
            onData(message.payload.data)
          }
          break
        case 'error':
          // The document itself was refused: no socket will change that.
          end(new APIError(message.payload?.message ?? translateNow('api.subscriptionRefused')))
          current.close()
          break
        case 'complete':
          end()
          current.close()
          break
        default:
          break
      }
    }
    current.onerror = () => {
      // The close that follows says what to do.
    }
    current.onclose = () => {
      window.clearTimeout(silence)
      if (ended || socket !== current) return
      socket = null
      attempts += 1
      const delay = Math.min(30000, 1000 * 2 ** Math.min(attempts - 1, 5)) + Math.random() * 500
      retry = window.setTimeout(connect, delay)
    }
  }
  // Back on the network, or back to the tab: no reason to keep waiting.
  const wake = () => {
    if (ended || socket || retry === undefined) return
    if (document.visibilityState === 'hidden') return
    window.clearTimeout(retry)
    connect()
  }
  window.addEventListener('online', wake)
  document.addEventListener('visibilitychange', wake)
  connect()
  return () => {
    const current = socket
    socket = null
    if (current && current.readyState === WebSocket.OPEN) {
      current.send(JSON.stringify({ id: started, type: 'stop' }))
    }
    current?.close()
    end()
  }
}

// A page pointing the agent at a thread. The drawer listens; when it is
// there it opens with a chip for the thread and says so by marking the
// event handled, and the caller sends the person to the agent page
// otherwise.
export const AGENT_ASK_EVENT = 'teanode:agent-ask'

export interface AgentReference {
  itemId?: string
  threadId?: string
  subject?: string
  from?: string
  // A page of the agent's memory rather than a message.
  path?: string
  name?: string
  // One of the agent's finance transactions, with what its chip shows. The
  // server fills those in again from the stored row.
  financeTransactionId?: string
  postedOn?: string
  amount?: string
  currencyCode?: string
  merchantName?: string
  description?: string
  // One of the person's recordings, with the title its chip shows. The
  // server fills the title in again from the stored row.
  recordingId?: string
  recordingTitle?: string
  // One of the person's photos, with the title its chip shows: the place and
  // the date, or the file name. The server fills the title in again from the
  // stored row.
  photoId?: string
  photoTitle?: string
  // A card of the feed the person pressed Discuss on, with its headline for
  // the chip. The server reads the card again from the stored row.
  feedItemId?: string
  feedItemTitle?: string
  // A message of the conversation the turn answers: its id when the
  // drawer has one, whose it was, and what it said. The server reads the
  // words again from the stored message.
  agentMessageId?: string
  quotedRole?: 'user' | 'assistant'
  quotedText?: string
}

export interface AgentAskDetail {
  reference: AgentReference
  handled: boolean
}

export function askAgentAbout(reference: AgentReference): boolean {
  const detail: AgentAskDetail = { reference, handled: false }
  window.dispatchEvent(new CustomEvent<AgentAskDetail>(AGENT_ASK_EVENT, { detail }))
  return detail.handled
}

// A page asking the drawer to open a conversation: a run's transcript from
// the agent page, or an idea or a goal started with its first message sent.
// Handled the same way as a reference.
export const AGENT_OPEN_EVENT = 'teanode:agent-open'

export interface AgentOpenDetail {
  conversationId: string
  // draft is put in the reply box, unsent unless shouldSendDraft says so.
  draft?: string
  // shouldSendDraft sends the draft once the conversation is open, the way
  // the send button does; if that fails, it stays in the box.
  shouldSendDraft?: boolean
  handled: boolean
}

export function openAgentConversation(conversationId: string, draft?: string): boolean {
  const detail: AgentOpenDetail = { conversationId, draft, handled: false }
  window.dispatchEvent(new CustomEvent<AgentOpenDetail>(AGENT_OPEN_EVENT, { detail }))
  return detail.handled
}

// openAgentDrawer opens the drawer on the conversation it shows, the way
// its own button does, for a page that offers to talk to the agent.
export function openAgentDrawer(): boolean {
  return openAgentConversation('')
}

// sendToAgentConversation opens a conversation in the drawer and sends a
// message there as the person's own, so the turn is running when it opens.
// An empty message (an idea that started a goal has none) only opens the
// conversation: nothing is sent into it.
export function sendToAgentConversation(conversationId: string, message: string): boolean {
  if (message.trim() === '') return openAgentConversation(conversationId)
  const detail: AgentOpenDetail = { conversationId, draft: message, shouldSendDraft: true, handled: false }
  window.dispatchEvent(new CustomEvent<AgentOpenDetail>(AGENT_OPEN_EVENT, { detail }))
  return detail.handled
}

// A page asking the drawer to start a new conversation and open it, the
// same as the drawer's own new chat. onStarted is told the conversation's
// identifier once it exists, so the page can list it.
export const AGENT_NEW_EVENT = 'teanode:agent-new'

export interface AgentNewDetail {
  onStarted?: (conversationId: string) => void
  handled: boolean
}

export function startAgentConversation(onStarted?: (conversationId: string) => void): boolean {
  const detail: AgentNewDetail = { onStarted, handled: false }
  window.dispatchEvent(new CustomEvent<AgentNewDetail>(AGENT_NEW_EVENT, { detail }))
  return detail.handled
}

// isNotFound says whether a call failed because what it named is not there
// any more, such as a conversation deleted since the page was drawn.
export function isNotFound(caught: unknown): boolean {
  return caught instanceof APIError && /\b(api|db): not found\b/.test(caught.message)
}

// failureText is what to tell a person about a call that failed: the server's
// own words when it answered and refused, since they say why, and otherwise
// the sentence the caller wrote for a call that did not get through, which
// says what to do next. A browser's "Failed to fetch" says neither.
export function failureText(caught: unknown, fallback: string): string {
  return caught instanceof APIError && caught.message ? caught.message : fallback
}

// The agent changed mail — filed, flagged, drafted, sent, a rule or a
// folder made — and the pages showing mail read again. Announced by the
// drawer after such a tool answers; listened for by the mailbox.
export const MAIL_CHANGED_EVENT = 'teanode:mail-changed'

export function announceMailChanged() {
  window.dispatchEvent(new Event(MAIL_CHANGED_EVENT))
}

// What a page has open, told to the agent with every turn as "this". A
// page that shows something the address does not name — the mailing list
// on the subscriptions page — says so here; the drawer reads the address
// for the rest.
export interface AgentViewing {
  page?: string
  itemId?: string
  threadId?: string
  subject?: string
  mailboxId?: string
  mailboxName?: string
  folderId?: string
  folderName?: string
  listKey?: string
  listName?: string
}

export const VIEWING_EVENT = 'teanode:viewing'
let viewingNow: AgentViewing | null = null

export function setAgentViewing(viewing: AgentViewing | null) {
  viewingNow = viewing
  window.dispatchEvent(new Event(VIEWING_EVENT))
}

export function agentViewing(): AgentViewing | null {
  return viewingNow
}
