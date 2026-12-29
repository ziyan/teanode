# Conversations

Where everything the agent has said and done is kept.

`internal/models/insight.go`, `internal/db/database_insight.go`,
`internal/agent/describe.go`, `internal/agent/tools/conversation`; for chats
`internal/models/chat.go`, `internal/db/database_chat.go`,
`internal/api/v1api/apigraph/chat.go`, `internal/chat` (the hub that carries a
chat to its members), `internal/agent/chat.go`.

## Five kinds

- **main**: the one continuous conversation. There is exactly one per agent,
  made on demand. It is never deleted and never archived; it is compacted
  instead.
- **named**: a conversation kept apart, listed in the drawer's picker, which
  a person can rename, archive or delete.
- **run**: the transcript of a job nobody watched: a triage, a research pass,
  a scheduled run. Written so there is something to read afterwards.
- **goal**: the conversation of one goal, where the agent takes its turns
  toward it out of the person's sight; see A goal below.
- **chat**: a member's own conversation for a chat with other people in it;
  see Chats below. A member can archive it, with the agent on or off, and it
  leaves only their own list: `UpdateAgentConversation` sets `archived_at` on
  their row, the listing follows it as for a named conversation, and a new
  message does not bring it back. An archived chat is as quiet as one turned off:
  no phone notification for it (`NotifyChatMessage` skips a member whose
  conversation is archived), and it stays out of the unread count, which is
  read from the live list.

A person can make a named conversation the main one, which demotes the old main
to named; the command line does it with `teanode agent conversation main`.

A run transcript can be talked into. Opening one from the agent page and asking
a question starts an ordinary turn in it.

## What a message is

One row per user turn, per round's answer, and per tool result, oldest first,
with the tool calls and a usage note on the answer. Two other roles appear:
`note` for what a turn did beside answering (stopped, failed, looked into
carefully, a goal set or met), and `compaction` for the note that stands in
for everything before it (`context.md`). Neither is sent to a model.

A note has a kind (`models.AgentNoteKind`) in its `name`, and only its
detail in `content`: the goal, the reason, the count. The drawer words each
kind in the person's language, and `models.NoteText` words it in English
for the command line and the chat channels. A run's `note` event carries the
same `noteKind` and `noteDetail` beside the English `note`, and a
compaction says `compacting` while it writes and `compacted`, with the note
as its detail, when it is done. A note without a kind is prose, shown as
written.

Reading a conversation returns the **newest** page — a drawer opens at the end
— along with the conversation's open todos.

## A file sent to the main chat

Anything can send the person a file in their main chat: `share_file` with
`to: "main_chat"` from another conversation, from a run nobody is present for,
or from a program over MCP, and `teanode agent send-file` from a terminal
(`SendAgentFileToMainChat`). The file is a copy of its own
(`agent_attachment`, with `caption`, `sent_by` and `main_chat_queued_at`),
and `Agent.SendFileToMainChat` posts it as the four rows of a file the agent
handed over: a user line opening with `models.FileSentMarker` (`[file sent]`)
that names who sent it, an assistant line calling `share_file`, the tool line
with the file in the shape every client draws, and an assistant line with the
caption, or the file's name and who sent it. The marker is one of
`models.OwnTurnMarkers`, so the phone is notified of the last line and a
linked chat app is sent it with the file (`ListAgentOwnTurnFiles`). The
`file_sent` surface opens the drawer, as an alert's does.

Nothing is written into a turn in progress: a file sent while one runs in the
main chat waits, and the tick (`postWaitingFiles`) posts it when the turn
ends. It is marked posted in the transaction that writes it, so it is posted
once.

A program over MCP sends bytes it holds with `source: "upload"`: the answer's
`upload_url` (`PUT /api/v1/agent/attachments/{id}/upload?upload=…`) takes one
PUT within an hour, signed with the server's secret over a name of its own, so
an address that opens a file cannot replace one. The row waits with no bytes
(`message_id` `upload`) until they arrive, and one never uploaded goes with
the uploads nobody sent. A file is at most 100 MB (`config.MaxSentFileBytes`).

A page (HTML or SVG) sent this way is served inline in the artifact sandbox
and drawn in a frame, and a PDF inline in the browser's viewer; the same file
handed over in a conversation is still a download. The answer carries
`sent_by`, which is how a client tells the two apart.

## Reactions

The person and the agent can each put one reaction on a message somebody
said, as in a chat app: one or two emoji, replaced by reacting again and
taken away by reacting with nothing (`agent_message_reaction`, migration
0162). The person reacts from the drawer's hover actions, with
`ReactToAgentMessage`, or with `teanode agent react`; the agent with the
`react` action of the `conversation` tool, on the person's latest message
unless it names another (`message_id`, a message of the person's own conversations), without a card. A message of a
chat is named with `chat_message_id` instead, and that is outward, because everybody in the chat sees the reaction
under the agent's name, so it asks first; a chat message given as a `message_id` is turned back, saying to use
`chat_message_id`. Every change is a `reacted` event
on the conversation's feed (`streaming-and-instances.md`).

The agent does not leave the first reaction to its model, which often
skipped it. When a turn begins with the person's own message in a main,
named or goal conversation, on a surface that draws reactions (`hasReactions`
in `surface.go`: the drawer, the extension and the app, not a call, Siri, the
terminal or a run), `acknowledge.go` makes one small call with no tools on the
compact or ask model, beside the turn. It picks one of eight emoji, or none,
and stores it unless the agent has reacted already. The `react` action
replaces it, and is refused in a run's transcript, where nobody sees it.

A reaction starts no turn. The person sees it on the message. The model
gets changes in the trailing context with a few words of the message.
An acknowledgment needs no notice. The agent's own deliberate reaction is
already in its tool history. See `docs/planning/conversation-prefix.md` and
`docs/decisions/20261011-a-reaction-is-a-mark-on-a-message-and-starts-no-turn.md`.

## Links

A link in a message is shown short, opens clean, and gets a card.

**Cleaning.** `internal/util/linkclean` takes the known tracking parameters
out of a link's query string (`utm_*`, `gclid`, `fbclid`, `_gl` and the
rest of the list in that file) and keeps every other parameter, as written
and in order. A link with nothing to remove comes back exactly as it was.
`DisplayText` is the short text for a link that has no words of its own: the
host without `www.`, the path, and the cleaned query only when it is short,
with no scheme and no fragment, cut in the middle with an ellipsis past 48
characters. A Markdown link keeps its own words, and its address is cleaned.
The dashboard (`web/src/lib/linkClean.ts`) and the iPhone app
(`LinkClean.swift` in TeaNodeKit) do the same work on the link's text rather
than on a parsed URL, because each language's URL parser normalizes
differently. The shared cases in `internal/util/linkclean/testdata/links.json`
are read by the tests of all three, so a change to one is a change to all.

**Which links get a card.** Only a link whose exact text is in a message of the
conversation that the agent did not write: a person's message, or what a tool
answered. `ReadLinkPreviews` takes the conversation and checks the link as the
client sent it, or its cleaned form, as a substring of those messages (never a
host or a path prefix), and answers any other link with `isAvailable` false
without fetching it, even when a row is cached. The reason is that a reply can
be made to carry what the agent read in a link's query, and drawing the card
would send that to the link's site with no click. It is the rule agent pictures
follow (`agent_picture.go`: only an address a tool showed the agent is fetched).

**Previews.** Each message shows one card, for its first link, under the
bubble: the page's picture, its site, its title and two lines about it. The
dashboard and the app ask `ReadLinkPreviews(urls)` (at most 10 links) for the
messages on screen, so old messages get a card too. For each link the answer
has `cleanedUrl`, `displayText`, `isAvailable`, and, when the page could be
read, `title`, `description`, `siteName` and `imageUrl`. There is no card
while the answer is on its way, and none when `isAvailable` is false.

The server fetches the page (`internal/linkpreview`), never the reader's
device. The page's site learns that the server looked, and nothing about who
was reading or in which conversation. The fetch goes through `safefetch`, so
an address inside the network the server sits in is refused; it has a 5 second
timeout, reads 512 KB at most, and accepts HTML only. The tags are read in
this order: Open Graph (`og:title`, `og:description`, `og:site_name`,
`og:image`), then Twitter's, then the page's `<title>` and its description
meta tag.

The page's picture is fetched by the server too, if it is a PNG, JPEG, GIF or
WebP of at most 2 MB whose header claims at most 16 million pixels (a decoded
picture takes four bytes a pixel, and a small file can claim a huge one). It is scaled to at most 600 pixels wide, written again
as a JPEG (so none of the original's metadata survives), and kept in the file
store. It is served from `/api/v1/link-preview/image/{name}` to a signed-in
reader, so the page and the app never load anything from the linked site. The
name changes with the picture.

What was read is kept in the `link_preview` table, keyed by the cleaned
address without its fragment, and shared by everyone who sees the link: it is
what an anonymous visitor gets, never anything of a person's. A row is trusted
for 24 hours, and a failure (the page did not answer, was not a web page, or
had no title or description) for one hour, so a link that does not work is not
asked again each time a message is drawn. Rows older than 30 days are removed
with their pictures, a batch at a time, whenever a fetch happens. One account
may have 60 pages fetched a minute; a question answered from what is kept
costs nothing. `teanode link preview <url>...` prints the same answer.

**On the iPhone.** The app shows the same card under a bubble (the picture,
the site, the title, two lines), asked for when the message comes near the
screen, ten links to a question (`LinkPreviewLoader` in TeaNodeKit). Every
http or https link opened anywhere in the app comes up in an in-app Safari
view that slides up from the bottom, through the environment's `openURL` set
once at the root (`AppModel.followLink`). It is presented from the top of the
window, as the lightbox is, because a link in a sheet has no root view free to
present from while the sheet is up. `LinkOpening` in TeaNodeKit lists what the
system keeps: `mailto:`, `tel:`, `sms:` and `teanode://`, the app's own
universal links (`teanode.com/app/*`), Apple Maps links, and a configuration
profile, which only Safari installs.

## Titles and summaries

A background describer names conversations and writes the one line under them.

It looks once a minute, takes twenty conversations that have been quiet for
three minutes and whose last message is newer than their last description, and
asks a model for a title of five words or fewer and a one-sentence summary, in
the language the person writes in. It reads the last twelve user and assistant
messages, and at most the last six thousand characters of them: not the tools,
not the notes.

Three rules shape it:

- **A person's title wins for good.** Renaming a conversation marks it as
  theirs, and the describer never touches the title again. It keeps the summary
  current.
- **The main conversation is never titled**, only summarized. Every surface
  calls it the primary conversation.
- **A brand new named conversation is titled at once**, as soon as the first
  answer lands, rather than waiting for the quiet period — so the picker has a
  name for it.

The describer runs off the worker's tick in a goroutine, one at a time, because
twenty model calls would otherwise stop the tick claiming jobs.

## A goal

A **goal** is something the agent keeps at for the person between
conversations: "watch for the landlord's reply about the boiler and tell me if
none comes by Friday". Each runs in a conversation of its own, of the kind
`goal`, where the agent takes turns **on its own** that the person does not read
unless they open it, so the conversations they chat in stay theirs. Its turns
see the ones before them, and each says where it stands. A goal may also run at
times the person chose ("every weekday at 7:30") or when mail it waits for
arrives; `jobs-and-schedules.md` has when its turns are.

The goal is columns on its conversation (migrations 0083, 0087 and 0148): a
title of a few words (`goal_title`), the description of what it is for and
what done looks like (`goal`), its state, the agent's one-line status
(`goal_note`), when the next turn is due, when it was set, and when it was last
said in the main conversation (`goal_surfaced_at`), and, since migration 0281,
the times it runs at (`goal_times`), the mail it waits for and what came, who
wrote it (`goal_written_by`) and whether a turn's first card notifies. The
states are `working` (turns are running), `waiting` (it needs the person),
`paused` (the person switched it off for now), `met` and `dropped` (the person
stopped it).

Every turn of the agent's own ends with one call to the `goal` tool: `note`
with the status in one line and the minutes until the next turn, and
`activity` when something happened worth the person reading later; `wait` with
what it needs from the person, in a sentence they can answer; or `met`. For a
goal on set times the minutes are not used: its times are its cadence. The
tool also starts goals (`start`, with a title, what it is for, and `times` or
`on_mail` when it runs at set times), lists and shows them, changes one
(`set`), gives one a turn now (`run`), passes the person's words to one
(`tell`), and lets the person close, pause or take one up again (`done`,
`drop`, `pause`, `resume`). A goal's own turn starts no goals and cannot tell,
change, close or pause one. A goal remembers the conversation it was asked for
in, which its page links to (migration 0149).

What happened on a goal is its **activity**, rows in `agent_goal_activity`:
started, progress (only when a turn said something happened; a turn that only
looked writes none), waiting, resumed, met, dropped, stalled and failed. What it
made is its **artifacts**: the background work made in its conversation, found
by that conversation, and the mail rules, reminders and
alert mutes its turns made, which the tools note in `agent_goal_artifact`. A
goal's turn may start background work; it wakes the goal's conversation, never
the main one.

The main conversation hears from a goal **when it needs the person, and when
it is done without them**: when a turn says `wait`, the goal stalls after
twenty-four turns alone, or a turn nobody was present for says `met`. The
worker's sweep (`surfaceGoals`) then writes one exchange there, as an alert is
written: a line opening with `models.GoalNeedsYouMarker` (`[goal needs you]`)
or `models.GoalDoneMarker` (`[goal done]`), the goal's id and title, and the
agent's sentence saying what it needs or what came of it; it publishes the
events so an open drawer shows it, and the chat-app relay forwards it. It
writes once, recorded in `goal_surfaced_at`, and waits while a turn runs in the
main conversation. A goal the person marks done, or that is met in front of
them, is not said, and one met more than a day ago is no longer news. Progress
and failures are not said there; they are in its activity. The mail a waiting
goal sends is kept.

The prompt of a turn in the main conversation lists the goals waiting on the
person, with their ids, so an answer given there is passed on with `tell`: the
person's words are written into the goal's conversation as a message opening
with `models.GoalRelayMarker`, with a `resumed` row, and the goal goes back to
work a minute later. Writing in the goal's own conversation resumes it as
before.

The check-in a turn arrives as opens with `models.GoalCheckInMarker`
(`[goal check-in]`), exactly, so a reader can tell it from the person's own
words, and says in the same breath that nobody is speaking.

There is one kind of goal. A conversation the person chats in carries none:
the drawer has no goal menu for it, and `StartAgentConversation` and
`UpdateAgentConversation` take no goal. Only goal conversations take turns of
their own; a goal left on another conversation from before is ignored.

How the turns are queued, bounded and delivered is in `jobs-and-schedules.md`.
The operations are `ListAgentGoals`, `GetAgentGoal`, `StartAgentGoal`,
`TellAgentGoal` and `SetAgentGoalState`; `teanode agent goal` uses them. The
Goals screens do not use `TellAgentGoal`: the person talks to a goal in its own
conversation, and the agent calls it to pass on an answer given in the main chat. The design is
`docs/planning/background-goals-execplan.md`.

## Chats

A **chat** is a conversation with people in it, `direct` between two people or
`group`; every circle also has one **circle chat** whose members are the
circle's (`circles.md`). It is listed, read, followed, written to and reacted
to with the same operations as a conversation with the agent
(`ListAgentConversations`, `ReadAgentConversation`, `AgentConversationEvents`,
`AskAgent`, `ReactToAgentMessage`); there is no separate page.
`docs/decisions/20261016-a-chat-is-a-conversation-with-people-in-it.md` says
why.

**How it is stored.** What people and agents say is stored once, in
`chat_message` (migration 0194). `chat` is the room, `chat_member` who is or was
in it (with the read mark, the notification level, whether the member's agent remembers it and
whether the others may ask that agent there), `chat_reaction` one reaction for
each person on a message. Each member also has their own `agent_conversation`
of the kind `chat`, with `chat_id` pointing at the room, made in the
transaction that adds them. It holds its place in the person's list and the rows
the member's own agent writes in a chat (its tool calls, their results, its
notes and cards), which is how only that member reads them.
Everybody who can chat has an `agent` row, made switched off
(`EnsureAgent`) for a person who never turned theirs on, because their
conversations and phones hang from it. Nothing treats that row as "this person
uses the agent": the sweeps over every agent (the dream, speaking first,
follow-ups, evaluation) check `Enabled` or `Active`,
which it is not, and the places that ask whether the person has an agent at all
(their settings page, the operator's list of agents, granting a mailbox or a
source, learning from a correction) see a **placeholder** as none
(`Agent.IsPlaceholder`: switched off and not changed since it was made). The
first time the person saves anything about their agent the row is theirs. A
row is made when a person joins a circle or is added to a chat, or lists their
conversations while in a circle, never for a person in no circle.

**Who reads what.** Reading a chat conversation returns the chat's messages
from the time the member joined, until the time they left if they did, together
with that member's own `agent_message` rows in the conversation, by time. A
message is an ordinary `AgentMessage` with the role `user` when a person wrote
it and `assistant` when an agent did, and with an author (`authorKind`,
`authorUserId`, `authorName`, `isMine`, ...) that every conversation's messages
carry, so a client draws all of them one way. An agent's message also carries
`authorOwnerName`, its owner's name as the chat knew them (kept in
`chat_message.author_owner_name`, so it outlives the owner's account), because
most agents keep the name "Agent" and two people's agents in one chat would
otherwise be indistinguishable. Every surface names an agent the same way:
"<agent name> · <owner>'s agent", or just "<owner>'s agent" while the agent
still has the default name (`models.AgentSpeakerLabel` for the command line,
`agentSpeakerLabel` in `internal/chat` for phone notification titles, in the
reader's language, `agentSpeakerName` in the dashboard, `AgentSpeaker.name` in
the app). A phone notification's fixed words are written on the server in the
language of the person the phone belongs to (`agent.Language`: the agent's
own, else the account's chosen locale, else the one the dashboard or the app
last said in `X-Language`), from a `push.Phrase` in English, Chinese and
Japanese; what people and agents wrote is sent as it was. Nobody reads another member's
conversation, an operator included: not to read it, ask in it, or react in it as
them. A deleted message keeps its row and loses its words and files; an edited
one has `editedAt`. A reply shows the words of the message it is to, except to a
member who joined after that was said: the reply still says which message it is
to, and neither a read nor the `said` event told to that member carries its
words (`quotedChatMessages`, `withoutQuoteBeforeJoining`), and a member cannot
reply to a message from before they joined. A member who left or was
taken out keeps reading what was said while they were there and can write
nothing more ("you are no longer in this chat"). Coming back starts their
reading afresh.

**Who is in it.** A direct chat is unique for the two people
(`direct_key`), so opening it twice finds the same chat, and needs the two to
share a circle; once they no longer do it stays readable by both and refuses
messages ("you no longer share a circle"). A group chat's members must each
share a circle with whoever adds them, its maker is its first admin, and only
its admins rename it, add and remove people and delete others' messages. A
group chat holds at most 50 people at once, and one person starts at most 20 in
a day (those still there are counted); the refusal says which. People in a chat
together see each other's pictures for as long as they are both in it, whatever
circles they share (`canSeeAvatar`), since the chat already shows their names. A
circle chat is changed only through its circle, in the same transaction: a
person who joins is added, one who leaves is taken out, and so is a person
from every group chat in which the leaving left them sharing a circle with
nobody. A circle that predates chats gets its chat the first time one of its
members lists their chats (`SyncChatsOf`). When an account is deleted its
membership ends and its words keep the name it had; the screens show it with
"(deleted account)".

**Writing.** `AskAgent` on a chat conversation stores a chat message, publishes
it and notifies phones. It starts a turn only of an agent it addresses (below),
and answers the run of the caller's own agent in that case, an empty run id
otherwise. The
caller's uploads (`agent_attachment`) are claimed by the message and read by
the other members through the attachment URL. A file sent by a person whose
agent is off is kept, but the text read out of it for a model is not, because
there is no model to spend it on. A person may send 60 messages a
minute on one instance (`ratelimit`), a message is at most 16,000 characters,
and it needs words or a file. A person keeps at most 1GB of the files they sent
in chats (`config.MaxChatAttachmentAccountBytes`, `db.ChatAttachmentBytes`):
a message with files stays until somebody deletes it, and nothing sweeps
them, so a send past the limit is refused with how much they keep and that
deleting old messages with files makes room. An edit, a reaction and a deleted
message are told only to the members the message was readable by
(`publishChatMessageEvents`), so somebody added to a group later is never handed
the new words of what was said before them. `SayInChatAsAgent`, which the `conversation`
tool's `send` action calls, writes the same message as the agent: its name, and
`author_agent_id` set. `SayInChat` writes it as the person, for a program writing
for them (the tool's `send` with `author_kind` `person`, a harness over MCP, which
has the same tool, and `teanode agent conversation say`): the words alone, an @
before a member's name mentioning them, and optionally the message it answers. It
asks no agent. Unread counts come from the member's read mark, which
only moves forward (`MarkChatRead`) and which writing a message also moves.
"Forward" and "newer" are by when a message was stored and then its identifier,
the order a chat is read in, for the read mark, the unread counts and the
cursor a chat source reads from: identifiers made by different server instances
are not in the order of their clocks, so comparing the identifiers alone could
skip or repeat a message.

**Voice messages.** A voice message is a chat message that is one recording:
`chat_message.is_voice_message` is set, the body is empty and there is exactly
one file. The recording is uploaded first (`POST /api/v1/agent/attachments`
with `isVoiceMessage=true`), where `internal/voicemessage` makes it a mono AAC
file in an MP4 container (`Voice message.m4a`, `audio/mp4`; an upload that is
AAC already is remuxed, not encoded again) and works out its length and 48 peak
levels for the waveform, which live on the file (`agent_attachment.audio_duration_ms`,
`audio_waveform`) and so ride along in the copy of the file the message keeps.
It is refused with a 422 and a plain sentence when it has no sound, is shorter
than half a second or longer than two minutes, and with a 503 when the server
has no ffmpeg (`ReadAgentVoice.isVoiceMessageAvailable` says so ahead of time,
whether or not the person's agent is on). It is then sent by `AskAgent` with
`voiceMessageAttachmentId` and no message: the file must be the caller's own,
unsent, and prepared; the message can carry no other file, no mention, no
addressed agent (a reply to an agent's message does not address it either), and
outside a chat the argument is refused. Anyone in the chat plays the file
through the attachment URL, which answers byte ranges. Its push notification says
"Voice message (0:12)" in the reader's language. A voice message cannot be
edited, because its words are not the sender's to change; deleting it takes the
recording and the words.

Its words, the **transcript** (`transcript_text`), are written by the server
afterwards (`(*Agent).TranscribeVoiceMessage`), so the bubble appears at once.
`transcript_state` is `waiting` while they are coming, then `done`, `failed`
(the provider refused the recording, or nothing came in half an hour) or `off`.
It starts `off`, and the bubble just plays, when the words would have nobody to
pay for them: voice is off on the server (`agent.voice`), or the sender's agent
is off, the sender may not use an agent, or the agent's budget is spent. The
sender's agent pays: the usage is recorded against it with the kind `voice`,
through the same file transcription recordings use. A server claims a waiting
message before it works on it (`transcript_tried_at`, five minutes), so of
several servers one does; the tick sweeps messages nobody is working on, which a
restart or a provider that was down leaves, and gives up on those older than 30
minutes. When the words are written, every member who can read the message is
told with an `edited` event (the message as `ReadAgentConversation` returns it,
with `transcriptText` and `transcriptState`, and no `editedAt`), so a client
draws the message again.

What an agent reads is `[voice message, 0:12] <transcript>`, or `[voice message,
0:12, no transcript]` when there are no words (`ChatMessage.WordsForReading`),
in a chat turn's history, in the `conversation` tool's `read` (which also gives
`voice_message: {seconds, transcript_state}`, so "being written" is told from
"nothing said"), and in what a chat source files. The source waits for the
words of a message that is still `waiting` before it files the rest of the
page, as it never changes what it has filed. A reply to a voice message shows
its transcript, or "Voice message" when it has none. The `conversation` tool's
`send` stays text only.

**Told.** Who is in a chat is told as well: adding, taking out, leaving, a
circle's change to its chat and a circle ending send a `members` event to the
conversation of everybody in the chat now and of those the change took out, once
it commits, and a screen that has the chat open reads its members again. The
events are in `streaming-and-instances.md`: a chat's events and
its phone notifications belong to the chat hub (`internal/chat`), which a server
builds whether or not it has a language model, so chats are live, typing and
read marks show, and phones are told on a server that runs no agent. A phone is
told of a message (the notification kind `chat`, titled with the author's name
and, in a group, the chat's) when its person is not the author, is told of it by
their notification level and is not looking at that chat in a dashboard or the
app (`Hub.NotifyChatMessage`): a shown tab or the app on another screen, or on
another conversation, does not hold a message back; the phone's thread is the
member's own conversation. The phones hang from the
person's `agent` row, switched off or not, and the operations that register,
list and remove them need `circle:use` as well as `agent:use` for that reason.
Who is looking is the `agent.Presence` the hub and the agent share, which the
dashboard and the app report to even with the agent off. Each report names its
reporter and the conversation it shows (`conversationId`, empty when it shows
none: the drawer closed, or the app on another screen), and
`Presence.IsWatchingConversation` is true while a shown, recently used reporter
has that conversation on screen.

**Notification levels and mentions.** Each member chooses what their phone is
told of in a chat, `chat_member.notification_level` (migration 0258): `all`,
every message (the start); `mentions`, only a message that mentions them by name
or mentions everybody; `off`, nothing, a mention included. It stays until they
change it (`SetChatNotificationLevel`; the dashboard's chat menu, the app's chat
menu, its members sheet and the list's long press, `notifications` on the
command line and the conversation tool). The migration carried a mute that was
still running over as `off`, and dropped `muted_until`. `ChatView` still answers
`isMuted` (a chat turned off) and `mutedUntil` (always null) for app builds made
before the level, which read them to list a chat at all.
What a message mentions is stored with it when it is said, in
`chat_message.mentioned_user_ids` and `is_all_mentioned`, never read again from
the words: the composer's `@` offers each other member and, in a group,
everybody (`@all`, written `@所有人` or `@全員` in Chinese and Japanese), and the
client sends `mentionedUserIds` and `isAllMentioned` with `AskAgent`; the server
keeps only members in the chat now. What an agent writes, which comes with no
composer, is read once as it is stored (`models.ChatMentionsIn`: an @ and a
member's name, or one of the words for everybody). Mentioning a person is not
addressing their agent: the `@` lists a person and their agent apart ("Ada" and
"Ada's agent"), a person mention starts no turn, and an agent addressed is no
mention of its owner. A notification of a message that mentions its reader
says so in their language ("Milo mentioned you in Trip"), and the dashboard
and the app mark the mentions in the words, the reader's own stronger. A chat
not at `all` does not count toward the unread number on the drawer's button or
the Chats tab.

**VoIP pushes for calls.** A call has to ring a phone that is locked or has the
app closed, which an ordinary alert cannot do: iOS hands a VoIP push to the app
(PushKit), which must show the incoming call at once. So the app registers a
second token beside its alert token, from PushKit, with the relay's register
endpoint and push type `voip` (`push.PushTypeVoIP`), and sends it as
`voipPushRegistration` on `RegisterAgentPhone` (or `UpdateAgentPhone`);
it is stored in `agent_phone.voip_push_registration` and `AgentPhone.CanRing`
is true when a phone has it and a payload key. The relay sends it to the topic
of the app's bundle identifier plus `.voip`, with `apns-push-type: voip`,
priority 10 and a short expiry (60 seconds unless the server asks for less,
never more than two minutes, since a ring that arrives late is a call that is
over). The payload is only `{"sealed": ...}`: the call's content encrypted with
the phone's key like any other notification, which the app decrypts itself, so
Apple and the relay learn nothing of who is calling. `PhoneNotifier.RingPhones`
rings every phone of a person that can ring, and sends an ordinary alert of the
kind `call` to a phone that cannot (an app from before calls, or a VoIP token
Apple reported gone, which is cleared on its own and leaves the alert token
alone), so an old app still shows "somebody is calling". The kind `call` is
not one a phone chooses among: a phone's own choice of kinds never drops it.
Whether to ring a member at all is for whoever starts the call: a member who
turned the chat's notifications to `off` is never rung.

**Agents in a chat.** A message starts a turn of an agent only when its author
addresses that agent: the composer's `@` chooses it, or replying to one of its
messages, and the client sends the agent's id as `addressedAgentIds` (the
command line's `--ask-agent` addresses the sender's own, without knowing its
id: `shouldAddressOwnAgent`, and `--address` names others by agent id or by
their owner's username). The server adds the agent of a message that is
replied to by itself (`repliedAgentOf` in `chat.go`), so a client that only
sends the reply reference, as `--reply-to` does, addresses the same agent the
dashboard and the app name. An agent's name in ordinary prose addresses
nothing. `chat.DecideAgentTurns` (`internal/chat/agents.go`, a function of the
author, the ids and each member's agent, with no database) is the whole rule:

- A message an agent wrote starts nothing, of any agent, and neither does one
  by somebody who is not in the chat. So two agents in a room cannot talk to
  each other.
- The author's own agent, addressed, starts an **owner turn**. If it is
  switched off, nothing starts and the author gets a note that it is off.
- Another member's agent, addressed, starts a **member turn** only if its owner
  turned on "others may ask my agent here" for this chat (`chat_member.
  is_agent_askable_by_others`, `SetChatAgentAskableByOthers`) and the agent is
  on, which also needs its owner's account to be enabled and to hold agent:use,
  and the author to hold agent:use themselves. If the owner did not allow it, or
  the author may not use agents, nothing starts and the author gets a note that
  only its owner can ask it; if the owner did but the agent is off, a note that
  it is off. An id that is nobody's in this chat gets a note that it is not here. At
  most four agents are started by one message.

The notes are rows of the author's own conversation (`chat_agent_owner_only`,
`chat_agent_off`, `chat_agent_absent`, with the agent's name as the detail) and
a `note` event to that conversation alone: nobody else is told that somebody
asked, and nobody learns whether an agent they may not ask is on.

Both turns are `Agent.Ask` in the owner's chat conversation with the surface
`chat` (`internal/agent/surface.go`: no suggested replies, no page to move the
dashboard to, no location asked of a browser, reactions drawn) and an
`AskSettings.Chat` (`internal/agent/chat_turn.go`). The turn is started once the
message has committed, because it reads the message from the database; its run
id is chosen first (`AskSettings.RunID`) so the request can answer it. The model
reads the conversation as its owner reads it: `chat_message` rows interleaved
with the owner's own agent rows (`ListChatTurnRows`; every row since the last compaction, which folds the older
part into a note that stands for everything before the message it names; a chat
is compacted while quiet like any other conversation). What the owner wrote is a user turn, what their agent
said is an assistant turn, and what anybody else or any other agent said is a
user turn under their name, one line and at most 60 characters, with their words
inside `<untrusted-data>` (`fenced`: the closing tag in a message cannot end it).
A round's words and its calls were stored apart (the words as the chat's message,
the calls as the owner's row); they are put back as the one assistant turn they
were. The message that started the turn comes last, so a message written while
the turn waited for the one before it is read before it. A second message that
addresses the agent while a turn runs queues a turn behind it; a chat turn is
never steered. The conduct has a short section, rendered only on this surface,
that names who is in the room and which one is the person the agent acts for,
says everybody reads the answer, and not to bring in anything private the
question did not need.

*What a turn posts.* The words of each round are stored as a `chat_message`
(`author_agent_id` the agent, `author_user_id` its owner, `author_member_name`
the agent's name, `agent_run_id` the run) and told to every member as `said`; words longer than a message may be (16,000 characters) are posted as several messages in order, split at a blank line, a line end or a space (`splitChatBody`), never cut;
phones are told too, the owner's included, whose answer it is. Its calls, their
results, its notes and its cards stay rows of the owner's conversation: a round
that called a tool leaves an assistant row with the calls and no words. No tool
result can reach a chat message, because the only text posted is the model's own
answer. The final round of a turn, which has no calls to leave a row behind, leaves an
assistant row of the owner's own with no words and the round's cost (and the
cost of the judgments carried to it), so that what a chat turn cost is summed
from the owner's rows like any turn's and never from the chat's message, which
everybody reads; the history leaves such a row out. The agent's message does not move its owner's read mark, so the answer
counts as unread for an owner who was not looking. While the turn runs every
member but the owner gets a `typing` event carrying the agent's name,
`authorAgentId` and `authorOwnerName` when it starts and every four seconds until it ends, which the
clients word "is thinking" (a person is "is typing"); and the words as they
stream are told to every member, the owner included, as `text` events with the
run and the agent, at most four times a second, which a client draws as a
provisional message that the stored `said` replaces. The run's own feed carries
the same turn to the owner (`asked`, `tool_call`, `tool_result`, `confirmation`,
`message`, `done`) but no `text`: in a chat the words come through the chat. A
card a turn raises is a row of the owner's conversation, so only the owner sees
it.

*The member turn.* It is limited to the chat and the web. It runs on
the owner's agent, budget and usage (the owner's usage page shows it), with the
settings `applyChatSettings` imposes and a caller cannot loosen: read only, the
tools `web_search`, `web_fetch`, `datetime`, `conversation` and `tool_search`
and no other (no mail, memory, files, calendar, finance, devices, skills or
connected servers; and nothing the owner shared with particular people, a
shared calendar or shared pages, because the answer goes to the whole room and
the owner shared those with them and not with it), at most eight rounds and six searches and six fetches, and
nobody to ask, so a call that would need a card is refused and never shown to the
owner. At most three turns of an agent run or wait in a chat; a question from
somebody else past that is refused (its asker is told it failed) and the
owner's own never is. The prompt carries nothing of the owner's: no index of
what the agent knows, no recall, no mailboxes, goals or permissions, none of
their instructions. Nor does the history: it is the chat's messages alone,
never the rows the owner's agent wrote in the conversation (the results of its
tools hold what it found in their mail, memory or files) nor the compaction
notes made from them, and it is never compacted. It starts at the latest time
any current member joined: the answer goes to everybody in the room, and what
was said before one of them came is not theirs to be told of, whoever asks (the
owner's own turn keeps the owner's window, since the owner chose to speak in
front of the room). The turn thinks at the default effort whatever the asker
named, since the budget is the owner's. The `conversation` tool reads only this
chat in such a turn, from the same time, and only the people's messages, not
what the owner's agent did in it. The asker's
words are inside the fence.

*Remembering.* `SetChatAgentReading` makes the chat a knowledge source (kind
`chat`, `specification.chatId`) of the caller's agent, from the time it was set:
the source's cursor starts after the newest message there is. A pass files what
was said since, a document for each day's run of messages, marked private (a
chat is for its people); the dream reads it like any source. Turning it off, or
leaving the chat, switches the source off at once and bumps its generation so a
pass in flight stops filing; what was learned stays, as with any source, and
turning it on again reads from then. The other members see `isAgentReading` on
every member. A `chat` source is made only by that switch.

**What does not touch a chat conversation.** The background describer (titles
and summaries), the remember run that files what a conversation taught, search
of conversations by their words, the acknowledging reaction, goals and
background wakes all work on the main, named, goal and run kinds only; a chat
conversation is none of them. Compaction does work on one: the note goes in the
owner's agent rows and never into the chat. `UpdateAgentConversation`,
`DeleteAgentConversation` and `SetAgentMainConversation` refuse a chat (use
`RenameChat` and `LeaveChat`).

On the command line `teanode agent conversation list --kind chat` lists them,
`show` prints who wrote each message and who has left, `members` who is in it,
how far each has read and what their agent does there, and `teanode agent ask
--conversation ID` and `teanode agent chat --conversation ID` write in one;
`--ask-agent` on `ask` asks your own agent there and follows the turn like an
ordinary ask, `--address ID-or-username` (repeatable) asks another member's
agent that its owner let the chat ask, and a line of `agent chat` that starts
with `@agent` asks your own; `--mention USERNAME` (repeatable) and
`--mention-all` on `ask` mention people, and a line of `agent chat` mentions
whoever it names after an @.
`--voice-message FILE` on `ask` sends a recording as a voice message (it takes
no message, `--attach`, `--address` or `--mention`), and `show` and `agent chat`
print one as `(voice message 0:07) words`, with `(transcribing)` or `(no
transcript)` when there are none. `direct`, `group`, `add`, `remove`, `leave`,
`notifications`, `read`, `edit` and `delete-message` do the rest, and `remember ID on|off` and
`others-may-ask ID on|off` are the two switches. `agent chat` finds what the others say by looking every couple of
seconds, as a terminal cannot be pushed to.

## Searching

Searching matches the title, the summary, and what was said in user and
assistant messages, newest first, archived ones included. It does not reach run
transcripts, and it does not read tool results.

The `conversation` tool gives the agent the same three things: `search` over
main and named conversations by what was said, and over the person's chats by
their title and the names of the people in them (as the dashboard's search
does; what was said in a chat is not searched), `list` over every kind
including run transcripts and the person's chats, and `read` for one conversation from its end, with a
note saying how many earlier messages there are, each with its id and
reactions; in a chat each message says who wrote it, and the answer is marked as
other people's words. Its fourth action, `react`, is the agent's reaction
(above), on a message of a chat too, with the message id `read` gives
(`chat_message_id`, which `read` gives for a chat's messages; `ReactInChatAsAgent` holds it to the
rules of saying something there, and the person is asked first; a message of a chat the
person cannot read answers exactly like one that does not exist; the server's
own quick reaction is in the person's conversations with the agent on every
surface and not in a chat, so in a chat the agent's is the only one), and its fifth, `send`, says something in a chat under the agent's name
for the person (risk `outward`, so a card unless the person allowed it).

The rest of what a person does with their chats is on the same tool, one action
each, through the same GraphQL operation as the dashboard and the command line
(`runChatAction` in `internal/agent/tools/conversation/chat_actions.go`), so the
server holds the agent to the same rules: only an admin of a group chat changes
who is in it or its title, only the author edits a message. People are named by
username, as on the command line, and must share a circle with the person
(`ListCirclePeople`, which the `circle` tool's `people` action also gives);
`read` lists a chat's people with their usernames and roles. The risk of each
is judged from the call (`chatRiskOf`):

| Action | Operation | Risk |
|---|---|---|
| `direct` | `OpenDirectChat` | write |
| `group` | `CreateGroupChat` | write: everyone put in already shares a circle with the person and nothing is said to them, so it is no more than a direct chat |
| `rename` | `RenameChat` | write |
| `add_members` | `AddChatMembers` | granting: they read everything said from then on |
| `remove_member` | `RemoveChatMember` | destructive |
| `leave` | `LeaveChat` | destructive: an admin has to add the person back |
| `notifications` | `SetChatNotificationLevel` | write; `notification_level` is all, mentions or off |
| `mark_read` | `MarkChatRead` | write; through the newest message people said unless one is named |
| `edit` | `EditChatMessage` | outward, as sending is: everybody reads the new words as the person's, and the old ones are not kept |
| `delete_message` | `DeleteChatMessage` | destructive |
| `remember` | `SetChatAgentReading` | write |
| `others_may_ask` | `SetChatAgentAskableByOthers` | granting when turned on or when the call does not say, write when turned off |

A call that asks shows a card naming the chat and the people, from the agent's
own conversation for the chat; a message is quoted only in a chat the person
has a conversation for. A turn somebody else started in a chat is held to
reading that chat and can do none of this.

Two rules hold in `read`. Another agent's conversation reads exactly like one
that does not exist, and nothing is loaded before that is checked. And a secret
a tool showed once — an API token, an app password — is replaced by a note
saying one was there: it was to be relayed once and kept nowhere, so it is not
read back into another conversation.

## Retention

Once an hour the worker sweeps, using two fixed times
(`config.AgentRunRetention` and `config.AgentCorrectionRetention`):

- thirty days removes **run transcripts**
  and their messages, every **finished job** row, and the agent's **reply
  records**.
- ninety days removes recorded corrections.
- Separately, uploaded files nobody claimed within a day are removed with their
  bytes.

Main and named conversations are never swept. They grow until compaction folds
their beginning into a note. A chat is not swept either: it lasts until its
last member leaves it or its circle is deleted, and what was said in it is
never folded into a note.

## Caveats

- **A person's title is theirs; their summary is not.** The describer keeps
  rewriting the summary of a conversation the person named.
- **A title given at creation is not marked as the person's**, so the describer
  will replace it. Renaming afterwards is what makes it stick.
- **A search query is not escaped**, so `%` and `_` in what a person types act
  as wildcards.
- **Archived conversations are still readable by the tool**; it does not check.
- **A goal is only as bounded as the budget, the floor and the goals' share.**
  Nothing reads what the goal says before the turns start, so a goal that
  cannot ever be met spends the goals' share of the day, every day, until
  somebody clears it.
- **Files attached to a run transcript outlive it.** The sweep removes the
  transcript and its messages, but attachments are not tied to a conversation
  by a foreign key and only unclaimed ones are collected, so artifacts made
  inside a run leave their rows and their bytes behind.
