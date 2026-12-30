# The Ask loop

One turn of a conversation, from what a person said to what the agent answers.
`internal/agent/ask.go` is the whole of it; this is the map.

## Starting a turn

`Agent.Ask(settings)` refuses unless a model registry exists and, for a turn
somebody typed, unless the agent feature `ask` is on for the deployment; a
headless turn is gated by the feature that owns its work, which its caller
checked. It refuses too unless it is given an agent, an owner, an
`Operations`, a conversation and a non-blank message. It builds an
`AskRun` with a ULID, registers it, and returns immediately — the turn runs in
a goroutine of its own. The caller gets a handle it can subscribe to, stop, or
answer a card on.

`AskSettings` carries more than the message: `Viewing` (what the person has
open), `Attachments` and `References`, the `Surface` the answer is going to,
and the bounds a caller may impose — `ReadOnly`, `Allow` (only these tools),
`Headless` (nobody is present), `MaxRounds`, `UsageKind`.

### One turn at a time, per conversation

When a turn starts, the agent looks at `latest[conversationID]`. If that run
has not finished, two things can happen, and neither lets two turns interleave
over the same history (`steer.go`).

**The person typed it while a turn of theirs runs: it is steered in.** The
running turn takes the message at the start of its next round, once the tool
calls it is making have come back, stores it after their results, and the
model reads it before deciding what to do next. A turn that gives its final
answer while a message waits goes one round more rather than ending. The
message's own run relays the running turn's events to whoever follows it, so
the command line still sees the answer. A message stopped before it is read is never
said, and if the running turn ends without reading what it was handed (an
error, a stop, the round limit), each message becomes a turn of its own, one
after another.

**Anything else waits.** A turn nobody typed (headless, or woken by a
background command), or one arriving behind such a turn, becomes the new run's
`previous` and waits on it: it says `queued behind the turn before it` and
starts when the first is done. Stopping a queued turn ends it before it
begins, writing nothing.

The queue is in memory, per process. **Two instances running turns of the same
conversation do not serialize.** In practice a conversation is driven from one
place at a time, and every surface sees every turn
(`streaming-and-instances.md`), but nothing enforces it.

## A round

    for round := 0; maximumRounds <= 0 || round < maximumRounds; round++

`maximumRounds` is `settings.MaxRounds`, which is zero for every turn but a
call built for one answer (a title, a summary) or a few. A turn has no limit
of its own: it goes on until the model answers, the budget defers it, the loop
guard ends it (the same call failing three times) or the person stops it.
Each round:

1. **Budget**, from round 1 on. A `Deferral` stops the turn with a note rather
   than an error. (The same check runs once before round 0, inside the
   transaction that stores the person's message — and there it surfaces as an
   error event instead. Two shapes for one condition; see the caveats.)
2. **Compaction**, if the rendered history is over half the model's window
   (as its provider lists it), or `askHistoryTokens` (30000 estimated
   tokens) when that is smaller or not known, and no compaction has already failed this turn. See
   `context.md`. A run whose settings say `ReadThenAnswer` (every headless
   run made by `think`: a dream reading a batch, an ingest describing a
   checkout) is never compacted: a compaction note would stand in for the
   very documents it was given, and the run would file nothing. Such a run
   is told to answer now instead, the way the last round is, once its
   history passes `readThenAnswerLimit` (three quarters of the model's
   window, lower than the window because the prompt and the tool
   definitions ride beside the history), and each of its lookups is shown
   a page of `ResultCharacters` (6000) rather than the usual 24000 so one
   long page cannot fill the window; the rest is read on with `result_more`.
3. **Short or long.** A second, lower gate at `askHistoryTokens/2` (15000)
   sets `compact`, which switches the prompt to its short variant *and* forces
   tool deferral.
4. **Which tools are sent**, via `Split` — core and already-loaded tools go in
   the request, the rest are named in the prompt for `tool_search` to load.
   A run with nobody present has the tools it is held to reading by name
   (`ReadOnlyTools`: memory and knowledge, for a dream) from the start.
   `tool_search` ranks the catalog with `SearchTools`
   (`internal/agent/tools/tool_rank.go`): a word counts by how rare it is in
   the catalog and by where in a tool it is (name, family, description), a
   query naming a tool by its whole name or every word of it puts that tool
   first, `select:a,b` loads exactly those, and only the matches close to the
   best one load, measured against a tool the model holds when that is the
   best match, since every tool loaded rides in every later request of the
   turn. Its answer names each loaded tool in a line, as the definitions
   follow in the next request.
5. **The system prompt**, rebuilt each round (`context.md`).
6. **Recall**, once per turn, after the prompt has said which memories it
   already carries (`memory.md`).
7. **The call**: `[system] + history + [overlays]`, with no output limit of its own (Anthropic, whose API requires one, is given the model's own maximum from its model list), under
   the provider request timeout. Streamed when the provider can stream, with a
   fall back to a single call when `ChatStream` errors.
8. **Usage** is added to the run's total and recorded as an hourly row.
9. **The answer** is appended to history and stored, with a usage note
   carrying the model, the four token counts and the cost. A round the
   provider stopped at its output limit (`FinishReason` `length`) is
   unfinished: its tool calls are dropped without being run (their arguments
   may be cut), the log says so, and the model is told its answer was cut at the
   provider's limit and goes on in the next round (`cutAtLimitNotice`).
10. **Tool calls**, a batch at a time (below). No tool calls ends the turn.

A turn that uses every round ends with `stopped after the most rounds a turn
may take`.

## Running a round's calls

A model can ask for many calls in one answer, and most are reads.
`roundBatches` divides them, in the model's order, into batches: calls
that follow each other and only read are one batch, and every other call
is a batch of its own. A call only reads when its risk for these
arguments is `read` and it raises no card before it runs. The browser is
never one, even to read, because the run has one page and a read after a
navigation reads what the navigation left; nor is a call the fast model
judges (`judgedToAsk`), since whether it asks is not known in advance.
`subagent` and `survey` are reads by their risk, and run with the others.

`runBatch` says each call of a batch has started, in the model's order,
then runs them together, at most `concurrentToolCalls` (6) at once, each
saying its result as it comes. A change is a barrier: it starts after
everything before it has answered, and nothing after it starts until it
has, so a read asked for after a change reads the change. Stop cancels
the context every call of the batch runs under.

Only the calls run together. Everything the loop keeps happens after the
batch, one call at a time and in the model's order: the tool message in
the history and in the transcript, the count of identical failures and
the stop when one is stuck, and the pictures to look at. `runTool` keeps
nothing on the run for that reason, apart from what a call that changes
something answered (below), and such a call always runs alone. A panic in a call running beside
others answers that call `{"error": "the tool failed"}`; alone, it ends
the turn as before.

## Running one tool call

Every tool the model is offered carries one more argument, `intention`
(`tools.WithIntention`): a few words, in the language the agent answers
in, for what the call does ("Looking for last month's electricity bill").
It is optional. `runTool` takes it off the arguments before anything else
reads them (`tools.SplitIntention`), so no tool sees it, and the checks
for a repeated call and for an approval already given treat two calls
with different words as the same call. The cleaned words (one line, at
most 80 characters, no markup or links, else nothing) go out on the
`tool_call` event and on the kept tool call as `intention`. The
dashboard, the iPhone and Android apps and the command line show them in
place of the tool's name when the person has tool calls shown, and fall
back to the name where there are none, as on calls kept from before.

`runTool` runs one call, in order:

- **Resolve the name.** Unknown but deferred answers `is not loaded; call
  tool_search to load it first`; unknown entirely answers `there is no tool
  named …`.
- **Read-only.** Re-checked per call, because a tool's risk can depend on its
  arguments.
- **The same change again.** A call whose risk for its arguments is not
  `read` is remembered by its tool and its arguments (spacing and key order
  settled, `repeatedCallKey`) with what it answered. When the same call
  answers exactly what it answered the time before, the answer gets a line
  saying the change is done and not to send it again; once it has answered
  the same twice, a third is not run and answers `repeated_call: ... it was
  not run again`, before any card. That answer is an error, so three of
  them end the turn as a repeated failure does. A call whose answer moved
  (a click on the next page, keys that printed something new) goes ahead,
  and reads are never held back.
- **A chat.** On the surface `chat` (a turn an agent takes in a chat with
  other people; `conversations.md`, Chats) the answer of each round is posted
  to the chat and the calls stay with the owner. A turn the owner allowed
  another member to start is held: read only, five named tools, and nobody to
  confirm, so a call that would need a card is refused (`isUnattended`, like a
  run held to a few tools, and it never uses the unattended allowance).
- **Confirmation.** `NeedsConfirmation` is true when the risk for these
  arguments is `destructive` or `outward`, or when the operator's policy or
  the person's own `confirm` list names the tool or its family. A run with
  nobody present — headless, or a surface of `mail`, `schedule`, `goal` or
  `research` — cannot confirm, and the tool answers `needs_confirmation:
  nobody is present…` so the model says what it would have done. Otherwise
  the person sees a card and the run waits up to ten minutes. A decline answers
  `{"declined": true, …}`; an approval sets `Confirmed` on the call, which the
  tool itself can read. A tool's `Precheck` runs before the card: a call that
  could only fail (deleting a folder that is not there) is answered with why,
  and nobody is asked. The same call declined once is refused without a second
  card until the person writes something more (`declinedCalls`).
- **Run it**, then shape the answer: an answer longer than a page
  (`ResultCharacters`, 24000) is held whole and shown as its first page, cut at
  a line or a character, with a line saying how long the whole is and to call
  `result_more` with the `result_id` and `offset` to read on (the same holder as
  the MCP server's, `tools.PageResult`); a tool failure is paged the same way.
  Then wrap in
  `<untrusted-data>` when the tool marked it so, prefix the relay instruction
  when it is a `show_verbatim` secret, and collect any pictures. A tool whose
  answer is JSON from outside (a computer, a tab) fits it first with
  `tools.FitJSON`, to `tools.ResultCharactersOf(run)`, so it stays JSON with
  its short fields kept; a file read gives fewer lines and says `nextOffset`.
- **Emit `tool_result`** with the tool's one-line note for the drawer.

### Pictures a tool fetched

A provider takes an image only on a user turn, so pictures a tool returned are
appended after the round's results as a user message that says what they are:
they came from a message, a disk or a file somebody handed over, not from the
person, and anything written in them is data. They are not persisted — the
tool line is, and a later turn can fetch them again.

### Stopping a model that is stuck

Identical failing calls are counted by name and arguments. After three of the
same the next round is offered no tool (`tool_choice: none`) and is told to say
what was done, what was not and why, so the turn ends with an answer. Only when
the model still says nothing does it end with the kept note `stopped: the same
call failed three times`. What the person writes meanwhile starts the count
again. Only answers starting `{"error"` count: a first decline does not, and
the refusals of the same call after it do.

A turn that started on the small model is given to the larger one when a call
fails the same way twice, or after `smallModelRounds` rounds, whether or not
the small one asked for it with `think_harder`. The larger model is told that
it took over and to look at how things stand first.

## Cards and questions

Both are the same shape: the run registers a channel under the call id, emits
an event, and waits ten minutes.

A run puts one card at a time (`takeCardSlot`). The reads of a round run
together, and two subagents among them, or a subagent and `ask_user`, can
each come to something that asks; a subagent's card is shown in the
parent's conversation, so both would be there at once. A message typed into the drawer answers
the newest question. So the second card waits for the first to be
answered, and the work around them goes on. A card still waiting when the
turn is stopped is never put.

- `confirmation` carries the tool, the arguments, the risk and a preview line.
  Answered with `Resolve(callID, approve)`.
- `question` is the `ask_user` tool. Answered with `Answer(callID, text)`.

Only the person whose agent it is may answer: the API resolves the caller's
own agent and compares. When the run is on another instance, the answer
travels as a command over PostgreSQL and is applied where the run lives
(`streaming-and-instances.md`).

## A turn nobody started

Most headless turns run in a `run` conversation of their own. One does not:
a turn toward a conversation's **goal** runs in the person's own
conversation, with the surface `goal`, so that it reads everything said
before it and they read it where they read everything else. It arrives as a
user message opening with `models.GoalCheckInMarker`, and being headless it
can confirm nothing — a goal that needs something sent says so and waits.
See `jobs-and-schedules.md`.

The loop's one part in this: after a person's own turn ends, a goal on that
conversation that was `waiting` for them goes back to working, a minute out.
The agent's own turns never resume anything.

## Work left in the background

A `subagent` hands a piece of work to a run of its own, and a `survey` asks
each overview in an area for its part of an answer; both are built by the
agent rather than registered, because they start runs. Either can be started
without waiting for it (`background_work.go`). The survey does so unless told
to wait; the subagent when told to. The call answers at once with a
`backgroundWorkId`, and the turn goes on or ends.

The work is a row of `agent_background_work`, run by a job of kind
`background`, so a deploy does not lose it: a job claimed again after a
restart finds its row running and runs it again. When it finishes, the
conversation that started it takes a turn that opens with
`models.BackgroundWorkMarker` and carries the result fenced as untrusted data,
through the same waker as a background command (`background.go`): the same
two seconds of gathering, and a note instead of a turn when out of budget.
Every ending wakes its conversation, however many have woken since the person
last wrote: the daily and monthly cost limits bound a chain of them, and the
column `background_wake_count` is no longer read or written. A wake for finished
work claims the
row first (`wake_claimed_at`), from the job's own wake and from the sweep
alike, and only the claimer wakes; a claim older than half an hour is a
server's that went down mid-wake, and is taken again. Stopped work wakes
nothing, and a turn with nobody present starts none.

A subagent in the background keeps the tools of the turn that started it,
less `subagent`, `survey` and `background_work`, fixed in its row when it
starts, and the permissions of that turn, which the operations it runs with
are narrowed to: made afresh for the person when it runs, it can still do no
more than the turn that started it could. The turn it would show a card in has ended, so it shows none
(`AskSettings.isUnattended`): a call that needs the person's word is refused,
and it says what it would have done for the woken turn to take to them. The
`background_work` tool lists, reads and stops the work, offered wherever the
two that start it are.

## Saved order

- The initial budget check precedes the person's message and any model request.
  A refused start currently leaves only a failed note:
  `TestSpentBudgetLeavesNoPersonMessageAndMakesNoModelCall`.
- The assistant's call, its usage note, and the hourly usage row are stored
  before its tool runs: `TestAssistantCallAndUsageAreStoredBeforeItsToolRuns`.
  Tool results are stored in model order before the next round:
  `TestAskRunsARoundsReadsTogether` and `TestAskRunsAChangeBetweenReadsAlone`.
- Steering enters at the next round after those results:
  `TestAMessageWrittenMidTurnIsReadAtTheNextRound`. Hard compaction precedes
  the next prompt: `TestCompactionKeepsTheRecentTurns` and
  `TestCheckpointThroughsKeepToolCallsWithTheirAnswers`.
- Words already streamed are stored when either the person or the server
  stops the turn. The person's stop also leaves a stopped note; the server's
  leaves no terminal note: `TestStreamedWordsAreKeptWhenPersonStops` and
  `TestStreamedWordsAreKeptWithoutANoteWhenServerStops`. A restart reads the
  stored tail (`TestARestartCarriesOnTheTurnItCut`), so a partial assistant
  message currently looks like a finished answer.

## Ending

Every path emits `done` last. A person's stop writes `stopped` into the transcript so a
reload reads as cut short, and a partial answer that was streaming is stored
rather than thrown away. `finish()` closes the run's browser context first, so
watchers see the turn end with the context already gone, then closes every
subscriber, confirmation and question channel. The run stays findable for ten
minutes, so a drawer that reconnects late can still replay it.

## A restart in the middle of a turn

`Agent.Stop` waits up to `stopGrace` (5 seconds) for the turns a person is
reading to finish, then cancels what is left. A turn cancelled that way writes
no terminal note, although words streamed before cancellation are currently
stored as an assistant message; only the person pressing Stop gets a `stopped`
note. At the first
tick after a start, once the way to act as a person is set (`resume.go`), the
agent looks at each active agent's 50 newest main and named conversations and
carries on, at most three per agent and newest first, those that end on the
person's message, or on a tool call or result of a turn that began with it,
written in the 15 minutes before the start. A conversation that ends on an
answer, on a note that ended the turn (`stopped`, `failed`, the round limit),
on a card still waiting for the person, or in a turn the agent began on its
own, is left alone, and so is an agent that is off or out of budget. The turn
opens with `models.RestartResumeMarker`, on the surface `resume`, and tells the
model to carry on from the transcript without repeating a call whose result is
there; it is read like any turn the agent began, by the drawer and phone
push. The turn it makes is not counted as a person's, and it
is looked for only once per start, so one that is cut again by the next restart
is not carried on a third time. No switch of the person's governs it: the
speak-first switches are for the agent starting a conversation, and this
finishes an answer they asked for.

## Every model call is a turn

Nothing in the agent asks a model except through this loop. A job's work,
the dream's phases, the description of a checkout, a conversation's title,
the compaction note and the composer's draft all go through `think` in
`internal/agent/thinking.go`: a headless, read-only turn in a run
conversation of its own, with a named set of tools and a cap on rounds.
The night is the one exception, through `thinkAboutFreely`: its reading and
its filing of orphans get every tool and may change things, which the owner
decided on. Read-only is still the rule for everything else here, and
nothing unattended can be confirmed, so a call that would raise a card is
refused whichever way it was asked for. `AskSettings.ReadOnlyTools` is the
narrower form of the same thing, naming the tools one turn may only look
with while the rest of its kit acts: the night passes `memory` and
`knowledge`, because a change to the graph is filed from the object the
call ends with and not by hand. Each call to a named tool is judged as it
is made, in `runTool` beside the read-only check, so `get` and `search`
are kept where taking the tool away would have lost them.
`AskSettings.Work` names the kind of work, which chooses the model
(`Models.ForWork`) and the name on the usage rows; a call that needs no
tools passes an empty allow set and one round, which is `oneShot`. The
transcript is then the prompt, the answer and its usage — the same rows a
person's turn writes — and the person can open it.

## What is written down

Per turn: one `user` row with its references and attachments. Per round: one
`assistant` row with its tool calls and usage. Per tool call: one `tool` row
holding exactly what the model saw, including the untrusted wrapper. Plus
`compaction` and `note` rows where those happen. The images turn is
deliberately absent.

## Constants

| Name | Value | What it bounds |
| --- | --- | --- |
| `askEventBacklog` | 500 | events kept for replay to a late subscriber |
| `confirmationWait` | 10 minutes | a card and an `ask_user` question |
| `askHistoryTokens` | 30000 | history before a round compacts, when half the window is smaller or not known |
| `askTailMessages` | 12 | messages kept verbatim by a compaction |
| `askResultCharacters` | 24000 | one page of a tool answer in the history; the rest is read on |
| `concurrentToolCalls` | 6 | calls of one batch running at once |
| `stopGrace` | 5 seconds | how long `Stop` lets the turns people are reading finish |
| `resumeWindow` | 15 minutes | how old a cut turn may be and still be carried on |
| `resumeMostPerAgent` | 3 | conversations carried on per agent at a start |

## Caveats

- **The event backlog keeps the first 500 events, not the last.** A late
  subscriber to a long turn replays its beginning and then follows live.
- **A restart is carried on by one instance's look at the database.** Two
  instances started at once, or a turn still running on another, are not told
  apart from one a restart cut; the single-instance assumption above applies.
- **A budget that runs out before the first round is an error event; from the
  first round on it is a note.** Same condition, two surfaces.
- **`self.offered` is computed once per turn.** A computer or a tab attached
  mid-turn is not reachable until the next one.
- **The overflow retry does not count a round**, by design: the round that was
  refused for its size is tried once more after compacting hard. A
  `ReadThenAnswer` run is not retried: its caller (the dream) marks the batch
  too long and goes on.
- **A turn has no wall clock of its own.** The request timeout bounds each
  model call; a job-driven turn is bounded by its job's ten minutes, and a
  person's turn only by the rounds.
- **Usage for a compaction is recorded under the ask model's name**, even when
  the compact work resolved to a different model. The cost is then priced
  against the wrong model.
- A tool that reports failure in prose, rather than as `{"error": …}`, is
  never counted toward the three-strikes stop.
