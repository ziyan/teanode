# Devices: a computer and a browser tab

Two things a person can attach to their agent, and the headless browser the
operator can run instead of the second one.

`internal/computer/`, `internal/agent/device.go`, `computer.go`, `tab.go`,
`internal/browser/`, `web/extension/`,
`internal/api/v1api/apigraph/agent_computer.go`, `agent_tab.go`.

## The shape both share

A device holds a websocket open to the server and waits. The server sends
`act` with a number and an action; the device answers `result` with the same
number. Requests in flight are kept in a map, each with its own channel; an
answer, a timeout, or the device going away closes exactly one of them. Sixty
seconds is the default wait, and every error names the device: "the computer
work-laptop did not answer within 2m0s".

A device is attached per person, not per conversation. Attaching a second
computer of the same name replaces the first, and whoever was waiting on it is
told it was detached rather than given the new one's answer.

The numbers are counted once for the whole server, not per connection, so a
device that reconnects never reuses one. The extension answers on the socket a
request came on, or not at all; an answer sent late on a newer connection would
otherwise have been taken for the answer to that connection's own request with
the same number.

Every answer from a device is marked untrusted. It is data the model read, never
words the person said.

## The computer

`teanode computer start` runs a small program on the person's own machine. It
signs in with their own token, not the server's, and the command refuses the
local profile for exactly that reason.

It offers two actions. `shell` runs a command and returns both streams, an exit
code, and whether either was cut. What is kept of a stream is its first 64 KiB
and its last 192 KiB, with a line saying how much was left out between them. `filesystem` reads, writes, appends, edits by
exact text, lists, says what one file is, copies, moves, deletes, makes
directories, globs for files, and greps.

Two of its actions carry whole files rather than text, in either direction, and
neither passes the bytes through the model. `fetch` sends a file to the server,
which is how `share_file` hands the person something off their own machine.
`put` writes a file of the conversation onto the machine: the model names an
attachment and a path, the server reads the bytes out of storage and sends them
across. That is what makes a document nobody here can parse useful — a PDF or a
spreadsheet lands under the person's home, `shell` runs whatever they have that
reads it, and `share_file` brings the answer back.

It can also be where an OAuth authorization comes back to, for a connected
server whose service sends one only to a loopback address. Asked with
`authorization_forward`, it listens on the loopback interface, gives out a
`localhost` address, and sends the browser that comes back on to the dashboard
address the server named, carrying only the authorization's own parameters. The listener outlives the request and the
connection, so a network that drops while the person signs in loses nothing,
and closes after the redirect or fifteen minutes; four wait at most.

Bounds it applies itself:

| | |
| --- | --- |
| command timeout | 120s, 600s at most |
| output an answer carries per stream | 256 KiB, the first 64 and the last 192; the rest is read by id and offset |
| largest file read | 4 MiB |
| largest file fetched whole | 32 MiB |

There is no bound on how many requests, sessions or background commands run
at once: every one is answered, and the person's machine decides how much it
can take.

A command that is killed is killed as a process group, so a shell that
spawned a server does not leave it holding the pipes.

**There is no directory it is confined to.** `~` and a relative path are
resolved against the person's home because that is convenient, and an absolute
path anywhere on the machine is honoured. It is their machine, and the agent is
them on it.

### What asks first

The guard is a card, not a boundary. Before a command is sent, it is read as
text and classified. Grave shapes — removing the root or a home directory,
formatting or writing over a disk, a fork bomb — ask with the reason spelled
out. So do commands that remove or move files, run as another user, change
permissions or ownership, stop processes, turn the machine off, install or
remove software, push or rewrite a git history, pipe a download into a shell,
reach another machine, change what runs on its own, remove or stop containers,
write over storage, change the disks, change accounts, redirect into a whole
path, or change the system's settings. Anything else runs.

For the filesystem, reading and searching are silent, deleting and moving always
ask, and writing — `write`, `append`, `edit`, `put` — asks when the path is one
of the shapes that change what runs
or who may get in: shell startup files, `.ssh`, `.gnupg`, autostart and service
directories, `/etc`, git hooks, the password files.

Any run reaches the computer, with or without the person there: a goal's
turn, a night. What stands between such a run and the machine is not a
card, which cannot be shown to an empty room, but the refusal a call gets when
it needs the person's word: anything the rule above classifies as asking is
refused with nobody present, and the run is told to say what it would have
done, unless the person allowed that kind of action for when they are not
there (speaking for them, money, what cannot be undone, giving access, or the
tools on their own list; never the operator's list, and never in a run that
reads mail from strangers).
`docs/decisions/20261007-the-person-chooses-what-the-agent-does-alone.md` says
how. A run that has a conversation to wake may leave a command running in the
background and is woken there when it ends; a run that is a transcript of its
own, such as a night's, runs commands in the foreground.
`docs/decisions/20261006-the-agent-uses-the-persons-devices-whoever-is-present.md`
says why.

**The rule is the server's alone.** The program runs what it is sent. An
attached computer trusts its server the way a terminal trusts the person at it.

### Background commands

A command still running when its call's wait runs out is not killed: it goes
on in the background, and the answer says so with its id and what it printed
so far. The agent can also start one there on purpose (a build, a server, a
loop that waits for something), and `shell` reads one's progress, lists them
and stops one. Any number may run, and one runs until it ends or is
stopped. The program remembers sixty-four, forgetting the oldest that ended
first; a running one is never refused. An ended one can be read for a day. All
of a command's output is kept (in memory up to 256 KiB a stream, then in a
temporary file the program removes when it forgets the command), and read with
`shell` action read, stream and an offset in bytes. A foreground command that
printed more than an answer carries is kept the same way, and its answer
names an `outputId` to read the rest by. The person sees them, with their
output, in the drawer and on the agent page, and can stop one there too.

The program holds them, not the connection: a network that drops or a server
that restarts does not end a build, and stopping the program does. When one
ends, the program says so without being asked, carrying the origin the server
gave it: the agent and the conversation that started it. It says so again
after every reconnect until the server acknowledges it, so nothing about them
is kept in the database.

An ending wakes that conversation: a turn opens with a message marked
`[background command]`, saying how it ended and carrying the end of its output
as untrusted data, and the drawer draws that line muted, as it does a goal's
check-in. Endings that arrive within two seconds of each other are one turn,
and the ending is acknowledged when that turn is over. A run with nobody
present never leaves a command running, and a conversation takes at most
twenty woken turns before the person writes there again. Why, and what it
costs:
`docs/decisions/20260923-a-background-command-wakes-the-conversation-that-started-it.md`.
A survey or a subagent the agent did not wait for wakes the conversation the
same way, under the same count (`the-ask-loop.md`).

A program that predates background commands does not name them in its hello,
and the server asks it for none: its commands are killed at the end of their
wait, as before.

## A program held open

Everything above is one request to one answer, which is all the shell and the
filesystem needed: a command runs and returns, a file is read and that is
that. A program that stays open needs two things that shape does not have —
output arriving when the program feels like it, and input written to
something started earlier. So a session has an identifier of its own, and what
is said about it arrives unasked and is filed under that name. `pending` is
one entry per request in flight; sessions outlive the request that made them.

Two things sit on that.

**A terminal the agent drives.** `terminal` opens a pty on the computer, runs a
program in it (the person's shell if none is named), types, presses keys by
name, and reads **the screen** — what the program is showing at this moment,
with the cursor — never the bytes that drew it. A program that redraws says
the same thing a hundred times over in escape sequences; a model handed all of
that learns nothing, and a model handed the screen learns what a person
looking at it would. The screen is kept on the computer, so none of the
redrawing crosses the network and reading it is one request however busy the
program has been. `wait` watches the screen until it stops changing, so a
model need not guess how long a program takes to answer. Opening a terminal
is judged the way `shell` judges a command line -- the program with its
arguments, or the script a shell is handed with `-c` -- so a listing or a
build opens without a card, and what the policy would ask about still asks.
A bare shell asks, because the keys after it could type anything and the keys
never ask: the program the person said yes to is what they go to.

**A connected server that runs there.** A server declared with `location:
computer` under `agent.mcp.servers` runs its command on the person's attached
computer, as them, and its standard input and output reach the server through
a session. The protocol is unchanged; only where the process is. Such a server
is offered only while a computer is attached, never to a run with nobody
present, and cannot be marked headless.

The bounds: 256KB of unread output kept per session, no bound on how many
are open, thirty minutes idle before the server closes one, and a session
belongs to the connection that opened it — when the person stops the program
or the network goes, the processes it started are killed, and a reader is told
the session ended rather than left waiting.

## The attached terminal

`teanode terminal` attaches the terminal the person is sitting in. Their shell
runs in a pty and they use it as they would have anyway; their agent can read
that same screen and type into it, with `terminal`'s `attached` action. It is
one shell with two people at it, and either can take over.

It is built on what a launched terminal already is: the program connects as a
computer with one pty session already open and says so in its hello, and the
server adopts that session rather than starting one. The difference between a
terminal the agent opened and one the person is sitting in is who else is
looking, which is a fact about the session, not a kind of connection. Because
somebody is watching, the prompt says so while one is attached: the agent is
told to say what it is about to type before it types it, and never to close
the terminal, since it is theirs.

## Herdr

Herdr is a terminal workspace manager for coding agents. When the person runs
it, the program on each of their computers watches it (`internal/computer/herdr.go`)
and the agent works in the Claude Code and Codex sessions in its panes, beside
them: the `herdr` tool, the Herdr sessions card on the agent page, and
`teanode computer herdr` do the same things through the same actions, listed
in `HerdrActions` and checked by `TestHerdrParity`. The decision is
`docs/decisions/20261008-the-agent-works-in-the-persons-herdr-sessions.md`.

The tool's `list` gives the sessions asking first, then those working, twenty
to a page with `totalCount` and `nextOffset`, and leaves out what `read` and
`screen` are for (the history file, herdr's own status), stopping short of the
run's result budget: a listing of every pane on several computers ran past
what some MCP clients read whole, and they cut it without saying where.

A pane is shown by the name the person finds it under in herdr: the
workspace's label, the tab's when the workspace has several, and the agent's
name, or which agent it is, when a tab holds more than one. Every action takes
that name or the pane's id.

Each session also says where it is: `workspaceId`, `workspaceLabel`,
`workspaceNumber`, `tabId`, `tabLabel`, `tabNumber` and `isTabFocused`, read
from herdr's workspace and tab lists in the same refresh that names the panes
(empty when those lists cannot be read). `isTabFocused` is true for the one
tab herdr shows on the computer's screen. `focus` brings a session's tab
forward there (herdr's `agent.focus`), and nothing else moves it: reading from
the dashboard or the phone never changes what someone at the keyboard sees.
`open` given a pane opens beside it: a new tab in that pane's workspace, in
its directory and with its coding agent unless the call names others.

The program speaks to herdr's socket (`~/.config/herdr/herdr.sock`) and looks
at every pane every three seconds. It decides each session's state itself, in
this order: a question recognized on the screen (or one Codex asked in its
history file and nobody has answered), TeaNode's own hooks when the person put
them in, Codex's history file, the screen's "esc to interrupt", and herdr's
state last. A session is `asking` exactly when a question was recognized.

A session's history file is found by the identifier herdr gives the pane, which
Codex's SessionStart hook reports to it. Codex can run its hooks in an app
server it shares between sessions, started from whichever pane ran Codex first,
so a later session's report names that first pane and herdr refuses it. For a
Codex pane herdr has no session for, the program finds one itself
(`herdr_codex_session.go`): the session its command line resumes, or else the
newest session of Codex's terminal interface started in the pane's directory
since the pane's Codex started (read from `/proc`, so on Linux only) that no
other pane holds, in the directory it runs in, or only when nothing is found there, the one it
was started in (a hint for a renamed directory).
Two such panes sharing either are given none, since which is whose is not
known. A session herdr does report is dropped only on evidence it is another
pane's: its command line resumes a different session (whatever the
directories say), or another Codex pane herdr reports no session for, whose
command line names none, runs or was started in the directory the session
started in. A directory that
merely differs proves nothing, since "codex resume" can pick a session from
anywhere, and a session whose history is not written yet is kept and checked
again.

For a Claude Code pane the conversation comes from Claude Code itself
(`herdr_claude_session.go`): it writes down, for each running process, the
conversation the process is in (`~/.claude/sessions/<pid>.json`). What it says
of the pane's process replaces what herdr says, since an older hook of herdr's
does not report that `/clear` began another conversation, and the pane would
stay with the one before. Without such a record herdr's word stands.

When a question comes or goes, or a watched session finishes, the program
says so unasked (`type: herdr`), and says it again after every reconnect until
the server acknowledges it, as background commands' endings are. A question is
told to the person's phones (`herdr_question`, naming the computer, the pane
and the question's fingerprint, which the app opens on its Coding screen) and
is acknowledged once told; it is shown and answered on the Coding page and
screen, and written into no conversation. A finished watch wakes the
conversation that watched, under `[herdr session]`, through the same waker and
bounds as background commands.

An answer is pressed as the person would: the option's number for a form, the
numbers then right for one that takes several, the number then the text then
enter for one that takes text, and the answer typed as the next message for a
question Codex asked in its history. It carries the question's fingerprint and
is refused when the question on screen is no longer that one.

`send` can carry files: attachment ids on every surface (the tool takes this
conversation's, the dashboard and `--attach` upload first). The server reads
them out of storage, 32 MiB together, and only a program that
names the `herdr_files` feature is sent them. The program writes each into a
directory of its own send under `~/.cache/teanode/herdr-files/`, its name kept
to letters, digits, dots, dashes and underscores, clears out sends older than
a week, and types the paths before the text. For Claude Code each path is
named with `@`: it asks before it reads a file outside its directory, but
reads one named that way into the message unasked. A prompt that ends with an
`@` name leaves Claude Code's list of files open, and the enter picks a file
rather than sending, so files sent with no words are followed by a second
enter. Pictures sent alone go as plain paths instead, which Claude Code
attaches as pictures (an `@` picture at the end never finishes pasting), and
with other files they go first. Codex reads a plain path.

`open` starts Claude Code or Codex in a directory: in a new tab of the
workspace named after the directory when there is one, labeled with the
agent, or in a new workspace. A new pane refuses an agent until its shell is
up, so the start is tried again for ten seconds, and a pane whose agent never
started is closed. Asked to, it starts the agent without its permission
prompts (`--dangerously-skip-permissions`, `--yolo`). `close` closes a
session's pane, never while it works.

`setup` puts a script into `~/.local/share/teanode/` and registers it in
`~/.claude/settings.json` for six events, beside what is there; it appends
each event to `~/.local/state/teanode/herdr-events.jsonl` and decides
nothing. A copy of the settings is kept as `settings.json.before-teanode` the
first time. Codex has no hooks here: its history file says the same as it
happens.

## The attached tab

A Chrome extension the person installs. They sign in through the same
authorization page the command line uses, press the button on a tab, and that
tab becomes something the agent can drive, carrying their session.

The agent can navigate, take a snapshot of the page as an interactive tree with
numbered references, screenshot, click, hover, select, type, press a key,
scroll, wait, go back, evaluate an expression, fetch from the page's own origin,
read the page's local storage, and open, list, switch and close tabs. Tabs it
opens sit in a group called TeaNode, on the person's screen, where they can see
them.

It can also speak the **DevTools protocol** to that tab. A page script can be
told to click and type, but what it dispatches is not a real event and a site
can tell; the protocol dispatches input the way the person's own mouse and
keyboard do, and it is the only way to see what a page asks the network for.
`cdp` sends a method — `Input.dispatchMouseEvent`, `Input.dispatchKeyEvent`,
`Network.enable` and the rest — `cdp_events` reads back what the page has done
since, and `cdp_stop` lets go. While it is attached Chrome shows its own bar
saying so, which is the person's sign that it is happening; it is let go when
the tab closes, when the person detaches, and when the connection drops.
`evaluate` runs through the protocol too (`Runtime.evaluate`; a content script
may not compile text into code), so the bar shows while it runs, and the
debugger is let go after it unless `cdp` work or a stream of the tab holds it.

Only methods on a list of exact names are sent (`reach.go` on the server,
`reach.js` in the extension, and a test keeps the two equal), not because the
agent is not trusted with the tab but because most of the protocol is not about
the tab: every site's cookies rather than this one's, the browser's own
settings, other targets, holding or rewriting the page's own requests, and
putting a file of the person's machine into a page (`DOM.setFileInputFiles`,
`Input.dispatchDragEvent`), after which the page could read it back. What the
page itself holds stays reachable through `storage`, `fetch` and `evaluate`.

The agent also does not drive TeaNode itself or the extension's own pages in
the person's browser. A request made by script from the server's origin carries
the person's session cookie, which the server takes for the person's own tap, so
`open`, `navigate`, `switch` and `Page.navigate` refuse an address on a host the
server is reached by (the configured server name, the passkey relying party and
origins, the TLS hosts, and the host the extension connected through) or one
that is not http or https, and every other action refuses a tab that shows such
a page or a `chrome-extension://` one. The server refuses first, so a server
deploy closes this without anyone reloading the extension; the extension holds
the same lines against where the tab is at the moment of the action.

The extension's chat is Chrome's side panel, beside the page and not a box
on it, so it covers nothing and the agent has no region of the page to keep out
of. The side panel is a page of the extension that frames the dashboard's
drawer (`/drawer`), signed in as the person. The token is in no address: once
the frame has loaded, the side panel posts it to the frame with the server's
origin as the target origin, and the drawer takes it once, and only when its one
ancestor is a `chrome-extension://` origin, the message came from that parent
window and carries the same origin (`handedToken.ts`). A website can never be an
extension origin, and the server serves `/drawer` with `frame-ancestors
chrome-extension:`, so no website can frame it. The worker answers the side
panel's requests (the token, attach, detach) only for `sidepanel.html` itself,
never for a content script or another page of the extension. The protocol is
also kept from what reads through
frames: no `pierce`, no execution context or frame named in a call, no
`DOMSnapshot`, `Page.captureSnapshot` or `Page.getFrameTree`, and what the tab
watched leaves out every request to the server's host, whose Authorization
header would otherwise show. A network event is shown only for a request whose
creation was seen (`Network.requestWillBeSent`, `Network.webSocketCreated`) with
an address that is not the server's, an extension's or unreadable. The extension
keeps that record for the life of the tab's debugging session, apart from the
500 events it holds, and the server keeps its own per browser connection from
every answer; each drops an event of a request it never saw created, because a
page that makes enough requests pushes a connection's first events out of the
window while its later frames, which carry the header, keep arriving.
`Network.getResponseBody` and `Network.getRequestPostData` are answered only
for a request that passes the same test. The server asks the extension for the
whole window and chooses the `method` and `limit` itself after judging it. A
`fetch` is held to the same addresses as a tab.

It is the person's own session, so the agent acts as them: it can fill in a
password or a card number, because an assistant that cannot is not much of
one. What stands between it and an act they cannot undo is the confirmation
card, which they can widen to every browser call by putting `browser` in their
own confirm list. A password already on the page is not read back into the
conversation, which is a different question from typing one in.

A run with nobody present reads the tab but does not act in it: a click or
a keystroke there acts as the person, signed in, and no card can be shown to
an empty room to ask first.

The extension's connection can drop and come back within a second or two
while a request waits, as a worker restarted or a network blip does. The
browser tool then waits up to ten seconds for the person's browser to connect
again, and only waits: connecting is the extension's own doing. A request that
only reads (snapshot, screenshot, tabs) is sent once more on the new
connection. Anything else is not, since it may already have happened: the
model is told the outcome is unknown and to read the page before trying again.
If the browser does not come back, it is told to try again in a moment and,
only if it stays away, to ask the person to check the extension. The server
logs each such drop with the action, how long it waited, and whether it was
sent again. The tab the actions go to is kept in the extension's session
storage beside the person's own, so a restarted worker still knows it.

### Taking over the tab

The person can watch their browser from the dashboard's Browser page
(`/browser`), from any device, and take the tab over: what they click and
type there goes to the tab, and the agent can still read the tab but not
act in it until they hand it back. The page has a websocket of its own,
`/api/v1/agent/tab/view` (`agent_tab_view.go`), signed in as the GraphQL
socket is: a token in the first message, or the dashboard session whose
cookie came with the upgrade from a page of this server. An operator signed
in as somebody is refused: watching and working a person's signed-in browser
is theirs alone.

While somebody watches a tab, the extension streams it: the DevTools
protocol's screencast sends a JPEG of the tab whenever it changes, with the
page's size in CSS pixels, and the next only after the last was taken, so a
slow phone gets fewer pictures rather than a backlog. The extension keeps at
most half a megabyte waiting on its socket, the server keeps one picture per
viewer and replaces it with a newer one, and a viewer's messages are queued
for a writer of its own, so a slow phone holds up nothing else. A tab that
is not painted sends no pictures: one behind another tab, or in a minimized
window. The extension turns on focus emulation for a watched tab, which
keeps it painting, so the person's own screen never changes for them to see
it from elsewhere. A screencast also sends nothing while the page does not
change, so the extension sends a screenshot as the first picture and again
whenever the stream has been quiet for two seconds, unless it is the same as
the last; pictures are at most 1280 pixels a side and three megabytes. The
stream stops, and the debugger is let go when only the stream needed it,
when the last viewer of the tab goes. If Chrome lets the debugger go by
itself (the person at the machine cancelled its bar, or opened the developer
tools), the extension says so and the views watch nothing until asked again.

On a phone the picture can be pinched to zoom and dragged about with one
finger once zoomed; a tap clicks while the tab is held, and a drag scrolls
the tab's page while it is held and not zoomed. A tab held from a view as
narrow as a phone's (700 CSS pixels at most) is laid out at the size of the
picture's box there, with the DevTools protocol's device metrics override,
so its text is readable rather than a desktop page shrunk to fit; the page
says its size when it takes the tab and when it changes, and the tab is laid
out as it was when it is handed back, when that view closes or watches
another tab, when the hold lapses, and when the stream ends. A page with no
viewport tag is laid out 980 pixels wide, as phones do, and is still pinched
to read. The person's desktop shows that layout while they hold the tab.

Watching changes nothing. Take over makes the person the tab's holder
(`tab_viewer.go`, a room per person beside the tabs, kept when the browser
reconnects); their input is passed to the tab only while they hold it, field
by field, never as whatever the page sent. The browser tool refuses every
call but snapshot, screenshot, tabs, wait and cdp_events while they hold it,
saying so. A browser whose extension cannot stream cannot be taken over.
Hand back is a mutation, `HandBackAgentTab`, with a note for the agent. A holder whose last view closed without handing back gives the tab
back to the agent thirty seconds later, so a phone that locks does not leave
the agent refused for good.

The agent can ask for this. `ask_to_take_over` with `text` saying what the
person should do raises a card of the kind `take_over`, kept like a
question's: it reaches the conversation and the phone ("Your agent needs you"),
and the dashboard's card opens the Browser page, which shows the request above
the picture. Handing the tab back answers the newest open take-over card, and
only that one, with `models.InteractionHandedBack` and the note: an older one,
in another conversation or left for days, asked for something else. A reply
typed anywhere answers a card in words, and Chat about it does as a
question's does. The tool then tells the model to take a snapshot before acting. A
card answered after its turn ended starts a new turn carrying the request and
what the person said. A run nobody is present for cannot ask.

## The headless browser

When the operator configures one, the server drives a Chrome beside it over the
debugging protocol. Each turn gets its own isolated context, discarded when the
turn ends, with a cap on how many exist at once.

The difference that matters is the guard. Every request the page makes is
paused and checked against the same address rule that guards fetching a page,
so a page cannot reach the server's own network; downloads are denied outright;
and a context that cannot be guarded is not opened at all.

A run with nobody present may only read: navigate, snapshot, screenshot, click,
hover, select, scroll, wait, back, and listing or switching tabs. Typing,
pressing, evaluating and closing a tab need somebody there.

When a tab is attached and somebody is present, a call that names no target goes
to the tab. They attached it to be used, and a call that forgets to say so
should not land in a browser signed in as nobody.

## Switches

| | |
| --- | --- |
| `agent.features.computer` | whether a computer may be attached at all |
| `agent.features.browser` | the headless browser and tab attachment together |
| `agent.browser.enabled` | whether a headless Chrome is used |
| `agent.browser.cdpEndpoint` | where it is |
| `agent.browser.attachTabs` | whether people may attach their own tab |
| `agent.browser.allowPrivateAddresses` | networks the page guard admits |

The tool families `computer` and `browser` can be named in the operator's
disabled or confirm lists, and a person can add either to their own.

## Caveats

- **The shell is `/bin/sh -c`**, or `cmd /C` on Windows, not the person's login
  shell. Aliases and shell startup files do not apply.
- **Moving a file is a rename**, so it fails across filesystems.
- **A tab is attached per person**, so any conversation of theirs can drive it.
- **The Browser page and Hand back must reach the instance holding the
  extension's socket**, like the tools; behind a load balancer that is
  session affinity for the dashboard, which it wants anyway.
- **A view left open keeps the tab taken over** for as long as it is open:
  the thirty seconds start only when the last view closes.
- **Watching needs extension protocol 4.** An older extension still works for
  the agent; the page says to update it.
- **Signing in with Passwords needs protocol 5.** The agent's `fill_login` and
  `fill_one_time_code` in the person's tab are sent only to an extension that
  speaks it (see `docs/subsystems/passwords.md`). Protocol 5 also adds
  `currentTab` and `commits` (the main frame documents the agent's tabs
  committed) to the extension's `hello` and `update`; a tab the agent filled a
  password into stays locked until the browser reports a new document for it,
  so an extension that reports none leaves it locked (until the server restarts).
- **A locked screen or a sleeping display** has not been measured: if Chrome
  stops painting there, the picture freezes until the screen wakes.
- **Reading local storage reads the current tab**, which after the agent opened
  one is a tab the agent chose rather than the one the person attached.
- A computer's fifth concurrent request fails rather than waits, so one long
  command can fail other calls in the same round.
- **A terminal is read as a screen**, so what scrolled off the top is gone. A
  program that prints a great deal is better run with its output to a file.
- **`teanode terminal` attaches under its own name** (`--name`, the host name by
  default); running it on a machine that also runs `teanode computer` under
  the same name replaces that attachment. Give one of them a name.
- **Herdr's own state can be wrong**; `herdr agent explain <pane>` says which
  of its rules decided it. The state shown here is the program's own; the
  dashboard and the command line show herdr's beside it as
  `herdrAgentStatus`, which the tool's `list` leaves out.
- **A question is recognized from the layouts the coding agents draw now.** A
  form drawn differently is not recognized, and the session shows idle or
  unknown with its screen still readable.
- **A restart of the program on the computer loses nothing herdr-wise.** A
  question still waiting keeps its fingerprint and is not told again, and a
  watch is kept and fires at the first look if its session finished while
  the program was down (`~/.local/state/teanode/herdr-appearances.json` and
  `herdr-watches.json`). What is lost is an event said but not yet
  acknowledged when it stopped.
- A server on the computer is as available as the computer is: gone when the
  person stops the program, back when they start it. With several computers
  attached it runs on the first by name; there is no way yet to say which.
