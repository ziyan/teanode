# A team of coding sessions

A person may run dozens of Claude Code and Codex sessions on several
computers, usually with one session per project, the *lead*, that merges and
deals out work to the others. The Coding page shows them as a team: every
project with its sessions and what is left, the questions that wait for the
person, how much of each Claude and Codex plan is left, and how loaded each
computer is. "All sessions", on the same page, is the plain list by computer
and workspace, where any session opens with one press.

`coding-sessions.md` says how a session is listed, read, typed into and
answered. This page is about what is built on that.

| Where | What |
| --- | --- |
| `internal/computer/team*.go` | what a computer reports: load, disks, accounts, and for each session its task, goal, last words, background commands and pull requests |
| `internal/codingteam` | the overview, opening and retiring sessions, questions, assignments, watches, status updates and permission prompts |
| `internal/db/database_coding_team.go` | projects, questions, assignments, answered prompts and watches |
| `internal/api/v1api/apigraph/agent_team.go` | the operations every surface uses |
| `internal/agent/tools/team`, `internal/cmd/team` | the `team` tool, also reached over the Model Context Protocol, and `teanode team` |
| `internal/cmd/hook/skill/teanode-team.md` | what the sessions themselves are told |
| `web/src/pages/codingTeam.tsx`, `codingProject.tsx` | the dashboard |
| `ios/TeaNode/Sources/CodingTeam*.swift`, `android/app/src/main/java/com/teanode/app/coding/CodingTeam*.kt` | the phone apps |

## Projects

A project is a name, what belongs to it (repositories, directories or herdr
workspace labels), and its lead. A session belongs to the first project, in the
person's order, that it matches; the rest are under "Everything else". TeaNode
knows nothing particular to a project: a session publishes the project's own
figures, up to eight labels with a value each, and they are shown as given.

TeaNode stores progress, project activity and account usage samples. The overview is read from the computers
when somebody looks and kept for a few seconds. What is left (pull and merge
requests, tickets) is asked of `gh` or `glab` on a computer that has a session
in the repository and is signed in, and kept for two minutes. Load and
processor use are both shown, because a load above the number of cores can
still leave half the processor free.

An account is apart from a computer: one may be signed in on several. Only its
own identifier, plan and address leave the computer, never a token. Claude Code
tells its usage only to its status line, so the one `teanode hook install` adds
saves it to a file; without that the usage is "not known". Codex writes it in
its history, and Grok in its log while it is open. Antigravity is asked with
`agy usage` every 15 minutes, which uses none of the plan. Nothing moves between accounts by itself: a plan that runs low is
marked, with a button to hand a session off.

## Messages to the lead

Send `teanode team tell "<text>"` and keep working without waiting for an answer. The sender's project is
the default. Use `--project` to name another, and `--from` with a project
for a script. The first report goes through when the lead can take it.
Later reports, watch news and status requests share a ten minute interval.
Set it with `team save <project> --lead-message-minutes <minutes>` or
`lead_message_minutes` in the team tool. Zero sends each separately.

Use `--urgent` for news that cannot wait. A session asking a question and
a failed check on a watched change also bypass the wait. Urgent messages come first, followed by everything waiting.
The interval starts again from that delivery. The person's words
and answers go directly to the session. Waiting reports follow the project
when the lead changes. A crash after typing can repeat a report.

The lead collects and marks waiting messages told with `teanode team inbox`.
Read a complete message with `inbox <id>`, or fourteen days of history with
`inbox --all`. Both leave waiting messages alone. The team tool and MCP
offer `tell` and `inbox` with `message_id` or `all`.

## Plan forecasts

Every ten minutes the server keeps new usage readings for fifteen days.
The overview reads only the last day and sends no samples. Opening a graph
loads the history of that account alone.
It estimates the pace over the last day of the same window, allowing five
minutes of reset drift. With less than three hours it uses the average since
the window began. Readings over six hours old show their age instead.
A warning means a limit may run out before reset in less than two days.

## A project at a glance

A lead reports how the whole project stands with `teanode team report`: one
sentence, how far it is from 0 to 1, three to eight main steps with the state of
each, what is next, and a picture. What it leaves out stays as it was. The words
are the lead's own; TeaNode shows them and adds only what it sees itself:

- what is new since the person last opened the project, a day ago at most, from a
  sample of each project that is kept every ten minutes for eight days
  (`coding_project_sample`), which also draws the past day
- how many changes were merged today, are open or fail, read behind the page
- that a project is paused, when none of its sessions works and the plan of its lead
  or of one with a goal is used up

The picture is uploaded to a signed address the report answers with, takes the
place of the last one once its bytes are there, and is deleted when neither the
project nor a card shows it. The last hour of each computer's processor is kept in
memory from the looks that happen anyway.

A project with status updates on gets a card in the feed with the layout
`project`. TeaNode asks the lead to report, or uses a report of the last ten
minutes, and posts the card with what was finished since the last one and the
first question that waits. An answered question leaves the card the next time it
is read. A lead that answers with a message beginning `Status:` still gets its words
on the card.

## Questions

Who may put a question to the person is set per project: only the lead, every
session, or nobody. A session that may not is told what to do instead. So many
show at once as the project says, urgent ones always, and the next one appears
when one is answered. "Later" puts a question away for
4 hours, and then behind the rest.

An answer is typed into the session that asked, or into the lead when that
session is gone, once it shows no form of its own. The first answer counts, from
whichever surface; a second is refused and told who answered. A form a session
shows on its screen comes before all questions, since that session stands still.

## Progress

`teanode team progress 0.6 "implemented, waiting for the tests"` is a session's own
estimate, from 0 to 1, and is drawn as a bar beside it. The status explains the
number: the stage the work is at and what it waits for, in at most 80 characters.
A number without one is refused. The skill asks for it at the start, after
each step and at the end; nothing is guessed for a session that does not say. It
is the only thing of a session's that is stored, by its conversation and its name:
another conversation in the pane, a new name or newly assigned work begins it
over.

## Goals that are blocked

A goal that a session says cannot be met, or that it stopped short of, is its
lead's to put right, not the person's. TeaNode types one line into the lead with
the reason, whether or not the lead watches its project, and again only when the
session stops after saying more. The session is then left out of what needs the
person's look (`leadAttention` in place of `teamAttention`). Without a running
lead it stays with the person, and so does a session that waits for an answer.

## Permission prompts

"Always say yes", a setting of a project, answers a session's prompt to run a
command with its one-time yes, and records it. It never chooses "and do not ask
again", never answers a plan, a question about the work or a prompt for
anything but a command, and leaves to the person what it cannot read for
certain. Two more settings still ask before deleting outside the project and
before `sudo` or a force push. Those read the command's text, so they are a
help, not a guarantee. Every session that matches the project gets the yes, so a
session opened in, or moved to, one of its directories gets it as well. A lead or
a handoff cannot be used to bring in a session from outside while it is on.

It is off until the person turns it on, on the dashboard or in a phone app. An
API token, the command line and the agent's tool are refused: a coding session
has all three within reach and could loosen its own checks.

## Typing into a session

What TeaNode types of its own accord, such as a line for a lead, work, or the
answer to a question, waits while somebody has begun a message in that session
and has not sent it: the enter after it would send theirs too, half written. The
computer looks at the input right before it types, tells typed words from the
program's faint suggestion, and refuses; the server tries again a little later.
Words in Claude Code's input that do not change for ten minutes no longer hold a
line back, so that a suggestion drawn another way cannot do so for good. A menu
is never typed into, since a key there is an answer.
What a person sends to a session themselves goes at once.

What Claude Code suggests in its empty input while it is idle comes with the
session (`suggestedText`). The session's screen on every surface shows it on the
message box; pressed, it stands in the box, to be changed or sent. Its own hints
of how to use it are left out, and Codex suggests nothing there.

## Ready changes and team suggestions

The owning session runs `teanode team ready <change-url> --text "<proof>"`.
The server records the current commit and waits for a known merge result and
passing checks on it. The project lists ready changes first. The lead gets
one inbox message. A new commit, failure or conflict withdraws an unsent
message and tells the owner to check again. The lead still decides and merges.

The project shows how many tasks wait, changes are open and sessions are idle
or working. Account choices start with the project's current accounts. Change
them in settings or with repeated `team save <project> --allow-account <key>`.
Open Why, use `team project <project> --why` or set `why` on the project tool
to see the figures. A destination needs room to reset, average CPU over the
last hour below 80%, memory below 85% and at least 5 GB free on each disk.
A queued move waits up to 30 minutes for high load to pass. An idle account
keeps its last percentage with no added usage if no session has worked since
the reading. A reset window starts at zero.
TeaNode estimates each active session's share of its account's pace
equally. The suggested move covers the account across projects. Review
the names, including those that must wait. Each project must allow the target.

Within a day of running out, the project offers a move, urgent at 95%.
Idle sessions without a goal stay paused unless they lead. One request opens
any needed tabs and hands work over in order, leads last. If usage has run out,
the replacement gets the goal, changes, last report and conversation location
when known, with a warning that the note is missing. Nothing moves back on reset.
Use `team suggestion <project> <id>` to accept or add `--dismiss` to hide the
suggestion. The last 50 dismissals apply until the sessions moving, destination,
urgency or source usage band (ten percentage points) changes. A new Codex
tab can receive its note before the first conversation ID appears. TeaNode
checks the pane, tool and account, then records the ID on the next report.

The lead can run `teanode team fresh-start --note-file <file>`. The person can
enter the note on the project page. TeaNode waits for idle, sends `/clear`,
confirms a new conversation, restores the active goal and passes the note.
Inbox, watches, open questions and queued work follow the lead. Detach needed
work first. Claude Code can leave background commands running. Codex can stop
managed terminals. For Grok and Antigravity, record how to resume commands
because survival is uncertain. Active subagents and active Codex commands at
the idle prompt prevent clearing.

The team tool and MCP offer `ready` with `change_url`, `fresh_start` with
`text`, `apply_suggestion` and `dismiss_suggestion` with `project` and
`suggestion_id`, and `save_project` with `allowed_account_keys`.

## Work

`/rename` and `/goal` are taken only at an idle prompt, so an assignment waits
until its session is idle and is then typed line by line. A session still at a
goal is not given another unless that was said. Until then the work is a line
on that session's row, "Next:" and the goal or the message it gets, and "What is
next" in the row's menu shows all of it and can take it back. Work that could
not be given stays there too, with the reason. In a handoff the old session is
asked for a note that begins with `Handoff:`, the new one is given it, and the
old one's goal is cleared.

Work for a session that did other work before says how it starts. `fresh` clears
the conversation first (`/clear`, which Claude Code and Codex both take): the
session is quicker, costs less and mixes nothing up, but remembers nothing, so
the work needs a name and a goal. It is cleared only when it is done the way one
that retires is, and what it asked to be told of is dropped. It is refused while a goal
is unmet or a pull request the session worked on is open, and work whose session opens
one meanwhile fails. `continue` types the work into the conversation as it is. A
lead keeps what it knows of its project and is never cleared.

## Opening and retiring a session

A session is opened for a project without typing where: the folders its sessions
work in are offered, the one with the most sessions first. Open a tab beside a project
session on that computer, preferring the same folder, then the lead, then the
first session. A returning lead follows the same rule. A handoff uses an
existing session. With no pane selected, herdr tries a session in the folder,
a workspace named after it, then a session with the same origin remote before
opening a workspace. The requested folder and coding agent take precedence
over the neighbor's defaults. It is an ordinary session, found in its project because of its folder.

Retiring closes a session when it is done, not at once. It has to be idle for a
minute, and have no goal it is at, no command or agent running, no work on its
way to it, no question waiting for the person and no handoff note still owed.
Until then it can be kept open, and it is given no new work. A lead is not
retired: another session is made the lead first. It is an assignment like any
other in the database (`waiting_to_retire`, `retired`, `retire_failed`), so a
restart of the server forgets none of it.

The lead is told of both in one line, typed in when it can take it, except of
one it opened itself.

## Status updates and watches

At the project interval a recent report becomes its feed card. Otherwise a
request joins the lead's inbox. The ten minute wait for a report or a reply
beginning with `Status:` starts when the request reaches the lead. Without
an answer TeaNode posts what it knows. An unchanged project needs no card.

`teanode team watch` has the server do the looking, every ten seconds and
without a model, and types one line into the waiting session. It is told of
another session once, when that next stops; of a pull request until it is
merged or closed; and of a whole project only when it leads it. Two sessions can
therefore not wake each other for ever.

Give the HTTPS page of a GitHub Actions run or GitLab pipeline to hear once
when it ends. Watch again for a rerun. The server shares each read for two
minutes and asks a connected computer with an updated TeaNode and a signed-in
`gh` or `glab` for the jobs only at the end. It quotes the run, branch and
up to ten failed job names as data. A new watch needs a computer that
supports runs. For an existing watch, missing access or support must persist
across reads at least ten minutes apart. A successful read clears the warning.
A temporary error on a computer that might have access postpones the decision.
`--stop` with the same URL removes the watch.

For `tell`, `inbox`, `ask`, `report`, `progress` and `watch`, the command sends its computer
and conversation ID. Set `TEANODE_COMPUTER_NAME` if the attached name differs
from the host name. The server checks for one live match on that computer.
A shared process can inherit another pane, and a pane can be reused.
A subagent uses its parent session ID when it has a separate thread.
The computer daemon drops the starting session and pane from its environment
so its shell and background commands cannot speak for that session.

If the command cannot identify the conversation, check the team overview
and use `--session` to select a session on this computer, or use the team tool.
For `watch`, `--computer` names the computer being watched. A hook gets a team role
only when its conversation agrees with the session on that computer.
A project watch follows the lead after a clear. Personal watches stay with
the conversation that requested them.

"Keep the lead running" opens the lead again, with its conversation, when its
pane is gone.
