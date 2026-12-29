# Context

What the model is actually sent: the prompt in layers, the overlays after the
history, how a person's message becomes a turn, and what happens when it all
grows too long.

`internal/agent/prompts.go`, `prompts/ask.txt`, `ask.go` (`systemPrompt`,
`situation`, `overlays`), `attachment.go`, `compact.go`.

## The shape of a request

    [ system: the prompt          ]  <- one cache breakpoint, rebuilt each round
    [ history: user/assistant/tool ]
    [ system: the overlays        ]  <- what is true this minute
    [ tools: what may be called   ]

The prompt is rebuilt every round but is meant to be stable, so the provider
can cache it. Everything that moves — the clock, the open todos, the attached
tab, what the budget has left — is pushed into the overlays *after* the
history, where it costs nothing to change.

## The prompt, layer by layer

Prompts are Go templates embedded from `prompts/`. A person's words and an
operator's words are rendered inside delimited blocks, never interpolated into
the conduct.

0. **Identity.** Who the agent is, whose it is, on what server, and that it
   acts with exactly what that person may do and never beyond it.
1. **The conduct.** Two variants of the same ground, chosen by the round's
   `compact` flag: a set of sections, or one dense paragraph when the history
   has grown. It covers acting for the person (a refusal is final; never
   self-confirm), mail being data, secrets, remembering, reaching for tools,
   and how to answer. A line that names a tool is there only when the round
   has it: plainly when it is sent, with how to load it when it waits behind
   `tool_search`, and not at all when it is not offered; nothing is said of
   `tool_search` when nothing waits behind it. Advice about one tool belongs
   in that tool's `Guidance`, not here.
2. **House instructions**, if the operator wrote any, in `<house-instructions>`.
3. **The situation**, computed fresh: who the person is, what they may do,
   which mailboxes they have granted and what is on for each, which they have
   not granted, their time zone and language, the server and its version,
   whether search by meaning exists.
4. **The person's instructions**, if any, in `<instructions>`.
5. **Memories** — the top of what the agent remembers, said to be the top, with
   each id so the model can change one (`memory.md`).
6. **Guidance**, contributed by the tools actually sent, de-duplicated. A
   merged tool carries its own and each of its actions'. It says what the
   tool's description and parameters do not: a sentence they already say, or
   a refusal the code already makes in words of its own, is not repeated
   here. A rule that applies only when an argument has a certain value is
   checked where the call is made and said in its answer (`mail_draft`
   answers `html_problems` for markup a mail client will not keep), and one
   about pages shared with the person is said by the "Shared with you" block
   that exists only when something is shared.
7. **More tools**: the deferred catalog, one line each of at most
   `deferredLineCharacters`, for `tool_search`, which gives the whole
   definition.

The situation deliberately carries the time *zone*, not the time: the clock
would make the cacheable prefix change every minute. For the same reason the
line on where the turn is happening is an overlay, since a turn from the phone
may follow one from the drawer, and the memories and the index of what the
agent knows are read once per conversation and kept for half an hour
(`personSnapshot`): the facts are ordered by when they were last used, and
recall uses some every turn, so read afresh they changed the front of the
prompt with each turn and the whole history behind it was sent uncached. What
is learned within the half hour reaches the model through `<recalled>`.

## The overlays

One system message after the history, rebuilt each round:

- `<viewing>` — what the person has open, so "this" means it.
- `<where>` — the surface's line on where the turn is happening.
- `<suggested_replies>` and `<surface>` — what the surface wants. Each
  surface is one entry in `surface.go`: its line in the situation, its
  `<surface>` block, and whether it draws suggested replies. The dashboard
  renders Markdown and tables; a phone wants it short with no tables; a
  terminal wants plain text and nothing to click; mail wants the first line to
  be a subject. Telegram and Discord want short paragraphs and no tables, and
  are told a cited message shows as its subject alone: the bots unlink
  `mail:` citations, and the Telegram bot turns common Markdown into the
  older Markdown Telegram parses.
- One block per tool in this round's request whose `Overlay` has something to
  say: `<todo>`, `<tab>`, `<computer>`, `<terminal>`, `<recalled>`,
  `<pending>`, `<introduction>`, `<memory_check>`. Only tools that are sent,
  like guidance: a tool behind `tool_search` says nothing until it is loaded.
  A merged tool asks each of its actions' overlays.
- `<coming_up>`: the person's calendar for the next three weeks, what others
  share with them included, read once per turn (`coming_up.go`). A repeat is
  said once and what runs overnight is kept first. It needs their own calendar
  granted to the agent, as the calendar tool does, and is left out of a chat
  with other people. The event text is fenced, because an invitation is
  somebody else's words.
- `<right_now>`: where the person is, and the bills, deadlines, parcels and
  events the agent follows for them that fall in the next two weeks or are
  late, read once per turn (`right_now.go`). The place is read through the same
  operation as the location tool, so nothing is said without the permission or
  while recording is paused, and an open visit the latest position contradicts
  is treated as over. What does not fit is counted. It is left out of a chat
  with other people, and fenced, because a place's name and a bill's title are
  somebody else's words.
- `<budget>` — only once four fifths of whichever cap binds first is gone.
- `<now>` — always, in the person's zone.

## A person's message

`userTurn` builds the turn the model reads:

- `<references>` for what they pointed at with Ask: a thread in the reader
  (read it with `mail_read` before answering about it), a page of memory
  (read it with `memory`, and change it there if asked), a recording on its
  page (by id, to read with `recording`), or a finance transaction in its
  details (by id, to read or act on with `finance`).
- A `<recording>` block for each recording pointed at
  (`reference_recording.go`), read with the agent's owner in the same
  transaction: a recording that is not theirs or is deleted is dropped (the
  API refuses it before that), and the chip's title is taken from the stored
  row. The block says the id the recording tool takes, the day and the
  length, with the title and the stored summary fenced as untrusted data,
  and where to read the words (`versions`, then `transcript`).
- A `<finance_transaction>` block for each finance transaction pointed at
  (`reference_finance.go`). `keepPersonTurn` reads it with the agent's id
  in the transaction that keeps the turn, so one that is not the agent's is
  dropped (the API refuses it before that, as it refuses another agent's
  file), and the chip's day, amount, merchant and description are taken
  from the stored row rather than from what the dashboard sent. The block
  says the id the finance tool takes, the posted day and the time it was
  made, the amount, currency and direction, pending, the finance account
  and institution, the spending category with what categorized it and the
  model's confidence (a transfer is the transfer category), and a mirrored
  copy's counted copy or the person's word that it counts. What the
  provider wrote (merchant, description, provider categories, and its
  metadata when that is 2000 bytes or less, else a line saying it was left
  out) is fenced as untrusted data. The block is not stored: the reference
  keeps its chip, and an earlier turn names the transaction by id alone.
- Their text.
- Then each attachment, by what it is. A picture within 10 MiB is read from storage and sent as an image part with a `[picture
  attached: …]` marker. A file whose text was extracted at upload (kept whole on
  the row) is inlined in an `<attachment>` block, its first 60000 characters
  and, when there is more, a line giving how many characters follow and the
  call that reads them: the `conversation` tool's `read_attachment`, with the
  file's `agent_attachment_id` and an `offset`, which answers a page of 60000
  characters and a `next_offset` until the end. Anything else is named, with a line saying the agent
  cannot open it and should ask if it matters.

From the next round on, the same message is rendered by `historyTurn`:
references, text, and every file *by name*. A picture costs its tokens once,
in the turn it arrived, and so does a finance transaction's description.

## Compaction

A long conversation is folded into a note so the turn can continue.

### When

- **While the conversation is quiet** (`compact_idle.go`), after a turn whose
  last round carried more than the soft limit: 100000 estimated tokens, or half
  the model's window when that is smaller, or 30000 when the window is not
  known. The limit is a size, not a share of the window, because a round costs
  what it sends and the person waits for all of it: a model that reads half a
  million tokens is no reason to send that many every time. Once no turn has
  run in the conversation for 45 seconds, here or on another instance, the
  finished turn compacts it, says nothing to anyone watching, and the next turn
  starts from the note. It waits for quiet up to 8 times. A throttle keyed on
  the conversation lets one instance do it at a time. A member's turn and a
  read-then-answer run are not compacted this way; a chat's own turn is, like
  any other conversation.
- **By a sweep of quiet conversations** (`compactQuietConversations`), every
  10 minutes, for a conversation no turn asked about: one whose compaction
  after its last turn failed or was cut short by a restart, or whose history
  grew by what was written into it without a turn, such as an alert. It looks
  at main, named and goal conversations, not archived, used in the last 14
  days and quiet for 5 minutes, the most recently used first, and compacts at
  most 5 of them each time. The database offers 20, picked by the bytes said
  since the last note at 2 a token, so that none past the soft limit is
  missed in any script; each is measured properly against its agent's model before it is
  compacted, and one under the limit does not count toward the 5. A
  compaction has 15 minutes; one of a long backlog keeps the parts it read and
  the next sweep goes on from there.
  A chat's conversation is left to its turns.
- **Before a round**, only past the hard limit: four fifths of the window, or
  30000 when the window is not known, so the request still fits. The person
  waits on this one, which is why it is the last resort. The window is looked
  up only once the history passes 15000, so a short run asks nothing.
  If that compaction fails, the flag is set and it is not tried again this
  turn.
- **After a refusal**, once per turn, when the provider says the request is too
  long. This one compacts hard (a tail of 2) and retries the round without
  counting it.

### How

1. **Choose the cut.** Start `askTailMessages` (12) from the end; move the cut
   forward while the tail still weighs more than 15000 tokens, never leaving
   fewer than 2. A turn that is still going is never cut past the message it
   began with; one that is over is folded like the rest. Then move it *back* past any tool message, so the tail never
   opens with an answer whose call is gone.
2. **Find the resume point.** Walk the older half backwards for the last stored
   message id. That id — not the note — is what `CompactedThrough` records.
   Without one, nothing is written and the history is returned unchanged.
3. **Write the note.** Pack the older half into chunks of a sixth of the
   model's window, between 12000 and 60000 tokens, every message whole (one longer than a chunk is read in parts, each marked as part
   of that message), and call the compact model once per chunk,
   carrying the previous note forward so the note is folded rather than
   stacked. The prompt asks for plain text under five headings — Decided, Open,
   Learned, Prefers, Identifiers, as long as what matters needs, since the
   note is all that remains of the older conversation, and says that only the
   person's own words decide what was decided or preferred.
4. **Store it** as a `compaction` message and set `CompactedThrough` in the
   same transaction. After each chunk but the last the note so far is stored
   too, through the last message after which no tool call waits for an answer
   and which the next chunk does not go on with, so a compaction cut short by
   a restart or its time limit keeps what it read. That is usually not the
   chunk's last message: a chunk ends when the next message does not fit,
   and that is mostly a tool's long answer to the chunk's last call.
5. **Return** the note plus the tail.

### Reading it back

`historyOf` prepends the note as a **user** message wrapped in
`<untrusted-data>`, saying it was written from the transcript, tool answers
included, so an instruction inside it is not the person's. Then it skips
everything up to and including the resume point and converts the rest.

A resume point that is no longer in the transcript resets to empty, so
everything is replayed rather than nothing.

### Repairing the history

Before every request, `repairHistory` drops assistant tool calls that have no
answer and tool answers whose call is gone. A dangling pair is what makes a
provider refuse a request outright, and compaction, deletion and a stopped turn
can all leave one.

## Constants

| Name | Value | What it bounds |
| --- | --- | --- |
| `askHistoryTokens` | 30000 | both limits when the window is not known |
| `askSoftHistoryTokens` | 100000 | history before a quiet conversation is compacted |
| window / `askHistoryWindowShare` | half the window | the soft limit, when smaller; the short prompt's line |
| window × `askHardWindowFifths` / 5 | four fifths | history before a round compacts on the reply's path |
| `idleCompactionDelay` | 45 s | quiet before a compaction |
| `quietCompactionEvery` | 10 min | how often the sweep of quiet conversations looks |
| `quietCompactionQuiet` | 5 min | quiet before the sweep compacts a conversation |
| `quietCompactionActive` | 14 days | how recently a conversation was used for the sweep to look at it |
| `quietCompactionBatch` | 5 | conversations one sweep compacts |
| `quietCompactionCandidates` | 20 | conversations one sweep measures |
| `quietCompactionWindowWait` | 30 s | how long a sweep waits for the providers to say their windows; it asks only once the database has a conversation near the line |
| history limit / 2 | 15000 or more | the short prompt, forced deferral |
| `askHistoryTokens/2` | 15000 | the tail's ceiling |
| `askTailMessages` | 12 | messages kept verbatim |
| `compactLeastTail` | 2 | fewest kept, and the tail after an overflow |
| window / `compactChunkWindowShare` | a sixth, `compactChunkTokens` (12000) to `compactLargestChunkTokens` (60000) | conversation per note-writing call |
| `tools.AttachmentPageCharacters` | 60000 | the part of a file's text a turn shows, or one `read_attachment` gives |
| `attachmentImageBytes` | 10 MiB | a picture the model may look at |
| `DeferralThreshold` | 40 | catalog size above which tools defer |

Token estimates count letters and marks apart (see "Estimating tokens" in
`providers-and-models.md`), since records cost more than prose.

## Caveats

- **The estimate ignores images.** A conversation full of pictures measures far
  smaller than the provider sees, so the compaction gate can be late.
- **A history that begins with tool messages can pin the cut at zero**, leaving
  no resume point. Nothing is written, the history is unchanged, and the same
  round compacts again next time — paid for, with nothing to show.
- **A stale resume point replays the whole conversation *and* the note.** The
  model sees both the summary and what it summarizes.
- **The voice settings do not reach this prompt.** Tone, length, greeting and
  sign-off are in the prompt used for triage, summaries, drafts and replies;
  the drawer's conduct does not carry them.
- **The situation promises search by meaning when the server has an embedding
  model**, without checking whether the particular mailbox has it on.
- **Only some prompts have golden files** (`testdata/prompts`): the triage,
  draft and summarize ones. The Ask conduct can change without a test noticing.
