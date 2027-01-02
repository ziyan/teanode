# Messages to a lead in one list, and how long each plan lasts

Two pull requests, in this order. Keep "Progress" and "Decisions" below up to
date while building.

## Why

The lead of a busy project is woken by every report, one at a time. Each time it
reads its whole conversation again, so most of what a lead spends goes on being
interrupted. And TeaNode shows how much of each plan is used, but not whether it
lasts until it starts again, nor where there is room for another session.

## The border

TeaNode handles what lies between sessions or can be seen from outside. It never
starts, watches or interprets a project's own commands, files or machines.

| The coding tool and the project | TeaNode |
|---|---|
| runs commands, tests and scripts, and waits for them | carries messages between sessions and to the person |
| reads their output and judges it | knows the sessions, accounts and computers |
| manages its own conversation and memory | reads public state by its page: changes, GitHub and GitLab runs |
| decides, merges and deploys | shows, suggests, and types what the person or a lead asked for |

Everything below is checked against it. TeaNode passes a message on and does not
read a meaning into it; it suggests and does not act by itself.

## First pull request

### 1. The lead's inbox

`teanode team tell "<text>"` leaves a message for the lead of the sender's
project. `--project <project>` names another, `--urgent` goes straight through,
`--from "<name>"` is for a script without a session (then `--project` is needed).

- The first message is typed in as soon as the lead can be typed to. What comes
  in the ten minutes after that is collected and typed as one list, so a quiet
  project loses no time and a busy one normally wakes its lead once in ten
  minutes. Urgent messages go first, bring the rest along and restart the interval.
  The minutes are a setting of the project (`lead_message_minutes`,
  default 10, 0 types each at once).
- TeaNode's own news for a lead (a session stopped, a change moved, a goal is
  blocked, a session was opened or retired) and the request for the status card
  go through the same list, so that there is one rhythm and not five. A failed
  check on a change the lead watches, and a session that asks something, are
  urgent. Watches of sessions that lead nothing stay as they are.
- What the person writes, and answers to questions, never wait in it.
- Show the age in minutes after a message has waited more than a minute.
  A message is passed on as written. One over 400 characters is shown by its
  beginning, and the list says how long it is and how to read the whole:
  `teanode team inbox <id>`. Never cut without saying so.
- `teanode team inbox` prints what waits and marks it told, so a lead can fetch
  it at the start of a step; `--all` has the last days. Kept 14 days.
- Nothing is lost when the lead is gone, asks, or is replaced: it waits for
  whoever leads the project next. Typed first, noted after, like the watches.
- A session that types a report straight into its lead's pane with
  `teanode computer herdr send` is still obeyed, and the command's answer adds
  one line that `teanode team tell` does not interrupt.
- The hook's text, the `teanode-team` skill and `docs/team/agent-team.md` tell
  sessions to use it and keep working without waiting for an answer.

The project page shows it as one row, "Messages to the lead", with how many
wait; it opens a list as a page of its own: who, when (relative, full on hover),
the text, waiting or told.

### 2. How long each plan lasts

Keep a sample of each account's usage windows every ten minutes, only when the
coding tool said something new, for 15 days. The forecast is worked out on the
server, once, for every surface:

- Only samples of the same window count: same length, and a reset moment that
  differs by minutes at most. A reset used early begins a new window.
- The pace is that of the last 24 hours in the window, or since the window began
  when that is shorter. With less than three hours of samples it is the average
  since the window began, and says so. Say nothing when there is no basis.
- The answer per window: when it is used up, or that it lasts until it starts
  again and how much is used by then. The account shows the one that ends first.
- An account that will be used up before it starts again is marked as a warning
  once that is less than two days away. An old reading is not extended for ever:
  older than six hours, show how old it is.

It is shown on the account's row and card in words ("used up Sunday about 4 AM,
starts again Sunday 9 PM"), and opening the account shows a graph: used percent
over the window, what is projected as a dashed line, the 100 percent line and the
reset. Pressing or hovering shows the moment and the number.
Hide an account only when it has no window, is not used up and has no stop time.

### 3. The border, written down

A decision under `docs/decisions/`, and one rule with a link in `AGENTS.md` or
the architecture page it points to.

## Second pull request

Sections 4 through 7 share one change. Start with the hand-off in sections
7 and 5, then readiness and the project suggestions.

### 4. Ready to merge

`teanode team ready <change> [--text "<what was proven>"]` by the session that
owns it. TeaNode keeps the exact commit and looks at the change. The lead is told
once, through the inbox, when that commit has passed its checks and has no
conflict, not before. A new commit, a failed check or a conflict ends "ready" and
tells the owner, not the lead. `teanode team project` and the project page list
what is ready first. The lead still reads, decides and merges.

### 5. A lead that starts afresh

`teanode team fresh-start --note-file <file>` by the lead itself, when it judges
the moment right. TeaNode keeps the note, waits until the lead is idle, clears its
conversation with the coding tool's own command and types the note in. It is
refused to anybody but that lead and the person. It does not wait for background
commands of a lead (they may be watchers that never end): first find out what
each coding tool does with them when its conversation is cleared, say that in the
answer, and refuse only when work would be lost. Watches, inbox, goal settings and
the lead's place in the project stay. TeaNode never decides by itself that a
conversation is too long.

### 6. Suggested team size

For each project, a short list of suggestions with the figures behind each: open
a session (which tool, which computer), hand work from one account to another,
retire an idle one, or nothing to do. One button each, which uses what exists
(open, hand-off, retire). Plain rules, no model:

- what waits: work not started, changes open, idle and working sessions;
- accounts: the forecast. Never suggest one that is used up or ends early;
- computers: processor, memory and disk. Never suggest a loaded one;
- each project uses only accounts the person allows for it: a setting, which
  begins with those its sessions run on now. Another account is never suggested.

TeaNode never does any of it by itself, and a suggestion dismissed stays away
until its figures change much.

### 7. Moving an account's work before it is used up

When the forecast says an account ends before it starts again, TeaNode suggests
one plan for all of its sessions instead of one hand-off each, for example "this
account is used up Sunday about 4 AM; move its lead and 2 sessions to the other
Claude, which then lasts until it starts again". One button carries it out.

- It is offered from a day ahead and becomes urgent at 95 percent. A session
  without usage left cannot write its note, so the move has to happen before.
- Who goes: working sessions and leads first. Idle ones without a goal stay, and
  are only marked as paused until the account starts again.
- Where to: an account the project may use, whose own forecast still holds with
  the added pace, on a computer that is not loaded. If none has room for all,
  say which sessions fit and which would wait. Never suggest a move that ends the
  other account early without saying so.
- A missing session is opened first (a tab beside the project's others), then the
  existing hand-off runs: the note, the new one accepts, the old one stops. One at
  a time, the lead last, so that somebody leads throughout.
- The lead's place, inbox, watches, questions and work on its way move with it.
  Nothing is typed to the old lead after the new one has accepted.
- The note also has to name what exists only on the old computer: scripts,
  sign-ins, background commands, folders. TeaNode asks for that and does not look
  for or copy it: that belongs to the project.
- Too late, and the account is used up already: open the new session with the
  goal, the changes, the last report and where the old conversation's file is, and
  say plainly that there is no note. Today this hand-off waits for a note that
  cannot come and then fails.
- Afterwards: when the first account starts again, suggest moving back only if the
  other would end early. Never by itself.

## Everywhere

Each part is on the dashboard, iPhone, Android, the command line and the `team`
tool (also over MCP), in English, Chinese and Japanese, with demo data, docs and
the migration with its reverse. Tables stay tables on a phone. Standalone actions
are buttons, rare ones are in the "..." menu. Nothing about any one project is
written into the code.

## Proof

- Unit and database tests for: the first message at once, then one list; urgent;
  the lead gone, asking, replaced; a crash between typing and noting; windows that
  reset early; too few samples; an old reading.
- A busy day replayed in a test: 1,000 messages over 24 hours type at most 145
  lists, and lose nothing.
- Pictures of every touched screen from the demo: desktop and 390 wide, light and
  dark, iPhone and Android.

## Progress

- Added migration 0301 and its reverse. Each project keeps messages until delivered, then retains history. Account samples use the original observation time.
- Connected watches, status requests, the command line, team tool and all three
  apps to the inbox and account forecasts. Attached demo comparisons to the draft.
- Replayed a day on PostgreSQL. All 1,000 messages arrived in 144 lists.
  Reversed and reapplied the migration with an existing project.

- Added migration 0302, reversed it and reapplied it on PostgreSQL. Connected
  readiness, fresh starts, account settings and suggestions across the clients.
- Tested an exhausted lead moving to a new tab with queued work, a fresh
  conversation retaining watches, and a change gaining and losing readiness.

- Attached dashboard and phone comparisons in both themes. Verified that
  reruns withdraw pending readiness without duplicating delivered messages,
  that a lead retains answers during a fresh start and that overlapping
  transfers are refused.

- Tested a Codex tab without a conversation ID, an idle account with an old
  reading, a reset window, dismissal retention, and recovery or failure after
  a load spike. Moved the figures under Why and ready changes into What is left.

## Decisions

- A new Codex tab gets its conversation ID after the first message. Check the
  new pane, account and tool first, then bind the conversation on the next
  report. An idle account can use its last reading without adding a pace.
- Keep a move stable across changes in counts. A press still checks capacity.
  Use an hour of processor samples and wait up to 30 minutes for high load
  to pass so a brief peak cannot break the handoff chain.


- Save the first nonempty set of project accounts. Otherwise opening a session
  later could silently grant its account permission to receive work.
- Estimate equal shares of the account pace because usage is measured per
  account. Check load and capacity again before a queued move starts.
- Stop the old goal only once the destination has received its note and before
  recording the new lead. Never queue a later stop for a potentially reused pane.
- Wait for idle and a new conversation ID around a clear. Refuse active
  subagents and Codex managed commands at idle because work can be lost.
  Warn about surviving Claude commands and uncertain behavior in Grok and
  Antigravity. Waiting for a long-lived watcher could block a restart forever.

- Start the status timeout on delivery. Time in the queue gives the lead
  no chance to answer.

- Keep waiting messages even after fourteen days. Dropping them would lose work
  during a long absence. A crash after typing can repeat a list.
- An urgent report already wakes the lead. Send urgent messages first, then
  everything waiting, and restart the interval to avoid another interruption.
  Zero still means individual sends. The longest interval is one day.
- A report needs no answer. Keep working because ending a turn can stop a goal.
- Show accounts that are used up or have a stop time even without a window.
  The limit still matters when there is no graph to draw.
- Read one day for the overview. Fetch history only for the graph being opened
  so routine commands and page refreshes do not transfer every reading.
- Release the project lock before typing so a slow computer cannot block a
  report, settings or collection. Count an uncertain send as told to avoid
  repeated interruptions. A concurrent collection can still race with typing.
- Allow five minutes of drift in a reset. Prefer the earliest limit reached
  before reset, then the earliest reset. A stale reading has no projection.
