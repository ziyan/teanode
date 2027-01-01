# Project structure

Start with [local development](local-development.md) for a build or
[AGENTS.md](../../AGENTS.md) to follow a message through the server.

## Layout

    cmd/teanode-server/     the server's entry point
    cmd/teanode/            the client's entry point
    internal/               all real code, including both programs' subcommands
    web/                    dashboard source, built into internal/frontend/static
    deploy/                 docker compose files and the image's Dockerfile
    docs/                   see docs/decisions/20260818-documentation-layout.md
    vendor/                 vendored dependencies, committed

## Packages

Each row names one Go package by its directory from the repository root.
When you add, move or remove a package, update its row and run
`go test ./internal -run TestProjectStructure`. Include test-only packages.
Fixtures, standalone scripts and third-party dependencies have no row.

### Programs and server startup

| Package | Purpose |
| --- | --- |
| `cmd/teanode` | Starts the command-line client. |
| `cmd/teanode-server` | Starts the mail server and its administration commands. |
| `internal` | Tests package dependencies and the package list on this page. |
| `internal/cmd` | Implements client commands, profiles, sign-in and terminal output. |
| `internal/cmd/access` | Manages groups, membership and roles. |
| `internal/cmd/agent` | Assembles agent commands and manages settings, sources and administration. |
| `internal/cmd/agent/chat` | Handles conversations, messages, runs, ideas and voice. |
| `internal/cmd/agent/feed` | Manages feed cards, alerts, follows and waiting items. |
| `internal/cmd/agent/integrations` | Connects tools, skills, providers, browser tabs and phones. |
| `internal/cmd/agent/knowledge` | Manages knowledge sources, their types and document search. |
| `internal/cmd/agent/memory` | Manages graph pages, shares, recall, evaluation and dreams. |
| `internal/cmd/alias` | Manages mail routing aliases. |
| `internal/cmd/api` | Inspects and calls operations on the server API. |
| `internal/cmd/app` | Lists and disconnects authorized applications. |
| `internal/cmd/audit` | Lists administrative audit events. |
| `internal/cmd/auth` | Signs in to servers and manages saved profiles. |
| `internal/cmd/calendar` | Lists and edits calendars and events. |
| `internal/cmd/circle` | Manages circles, members and invitations. |
| `internal/cmd/cmdtest` | Captures output and runs commands against test servers. |
| `internal/cmd/computer` | Attaches computers and runs background and terminal commands. |
| `internal/cmd/contact` | Manages contacts and address books. |
| `internal/cmd/credential` | Manages credentials for sending mail. |
| `internal/cmd/delivery` | Inspects mail deliveries and the delivery queue. |
| `internal/cmd/dkim` | Manages domain signing keys and displays their DNS records. |
| `internal/cmd/domain` | Manages mail domains and their DNS records. |
| `internal/cmd/finance` | Manages financial accounts, transactions and budgets. |
| `internal/cmd/health` | Reads and manages health records. |
| `internal/cmd/hook` | Installs and runs coding session hooks. |
| `internal/cmd/instance` | Inspects and controls the running server through its API. |
| `internal/cmd/journal` | Reads and manages journal entries. |
| `internal/cmd/layout` | Manages and renders layouts for mail templates. |
| `internal/cmd/link` | Shows previews of web links. |
| `internal/cmd/location` | Manages places, trips and location sharing. |
| `internal/cmd/mail` | Lists, inspects and sends mail. |
| `internal/cmd/mailbox` | Manages mailbox messages, folders, rules and subscriptions. |
| `internal/cmd/note` | Lists and edits notes in a mailbox. |
| `internal/cmd/passkey` | Lists and manages registered passkeys. |
| `internal/cmd/passwords` | Manages the encrypted password vault. |
| `internal/cmd/photo` | Manages photos, videos and albums. |
| `internal/cmd/recording` | Manages recordings and transcripts. |
| `internal/cmd/reminder` | Lists and updates reminders. |
| `internal/cmd/report` | Lists and inspects aggregate DMARC reports. |
| `internal/cmd/search` | Searches across the records a person can read. |
| `internal/cmd/server` | Runs the server and the commands that administer its database directly. |
| `internal/cmd/services` | Manages the services offered by a server. |
| `internal/cmd/session` | Lists and revokes dashboard sessions. |
| `internal/cmd/settings` | Inspects and updates server settings. |
| `internal/cmd/sharing` | Lists and declines shares. |
| `internal/cmd/shopping` | Manages shopping lists, items and receipt matches. |
| `internal/cmd/sync` | Sets up device sync and manages collection credentials. |
| `internal/cmd/team` | Coordinates coding sessions and their projects. |
| `internal/cmd/template` | Manages and renders mail templates. |
| `internal/cmd/terminal` | Attaches the current terminal to the agent. |
| `internal/cmd/token` | Manages access tokens. |
| `internal/cmd/upgrade` | Checks for releases and upgrades the running server. |
| `internal/cmd/user` | Manages accounts, preferences and avatars. |
| `internal/cmd/version` | Reports the version of either command line program. |
| `internal/client` | Calls the server's GraphQL API and reads its schema for the command line. |
| `internal/localserver` | Reads local configuration and domains for console sign-in, offline DKIM output and hook installation. |
| `internal/bootstrap` | Reads the environment needed to reach the database and initialize a server. |
| `internal/config` | Defines settings, validates changes and publishes configuration snapshots. |
| `internal/configstore` | Opens the local database and loads and saves the server configuration in PostgreSQL. |
| `internal/access` | Resolves permissions, provisions accounts and handles sign-in and recovery. |
| `internal/sso` | Signs people in through an OpenID Connect identity provider. |
| `internal/version` | Reports the running program's version and commit. |
| `internal/upgrade` | Checks for newer server releases and applies upgrades. |
| `internal/appupdate` | Reports the latest mobile app version on each distribution channel. |

### HTTP and the dashboard

| Package | Purpose |
| --- | --- |
| `internal/web` | Runs the HTTP server, routes requests and applies middleware. |
| `internal/frontend` | Serves the dashboard embedded in the binary. |
| `internal/api` | Defines the errors and request handling shared by API versions. |
| `internal/api/v1api` | Mounts the versioned endpoints under /api/v1. |
| `internal/api/v1api/apigraph` | Assembles the schema and routes, executes requests and subscriptions, and shares permission and transaction checks. |
| `internal/api/v1api/apigraph/accounts` | Resolves users, pictures, groups, roles, audit events and delivery credentials. |
| `internal/api/v1api/apigraph/assistant` | Resolves personal agent settings, administration, billed usage, provider sign-in, model entries, replies and pictures. |
| `internal/api/v1api/apigraph/calendar` | Resolves calendars, events and invitations. |
| `internal/api/v1api/apigraph/chat` | Resolves chats, messages and calls. |
| `internal/api/v1api/apigraph/computers` | Resolves computers, tabs, phones, coding sessions and teams. |
| `internal/api/v1api/apigraph/connections` | Resolves connected servers, tool reach, skills, skill sharing and MCP requests. |
| `internal/api/v1api/apigraph/contacts` | Resolves address books, circles, person cards and sharing. |
| `internal/api/v1api/apigraph/feed` | Resolves feed cards, alerts, goals, ideas and background work. |
| `internal/api/v1api/apigraph/finance` | Resolves accounts, transactions, budgets, assets, tax documents and finance sharing. |
| `internal/api/v1api/apigraph/health` | Resolves health readings, summaries, settings and sharing. |
| `internal/api/v1api/apigraph/identity` | Resolves sign-in, delegation, credentials, consent and device setup. |
| `internal/api/v1api/apigraph/journal` | Resolves journal entries and settings. |
| `internal/api/v1api/apigraph/linkpreview` | Resolves conversation link previews and serves their cached pictures. |
| `internal/api/v1api/apigraph/location` | Resolves positions, places, visits, travel and location sharing. |
| `internal/api/v1api/apigraph/mail` | Resolves messages, their content and open tracking. |
| `internal/api/v1api/apigraph/mailbox` | Resolves mailboxes, folders, drafts, messages, rules and subscriptions. |
| `internal/api/v1api/apigraph/memory` | Resolves graph pages, memory, dreams, evaluations and page sharing. |
| `internal/api/v1api/apigraph/organizer` | Resolves notes, reminders and shopping lists. |
| `internal/api/v1api/apigraph/passwords` | Handles vault items and sharing. Limits unlock attempts, listings and changes. |
| `internal/api/v1api/apigraph/photos` | Resolves photo libraries, albums, faces and media. |
| `internal/api/v1api/apigraph/recordings` | Resolves recordings, playback, transcripts and sharing. |
| `internal/api/v1api/apigraph/routing` | Resolves domains, aliases, sending, deliveries, reports, spam training, layouts and templates. |
| `internal/api/v1api/apigraph/search` | Searches the services a person can use and returns matches grouped by area. |
| `internal/api/v1api/apigraph/sources` | Resolves knowledge sources, collections, source types, secrets and indexed documents. |
| `internal/api/v1api/apigraph/system` | Resolves server status, services, settings, storage and upgrades. |
| `internal/api/v1api/apigraph/turns` | Resolves agent conversations, oversight, runs, attachments, presence and voice. |
| `internal/api/v1api/contracts` | Defines the arguments and results shared by GraphQL areas. |
| `internal/api/v1api/graphaccess` | Shares permission checks, error translation and helpers used by several resolver packages. |
| `internal/api/v1api/graphtest` | Builds test servers, accounts and shared fixtures for endpoint tests. |
| `internal/api/v1api/tabsocket` | Writes messages to the browser extension and dashboard viewers. |
| `internal/api/v1api/voicesocket` | Serializes voice and recording events on a socket. |
| `internal/api/v1api/apimail` | Serves stored messages and attachments in their original form. |
| `internal/api/v1api/apimedia` | Stores and serves images used in mail templates. |
| `internal/api/v1api/apioauth` | Publishes OAuth discovery information for clients seeking access. |
| `internal/api/v1api/apipush` | Relays requests for mobile push notifications. |
| `internal/api/v1api/apisend` | Accepts authenticated requests to send templated mail. |
| `internal/api/v1api/apisso` | Starts browser sign-in and handles the identity provider's callback. |

### Records and storage

| Package | Purpose |
| --- | --- |
| `internal/models` | Defines records shared by the database, API and mail server. |
| `internal/models/calendarfile` | Encodes calendar data with the fields a reader may see. |
| `internal/models/finance` | Shares financial records, amounts, exchange rates and provider rules across packages. |
| `internal/models/privateturn` | Identifies private conversation turns from the tools they used. |
| `internal/db` | Queries PostgreSQL and commits changes, audits and queued work together. |
| `internal/db/dbtest` | Gives each database test a separate database from a migrated template. |
| `internal/db/migrations` | Embeds, pairs and orders forward and reverse SQL migrations. |
| `internal/storage` | Reads and writes blobs on disk or in S3. |
| `internal/operatorjobs` | Checks model prices against provider bills, samples storage and warns server operators. |
| `internal/storageusage` | Measures database and blob usage and estimates when a disk will fill. |

### Mail and calendars

| Package | Purpose |
| --- | --- |
| `internal/mx` | Accepts SMTP mail, checks sender authentication and routes, stores or relays messages. |
| `internal/mailer` | Renders localized templates and submits outgoing messages to the mail server. |
| `internal/mailbox` | Applies authorized mailbox and folder changes. |
| `internal/imap` | Serves mailboxes and reports folder changes to connected mail programs. |
| `internal/dns` | Checks the records published for configured mail domains and reports omissions. |
| `internal/bimi` | Retrieves the logo a sending domain publishes for its mail. |
| `internal/spamfilter` | Defines the spam scoring interface and connects to SpamAssassin. |
| `internal/strainer` | Scores mail locally using message signals, block lists, training and rules. |
| `internal/addressbook` | Checks access and applies contact edits and deletions in a transaction. |
| `internal/contacts` | Parses and writes vCards and computes their ETags. |
| `internal/calendar` | Parses iCalendar events, expands recurrences and handles time zones. |
| `internal/calendar/commands` | Checks access and applies calendar and event changes. |
| `internal/dav` | Serves address books over CardDAV and calendars over CalDAV. |
| `internal/scheduling` | Processes incoming meeting invitations and sends responses by mail. |
| `internal/notes` | Parses and writes the format used to synchronize notes through a mailbox. |

### Shared services and personal data

| Package | Purpose |
| --- | --- |
| `internal/chat` | Delivers chat events across instances and decides which agents should answer. |
| `internal/call` | Routes audio and video between participants in a chat call. |
| `internal/push` | Delivers notifications to mobile devices. |
| `internal/voice` | Streams speech between a person and their agent. |
| `internal/voicemessage` | Converts a voice message to playable audio and measures its waveform. |
| `internal/recording` | Stores recordings, transcripts and related evidence separately from chat commands. |
| `internal/recordingjobs` | Transcribes recordings, curates speakers and prepares summaries and knowledge for the agent. |
| `internal/linkpreview` | Reads page metadata and prepares the image for a link card. |
| `internal/avatar` | Crops uploaded profile pictures and removes metadata. |
| `internal/picture` | Decodes, orients, resizes and encodes images. |
| `internal/photo` | Stores, processes and organizes photos and videos. |
| `internal/faces` | Runs face detection and compares face vectors to group pictures by person. |
| `internal/place` | Finds the nearest city to a photo from local data. |
| `internal/travel` | Infers how a person traveled between visits. |
| `internal/travel/rebuild` | Reconstructs and saves trips from stored visits and positions. |
| `internal/health` | Formats health readings for people and agents. |
| `internal/journal` | Assembles the events and entries of a person's day. |
| `internal/journaljobs` | Refreshes journal days, asks evening questions, writes narratives and records location days. |
| `internal/finance` | Talks to financial data providers and downloads exchange rates. |
| `internal/finance/ofx` | Reads bank and card statements in OFX, QFX and QBO files. |
| `internal/finance/rates` | Updates stored exchange rates and converts amounts between currencies. |
| `internal/financejobs` | Syncs bank accounts, categorizes spending and processes statements, receipts and tax documents. |
| `internal/ingest` | Reads knowledge sources, files documents and chunks, and resumes each source from its saved cursor. |
| `internal/budget` | Projects spending, income and savings and records candidates for budget alerts. |
| `internal/passwords` | Implements the shared password vault format, passkeys, one-time codes and imports. |
| `internal/search` | Searches across the records a person may read. |
| `internal/recordlink` | Reads the records linked to a memory page. |

### Agent and integrations

| Package | Purpose |
| --- | --- |
| `internal/agent` | Runs the job queue, conversation turns, memory work and mail automation. |
| `internal/agent/feedback` | Records corrections for later agent work. |
| `internal/agent/indexed` | Searches and reads documents and passages from indexed sources. |
| `internal/agent/reading` | Measures how much indexed material the agent has read. |
| `internal/decide` | Chooses from a fixed set of answers to a question. |
| `internal/llm` | Selects models and handles provider requests, streaming, tool calls and structured replies. |
| `internal/sources` | Interprets source definitions that tell the agent how to read external material. |
| `internal/skills` | Verifies signed skills and runs the tools they declare. |
| `internal/memoryjobs` | Files facts from conversations and runs nightly reading, record linking and memory maintenance. |
| `internal/mcp` | Discovers and calls tools on connected Model Context Protocol servers. |
| `internal/mcpserve` | Exposes TeaNode tools to Model Context Protocol clients. |
| `internal/computer` | Connects a person's computer to the server and executes requests there. |
| `internal/codingteam` | Coordinates projects and coding sessions across computers. |
| `internal/browser` | Drives an isolated Chrome session through the DevTools protocol. |

### Agent tools

| Package | Purpose |
| --- | --- |
| `internal/agent/tools` | Defines tool schemas, registration, permissions and execution. |
| `internal/agent/tools/account` | Manages the person's profile, tokens, sessions and app passwords. |
| `internal/agent/tools/agentprofile` | Changes the agent's name, language and instructions. |
| `internal/agent/tools/all` | Registers the complete catalog by importing the tool packages. |
| `internal/agent/tools/artifact` | Creates material the person can open alongside the conversation. |
| `internal/agent/tools/askuser` | Asks the person a question and waits for an answer. |
| `internal/agent/tools/browser` | Opens, reads and interacts with pages in the agent's browser. |
| `internal/agent/tools/calendar` | Looks up and changes calendars and events. |
| `internal/agent/tools/circle` | Manages circles, membership and invitations. |
| `internal/agent/tools/coding` | Assigns work to a coding agent on a connected computer. |
| `internal/agent/tools/computer` | Runs commands and works with files on a connected computer. |
| `internal/agent/tools/connected` | Lists and connects external tool servers. |
| `internal/agent/tools/contact` | Reads and updates address book entries. |
| `internal/agent/tools/conversation` | Finds earlier conversations and reads their messages. |
| `internal/agent/tools/datetime` | Interprets dates and calculates times, durations and time zone conversions. |
| `internal/agent/tools/domain` | Administers mail domains, aliases and delivery settings. |
| `internal/agent/tools/feed` | Posts and manages cards in the person's feed. |
| `internal/agent/tools/finance` | Reads and manages financial accounts and transactions. |
| `internal/agent/tools/folder` | Lists and manages mailbox folders. |
| `internal/agent/tools/goal` | Reports progress toward a conversation's standing goal. |
| `internal/agent/tools/health` | Reads the person's health data. |
| `internal/agent/tools/idea` | Keeps track of ideas the agent can suggest to the person. |
| `internal/agent/tools/journal` | Reads and updates journal entries. |
| `internal/agent/tools/knowledge` | Manages sources and reads the material indexed from them. |
| `internal/agent/tools/location` | Looks up places, visits and shared positions. |
| `internal/agent/tools/mailact` | Marks messages, moves them to folders and handles junk and trash. |
| `internal/agent/tools/mailaudit` | Searches the mail audit and inspects message delivery. |
| `internal/agent/tools/mailbox` | Shares mailbox, folder and message lookups across mail tools. |
| `internal/agent/tools/mailboxsettings` | Changes a mailbox name or signature. |
| `internal/agent/tools/mailcomposehelp` | Prepares reply text without saving a draft. |
| `internal/agent/tools/maildraft` | Writes and discards drafts for the person. |
| `internal/agent/tools/mailread` | Reads a message or mail thread as text. |
| `internal/agent/tools/mailsearch` | Finds mail by text, meaning or the agent's decisions. |
| `internal/agent/tools/mailsend` | Sends a draft with the person's authorization. |
| `internal/agent/tools/memory` | Reads and updates memory pages, facts and links. |
| `internal/agent/tools/memorycheck` | Asks the person to verify remembered facts and records corrections. |
| `internal/agent/tools/note` | Reads and updates notes. |
| `internal/agent/tools/openpage` | Opens a dashboard page for the person in the current conversation. |
| `internal/agent/tools/operator` | Shares API calls and domain lookups across administration tools. |
| `internal/agent/tools/passwords` | Works with the password vault under the person's permissions. |
| `internal/agent/tools/people` | Manages accounts, groups, roles and access. |
| `internal/agent/tools/phone` | Lists phones and manages and tests their notifications. |
| `internal/agent/tools/photo` | Finds and manages pictures, videos and albums. |
| `internal/agent/tools/recording` | Imports, reads and shares recordings and their transcripts. |
| `internal/agent/tools/reminder` | Lists and changes reminders. |
| `internal/agent/tools/replyqueue` | Reviews and manages replies awaiting delivery. |
| `internal/agent/tools/resultmore` | Reads the next part of a long tool result. |
| `internal/agent/tools/rule` | Lists and edits mailbox rules. |
| `internal/agent/tools/searcheverything` | Searches the person's records across features in one call. |
| `internal/agent/tools/server` | Reads server status and administers settings. |
| `internal/agent/tools/share` | Attaches a file to the conversation for the person to open. |
| `internal/agent/tools/shopping` | Reads and updates shopping lists. |
| `internal/agent/tools/subscription` | Manages mailing list subscriptions for a mailbox. |
| `internal/agent/tools/team` | Coordinates coding sessions and tracks their progress. |
| `internal/agent/tools/todo` | Keeps a task list for the current conversation. |
| `internal/agent/tools/toolsearch` | Loads additional tool definitions on demand. |
| `internal/agent/tools/webfetch` | Fetches a page as text through the server or a connected computer. |
| `internal/agent/tools/websearch` | Queries the configured web search service. |

### Protocols and utilities

| Package | Purpose |
| --- | --- |
| `internal/util/aggregate` | Describes filters, sorting and facets for list queries. |
| `internal/util/arc` | Validates and signs Authenticated Received Chain headers. |
| `internal/util/atomicfile` | Replaces a file atomically through a temporary file and a rename. |
| `internal/util/authres` | Parses and formats Authentication-Results headers. |
| `internal/util/autoacme` | Obtains and renews TLS certificates through ACME. |
| `internal/util/bufferpool` | Reuses byte buffers across operations. |
| `internal/util/buildinfo` | Holds the version and commit supplied by the linker. |
| `internal/util/ceremony` | Keeps challenge state between the steps of an authentication exchange. |
| `internal/util/clamav` | Sends content to ClamAV for virus scanning. |
| `internal/util/commentparse` | Collects Go source comments for use at runtime. |
| `internal/util/connctx` | Sets connection deadlines and responds to context cancellation. |
| `internal/util/debugutil` | Serves debugging and profiling endpoints. |
| `internal/util/deferutil` | Recovers and logs panics in goroutines. |
| `internal/util/dkim` | Signs messages and verifies DKIM signatures. |
| `internal/util/dmarc` | Evaluates DMARC policy and reads aggregate reports. |
| `internal/util/dropper` | Checks connecting addresses against the IP drop list. |
| `internal/util/dropper/trie` | Indexes network prefixes for address lookups. |
| `internal/util/dsn` | Builds delivery status notifications. |
| `internal/util/emoji` | Detects emoji-only text and splits it into individual emoji. |
| `internal/util/errorprefix` | Marks internal errors and removes package names from text shown to people. |
| `internal/util/geoip` | Looks up IP locations in a local MaxMind database. |
| `internal/util/graphapi` | Builds a GraphQL schema from Go types. |
| `internal/util/health` | Defines health data types, their display names and how daily readings combine. |
| `internal/util/linkclean` | Removes tracking parameters and shortens links for display. |
| `internal/util/mailparse` | Parses messages, decodes headers and normalizes addresses. |
| `internal/util/periodic` | Runs a handler at regular intervals. |
| `internal/util/qrcode` | Renders text as a QR code. |
| `internal/util/ratelimit` | Limits requests with a token bucket. |
| `internal/util/resolver` | Caches DNS lookups. |
| `internal/util/safefetch` | Checks destinations and redirects when fetching untrusted URLs. |
| `internal/util/secretbox` | Seals and opens stored secrets. |
| `internal/util/security` | Generates identifiers and handles credentials and signatures. |
| `internal/util/signingkey` | Loads the public keys shipped with the program. |
| `internal/util/smtpc` | Sends mail over SMTP. |
| `internal/util/smtpd` | Handles incoming SMTP sessions, authentication and STARTTLS. |
| `internal/util/spamc` | Sends messages to SpamAssassin for scoring. |
| `internal/util/spf` | Checks senders against published SPF policies. |
| `internal/util/templating` | Renders templates with inherited layouts. |
| `internal/util/testmail` | Builds synthetic messages and keys for tests. |

## Dependency direction

The client reaches the server through `internal/client`. The server wires services
together in `internal/cmd/server`. Handlers and tools call those services, which
use the database and blob store. Shared record types and protocol helpers stay
below the services that use them.

For a GraphQL operation, start in the area under `internal/api/v1api/apigraph`.
The parent supplies callbacks when an operation needs another area. Area
implementations import neither the parent nor one another. Shared arguments
and results live in `contracts`, and shared checks live in `graphaccess` or
in the parent when they need the assembled graph.

[TestImportDirections](../../internal/imports_test.go) lists the permitted imports
for each package family it checks. See [package boundaries](../../CONTRIBUTING.md#package-boundaries)
for how to choose an owner for a change.
