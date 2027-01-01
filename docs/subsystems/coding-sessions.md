# Coding sessions

Coding sessions meet the agent in three places,
each built on something that exists for its own reasons. This page says how
they fit together; the detail is in the sections it points to.

| Direction | What happens | Built on | Detail |
| --- | --- | --- | --- |
| sessions into memory | their transcripts are read, searchable and filed | the `claude-code` and `codex` source types | `memory.md`, "Where it reads from" |
| memory into sessions | each session is shown what memory knows about its checkout | `teanode hook` | `memory.md`, "In the person's coding sessions" |
| the agent into sessions | the agent lists, reads, types into and answers them | herdr and the computer program | `devices.md`, "Herdr" |

Projects, leads, questions for the person, accounts and computers are built on
the third: `coding-team.md`.

## What works with which coding agent

| | Claude Code | Codex | Antigravity (`agy`) | Grok (`grok`) |
| --- | --- | --- | --- | --- |
| named, listed, its screen read, typed into, closed | yes | yes | yes | yes |
| opened, resumed, started without asking | yes | yes | yes | yes |
| its conversation read as turns | yes | yes | yes, on Linux | yes |
| its agents | yes | yes | not yet | not yet |
| questions answered from anywhere | yes | yes | folder trust and recognized permission menus | folder trust and recognized numbered choices |
| shown what memory knows (`teanode hook`) | yes | yes | yes | no, see below |
| its conversations read into memory | opt-in | opt-in | opt-in | opt-in |
| account and plan limits | yes | yes | yes | yes, as of when it was last open |

TeaNode reads Grok's turn and permission events from `events.jsonl`. Automatic
review also enters the permission phase, so TeaNode waits ten seconds before
reporting a question. When the process start time is available, events from
an earlier process are ignored on resume. Grok's unnumbered option to enable automatic approval
requires the keyboard. If a session is blocked and TeaNode cannot read the
choices, check its screen and answer there. TeaNode checks both agents' input
boxes for unfinished messages before sending with draft protection.

Enable the `antigravity` or `grok` source on the computer with the transcripts
to make past conversations searchable and include them in the journal. Both
use `jq` and read on the source schedule or when asked to capture. Installing
a hook does not enable a source. Antigravity transcripts do not identify the
working directory. Grok supplies it when a session summary is available.
Neither tool's subagents are shown because we have no verified record of how
either tool links a subagent to its parent.

Grok runs the hooks it finds in Claude Code's settings, but drops what a
`SessionStart` or `UserPromptSubmit` hook says to the model, so a Grok session
cannot be shown what memory knows that way. It can look it up itself with the
`memory` tool over MCP. Grok names its session to each hook in
`GROK_SESSION_ID`, and there TeaNode's hook does nothing: it would only hold up
the prompt, and have the session read in as one of Claude Code's.

Grok reserves double underscores in tool names. When Grok starts
`teanode agent mcp serve`, the command recognizes its `grok-shell-` client
name during initialization. It replaces reserved separators with
hyphens and adds a number if the name is taken. The connection remembers
which tool each alias calls. Names Grok accepts stay unchanged.

Where each keeps its conversations, and whether it ever deletes them:

- Antigravity: `~/.gemini/antigravity-cli/conversations/<id>.db` and, as text,
  `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript_full.jsonl`.
  Nothing found in version 1.6.7 deletes them by itself; `agy conversations
  clean` does when run.
- Grok: `~/.grok/sessions/<directory>/<id>/`, with the conversation in
  `updates.jsonl` and `chat_history.jsonl`. It deletes idle sessions only where
  `storage.cleanup_ttl_days` is set, which it is not by default.

## Sessions into memory

A source of type `claude-code` or `codex`, installed from the signed registry
and run on the person's computer, reads the tool's transcripts as chat
documents: what the person asked and what the session answered, not the
commands it ran. They are searchable like any document, the dream files what
they taught, and each unit keeps the session's id and working directory, which
is how the last session in a directory is found (migration 0156 indexes them by
directory). A source asked to read again now goes ahead of the computer's
other sources.

## Memory into sessions

`teanode hook install antigravity` adds a named group to
`~/.gemini/config/hooks.json` and installs the team skill for the CLI.
`SessionStart` supplies checkout memory. `PreInvocation` recalls memory
once per changed prompt, even if the server is unreachable. Both return system messages through
`injectSteps`. The hooks file is shared across Antigravity surfaces.
`teanode hook uninstall antigravity` removes TeaNode's handlers and skill.

`teanode hook install claude-code|codex` (`internal/cmd/hook.go`) adds hooks
for five events: `SessionStart` (30 seconds), `UserPromptSubmit` (15), `Stop`
and `PreCompact` (10), and `SessionEnd` (3, the most Codex allows). What they
print is wrapped in `<teanode-memory>` and decided by `internal/agent/coding.go`:

- **SessionStart:** the checkout's project pages with their liveliest facts,
  and the last session held in that directory or checkout: its title, the
  person's last three requests and the start of its last answer, read from
  the stored transcript rather than written by a model.
- **UserPromptSubmit:** the recall a turn does, kept while recall chooses to
  the checkout's project, the pages under it, what it links to by a stated
  link, and lessons at a similarity of at least 0.45. A fact is shown once, and
  again only after a compaction: what was shown is still in the session's
  context, and every call reads it again. Nothing is shown for a prompt under
  three words, a slash command, or what arrives by itself (a finished
  background task, a line TeaNode typed).
- **Stop, PreCompact, SessionEnd:** `CaptureAgentCodingSession` asks the
  computer's source of that tool's type to read again now.

The checkout is found from the profile's "The checkout is at ... on ..." line
on the session's own computer, else by the git remotes against the profile's
"Lives at" line, with the commit memory read it at. A hook never fails the
tool: it exits 0, shows nothing, and writes what went wrong to `hook.log` in
the user's cache directory. The same blocks are on the memory tool's
`checkout` action, the API (`ReadAgentCodingContext`,
`RecallAgentCodingMemory`), `teanode agent memory checkout`, the Recall
dialog and the iPhone's Coding menu ("What a session sees"). Reading a
computer's new sessions now, which the hooks ask after each answer, is the
memory tool's `capture` action, `CaptureAgentCodingSession`, `teanode agent
memory capture`, "Read new sessions" on the Coding page and the iPhone's
Coding menu. The decision is
`docs/decisions/20261009-coding-sessions-are-shown-memory-by-hooks.md`.

## The agent into sessions

The program on each computer watches herdr's socket, recognizes the forms a
session draws for a question, an approval and a plan, and reports them to the
server. The `herdr` tool, the Herdr sessions card and `teanode computer herdr`
list sessions, read their history or screen, type into a pane, answer a
question, watch a session until its turn ends, and open or close one. A
question is shown where the session is: the Coding page lists the sessions
that ask first, with the question and its options, and the rail's Coding row
and the iPhone's Coding row count them. The person's phones are told, as a
"Questions for you" notification (`herdr_question`, filtered by the phone's
`question` kind) naming the session and its computer, and tapping it opens
that session on the iPhone's Coding screen, at its question. Nothing is
written into a conversation. Older conversations keep the question cards
they had. The answer is pressed only after the screen is read again.
The decision is
`docs/decisions/20261008-the-agent-works-in-the-persons-herdr-sessions.md`.

A turn shows the pictures it holds and the files it named
(`internal/computer/herdr_turn_files.go`). A picture is one a tool answered
with or the person pasted, kept in the history file itself (Claude Code's
`image` blocks, Codex's `input_image`). A file is one on the computer that a
tool was given by path, or a PDF, picture, video or sound named in a command,
a tool's answer or the agent's words; it is listed only while it is there,
under 64 MB, and outside the folders that hold keys (`.ssh`, `.gnupg`, `.aws`,
`.secrets`, `.password-store`). A read carries each one's name, type, size and
an opaque reference, never its bytes. The reference names the history line
(where it begins, and a hash of it), so reading it back reads that one line
again and serves only what the session itself named. The bytes leave the
computer only when one is looked at: `herdr_file`, behind the route
`/api/v1/agent/herdr/file` (whole, or with `thumbnail=1` a JPEG of at most 480
pixels a side), `ReadAgentHerdrFile`, `teanode computer herdr file` and the
tool's `file` action. The server keeps a file it served for a few minutes in
memory, so a video's ranges are not each read from the computer again, and
nowhere else. The Coding page, the iPhone and Android show the previews as
they scroll into view, open a picture in the lightbox (Quick Look on the
iPhone) and a file in place.

The session's **Files** view shows recent files and artifacts, newest
first. It displays creation and modification dates when storage provides
them. TeaNode checks ownership of hosted artifacts and opens them through
its attachment viewer. In **Turns**, the session menu can hide tool
calls. Earlier pages start before the oldest turn already loaded. New
activity can arrive while someone reads an earlier page.

A prompt typed through TeaNode shows at once as a queued turn of the person's:
a session at work writes a prompt to its history only when it takes it, at its
next step. The program remembers what it typed, by pane, and a read of the
newest turns adds each one the history does not hold yet. It goes when a turn
of the person's holds its words, when the session has sat idle two minutes
after it, or after half an hour.

A Claude Code session hands parts of a request to agents of its own, and an
agent can start agents under it. The `subagents` action (the herdr tool's,
`ReadAgentHerdrSubagents`, `teanode computer herdr subagents`) shows them as a
tree: each agent's kind, one-line task, model, whether it runs, is done or was
stopped, how long it ran, and the tools it used, with the agent that started
it named. The program reads them from the files Claude Code writes beside the
session's history (`<session id>/subagents/`), so it needs no hook and sees
agents started before it looked. Codex records the parent conversation and
each child thread in separate history files. The list covers agents used
for the latest request and any still running from earlier. The first page
holds the newest 100. Older versions of Claude Code never
write that an agent finished, so one without that mark is done when its last
reply ended its turn, and running while it is still being written, for 30
minutes after a reply that called a tool (nothing is written while a build or
a test suite runs), or while the session works or asks. It is stopped
otherwise. An agent interrupted mid-tool by a version that writes no stop
mark shows as running for up to 30 minutes, or while the session works on the
same request. One started for an earlier request runs only by its own signs.
In Claude Code, anything the person types to the session starts a new
request. A session without a history file answers with an empty tree.

The three are independent. Hooks need no herdr, herdr needs no hooks, and
without a transcript source the hooks still show what was filed before.
