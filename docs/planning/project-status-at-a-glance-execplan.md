# Projects at a glance

The Coding page says how each project stands without opening it, the accounts
and computers take a strip instead of rows of warnings, and the status card in
the feed shows the same at a longer look. Web, iPhone and Android show the same
things in the same order; the command line and the `team` tool read and write
all of it.

## Progress

- [x] Server: migration 0295, `ReportCodingProject`, samples, counts, the `project` feed layout
- [x] Command line (`teanode team report`), the `team` tool, the skill text
- [ ] Web: strip, project cards, status card, project page
- [ ] iPhone: the same
- [ ] Android: the same
- [ ] Docs, screenshots looked at, deployed, testers

## What the server answers

`GetCodingTeam` (and `GetCodingProject` in `teamProject`) has these new fields:

- `accounts[]`: `isUsedUp`, `usedUpUntil` (nullable) beside `isUsageLow`.
- `computers[]`: `computerSamples[] { sampledAt cpuUsedPercent }`, the last hour,
  one for every two minutes, the oldest first. Empty after a restart; it fills by itself.
- `projects[]`:
  - `progressFraction` (nullable, 0 to 1), `progressChange` (nullable, may be
    negative), `changeSinceAt` (nullable)
  - `isPaused`, `pausedUntil` (nullable)
  - `changeCounts` (nullable: not read yet) `{ mergedTodayCount openCount failingCount }`
  - `pictureUrl`, empty without one; loaded like any file of the agent
  - `project { headlineText projectSteps { stepLabel stepState } nextText pictureAttachmentId reportedAt }`;
    `stepState` is `done`, `in_progress`, `waiting_for_person` or `not_started`

`GetCodingProject` also has `activity { activityStartsAt activityStepMinutes
workingSessionCounts mergedAts }`: a day in steps of 30 minutes, `null` where
nobody looked.

A feed card with `feedCardLayout` `project` has this JSON in `layoutContent`:
`projectId projectName progressFraction? progressChange? changeSinceAt?
headlineText? projectSteps[] nextText? workingSessionCount sessionCount
isPaused? pausedUntil? finishedItems[] { itemLabel itemTitle itemUrl }
finishedCount activity? question? { questionId questionLabel questionText
questionDetail? suggestedAnswer? answerOptions[] isUrgent? }`. The picture is
the card's `feedMedia` entry of kind `file`. A field with `?` is left out when
there is nothing to say. The card's `body` says the same in Markdown.

## The Coding page, from the top

1. **Accounts and computers strip.** It replaces the "runs out soon" lines and
   the "Hand off a session" buttons on this page. It scrolls sideways when it
   does not fit; the whole strip opens the accounts and computers page that
   exists already, where handing off stays.
   - An account is a double ring of what is LEFT: the week (10080 minutes) outside,
     the short window (300 minutes) inside, the smaller remainder as the number in the
     middle, and under it "Claude Max" or "Codex Pro". A window that `hasReset`
     is full again. When `isUsageLow` the ring is in the warning color with a
     warning icon in the middle, and "back 12:00" (the reset of the window that
     is low) stands in place of the plan's name.
   - A computer is a small line graph of `computerSamples` with 0 to 100 fixed, a thin
     bar of memory, its name, and "34% · 58°". No samples: an empty graph, no
     message. Not answering: dimmed, with "offline".
2. **One line in words**: "10 working, 1 question for you, 1 paused". Parts that are
   zero are left out.
3. **Project cards**, one column on a phone and a grid of two on a wide
   window. In a card, each part is left out when there is nothing to say:
   - the name, a chip "Paused until 12:00" when paused, the percent large, and
     "+18" beside it (the change in whole points; "-5" in a muted color when it
     went down; nothing for 0)
   - a bar: what was there before dimmer, what is new brighter
   - `headlineText`; without one, the lead's last message on two lines as today
   - the steps as a row that wraps: a filled check for done, a half circle for in
     progress, a hand or question mark in the warning color for waiting for you, an
     empty circle for not started. Each state also differs by shape, never only by
     color, and has a spoken label
   - the first shown question, with its answer options as buttons, "Later", and a way
     to write another answer; the page's existing answer and postpone
     operations
   - up to three sessions at work (not the lead), in the order the server gives,
     with status and percent, then "8 more sessions, 5 working"
   - the foot: "4 merged today, 2 open, 1 failing" and a button "Ask the lead"
   - a tap anywhere else opens the project, as today
4. Everything else on the page stays: suggested projects, work on its way,
   sessions in no project.
5. **"All sessions" is a page under this one, not the other half of a switch.** The
   "Projects | All sessions" switcher goes away on every surface. Coding is the
   projects; one row or button, "All sessions" with how many there are ("8 sessions, 6
   working"), opens the sessions page, which keeps its address
   (`/coding/sessions`), has the title "All sessions" and the same back button to
   Coding that a project's page has. On the phones it is pushed on the
   navigation stack, with the system's back. Nothing remembers which of the two
   was open last: Coding always opens on the projects. Links to one session go on
   working, and back from them leads to where the person came from.

The project page gets the same head (percent, bar, sentence, steps, next, picture)
above what it has, and the day's graph.

## The status card in the feed

Large percent and "+18 since 10:00"; the bar; the sentence; the steps; the picture;
"Finished since 10:00" with the finished items as links (and "3 more" when
`finishedCount` is larger); the day's graph of sessions at work with a dot for each
merge; the question, answerable in place; "Next: the lights, about 2 h"; and
"Ask the lead" beside the card's own "Open project". Without a
`headlineText` the card's `body` stands in its place. The fact rows stay. An
app that does not know the layout shows the body.

## What a row says of a session

A row of a list shows `lastAgentOpeningText`, how the session's last message begins:
one paragraph in words with links and emphasis, three lines at most. A whole
message in a row draws its tables and lists into a narrow column and cuts them in the
middle. The whole message (`lastAgentText`) stays in the lead's panel on the
project's page. An older server has no such field: then the row shows the first
paragraph of `lastAgentText`.

## Buttons that are seldom used go behind "..."

What is needed now is a button; what is used once in a while is in a "..." menu
at the end of its row, card or page heading, never repeated on every row. The menu is
the one the "All sessions" list has for a computer already, the same on every
surface: `Menu` on the iPhone (a long press on the row opens the same), the
overflow menu on Android.

- **A session's row:** no button of its own. In the menu: "Give it work", "Hand off", "Clear goal" when
  it has one, "Retire". Only what waits for the person is in the open: a
  question's answers. While a session is retiring, the row says so and "Keep it open"
  is in the open, since that is what somebody who sees it would want.
- **A project's card:** "Ask the lead" is a button. "Open a session", "Assign work" and "Settings" are in the menu.
- **A project's page:** the same: "Open a session" stays a button, "Assign work", "Settings" and
  "Permission prompts" go into the heading's menu.
- **The Coding page:** "Open a session" stays a button, "Assign work" and "New project" go into the menu.
- **A question:** its answers and "Reply" are buttons, "Later" stays beside them.
- A menu with one entry is a menu all the same. An action that cannot be taken now is left
  out, not grayed. One that ends something asks first, as today.

## Interrupting a session

A coding session's page (web and both apps) has a round stop button beside the
send button while the session is `working`, also when there is text in the box:
the text stays. It calls `InterruptAgentHerdrSession(computer, paneId)`,
which answers the session as it is then, or an error with the reason, shown as
errors are. The button shows that it is at work until the answer is
there and cannot be pressed twice meanwhile. No question before it: the session
keeps its conversation and takes the next message. It is not there while the
session is idle or asks a question. The command line has `teanode computer herdr
interrupt <pane>` and the `herdr` tool the action `interrupt`.

## Pressing keys

A session's **Screen** view (web and both apps) has a row of keys under the
screen, for getting a session out of a state the buttons do not reach: Esc, Tab,
Shift+Tab, the four arrows, Enter, Backspace and Ctrl+C, then "More", which
takes any other combination: Ctrl, Alt and Shift as toggles beside a field for one
character or a choice of F1 to F12, Space. The row scrolls sideways on a
phone. A press goes out at once and alone, in the order pressed: the next waits for the
one before. It calls `PressAgentHerdrKeys(computer, paneId, keyNames,
shouldKeepColor)`, which answers `{ herdrSession screenText }`, and that is drawn
in place of the screen shown. Ctrl+C asks nothing, but while the session is idle it
says under the row that a second one ends the coding agent. On the web the
real keys go through only while the screen has the focus, which it shows with a ring; a click
outside or a button "Stop typing" gives them back, and the browser's own shortcuts
(reload, close, a new tab, copying a selection) are never taken. Key names are those
of herdr: `esc enter tab shift+tab up down left right space backspace f1..f12`, one
character, or one with `ctrl+`, `alt+`, `shift+`. Home, End, Page Up, Page Down and
Delete do not exist there, so they are not offered.

## Rules

- Nothing here knows of any particular project. Steps, sentence, next and
  picture are the lead's words, shown as given.
- Without a report the card shows what TeaNode sees by itself; it never says
  "no report".
- Times are in the person's zone and format; every text is in English, Chinese
  and Japanese.
- The order of projects and sessions is the server's. Nothing moves by itself
  while it is looked at, and nothing reloads under an open answer.
- Works in dark and light, at the largest text, and at 390 pixels.

## Decisions

- The percent of a project is what its lead says (`teanode team report
  --progress`, or the lead's own `teanode team progress`), never an average of
  its sessions, which would mean nothing.
- "New" is told from when the person last opened the project, a day ago at most.
- Counts of pull requests are read behind the page, so that it never waits
  for them; until then they are left out.
- The hour of a computer's load is kept in memory: a restart begins it over,
  and no computer needs an update for it.
