# Changelog

Notable changes to TeaNode. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[semantic versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.271.1] - 2027-01-02

### Fixed

- Coding projects now count the extra session when suggesting which account to use. (#1169)

## [0.271.0] - 2027-01-02

### Added

- Coding projects show changes ready for review, offer team size and account moves, and let leads start fresh with a note. (#1168)

## [0.270.0] - 2027-01-02

### Added

- Project leads can collect messages together, and coding accounts show when each limit is likely to run out. (#1167)

## [0.269.8] - 2027-01-01

### Fixed

- Coding: the Send button under "Ask the lead" stays on one line in Chinese and Japanese. (#1166)

## [0.269.7] - 2027-01-01

### Changed

- Coding now hides accounts until they report usage or a stop. Their sessions stay visible. (#1165)

## [0.269.6] - 2027-01-01

### Fixed

- On iPhone, sharing and saving photos and videos reuse recent downloads. You can see the percentage and cancel while downloading. (#1146)

## [0.269.5] - 2027-01-01

### Fixed

- Chat search from the command line, MCP and agent tools no longer needs to read every message on the server. (#1163)

## [0.269.4] - 2027-01-01

### Fixed

- Opening malformed mail no longer shows text from a broken header in an error or writes decoder details to the server log. (#1160)

## [0.269.3] - 2027-01-01

### Fixed

- Commands run by your agent now respect mailbox grants and cannot grant the agent new access. (#1156)

## [0.269.2] - 2027-01-01

### Fixed

- Your agent now searches only the mailboxes you gave it access to. (#1154)

## [0.269.1] - 2027-01-01

### Fixed

- `teanode agent knowledge read` can read the default 6,000 characters without hitting the GraphQL list limit. (#1133)

## [0.269.0] - 2027-01-01

### Added

- `teanode team watch` and the team tool can notify a coding session when a GitHub Actions run or GitLab pipeline ends, including the branch, outcome and up to ten failed job names. Update `teanode computer` to use run watches. (#1109)

## [0.268.4] - 2027-01-01

### Fixed

- Android now shows an icon beside every action in the coding sessions menu and aligns labels in other menus that had missing icons. (#1100)

## [0.268.3] - 2027-01-01

### Fixed

- Journal days with many coding sessions open faster. (#1103)

## [0.268.2] - 2027-01-01

### Changed

- Counting indexed passages at the end of a knowledge source scan takes less time on large sources. (#1102)

## [0.268.1] - 2027-01-01

### Fixed

- Shell commands no longer inherit the starting session. Team commands explain how to select a session when the caller is unknown, and project watches survive a cleared conversation. (#1096)

## [0.268.0] - 2027-01-01

### Added

- Enable Antigravity or Grok as a source to search past conversations and see them in the journal. (#1090)

## [0.267.1] - 2027-01-01

### Fixed

- Keep your place in a coding session when new turns arrive on Android and the dashboard. (#1095)

## [0.267.0] - 2027-01-01

### Added

- Install Antigravity memory hooks with `teanode hook install antigravity`. Grok can use tools with double underscores through `teanode agent mcp serve` without a settings change. (#1089)

## [0.266.1] - 2027-01-01

### Fixed

- The team report names Grok and Antigravity accounts even when no plan name is available. (#1087)
- See when Grok is working or waiting, answer recognized Grok and Antigravity prompts, and keep unfinished messages intact when TeaNode sends with draft protection. (#1087)

## [0.266.0] - 2027-01-01

### Added

- Read Grok conversations and, on Linux, Antigravity conversations as turns with tool results and files. See both agents' weekly usage in the team report. (#1085)

## [0.265.0] - 2027-01-01

### Added

- Coding: open Antigravity and Grok sessions, beside Claude Code and Codex. (#1084)

### Fixed

- Phones: a coding session of another tool is no longer called Claude Code. (#1084)
- `teanode hook`: does nothing in Grok, which runs Claude Code's hooks and drops what they say. (#1084)

## [0.264.19] - 2026-12-31

### Fixed

- iPhone: a chat no longer jumps while it is scrolled, above all right after it was opened, and one with many videos always opens at its newest message. (#1082)

## [0.264.18] - 2026-12-31

### Fixed

- The Coding page follows a Claude Code session to its new conversation after `/clear`, also with an older herdr hook. It showed the old name, goal and pull requests, and warned that the session wrote nothing. (#1081)

## [0.264.17] - 2026-12-31

### Changed

- Work for a coding session that did other work before now has to say how it starts: `--fresh` clears the session's conversation first, once it is done, and `--continue` builds on it. The dashboard and both phone apps ask in the assign form. (#1079)

## [0.264.16] - 2026-12-31

### Changed

- Nightly memory revision revisits facts only when its rules change, so a deploy no longer rereads the same pages. (#1077)

## [0.264.15] - 2026-12-31

### Changed

- Claude Code and Codex sessions are shown each fact TeaNode remembers once until their conversation is compacted, and none on the lines TeaNode types by itself, so long sessions carry much less repeated text. (#1080)

## [0.264.14] - 2026-12-31

### Fixed

- On iPhone, a quick upward swipe on a Feed card now scrolls the page reliably. (#1074)
- On iPhone, dragging the hours of a weather card or a row of pictures moves only that strip, not the whole card. (#1074)
- Coding keeps unfinished replies with their own questions when you switch questions or ask to answer later. (#1057)

## [0.264.13] - 2026-12-31

### Fixed

- Page and fact meaning searches are less likely to omit close matches. (#1078)

## [0.264.12] - 2026-12-31

### Fixed

- Mail meaning searches return the closest messages even among dense groups of similar mail. (#1076)

## [0.264.11] - 2026-12-31

### Fixed

- Coding menus on iPhone no longer lose taps during a live read. (#1051)

## [0.264.10] - 2026-12-31

### Changed

- Files deleted on a computer leave memory up to three days later, or at the next sync you ask for. (#1075)

## [0.264.9] - 2026-12-31

### Changed

- Photo preview recovery finishes faster in large libraries. (#1073)

## [0.264.8] - 2026-12-31

### Fixed

- On iPhone, after you answer or postpone a question from Waiting on you, one swipe back takes you to Coding. After the last question in the list you return there automatically. (#1055)

## [0.264.7] - 2026-12-31

### Changed

- Find relevant passages during a turn when a question includes common words. (#1072)

## [0.264.6] - 2026-12-31

### Security

- Slow and failed database queries are logged without the values they were given, also those that were still logged with them. (#1071)

## [0.264.5] - 2026-12-31

### Changed

- The assistant can start answering sooner by searching memory while it decides how deeply to look. (#1070)

## [0.264.4] - 2026-12-30

### Changed

- Find relevant memories faster in long questions by giving informative words priority. (#1067)

## [0.264.3] - 2026-12-30

### Changed

- Answers spend less time looking up lessons in large memories. Upgrades remove duplicate vector indexes left by older versions. (#1069)

## [0.264.2] - 2026-12-30

### Fixed

- A knowledge search that was given up no longer runs on in the database when its cancel was lost. (#1068)

## [0.264.1] - 2026-12-30

### Changed

- Improved memory recall latency without changing results. (#1064)

## [0.264.0] - 2026-12-30

### Added

- Phone apps show when a document search looked at only part of the matching passages. (#1062)

## [0.263.21] - 2026-12-30

### Changed

- Project pages and Feed cards show working sessions and hourly merges on separate scales. Select an hour on the project page to see the changes merged then. (#1060)

### Fixed

- On iPhone at large text sizes, the progress change moves below the percentage so the time stays together. (#1060)

## [0.263.20] - 2026-12-30

### Fixed

- Knowledge searches with common words no longer need to rank an unbounded set of passages. (#1061)

## [0.263.19] - 2026-12-30

### Fixed

- Knowledge source actions choose the source that was named; server-created sources no longer fail when a name is already used. (#1058)
- A long knowledge search stops with a plain suggestion instead of continuing indefinitely. (#1058)

## [0.263.18] - 2026-12-30

### Fixed

- At accessibility text sizes on iPhone, resolved Feed cards and Mail rows could extend beyond the screen, and reactions could cover message text. (#1052)

## [0.263.17] - 2026-12-30

### Fixed

- On iPhone, opening a conversation with long messages could leave the conversation blank. (#1050)

## [0.263.16] - 2026-12-30

### Fixed

- In Coding, a reopened iPhone session shows the latest turn right away. On Android, loading the conversation no longer moves a question or clears an answer you started typing. (#1016)

## [0.263.15] - 2026-12-30

### Changed

- Tapping a GitHub pull request or issue on the iPhone opens it in GitHub's app when that is installed. (#1028)

## [0.263.14] - 2026-12-30

### Changed

- Coding: work that waits for a session is shown on that session's row, with what the work is, instead of in a list of its own. The row's menu shows all of it and can take it back. (#1023)

### Fixed

- iPhone: a session's row in Coding is no longer cut off at the largest text size. (#1023)

## [0.263.13] - 2026-12-30

### Fixed

- A message you send after the daily budget is spent stays in the conversation. (#1047)

## [0.263.12] - 2026-12-30

### Fixed

- An answer cut off by a server restart is carried on and finished. (#1046)

## [0.263.11] - 2026-12-30

### Fixed

- If a deferred answer runs out of retries, the agent now asks you to ask again in the conversation. (#1042)
- You can retry a failed journal request without losing your original writing. (#1042)

## [0.263.10] - 2026-12-30

### Fixed

- Photo preview repair no longer scans the whole library every minute when nothing has changed. (#1045)

## [0.263.9] - 2026-12-30

### Fixed

- Photos without captions can be described without sending an empty text block to the model. (#1037)

## [0.263.8] - 2026-12-30

### Fixed

- Knowledge scans hide credentials in errors and reject continuation cursors containing a credential of eight or more characters. Short account names and numbers no longer block an ordinary page. (#1035)

## [0.263.7] - 2026-12-30

### Fixed

- A photo whose description failed can be asked about again at once. It said for a day that a description was on its way. (#1034)

## [0.263.6] - 2026-12-30

### Fixed

- New photos, and receipts, statements and tax documents that are pictures, are read again. The model provider refused these requests. (#1032)

## [0.263.5] - 2026-12-30

### Changed

- A project's page in Coding shows its sessions right after its status, then ask the lead, what was merged and what is left. The last two are tables, on the web, iPhone and Android. (#1003)
- Times on that page are relative ("2 hours ago"), with the full date and time in a tooltip on the web. (#1003)

## [0.263.4] - 2026-12-30

### Fixed

- Spending categorization respects the model budget even when a decision model runs first. Bank sync and link repair discard credentials echoed by a provider. (#1022)

## [0.263.3] - 2026-12-30

### Fixed

- On iPhone, answering the last Coding question no longer leaves you on an empty page or makes you go back twice. (#998)

## [0.263.2] - 2026-12-30

### Fixed

- Coding on web and Android shows which day a low account recovers. Android highlights low accounts in orange and gives the empty message field more room while a turn runs. (#996)

## [0.263.1] - 2026-12-30

### Fixed

- Watching a pull or merge request no longer repeats a conflict alert from a single cached result after a push. (#994)

## [0.263.0] - 2026-12-30

### Added

- The Coding page shows each project's progress, steps, open question and pull requests at a glance, with the accounts and computers above them. (#963)
- A coding session can be stopped, and sent keys such as Esc, Tab and Ctrl+C, from the dashboard, the phone apps and `teanode computer herdr`. (#963)
- The lead of a project can report its headline, steps, next step and a picture with `teanode team report`. (#963)

### Fixed

- Opening a project no longer waits for its pull requests to be read again. (#963)
- iPhone: a tap in a row with several buttons or links no longer sets off more than one of them, in message links, knowledge reflections and dismissed feed cards. (#963)

## [0.262.4] - 2026-12-29

### Fixed

- Coding watches wait for a second fresh read before reporting passed pull request checks. (#982)

## [0.262.3] - 2026-12-29

### Fixed

- Coding: a pull request whose checks were cancelled no longer counts as passed. (#979)

## [0.262.2] - 2026-12-29

### Fixed

- Concurrent recording updates no longer fail with a database deadlock. (#977)

## [0.262.1] - 2026-12-29

### Fixed

- The feed no longer invites you to link a chat app after the integration has been removed. (#975)

## [0.262.0] - 2026-12-29

### Removed

- Telegram and Discord integrations. Use the iPhone and Android apps to chat with your agent and receive notifications. (#953)

## [0.261.1] - 2026-12-29

### Fixed

- The dashboard keeps typed search text and filters when a list moves back to an earlier page. (#974)

## [0.261.0] - 2026-12-29

### Added

- What a coding session suggests to say next is a button above its message box. Press it to put the words in the box. (#946)

### Changed

- Handing off work from an account that runs out soon is an icon beside the account. (#946)

### Fixed

- TeaNode no longer types into a coding session while you are writing a message there, which sent it half written. (#946)
- The accounts on the Coding page are no longer cut off beside the computers. (#946)
- "Later" on a coding question puts it away for four hours, also when it is the only one. (#946)
- The Coding page no longer jumps when it has loaded, and "loading" is in the middle of every page. (#946)

## [0.260.7] - 2026-12-29

### Fixed

- Android chats can stay open across midnight with an unanswered question without repeating a day divider. (#964)

## [0.260.6] - 2026-12-29

### Fixed

- Conversations can reuse more of the model's prompt cache when a message gets a reaction. (#959)

## [0.260.5] - 2026-12-29

### Fixed

- A search typed just as a list appears is no longer lost when the page in the address is past the end of the list. (#957)

## [0.260.4] - 2026-12-29

### Fixed

- Coding sessions open as tabs when a matching workspace exists. (#954)

## [0.260.3] - 2026-12-29

### Fixed

- The check for a newer release no longer fails when GitHub is slow with a long list. (#951)

## [0.260.2] - 2026-12-29

### Fixed

- A Codex session's progress and questions are recorded for that session, also when several run on one computer. (#948)

## [0.260.1] - 2026-12-29

### Security

- A server upgrades itself only to a release that is signed with a key kept off GitHub, so a release swapped there is refused. (#947)

## [0.260.0] - 2026-12-29

### Added

- The Coding page and both apps offer to make a project of a repository that several coding sessions work on. (#944)
- Open a coding session from its project without typing a folder, on the dashboard, in both apps, with `teanode team open` and with the agent's `team` tool. The project's lead is told. (#944)
- Retire a coding session: it is closed once it is done with its work, and the project's lead is told. Also as `teanode team retire`. (#944)

### Changed

- A coding session whose goal is blocked is reported to the project's lead, and no longer to you while a lead runs. (#944)
- A coding session's progress always comes with a short status that explains it. (#944)
- Coding sessions are listed by name after the lead, and no longer move as they start and stop working. (#944)

### Fixed

- Commands run by Codex sessions are counted, and the iPhone app shows running agents and commands on the list of projects. (#944)
- Tables on the Coding page reach the edges of the card, or of the screen on a phone. (#944)

## [0.259.4] - 2026-12-29

### Fixed

- A dream that runs a little past its time limit is no longer started a second time. (#945)

## [0.259.3] - 2026-12-29

### Changed

- A short question to the agent also brings up passages of your documents that miss one of its words, after those that have them all. (#943)

## [0.259.2] - 2026-12-29

### Fixed

- A crash in one background task no longer stops the server, and no longer stops outgoing mail or live updates until the next restart (#941)

## [0.259.1] - 2026-12-29

### Fixed

- A very long chat is summarized in one go instead of over several hours. (#938)

## [0.259.0] - 2026-12-29

### Added

- The Coding page shows your coding sessions as a team: projects with their lead, what is left, the agents each session started, how much of each Claude and Codex plan is left, and each computer's load, memory, temperature and disks. The plain list of sessions stays under "All sessions". It is on the dashboard, in the iPhone and Android apps, in `teanode team` and in the assistant's `team` tool. (#934)
- Coding sessions put their questions to you in one list by project, a few at a time, and your answer is typed into the session that asked. Per project you choose who may ask. (#934)
- Give a session a name, a goal and an instruction, or have another session take over its work with a handoff note, also between computers and between Claude Code and Codex. (#934)
- A project's lead can be asked for a status update every 15 minutes to 8 hours. It arrives as a card in the feed with a notification. (#934)
- A project can have its sessions' permission prompts for commands answered with yes. It is off until you turn it on, and every command allowed this way is listed. (#934)
- A coding session can say how far it is with its work (`teanode team progress 0.6 "writing the tests"`), which is drawn as a bar beside it. (#934)
- `teanode team watch` tells a coding session when another session stops or a pull request changes, so that it need not look again and again. `teanode hook install` also installs a skill that explains this to Claude Code and Codex. (#934)

### Changed

- Pull request and ticket numbers in what a coding session says are links. (#934)

### Fixed

- The task of an agent Codex started no longer shows as encrypted text. (#934)

## [0.258.12] - 2026-12-29

### Fixed

- A long chat is summarized in time, so the first answer after a pause comes sooner and uses less of the plan. (#937)

## [0.258.11] - 2026-12-29

### Fixed

- Answers from the larger model on a ChatGPT plan start sooner and use less of the plan: the system prompt is no longer read from scratch in every round. (#933)

## [0.258.10] - 2026-12-28

### Fixed

- The dashboard no longer opens as a blank page. (#926)

## [0.258.9] - 2026-12-28

### Fixed

- Codex questions that contain links can be answered from the apps and the command line again. (#925)

## [0.258.8] - 2026-12-26

### Fixed

- Several Codex sessions open in the same directory can be read again; each used to say it had no history yet. (#914)

## [0.258.7] - 2026-12-26

### Fixed

- The server no longer reads its whole passage table from disk over and over while it syncs knowledge sources, which slowed everything else on the machine. (#913)

## [0.258.6] - 2026-12-26

### Changed

- The larger model takes over when the quick one has not finished after a few steps. (#912)

### Fixed

- The assistant always answers at the end of a turn, also when a step kept failing, instead of stopping without a word. (#912)
- The assistant no longer asks again for something you just declined, or for deleting a folder that is already gone. (#912)
- Moving a mail folder to the top level through the assistant now moves it. (#912)
- Two folders with the same name are no longer mixed up by the assistant. (#912)

## [0.258.5] - 2026-12-21

### Fixed

- A ChatGPT plan whose usage window is reset before its scheduled reset is used again within five minutes, and the work that was waiting on it runs at once, instead of waiting for the original reset date. (#907)

## [0.258.4] - 2026-12-17

### Fixed

- A coding assistant's source that was part way through reading when the server was upgraded no longer deletes the conversations of deleted session files when it finishes. (#899)

## [0.258.3] - 2026-12-17

### Fixed

- A turn that keeps retrying a change already refused now stops after the third refusal. (#898)
- When the agent's question is left unanswered, its turn ends instead of going on and asking again; a new question replaces the older unanswered one. (#898)
- Stopping a follow-up by id refuses when the title given beside it names a different follow-up. (#898)

## [0.258.2] - 2026-12-17

### Changed

- A Claude Code or Codex source keeps a conversation after its session file is deleted from the computer. Memory notes and instruction files are still forgotten when deleted, a session the source's exclude setting matches is still forgotten, and removing the source forgets everything it read. A source type can ask for this for any listing with `gone: keep`. (#897)

## [0.258.1] - 2026-12-16

### Fixed

- iPhone: in a coding session, focusing the message box or typing past a line no longer leaves the transcript above it blank. (#896)
- iPhone and Android: Coding no longer disappears from the menu when your computers drop offline for a moment; the Coding screen says no computer is connected instead. (#896)

## [0.258.0] - 2026-12-16

### Added

- Calls with the agent greet you, acknowledge you when the answer takes a moment, say when they are still working, and hang up after the agent says goodbye. This works on the dashboard, the iPhone and Android, in English, Chinese and Japanese. (#895)
- `teanode agent voice timings`, and a line under the speaking voice setting, show how quickly calls answer. (#895)
- `agent.voice.eagerness` sets how soon the transcription decides you have finished talking. (#895)

### Changed

- Calls from the iPhone and Android answer as quickly as calls from the dashboard. (#895)
- Work the agent finishes in the background shortly after a call is worded to be read aloud. (#895)

## [0.257.0] - 2026-12-14

### Added

- Coding shows recent files and artifacts with their available dates, and can display conversations with tool calls hidden. (#884)

### Fixed

- Coding can load earlier messages beyond the first pages of a session. The iPhone tool-call action works while a session is running. (#884)

## [0.256.0] - 2026-12-14

### Added

- Provider settings show when a provider is out of allowance and until when, and dead jobs from the last seven days can all be retried at once ("Retry all", `teanode agent admin retry --all`); jobs that send something (mail, replies, alerts, goals) are retried only by naming their kind. (#876)

### Fixed

- When the model provider runs out of allowance or credit (or rate limits one model, which now holds back only that model), work waits for the reset instead of being given up after about five hours: mail is sorted, photos described, recordings transcribed and scheduled goals run once the allowance returns, and a message you sent meanwhile is answered then. (#876)
- A conversation that has grown long is compacted while it is quiet even when no turn has run in it since, so the next message is answered from the note instead of waiting on a compaction of everything said since the last one. (#877)
- A long conversation of tool calls, such as a goal's, is compacted a part at a time even when one compaction cannot finish it, instead of starting over and failing with "the model wrote no note" each time. (#877)
- A press on the dashboard (the browser tab view, a swipe, a drag in photos or the drawer) is no longer lost when the browser refuses to capture a pointer that was already released. (#885)

## [0.255.4] - 2026-12-14

### Fixed

- Coding can show and answer a queued Codex question whose title wraps inside a word. (#883)

### Security

- The server is built with Go 1.26.12, which fixes flaws in its HTTP and file upload handling. (#894)

## [0.255.3] - 2026-12-14

### Fixed

- The feed's card offering the iPhone and Android apps is laid out properly on a phone's width, with larger phones and full-width buttons. (#878)

## [0.255.2] - 2026-12-14

### Fixed

- The iPhone and iPad apps keep the shopping item removal confirmation on screen and use the selected picture tile. (#882)

## [0.255.1] - 2026-12-14

### Fixed

- Coding clears accepted prompts from the queue even when they are on an older page. (#881)

## [0.255.0] - 2026-12-12

### Added

- Coding shows the subagents a Codex session uses, including nested subagents. (#880)

## [0.254.4] - 2026-12-12

### Fixed

- Codex sessions in herdr keep their history when another pane opens in the same directory, and queued questions can be answered one at a time. (#879)

## [0.254.3] - 2026-12-07

### Fixed

- On the iPhone, pressing a notification while the app is closed opens what it is about, such as the coding session that asked a question. (#863)

## [0.254.2] - 2026-12-07

### Fixed

- A coding session on the phones no longer keeps slash commands, answers to forms or messages to a restarted session marked as queued. (#865)

## [0.254.1] - 2026-12-07

### Fixed

- A Codex session that showed nothing on the Coding screen is read again, when its folder was renamed or another session's pane had been given it. (#864)
- A long conversation's compaction no longer starts over when it is interrupted, so the main chat stops spending minutes on it every turn. (#866)

## [0.254.0] - 2026-12-04

### Added

- The feed says when dreams have stopped reading two nights in a row. (#860)

### Fixed

- Dreams no longer stop reading when a memory page cites a document that has since been deleted. (#860)

## [0.253.1] - 2026-12-04

### Changed

- Dreams now read every part of a Claude Code or Codex session, including what the agent did on its own after your instruction, not only the parts where you spoke. (#861)

## [0.253.0] - 2026-12-04

### Added

- A coding session's turns on the iPhone and Android apps can be copied, selected or shared with a long press, as chat messages can. (#858)
- Claude Code and Codex subagents are read as conversations of their own, once the updated registry types are installed. (#862)

## [0.252.1] - 2026-12-04

### Fixed

- Claude Code's question whether to deliver a message from another of your sessions can be answered from the phone, as Deny or Deliver. (#859)

## [0.252.0] - 2026-12-03

### Added

- Photos of whiteboards, handwritten notes and paper documents are transcribed and kept as documents your assistant can find, shown in a new Documents view of Photos; a payment card in a photo is never stored as text. (#857)

## [0.251.1] - 2026-12-03

### Fixed

- The message a reply quotes no longer shows Markdown marks such as asterisks. (#854)

## [0.251.0] - 2026-12-03

### Added

- A coding session's turns on the Coding page, the iPhone and Android show the pictures the session looked at as previews that open full size, and the files it read, wrote or named (PDFs, pictures, videos, sounds, text documents) as rows that open in place, read from its computer only when looked at. `teanode computer herdr file` saves one. (#850)
- A prompt sent to a coding session through TeaNode shows at once, marked queued, until the session takes it. (#850)
- The dashboard's feed offers the iPhone and Android apps in a card with links to join their tests, which can be hidden. (#856)
- The iPhone and Android apps ask once for each sign-in before the assistant is used, naming each AI service the server uses, what it is used for and its privacy policy, which each provider's settings can now give. (#852)

### Changed

- The feed shows a new card on its own until you have read it, then puts it in its stack; ideas stack together; and a stack holds one day's cards. (#853)

### Fixed

- iPad: with the iPad upright, the groups of parts no longer show as tabs whose page never loaded; Goals and Ideas say when they cannot load and offer to try again. (#851)
- The last line of a folded feed card is no longer cut off at the bottom of the card on the iPhone and Android apps. (#855)

## [0.250.0] - 2026-12-01

### Added

- A file can be sent to your feed as a card that shows it, over MCP (`share_file` with `to: feed`), from another conversation, or with `teanode agent send-file --to feed`; your phone is told, and Discuss brings the file into your main chat for the agent to read. (#848)

### Changed

- Files open in place instead of downloading: PDFs and text in a preview on the dashboard and in the Android app, videos and sounds in a player, pictures in the lightbox, for files in chats, the feed, mail, knowledge and finance. (#848)

## [0.249.7] - 2026-12-01

### Fixed

- A feed card row that links to a mail, a memory page or a web page shows only its words and opens what it links to, instead of showing the raw link and opening nothing. (#847)

## [0.249.6] - 2026-12-01

### Security

- Updated the JSON Web Token library used to check single sign-on, fixing three published advisories. (#846)

## [0.249.5] - 2026-12-01

### Fixed

- An operator signed in as somebody else no longer gives them the operator's location, time zone or language, and does not mark their chats, cards or ideas read. (#840)
- An agent turn an operator started while signed in as somebody else can no longer make a token or app password, and an app cannot be approved during the visit. (#840)

## [0.249.4] - 2026-11-30

### Changed

- The dashboard's search boxes, icon buttons, view switches and toolbars look the same on every page, and the chosen view is always marked. (#839)

## [0.249.3] - 2026-11-30

### Fixed

- On the feed, an answered card's chevron sits right beside the dismiss cross. (#837)

## [0.249.2] - 2026-11-30

### Security

- The websocket library is updated past a published advisory (GO-2026-6278). (#835)

## [0.249.1] - 2026-11-30

### Fixed

- iPhone: in Finance, an account or card with a long name keeps its amount on the right, beside the name, instead of under it. (#820)

## [0.249.0] - 2026-11-30

### Added

- Clicking or tapping an import opens what it made: its receipt, its tax year or its account's transactions. (#825)
- A goal sees how you responded to the cards it posted, and its page shows it. (#826)

### Changed

- The dashboard opens on the feed. (#824)

### Fixed

- Every Finance import that imported nothing says so the same way, on the dashboard, the iPhone and Android. (#825)
- An import's buttons sit together at the end of its row, and its outcome stays on one line. (#825)
- A link to a mail in a chat opens the message in its own folder, also after it was moved, instead of the Starred folder. (#827)
- A mail rule whose sender pattern was escaped twice is refused when it is saved, instead of letting mail through. (#827)

## [0.248.4] - 2026-11-30

### Changed

- The extension's dropdown shows a login's user name, password and one-time code on lines of their own, the code at once and without a space, each with Copy. (#822)

### Fixed

- The browser extension fills the user name on sign-in pages that turn autocomplete off for it. (#822)

## [0.248.3] - 2026-11-30

### Changed

- An answered feed card opens and folds with a chevron beside its title, on the dashboard, the iPhone and Android. (#821)

### Fixed

- The feed's and the journal's view switches are as tall as the controls beside them, as on Chats. (#821)

## [0.248.2] - 2026-11-30

### Changed

- iPhone: the app opens on the first tab of your tab bar when it starts, and stays where you were when you come back to it. (#819)

## [0.248.1] - 2026-11-30

### Changed

- A day's map in the location history is a map symbol, without the word, on the iPhone, Android and the dashboard. (#817)

## [0.248.0] - 2026-11-30

### Added

- Passwords on the dashboard can be narrowed to the items the agent may use. (#823)

### Fixed

- A visit whose departure the phone never sent (a flight, the app closed) ends once the person's positions show they left, instead of staying open for days. (#818)
- People you share your history with see how many times you visited each place, instead of 0. (#818)

## [0.247.0] - 2026-11-30

### Changed

- Ideas are now a section of Goals on the dashboard, the iPhone and Android, instead of a page of their own. (#815)

### Removed

- The box for telling a goal something on its page; open the goal's conversation and talk to it there. (#815)

## [0.246.1] - 2026-11-29

### Fixed

- iPhone: a chat opened from a notification or the list of chats lands at its newest message. (#816)
- iPhone: a link to a message in a chat opens that message even when another message is open in Mail. (#816)

## [0.246.0] - 2026-11-29

### Added

- Goals carry an emoji before their title, chosen by the agent or by you, on the dashboard, the CLI, the iPhone and Android. (#814)

### Fixed

- iPhone: a photo opened from a journal day is marked in the strip under it, not the day's first photo. (#813)
- iPhone and Android: Knowledge rows line up their symbols, names and descriptions. (#813)

## [0.245.0] - 2026-11-29

### Added

- A statement or tax document that failed or imported nothing can be read again from the dashboard's Imports, as on iPhone. (#809)

### Changed

- Finance's Imports on the dashboard shows each file with a preview, where it came from and when on one line, what came of it with a status only when something needs a look, and its buttons in the same place on every row. (#809)
- On iPhone and Android a message's details line up beside their names, say in words whether the sender is checked, and show the agent's marks as chips; its headers read one to a row with a Copy button. (#810)

## [0.244.1] - 2026-11-29

### Fixed

- iPhone: after the tab bar is edited, each tab shows its own symbol; Chats no longer shows Mail's envelope until the app restarts. (#811)
- The journal is written every night again when the dream has a long backlog to read. (#812)
- A long backlog no longer keeps the dream from writing month pages, overviews, themes and reflections: the reading has half the night, the other phases share the rest, and the reading gets back what they leave. (#812)
- Documents the dream's deadline cut off in the middle of reading are read again on a later night instead of being marked read unread. (#812)

## [0.244.0] - 2026-11-28

### Added

- The iPhone and Android Search tab lists what was opened from it lately, with Clear, and shortcuts to common pages before anything is typed. (#808)

### Fixed

- Choosing an action on a feed card says the button in the main chat with the card shown above it, instead of repeating the card's title, and the iPhone and Android apps no longer draw the card as a recording called "Photo". (#807)

## [0.243.1] - 2026-11-28

### Fixed

- On the iPhone, settings rows show their symbols in one column and in the text color, so titles line up and no symbol is wider or a different color than its neighbors. (#806)

## [0.243.0] - 2026-11-28

### Added

- Share a screenshot, a photo or a PDF of a statement and choose Import transactions: its transactions are read and imported into the account they are of, and the feed says what came of it. The dashboard's statement upload and `teanode finance read-statement` take pictures and PDFs too. (#804)
- Finance, Imports lists every file read into finance in the background (tax documents, statements, receipts) with its status and what came of it, on the dashboard, the apps and `teanode finance imports`. (#804)

### Fixed

- Mail folders list mail newest first by its date, so a message moved into a folder is filed by when it was written rather than put on top. (#805)
- Mail from a muted list is filed by the mailbox's rules that read its sorting (such as a promotions folder) instead of staying in the Archive. (#805)
- The dismiss button on a dashboard feed card stays in the card's corner whatever the title says. (#805)
- A picture handed in as a tax document that is not one now says so in the feed, and a statement handed in that way is imported as a statement. (#804)

## [0.242.1] - 2026-11-28

### Changed

- In the iPhone and Android apps, swiping a stack in the feed dismisses the whole stack, and swiping a dismissed stack restores it whole. Swipes show their action in color: red to dismiss, green to restore, and restoring works from either side. (#802)

## [0.242.0] - 2026-11-28

### Changed

- The agent has no hidden limits left on how much it writes, reads or does. Long tool results, files, mail, messages and lists are read page by page instead of being cut, the agent is told when a provider cut its answer and carries on, and your own words (standing instructions, goal notes, journal corrections) are kept whole. (#803)
- A goal can manage other goals and, when you wrote it, read your Health data; the agent can end or decline a finance share and manage your journal, asking you before erasing it or deleting a story. (#803)
- A new server no longer has a hidden 200,000-token daily limit; only the money limits you set apply. (#803)

### Removed

- The `agent.retention`, `agent.browser.idleTimeout` and `agent.browser.maxContexts` settings: they are fixed now. A configuration that sets them still loads, with a warning. (#803)

## [0.241.0] - 2026-11-27

### Added

- The agent can manage your feed when you ask: answer a card, like it or take the like back, show less like it, mark cards read, and read a card, a stack or the next page. (#801)

### Changed

- A goal can do everything on your feed that its instructions ask: answer, like, show less, mark read, restore, and resolve or take back any card. Commands the agent runs with `teanode agent feed` are no longer refused any of these. (#801)

### Fixed

- Card titles are no longer cut off in the middle of a word: an alert's card shows the alert's first sentence as its title and the rest below it, and other cards keep their whole title and body. (#801)

## [0.240.1] - 2026-11-27

### Changed

- The AI providers settings list each provider's models under its sign-in or key, each with its own name, context window and prices. The allow and deny patterns are gone. (#800)

## [0.240.0] - 2026-11-27

### Added

- Feed cards can be marked resolved when their problem clears, carry charts with where their numbers came from, and show a still from a home camera. (#796)

## [0.239.0] - 2026-11-27

### Changed

- No hidden limit holds back the agent's work any more: no round caps, no shares of the day, and no stall after a goal's turns. The daily and monthly money limits are what bound it. (#798)

### Removed

- The Daily brief page and the look around settings. Both are ordinary goals in the Goals list now. (#798)
- Quiet hours and the daily cap on alerts. The phone's Focus decides when it is quiet. (#798)

## [0.238.0] - 2026-11-27

### Added

- A list of the dismissed feed cards on the dashboard, both phone apps and the command line. The cards work as in the feed, and a swipe puts one back. (#792)

### Changed

- A feed card answered a day ago moves to the dismissed cards on its own, and a card the agent withdraws is removed rather than dismissed. (#792)

## [0.237.0] - 2026-11-27

### Added

- Oversight: an Administrator can see what every person's agent is running, has done and has failed at, and open any of it read-only. Each read is recorded in the audit log. (#795)

## [0.236.5] - 2026-11-27

### Fixed

- A background run no longer fails outright when the model flags a request as against its usage policy. It asks once more, which is what worked by hand. (#799)

## [0.236.4] - 2026-11-27

### Fixed

- Phone notifications no longer show Markdown marks such as `#`, `-`, `|` or `_`. (#793)

## [0.236.3] - 2026-11-27

### Changed

- A long conversation is now compacted while it is quiet. A reply no longer waits on the note, and each round sends far less than half the model's window. (#794)

### Fixed

- A turn on the ChatGPT plan no longer fails when one of its tools answers with nothing. (#797)

## [0.236.2] - 2026-11-25

### Fixed

- The words a tool call shows are in the person's language, and wrap to a second line instead of being cut to a few words at large text sizes. (#791)

## [0.236.1] - 2026-11-25

### Fixed

- A computer's daemon no longer reads every attachment of its sources again after each restart or upgrade. (#790)

## [0.236.0] - 2026-11-25

### Added

- Tool calls in the drawer, the iPhone and Android apps and the command line say what the agent is doing ("Looking for last month's electricity bill") instead of the tool's name, when tool calls are shown. (#789)

### Fixed

- A goal that ran again after being held back (the day's share spent, the budget used up, a failed turn) no longer keeps showing that reason when its turn wrote no note of its own. (#789)
- Asking for a goal's details from inside the goal's own turn no longer asks which goal. (#789)

## [0.235.1] - 2026-11-25

### Fixed

- A computer with several sources mid-scan no longer rereads and rehashes every attachment of a large mail source on each page, which kept the daemon busy reading gigabytes a minute. (#788)

## [0.235.0] - 2026-11-24

### Added

- Dismiss a feed card with one gesture (a swipe on Android, a long press on iPhone, a button on the dashboard), dismiss a whole stack or every read card, and undo it. (#787)

## [0.234.3] - 2026-11-24

### Fixed

- Screens and the agent no longer mention schedules, which goals replaced. (#786)

## [0.234.2] - 2026-11-24

### Fixed

- On the iPhone and Android apps, Years and Months open at once and scrolling back through older photos stays smooth, because the apps read only the part of the library on screen. (#785)
- On Android, choosing a year or month opens the photos at that place. (#785)

## [0.234.1] - 2026-11-23

### Fixed

- The Android app takes back its photo backup password on the server when backup is turned off, when you sign out, or when it has to make a new one, so no unused password stays valid. (#784)

## [0.234.0] - 2026-11-23

### Added

- Operators can see what the database and the file storage hold, by area, kind of file and person, with a daily trend, a projection of growth and the day a disk fills, on the Server page, in the iPhone and Android apps, with `teanode server storage` and through the agent. The operators are told when a disk is projected to fill within 30 days, and again within 7. (#772)

## [0.233.1] - 2026-11-23

### Changed

- The audit log no longer records the server's own bookkeeping (a dream finishing, a credential being used), and each change shows only the fields that changed. (#783)
- Reordering spending rules is one entry in the audit log. (#783)

### Fixed

- The audit log no longer shows an empty list changing to nothing as a change. (#783)

## [0.233.0] - 2026-11-23

### Changed

- Goals that run at their own pace now spend at most a share of the agent's daily budget between them (`agent.limits.goalShare`, half by default), in place of the 48 turns a day and 20 goals in progress. (#781)
- One Suggestions switch in the agent's settings replaces the switches for ideas and memory checks. (#781)
- A goal that needs you, or is done, now appears in the feed when the feed is where your agent tells you things. (#781)

### Removed

- The `agent.limits.goalTurnsPerDay` and `agent.limits.goalsInProgress` settings; a configuration that has them still loads. (#781)

## [0.232.0] - 2026-11-23

### Changed

- A schedule is now a goal that runs at set times or when mail arrives. Existing schedules become goals when the server upgrades; a switched-off schedule becomes a paused goal. Goals can be paused, run now and changed from the dashboard, the apps, `teanode agent goal` and the agent. (#775)
- What a goal on set times finds arrives in the feed, one stack per turn. The daily brief is a goal and arrives there too. (#775)

### Removed

- The schedule tool, the schedule operations (`ListAgentSchedules`, `SaveAgentSchedule`, `DeleteAgentSchedule`, `RunAgentSchedule`, `MoveAgentScheduleToGoal`) and `teanode agent schedule`. Use goals with `--time` or `--on-mail`. (#775)
- Answers by mail from scheduled runs. (#775)

## [0.231.0] - 2026-11-23

### Added

- Shopping lists have a check on each item: checking off without shopping buys it now, with no trip and no notice to the others, and unchecking soon after takes it back. (#773)
- Done shopping shows the cart first, with Snap the receipt and a confirmed Finish without a receipt. (#773)
- A trip finished by mistake can be resumed for three hours, with what it bought back in the cart. (#773)
- A shopping list can be searched by the words of its items, their store or aisle, in the apps, the dashboard, the CLI (`teanode shopping show --search`) and the agent. (#773)

### Changed

- On the store screen, items in a cart move to an "In the cart" section at the bottom, and Done shopping shows how many items are in the cart. (#773)
- A receipt snapped at Done still records prices for what Done just bought. (#773)

## [0.230.10] - 2026-11-23

### Fixed

- iPhone and Android: a message that asks about a mail, file, photo, recording or transaction shows it above the message while the agent is still answering. (#767)

## [0.230.9] - 2026-11-23

### Fixed

- Pulling the Feed down to refresh no longer leaves the page stuck pulled down on the iPhone. (#780)

## [0.230.8] - 2026-11-23

### Fixed

- iPhone: at the largest text sizes, the agenda in a brief card shows each time whole instead of breaking it across lines. (#776)

## [0.230.7] - 2026-11-23

### Changed

- A mail, memory page, transaction, recording or photo shown above a message you sent opens when you tap it, on the dashboard, iPhone and Android. (#771)

### Fixed

- On the iPhone and Android, the setting that keeps a subscription's mail out of the Inbox is called "Keep out of the Inbox" instead of "Mute". (#770)

## [0.230.6] - 2026-11-23

### Security

- The server is built with Go 1.26.11, which fixes a flaw in its HTTP handling. (#759)

## [0.230.5] - 2026-11-23

### Fixed

- The agent's nightly look for ideas reads your mail and calendar again when it also remembers things from recorded meetings. (#769)

## [0.230.4] - 2026-11-23

### Changed

- The dashboard's button that opens the chat drawer shows a chat bubble. (#768)

## [0.230.3] - 2026-11-23

### Fixed

- Mail forwarded from Gmail is no longer refused when its sender signs from a subdomain, lists signed headers twice, or sends from a no-reply domain with no mail servers. (#766)

## [0.230.2] - 2026-11-23

### Fixed

- Android testers can install every new build: build numbers only grow. (#760)

## [0.230.1] - 2026-11-23

### Changed

- The Android app draws its maps from your TeaNode server, like the dashboard, using the map style in the server's places settings. The phone no longer asks OpenStreetMap for map tiles itself. (#774)

## [0.230.0] - 2026-11-23

### Added

- A feed of cards from the agent on the dashboard, iPhone and Android: alerts, ideas, scheduled briefs, goal news and coding session questions, with buttons to answer, a heart, Discuss, and stacks that open to show the rest. (#765)

### Changed

- What the agent says without being asked goes to the feed instead of the main conversation; a setting sends it back. (#765)

## [0.229.1] - 2026-11-19

### Fixed

- The dashboard message box keeps the add button on the left and send on the right when a long message wraps. (#764)

## [0.229.0] - 2026-11-16

### Added

- An Android app for testers, through a Firebase App Distribution invite link. (#756)
- Android notifications through the push relay. (#756)
- The server takes Android phones, photos and turns. (#756)

## [0.228.1] - 2026-11-16

### Changed

- The message box on the dashboard and the iPhone is one line until the words wrap, with calling and voice messages in the add menu, and a quieter hold-to-talk bar. (#758)
- Earlier messages load when you pull down past the top and let go, and the message you were reading stays in place. (#758)

## [0.228.0] - 2026-11-14

### Added

- Coding sessions on the dashboard and the iPhone app can be dictated to: the microphone beside Send puts what you say into the box. (#757)

## [0.227.1] - 2026-11-13

### Changed

- The iPhone app's sign-in field shows example.com as its example address. (#755)

## [0.227.0] - 2026-11-13

### Added

- The iPhone app's sign-in screen explains how to set up your own TeaNode server, with the install command to copy. (#754)

## [0.226.4] - 2026-11-12

### Fixed

- A Claude Code or Codex session in a checkout with more than one git remote is shown its own repository's memory, not another remote's, and a checkout on one computer is matched to the same repository profiled on another even when that one has a second remote. (#753)

## [0.226.3] - 2026-11-11

### Fixed

- Typing an answer to a Claude Code question or plan no longer notifies the phone again with every key. (#752)

## [0.226.2] - 2026-11-11

### Fixed

- The iPhone app no longer closes as soon as it opens when an account is signed in. (#751)

## [0.226.1] - 2026-11-11

### Fixed

- Mail whose signing domain is a parent or sibling of the From domain now passes DMARC under relaxed alignment, instead of being refused under a reject policy. (#750)
- Mail forwarded by Gmail that passed DMARC when it reached Gmail is accepted, on the strength of Gmail's ARC seal, even when the forwarding broke its signature. (#750)
- Mail that passed DMARC is no longer marked as failing its checks on the dashboard, the iPhone app or the command line because SPF or a signature failed on the way. (#750)

## [0.226.0] - 2026-11-11

### Added

- Location: a banner on the iPhone and the dashboard says what you can't see and why, with a button to fix it (Settings, Resume, Turn On Recording or Sharing). `teanode location people` and the agent say the same. (#749)

### Changed

- Location: you see no more of a circle member's location than you share with them. Share your visits to see theirs, share where you are to see where they are, or share nothing and see nothing. A phone set to While Using shares no visits, and Location off, recording off or a pause shares nothing. (#749)
- Location: arrival and departure notices about others come only while you share your own visits. (#749)

## [0.225.1] - 2026-11-10

### Fixed

- A memory check asks only whether something that happened, like a past trip, is right, instead of whether it has changed. (#748)
- iPhone and dashboard: a question the agent is waiting on stays at the bottom of the chat when you come back to it, instead of showing above the messages before it. (#748)

## [0.225.0] - 2026-11-10

### Added

- Shopping: the iPhone store field suggests your stores as you type, and each store heading has a + that adds an item already set to that store (and aisle, on the dashboard). (#746)

### Changed

- Shopping: adding an item that reads like one already on your lists asks first, so you can need the bought one again or open it instead of adding a second. (#746)

### Fixed

- iPad: the tabs floating along the top stay on screen in a chat and a coding session. (#746)
- iPhone: a shopping list's shoppers line and By store / By aisle toggle line up with the title and cards instead of sitting further in. (#746)

## [0.224.3] - 2026-11-10

### Changed

- Shopping items get a picture far more often: from the search service when a store's page refuses, and otherwise a clear photo of the thing when no page shows the very product (never for a store's own brand). (#747)

## [0.224.2] - 2026-11-08

### Fixed

- iPhone: a coding session no longer shows a blank screen below its last turn until you scroll up. (#739)

## [0.224.1] - 2026-11-06

### Fixed

- iPhone: Read aloud says why a message cannot be heard and falls back to the phone's own voice, warns when the volume is all the way down, and no longer disturbs a meeting recording. (#738)

## [0.224.0] - 2026-11-06

### Added

- Hold a message in an iPhone chat and choose Read aloud to hear it in your agent's voice, or in the phone's own voice when the server has none. (#737)

## [0.223.0] - 2026-11-06

### Added

- The iPhone app tells you when a newer build or version can be installed, from TestFlight or the App Store, whichever you installed it from. Not now hides that update; Settings still offers it. (#735)
- `teanode upgrade app testflight|appstore` says the newest iPhone app on a channel. (#735)

## [0.222.1] - 2026-11-06

### Fixed

- A trip note, idea or greeting can no longer be sent twice after a server restart, or when the same trip is on two calendars. (#736)

## [0.222.0] - 2026-11-05

### Added

- Before a trip your agent plans the day you leave around your calendar and check-in, reads the pages your booking messages link to, and sends a note the day before with what has arrived since. (#734)

### Changed

- Your agent now starts a conversation without the app or dashboard being open: it reaches your phone during your day, up to once a day, and stays quiet overnight. "Not now" still pauses it. (#734)

## [0.221.0] - 2026-11-05

### Added

- Your agent now knows where you are and which bills, deadlines and parcels are near, in every conversation, without being told. (#733)
- When a goal finishes while you are away, your agent tells you how it ended in your main chat. (#733)

### Fixed

- `teanode agent conversation show` no longer prints the agent's own instructions as if you had said them. (#733)

## [0.220.1] - 2026-11-05

### Fixed

- A server with `perDomain` certificates and `dns-01` for its own wildcard can renew that wildcard when it serves domains outside the hosted zone. (#732)

## [0.220.0] - 2026-11-05

### Added

- A few days before a trip on your calendar, your agent offers the forecast, the drive, what is still open from the booking, and things to do there. Once per trip, and `teanode agent speak-first --reason trip` asks for it. (#731)
- Your agent keeps your calendar in mind in every conversation without being asked. It is left out of chats with other people. (#731)

### Removed

- `transcriptionConsent` on a call's members, which nobody has answered since calls stopped asking. (#731)

### Fixed

- A booking confirmation by mail is now offered for your calendar. (#731)
- Cancelling a held reply in conversation teaches the next reply, and a fact you tell your agent to forget stays forgotten. (#731)
- Telling your agent an alert was yours no longer mutes that kind of alert, and a late notice no longer brings back a bill you stopped. (#731)
- Alerts, mail sorting and watches check what is on your calendar and what your agent remembers before calling a charge or a sign-in unexpected, and an alert you answered is not raised again. (#731)

## [0.219.0] - 2026-11-05

### Added

- Adding a shopping item lists similar items already on your lists, on the dashboard and iPhone, so you can open one instead of adding a duplicate. `teanode shopping similar` and the agent's shopping tool do the same comparison. (#730)
- A bought shopping item can be needed again from its own dialog or sheet. (#730)

## [0.218.2] - 2026-11-04

### Fixed

- Opening a coding notification on the iPhone when the app wasn't running no longer says Coding is turned off on the server. (#727)

## [0.218.1] - 2026-11-04

### Changed

- New videos are described as they arrive, from frames across the clip, so a search finds them by what happens in them. (#729)

## [0.218.0] - 2026-11-04

### Added

- Schedules can run when mail arrives: choose When mail arrives in a schedule's editor (dashboard or iPhone), `--on-mail` on the command line, or `on_mail` in the agent's schedule tool, with the same conditions as a mailbox rule. Each run is told which messages set it off. (#728)

## [0.217.0] - 2026-11-04

### Added

- Calls with many people show the person speaking large above a row of everyone else, and you can tap anyone to keep them large. Only that picture is sent at full size, so big video calls use far less data. (#725)

## [0.216.0] - 2026-11-03

### Added

- A call can start as a voice call or a video call, and in a group you can choose who it rings; the others can still join from the chat. (#723)
- People on a call see who has their microphone off, marked beside their name. (#723)

### Fixed

- Everybody on a call shows their own picture, instead of an initial in the same color. (#723)

## [0.215.0] - 2026-11-03

### Added

- Your agent, a program you connect over MCP, and `teanode agent conversation say` can write in your chats under your own name, mentioning people with @, as well as under your agent's. (#726)

### Fixed

- Location: a trip is no longer missing when the iPhone reported leaving one place at the moment it reported reaching the next; its times come from the phone's motion activity or positions. (#724)

## [0.214.0] - 2026-11-03

### Added

- The iPhone app's Search tab offers the app's pages by name: type "passkeys", "domains" or "receipts" to jump to Settings › Passkeys, Settings › Manage › Domains or Finance › Receipts. (#722)

## [0.213.1] - 2026-11-03

### Fixed

- A chat's menu on the iPhone no longer shows a stray tick or blank rows when someone reads or writes while it is open. (#721)

## [0.213.0] - 2026-11-03

### Added

- A voice message with no words can be transcribed by anyone in the chat, paid by their own agent: Transcribe under the bubble on the dashboard and the iPhone, or `teanode agent conversation transcribe`. (#720)

## [0.212.0] - 2026-11-03

### Added

- Voice and video calls in chats with other people. A call rings everyone else in the chat on their iPhone (even when locked) and in the dashboard, starts with audio, and anyone can turn their camera on. A chat with a call going shows a banner to join it. Anyone on a call can turn on transcription: everybody is told in a notice they can close, and the call is transcribed and summarized into the chat. A call can be minimized so you can read mail, look at photos or write in the chat while on it. (#717)
- `teanode agent conversation calls` and `call` list a chat's calls and show one with its transcript. (#717)

## [0.211.3] - 2026-11-03

### Fixed

- The chat no longer flashes the agent's ideas while a conversation is loading. (#718)
- Voice messages recorded on the iPhone in a chat with people are sent instead of failing. (#719)

## [0.211.2] - 2026-11-02

### Fixed

- A message written while the agent is working no longer makes the conversation show that turn twice after the app reconnects. (#716)

## [0.211.1] - 2026-11-02

### Fixed

- A file attached to your own message shows its name, in the light and dark themes. (#715)

## [0.211.0] - 2026-11-02

### Added

- Dictate into a conversation, a chat or your journal's own words with the microphone. (#705)
- Voice messages in chats with people: switch the composer to voice, hold to talk, release to send. Everyone can play it, and its words appear under it. (#705)

## [0.210.0] - 2026-11-02

### Added

- Send yourself a file in your main chat: a coding session over MCP (`share_file` with `to: "main_chat"`, uploading bytes it holds to a signed address), the agent from another conversation or a reminder, or `teanode agent send-file`. Your phone is told, a linked chat app gets the file, and a page or a PDF sent this way opens in place. (#702)
- Share all of your finance at once, at the spending or transactions level, including accounts you link later; the person you share with sees one combined view without your account names or balances. (#712)

### Fixed

- iPhone: the Calendar's Today and views, and the Select mode actions in Photos and albums, are no longer covered by the tab bar. (#704)

## [0.209.1] - 2026-11-01

### Fixed

- iPhone: Finance, Contacts, Journal and Photos show the menu of their other pages under the title as soon as the screen opens, so a page with nothing to scroll can still switch to the others. (#700)

## [0.209.0] - 2026-11-01

### Added

- New photos are read as they arrive: each picture taken in the last 30 days is described so a search finds it, and a receipt in one is recorded in Finance and matched to its charge, a statement's transactions are added to the account you imported before, and a paystub or W-2 is kept with your tax documents. A receipt already recorded from its mail is not recorded twice. Turn it off in your preferences, in the iPhone's photo settings, or with `teanode photo reading off`. (#696)

## [0.208.0] - 2026-11-01

### Added

- The iPhone app watches the nearest branches of the stores your shopping lists need something from, so walking into one reminds you what your lists need there, and the stop is in your location history. `teanode shopping watched-stores` shows which. (#695)

## [0.207.4] - 2026-11-01

### Changed

- A program you connected over MCP can read the locations people share with you and the recordings others shared with you. Passwords stays closed to programs. (#694)
- The browser extension's TeaNode button opens a dropdown with the logins saved for the site you are on. Ctrl+Shift+L then Enter fills the first one. The chat with your agent opens in Chrome's side panel from that dropdown, and the extension no longer draws a panel, a suggestion or a save bar into websites. A login you just typed is offered from the dropdown, marked by a + on the button. The extension needs Chrome 127 or later. Reload it in chrome://extensions after upgrading. (#693)

## [0.207.3] - 2026-10-29

### Fixed

- Location: a stop of no length that the iPhone reported near where you already were no longer shows as a visit with its own place, and the trip after it starts from the place you really left. (#687)
- Location: leaving a place that the iPhone reported twice no longer shows the place twice, and the trip after it is no longer missing. (#687)
- Location: on the dashboard, a visit's menu and pictures sit inside its card. (#687)

## [0.207.2] - 2026-10-29

### Changed

- A program you connected over MCP can read and write your journal, as your own conversation does. (#689)

### Fixed

- A large Passwords list on a slow server is no longer cut off a moment after it starts arriving: the time to receive it now starts once it is ready to send. (#690)
- Answering a goal in its own conversation no longer makes the agent work on a different goal whose page was left open in your browser. (#691)
- The journal's time worked no longer comes out short on a day spent in several coding sessions at once: the time between your messages in different sessions now counts. (#692)

## [0.207.1] - 2026-10-28

### Fixed

- On an iPad, the app calls the device an iPad instead of an iPhone, and Passwords says Touch ID on a device with a fingerprint sensor. (#688)

## [0.207.0] - 2026-10-28

### Added

- Command-Return sends a message from a keyboard on the iPad. (#686)

### Fixed

- On the iPad held upright, the app opens on the page with the tabs along the top, the sidebar a button away. (#686)
- Opening Location, Health, Passwords, Shopping or Journal on the iPad as the app starts opens it instead of saying it is off. (#686)
- On the iPad, coding sessions, recording transcripts, subscriptions, release notes, documents, the journal and knowledge pages keep their lines to a readable width; Location's lists are a panel at the side of the map; the sign-in form is centered. (#686)

## [0.206.2] - 2026-10-28

### Fixed

- Running more than one instance against one database: each instance must have its own name (a second one under a name in use refuses to start); background work, notifications and certificate orders happen once rather than once per instance; the limits on guessing a password count across instances; and an agent turn is never run twice in one conversation or carried on twice after a restart. (#684)

## [0.206.1] - 2026-10-28

### Fixed

- The search box at the top of the dashboard's side menu lines up with the menu rows. (#685)

## [0.206.0] - 2026-10-27

### Added

- Location: forget one visit that did not happen, such as a stop at a shop you only drove past, on the dashboard, the iPhone app, the command line and through the agent. (#679)

### Fixed

- Location: driving past a place you have been to no longer records a stop there when your phone tells only of leaving it. (#679)
- iPhone: the Location drawer reaches the bottom of the screen, and pulled up it no longer goes under the buttons at the top. (#679)

## [0.205.1] - 2026-10-27

### Fixed

- Sending a journal correction the story already keeps no longer adds a second copy. The agent, the command line and the dashboard all say it was already kept. (#681)

## [0.205.0] - 2026-10-27

### Added

- Control-K offers the dashboard's pages, the tabs inside them and your mail folders by name as you type, and Enter jumps to the one highlighted; the last row still searches everything. (#682)

### Fixed

- The agent no longer repeats the same change over and over in one turn: a change that answered the same twice is not made a third time. (#680)
- Search everything shows the photos it finds as pictures rather than file names, on the dashboard and the iPhone. (#683)
- A match in your main chat is titled Main chat in search everything. (#683)

## [0.204.1] - 2026-10-27

### Fixed

- Location: distances of trips, travel totals and places found are in miles for people whose account uses US units, on the dashboard, the iPhone app, the command line and through the agent. (#674)

## [0.204.0] - 2026-10-27

### Added

- Journal: a day shows your trips to the shops; on the dashboard you can pin anything from the day's timeline to it and remove a story; the iPhone app searches your journal, pins and removes things on a day, and removes a story. (#673)

## [0.203.1] - 2026-10-27

### Fixed

- A file or picture sent to a Claude Code session from the phone, the dashboard or the command line is sent, instead of being left typed in the session's prompt. (#672)
- In the iPhone app, an album opened from a circle's page right after the page appears has its title and actions, and a failure to load the circle's albums is shown. (#671)

## [0.203.0] - 2026-10-27

### Added

- Location: trips between the places you go, each part sorted into walk, run, bike, car, bus, train, boat or plane, which you can correct, and how far you traveled each way by day, week, month and year, on the dashboard, the iPhone app, the command line and through the agent. The iPhone app asks for Motion & Fitness in Location setup to tell walking, cycling and driving apart. (#667)

## [0.202.0] - 2026-10-27

### Added

- Journal: a page for each day linking what happened, with your words, mood and the weather, a story TeaNode writes in its dreams, and weeks, months and years to zoom out to. On the dashboard, the iPhone app, the command line (`teanode journal`) and for the agent. (#666)
- Units: choose metric or US units for your account; the journal's weather and distances follow it. (#666)

## [0.201.0] - 2026-10-27

### Added

- Shopping lists on the dashboard, in the iPhone app, with `teanode shopping` and through the agent: named lists shared with a circle or a person, checked off live at the store across several lists, items with pictures (a pictures layout, and a lightbox to see one close up) and prices over time, Done without a receipt, import from pasted text or a screenshot, a reminder on arriving at a store, and every receipt checking off what it bought. (#661)

## [0.200.1] - 2026-10-27

### Changed

- A coding session's question no longer appears in the main chat or the linked chat apps. Your phone is told instead, and tapping the notification opens the session on the Coding screen, where you answer it. (#669)

## [0.200.0] - 2026-10-27

### Added

- A circle's page, on the dashboard and in the iPhone app, shows the circle's albums and the albums shared with everyone in it, and makes a new album for the circle. `teanode photo album list --circle` and the agent list the same albums. (#665)

### Fixed

- Location: visits that were stored covering a trip (a place you had left shown as where you were for hours) are corrected. (#662)

## [0.199.5] - 2026-10-26

### Fixed

- Android calendar apps that sync with sync-collection, such as a phone maker's built-in calendar, now show TeaNode's calendars and their events. (#668)

## [0.199.4] - 2026-10-26

### Changed

- Search everything shows each photo it finds with its picture, on the iPhone and the dashboard, not only its file name. (#663)

## [0.199.3] - 2026-10-26

### Fixed

- iPhone: a photo, an artifact or Save as recording opened from a message no longer closes by itself while an answer is streaming in. (#660)

## [0.199.2] - 2026-10-26

### Fixed

- iPhone: renaming or deleting an account of imported statements in Finance, and comparing codes for a changed key in Passwords, no longer close by themselves. (#658)

## [0.199.1] - 2026-10-26

### Fixed

- iPhone: naming an unnamed person from a photo's Info no longer closes the sheet as soon as it opens. (#657)

## [0.199.0] - 2026-10-26

### Added

- iPhone: tapping "files could not be backed up" on the photo backup screen lists those files with their photo, which part failed and why, and lets you try one again or skip it. (#652)

## [0.198.1] - 2026-10-26

### Fixed

- Location: when a phone reports leaving a place hours late, the visit there ends where the next stop began instead of covering the whole trip, and nobody is told "left" hours afterwards. (#653)

## [0.198.0] - 2026-10-26

### Added

- Location: mute one person's arrived and left notifications for an hour, until tomorrow morning, or until you unmute, on the dashboard, the iPhone app, the command line and through the agent. (#650)

### Changed

- Location: you are no longer told that somebody arrived at or left a place when you were there too, such as arriving home together. (#650)

## [0.197.0] - 2026-10-25

### Added

- Location: choosing somebody who shares where they have been draws their path on the map right away: today's on the dashboard, and on the iPhone the day their list shows, with the places they went. (#644)

## [0.196.0] - 2026-10-25

### Added

- Mention someone in a group chat with @ and their name, or everybody with @all, on the dashboard, the iPhone app and the command line. A mention starts no agent; their agent is a separate choice in the @ menu. (#649)
- Each chat has a notification setting: all messages, only mentions, or off. It replaces muting for 8 hours or until unmuted; a chat that was muted is now off. (#649)

## [0.195.11] - 2026-10-25

### Fixed

- Phone notifications are in the language you read TeaNode in (English, Chinese or Japanese), not always English. (#647)
- iPhone: replying to someone in a group chat names them above the message box, not your agent. (#648)

## [0.195.10] - 2026-10-24

### Fixed

- The iPhone app no longer closes when you turn "My agent remembers this chat" or "Others may ask my agent here" on or off. (#645)
- A mailbox address with a dot in it, such as first.last@, is listed with the mailbox's addresses again and can be used to send from and to sign in with an app password. (#646)

## [0.195.9] - 2026-10-24

### Fixed

- Location: the people you share with are no longer told you left or arrived at a place you stayed at, as happened after the iPhone app was updated. (#641)

## [0.195.8] - 2026-10-24

### Fixed

- When the server runs out of storage space, the iPhone's photo backup says it is waiting for the server and why, instead of saying it is waiting for Wi-Fi. (#643)

## [0.195.7] - 2026-10-24

### Fixed

- Resuming location recording right after pausing it starts the visit at the place you are in again, instead of leaving a gap until the next visit. (#642)

## [0.195.6] - 2026-10-23

### Fixed

- On the iPhone, a chat no longer jumps while scrolling past a message with a link preview. (#640)

## [0.195.5] - 2026-10-23

### Fixed

- Reading a Codex session's history through herdr works when Codex's hook reported it for another pane. (#639)
- The coding page's "no agents" and "no turns" sentences are centered in a wide pane. (#639)

## [0.195.4] - 2026-10-23

### Fixed

- Your agent can type into and choose in form fields that sit inside their labels in your browser, and `evaluate` works in your own tab. (#638)
- A screenshot your agent takes reaches a program using TeaNode's tools over MCP as a picture. (#638)

## [0.195.3] - 2026-10-23

### Fixed

- The prompt box of a coding session on the dashboard sends on Enter, takes a new line on Shift with Enter, and fills its row like the agent drawer's. (#637)

## [0.195.2] - 2026-10-23

### Fixed

- A program your agent runs in a session on your computer no longer loses what it wrote or drew last when it exits. (#635)

## [0.195.1] - 2026-10-23

### Fixed

- The iPhone app's picture in the app switcher no longer shows lists with words in the other appearance's colors. (#636)

## [0.195.0] - 2026-10-23

### Added

- Pause location recording for an hour, until tomorrow morning, or until you resume, from the iPhone, the dashboard, `teanode location pause` or your agent; the people you share with see that it is paused, and the timeline shows the gap. (#634)

## [0.194.0] - 2026-10-23

### Added

- Share a finance account at a level (balance, spending, transactions), a recording (summary or transcript), and keep a circle address book every member edits. (#633)
- A Sharing page, `teanode sharing`, and the circle tool's `sharing`: everything you share and everything shared with you, with stop and decline, and a note when something is shared with you. (#633)
- Album shares can include the names of the faces, off by default. (#633)

### Fixed

- The agent no longer repeats other people's calendars or photos into a chat, reads another person's location in a run a mail or webhook started, or reads Health shared with the person. (#633)
- Shared memory pages no longer quote recordings or show facts drawn only from finance, recordings, location or private events, and their shares follow a moved page. (#633)
- An album reader no longer gets the names of faces, the capture time zone or the original's digest unless the share includes them, and a playback address stops working when the share ends. (#633)
- A calendar shared at busy no longer shows its title, and shares stop reaching people without calendar access. (#633)

## [0.193.8] - 2026-10-22

### Changed

- The agent's prompt is shorter: tool guidance that repeated a tool's own description or refusals is gone, and a mail draft with HTML now says in its answer what mail clients will not keep. (#631)

### Security

- An operator signed in as a person can no longer create tokens, passkeys or app passwords for them. (#632)
- Only the operator or an account manager can list every mailbox on the server. (#632)
- Mail to a disabled account is refused, and its forward rules and away reply no longer run. (#632)
- The Operator role no longer holds `agent:act`. On upgrade it is removed from an existing Operator role; give it back to a role of your own if you rely on it. (#632)

## [0.193.7] - 2026-10-22

### Security

- Sign-in and request limits hold under load: a full limiter table, a whole IPv6 network, app-password guesses, anonymous GraphQL, password-change guesses, single sign-on and mail connections are all bounded. (#630)
- A cookie-authenticated write started by another site's page is refused, and revoking a credential closes the sockets it opened. (#630)
- Changing your password or signing out everywhere also signs out the phone app, the browser extension and the command line. (#630)
- The agent asks before changing your notification address, and runs nobody is present for cannot add standing instructions, make share links or fetch addresses a search did not return. (#630)
- Location stays out of group chats, album place sharing covers only the owner's photos, and a disabled account's albums reach nobody. (#630)
- Mail submission refuses two From headers; IMAP and mail rendering are bounded against slow requests; invitations from outside lose their alarms and attachments. (#630)
- Webhook and relay aliases cannot reach the server's own network, and relay passwords are sealed at rest. (#630)

## [0.193.6] - 2026-10-22

### Fixed

- Background runs that may only read memory, knowledge or to-dos are no longer offered their writing actions, so they stop spending rounds on refused calls. (#625)

## [0.193.5] - 2026-10-22

### Fixed

- Passwords: Show reveals a password even when pressed just as the item opens. (#629)

## [0.193.4] - 2026-10-22

### Fixed

- Link previews show for sites that refuse a client speaking only HTTP/1.1. (#624)

## [0.193.3] - 2026-10-22

### Fixed

- A long Passwords list on a slow server is no longer cut off before it reaches the reader. (#627)
- Locking Passwords on the dashboard while it is reading no longer leaves a stale record behind that could mark an item as changed back by the server. (#627)

## [0.193.2] - 2026-10-22

### Changed

- Passwords on the dashboard stays open when you reload the page or open it in another tab, and the Chrome extension stays open when Chrome restarts, until the lock time passes, instead of asking for your passphrase each time. (#626)
- The Chrome extension's Passwords window says when its fill shortcut is not set, with a button to set one. (#626)

## [0.193.1] - 2026-10-22

### Fixed

- iPhone: a coding session's tool calls that wrap onto two lines read from the left. (#623)

## [0.193.0] - 2026-10-21

### Added

- Passwords: keep logins, passkeys, one-time codes, cards and notes on your own server, encrypted so only your devices can read them. Fill them from the Chrome extension, the iPhone (turn on TeaNode in AutoFill settings) and the dashboard, share some with your circles, and let the agent sign in with the ones you choose. (#617)

## [0.192.3] - 2026-10-21

### Security

- The agent's view of an attached tab's network traffic can no longer include TeaNode's own requests. (#622)

## [0.192.2] - 2026-10-21

### Security

- The agent can no longer reach the person's own files or TeaNode itself through an attached browser tab. (#621)

## [0.192.1] - 2026-10-21

### Fixed

- iPhone: choosing a person on Location shows their visits without also opening their card; tap their name at the top of the drawer for the card. (#618)
- Location map: people at the same spot are drawn as one group with the chosen person in front, instead of hiding each other; press it to choose one. (#618)
- Dashboard: while another person's location is shown, Location offers no Photos button, Check in or Sharing tab, and choosing someone from Sharing opens their visits. (#618)
- iPhone: the accounts in Settings are no longer green. (#618)
- Dashboard: the time a person arrived is short enough to stay on one line on a phone. (#618)

## [0.192.0] - 2026-10-21

### Added

- iPhone: pinch the photo library to show more or fewer photos a row. (#619)

### Changed

- iPhone: Years, Months and All are in the tab bar, between the tab and Search once it collapses, as in the Photos app. (#619)

## [0.191.0] - 2026-10-21

### Added

- A link in a chat is shown short and opens without its tracking parameters, and a message with a link shows a card under it with the page's picture, site, title and description, on the dashboard and in the iPhone app. The server reads the page and its picture itself, so the linked site learns nothing about who is reading. `teanode link preview` prints the same. (#611)
- In the iPhone app, web links open in an in-app browser that slides up from the bottom. (#611)

## [0.190.0] - 2026-10-21

### Added

- Taking over your browser tab from a phone lays the tab out at your phone's width while you hold it, and the picture pinches to zoom and drags to pan. (#615)

## [0.189.1] - 2026-10-21

### Changed

- iPhone: Location is a map of the whole screen, with Visits, Places and Sharing in a drawer over it that opens at half height and drags up to the whole screen or down out of the way. (#614)

## [0.189.0] - 2026-10-21

### Added

- Watch your browser tab live from the dashboard's Browser page, on any device, take it over to click and type in it yourself, and hand it back to your agent. Your agent can ask you to when a step is yours to do. Update the TeaNode extension to use it. (#612)
- `teanode agent tab` shows your browser's tabs and who holds them; `teanode agent tab hand-back` gives the tab back. (#612)

## [0.188.0] - 2026-10-20

### Added

- A card for each person: tap someone in a chat, on Location, in Circles or Contacts to see where they are, the health they share, photos, mail, recordings and memory about them, with buttons to message, call and mail. On the dashboard at /people, and `teanode circle person`. (#606)
- A recording speaker can be tied to a contact, so their card lists the recordings they speak in. (#606)

### Fixed

- Deleting a contact no longer leaves memory pages naming it, and pages naming contacts already deleted are tied again by name or untied. (#606)

## [0.187.1] - 2026-10-20

### Changed

- The agent loads the tools it needs by name, and only the closest matches of a search, so turns that reach for a less common tool carry fewer tool definitions and take fewer rounds. Dreams no longer spend a round finding the knowledge tool. (#609)

## [0.187.0] - 2026-10-20

### Added

- One search across your chats, mail, contacts, photos, memory, documents, recordings, places and finance: Control-K on the dashboard, the Search tab in the iPhone app, and `teanode search`. (#605)

### Changed

- The iPhone app is reached through a tab bar of icons (Chats, Mail, Photos, More and Search) instead of the side menu. You choose the three parts in it from More's Edit button. (#605)

## [0.186.1] - 2026-10-20

### Fixed

- Location: driving past a place you labeled is no longer a visit, and the people you share your location with are not told you arrived and left. A short stop there still counts. (#607)
- Location: a visit iOS reported twice is one visit, not a visit that lasted no time followed by another. (#607)
- Location: on the dashboard, the day filter of Visits lines up with its button, and keeps its width when no day is chosen. (#607)

## [0.186.0] - 2026-10-20

### Added

- A coding session open on the Coding page or in the iPhone app shows the agents it started for the current request, under the agent that started each one, with whether each runs, is done or was stopped. The computer's TeaNode program must be updated for it. (#602)

## [0.185.4] - 2026-10-19

### Fixed

- iPhone: tables, lists and code blocks in a coding session's turns are drawn, not shown as raw Markdown. (#604)

## [0.185.3] - 2026-10-19

### Changed

- `teanode contact list` shows who each contact is linked to in your circles. (#603)

## [0.185.2] - 2026-10-19

### Changed

- The command line and the assistant say a contact is linked or unlinked, the same words as the dashboard and the iPhone. (#601)

## [0.185.1] - 2026-10-19

### Fixed

- On the dashboard's Location page, a person's arrival says its day when it was not today, so an old visit no longer reads as this evening's. (#600)

## [0.185.0] - 2026-10-19

### Added

- A coding session that is working shows animated dots under its last turn, as the agent chat does while it answers, on the iPhone and the dashboard's Coding page. (#599)

## [0.184.2] - 2026-10-19

### Fixed

- On the dashboard, someone who joins a family that already shares is offered the Location setup, as on the iPhone. (#598)

## [0.184.1] - 2026-10-19

### Changed

- The dashboard's Location visits no longer have a label filter, as on the iPhone. Places keep theirs. (#597)
- Getting started says how to set up Location. (#597)

## [0.184.0] - 2026-10-19

### Added

- A contact can be linked to a person in your circles. Photos then shows them with their circle picture, Circles and Location open their photos, and the assistant finds "photos of" them. Contacts whose address is a mailbox of someone in your circles are suggested for you to confirm. Only you see the link. (#596)

### Changed

- On the iPhone, Location's label filter is a small menu in the places list's heading, and the visits list no longer has one. (#596)

## [0.183.0] - 2026-10-19

### Added

- Health: the iPhone app copies the Apple Health data you allow (steps, sleep, heart rate, workouts with routes and the rest) to your own server. The dashboard and the app chart it, `teanode health` prints it, and you can share some categories with your circles. Your agent reads it only after you turn on "Let the agent read Health data". (#591)

## [0.182.1] - 2026-10-19

### Fixed

- The iPhone app's picture in the app switcher no longer mixes light bubbles into a dark screen. (#595)

## [0.182.0] - 2026-10-19

### Added

- Location's visits show the photos you took during them, on the dashboard and the iPhone, and open Photos at exactly that visit. (#589)
- A photo's details show where it was taken on a map, named by your own place or the street. (#589)
- Each day on the dashboard's Location has a Map button that draws the day's path, and the assistant can read a day's path. (#589)

## [0.181.0] - 2026-10-19

### Added

- Calendar events can repeat on a custom schedule, such as every weekday or every two weeks on Monday and Thursday, on the dashboard and the iPhone. (#588)

### Changed

- The morning brief's days are chosen from a list of days instead of a switch each, and on the dashboard from day buttons instead of typed numbers. (#588)

## [0.180.4] - 2026-10-19

### Changed

- Photos: your albums come first on the Albums page, and suggested albums after them, on the dashboard and the iPhone. (#590)

## [0.180.3] - 2026-10-19

### Fixed

- The iPhone app no longer closes when Location's Visits opens with people sharing their location, or when a message with a picture is long-pressed. (#587)

## [0.180.2] - 2026-10-19

### Changed

- The dashboard's chats are at /chat, with a chat icon in the sidebar; old /agent links still open them. (#586)

### Fixed

- On the chats page the search box is as tall as the tabs and the button beside it. (#586)

## [0.180.1] - 2026-10-19

### Fixed

- A photo the iPhone reported as taken on 1 January 1970 takes its date from its filename, or counts as undated, instead of showing on 31 December 1969. (#585)

## [0.180.0] - 2026-10-19

### Added

- The TeaNode app runs on the iPad, with the side menu open beside the screen in landscape and portrait. (#578)

### Fixed

- The side menu shows no spinner in its middle while its chats or mail folders load. (#578)
- A swipe that opens the side menu no longer also opens the photo, person or row it began on, and a sideways strip scrolled away from its start scrolls back instead of opening the menu. (#578)
- Discarding a mail draft asks once instead of twice. (#578)
- Select in Mail, an album and a person's photos, and Edit on a contact and the management screens, are icons in the bar. (#578)

## [0.179.2] - 2026-10-19

### Fixed

- On the iPhone, Location's sharing rows wrap from the left at large text sizes, and the chosen person's latest time no longer reads as in the future. (#584)

## [0.179.1] - 2026-10-19

### Fixed

- The assistant asks before removing where photos were taken, as the dashboard, iPhone and command line do. (#583)

## [0.179.0] - 2026-10-18

### Added

- Change where photos were taken, or remove it, from the photo's details or for several chosen photos, on the dashboard, the iPhone, the command line and through the assistant. Removing asks first, and a removed location stays removed. (#580)

### Fixed

- On the iPhone, choosing another Photos collection in the side menu no longer leaves an album or a person open on top of it. (#580)

## [0.178.4] - 2026-10-18

### Changed

- On the iPhone, Location's Places and Sharing show no list of people; the people sharing with you are under Visits. (#579)

### Fixed

- The iPhone's Location page no longer says "in 0 sec." for a position taken just now. (#579)

## [0.178.3] - 2026-10-18

### Fixed

- On the iPhone, choosing another Finance part in the side menu closes a transaction list opened on the last one, and the taxpayer number row on a paystub or tax form is no longer cut off. (#581)

## [0.178.2] - 2026-10-18

### Changed

- On the iPhone's Location page, a person you choose stays chosen until you choose someone else; your own row or picture takes you back. (#576)

## [0.178.1] - 2026-10-18

### Fixed

- A new server whose operator saved services other than Photos still opens on the welcome page, which asks for the model key. (#575)
- The People page says when everyone found is hidden; a photo shared from the full-screen view in a chat is the original file; any file in a chat can be shared; the Mail side menu opens on its folders. (#575)
- The iPhone photo library scrolls smoothly and shows three photos to a row. (#575)

## [0.178.0] - 2026-10-18

### Added

- In a circle, say what somebody is to you (spouse, parent, child, sibling and more, or friend and colleague): they see the opposite side at once and are told, either of you can change or remove it, and only the two of you see it. Your agent knows it, so "ask my father" reaches the right person. (#573)
- Say how you are described (he, she or they) on your profile; until you do, you are described in neutral words and your agent never guesses. (#573)

## [0.177.3] - 2026-10-18

### Fixed

- On the Location map, a person's picture shows above the pin of the place they are at, and on a phone the place pins are round again. (#577)

## [0.177.2] - 2026-10-18

### Changed

- Changing a place's address lists the matches nearest that place first, on the dashboard, the iPhone, the command line and for the agent. (#572)

### Fixed

- The iPhone's import preview names the new account the rows would go into in one line, and the trades list's note is footnote text. (#574)

## [0.177.1] - 2026-10-18

### Security

- The dashboard's map uses MapLibre 6.4.1, which fixes a flaw in how map credits are cleaned. (#571)

## [0.177.0] - 2026-10-18

### Added

- The iPhone app continues an interrupted photo upload from where it stopped. (#570)
- A server used only for photos opens on Photos, and an empty photo library says how to fill it. (#570)

### Changed

- The first row of the side menu and the dashboard's sidebar is named Chats, since it holds the chats with people and groups as well as the agent's; the dashboard's filter for the chats with people says People. (#570)
- New conversations, groups and messages to someone start from the new-conversation menu at the top right, not rows in the chat list. (#570)
- Photo backup is in the Photos More menu; Location's lists are side menu rows. (#570)
- A file or photo in a chat opens with a tap, and its other actions are in the long-press menu. (#570)

### Fixed

- In the iPhone app, a row's symbol is the color of its words. (#570)
- In the iPhone app, the side menu opens on the items of Photos, Location or Finance instead of leaving them below the bottom of the screen. (#570)
- Sharing a file from a chat on the iPhone sends the original file under its name, not a converted copy. (#570)
- Choosing a collection from the side menu while Photo backup is open closes Photo backup. (#570)
- People on the iPhone says when everyone found is hidden, and "Show hidden" goes away when nobody is. (#570)

## [0.176.0] - 2026-10-18

### Added

- Photos: one person per contact, a face as the contact's picture, Live Photo playback, a video player in the iPhone app, collections in the side menu, WebP pictures, and zoom and pan on the dashboard. (#567)
- The assistant and the command line do with albums, faces, the trash, chats, circles, calendars, coding sessions and finance entry what the dashboard does. (#567)
- The iPhone app sets up the coding hooks, and photo backup resumes an interrupted upload. (#567)

### Fixed

- iPhone screens fit at the largest text, a disabled button is grey as a whole, and the side menu opens where it was left. (#567)

## [0.175.0] - 2026-10-18

### Added

- Location: the TeaNode app on your iPhone records the places you visit, when you arrived and how long you stayed, even while it is closed. Places are named from OpenStreetMap, and you can rename them and label them home, work, school, family or gym. Share where you are now, or where you have been too, with a circle or a person in it, and see them on a map; get a notification when someone arrives at or leaves a place they named. Your agent can answer where you went and search for places near you. Operators choose the place provider (OpenStreetMap's public server by default, a Photon server, or off) and the map style in the server settings; with a provider on, the server sends the position of each new place to it to look up its name. (#536)

## [0.174.0] - 2026-10-18

### Added

- Dashboard and iPhone: a Coding page for your herdr sessions. Read a session's transcript as it works, send it a prompt with files, switch between a workspace's tabs, open a new tab beside one, close one, and show a tab on the computer. (#534)
- Agent and command line: `focus` shows a session's tab on its computer (`teanode computer herdr focus <pane>`), and `open` opens a new tab beside a session (`teanode computer herdr open --pane <pane>`). `list` groups sessions by workspace and marks the tab on screen. `screen --color` keeps the terminal's colors and `read --detail` shows each tool call's input and result. (#534)
- Dashboard: a swipe from the left edge on a phone opens the side menu. (#534)
- Dashboard and iPhone: the Coding entry in the side menu counts the coding sessions that ask something. (#534)

### Removed

- The coding session dialog in the assistant's settings: its rows now open the Coding page. (#534)

### Fixed

- The program on each computer reads a pane's screen again only when something says it changed, instead of every pane every 3 seconds, which kept herdr busy on a core. (#534)
- A prompt typed while a coding session was still working now shows in its transcript. (#534)

## [0.173.0] - 2026-10-18

### Added

- On the dashboard and in the iPhone app, a follow-up can be added by hand, and a goal can be given one of the agent's schedules to run on. (#564)
- The iPhone app's photo backup says how much time is left, and can be paused and resumed. (#564)

### Fixed

- In the iPhone app: every mail row is the same height; a destructive button's symbol is red; Settings shows each account with its picture and name; the side menu opens where it was left; switches use TeaNode's green; a recording's preview actions are real buttons that fit at the largest text sizes; a goal no longer says its next check-in was hours ago; photo backup works through a large library in batches. (#564)

## [0.172.4] - 2026-10-18

### Changed

- Conversations page: the kind filter is a segmented control beside the search box, with New conversation at the end of the row. (#543)

## [0.172.3] - 2026-10-18

### Fixed

- On the iPhone, the lines between rows in a list are one length, error messages from the server read as sentences, and warnings show orange or red instead of green. (#559)

## [0.172.2] - 2026-10-18

### Fixed

- iPhone app: the app switcher shows the app in the appearance chosen in Settings, not partly in the system's. (#549)

## [0.172.1] - 2026-10-18

### Fixed

- Chat members panel: your own row shows your name, tags wrap instead of running off, and the heading no longer overlaps its line. (#542)

## [0.172.0] - 2026-10-18

### Added

- The command line reads, files, flags and sends your own mail (`teanode mailbox message`), and answers calendar invitations that arrived by mail (`teanode mailbox invitation`); the assistant can read and, with your confirmation, answer such invitations. (#558)

### Fixed

- The dashboard's calendar, drafts, mail list, contacts, recordings, knowledge graph and conversations pages fit a phone and line up on a desktop. (#561)

## [0.171.6] - 2026-10-18

### Fixed

- The dashboard's settings and operator pages line up on a phone, show badges only when something needs attention, and no longer shift width between tabs. (#562)

## [0.171.5] - 2026-10-18

### Fixed

- In the dialog that names a person in Photos, the note under the contact list no longer overlaps the list. (#553)

## [0.171.4] - 2026-10-18

### Fixed

- Photo uploads sent together from one phone no longer fail now and then with "the upload could not be stored". (#544)
- In the dashboard's photo viewer, the pencil beside the date opens the date dialog on the first click. (#544)
- Asking the agent for a person's photos no longer fails with "invalid arguments", and its photo listings no longer leave out favorites, videos or Live Photos it was not asked to. (#552)

## [0.171.3] - 2026-10-18

### Changed

- The dashboard's short actions, such as "Open Circles", "Set up" or "View mail", are buttons rather than underlined links. (#539)

## [0.171.2] - 2026-10-18

### Fixed

- Photos saved from messages on an iPhone, which arrive named as JPEGs but are HEIC, no longer fail processing with "The picture could not be read." (#551)

## [0.171.1] - 2026-10-18

### Fixed

- A mail or chat archive read from an attached computer no longer converts every attachment it has already sent again on each page, which kept LibreOffice busy on that computer for hours without progress. (#545)

## [0.171.0] - 2026-10-17

### Added

- Photos and videos, on by default and switched off in the server's services: a library beside mail, contacts and calendars. Upload from the dashboard or `teanode photo upload`, back up an iPhone in the background, browse by date, favorites, albums and people, search by place, file, camera and description, and keep a Trash for 30 days. Albums can be shared with a person or a circle to view or to add to, with or without where photos were taken. People are found in photos on the server and named from contacts; finding them can be turned off for the server or by each person. The agent can find, describe, date and organize photos, and a photo can be asked about in a conversation. Files go into the existing object store, so a backup of it and of the database keeps the photos; the release image carries ffmpeg, `heif-dec` and the face reader. (#531)

## [0.170.0] - 2026-10-17

### Added

- Circles of people on one server, chats between them (with or without their agents) in the drawer, and sharing of calendars, memory pages and paying skills within a circle. See "People on one server" in the getting-started guide. (#528)
- A profile picture for each account. (#528)

## [0.169.2] - 2026-10-17

### Fixed

- A paystub or W-2 you send to the agent is read by the dedicated reader instead of the chat model, which misread year-to-date amounts. (#530)
- An answer cut off by the server restarting is finished when it is back, instead of never coming. (#532)

## [0.169.1] - 2026-10-17

### Fixed

- The agent reads a long page in the browser a part at a time instead of reopening it. (#529)

## [0.169.0] - 2026-10-17

### Added

- The agent keeps track of bills, parcels, deadlines and coming events from your mail and tells you when one needs you, with a weekly look at what is on near you. (#526)

## [0.168.3] - 2026-10-17

### Changed

- When the agent hands over something that is only its best guess at what you asked for, it says so and where it came from. (#525)
- iOS builds reach TestFlight without waiting for the screenshots, and the screenshots take about a third of the time. (#527)

### Fixed

- The agent's tone and your "how you want me to sound" settings now apply in conversations, not only in messages it sends on its own. (#525)

## [0.168.2] - 2026-10-16

### Changed

- The agent reads pages built by scripts, lists the videos, sounds and pictures on a page, and reads a long page a part at a time. (#524)

## [0.168.1] - 2026-10-16

### Fixed

- A video or sound the agent sends plays in the iPhone chat instead of showing a crossed-out play button. (#523)

## [0.168.0] - 2026-10-16

### Added

- One command installs the assistant: `curl -fsSL https://teanode.com/get.sh | sh`. (#521)

## [0.167.2] - 2026-10-16

### Changed

- A new assistant on OpenAI thinks with the newest sol model and runs its small background jobs on the newest luna, instead of gpt-5-mini. (#520)

### Fixed

- A model that will not drop its reasoning can still call tools. (#520)

## [0.167.1] - 2026-10-16

### Fixed

- Restarting or upgrading from Server → About says the server came back only once the restarted server answers. (#522)

## [0.167.0] - 2026-10-16

### Added

- A new server's first operator starts the assistant from one page: a model service, its key, one button. `teanode services assistant` does the same from a terminal. (#519)

### Fixed

- A new agent's first greeting no longer lands in a second main conversation the chat does not show. (#519)
- The agent greets somebody who has just switched it on without waiting a minute. (#519)

## [0.166.4] - 2026-10-16

### Changed

- Server → Setup shows which steps are done and can restart the server and turn on your own agent in place. (#518)
- Model pickers offer only models that fit the slot. (#518)

### Fixed

- The agent's first greeting in a new conversation no longer fails with a database error. (#518)
- Turning your agent on makes the chat usable without reloading the page. (#518)
- The agent no longer describes itself as a mail server on a server without mail. (#518)

## [0.166.3] - 2026-10-16

### Fixed

- Your agent imports an OFX statement you attach in the chat directly, instead of working around it through a computer. (#517)

## [0.166.2] - 2026-10-15

### Changed

- The recording timeline lists which speaker labels were merged into which on every page, so the agent and the CLI find a merge without reading the whole transcript. (#515)

### Fixed

- Sharing a photo to TeaNode from the iPhone no longer closes the share sheet as it opens. (#516)

## [0.166.1] - 2026-10-15

### Fixed

- A link to a deleted recording no longer shows a raw server error beside "Not found". (#514)

## [0.166.0] - 2026-10-15

### Added

- Keyboard navigation across the dashboard: `g` then a letter goes to the inbox, the agent, calendar, knowledge, recordings, settings and more; `/` searches the page; `?` lists every key that works where you are. (#513)

## [0.165.0] - 2026-10-15

### Added

- An OpenAI provider can take a billing key, an organization admin key. With it the server checks the model prices against the provider's bill once a day, sets the ones that are missing or wrong, records each change in the audit log and tells the operators. The usage pages show what was billed beside the estimate. (#512)

## [0.164.2] - 2026-10-15

### Fixed

- A speaker label in a long recording whose same-voice check could not run when it was new is now checked at the next curation, instead of never. (#511)

## [0.164.1] - 2026-10-15

### Fixed

- On a phone, a dialog with several buttons shows all of them instead of cutting off the first. (#510)

## [0.164.0] - 2026-10-15

### Added

- Send files with a message to a Claude Code or Codex session through herdr: the agent's `herdr` tool, the attach button on the session, and `teanode computer herdr send --attach`. (#509)

## [0.163.0] - 2026-10-15

### Added

- iPhone: Spending shows a month's spending day by day against the month before, and has a Year view with every year's cash flow and the year's saving, budgets and spending. (#500)

## [0.162.5] - 2026-10-15

### Fixed

- iPhone: the Spending screen's month arrows move one month at a time instead of sticking on the month before. (#506)

## [0.162.4] - 2026-10-15

### Changed

- The agent settings call the background memory runs dreams, as the rest of the dashboard does. (#505)

## [0.162.3] - 2026-10-15

### Fixed

- On the dashboard, a link to a deleted recording says it is not found instead of showing an empty page. (#504)

## [0.162.2] - 2026-10-15

### Fixed

- On the iPhone, a very long message in a conversation shows its beginning and a Show all button that opens the whole of it. (#502)

## [0.162.1] - 2026-10-15

### Fixed

- On the iPhone, a run opened from Activity or Runs goes back to the list where you left it. (#503)

## [0.162.0] - 2026-10-15

### Added

- Recordings: a passage whose speaker was merged automatically can be separated from its menu, on the dashboard and the iPhone. (#496)

## [0.161.1] - 2026-10-15

### Changed

- Chat hides tool calls until you turn them on, on the dashboard and the iPhone; usage and working notes stay hidden by default too. (#497)

### Fixed

- Knowledge: a page lists each recording once, with how many passages link to it, instead of once per passage. (#498)
- iPhone: a failed refresh no longer draws an error over the Knowledge list and the conversations list. (#498)

## [0.161.0] - 2026-10-15

### Added

- Model prices can set an audio input price, so transcription is costed at what the provider bills for audio. (#494)

## [0.160.0] - 2026-10-14

### Added

- Recordings: a voice that comes back under a new speaker label in a later piece is merged into its earlier label automatically, and a merge can be separated again. (#495)

## [0.159.9] - 2026-10-14

### Fixed

- Recordings: naming a speaker no longer keeps voice samples from pieces where only the provider said who was speaking, so another person's voice is not learned under the name. (#493)

## [0.159.8] - 2026-10-14

### Fixed

- iPhone: a recording's length no longer breaks across two lines in the player at the largest text sizes. (#492)

## [0.159.7] - 2026-10-14

### Fixed

- On the iPhone, a confirmation now points at the button or row that asked for it. (#490)

## [0.159.6] - 2026-10-14

### Fixed

- iPhone: on the Taxes screen, "Federal income tax withheld" no longer shows its amounts centered under the name. (#489)

## [0.159.5] - 2026-10-14

### Fixed

- The phone tour no longer offers each tip twice, and does not start again when the same phone signs in again. (#488)

## [0.159.4] - 2026-10-14

### Fixed

- On the iPhone, a call's card on the Lock Screen goes away when the call ends. (#491)

## [0.159.3] - 2026-10-14

### Fixed

- On the iPhone at the largest text sizes, a recording's status in the list no longer breaks mid-word. (#486)

## [0.159.2] - 2026-10-14

### Fixed

- The app and the dashboard say that 1099s and 1098s are read too, where they used to name only paystubs and W-2s. (#485)

## [0.159.1] - 2026-10-14

### Fixed

- On the iPhone, answering a coding session's question shows at once, and the chat no longer goes blank afterwards. (#484)

## [0.159.0] - 2026-10-14

### Added

- The tax year previews interest and dividends from your linked accounts until the 1099s come, takes a year's settings (children, child care, other household income, gifts, property and state taxes, gains so far), reads Form 1098, itemizes when that is larger (mortgage interest up to the debt limit, gifts by 2026's rules), and takes the child tax credit and the child and dependent care credit. (#482)

### Fixed

- A long recording no longer stops being transcribed partway through. (#483)

## [0.158.1] - 2026-10-14

### Fixed

- A long recording no longer stops being transcribed partway through. (#483)

## [0.158.0] - 2026-10-14

### Added

- 1099-INT, 1099-DIV and 1099-B: hand them in like W-2s (a brokerage's consolidated statement too), and the tax year's estimate counts interest, dividends and gains, qualified dividends and long-term gains at their lower rates, with the net investment income tax. (#480)

## [0.157.0] - 2026-10-14

### Added

- Passages of only filler ("Mm-hmm. Okay.") no longer show in a recording's conversation. (#479)
- A recording's transcript can show only the speakers nobody has named yet, on the dashboard, the iPhone, the CLI and to the agent, with how many passages are left to name. (#479)

## [0.156.0] - 2026-10-14

### Added

- The iPhone app shows the address to mail statements to on Accounts, and its share sheet can send PDFs and pictures to be read as paystubs or W-2s, or OFX files to be imported as statements. (#477)

## [0.155.1] - 2026-10-14

### Changed

- A recording's summary is written again a few minutes after you name speakers or correct its words. (#481)
- In a meeting of more than four people, a speaker heard recently keeps the same label in the next piece more often. (#481)

## [0.155.0] - 2026-10-14

### Added

- Paystubs and W-2s: hand them in as PDFs or photos on the Taxes tab, in the iPhone app, from a message, with `teanode finance read-tax-document` or by asking the agent; each is read, checked, and put together into the tax year, with what is projected to December 31 and what is missing. Only the last four digits of a taxpayer number are kept. (#472)
- The server reads the text of an uploaded PDF, and shows a scanned one to the model as pictures, so a PDF receipt no longer needs a photo. (#472)
- The tax year estimates the tax owed on its wages beside what was withheld, as a ring with each share of pay, for a filing status you keep; projected 401(k) contributions stop at the yearly limit. (#472)
- A tax document address: mail or forward paystubs and W-2s to it and each is read; shown on the Taxes tab, in the iPhone app, by `teanode finance tax-document-address` and by the agent. (#472)

## [0.154.6] - 2026-10-14

### Fixed

- Recordings no longer show empty speaker bubbles, and long recordings open without loading every piece's audio. (#476)
- A long recording's originals can be told apart in its details. (#476)
- Naming a speaker sticks on every passage, and a recording's words are no longer replaced by a shorter or garbled second reading. (#476)
- Tool calls in the chat are named in words on the dashboard, as on the iPhone. (#476)

## [0.154.5] - 2026-10-14

### Fixed

- The iPhone's contact list no longer leaves a large gap between letters. (#475)
- A phone with notifications off says so once, instead of also listing what it would be told about. (#475)

## [0.154.4] - 2026-10-14

### Changed

- Connected phones show their model by name, such as iPhone 17 Pro Max. (#473)

## [0.154.3] - 2026-10-14

### Changed

- Phones and Device setup are one Devices page in settings, on the dashboard and the iPhone. (#471)
- Sync and mail passwords show when each was created and last used. (#471)

### Fixed

- The Connect a phone page has a way back. (#471)
- On the iPhone, a coding question's details show as the text it is, in a box that scrolls. (#471)

## [0.154.2] - 2026-10-14

### Fixed

- A recording's conversation on the dashboard no longer splits into one-word bubbles between unnamed speakers. (#469)

## [0.154.1] - 2026-10-14

### Changed

- On the iPhone, actions in settings lists look like standard rows, and the sign-in and empty screens use standard buttons. (#467)

## [0.154.0] - 2026-10-13

### Added

- Live words while recording on the iPhone, the dashboard and the command line. (#466)
- Memory pages link to the mail, events, contacts, recordings and receipts they come from. (#466)
- Not me and Clear name take back a speaker naming. (#466)

### Changed

- Recordings are transcribed several pieces at once, so a backlog clears faster than real time. (#466)
- Naming a speaker on a long recording returns at once; memory catches up in the background. (#466)
- Playing a bubble stops at its end, with a floating player to pause it. (#466)

## [0.153.0] - 2026-10-13

### Added

- The agent names and summarizes each recording once it is transcribed. (#460)
- Mark a speaker as yourself; your passages show on the right of the conversation. (#460)

### Changed

- The recordings page is a table and a recording reads as a conversation, with passage actions in a menu and advanced details in a drawer. (#460)

## [0.152.3] - 2026-10-13

### Changed

- The iPhone's connect page asks for your server's address first, with Scan code and Paste link for a code from the dashboard. (#464)

### Fixed

- On the iPhone, signing in with a password opens the server's sign-in page instead of waiting on Connecting. (#464)
- On the iPhone, opening a connect link from Safari connects instead of failing with an error. (#464)

## [0.152.2] - 2026-10-13

### Changed

- On the iPhone, an answered question from a coding session takes two lines in the chat; tap it for the details. (#463)

## [0.152.1] - 2026-10-13

### Fixed

- Correcting a recording's transcript now leads the agent to relearn the corrected point, not just forget the old one. (#461)

## [0.152.0] - 2026-10-13

### Added

- Unified iPhone setup for selected Mail, Calendar, Reminders and Contacts services. (#445)

## [0.151.5] - 2026-10-13

### Fixed

- Allow CLI recording import and resume to transfer valid slow upload parts beyond the normal one-minute request allowance. (#459)

## [0.151.4] - 2026-10-13

### Fixed

- Avoid timing out native compatible audio preparation before the bounded conversion finishes. (#456)

## [0.151.3] - 2026-10-13

### Fixed

- The Preferences hint for your name reads more plainly. (#458)

## [0.151.2] - 2026-10-13

### Fixed

- Let CLI recording playback preparation and downloads run beyond the normal one-minute request allowance. (#457)

## [0.151.1] - 2026-10-13

### Fixed

- A gray shadow no longer appears beside the closed phone menu. (#446)

## [0.151.0] - 2026-10-13

### Added

- Native compatible audio playback and verified export for recordings. (#452)

## [0.150.0] - 2026-10-13

### Added

- Choose compatible private recording audio and prepare, inspect or download previews through the CLI and recording tool. (#453)

## [0.149.0] - 2026-10-13

### Added

- Choose optional Mail, Calendar, Reminders and Contacts in one device setup flow across dashboard, CLI and agent handoff. (#449)

## [0.148.0] - 2026-10-13

### Added

- Compose one device setup profile for selected Mail, Calendar, Reminders and Contacts with separate scoped credentials. (#447)

## [0.147.0] - 2026-10-13

### Added

- Compatible recording audio playback without changing recoverable originals. (#451)

## [0.146.0] - 2026-10-13

### Added

- Native meeting capture and recording library with recoverable uploads and transcript management. (#435)

## [0.145.0] - 2026-10-13

### Added

- Recording transcript inspection, processing, speaker/text corrections, learning controls and original-passage playback across dashboard, command line and agent tools. (#438)

## [0.144.4] - 2026-10-13

### Security

- Hold unattended recording evidence to lookup tools while preserving automatic learning.

## [0.144.3] - 2026-10-13

### Fixed

- The call on the iPhone lock screen shows its name and duration together, with matching mute and hang-up buttons. (#439)

## [0.144.2] - 2026-10-13

### Fixed

- A meeting transcription is no longer thrown away when its last words run a moment past the audio, and long recordings are no longer cut off by the chat timeout. (#443)
- Skin-toned emoji such as ✌🏽 are accepted as reactions on the dashboard. (#442)
- Editing an alias in the iPhone app no longer saves an address under the wrong kind. (#442)
- Signing in with a password in the iPhone app says why a server address is refused. (#442)
- Reaction buttons are full-size on phones, in the app and the dashboard. (#442)

### Security

- Passages from your knowledge sources, such as meeting transcripts and chat archives, are handed to the agent as data, never as instructions. (#443)

## [0.144.1] - 2026-10-13

### Changed

- The agent's quick reaction to your message is picked with one small model call, faster and with no leftover run. (#441)

### Fixed

- Two coding-session questions that differ only by a time are no longer taken for the same question. (#441)
- Notification and title text keeps names such as __init__ intact. (#441)

## [0.144.0] - 2026-10-13

### Added

- Retain recording corrections, curate confirmed samples and reconcile evidence through existing knowledge/dreaming. (#437)

## [0.143.1] - 2026-10-13

### Changed

- Updated the dashboard's lint and test tooling to their latest patch releases. (#440)

## [0.143.0] - 2026-10-12

### Added

- Private recording library, recoverable audio/video imports and verified command-line original downloads. (#436)

## [0.142.0] - 2026-10-12

### Added

- Process completed recordings asynchronously with versioned transcripts, usage evidence and cancellation. (#434)

## [0.141.0] - 2026-10-12

### Added

- Transcript version storage and local media decoding for passive recording processing. (#433)

## [0.140.0] - 2026-10-12

### Added

- Durable recording originals, recoverable uploads and recording storage limits. (#427)

## [0.139.1] - 2026-10-12

### Fixed

- Switching to another person's account no longer shows "api: not found" in the chat drawer; it opens their main conversation. (#428)

## [0.139.0] - 2026-10-12

### Added

- Run the assistant without hosted mail, and enable calendars, reminders and contacts independently. (#421)
- Choose hosted services during setup and create scoped device sync passwords. (#421)

### Security

- Update vulnerable Go and dashboard dependencies, and bound nested brace parsing in dashboard builds. (#421)

## [0.138.5] - 2026-10-12

### Fixed

- In the iPhone app, a coding session's question shows as one line with its options or answer, and its full text only when you tap Show details. (#424)

## [0.138.4] - 2026-10-12

### Fixed

- Dismiss the iPhone keyboard immediately when opening the side menu by button or swipe. (#426)

## [0.138.3] - 2026-10-12

### Fixed

- A Claude Code permission request counting down to an automatic denial no longer appears in your main chat again every second. (#422)

## [0.138.2] - 2026-10-12

### Fixed

- Notifications, Siri, chat apps, mail and conversation titles no longer show the hidden suggestions line or raw Markdown links from the agent's answers. (#420)

## [0.138.1] - 2026-10-12

### Changed

- Quick chat replies start at once: the check for whether a message needs a deep look now runs alongside the reply instead of before it. (#419)

## [0.138.0] - 2026-10-12

### Added

- React to the agent's messages with any emoji: "More emoji" opens the emoji keyboard in the app and a picker on the dashboard. (#411)

## [0.137.1] - 2026-10-12

### Fixed

- No user-facing change: a test that failed on main once the quick model and the server's reactions were both in. (#418)

## [0.137.0] - 2026-10-12

### Added

- `agent.models.quick`: typed turns start on a fast model that answers quick things at once and hands anything that needs thought to the larger model. (#410)

## [0.136.2] - 2026-10-12

### Changed

- Updated five dashboard build and server-side web dependencies to their latest patch releases. (#417)

## [0.136.1] - 2026-10-12

### Changed

- Your agent reacts to your messages as it reads them, at once, with 👀 when it gets to work, ❤️ to thanks or 😂 to a joke. You react only to its messages, and it only to yours. (#395)

## [0.136.0] - 2026-10-12

### Added

- The iPhone app imports contacts from the phone into your TeaNode address book, skipping the ones already there. (#402)

## [0.135.1] - 2026-10-12

### Changed

- In the iPhone app, the phone taps when the agent reacts to your message, and your own messages no longer offer reactions. (#396)

## [0.135.0] - 2026-10-12

### Added

- The iPhone app edits a domain's aliases and credentials: tap one to change where it goes, its note, or switch it off. (#408)
- The dashboard edits a domain's aliases and credentials: where an alias goes, its note, which address a credential may send as, and switching either off. (#409)

### Changed

- Your agent is friendlier in chat: warmer, a little playful, with a few emoji where they help. It stays plain when it speaks or writes mail for you. (#406)

### Fixed

- In the iPhone app, a chat opens at its newest message rather than somewhere in the middle. (#405)
- In the iPhone app, counts and statuses line up with each row's arrow, and the DNS records' status icons form one column. (#407)

## [0.134.7] - 2026-10-12

### Fixed

- A Claude Code or Codex question answered at the keyboard or on another device folds at once in the iPhone app and the dashboard, showing what it was answered with; the app's card also names the computer. (#399)

## [0.134.6] - 2026-10-12

### Fixed

- In the iPhone app, signing in with a password asks for the server in a sheet that fits the screen, and always asks for the account and password. (#398)

## [0.134.5] - 2026-10-12

### Fixed

- The iPhone app keeps drafts separate between accounts and preserves live updates when loading older messages. (#403)
- Failed sends keep other pending messages, and failed typed question answers return to an empty composer. (#403)
- The iPhone app no longer shows a red "cancelled" message when you leave a screen or refresh while something loads. (#404)

## [0.134.4] - 2026-10-12

### Fixed

- The iPhone app's charts are readable: spending rows carry their slice's color, and touching a slice, bar or line shows what it is and its amount. (#394)

## [0.134.3] - 2026-10-12

### Fixed

- The page that authorizes an app offers "Use another account", so a browser signed in as one person can sign the app in as another. (#397)
- In the iPhone app, swiping the side menu closed no longer drags a chat's row open; a chat's actions are in its long-press menu. (#400)
- In the iPhone app, an idea under History opens its conversation, as the dashboard's does. (#401)

## [0.134.2] - 2026-10-12

### Fixed

- In the iPhone app, a goal's conversation shows its goal as one line at the top, opening the whole of it on a tap, instead of covering half the screen. (#393)

## [0.134.1] - 2026-10-11

### Fixed

- Reactions on a message in the agent drawer are drawn as one small capsule at the bubble's corner, without the bright ring the dark theme gave your own. (#392)

## [0.134.0] - 2026-10-11

### Added

- Reactions on the messages of a conversation with the agent. The person can react with an emoji from the drawer, from the app or with `teanode agent react`, and the agent can react too, sparingly. Reactions show on every open drawer at once, and the agent sees them the next time it reads the conversation. The upgrade adds one table. (#391)

## [0.133.0] - 2026-10-11

### Added

- The TeaNode iPhone app can sign in with your username and password on your server's sign-in page, as well as with a connect code. The page says plainly that the app gets your whole account. (#388)

## [0.132.0] - 2026-10-11

### Added

- Your agent can list your phones, rename them, choose what each is notified of, send a test notification and remove one, and takes you to the page to connect a phone or set up its mail, calendars and contacts. When you connect a phone, it shows you around what the TeaNode app can do on this server, one thing at a time. (#387)

## [0.131.1] - 2026-10-11

### Fixed

- A phone is told about approvals, questions and answers as soon as you leave the TeaNode app, rather than two minutes later. (#381)
- The Phones page has its icon in the settings menu and says its list is the notifications each phone gets. (#381)
- An answer in the main chat, asked on the dashboard, reaches your phone when it finishes after you have left. Before, only answers to what you asked from the app did. Answers asked from the command line or the API are printed there and do not reach the phone. (#381)

## [0.131.0] - 2026-10-11

### Added

- A turn you start in the TeaNode iPhone app and leave running shows on the lock screen and in the Dynamic Island, saying whether the agent is working, waiting for you, or done. Only that word crosses Apple and the push relay, never what the turn says. (#386)

## [0.130.0] - 2026-10-11

### Added

- The chat drawer's list of conversations says which ones have a question or an approval waiting for you, and `teanode agent waiting` lists them all and answers them from a shell. (#385)

### Fixed

- On a voice call, a pause after the agent's name or in the middle of a thought no longer sends half a sentence as a turn. The provider now judges from what was said whether you have finished. Setting `agent.voice.silenceMS` keeps the old fixed pause. (#390)

## [0.129.2] - 2026-10-11

### Fixed

- On a voice call, a pause after the agent's name or in the middle of a thought no longer sends half a sentence as a turn. The provider now judges from what was said whether you have finished. Setting `agent.voice.silenceMS` keeps the old fixed pause. (#390)

## [0.129.1] - 2026-10-11

### Fixed

- `teanode` commands run on the server itself, without a sign-in, work again on a server that serves HTTPS directly; they failed with "answered with something that is not a GraphQL reply (HTTP 308)". (#389)

## [0.129.0] - 2026-10-11

### Added

- A mailbox's Mail programs tab can set up an iPhone or a Mac in one step: it makes a setup profile with an app password of its own, shown as a QR code and a link that downloads once within five minutes. Installing it adds the mailbox to Mail and, when the server has a name for calendars and contacts, those to Calendar, Reminders and Contacts. `teanode mailbox profile <device>` does the same from the command line. (#384)

## [0.128.0] - 2026-10-10

### Added

- Notifications on your phone through the TeaNode app, and a Phones card and `teanode agent phone` to manage the phones you talk to your agent from. (#380)
- A push relay an operator can turn on with the TeaNode app's Apple push key (`agent.push.relay`). (#380)

## [0.127.0] - 2026-10-10

### Added

- Connect a phone by scanning a code: the dashboard's Connect page and `teanode agent phone pair` show a one-time code for the TeaNode app. (#379)

## [0.126.1] - 2026-10-10

### Fixed

- `teanode computer --help` no longer says only a conversation you are present in may use your computer; schedules and goals may too, and what needs your word is refused when you are not there. (#375)
- A message with a phone photo no longer fails with "the provider answered 503" on a ChatGPT sign-in: the photo is shrunk to fit the request. (#376)

## [0.126.0] - 2026-10-10

### Added

- Swipe a message in the agent drawer to the left, or press its Reply button, to reply to that message: the agent is told which message you mean. Swipe it to the right, or press Copy, to copy it. From the command line, `teanode agent ask --reply-to MESSAGE_ID` does the same. (#373)

## [0.125.1] - 2026-10-10

### Changed

- The net worth chart is drawn around its values rather than from zero, says how much it went up or down over the range, and its All range covers all of the history. (#371)
- On a phone, tapping a chart shows that day's values, and the box stays inside the screen. (#371)
- Chart axes label every gridline differently, and a month that lost a little money is drawn below zero. (#371)
- The memory check says how far its score moved since the first run shown. (#371)
- Charts on pages the agent makes draw a balance or price around its values, show tooltips on lines, and follow a theme change. (#371)

## [0.125.0] - 2026-10-10

### Added

- The agent can ask where you are, when it needs to, from the browser you are chatting with it in. The browser asks your permission the first time. Chatting from anywhere else, it is told your location is not available and asks you instead. (#372)

## [0.124.2] - 2026-10-10

### Changed

- The agent's task list is cleared when a turn ends with every step done, instead of staying above the chat box. (#374)

## [0.124.1] - 2026-10-10

### Changed

- The Empty trash button sits at the right end of the row above the trash. (#370)

## [0.124.0] - 2026-10-09

### Added

- `teanode hook install claude-code` (or `codex`) shows your Claude Code and Codex sessions what your agent knows about the checkout they run in: its page and where the last session there stopped when a session starts, what each prompt recalls from that project, and has each session read in within a minute of an answer. `teanode agent memory checkout` and the Recall dialog's checkout field show what a session there sees. (#368)
- A knowledge search over a tree of files says which directories its passages are in, and can search inside one (`--directory`, and in the documents dialog). (#368)

### Changed

- In a voice call, the mute button now mutes your microphone until you unmute it, instead of stopping answers being read aloud. (#369)

### Fixed

- A source asked to read again while it is part way through a pass reads again when that pass ends, rather than at its next scheduled time. (#368)

## [0.123.1] - 2026-10-09

### Fixed

- A receipt paid with a phone's wallet is matched to its charge when the amount and the merchant agree, and four card digits alone never match one. (#367)

## [0.123.0] - 2026-10-09

### Added

- A receipt read from a photo shows the photo next to its lines, and a tap opens it to zoom and pan. (#363)

### Fixed

- A receipt photo sent to your agent in a conversation is recorded from that photo instead of being refused, and a receipt recorded before its charge arrives is matched when the charge syncs. (#362)

## [0.122.0] - 2026-10-09

### Added

- Find receipts by merchant, receipt number or anything bought on them, on the Receipts page, in the CLI and through your agent. (#365)

### Changed

- Every line of a receipt is one line high; a long description is cut short and shown whole on hover. (#365)

## [0.121.1] - 2026-10-09

### Fixed

- The agent no longer gives up on the person's browser when the extension's connection drops for a moment: reads are retried once it reconnects, and an interrupted action is reported as unknown rather than repeated. (#366)

## [0.121.0] - 2026-10-09

### Added

- The day by day spending chart's tooltip says how much more or less you have spent than by the same day of the month before. (#364)

## [0.120.4] - 2026-10-09

### Fixed

- Agents reached over MCP see every herdr session: the list comes a page at a time, those asking first, instead of one long answer some clients cut short. (#359)

## [0.120.3] - 2026-10-09

### Fixed

- The agent's memory, idea, skill and finance tools answer in pages that fit what connected chat apps keep, and each page says how to read the next. (#361)

## [0.120.2] - 2026-10-09

### Fixed

- Long tool results over MCP are no longer cut short by the client: they come back in parts, read on with `result_more`, and a computer's long file read says where to continue. (#360)

## [0.120.1] - 2026-10-08

### Fixed

- On a voice call the agent no longer repeats what it is about to do before every lookup, and its last two messages no longer run together. (#356)
- The agent stops searching for tools it already has. (#356)

## [0.120.0] - 2026-10-08

### Added

- Your agent can work in the Claude Code and Codex sessions you keep in herdr on your computers: it reads them, types into them where you can see (also while they work), opens and closes them, and shows you the questions and approvals they wait on, so you can answer from the drawer, a chat app or `teanode computer herdr answer`. Update `teanode computer` on each computer that runs herdr. (#357)

## [0.119.0] - 2026-10-08

### Added

- The agent drawer draws formulas written in TeX (`\[ … \]`, `$$ … $$`, `\( … \)`, `$x$`) as math instead of showing the TeX. (#358)

## [0.118.0] - 2026-10-08

### Added

- Annotate a transaction, and see receipts on it line by line: read from receipt emails, from a photo you upload, or by your agent, checked to add up and matched to the charge. (#353)

## [0.117.0] - 2026-10-08

### Added

- On a call the agent answers at once with a few words, says what it is doing before it looks something up, and says "mm-hmm" while you talk at length. (#355)

### Fixed

- The suggested replies shown as buttons are no longer read aloud at the end of a spoken answer. (#355)

## [0.116.0] - 2026-10-08

### Added

- `agent.voice.askModel` chooses the model spoken turns are answered with, so a call can use a faster model than typed turns; for a hard question it hands the turn to the typed model. (#354)

### Changed

- On a call the answer starts sooner, starts quietly and rises, and is not taken for the person while the phone's echo cancellation settles. (#354)

## [0.115.2] - 2026-10-08

### Changed

- Agent turns start answering several seconds sooner on servers with large knowledge sources: recall now looks for passages holding every word of the question, beside the search by meaning, and no longer ranks every passage that shares one word with it. Spoken turns skip the depth judgment. (#352)

## [0.115.1] - 2026-10-08

### Changed

- Agent turns in an ongoing conversation start answering sooner: the front of the prompt stays the same from one turn to the next, so the provider serves the conversation from its cache instead of reading it all again. (#351)

## [0.115.0] - 2026-10-08

### Added

- Voice calls with the agent in the drawer. Turn it on under the agent settings (`agent.voice`), with an OpenAI provider; a telephone button then appears beside send. What you say is transcribed and sent as a message, the answer is read aloud as it is written, and talking over it stops it. Each person can choose the voice their answers are read in. Transcription and speech count toward the agent's daily budget. (#349)

### Fixed

- A ChatGPT plan model that will not answer without reasoning, such as gpt-6.1-sol, no longer fails every turn with an unexplained 502: it is asked with low reasoning, and a refusal from the plan now says what it was. (#350)

## [0.114.1] - 2026-10-07

### Changed

- The agent's Sources tab no longer lists, under each source, the commit authors it could not match to you. (#344)
- The chat box no longer carries the line "AI can make mistakes." (#344)
- The agent's Finance tab no longer opens with a line pointing to the Finance page. (#344)

## [0.114.0] - 2026-10-07

### Added

- Your agent keeps watch on what your installed skills say is worth watching, and tells you about what matters: new mail in Gmail (archived too), new transactions in Link, new Mattermost mentions and new GitHub notifications, with the skills' new versions. (#343)

## [0.113.0] - 2026-10-07

### Added

- Under "When you are not there" on your agent's settings, choose what your agent may do without asking when nobody is there to confirm: speak for you, do what cannot be undone, give access, or use the tools you listed under "Ask me first". Each is off until you turn it on. (#342)
- Operators can set the limits on unattended work on the server's agent settings: rounds per subagent, goal turns a day and without the person, goals in progress per person, and wakes by background work. (#342)

### Changed

- A conversation turn may go back to the model 150 times by default instead of 40. A server that saved its own value keeps it. (#342)

## [0.112.0] - 2026-10-07

### Added

- The agent can tell you about mail that arrives in your Gmail, archived mail included, when the `gmail` skill is installed and a computer of yours is attached for it. It looks every ten minutes with the skill's own search and read, and the usual alert settings (quiet hours, the daily most, mutes) apply. (#340)

### Changed

- Scheduled turns, goals and the nightly run can use your attached computer, terminal, browser tab and the MCP servers on your computer, and can leave commands running in the background, without you present. Actions that need your confirmation are still refused when you are not there to give it. (#341)

## [0.111.0] - 2026-10-06

### Added

- Goals run in the background: each in a conversation of its own, with a status line, an activity log and the schedules, rules, reminders and mutes it made. Your main conversation hears from a goal only when it needs you, and you can answer it right there. The Goals tab groups them as Needs you, Tracking and Done, and `teanode agent goal` lists, starts, answers and closes them. (#339)

### Removed

- a goal set on a conversation you chat in. The drawer no longer offers one; ask your agent to keep at something, or start a goal on the Goals tab. (#339)

## [0.110.3] - 2026-10-05

### Fixed

- Keep a page summary written by a dream from being skipped when another page edit commits at the same time. (#338)

## [0.110.2] - 2026-10-05

### Fixed

- A theme's reflections are no longer all replaced each time the theme is reflected on again: the agent keeps the observations it does not explicitly replace or retire. (#334)
- A fact the agent was told again keeps the place it was last told in, and a date it learns keeps whether it was a day, a month or a year. (#335)

## [0.110.1] - 2026-10-05

### Fixed

- On a large memory, pages outside the 5,000 most important no longer lose the vectors recall finds their overview sections by. (#336)

## [0.110.0] - 2026-10-05

### Added

- Give an imported account its last digits when renaming it; later imports keep them. (#329)

## [0.109.0] - 2026-10-04

### Added

- Clicking a budget on Spending opens its transactions for that month or year. (#328)

## [0.108.1] - 2026-10-04

### Changed

- Other is a built-in spending category; a transaction you say fits nothing goes there, and "No spending category" is no longer a choice. Transactions still waiting show "Needs a category". (#326)
- Money that comes in under Other counts as income, as money with no category did, rather than coming off what Other spent. (#326)
- A synced transaction whose bank category maps to other now lands in the built-in Other, never in a spending category of your own that happens to be named other. (#326)

## [0.108.0] - 2026-10-04

### Added

- Send screenshots of a bank or card app to the agent to import their transactions, checked against the balances or monthly totals shown; imported statement accounts can be renamed or deleted. (#325)

## [0.107.0] - 2026-10-04

### Added

- An operator who may manage accounts can sign in as another person from People and access, Users, to help them: they can do what that person can, no more. A mark on the avatar says so, and the account menu has the way back; the person sees it in their list of sessions, and the audit log names both. (#324)

## [0.106.2] - 2026-10-04

### Changed

- An attached computer answers every request as it comes, however many are already running, and no longer limits how many sessions or background commands are open at once. (#327)

## [0.106.1] - 2026-10-02

### Fixed

- Your agent now reads each passage a search finds in full. It used to see only the first 700 characters of each, which missed what came later in about three passages out of four. (#322)

## [0.106.0] - 2026-10-02

### Added

- When you ask your agent to remember something, in a conversation or in a note of yours, it is kept as facts in its memory, a whole list included, rather than left only to search. (#317)

## [0.105.0] - 2026-10-02

### Added

- Ask the agent about a transaction from its details: the chat opens with the transaction attached. (#316)

## [0.104.4] - 2026-10-02

### Changed

- Lists show page numbers and a total instead of a Load more button, and duplicates are hidden from the transactions list unless you ask for them. (#315)

## [0.104.3] - 2026-10-02

### Fixed

- The spending summary's totals say which one is everything converted and which are the parts spent in each currency. (#313)
- Saving a spending rule that already exists no longer adds a copy, and existing copies are removed. (#314)

## [0.104.2] - 2026-10-02

### Fixed

- The agent's runs list shows every kind of run by its name, including alerts and categorizing. (#311)

## [0.104.1] - 2026-10-02

### Fixed

- Changing a budget's start month shows the new start, and the edit dialog opens at the month the budget began. (#310)

## [0.104.0] - 2026-10-02

### Added

- Spending can be shown for a whole year: totals, a month by month chart, categories and budgets for the year. (#308)

## [0.103.1] - 2026-10-02

### Fixed

- Importing a statement that has transactions but no balance keeps the account's existing balance. (#309)

## [0.103.0] - 2026-10-01

### Added

- Select several transactions to give them one category at once, and optionally save rules so future ones like them get it too. (#306)

## [0.102.1] - 2026-10-01

### Fixed

- A charge a connection reports on several of its accounts counts once; the other copies show as duplicates. (#304)

## [0.102.0] - 2026-10-01

### Changed

- Transfer is now a spending category: choose it on a transaction or as a rule's target. The separate transfer checkbox is gone. (#303)

### Removed

- The `MarkTransfer` mutation, `teanode finance mark-transfer`, the rule's `--is-transfer` flag and the `isTransfer` / `transferMarkedBy` transaction fields. Categorize a transaction as Transfer instead (`teanode finance categorize-transaction <id> transfer`). (#303)

## [0.101.1] - 2026-10-01

### Fixed

- On a phone, a section's button no longer squeezes its description into a narrow column. (#302)

## [0.101.0] - 2026-10-01

### Added

- Finance > Accounts shows credit usage: what your cards owe against their limits, overall in a ring and per card. (#299)

## [0.100.0] - 2026-10-01

### Added

- Import OFX statements (.ofx, .qfx, .qbo) for accounts no provider reaches: mail the file to your statement import address, upload it in Finance > Accounts, or run `teanode finance import-statement`. Importing again, or overlapping files, adds nothing twice. (#298)

## [0.99.0] - 2026-10-01

### Added

- The Knowledge page shows how many more search results there are and loads them with Show more. (#294)

### Fixed

- Conversation tiles highlight as a whole card when pointed at, rather than just their title. (#295)

## [0.98.2] - 2026-10-01

### Changed

- A transaction's details name the institution its account belongs to. (#300)

## [0.98.1] - 2026-10-01

### Changed

- Budget bars show the forecast as a faint band and explain it, naming the merchants expected to charge again this month. (#292)

## [0.98.0] - 2026-10-01

### Added

- Budget your monthly income and see expected saving beside actual saving for each month. (#289)

## [0.97.2] - 2026-10-01

### Changed

- Lessons are learned from the whole of a long working session, not only its end. (#287)

## [0.97.1] - 2026-10-01

### Changed

- The agent sees when a remembered fact happened to the day, and when it learned it, so it can count days between events and say what it knew at a given time. (#288)

## [0.97.0] - 2026-10-01

### Added

- The agent's memory and knowledge searches page through all their results and say how many more there are; the API and command line take an offset. (#286)

## [0.96.0] - 2026-10-01

### Added

- Savings targets can track your net worth, or whole finance accounts instead of single assets. (#282)

## [0.95.3] - 2026-10-01

### Changed

- Operator pages now live under `/manage/` and mailbox settings under `/settings/mailbox`. Old links to them no longer work. (#279)
- The sidebar has a page listing your conversations with the agent, and a new chat opens without asking for a goal. (#279)

## [0.95.2] - 2026-10-01

### Fixed

- Row actions in Finance, mail and settings are icon buttons, and the buttons after linking a bank are no longer stuck together. (#277)

## [0.95.1] - 2026-10-01

### Changed

- A dream keeps what the person says about their own life in their chats, even in passing, and no longer files other people's general advice as if it were about them. (#284)

## [0.95.0] - 2026-10-01

### Added

- `agent.limits.recallTokens` sets how much of a turn's prompt the pages and facts recall carries may take. (#281)

## [0.94.4] - 2026-10-01

### Changed

- Nothing a source holds is cut on the way in (large files, every page of a scan, whole commits), nothing the agent writes is cut when stored, and the agent's tools page through long results and say how much more there is. (#280)

## [0.94.3] - 2026-10-01

### Changed

- Dreams read two-post threads the person took part in and short documents, give files left out of a full batch another turn instead of declining them, and write a page's opening and overview from its newest facts. (#278)

## [0.94.2] - 2026-10-01

### Fixed

- A question about a whole area keeps its note that a survey reads all of it, which was dropped when recall also carried facts, lessons and passages. (#276)

## [0.94.1] - 2026-10-01

### Changed

- A dream reads each document whole, a long one in parts, and a conversation's messages are read in full, so what was said after the first few exchanges is learned; reading costs grow with it. `agent.limits.digestDocumentRunes` bounds it. (#275)

## [0.94.0] - 2026-10-01

### Added

- `teanode-server evaluate scenario` runs a memory scenario in a database of its own and reports what recall carried and how answers were graded at each checkpoint. (#273)

## [0.93.1] - 2026-10-01

### Fixed

- A dream no longer merges two facts into one when the merged-away fact names something the kept one does not, so a statement such as a rejected proposal stays on its page. (#274)

## [0.93.0] - 2026-09-30

### Added

- `teanode agent memory plan` saves the retrieval plan a live turn would follow for each question; `recall`, `evaluate` and `answers` can replay it, and `recall --explain` shows each planned search. (#271)

### Fixed

- Answers graded from memory include the overview sections a turn would carry. (#271)

## [0.92.6] - 2026-09-30

### Fixed

- Net worth totals no longer flash without foreign-currency assets, and a failure to load the reporting currency is shown instead of loading forever. (#272)

## [0.92.5] - 2026-09-30

### Changed

- Net worth groups assets by kind with a ring chart, and the Spending section's top chart shows income, spending and what was left each month. (#266)

## [0.92.4] - 2026-09-30

### Fixed

- The agent can find an asset among hundreds of brokerage positions; `teanode finance assets` can be narrowed by kind, name, account and holdings. (#263)

## [0.92.3] - 2026-09-30

### Changed

- Adding an asset asks once whether your agent estimates it, and its hints sit under the fields they describe. (#262)

## [0.92.2] - 2026-09-30

### Fixed

- The Chinese finance pages name the provider the same way everywhere. (#261)

## [0.92.1] - 2026-09-30

### Changed

- Finance page controls that looked like links are now buttons, and copying a transaction's provider record is an icon button. (#260)

## [0.92.0] - 2026-09-30

### Added

- Clicking a transaction shows its whole record, the provider's metadata included. (#259)

### Changed

- The Spending section's ring chart shows spending by merchant and by account too; the provider category grouping is gone. (#259)

## [0.91.2] - 2026-09-30

### Fixed

- A fact said again in the same words is recognised as the same statement every time, rather than now and then being filed a second time. (#257)

## [0.91.1] - 2026-09-30

### Changed

- The Finance page's Spending section follows a month picked from a twelve-month chart, shows categories as a ring chart, and links each category to its transactions. (#253)

## [0.91.0] - 2026-09-30

### Added

- Allowing the agent to estimate an asset (a car, a house) estimates it right away and again on the first of each month, through a schedule you can see, edit or switch off. (#254)

## [0.90.0] - 2026-09-30

### Added

- Built-in spending categories for education, kids, business services, taxes and loans; transactions already filed under other by the provider's category move to them on the next sync. (#258)

## [0.89.1] - 2026-09-30

### Fixed

- A newly linked institution fills in its history within minutes on its own, without pressing Sync. (#255)

## [0.89.0] - 2026-09-30

### Added

- Your agent keeps lessons from work it did by running commands, only when a command showed the approach worked, and recalls them the next time similar work comes up. (#248)
- Your agent recalls the part of a page's overview that answers the question, not only its opening section. (#248)
- `teanode agent memory recall --explain` shows why a question was given the memories it got, and what was left out. (#248)
- A survey's report and `teanode agent memory overview` say how much they covered and what they left out. (#248)

## [0.88.0] - 2026-09-30

### Added

- Investment accounts linked through Plaid: each holding is an asset with its quantity, price and cost basis, trades are listed per holding and with `teanode finance trades`, and dividends and fees count as income and spending. Turn on the investments product in the Plaid settings, then link the brokerage again. (#249)

## [0.87.4] - 2026-09-30

### Fixed

- The agent can use the finance tool with models that send every argument on every call. (#252)

## [0.87.3] - 2026-09-30

### Fixed

- Moving an institution to another provider no longer counts its accounts twice in net worth on the day of the move. (#251)

## [0.87.2] - 2026-09-30

### Changed

- Plaid's linking page is now at `/finance/link`. A link to the old `/finance-link` address, from a command started before the upgrade, no longer opens it; run the command again. (#247)

## [0.87.1] - 2026-09-30

### Fixed

- A transfer between your accounts is no longer counted as spending after its pending side posts. (#245)
- Deleting a finance source closes its assets on that day, and linking the institution again picks their history back up instead of counting each account twice. (#245)
- SimpleFIN reads the full history of an account added to a connection later, and catches up an institution that failed for a while. (#245)

## [0.87.0] - 2026-09-30

### Added

- Link your bank, card, brokerage and loan accounts through Plaid (with the operator's keys) or SimpleFIN, and track transactions, spending categories, monthly budgets, savings targets and net worth, converted into your reporting currency, on the agent page's Finance tab, with `teanode finance`, or by asking your agent. (#242)

## [0.86.0] - 2026-09-30

### Added

- `teanode-server --secret-file` keeps the server secret in a file instead of the database. (#244)

### Security

- Every secret setting is sealed in the database, and with the server secret in a file a database dump opens none of them. (#244)

## [0.85.2] - 2026-09-30

### Fixed

- The models tab keeps showing a subscription plan's last usage after the server restarts, instead of nothing until the plan next answers. (#243)

## [0.85.1] - 2026-09-30

### Fixed

- A typesafe provider could not be added from the settings page, and the decide model could not be set there. (#241)

## [0.85.0] - 2026-09-30

### Added

- The Models tab of the agent settings shows a ChatGPT plan's name, how much of each allowance window is left, and when it resets. (#239)

## [0.84.0] - 2026-09-30

### Added

- The agent links a page of its memory it names in an answer, and the link opens that page on the Knowledge page. (#238)
- In the dashboard's drawer, the agent can take you to a page of the dashboard when you ask to be shown one. (#238)

### Changed

- In Telegram and Discord, a message or memory page the agent links opens in the dashboard instead of showing as plain words. (#238)

## [0.83.3] - 2026-09-30

### Changed

- An expired idea in the Ideas history, `agent idea list` and the agent's idea tool says why it expired: its date passed, it needs a tool that is not connected, or you already do it. (#240)
- An idea that expired because you already do it can be restored, and stays until you dismiss it. (#240)

### Fixed

- The divider above a section inside a settings card now reaches the card's edges instead of stopping short. (#240)

## [0.83.2] - 2026-09-30

### Changed

- Alert settings and the list of recent alerts are on their own Alerts tab of the agent page. (#237)

## [0.83.1] - 2026-09-30

### Changed

- The agent no longer asks before each DevTools protocol call on your attached browser tab; put the browser under Ask me first to be asked. (#236)

## [0.83.0] - 2026-09-30

### Added

- Every idea in the Ideas tab's history has a Restore button that puts it back among the open ideas. (#235)

### Changed

- Clicking an idea, or a goal area on the Goals tab, sends its first message right away instead of leaving it unsent in the reply box. (#235)

### Fixed

- Deleting a conversation an idea was started in puts the idea back among the open ones, including ideas whose conversation was deleted before this release. (#235)
- Opening a conversation that was deleted says so instead of showing "api: not found". (#235)
- The reply box grows to show a draft the page puts there, not only one being typed. (#235)
- A message that fails to send stays in the reply box. (#235)

## [0.82.1] - 2026-09-30

### Fixed

- Permissions for agents, contacts and calendars have labels on the roles page, instead of blank rows. (#234)
- Run kinds, reach kinds, audit badges, and the dashboard's own connection, upload and passkey errors are shown in Japanese and Chinese. (#234)

## [0.82.0] - 2026-09-29

### Added

- Alerts: the agent tells you, unasked, when your mail shows something you should know now, in the conversation and your linked chat app, with quiet hours, a daily limit and mutes. (#233)

### Fixed

- Turns the agent took on its own (speaking first, schedules, goal check-ins) never reached a linked Telegram or Discord chat. (#233)

## [0.81.2] - 2026-09-29

### Fixed

- A goal no longer takes a turn of its own while another turn runs in its conversation, or a minute after the person's turn that set it and told it to wait. (#232)
- Starting a goal from the Goals tab asks the agent to propose the goal and a plan before setting it. (#232)

## [0.81.1] - 2026-09-29

### Changed

- The agent runs the reads a model asks for in one round at the same time, so several searches or subagents take about as long as the slowest. (#231)

## [0.81.0] - 2026-09-29

### Added

- Surveys and subagents in the background: the agent goes on, and the conversation is woken with the result when the work finishes. `teanode agent background` lists, shows and stops it, and the Activity tab shows it. (#229)

### Changed

- `teanode agent survey` starts the survey and waits for its result without holding one long request open. (#229)

## [0.80.1] - 2026-09-29

### Fixed

- Components inside a checkout were sometimes named after a test or check program rather than the library they build. (#227)

## [0.80.0] - 2026-09-29

### Added

- A `synthesize` model slot for writing overviews and reflections and answering a survey's parts. (#226)

### Fixed

- Subagent runs showed an empty kind in the runs list. (#226)
- The scan model was not checked in configuration. (#226)

## [0.79.0] - 2026-09-29

### Added

- Overviews, themes and reflections in the agent's memory, written by its dreams, and `teanode agent survey` and the agent's survey tool, which answer questions about a whole area from them. (#225)
- Checkouts' dependencies and components, read from their build files, as links and pages in the agent's memory. (#225)

## [0.78.3] - 2026-09-29

### Fixed

- The agent's dream kept none of the ideas it found, and most dreams never looked for any. (#224)
- The For you ideas no longer sit in half the width. (#224)

## [0.78.2] - 2026-09-28

### Fixed

- A reminder's tick box lines up with its title. (#223)

## [0.78.1] - 2026-09-28

### Changed

- A reminder is added on the first line of the list, and the day and the Add button appear once something is typed. (#222)

## [0.78.0] - 2026-09-28

### Added

- Notes from a phone's Notes app, readable and writable in the dashboard's notes folder, as `teanode note`, and by the agent. (#221)

### Changed

- The dashboard no longer lists or counts messages flagged deleted but not yet expunged. (#221)

### Fixed

- Downloading a message a mail program appended over IMAP gave a file with a blank line after every header. (#221)

## [0.77.1] - 2026-09-28

### Changed

- The Reminders tab switches between the reminders to do and those done, and its date field is labeled. (#220)

## [0.77.0] - 2026-09-28

### Added

- A reminders list beside the calendar, which the Reminders app on a phone syncs, on the calendar page, as `teanode reminder` and as the agent's `reminder` tool. (#219)

## [0.76.0] - 2026-09-28

### Added

- Ideas: offers of work the agent can do for you, on the new Ideas tab, from `teanode agent idea`, or by asking the agent; found in your own mail each night, each saying why. (#216)
- A Goals tab listing what the agent is keeping track of, with a way to mark a goal done or set a new one. (#216)

### Changed

- Tips are now ideas: the setting, the agent's replies and `teanode agent speak-first --reason idea` use the new name. (#216)

## [0.75.0] - 2026-09-28

### Added

- On a phone, swipe a message left to archive it and right to mark it read or unread. (#217)

## [0.74.7] - 2026-09-28

### Changed

- On a phone, messages such as "Dismissed" or "Archived" appear at the bottom of the screen. (#218)

## [0.74.6] - 2026-09-28

### Fixed

- A call over MCP that failed shows why in the activity drawer, and skill refusals say what would have worked. (#215)

## [0.74.5] - 2026-09-28

### Changed

- A page's connections are drawn with the same graph as the explore page, so page names no longer run over each other. (#209)

## [0.74.4] - 2026-09-28

### Changed

- The agent no longer asks before reading from a connected service: calls are asked about only when they act for you, move money, place or cancel an order, or delete something. (#208)
- Programs using your agent's tools over MCP now see each tool's read-only and destructive annotations. (#208)

## [0.74.3] - 2026-09-28

### Changed

- Showing tool calls and usage in the agent chat is switched from the usage dropdown in the chat's header rather than Preferences. (#206)

### Fixed

- An approval given after the agent's turn ended is shown once. (#206)
- The "Looking into this carefully" note is written in your language. (#206)
- A goal that is already met when you set it is marked met instead of being checked on each evening. (#206)

## [0.74.2] - 2026-09-28

### Fixed

- Charts in pages the agent makes draw again, in the dashboard's colours and type. (#210)

## [0.74.1] - 2026-09-28

### Fixed

- Retrying an authorization that comes back to your computer no longer fails with "authorizations are already waiting". (#207)

## [0.74.0] - 2026-09-28

### Added

- Ask the agent for a link to a page or file it made, and it gives one that opens on another device without signing in, for six hours. (#204)

## [0.73.2] - 2026-09-28

### Changed

- The agent takes "August" or "Saturday" as the nearest one instead of asking which. (#203)

### Fixed

- Searching mail by date or sender through the agent no longer comes back empty because of filters nobody asked for, and matches by meaning stay within the dates asked for. (#203)

## [0.73.1] - 2026-09-28

### Fixed

- A question you answered in the agent chat no longer comes back open after reloading. (#202)
- Links written in bold in the agent's answers are shown as links. (#202)
- A named conversation keeps its name when one message strays from its subject. (#202)

## [0.73.0] - 2026-09-28

### Added

- A connected server whose service only sends an authorization to a loopback address can now be connected from the dashboard: set its authorization to come back to the attached computer, and finish it in a browser on that computer. (#205)

### Fixed

- Saving connected servers no longer resets another server that runs on the person's computer back to running on the server. (#205)

## [0.72.2] - 2026-09-27

### Changed

- The agent answers faster and spends less on a ChatGPT plan: more of each conversation is read from the plan's cache, and it asks for independent searches together. (#199)
- Pictures of products and places are shown in the agent's answers rather than linked. (#199)

## [0.72.1] - 2026-09-27

### Changed

- While your browser is connected through the extension, the agent does its browsing there, so a cart or a form it fills in is in your own session. (#197)

## [0.72.0] - 2026-09-27

### Added

- Pictures in the agent's answers are shown in the chat, fetched by the server and only from addresses the agent was shown by a tool. (#196)

### Changed

- Suggested replies appear under the agent's answer instead of above the message box. (#196)

## [0.71.5] - 2026-09-27

### Changed

- A message you send while the agent is working is read at its next step, not after it finishes, and the agent answers it in the same turn. Telegram and Discord accept a message mid-turn instead of asking you to wait. (#195)

## [0.71.4] - 2026-09-27

### Fixed

- A month's page in the agent's notes no longer describes code, files or posts from that time as your own work unless the record says you did them, and a copyright year in someone else's code no longer dates anything. Pages written before this are rewritten, and month pages the agent had emptied are written again first. (#183)

## [0.71.3] - 2026-09-27

### Changed

- The agent writes for Telegram and Discord in the formatting each shows, and a message it cites there appears as its subject instead of a link that does not open. (#194)
- The agent's instructions mention a tool only when that tool is available in the turn. (#194)

### Fixed

- Guidance for the rule tool's add action reaches the agent again. (#194)

## [0.71.2] - 2026-09-27

### Changed

- The agent's notes in a conversation (stopped, looking into this carefully, goal changes, compaction) are shown in the person's language, and a compaction shows while it runs and opens to the note it wrote. (#193)

### Fixed

- A turn woken by a finished background command no longer repeats the "looking into this carefully" note. (#193)
- The agent's todo list is put away once every step is done and the turn has ended. (#193)

## [0.71.1] - 2026-09-27

### Fixed

- Long conversations are no longer compacted at 30000 tokens on models with a larger context window: the line is now half the window the provider lists. (#192)

## [0.71.0] - 2026-09-27

### Added

- A dream rewrites several pages at once: "Page rewrites at once" in the agent's limits (`agent.limits.rewriteConcurrency`). (#190)

### Changed

- The New message button is only in the sidebar, not also above each folder. (#191)

## [0.70.0] - 2026-09-27

### Added

- The agents' usage tab shows a chart above the table: by day, tokens (split into fresh input, cached input and output), cost or calls; otherwise the largest groups as bars. (#189)

### Changed

- Usage is grouped by user rather than by agent, and no longer by mailbox. (#189)

## [0.69.0] - 2026-09-27

### Added

- Signed in, the browser extension keeps your browser connected to your agent, which can open a tab there when a page needs your session, without you attaching one first. Update the extension to 3.0.0. (#187)

### Changed

- The agent settings tab for sources is called "Sources". (#188)

### Fixed

- Listing or testing a ChatGPT plan's models no longer risks signing the running provider out. (#184)

## [0.68.0] - 2026-09-27

### Added

- The agent knows which model it is running on and says so when asked. (#186)

### Changed

- A provider of kind `openai-codex` offers whatever models the ChatGPT plan lists for the account, instead of a fixed list. (#181)
- The chat drawer can be moved by dragging the note at its bottom as well as its title bar. (#182)
- A double click on the chat drawer's title bar or bottom note fills the window; another puts the drawer back in its corner. (#182)

### Fixed

- The headless browser reaches the Chrome the compose file's `browser` profile runs, and `agent.browser.cdpEndpoint` may be given as `host:port`. (#185)
- A browser screenshot is shown to the agent as a picture, and the agent can hand it to you in the conversation. (#185)

## [0.67.5] - 2026-09-27

### Changed

- A provider whose kind is `openai-oauth` is no longer accepted; it is called `openai-codex`. (#180)

## [0.67.4] - 2026-09-26

### Changed

- The provider kind for a ChatGPT plan is called `openai-codex` again. A configuration saved as `openai-oauth` keeps working and is saved under `openai-codex`. (#179)

## [0.67.3] - 2026-09-26

### Changed

- The provider kind for a ChatGPT plan is called `openai-oauth`. A configuration that says `openai-codex` keeps working and is saved under the new name. (#178)

## [0.67.2] - 2026-09-26

### Fixed

- A dream that runs out of time still embeds what it filed and records what it did, instead of being marked as cut short by a restart. (#177)
- Calls to a ChatGPT plan no longer reason unless asked to, which made dreams on the plan two to three times slower. (#177)

## [0.67.1] - 2026-09-26

### Changed

- A provider of kind `openai-codex` offers `gpt-5.6-terra` and `gpt-5.6-luna` as well as `gpt-5.5`. (#176)

## [0.67.0] - 2026-09-26

### Added

- Sign in to a ChatGPT plan from the dashboard: add a provider of kind `openai-codex` and choose "Sign in with ChatGPT" to get a one-time code to enter on OpenAI's page from any device. The agent then runs on the plan instead of an API key (embeddings still need a keyed or local provider). (#175)

### Fixed

- Saving the providers from the dashboard no longer signs an `openai-codex` provider out, and a refresh token the service rotates is kept across restarts. (#175)
- Turns on an `openai-codex` provider were refused with "Unsupported parameter: max_output_tokens"; they are answered again. (#175)

## [0.66.1] - 2026-09-26

### Changed

- A skill that runs a command on your computer no longer asks before every call. A fast model judges each call: lookups and local changes run, and anything that would speak for you to other people or cannot be undone still asks. What these judgements cost is now included in each turn's cost. (#174)

## [0.66.0] - 2026-09-26

### Added

- An `agent.effort` setting: with `auto`, the agent judges each message and looks harder, with more reasoning and a research procedure, when the message deserves it, such as a problem to diagnose or a pushback on its last answer. (#173)

## [0.65.7] - 2026-09-26

### Changed

- The agent answers how-to and can-it-be-done questions from what your sources say when its memory has only related facts, and files answered questions from chat as how-tos for next time. (#172)

## [0.65.6] - 2026-09-26

### Fixed

- A large source type (a Gmail mailbox) keeps sending what it has read on every page of a pass, instead of reading again and sending nothing new when other sources share the computer. (#171)

## [0.65.5] - 2026-09-25

### Fixed

- A source type that reads for a long time before it has anything to send (a large mailbox) sends a full page of what it read, not one item. (#170)

## [0.65.4] - 2026-09-25

### Changed

- Notices ("saved", errors) appear in the top right corner, under the bar, so they no longer cover the user menu. (#169)

### Fixed

- A computer stops work the server asked for when its connection to the server drops, instead of carrying on for an answer nobody will read. (#168)

## [0.65.3] - 2026-09-25

### Fixed

- Sources that read the same computer take turns page by page; a source starting a pass no longer waits for hours behind ones with long pages. (#167)

## [0.65.2] - 2026-09-25

### Fixed

- A large Gmail mailbox is read over several passes, a month at a time, instead of never finishing its first. (#166)

## [0.65.1] - 2026-09-25

### Fixed

- A source whose computer was briefly away, such as while its daemon restarted, tries again within minutes rather than at its next scheduled time. (#165)

## [0.65.0] - 2026-09-25

### Added

- Gmail sources fetch the files messages came with: documents are read on the computer and pictures wait for the night to decide on them. An `attachments` setting turns it off. (#164)

## [0.64.2] - 2026-09-25

### Fixed

- Claude Code sources keep the messages sent while Claude Code was working, which were left out. (#163)

## [0.64.1] - 2026-09-25

### Fixed

- Sources that read the same computer take turns fairly; one starting a pass no longer waits behind others for hours. (#162)
- A source whose pass was cut off by a server restart goes on within seconds rather than at its next scheduled time. (#162)

## [0.64.0] - 2026-09-25

### Added

- A computer with `pdftoppm` and `tesseract` installed reads scanned PDFs, and office files made of pictures, with OCR, in every language tesseract has there. (#161)

### Fixed

- PDFs and office files that could not be read when they were first filed are filed again once the computer can read them. (#161)
- Macro-enabled office files (`.xlsm`, `.xlsb`, `.pptm`, `.docm`) are read, and large office files get more time to convert. (#161)

## [0.63.0] - 2026-09-25

### Added

- Sources can read Claude Code and Codex conversations and memory from a computer running `teanode computer` with `jq` installed. (#160)
- Installing a source type from the registry replaces a local type of the same name, keeping its sources, when their settings fit the registry's file. (#160)

### Changed

- A document its source renames takes the new title on the next pass, without being read again. (#160)

### Fixed

- A source type that reads a single file or feed now reads it again on every pass, not only the first. (#160)

## [0.62.2] - 2026-09-24

### Fixed

- A memory check no longer stops halfway without a word, and one you ask for starts within the minute even while your agent is reading in the background. (#159)

## [0.62.1] - 2026-09-24

### Fixed

- A memory check shows its first question straight away instead of waiting for a reply to its opening line. (#158)

## [0.62.0] - 2026-09-24

### Added

- The chat suggests the replies you would most likely send next, as buttons you can press instead of typing. (#157)

## [0.61.4] - 2026-09-24

### Changed

- A question or an approval from your agent now waits until you answer it, however long that takes: it is still in the chat after a reload, a restart or on another device, and answering it later carries the work on. It used to be dropped after ten minutes. (#155)

## [0.61.3] - 2026-09-24

### Changed

- The agent's memory check tells you what it remembers about your own life and asks whether it is right, with choices to pick and a "Chat about it" button, rather than quizzing you, and no longer asks about things it read from work sources. (#154)

## [0.61.2] - 2026-09-24

### Changed

- The agent recalls more of what a question is about: the sentences it matched rather than the first lines of each page, up to ten of them, and older facts about the person's life are no longer ranked under recent unrelated ones. (#152)

## [0.61.1] - 2026-09-24

### Fixed

- The server no longer tries to build a second copy of each vector index at every start after the index name change, which on a large corpus either held writes while gigabytes of duplicate index were built or failed with "could not resize shared memory segment". The compose file's database now has room in shared memory for a parallel index build; set `POSTGRES_SHM_SIZE` to change it. (#153)
- On a phone, the Memory check section's buttons no longer spread across the width, and a grading run's answers come into view when opened, with the answer on record beside each. (#156)
- The agent can switch its memory checks and tips back on when asked, and no longer switches them off when asked only to stop the current one. (#156)

## [0.61.0] - 2026-09-24

### Added

- The agent introduces itself to a new person, asks now and then to check a few things it remembers, and gives an idle person the odd tip, each in the main conversation, which opens by itself. Memory checks and tips can be switched off in the agent's settings. (#150)
- The Memory tab shows the memory check's questions and how the agent scored against them over time. (#150)

## [0.60.2] - 2026-09-24

### Fixed

- Filing and editing facts on the same memory page at the same time no longer fails with a database deadlock. (#151)

## [0.60.1] - 2026-09-24

### Fixed

- Keep memory search vectors consistent after page edits and fact moves, and prevent stale prepared embeddings from driving duplicate-fact decisions. (#147)

## [0.60.0] - 2026-09-24

### Added

- `teanode agent memory answers` grades the agent's answers to a question set against yours, from memory, from your sources and from both. (#149)

## [0.59.0] - 2026-09-24

### Added

- The Dreams tab shows a dream waiting to start or running, and what each dream cost. (#148)

## [0.58.11] - 2026-09-24

### Changed

- Dream now starts a dream within the minute at any time of day, even during a conversation or outside the dream hours. (#146)

## [0.58.10] - 2026-09-24

### Fixed

- The agent reads identical documents once instead of filing the same facts for every copy. (#145)

## [0.58.9] - 2026-09-24

### Fixed

- The agent files what it reads in a folder of many projects on the right project's page, instead of the best-known one. (#143)
- The nightly split no longer fills a busy page with overlapping subpages; it adds to the ones already there. (#144)

## [0.58.8] - 2026-09-24

### Changed

- The goal, attached computer and tab, and usage marks in the agent drawer open dropdowns under its head; background commands show only what is running. (#141)

## [0.58.7] - 2026-09-24

### Changed

- A schedule that answers in the drawer answers in the conversation it was set in, as a turn of the agent's, instead of a copied note in the main conversation. (#140)

### Fixed

- A reminder for one moment ("in five minutes", "at 9:00") now runs; it was silently dropped. Once run, it is removed from the list of schedules. (#140)

## [0.58.6] - 2026-09-24

### Fixed

- The nightly rewrite of a page no longer undoes a rename, pin or archive made at the same time, and no longer misses a fact added while it ran. (#142)

## [0.58.5] - 2026-09-24

### Fixed

- Merging two facts that say the same thing no longer turns something the agent inferred into something the person said. (#139)

## [0.58.4] - 2026-09-24

### Fixed

- The agent no longer marks documents or conversation messages as read, or clears a page's summary, when the model's answer could not be read. (#138)

## [0.58.3] - 2026-09-24

### Fixed

- Memory keeps a repeated event on each date it happened, instead of folding a later occurrence behind the first. (#135)

## [0.58.2] - 2026-09-24

### Fixed

- The background commands in the agent drawer drop down from its head, one line each, with the command and its output in a detail view where it can be stopped; the drawer's mark blinks while one runs. `teanode computer background` accepts `--json`. (#137)

## [0.58.1] - 2026-09-24

### Fixed

- The agent no longer retires a true fact because it filed something unrelated on the same page, or on the strength of its own reply. (#136)

## [0.58.0] - 2026-09-24

### Added

- A work language for the agent: its notes and everything it does on its own stay in one language, whatever language the dashboard is shown in. (#132)

### Fixed

- Conversations with the agent follow the language chosen in the dashboard, and a new language or time zone is picked up at once. (#132)
- Replies and drafts are written in the language of the message they answer. (#132)
- The Chinese dashboard calls the agent 助手 everywhere. (#133)

## [0.57.0] - 2026-09-24

### Added

- The agent's shell tool keeps a command running in the background when it outlives its timeout, instead of killing it, and can start one there on purpose. When one ends, the agent is woken in the conversation that started it. The drawer, the agent page and `teanode computer background` show these commands with their output and can stop them. This needs `teanode computer` updated on the person's machine; an older program keeps the old behavior. (#131)

## [0.56.0] - 2026-09-24

### Changed

- The conversation task list is kept by the agent alone; the dashboard shows it one line a step, live as the agent works, and no longer ticks items off or adds them. (#130)

### Removed

- **Breaking:** the `AddAgentTodo`, `SetAgentTodo` and `RemoveAgentTodo` mutations, and `teanode agent conversation todo add`, `done`, `reopen` and `remove`. Only `todo list` remains. (#130)

## [0.55.0] - 2026-09-23

### Added

- Source types can declare secrets, such as an API token, which you fill in for each source from the dashboard or `teanode agent knowledge secret set`. (#129)

## [0.54.1] - 2026-09-23

### Fixed

- A source type whose tool ignores paging no longer pages for ever. (#128)

## [0.54.0] - 2026-09-23

### Added

- Source types: install a kind of knowledge source from the signed source types registry, or add one of your own, and add sources of it from the dashboard or `teanode agent knowledge add --type`. (#127)

### Fixed

- A source whose computer was busy reading another source waited until its next scheduled hour instead of its turn. (#127)

## [0.53.1] - 2026-09-23

### Fixed

- Questions the agent puts to a decision service are answered by it again, using the model the configuration names. (#125)
- Facts the agent files from documents keep the quote they came from far more often. (#125)

## [0.53.0] - 2026-09-23

### Added

- An Apps page to rename or disconnect the apps acting as you, and `teanode app`. (#124)
- The chat box can be moved and resized on a wide screen. (#124)

### Changed

- The primary conversation is called the main chat, and the others side chats. (#124)

### Fixed

- Typing in a form dialog no longer moves the cursor back to the first field. (#124)
- Searching chats is fast again, and each round of a turn no longer pays for the whole prompt again. (#124)

## [0.52.0] - 2026-09-23

### Added

- Rename an API token, or change when it expires, without issuing a new one. (#123)

### Fixed

- A token lifetime given in days, such as `30d`, is accepted. (#123)

## [0.51.0] - 2026-09-23

### Removed

- `teanode computer allow`, `forget` and `allowed`. A knowledge source on an attached computer can read any folder there; update `teanode` on each computer, since an older one still refuses folders not on its list. (#122)

### Fixed

- The agent no longer loses a tool it used earlier in the same conversation. (#122)

## [0.50.0] - 2026-09-23

### Added

- The agent's Activity tab lists what programs did through the agent tools: each
  tool they called and each question they asked, under the kind `mcp`. (#121)
- `teanode computer start --description "…"` tells the agent what a computer is for,
  so it can choose between several. (#121)
- `web_fetch` can read a page through an attached computer, reaching an intranet or
  home network the server cannot. Update the program on each computer to use it. (#121)
- The Reach card on the Connections tab sets, for each skill and connected server,
  which of your computers its requests go through, for services that answer only
  inside one network. (#121)

### Fixed

- A connected server that runs on your computer runs on the one you choose, not on
  whichever computer's name sorts first; its tools no longer fail over MCP. (#121)
- A program using the agent tools can fetch a file it was handed with `share_file`. (#121)

## [0.49.0] - 2026-09-22

### Added

- Programs that speak the Model Context Protocol can now be authorized from the
  dashboard instead of being given an API token to paste. Point one at
  `/api/v1/mcp` and approve it when the page opens. Tokens it receives work only
  for the agent tools and can be revoked like any other. (#120)

### Fixed

- A program using the agent tools over MCP can now reach the person's attached
  computer and tab; before, the computer, terminal and coding tools failed. (#120)
- On a phone, the language and appearance buttons no longer sit on the sign-in card. (#120)

## [0.48.0] - 2026-09-22

### Added

- Explicit local and shared storage modes, preserving existing configuration defaults. (#86)
- Mailbox send retry identifiers, acceptance lookup, durable cancellation and pending-update recovery. (#86)
- Domain API and CLI send retry identifiers, plus acceptance lookup without original message inputs. (#86)
- Calendar save/delete retry identifiers and completion lookup in the API and CLI, including deleted calendars. (#86)
- Retained RSVP and calendar editor requests with dashboard recovery and durable cancellation; CLI calendar stop resolves uncertain requests. (#86)

### Fixed

- Honor database cancellation, preserve deferred job retries and isolate concurrent claims. (#86)
- Keep embedding indexes distinct, bound page requests and restore contact-proposal acceptance. (#86)
- Prevent stale conversation reads and automatic mutation retries; roll back partial folder commands. (#86)
- Flush local storage writes, count committed mail usage and defer delivery when stored bytes are unavailable. (#86)
- Preserve readable drafts on rollback; compose and replace saved drafts atomically, including uploads. (#86)
- Keep contact writes in the caller transaction, merge locked cards and preserve agent sharing when renaming address books or calendars. (#86)
- Keep held replies cancelled and commit automatic reply acceptance and bookkeeping together. (#86)
- Recover accepted agent draft sends by stable key or item ID, and scheduled notifications after a lost response. (#86)
- Retain dashboard send requests across errors and reloads; cancel before returning to editing. (#86)
- Commit calendar events and RSVP answers with queued mail; preserve outgoing copies in the sender mailbox. (#86)
- Accept calendar proposals with their event and recovery receipt in one transaction; retain recovery after reload. (#86)
- Preserve accepted proposals when sorting or extraction updates an insight. (#86)
- Retain failed ingestion pages, preserve sent-mail timestamp ties, clear obsolete symbols, and reject stale source work. (#86)
- Preserve ingestion progress during source controls and reject old workers after resets or pause/resume. (#86)
- Prepare memory-page embeddings before the transaction that creates the page and fact. (#86)
- Release recall database transactions before model calls, recheck access before returning, and roll back failed query fields independently. (#86)
- Count unique committed facts in dream page splits and retain earlier completed groups when a later group fails. (#86)
- Bound detached dream bookkeeping to ten seconds while retaining completed work after cancellation. (#86)
- Commit digest facts, read markers and progress together; preserve completed halves and concurrent batch counts. (#86)
- Keep missing sent-mail bodies available for retry instead of indexing a storage placeholder as authored text. (#86)
- Report zero completed graph embeddings when vector writes or their commit roll back. (#86)
- Keep embedding requests, dimensions and stored model identities on the same registry snapshot until restart; recognize completed dimensioned mailbox vectors during backfill. (#86)
- Skip graph embedding results for edited or deleted input rows while committing unaffected vectors and retaining changed rows for retry. (#86)
- Reject stale interactive page/fact embeddings and suppress duplicate-fact suggestions based on changed input. (#86)

## [0.47.15] - 2026-09-22

### Fixed

- The key to the graph no longer runs under the zoom controls on a narrow
  screen. (#119)

## [0.47.14] - 2026-09-22

### Fixed

- The model that answers a question whose answers are known in advance can be
  set through the API and read back from the command line. (#118)
- The files a night passed over are grouped under the reason they share
  rather than repeating it on every row. (#118)

## [0.47.13] - 2026-09-22

### Fixed

- The strip saying how much of a folder is shown stays in view while the
  folder is walked. (#117)
- The name of the page being read, and the buttons acting on it, stay at the
  top of the pane. (#117)
- A category on a mail row is shortened rather than cut mid-letter. (#117)
- A long line in a table wraps on a phone instead of making the table four
  times the width of the screen. (#117)

## [0.47.12] - 2026-09-22

### Fixed

- A long mail folder scrolls again. Past the first screenful the list moved
  neither itself nor the page. (#115)
- The name of the page being read stays at the top of the pane while its
  facts are scrolled. (#116)
- The waiting message has the spacing and centring an earlier change claimed
  to give it. (#116)

## [0.47.11] - 2026-09-22

### Fixed

- The reading no longer opens a page under people for an item that names no
  author. (#113)
- The waiting message in a list has room around it and sits in the middle. (#114)
- The scrollbar beside the list of pages is thin and its track no longer
  draws a second colour beside a highlighted row. (#114)

## [0.47.10] - 2026-09-22

### Fixed

- The list of pages says how many of them are shown, and the control that
  shows more sits in the same strip the mailbox uses rather than against the
  edge of the list. (#110)
- A page in the knowledge reading pane is drawn as a page rather than as
  cards nested inside cards. (#111)
- The list of folded sentences no longer carries a heading that repeats what
  each line already says. (#112)

## [0.47.9] - 2026-09-22

### Fixed

- A page in the graph explorer whose links were too many to draw now says so
  instead of appearing to have none left. (#109)

## [0.47.8] - 2026-09-21

### Fixed

- The list of pages scrolls again in a long folder, instead of taking the
  scroll and moving neither itself nor the page. (#107)
- The folder's name lines up with the control beside it. (#107)
- The button that lengthens the list is no longer flush with the bottom edge. (#107)
- Expanding a heavily linked page in the graph explorer no longer floods the
  drawing with every link it has. (#108)

## [0.47.7] - 2026-09-21

### Fixed

- The breadcrumb no longer flashes an ellipsis in place of the page name
  each time a page is opened. (#106)

## [0.47.6] - 2026-09-21

### Fixed

- The row above the page list no longer flickers between the trail and the
  search box each time a page is opened. (#105)

## [0.47.5] - 2026-09-21

### Fixed

- A page whose name is written with a hyphen, with a space or with neither
  is now one page rather than one for each spelling. (#104)

## [0.47.4] - 2026-09-21

### Fixed

- Catching up on a backlog no longer switches itself off when the model
  provider refused every call, which left the remaining documents unread and
  scheduled no further attempt. (#103)

## [0.47.3] - 2026-09-21

### Fixed

- A table column that shortens its text no longer collapses to an ellipsis in
  a half width window. (#101)
- A night that stopped because the daily budget was used up now says so on
  its row, instead of reporting that the model did not answer. (#102)

## [0.47.2] - 2026-09-21

### Fixed

- Release runs no longer overlap, so the image tagged `latest` is always the
  newest release rather than whichever run happened to finish last. (#100)

## [0.47.1] - 2026-09-21

### Fixed

- Token totals larger than two billion no longer make a usage query fail. (#98)
- A night now stops when the model provider says the account cannot pay,
  instead of asking again for every remaining item. (#99)

## [0.47.0] - 2026-09-21

### Added

- A provider may now be signed in to rather than given a key, and OpenAI
  reached through a personal ChatGPT sign-in is the first: set `kind` to
  `openai-codex` and give the `refreshToken` that `teanode agent signin`
  prints. It bills against that plan's allowance rather than API credits. (#96)

## [0.46.1] - 2026-09-21

### Changed

- The Knowledge page is laid out like the mail page: one frame with the list
  beside what is open, rather than two separate panels. The trail above the
  list now names every folder you are inside rather than only the top and the
  bottom, and stays one line however deep the folder is. (#97)

## [0.46.0] - 2026-09-21

### Added

- A provider may now be a decision model, which answers a question whose
  answers are known in advance rather than writing an answer. Assign one
  with `agent.models.decide`. Where it is set, the night uses it to judge
  which files are worth opening, which is faster and costs less than asking
  a language model; where it is not, nothing changes. (#95)

## [0.45.5] - 2026-09-21

### Fixed

- A fact a page already states in the same words is now folded into the
  earlier one on pages holding more than five hundred facts. It was found
  and reported as merged every night without being folded, so the same
  duplicates were counted again and again and never went away. (#93)

## [0.45.4] - 2026-09-21

### Changed

- The reading line on the agent page now says how many days the daily budget
  spreads the remaining reading over, where what is left costs more than one
  day of it. Before, it gave an hours estimate that assumed the agent would
  read without pause, which an agent with a budget does not do. (#90)

### Fixed

- `teanode agent memory index` now says when it has shown only part of the
  graph, and takes `--first` to show more. It previously stopped part way
  through without saying so, and asking for more pages than the maximum
  returned fewer than asking for none. (#91)
- The agent no longer adds a contact to your address book for every person
  it reads about. It was filing a card for anybody who appeared in a commit
  log or a chat channel, including release bots, and those cards stayed
  behind when the pages they came from were merged or removed. (#94)
- Facts merged away by a page rewrite are no longer sent to the embedding
  model, counted among a page's facts, or read back into a month's page.
  They were left in a state that several queries did not recognise as
  superseded, which cost embedding calls for rows nothing would return. (#92)

## [0.45.3] - 2026-09-21

### Fixed

- The browser cookie holding single sign-on state is now cleared properly
  when a sign-in finishes or fails. It could previously be left behind. (#81)

## [0.45.2] - 2026-09-21

### Changed

- The reading line on the agent page now says how many dreams its estimate
  and its cost were measured over, instead of referring to "the dreams
  behind that pace" without saying how many that was. (#83)

## [0.45.1] - 2026-09-21

### Fixed

- The agent no longer files a second page for somebody who already has one
  when their folder holds a large number of pages. Beyond a few hundred
  pages under one folder, it had stopped recognising what was already there. (#82)

## [0.44.5] - 2026-09-20

### Changed

- The reader no longer refuses a file because of what it is called or what
  it contains. A personal archive is read whole; only size, an unreadable
  kind, or the source's own globs hold a file back. (#176)

## [0.44.4] - 2026-09-20

### Fixed

- A page filed under a page of the same name now resolves to that page,
  instead of splitting one subject across two. (#173)

## [0.44.3] - 2026-09-20

### Fixed

- A message arriving while the agent is reading a large source is triaged
  straight away instead of queueing behind hours of background work. (#174)

## [0.44.2] - 2026-09-20

### Fixed

- `teanode agent dream log` works out the nights left from what the night
  actually read, instead of from a fixed two thousand, which overstated them
  by about double. (#172)

## [0.44.1] - 2026-09-20

### Fixed

- A source whose documents are slow to read, such as a Drive of spreadsheets
  and presentations where each one costs a conversion, makes progress
  instead of timing out at the same place on every pass. (#171)

## [0.44.0] - 2026-09-20

### Added

- `teanode computer daemon --verbose` says what the agent asked for and how
  long each request took. (#170)

### Fixed

- A document whose text carries a NUL byte is kept, with the byte taken out,
  instead of being dropped on every pass. (#170)

## [0.43.5] - 2026-09-20

### Fixed

- On a phone, the last row of a list is no longer stuck underneath the
  button that opens the agent, where it could be seen but not pressed. (#169)

## [0.43.4] - 2026-09-20

### Fixed

- The nightly reading no longer files a second page for a subject that
  already has one where the two names say the same thing, which was
  scattering one subject across a dozen pages. (#166)
- A batch of documents whose answer the night could not make sense of is
  tried once more on a later night instead of being marked read
  immediately, and is findable afterwards either way. (#166)

## [0.43.3] - 2026-09-20

### Fixed

- A picture the agent cited says which channel it came from, rather than
  the thread identifier the chat service gave it. (#167)
- Reading a page from the command line shows its `part_of` links, which
  were being left out entirely. (#167)

## [0.43.2] - 2026-09-20

### Fixed

- The recall evaluation now builds the same knowledge index a real turn
  does, so a question is graded against what the agent would actually have
  had in front of it rather than against less. (#168)

## [0.43.1] - 2026-09-20

### Fixed

- A fact is no longer retired just because a run named it: taking a line off a
  page needs a replacement that stands at least as firmly, or the person's own
  words retracting it. (#163)
- Two statements worded the same but about different dates are kept as two,
  where the later used to be dropped and the page went on showing the older
  date. (#163)
- A model answering the nightly file selection with an error object no longer
  declines that whole batch of files for good. (#163)
- The nightly rehearsal no longer reports that memory can answer a question
  using a fact that has been struck or superseded. (#163)

## [0.43.0] - 2026-09-20

### Added

- The reading progress says what the nights behind its pace cost and roughly
  what the rest will cost, where the models in use have prices configured. (#164)

### Fixed

- A dream the server restarts under now shows what it read and filed before
  it was cut off, rather than showing nothing. (#164)
- The bootstrap row no longer says the reading queue is empty while it is
  still counting it. (#164)

## [0.42.5] - 2026-09-20

### Changed

- The ways into the knowledge graph make way for the search box while it is
  in use, instead of moving to a second row and pushing the list down. (#165)

## [0.42.4] - 2026-09-20

### Changed

- The row naming the folder you are in stays in view while its pages
  scroll, and names the top of the tree as a way back to it. The redundant
  "Knowledge" label above the top level is gone. (#162)
- The lightbox's "Fit" is drawn as a button, like the zoom controls beside
  it. (#162)

## [0.42.3] - 2026-09-20

### Changed

- Asking for more of the audit log or of a mailbox's subscriptions is now
  a button, matching every other list. The audit log shows the count
  beside the button rather than inside it. (#158)

## [0.42.2] - 2026-09-20

### Fixed

- Spreadsheets and presentations read from a person's files or their
  archives are indexed with their text in them. They were converted with a
  filter that only handles word processor documents, which silently
  produced nothing, so they were searchable by name alone. (#161)

## [0.42.1] - 2026-09-20

### Changed

- The search box above the knowledge pages is now the same height as the
  buttons beside it, and opens to the full width of the column while it has
  focus or anything typed in it. (#160)

## [0.42.0] - 2026-09-20

### Added

- TeaNode now answers the Model Context Protocol at `/api/v1/mcp`, so a coding
  harness or an editor can use a person's agent tools and ask their agent
  questions, authenticated with an ordinary API token. `teanode agent mcp
  serve` connects one on the same machine without pasting a token. What a
  caller is offered is what that account's permissions already allow. (#159)

## [0.41.3] - 2026-09-19

### Changed

- A folder in the Knowledge page lists its pages by what changed most
  recently rather than alphabetically. (#156)

## [0.41.2] - 2026-09-19

### Changed

- The control that loads more of a list is drawn as a button rather than
  an underlined link. (#155)

## [0.41.1] - 2026-09-19

### Fixed

- An office document is converted instead of silently producing nothing,
  and the converter no longer outlives its timeout holding temporary files. (#157)

## [0.41.0] - 2026-09-19

### Added

- A picture opens over the page with zoom and pan, instead of opening the
  raw file in another tab. (#154)

## [0.40.14] - 2026-09-19

### Changed

- The Knowledge dialogs that ask for another page — merging a page into
  another, filing one under a folder, moving a fact, linking two pages —
  now find that page as you type part of its name or its path, and show
  the name and the path of each match. Typing a path in full still works
  and is still the fastest way in when you know it. (#153)
- A row under the pointer, or under the keyboard, in any of the
  dashboard's own dropdown lists is now visible in the light theme. It was
  being marked with the page's background color, which in light is the same
  white as the list it is drawn on. (#153)

## [0.40.13] - 2026-09-19

### Changed

- The nightly reading now gives the author of a commit a page of their own
  under `people/` and a link to what they worked on, rather than leaving
  it to the model to decide whether one commit is reason enough. A person's
  own tree will produce a page for most of the people who have committed to
  it, and a contact for each. Build bots and other machine accounts are left
  out. (#152)

## [0.40.12] - 2026-09-19

### Fixed

- The nightly reading no longer takes commits for empty documents and
  marks them read without reading them. It judged a document by a size
  that only files have, so every commit an agent had indexed was filed as
  read without ever being put to a model — which is also why an agent
  could say nothing about who wrote what, commits being the only records
  that carry an author. If yours has already read an archive this way,
  `teanode agent dream reread --minutes N` puts back everything marked
  read in that window so the next nights read it properly. (#151)

## [0.40.11] - 2026-09-19

### Changed

- Reading a tree from a computer is much faster on a machine with many checkouts in it. The list of what a pass will read is worked out once when the pass starts instead of being rebuilt, git command by git command, for every page of 256 files. Over a folder of 414 checkouts, four pages took 2m21 before and 36s after. One consequence: a pass now reads the tree as it was when it began, so a file written or deleted while a pass is running is picked up by the next pass rather than the one in flight. (#150)

## [0.40.10] - 2026-09-19

### Fixed

- A checkout you barely touched is no longer read in full. One commit in
  somebody else's repository used to admit every file in it. (#149)
- A file deleted while a source was being read can no longer cause the rest
  of that source to be forgotten. (#149)

## [0.40.9] - 2026-09-19

### Fixed

- A knowledge source reading a folder of checkouts now files their commits.
  They were offered only on the page that finished a pass over the tree, and a
  tree of any size takes hundreds of pages, so on a large one no commit was
  ever offered and the agent had no answer to who wrote a piece of code. Each
  page of a pass now carries a share of the history beside its files. A pass
  begun by an older daemon carries on correctly after the upgrade. (#147)

## [0.40.8] - 2026-09-19

### Changed

- The Knowledge page's search box and the three ways into what your agent
  knows share one row, the way the mail list does. (#146)

## [0.40.7] - 2026-09-19

### Changed

- The Knowledge page is laid out like the mail pages. The search box and the
  three ways into the graph are the same toolbar and the same control the
  mailbox uses, the search box stays in place while a long folder scrolls under
  it, and a page's actions sit beside its heading rather than under it. (#145)

## [0.40.6] - 2026-09-19

### Fixed

- Commits now reach the knowledge graph. A source pointed at a folder of
  checkouts indexed none of them before — the one document that says who wrote
  a piece of code — and one that did get in was removed again by the next
  pass. The history of every checkout you have committed to is now read, the
  newest first, and how much of it one pass carries is yours to set with
  `teanode agent knowledge set <source> --commits-per-pass` (two thousand by
  default). A checkout you have never committed to still gives neither its
  files nor its history. (#144)

## [0.40.5] - 2026-09-19

### Fixed

- The reading progress on the agent's Dreams tab shows exact counts and the
  share reached, and no longer rounds itself to finished while documents
  are still waiting. (#142)

## [0.40.4] - 2026-09-19

### Changed

- The Knowledge page's search box takes its own row, and the three ways
  into what your agent knows sit under it drawn alike. (#141)

## [0.40.3] - 2026-09-19

### Fixed

- A checkout inside another checkout is found and read, instead of being
  skipped with everything under it. (#140)
- A checkout's details are sent once a pass rather than once a page. (#140)

## [0.40.2] - 2026-09-19

### Changed

- Your agent no longer indexes the source of checkouts you have never
  committed to. If you point a source at the folder you keep your work in,
  the projects you work on are read as before, and the ones you only cloned
  are kept to their profile — what the project is, where it lives, what its
  readme calls it — with their files and commits left unread. The source now
  says how many checkouts that was and how many files, in `teanode agent
  knowledge list`, on the Knowledge tab and when your agent lists its
  sources; `teanode agent knowledge set <source> --read-every-checkout` reads
  all of them. On the next full pass of a source like that, the files it
  should never have indexed are removed with their passages, which on a large
  folder of checkouts can be tens of thousands of documents; facts already
  learned from them stay until you strike them. A checkout git cannot read,
  one with no commits, and any source on a computer whose `teanode computer`
  has not been updated are all read exactly as before. (#138)

## [0.40.1] - 2026-09-19

### Fixed

- A page is no longer filed under the same folder twice, which split one
  person's facts across two pages. (#137)

## [0.40.0] - 2026-09-19

### Added

- The agent can look again at a picture it learned something from. Ask it
  what an error in a screenshot said and it opens the screenshot rather than
  answering from the note it made about it months ago, and says plainly when
  a file is one it cannot open. (#136)
- An answer in the agent drawer now shows the picture it was read from,
  under the message, with the thread and channel it was posted in — so the
  evidence is there to look at rather than something to take on trust. (#136)

## [0.39.7] - 2026-09-19

### Changed

- The agent no longer filters what it writes through lists of English words. A
  page keeps the sentences it was written with, including ones that hedge; a
  fact that reads thin is filed rather than dropped in silence; a commit whose
  subject begins like a version bump still reaches the month's page. The
  nightly run also stops striking facts an older build filed. (#134)

## [0.39.6] - 2026-09-19

### Changed

- The nightly run now has the agent's full tool kit, including any computer
  attached to that agent, rather than read-only access to memory and knowledge.
  It can read and write files and run commands on that machine while nobody is
  watching. Anything that would normally ask the person first — deleting,
  moving, installing, sending mail, anything leaving the server — is still
  refused during a night, because there is nobody there to confirm it. If you
  do not want this, detach the computer, switch the `computer` tool family off,
  or turn dreaming off for that agent. The exception is the memory graph: a
  night may look in it but not change it by hand, as before, because what it
  learns is filed from the object each call ends with, together with the
  evidence it came from. (#131)
- `maxRoundsPerDream` now defaults to twelve instead of four, because a night
  that finds a file and runs something over it needs three rounds before it has
  anything to answer with. Set it to go back to the old pacing. (#131)

## [0.39.5] - 2026-09-19

### Changed

- A command sent to your computer runs as you wrote it. The rule that
  guessed which commands were dangerous and asked first is gone; moving and
  deleting a file still ask, and what your agent may reach is still only
  the directories you allowed. (#133)

## [0.39.4] - 2026-09-19

### Fixed

- A fact the agent had already written on a page is no longer written onto
  it a second time and then hidden. The page said the right thing either
  way, but every re-reading of a document left another buried copy behind
  it and spent another fact number, so pages that are re-read often had
  numbering far ahead of what they say and a history of nothing but
  merges. What a second reading adds — where it was read — now goes onto
  the fact that is already there. Existing buried copies are left alone. (#132)

## [0.39.3] - 2026-09-19

### Fixed

- A picture on the Knowledge page is drawn instead of left blank. (#130)

## [0.39.2] - 2026-09-19

### Fixed

- A folder of code no longer indexes the dependencies inside it. Vendored and
  generated directories (`vendor`, `node_modules`, `__pycache__`) were skipped
  when a folder was walked but not when it was read as a git checkout, so on a
  large source most of what the agent learned was about somebody else's library
  rather than about your work. Existing documents under those directories are
  removed on each source's next complete pass. (#129)

## [0.39.1] - 2026-09-19

### Fixed

- A file your agent passed over at night now says so honestly. When the night can only open a few of the files it is shown at once and its list comes back full, the ones left over say that they were passed over rather than judged, and how many the night could take. They used to say the agent had weighed each one's name, size, kind and the words it came with and found it not worth opening, which had not happened. (#127)

## [0.39.0] - 2026-09-18

### Added

- A picture your agent indexed can now be seen where it belongs. On the Knowledge page a fact read out of a screenshot shows the screenshot itself, sized to the page and opening full size when you click it, with the thread and channel it came from; a file that is not a picture is a link to save. On your agent's Dreams tab each source says what became of the files it carried — how many wait for a decision, how many it decided against opening, and how many it opened and read — and you can see the list of what it passed over with the reason it gave for each. (#126)

## [0.38.0] - 2026-09-18

### Added

- A file that came with a message can arrive with its text already. Where your script does not say what a file says, your own machine reads it with what you already have installed — a PDF, a spreadsheet, an office document or a plain text file — so it is searchable the night it is read and costs nothing. Pictures, video and sound still go up as bytes for a later night to look at. (#125)

## [0.37.0] - 2026-09-18

### Added

- The nightly run now reads the pictures that came with your chat and your notes. It looks first at what it can see for nothing — the file's name, its size, the channel and thread, and the message it arrived with — and decides which are worth opening, because describing a picture costs money and most of them are avatars and logos. What it chooses is sent to a model, and what the model reads out of it, the error on the screen, the identifier, the timestamp, becomes the file's text, searchable and quotable like anything else. What it decides against keeps its bytes and carries the reason in plain words, so you can see what was passed over and why. A source's page now says how many files are waiting for a decision, how many it decided against, and how many it opened and read. (#123)

## [0.36.0] - 2026-09-18

### Added

- A source your agent reads can now say what its records came with. A picture pasted into a thread, or a file sent with a message, becomes something your agent keeps: the bytes go to your object store, the same file shared four times is kept once, and the thread it came from is kept with it. Nothing opens a picture yet, and the source's page tells you how many are waiting for something that can. Files above the limit are named there as passed over rather than stored. The limit is `agent.limits.maxScannedAttachmentBytes`, twenty-five megabytes to begin with, and one source can be given its own. (#122)

## [0.35.1] - 2026-09-18

### Fixed

- Your agent can answer questions about a busy page again. When it recalled a page with many things written on it, it showed the five oldest, whatever you had asked about, so it would pull up the right project and then not know the one detail you wanted. It now shows the sentences that match your question, and a long one no longer crowds out the better answers behind it. (#119)
- Something your agent has been told is wrong, or has replaced with a newer statement, is no longer quoted back to you as though the page still said it. (#119)

## [0.35.0] - 2026-09-18

### Added

- A source your agent reads can now read the files you already have, instead of a copy of them. Put an executable named `records` in the folder: asked with no argument it names the files it can produce, and asked for one of those names it prints that file's records. Your agent writes one of these for you when you point it at an archive that is already on your computer, where before it would convert the whole archive into a second copy and leave you to keep the two in step. A folder that already holds records keeps working, and so does a `refresh` script, which is still the right thing when the records have to be fetched from a service rather than read off a disk. (#117)

### Fixed

- Your agent no longer stops reading while it is indexing something large. A pass over a big source could take longer than the server was willing to wait, so it was started a second time beside the first, and between them the two copies used up the workers the nightly reading needed. It now gets the time it actually takes. (#118)

## [0.34.1] - 2026-09-18

### Fixed

- A page the night proposed at the root of the graph, beside People and
  Projects, is filed under the folder its kind belongs to instead. One had
  been made at a bare one-word path, where nothing listed it and
  the dashboard could neither move nor merge it. (#116)

## [0.34.0] - 2026-09-18

### Added

- And the dashboard can search it too, not just what your agent made of it.
  Beside the lookup on the Knowledge page, "Search what it read" asks the
  same question the command line asks: some words, and a source to narrow
  it to if you want one. Back come the passages themselves, each under the
  document it came from, with that document's title, who wrote it and when.
  Read opens that document in the dialog at its first line, "Read on" adds
  the next stretch of it, and the way back to the results sits beside it.
  An identifier pasted out of a log is looked up exactly here as well, and
  whatever defines it is listed above the passages. (#115)

## [0.33.0] - 2026-09-18

### Added

- The task list in the agent's drawer is yours to work on too. Each item is a
  box you tick — and untick, if you ticked it too soon — there is a line at
  the foot of the list to put something new on it, and each item can be taken
  off again, with nothing asked first, because it is one line somebody typed.
  Your agent writes that list while it works through something in several
  steps and reads it back every round, so a tick of yours is there the next
  time it looks, and a tick of its own arrives in the drawer without
  disturbing what you are doing. The list under a run is still only a record
  of what happened: a run is over by the time you read it. (#114)

## [0.32.0] - 2026-09-18

### Added

- What your agent has read is yours to search. `teanode agent knowledge search
  "the migration that failed"` finds passages in everything a source indexed —
  your code, your chat, your notes — and prints each under the document it came
  from, with the identifier that reads that document back. An identifier out of
  a log is looked up exactly, so pasting `ComputeShippingQuote` in answers
  with the file and the line that defines it. `--source` narrows it to one
  source, `--first` says how many, `--json` prints the rows with their scores.
  Until now the only thing that could look through your own documents was your
  agent, which meant asking it and paying for the turn. (#113)
- `teanode agent knowledge read <document-id>` reads one of those documents,
  from wherever you like: `--from` is where in the text to start and `--first`
  how much to print, and a read that does not reach the end prints the command
  that carries on from where it stopped. (#113)
- Both are the same search the agent's own knowledge tool runs, through the new
  `SearchAgentDocuments` and `ReadAgentDocument` queries, so what you find and
  what it finds cannot drift apart. Where the server has an embedding model
  configured, your search is ranked by meaning as well as by words, exactly as
  the agent's is; where it has none, the answer says it found what it found by
  words alone. (#113)

## [0.31.0] - 2026-09-18

### Added

- A place your agent reads can be changed from the dashboard, rather than
  removed and added again. Edit, on the source's row, opens the same form you
  added it with, already filled in: what it is called, where on the computer
  it is, where in its pages what it finds is filed, how often it is read,
  and — for your own sent mail — which mailbox. What sort of place it is and
  which computer it is on are shown but fixed, because everything already
  read came from there. A box you empty keeps what it says rather than
  clearing it. (#112)
- The Knowledge page can tell you what a question would carry. "What would it
  recall?", beside the search, takes a question the way you would put it to
  your agent and lists the pages that turn would be handed, with the facts
  from each and a link to every page. It says nothing to a model and marks
  nothing as used, so you can keep asking while you correct a page — and it
  is how to see why something plainly written down is never read. (#112)

## [0.30.0] - 2026-09-18

### Added

- A source your agent reads can be changed where it stands. `teanode agent
  knowledge set work --cron "0 4 * * *" --under projects` renames it, moves the
  directory it reads, files what it finds somewhere else in the graph, changes
  the format or the mailbox, or reads it at another hour — and leaves alone
  everything you did not mention, so correcting the hour cannot quietly reset
  where its pages go. Until now the only way to change any of that was to
  remove the source and add it again, which forgets every document it ever
  read and charges you the first pass a second time. (#111)
- You can ask what a question would carry into a turn before asking it.
  `teanode agent memory recall "when does the portal ship?"` prints the pages
  your agent's memory would open for that question and the facts on each,
  numbered as the page numbers them — the same recall a real turn does, so it
  answers "why did it not know that?" without asking it again. Nothing is said
  to a model, and nothing is marked as used, so the same graph answers the same
  twice and asking changes nothing. `--json` prints it for a script. (#111)
- The task list your agent keeps in a conversation is yours to change too.
  `teanode agent conversation todo list <conversation-id>` shows it with each
  item's id; `todo add`, `todo done`, `todo reopen` and `todo remove` put one
  on, tick one off, open it again, or take it away, and each prints the list as
  it stands afterwards. The agent writes that list as it works through
  something in several steps and reads it back every round, so an item you had
  already done yourself used to sit there open with no way to say so. (#111)

## [0.29.0] - 2026-09-18

### Added

- A conversation can be put away from the command line, the way the drawer
  does it: `teanode agent conversation archive` and `unarchive`, with
  `conversation list --archived` to see what is in the archive. (#107)
- `teanode agent conversation show` pages back through a long conversation
  with `--offset`, and prints the agent's task list under the messages with
  the done ones ticked. (#107)
- `teanode agent run list` narrows to some kinds of run with `--kind`, given
  once per kind or comma-separated, and to what they were about with
  `--query`. (#107)
- `teanode agent run stop` stops a run where it is, for the one that is off
  doing something you no longer want. What it has already done stands. (#107)
- A schedule can be changed instead of removed and written again:
  `teanode agent schedule set` takes a name, a cron line, a prompt and where
  the answer goes, and only what you give changes. `schedule enable` and
  `schedule disable` turn one on and off without losing it. (#107)
- `teanode agent memory page --alias` settles the other names a page is known
  by, so that the words you actually use find it. (#107)
- Ask your agent to stop reading one of your sources and it pauses it now,
  instead of removing it. Pausing keeps every document and passage it found
  and picks up where it left off when you ask it to start again; removing is
  still there for somewhere you are done with, and still forgets everything.
  This is what the dashboard and `teanode agent knowledge pause` have always
  done, and now the agent does it too. (#108)
- Your agent can say where in your pages a new source is filed, and which
  mailbox to read your sent mail from, when it adds one for you — the two
  things `--under` and `--mailbox` have always given the command line. A
  mailbox you have not given it is refused. (#108)
- Asked to correct something it knows, your agent rewrites that one sentence
  where it stands rather than writing a second one beside it. The fact keeps
  its number, so anything that cited it still points at it, along with the
  words it was first learned from and the day it learned them. (#108)
- Your agent can read a page's history — every change to it, who made it, and
  what the page used to say — which is what it needs to answer "where did that
  come from?" instead of guessing. The dashboard and `teanode agent memory
  history` already showed it. (#108)
- The Knowledge page can now do three things only the command line could. A
  page can be merged into another one, which folds its facts, its links and
  the pages under it into the page you name and asks you to confirm before it
  does, since the page it merges away is gone afterwards. A single fact can be
  moved to another page from its own row, keeping its words and where they came
  from. And a page's other names — what else you call it, which is how your
  agent finds it under a name that is not its heading — can be read on the page
  and edited beside its name. (#109)
- The fact editor says which runs read the fact: sorting, replies, research
  and summaries, each a box to tick. Your agent always reads it when you are
  talking to it; these are the runs that happen without you. (#109)
- Adding a place for your agent to read, on the Agent page, now asks the same
  things the command line does: where in its pages what it finds is filed, how
  often to read it, and — for your own sent mail — which mailbox to read.
  Leave the first two empty and nothing changes: it files what it finds where
  it thinks it belongs and reads the place once a night. (#110)
- A dream that marked documents read without reading them can be put right
  from the dashboard. Re-read, beside Dream now, asks how far back to go and
  says how many documents are waiting to be read again. (#110)
- A new conversation in the agent drawer can be given what it is for before
  you say anything, so its first turn already works toward it. The same field
  as the goal you set on a conversation afterwards. (#110)
- Conversations you are done with can be archived from the drawer instead of
  deleted. They leave the list, keep everything in them, and are under
  Archived at the foot of the picker, where they can be put back. (#110)

### Fixed

- A night's reading no longer skips a batch of documents the model's window
  could not hold. The batch is read as two halves instead, down to a single
  document that still does not fit, which is the one thing skipped. (#105)
- Editing a fact in the dashboard no longer narrows who reads it. Correcting
  the wording of a fact addressed to the sorting run left it addressed to the
  conversation alone, with nothing on the page to say so. An edit that says
  nothing about the audiences now keeps the ones the fact has. (#109)

## [0.28.2] - 2026-09-18

### Fixed

- A message whose text part carried a byte that is not UTF-8 was refused at
  the SMTP door, because PostgreSQL would not index its search document. What
  search runs over is now the readable text, and the message is kept. (#104)

## [0.28.1] - 2026-09-18

### Fixed

- A checkout whose description the model answered with nothing was asked to describe it again on every page of the pass. It is asked once per head now. (#103)

## [0.28.0] - 2026-09-18

### Added

- Your agent keeps what it knows as pages rather than as a list. A page is a
  person, a project, a place, a thing or a stretch of time; it lives at a path
  like `people/alice-chen`, and each fact on it is numbered, carries the words
  it came from, and can be cited as `people/alice-chen#3`. Pages are joined by
  links that say how — who works on what, who knows whom — and the dashboard's
  Knowledge page, under Settings, is where you read and correct all of it: the
  folders, the pages in one, and the page itself, side by side where there is
  room and one at a time where there is not, with the breadcrumb as the way
  back. Each page's Connections is a drawing of what it is linked to that you
  walk by clicking, and each page's URL is its path,
  `/settings/knowledge/work/portal`. `teanode agent dream now` runs the
  night at the next tick instead of waiting for its turn, and `agent dream
  log` says what it did. Everything the agent's memory tool can do, you can
  do too, from the dashboard and the command line: move a page, link two
  pages and unlink them, pause and resume a source, run the night now.

- It writes what it learns without being asked. A job runs after a conversation
  goes quiet and files what the conversation taught, so what you told it on
  Tuesday is there on Wednesday. Before this the model had to decide to write
  during a turn, and given a task and a memory tool it did the task. A
  conversation with more in it than one run can read is read oldest first,
  sixty messages at a time, over as many runs as it takes, so a long thread
  you left running has nothing in it quietly skipped.

- You can point it at what you already have: a checkout on one of your
  computers, a chat archive, your notes. It reads them on the machine they are
  on — the walking, the sniffing and the refusing all happen there, so a secret
  never crosses the socket — and files what it finds. Every directory is read
  alike; what refuses a file is the secret filter, which goes by what a file is
  called and what is in it rather than by the name of the folder above it, and
  the source's page says how many files it turned away.

- It tidies overnight, in its own hours, which you can now set. It reads what
  arrived, writes up the month, rewrites the pages that changed, strengthens the
  links between pages you used together, lets what nothing has wanted sink out
  of the way, and walks the graph looking for connections nobody wrote down.
  Then it asks itself the questions you are likely to ask tomorrow and writes
  down the ones it could not answer. It never deletes anything: a line it
  decides repeats another goes dormant behind that one instead, and the page
  lists what was folded under its facts, greyed, each saying which number
  absorbed it. A correction is not a repetition — where one of two sentences
  says "no longer" or "never" and the other does not, both are kept and the
  page states the later one. Only your own "forget this" removes a row, and
  what it removes is written into the page's history first. A connection it
  worked out for itself overnight is kept apart from one you stated: it is
  drawn as a dashed line marked "proposed" in the drawings, and the agent
  says "perhaps" about it rather than stating it. Making the same link
  yourself is what confirms it; unlinking it is what drops it. Connections
  earlier nights guessed are found on upgrade, from what was written down at
  the time, and marked as guesses too — except where you have since made the
  same link yourself, or where nothing says where the link came from.

- A project's page is an orientation, not a history: where the checkout
  is and on which computer, its remote, what it calls itself, what it is
  written in (languages, not file extensions — one page had said "written
  mostly in gitignore"), its top-level directories, and how much of its
  history is yours. Its opening is what the README says the thing is,
  with the markdown taken off, rather than the README. That is enough for
  the agent to know where to dig with the tools it already has, and it is
  recomputed onto the same numbered facts each pass, so a fact cited in a
  conversation last week still points at the same line.

- `teanode agent knowledge pause` and `resume` stop reading a source and
  start again without forgetting anything it found. Before, the only way
  to stop one was to remove it.

- `teanode contact me <id>` says which contact is you, and `teanode
  contact me` says who it thinks you are. Your agent reads that card's
  addresses as your own, which is how it tells your commits, your
  messages and your mail from anybody else's; the dashboard has had a
  button for it and the command line had nothing. A source that finds
  commits by addresses it cannot place now lists them and points at the
  address book, instead of quietly attributing none of your work to you.

- `teanode agent memory evaluate questions.json` says whether its memory is
  getting better or worse, in numbers. It replays a set of questions through
  the same recall a conversation uses and prints, for each one, whether the
  facts that question needs would have been put in front of the model, with
  totals by kind of question and a non-zero exit when anything missed. It asks
  no model anything and changes nothing, so it costs nothing to run and can be
  run either side of a night to see what the night was worth. The shape of the
  file, and a starter set to replace with questions from your own graph, are in
  `docs/evaluation/`.

- Every change to a page is kept: what changed, who changed it — you, the
  agent, the nightly run, a source being read — and what was there before. It is
  on the page in the dashboard and in `teanode agent memory history <path>`.

- Where the `pgvector` extension is present, searching by meaning uses it. Where
  it is not, everything still works exactly as before. The compose file now uses
  an image that has it.

### Fixed

- Marking a contact as yourself, or binding a person's page to their
  card, failed for any card that came from a phone. The column was sized
  for identifiers this program generates; a CardDAV client brings its own,
  which are longer. The refusal surfaced as an HTTP 500 with nothing in
  the log to say why.

### Changed

- What the agent knows is no longer a flat list of memories. What was in that
  list is moved onto the pages the first time they are touched, and the old
  commands and API queries keep working for one release.

- Recall no longer needs a word of four letters before it will search by
  meaning, so "who is he?" finds something.

## [0.27.2] - 2026-09-15

### Security

- A stranger's message can no longer end the block it is quoted in. The
  automatic mail jobs — sorting, replying, research, extraction, summaries —
  put the message between plain tags and rendered them with a bare join, so a
  body carrying the closing tag ended the block and everything after it arrived
  beside the prompt's own instructions. Sorting runs by itself on delivered
  mail, with nobody present, which made it the one path an unknown sender
  reached without an account. The same neutralisation the agent has always
  applied to what a tool returns is now applied here, in the one place every
  prompt passes through.

- The subscription websocket no longer reads an unbounded message from a
  stranger. It is reached before anybody has said who they are, and it had
  neither a size limit nor a deadline — the upgrade clears the server's own —
  so an anonymous caller could make the server hold as much as it cared to
  send, for as long as it liked, while the same endpoint's ordinary half capped
  a request at a megabyte. Both limits are set now, and the deadline lifts only
  once the caller has said who they are.

- A copy is judged by where it lands, not by what it reads. Writing into a
  shell's startup file or a key file asks first; copying a file over the same
  place did not, because the rule was asked about the source. The shell rule had
  the same gap — `cp`, `install`, `ln` and `tee` went through silently where
  `mv` asked — so both were closed.

- Creating an account or a group can no longer hand out permissions the person
  doing it does not hold. Updating either has been bounded for a while;
  creating them was not, and a group's roles could be changed without the bound
  as well, so the permission to manage accounts was the permission to make an
  administrator. The check now asks what the group would carry, not what it
  carries today.

- Resetting somebody's password now ends their API tokens as well as their
  sessions. A token is checked before the session cookie, never reads the
  password, and can issue another that does not expire — so an administrator
  taking an account back left whoever they were displacing with everything,
  while the page said it had worked.

- A connected server can no longer point this server's sign-in requests at
  addresses inside the operator's own network. Two of the addresses in a
  server's own document were reached without the guard the rest of that code
  applies, and the answer came back in an error message.

- A bounce report settles a delivery once. The return path this server signs is
  handed to every recipient, and it was accepted any number of times: each
  replay rewrote the delivery's outcome from text the sender wrote, or cleared
  it entirely, and posted another message into the sender's mailbox.

- A credential that may send as a domain is now held to that domain in the From
  header as well as the envelope. One restricted to a single address always was.

- A forged authentication verdict can no longer survive by being written with a
  comment or in quotes, and a bounce is held to the same header rules as any
  other message arriving from outside.

- A templated send bounds its request body, as every other endpoint does; the
  drop-list refresh has a deadline and no longer blocks shutdown; and the card
  shown for a settings change now names a command that change would run on the
  server.

## [0.27.1] - 2026-09-15

### Security

- A skill that signs in before it does anything no longer hands the token it
  got back to the model. A tool with several steps answered with all of them,
  so a sign-in step's token went into the request to the model provider, the
  stored conversation and the run shown on the dashboard. A step may now say
  `quiet: true`, which keeps its answer feeding the steps after it and out of
  the tool's; and a selected field with a credential's name is kept back
  whether the step said so or not, so a skill installed before this keeps
  working and stops leaking.

- A skill cannot put a value inside a script. Every part of a command is
  quoted, which stops a value becoming a second command — unless the part it
  lands in is a script handed to `sh -c` or an interpreter's `-e`, where it is
  read as code instead. No skill was written that way; it is refused at parse
  time now, naming the safe form.

### Fixed

- A message accepted from a sender is no longer lost when the object store is
  away. Its row is written before its content, so a failure to store could not
  refuse the message; it was logged once and the message stayed in the mailbox
  with nothing behind it, unreadable for good. Storing is attempted four times
  over a few seconds now, and giving up says plainly what was lost.

## [0.27.0] - 2026-09-15

### Fixed

- Forms space themselves evenly. A column of fields was a plain block, so
  what separated its parts was whatever margin each happened to carry — a
  label 10px, a paragraph 15px, a row of fields or a row of buttons nothing
  at all. The daily brief showed it worst: its Send, Stop and Save sat
  flush against the field above them while the note below had room. There
  is one gap down a form now and the children give up their own margins to
  it, so every form on every page reads the same way down.

- Two rows of fields stacked no longer touch. Inside a form the gap governs
  them; a card that lays rows out directly — the agent's Limits, four rows
  of numbers — had them flush, which read as one dense block.

- A button placed after a form, which is how the preferences page is
  written, no longer sits against the last field.

- The settings pages no longer scroll sideways on a phone. A time field was
  drawn natively there, and a native one sizes itself: it took the width its
  own clock face wanted, would not shrink into the column it was given, and
  carried the page with it. Dates and times are ordinary fields now, on every
  page that has one.

- Rows of controls wrap instead of pushing the page wider than the window.
  A connected server carries four buttons, which came to more than the column
  they sit in has between the phone's width and about a thousand pixels.

- The subscriptions page shows one pane at a time on a phone. It was showing
  the reading side alongside the list, both squeezed, in portrait and
  landscape alike: the rule that separates them measures a frame the page had
  never been given.

- A secret shown once — an app password, an API token, a domain credential —
  has its copy button inside the box with it rather than in the row of
  actions underneath, where it read as a peer of Done.

### Removed

- The mailbox's Agent tab, which showed the same card the Agent page shows
  for every source it has. It showed one, and showed an empty card for a
  mailbox the agent had not been granted yet — the case somebody would open
  it to fix. Everything it did is on the Agent page, and a kept link goes
  there.

## [0.26.0] - 2026-09-15

### Added

- `teanode terminal` attaches the terminal the person is sitting in. Their
  shell runs in it as usual; their agent can read that same screen and type
  into it, with the terminal tool's `attached` action, in a conversation they
  are present in. It is one shell with two people at it — what the agent
  types appears in front of the person as it is typed, and either can take
  over. The prompt says so while one is attached, and tells the agent to say
  what it is about to type before typing it, and never to close it: it is
  theirs.

- A connected server may run on the person's own attached computer.
  `location: computer` on a server declared with a command runs that command
  there, as them, and its standard input and output reach this server through
  a session — the protocol is unchanged; only where the process is. Such a
  server is offered only while that person has a computer attached and never
  to a run with nobody present, and the configuration refuses to mark it
  headless. This reopens a decision: a command on this server is the
  operator's to declare because it runs as this server's own process, and a
  command on the person's own machine is no more than the shell tool they
  already have. The record says why the two are not the same thing.

- The agent can drive a terminal on a computer somebody attached. `terminal`
  opens one and runs a program in it, types, presses keys by name — enter,
  the arrows, ctrl-c, the function keys — reads the screen, waits for it to
  settle, resizes, and closes. It reads **the screen**, not the stream of
  bytes that drew it: what the program is showing at this moment, with the
  cursor's position. A program that redraws — a progress bar, an editor, a
  coding agent — says the same thing a hundred times over in escape
  sequences, and a model handed all of that learns nothing; handed the
  screen as it stands, it learns what a person looking at it would. The
  screen is kept on the computer, so none of the redrawing crosses the
  network and reading it is one request however busy the program has been.
  Opening a terminal asks the person first, on a card; the keys after it do
  not, because the program they said yes to is what the keys go to.

- A computer somebody attached can hold a program open. Everything it did
  before was one request to one answer — a command runs and returns, a file
  is read and that is that — which is all the shell and the filesystem ever
  needed. A program that stays open needs the two things that shape does not
  have: output arriving when the program feels like it, and input written to
  something started earlier. So a session has an identifier of its own, and
  what is said about it arrives unasked and is filed under that name.

  Nothing uses this yet. It is what a terminal the agent can drive and a
  connected server spoken to over its own standard input both need, and it is
  the half that has to exist first.

  What is kept on the server is bounded: the most recent 256KB of a session's
  output that nobody has read, per session, sixteen sessions per computer. A
  program that prints forever must not be a way to fill a server's memory
  from somebody's own machine. A session belongs to the connection that
  opened it — when the person stops the program or the network goes, the
  processes it started are not left running, and anybody reading one is told
  it ended rather than left waiting.

### Changed

## [0.25.0] - 2026-09-15

### Changed

- `storage.directory` is optional when `storage.s3` is enabled, and leaving
  it empty keeps no messages on the server's own disk at all. With both, the
  directory is still the record and the object store a mirror — a write that
  reaches the disk has succeeded whatever the network is doing. With the
  store alone there is no local copy, which is what several instances sharing
  one store want: a directory there holds only the messages the instance that
  handled them wrote, so no instance has all of them, every instance keeps a
  copy of somebody's mail that nothing else needs, and reads fall through to
  the store anyway. The trade is real and worth stating: the store must
  answer for a message to be stored, where a directory keeps working while
  the network does not.

### Removed

- The server no longer keeps a copy of every message it receives. A
  `server.logDirectory` wrote each one to disk as an `.eml` file, for
  debugging, with no retention and no sweep — so where it was set it had been
  accumulating every message, in the clear, outside the spool and outside
  whatever object store the deployment mirrors to, since the day it was
  switched on. `teanode mail download` produces the same file from the spool
  for anything inside the retention window, which is what the setting existed
  for before the command did.

  Worth knowing when upgrading: the setting was readable and writable only in
  the stored configuration, not through `teanode settings` or the dashboard,
  so a deployment could have it on with no way to see that from any supported
  interface. It is ignored now. What it already wrote is left where it is —
  that is somebody's mail, and deleting it is theirs to decide. Look for it
  at the path the setting named.

### Fixed

- Tapping a box on a phone no longer pulls the page in. Safari on iOS zooms
  when the field it is focusing has text under 16px, and it zooms until that
  field fills the width — which is why the ask box appeared to drag the page
  to about its own width, and why it looked like the box's doing. It is the
  type size, not the width, so on a touch screen the text in a field is now
  never under 16px. Nothing changes on a mouse.

- A picture or a clip is the right height with the tool lines hidden. Shown,
  the card sits inside a tool line, which is an ordinary block; hidden, it
  becomes a child of the transcript, which is a flex column — and a flex
  item gives way by default, so the same picture that was the right height a
  line above was squashed into a band.

- The ask box says the agent's name: "Ask Tea …" rather than "Ask your
  agent…", which is what a stranger would call it.

### Added

- The agent can hand a piece of work to a run of its own. Some work is a job
  rather than a question — read these forty messages and say which mention
  the invoice, go through that repository and find where the timeout is set
  — and done in the turn itself it fills the conversation with material that
  mattered for one step and is in the way of every step after it. A subagent
  does that work somewhere else and answers in one message, with its own
  rounds and its own context. It has the tools the turn has, so what it can
  do on somebody's own computer is what they could do themselves; its
  working is kept as a run of its own to be read afterwards; and a card it
  raises is shown in the conversation the person is actually reading, not in
  the run they are not. One deep, and it cannot start another. Operators can
  switch it off with `agent.features.subagents`.

## [0.24.0] - 2026-09-15

### Added

- An operator may name equipment whose certificate is not checked, one host
  at a time, under `agent.skipCertificateCheck`. A camera controller or a
  hub on somebody's own network commonly presents a certificate issued for
  `127.0.0.1` or for a name it is never reached by, and there is no way for
  its owner to fix that — so a skill pointed at their own equipment failed
  at the handshake and could not be made to work at all. What is given up is
  real: for a host on that list this server checks that it is reachable, not
  that it is the machine it claims to be. It is per-host and off by default,
  and the setting says so where it is set.

- A skill may fetch a picture. A step that says `result: image` hands what it
  fetched to the agent as a picture rather than as the answer's text: the
  model is shown it, and the person is handed the same picture in the
  conversation, under the tool line. So a camera skill can answer "is the car
  on the drive" by looking. Until now such a step read a JPEG as if it were
  text, which put a few hundred thousand characters of nothing where the
  model reads; a step that asks for a picture and is sent something else, or
  more of one than it reads, is refused rather than passed on in half.

- A skill may fetch a file. `result: file` is the same for bytes nothing here
  can read — a clip, a document, an archive: the person is handed it in the
  conversation, where a video plays and anything else downloads, and the
  answer carries the attachment's id. That id is the point of it. It is what
  `filesystem put` takes, so a clip a skill downloaded can be written onto
  the person's own computer and worked on by whatever is installed there —
  fetch the footage, cut a frame out of it with ffmpeg, look at the frame.

- A skill may send braces of its own. `{{{{` and `}}}}` pass through as a
  single pair, the way a doubled brace does in a format string. Without it a
  skill could not talk to anything whose payload is itself written in braces
  — a Home Assistant template, a dashboard's query, a webhook's body — since
  the file would be refused for naming values the server had never heard of.
  A skill file carrying a zero byte is now refused, because that is what the
  escape hides behind on its way through.

- A skill may sign in. The steps of one run now share their cookies, so a
  step that posts a name and a password is followed by steps that are signed
  in. Plenty of equipment offers nothing else: a session at one address, and
  everything else answered only to it. The cookies belong to the one run, and
  each goes back only to the host that set it, so a session never outlives
  the call that opened it nor travels to another address.

### Fixed

- A long conversation title no longer squeezes the marks either side of it in
  the agent's drawer. The title is the one thing in that row that may give
  way, and it was the one thing that would not: a line that cannot wrap has
  the width of the whole title as its smallest size, so the row overflowed
  and the only items left to shrink were the two 14px icons. That is why the
  spark beside a conversation's name came back to its right size when the
  conversation was reopened — it reopened with a shorter title.

- The message's details are one list again, with no gap in the middle. The
  agent's reading was given a little air above it to mark where the headers
  stop, and that air read as the list having come apart, which is the thing
  merging the two panels was meant to stop. Both halves answer the same
  question about the same message, so they are spaced as what they are.

## [0.23.2] - 2026-09-14

### Changed

- What the agent worked out about a message is part of its details rather
  than a second panel under them. Both answer the same question — what this
  server knows about this message — and two lists of the same shape, one
  above the other, read as one list that has gone wrong. One menu item now,
  and one list: who it is from, when it arrived, what the checks said, then
  the category, the priority and the rest.

### Fixed

- A message's details line up on the text rather than on the box. A label and
  its value were each put at the top of their own cell, which is the same
  thing only while both hold the same height of line — so a value containing
  anything taller, such as a link that a phone draws with a button's metrics,
  had its words sitting below the label beside it while the cells themselves
  measured identical. That is why it looked right on a desktop and wrong on a
  phone. They align on the first baseline now, whatever the value holds.

## [0.23.1] - 2026-09-14

### Fixed

- A listener that fails at startup says why. The server stops when one of its
  listeners does — which is right — but the reason was logged at debug, so
  what an operator saw at the level they actually run at was "shutting down:
  imaps listener stopped" a few milliseconds after "teanode is running", with
  no cause given and the only warning on screen about something else
  entirely. An imaps port with no certificate now refuses by name and says
  the three ways out of it: set a certificate, turn on ACME, or take the port
  out of the configuration. It is also checked before anything is opened,
  rather than after the server has set itself up.

## [0.23.0] - 2026-09-14

### Added

- Why a message was sorted the way it was, in its menu beside the headers.
  The category and the priority are what your rules act on, so a message in
  the wrong folder is usually a category you disagree with — and there was
  nowhere to see that it had one. It shows what the agent decided, how it read
  the message, what it thinks you are being asked to do, anything a research
  run looked up, and which model decided; where the run was kept, one press
  opens the whole of it.

### Fixed

- A long subject on the bar no longer squeezes the menu button beside it. A
  square with a width and nothing said about shrinking is still something
  flexbox may shrink, so a breadcrumb too long for a phone's bar pushed the
  hamburger out of square and moved the lines inside it.

## [0.22.2] - 2026-09-14

### Fixed

- **Mail programs can sign in on port 993 again.** Since 0.21.3 the
  implicit-TLS listener answered a finished TLS session by advertising
  STARTTLS and LOGINDISABLED, and refused every sign-in with "TLS is required
  to authenticate" — so a mail program set up for 993 stopped working on
  upgrade, while the same account on 143 with STARTTLS was fine. The
  connection ceiling added in 0.21.3 wrapped each accepted connection, and the
  IMAP library decides whether a connection is encrypted by looking at what
  type it is; a wrapper around a TLS connection is not one. The ceiling now
  goes on underneath the encryption, so what the library sees is the TLS
  connection it is looking for.

- Nothing is offered from junk. A scam's signature is the most carefully
  written part of it — a name, a title, a telephone number — so it is exactly
  what the agent finds when it reads a message for what it carries, and you
  were being asked whether to keep the sender of a message sitting in your
  Junk folder. Two different things say a message is unwanted and both are
  checked now: what the sorting called it, and where the filter put it. The
  invoice scam that prompted this was sorted as ordinary work and was in Junk
  the whole time. Offers already written are not shown from Junk or Trash
  either, so one that was made before a message was moved there goes quiet.

- The name the agent found is in the box it offers to save. A contact whose
  name it had read came up with an empty name field — the card fell back to
  the name only when the summary was missing, and an empty summary is not a
  missing one.

- Room around the pieces of that card. The heading, the fields, the addresses
  found, the line they were read from and the two buttons had nothing between
  them but a label's own margin, which on a phone read as one block of text
  with boxes in it.

## [0.22.1] - 2026-09-14

### Fixed

- A Windows path in a message your agent read comes back with its backslashes.
  When a model answers with JSON that has to be repaired before it can be read
  — quotes of the wrong kind, a trailing comma, an answer cut off — the repair
  was eating the backslashes in `C:\Users\you\plan.pdf`, so a path the agent
  had found turned into `C:Usersyouplan.pdf` and pointed at nothing. An answer
  carrying a number written `-012` was unreadable altogether and the whole run
  was thrown away.

- Security and maintenance updates to what this server is built from: the
  cryptography and networking libraries, the passkey library, the AWS SDK used
  for off-box copies, and the dashboard's own framework.

## [0.22.0] - 2026-09-14

### Added

- A brief each morning, from one switch: what the day holds, what arrived
  overnight that wants an answer, what is being held. It is sent to you as
  mail, and it writes an ordinary schedule called "Daily brief" -- so it is in
  the Schedules card afterwards, where you can change what it asks for or when
  it comes. `teanode agent brief on --at 07:30` is the same switch.

- An appointment in the words of a message, or somebody's details in a
  signature, is offered above the message: the fields filled in, the line they
  came from quoted underneath, and a button. Until now only an invitation that
  arrived as a calendar attachment was ever read, and most appointments are
  not those -- they are "shall we say Thursday at four". Nothing is written
  into your calendar or your address book until you press it.

- Your agent can write a styled message. `mail_draft` took plain text and
  nothing else, so asked for something with a heading or a table it said it
  could not -- while the composer beside it could. It takes an HTML body now,
  sent alongside the plain one so a reader without HTML still gets the words,
  and it can put pictures in that body: a file of the conversation, named in
  `images` and referred to as `<img src="cid:chart.png">`, travels with the
  message rather than arriving as an attachment with a broken image where it
  should be. Plain text stays the default; styling is for when you ask.

  Every message this server sends now has its stylesheet moved into the
  elements on the way out -- what you wrote in the composer, what your agent
  drafted, what a template rendered. A `<style>` block is ignored or stripped
  by enough mail clients that a message styled only by one arrives unstyled,
  so writing an ordinary document is now enough.

- Your agent can put a file on your computer. It could hand you one *off* your
  computer, and could look at a picture you uploaded, but a PDF or a
  spreadsheet you gave it was a dead end: nothing here reads those. Now
  `filesystem put` sends it across -- the bytes go from the server to your
  machine without passing through the model -- so the agent can drop it under
  your home directory and use `shell` and your own programs on it, then hand
  the result back. It asks first, as every write to your computer does.

  Restart `teanode computer` on any machine that is attached: a program
  started before this release does not know `put` and says so.

### Added

- Keep a sender from the message you are reading: **Save sender to contacts**
  in a message's menu, which opens a form with the name and address filled in
  from the message for you to correct before anything is written. The address
  book is the only list of people now, and nothing arrives in it by itself, so
  this is the way somebody gets into it. If that address is already a contact
  the form says so and updates that one, rather than giving you two of the
  same person.

- Your agent can read what a setting means, not only what it is set to.
  `settings describe` answers with the fields of a section, the type each
  takes and the documentation the configuration itself carries — the same
  words `docs/configuration.md` is checked against, rather than a second copy
  written into a prompt. It had the values and no names, so changing a
  setting meant guessing a field, and a guessed field is refused at best.

- Equipment on your own network can be reached by a skill. The address guard
  refuses anything private, which is right for a link out of a message and
  wrong for a skill pointed at a controller on your own LAN — and it is why a
  UniFi Protect skill answered that it could not reach `192.168.255.254`.
  `agent.allowPrivateAddresses` is the list of what may be reached: an
  address, a range or a name, edited under Settings → Agent. It widens the
  guard for a skill reaching the endpoint it declares and for the headless
  browser, and for nothing else: the remote image proxy, the one-click
  unsubscribe and `web_fetch` still refuse, because an agent that has just
  read a stranger's message is what the guard is for. The browser's own
  `browser.allowPrivateAddresses` is folded into it and still honoured.

### Fixed

- A message you send to yourself is one message again. It is filed twice — a
  copy in Sent, a copy in the Inbox — and the test for "is this a conversation
  worth summarizing" counted the copies, so the one kind of single message that
  got a summary of itself was a note to yourself. The count is by message now,
  and it is applied before the summary is shown rather than only before one is
  asked for, so a summary already written for such a thread stops appearing.

- The conversation summary's arrow is the chevron every other disclosure on
  the dashboard uses, and it turns over rather than being swapped for a
  different glyph — a glyph replaced at the moment of the press reads as a
  flicker rather than as a movement.

- Saving a sender who is already a contact no longer takes away what that
  contact had. Their other addresses were replaced by the one the message came
  from, and an organization and a note the form had not been told about were
  cleared, because an empty box means "clear this". The form now opens on what
  is kept, and the address joins the list rather than replacing it.

- The mailbox measures itself rather than the window. Two panes side by side
  need room, and how much room there is depends on the rail beside them — so
  with the rail open on an 862px window the rule that drops to one pane was
  asking the window, finding 862, and leaving the message 220 pixels to be
  read in: enough for the header table to break one character to a line,
  "Aval on Tren ding". It now asks the only width that decides anything.

- A tool line no longer turns up in the wrong conversation. Switching
  conversations in the drawer stops listening to the one you left, but a
  websocket that has been closed still delivers whatever the browser had
  already taken off it, so the last line of the conversation you left could
  land at the top of the one you opened — and, worse, a reconnection could
  read the old transcript over the new one. Events now stop at the door of a
  subscription that has been torn down.

- A draft keeps its name when it is saved again. Saving a draft writes a new
  message and removes the old one — that is what editing a stored message
  means — so the identifier your agent was holding stopped naming anything
  the moment you opened the draft in the composer and it saved itself. You
  would approve "send this draft" and the send would fail on a draft that was
  no longer there. A draft now carries a key that survives every save, and
  that is what the agent holds.

- The message you are writing is shown on white, in both themes. It is what
  the person reading it will see — the reader shows a message that way, and
  so does nearly every mail client — and showing it on the dashboard's dark
  ground was not a theme but a wrong picture of what you were sending: an
  HTML message paints only the backgrounds it sets, so it came out in bands,
  and any text without a colour of its own inherited the dashboard's near-
  white and vanished against the message's own pale panels. Hovering made it
  worse: the dashboard's table rule painted the rows of a table-built message
  as though they were rows of a data table, so bands of the message went dark
  under the pointer. The plain text tab stays in your theme, which is what
  its recipient gets too.

- Every confirmation card says what it is about to do, in words. Sending asked
  you to approve `Send the draft {"draft_id":"01m2ep00bed1yyxq763yn865wq"}`,
  and thirty of the forty-seven things that can stop and ask had no sentence
  at all, so they showed you the call. They read as decisions now — "Delete a
  message for good, which cannot be undone", "Set what the role Member may
  do: mail:read, mail:send", "Ask to be taken off weekly.news.example.com" —
  and where the call names something by identifier the card looks up what it
  is, so removing an event names the event. Server settings show which fields
  are being set and never their values, which is where a secret would have
  been. A card drawn for a call with nothing in it used to be able to take the
  run down with it.

### Removed

- A mailbox no longer keeps a list of every address that has ever written to
  it. Your address book is the only list of people, and the four things that
  read the old one read it instead: the compose page completes from it, the
  "sender is known" rule condition means somebody you keep rather than
  somebody who has written twice, the agent has one contact tool rather than
  two, and the Contacts page is the address book alone.

  **Rules with a "sender is known" condition change meaning.** A sender who
  had written before was known; now a sender in your address book is. If you
  have such a rule, keep the people it is about — the same page — or change
  the rule.

  Gone with it: the out-of-office reply's rule of answering each sender at
  most once a week, which was the only thing that needed a row per address.
  What stops an away message talking to another away message for ever is the
  fifty-an-hour cap, and always was. `teanode mailbox contact` and the
  agent's `auto-reply.quiet` setting are gone too.

### Changed

- The out-of-office reply can be kept to people at your own domains: one
  switch on the Auto-reply tab, `teanode mailbox autoreply set
  --same-domain-only`. An away message is written for the people you work
  with; sent to everybody, it tells whoever writes in that you are gone and
  when you are back.

- A calendar and an address book are things you give your agent, the way a
  mailbox is: a switch each on the agent's page, and `teanode agent source
  allow calendar` from a terminal. Until you do, it cannot read them and says
  so. **They start switched off, including the ones you already have** — an
  agent that could read your diary yesterday cannot today until you say so,
  which is the direction a default like this should be wrong in.

- Sorting a message and drafting an answer to it can look things up, and take
  more than one turn to do it. Both were a single call at a single prompt: the
  sorting run could not tell whether a sender had ever written before, and the
  draft that said "Thursday works" had not looked at Thursday. Each is a run of
  the conversation loop now, read-only, with a short set of tools and a cap on
  its turns -- three for sorting, six for drafting, both settable. A model that
  will not end with the object the prompt asks for still gets its mail sorted:
  the single call is still there, behind it.

- The agent's tool catalog is one tool per thing rather than one per verb:
  `domain`, `alias`, `credential`, `queue`, `rule`, `user`, `calendar`,
  `mail_audit`, `account` and `settings` each take the action as their first
  argument. Eighty-four names became fifty-four without losing anything the
  agent could do. The catalog is what a model reads before it decides
  anything, and seventeen names for the operator's domains was seventeen
  paragraphs spent on grammar.

  The tool policy pages -- the operator's and your own "always ask me" --
  show what each line covers: `domain` with `list get add update remove dns`
  beside it, and the tool's own sentence rather than every action's. Every
  tool that takes an action says so, not only the merged ones -- `mail_act`
  and `folder_manage` were written that way from the start and showed
  nothing. A policy
  written before the merge still means what it meant, and is rewritten into
  the new names the next time it is saved, so what the page shows and what
  the server enforces are the same list.

  Each action keeps its own risk and its own permission: reading a diary is
  still a read, taking an appointment out of it still asks first, and somebody
  who may list groups but not change them is refused the half they may not
  do. A tool policy written before this -- `agent.tools.disabled` or
  `confirm`, or a person's own "always ask me" list -- still means something:
  a name that was a verb now reaches the tool that verb became, which is
  broader than it was and never narrower.

## [0.21.5] - 2026-09-13

### Changed

- The dashboard arrives in pieces rather than all at once. What a session
  needs to start is half of what it was: the libraries are a file of their own
  and survive an upgrade in the browser's cache, a page nobody has opened is
  fetched when they open it, and a catalogue is the one language being read
  rather than all three. The first download is 619 KB where it was 1.13 MB.

## [0.21.4] - 2026-09-13

### Changed

- On a phone the trail at the top of the mailbox says where you are and gets
  you back. A message opened in a folder now reads "Inbox > the subject", with
  the folder a link back to the list you came from — and to the search you had
  narrowed it to, which the way back carries with it. Before, the message had
  no name in the trail and the folder no link, so on a screen where the
  message takes the place of the list there was nothing to return to.

- A folder no longer names itself twice. "Mailbox > Inbox" was one place with
  two words for it, the first of them a link to the second; the folder is now
  the top of the trail. Neither does the composer: "Reply" alone rather than
  "Compose > Reply".

- The page you are on is not a link to itself. Every top-level page on a phone
  was a single crumb pointing at the page it was already on.

- A subject too long for the phone's bar ends in an ellipsis rather than being
  cut off mid-word with nothing to say there was more of it.

## [0.21.3] - 2026-09-13

### Fixed

- An invitation that arrives as mail is read whether or not it was encoded on
  the way here, which nearly all of them are: a base64 invitation was handed
  to the reader as base64, read as no calendar at all, and silently was not an
  invitation. And an invitation from somebody with a mailbox on this server is
  one: it never leaves the server, so nothing checked where it came from, and
  asking only that question ignored every meeting called by a colleague.

### Changed

- The headless browser reaches the web through this server, which is now the
  only thing that looks a name up for it. The check used to resolve the name
  here and then let the browser resolve it again, which is a window a name can
  answer differently in -- publicly the first time and "this machine" the
  second.

- An attachment shown in the reader is shown with nothing behind it: no
  origin, nothing loaded, nothing run. It matters most for a PDF, which is a
  format with a scripting engine in it and was being opened on the dashboard's
  own origin.

- A page on another site cannot open the dashboard's websocket with your
  session. What stood there compared a header against a cookie nothing sets,
  so it compared nothing with nothing and passed.

- An agent that cannot reach a connected server says so instead of stopping
  the server. Every one of the agent's own background tasks now recovers from
  a failure the way the rest of this program does, so one bad answer from
  somewhere else costs that turn rather than every connection and delivery in
  flight.

- "teanode-server config env" generates the database password rather than
  writing the one this repository publishes. An existing deployment keeps the
  password it has; docs/reference/deployment.md says how to change it.

- The workflows that build and publish a release name every action they run by
  its exact commit, so a tag moving elsewhere cannot change what runs with a
  token that can publish.

- A page on another site cannot make your browser run a dashboard action by
  posting a form at it.

- The agent asks before a command on your computer fetches from the network,
  which it already did for commands that reach another machine by other means.

- The debugging listener, which answers anybody, refuses to start on an
  address other than this machine's own.

- A browser that reaches this server through a proxy is told to keep using
  HTTPS, which it was not being told when the proxy ended the encryption.

- Identifiers are drawn from the system's cryptographic randomness.

- Nobody can hand out a permission they do not hold themselves. Changing who
  is in a group, moving an account between groups, setting somebody else's
  password and writing a permission into a role are all bounded by what the
  person doing it may do -- so the permission to manage accounts is no longer
  a way to become an administrator by joining the group that already is one.

- A new app password carries a short tag saying which password it is, so
  signing in is one check instead of one per device on the mailbox. The
  username is unchanged -- still your address -- and passwords made before
  this keep working.

- A wrong app password costs this server what it costs, and no more. A refused
  sign-in tries every app password on the mailbox, so a mailbox with twenty
  devices was twenty times as expensive to guess at as an empty one; and the
  password a device used last time is tried first, so signing in normally
  costs one check rather than twenty.

- The IMAP listeners serve only so many connections at once, as the mail
  listeners already did.

- Sending an invitation, calling a meeting off, and answering one all need
  permission to send mail, which every other way of sending already needed.

- A connected server can no longer point this server at an address of its
  choosing while it is being set up, and a person's credentials are only sent
  to an endpoint reached over HTTPS.

- An address book and a calendar are bounded by what they hold as well as by
  how many things are in them. A listing is read whole, so ten thousand
  one-megabyte cards was a way to exhaust the server's memory.

- A calendar part in a message is read only once the message has proved where
  it came from, and a file naming hundreds of unknown time zones is read in a
  fraction of the time it used to take.

## [0.21.2] - 2026-09-13

### Changed

- The out-of-office reply is no longer sent to an address nothing vouched
  for. It goes to the envelope sender, which is not what DMARC checks -- so a
  stranger could send from a domain of their own while naming somebody else
  as the envelope sender, and have this server write to that person, from
  your address, signed by your domain, quoting a subject they chose. It was
  also how a stranger read an away message naming you, your dates and your
  deputy.

- One message can no longer carry an unbounded number of compressed DMARC
  reports, which a stranger could use to spend the server's memory.

- A sender who chooses their own name in the TLS handshake can no longer leave
  behind a forged statement about who checked their mail. It named the real
  mail host and travelled with the message to everybody after this server.

- A standing instruction the agent wrote for itself arrives as a note about
  what to do rather than as your own words. It ran with nobody watching and
  with everything the agent can reach, so a message that talked it into
  writing one was a message that wrote your instructions.

- What the agent may do with a tab you have attached is a list of what is
  allowed rather than a list of what is not, and speaking the browser's
  debugging protocol on your own tab asks you first. Four ways past the old
  list reached the whole browser -- one of them wrote a file of its choosing
  to a folder of its choosing.

## [0.21.1] - 2026-09-13

### Changed

- A third security review, over everything built since the last one: the
  agent and its tools, connected servers, skills, the browser and computer
  devices, the address book and the calendar. Forty findings; what is fixed
  and what is open is in `docs/security/security-review.md`.

- The question the agent asks before it acts is asked of what it is about to
  do. A tool call written loosely was judged by the tool's own class rather
  than the call's, so writing it with single quotes turned something that
  should have asked -- a rule that forwards every message to a stranger, an
  invitation to a list of them -- into an ordinary change that asked nobody.

- Handing out a way into the account -- an API token, an app password, a
  sending credential -- or changing who may do what now asks first. None of
  those are destructive and none of them send anything, so they had been
  ordinary changes.

- Text the agent reads from somewhere else cannot end the marking that says
  where it came from. A message carrying the closing mark ended it, and what
  followed was read as instructions.

- A chat app bot answers the person who linked it. It answered whoever spoke
  in the linked chat, which in a group is every member -- including answering
  the questions the agent asks before it does something.

- A message carrying thousands of repeated headers, or thousands of parts, no
  longer costs the server seconds of work or thousands of connections to the
  virus scanner.

- A chat bot's token, a mail program's password and a skill's secret no
  longer reach the log, the database or the model that is being talked to.

## [0.21.0] - 2026-09-13

### Added

- A calendar, and your phone kept in step with it. The calendar page shows a
  month, a week or an agenda, and an event is the iCalendar file itself rather
  than a set of columns -- so an alarm, a conferencing link or a colour your
  phone put on a meeting survives you correcting the title in a browser.

  Your devices synchronize it over CalDAV, signing in the way a mail program
  does: one of your addresses, and the app password you already made for that
  device. The account password is never accepted, and it is HTTPS only. Two
  devices editing the same event at once cannot silently overwrite one
  another, and a device holding a stale copy cannot delete an edit it has
  never seen.

  An event anchored to a time zone keeps its hour when the clocks change, which
  is what "every Monday at ten" means, and a birthday written as a date does
  not move a day for somebody reading it from further west.

- Invitations, in both directions, as mail. A message carrying an invitation
  becomes an event in your calendar with Accept, Maybe and Decline above it;
  pressing one marks your copy and tells whoever asked. Listing people under
  "Invite" on an event you create sends each of them an invitation they can
  answer, tells them when it moves, and tells them if you call it off.

  An invitation is an instruction to write into your calendar, so some are
  refused: one that did not prove where it came from, an older copy of an
  event arriving late, a cancellation from somebody who is not the organizer,
  and an answer from somebody who was never invited.

- Free-busy: a calendar program asking when you are busy gets the times and
  nothing else -- not what any of it is. Something marked transparent, declined
  or cancelled does not make you busy, and neither does an all-day event,
  because a birthday is something to know about rather than an appointment.

- Your agent can read the calendar: what you have on, when you are free, and --
  asking first -- putting something in. `teanode calendar` does the same from a
  terminal: list what is on, show one event with the file as it is stored, add,
  edit, remove, and invite people.

- The calendar page draws a month, a week, five days, a single day, or an
  agenda. The view and the day are in the address, so a link to a week is a link
  to that week.

### Fixed

- Invitations arriving as mail are now checked against the address the message
  came from rather than against what the message says about itself. Before,
  anybody who had been forwarded an invitation could cancel the meeting for
  everybody, rewrite an event you were holding, or mark other guests as not
  coming.

- An invitation from Outlook or Exchange no longer disappears. Those name time
  zones their own way, and an event in one was stored starting in the year one
  and then showed up nowhere -- not your calendar, not free-busy, not your
  phone -- while still being there to fetch.

- A repeating event with no end no longer stops appearing two years on: the
  times it happens are worked out further as they run out.

- A repeat that fires every second no longer takes the server down when it
  arrives by mail.

- `calendar:use` is now what governs the calendar over CalDAV, so taking it
  away from a role takes the phones with it, and an account with a calendar and
  no address book is no longer refused.

- An invitation that does not ask you is no longer put in your calendar, and
  one arriving by mail counts against how much a calendar holds like anything
  else -- so nobody can fill your calendar with text of their choosing.

- An invitation sent on somebody's behalf, by an assistant or a room booking
  system, is accepted again.

- A repeating event too fine to work out over the stretch asked for now says
  so, rather than looking like an event with nothing in it.

- Several excluded dates written on one line are honoured. One such line used
  to make a whole repeating event unreadable, so it appeared nowhere.

- A calendar invitation naming a time zone the way Windows does is only
  reinterpreted when this server's idea of that zone agrees with the
  description in the invitation itself, so a zone whose rules have changed
  cannot quietly move every occurrence.

- A repeating event too fine to work out to the end of the stretch this server
  indexes no longer stops appearing part of the way along. What it reaches is
  what is written down, and it is worked out again as that runs out.

- A calendar or an address book asked for without the slash on the end answers
  with what is in it. It used to answer that it was empty, which a phone reads
  as everything in it having been deleted.

- Two devices writing the same event or the same contact at the same moment can
  no longer lose one another's change.

- A calendar asked "what is on" over a stretch of time too long to answer says
  so, instead of answering about part of it and leaving the rest looking free.

- A calendar asked for to-dos, which this server does not keep, no longer
  answers with every event in the calendar; a search for one event by its
  identifier answers with that one.

- The agent can say that a message is phishing or junk, which are two new
  categories beside the others it sorts into. Phishing is a message that
  pretends to be somebody it is not -- a password notice about your own
  address, sent from a domain that is not yours; junk is mail nobody asked
  for from a sender with no reason to write. A rule does the filing, as with
  every other category: `--when category:matches:^(phishing|junk)$ --move
  Junk --mark-read --stop`. Every mailbox now starts with exactly that rule,
  called "Phishing and junk", and the mailboxes already here have been given
  it -- except any that already had a rule of their own about these
  categories. It does nothing until an agent is sorting that mailbox: nothing
  else sets the category it asks about.

- The agent can write mailbox rules again. Every attempt failed with an error
  about element numbers: a tool calling the API inside the server handed it
  the rules as they were, and the query engine reads an input object only as
  plain data, so it refused all of them.

- Delete sits in the footer of the event dialog beside Cancel and Save, where
  the other buttons that end the dialog are, rather than under the last field.

- The mark on today is a circle whatever the date. A box sized around the
  digits made it an oval for two of them, and on a phone -- where every button
  is given a comfortable height -- it was an oval for all of them.

- Weeks in the calendar start on Sunday. A calendar can be set the other way
  with `teanode calendar set --week-start monday`; the five-day view stays
  Monday to Friday whichever it is, because that is what a working week is.

- Clicking a date in the month view opens that day. Making something on a day
  is the empty space below the date, which is where it already was.

- The line marking the current time no longer draws itself through the date at
  the top of a week or a day.

- An empty agenda says so in the middle of the space rather than in its
  top-left corner, where it read as something that had failed to load.

- The agent can change and remove things in the calendar, not only add them,
  and the agenda it reads now names each event so it can say which one it
  means. Anything that sends mail -- inviting people, or telling the people
  already invited that a meeting has moved or is off -- asks first, and an
  event with guests on it is not touched until it is told to tell them.

- `teanode calendar free` prints the stretches of the working day nothing is
  booked in, which the agent could already work out and the command line
  could not.

- Moving or calling off one occurrence of a repeating event changes that
  occurrence. An invitation naming one week of a weekly meeting used to
  replace the whole series with a single appointment, and a cancellation of
  one week struck out every week there would ever be.

- An invitation carried by a message that failed the spam filter, came through
  a mailing list, or announces itself as bulk is no longer written into a
  calendar.

- Only the organizer of a meeting may change it or call it off. A message
  saying it was sent on their behalf is enough to ask somebody to a new
  meeting and is no longer enough to move one already in the calendar.

- An answer to an invitation that arrives after a later answer -- crossed in
  the post, or a copy of an older message sent again -- no longer undoes the
  later one, and an answer is one of the three the format has.

- Saving an event somebody else called no longer sends an invitation to
  everybody on its guest list from your address, and an event asking more
  people than this server invites at once is refused rather than sent.

- The agent asks before it invites anybody to anything.

- A repeating event that has finished keeps the occurrences that have already
  happened, so looking back at it still shows them.

- A search of a calendar that names two conditions means both of them, finds
  the event wherever it sits in its file, and says so plainly when it is asked
  for a kind of condition this server does not answer.

- A domain's page advises the SRV record that lets a calendar application find
  this server from a mail address alone, beside the one the address book
  already had. Without it a phone given only the domain looks on port 443 and
  finds whatever answers there, which on a server reached at a port of its own
  is something else entirely.

- A whole-day event in the dashboard ends on the day it ends on. It used to
  show the day after, and asking for the fourteenth to the fifteenth made a
  one-day event. On the command line `--ends` is the last day it is on.


- A domain's link host may now name the port it is reached on --
  `mail.example.com:10443` -- for a deployment answering HTTPS somewhere other
  than the usual port. The addresses this server writes into mail, such as the
  pictures in a template, are built from it, and without the port they pointed
  at a port nothing was listening on. The port belongs to the name rather than
  to what this server binds: the same server may be reached under one name
  directly and under another through something that forwards 443, and only the
  name knows which.

## [0.20.1] - 2026-09-12

### Fixed

- A chart the agent draws with a subtitle no longer writes it through the
  topmost axis label. The theme left room above the plot for a title and a
  legend on one line; a subtitle goes on a second and had nowhere to be.
  (#76)

## [0.20.0] - 2026-09-12

### Added

- An address book, and your phone kept in step with it. The contacts page
  gains the people you keep, above the addresses the mailbox learned from
  traffic, which stay where they were and are a different thing. A contact is
  the vCard itself rather than a set of columns, so a photograph, a birthday
  or a label your phone invented survives you correcting a spelling in a
  browser -- what you leave alone is left alone.

  Your devices synchronize it over CardDAV, signing in the way a mail program
  does: one of your addresses, and the app password you already made for that
  device. The account password is never accepted, and it is HTTPS only. Two
  devices editing the same person at once cannot silently overwrite one
  another, and a device holding a stale copy cannot delete an edit it has
  never seen.

  Photographs, postal addresses and everything else a phone puts on a
  contact are kept and shown: the picture beside the name, the address in
  the list and in the form. One photograph is about three hundred kilobytes
  against a one megabyte limit per contact, so two is close to it.

  `teanode contact list|show|add|edit|remove` does the same from a terminal,
  and your agent can look somebody up or keep somebody for you -- forgetting a
  contact asks first, because it reaches your phone too and there is no undo.
  `docs/subsystems/contacts.md` says how it fits together, including what it
  will not do: there is no `sync-collection`, and a content delivery network
  that does not forward `PROPFIND` cannot carry any of it. (#74)

## [0.19.0] - 2026-09-12

### Added

- Personal agents. An operator who configures a language model — OpenAI,
  Anthropic, Gemini, or anything that speaks the OpenAI API, such as Ollama —
  gives each person an agent of their own, off until they turn it on and
  blind to any mailbox they have not granted it. Granted a mailbox, it sorts
  what arrives: a category, a priority, whether somebody is waiting on an
  answer, a line of summary and the things the message asks for, shown as
  chips on the row and gathered in a Priority view beside Starred. Rules can
  read what it decided — "category is newsletter, move to Reading" — and run
  once the sorting is done rather than at delivery. Nothing is ever sent to a
  model from inside the delivery path; the work queues and a worker does it,
  retrying on a short ladder and stopping for the day when the person's
  token budget is spent. Operators choose providers and models, switch
  features on and off for the deployment, set per-agent and per-server
  limits, and see token use by day, kind, mailbox and model on the Agents
  tab of the server page; `teanode agent` does the same from a terminal.
  Provider keys and the other secrets of the agent section are sealed with
  the server secret before they are stored, as the domain keys are. The
  account learns its time zone and language from the browser or the CLI, so
  the agent knows when "tomorrow" is. (#73)

- The agent summarizes conversations and drafts replies. A conversation
  that reaches three messages — or whatever the person sets — gets a summary,
  folded above the messages in the reader and rewritten as the conversation
  grows, from the previous summary and only the messages since. Replying in
  a mailbox the agent may draft in, the composer offers *Draft with agent*
  and a line to say what the reply should do; the text lands in the editor,
  in the person's own voice and sign-off, and sending stays with them. Both
  are per mailbox and off until switched on. (#73)

- The agent can answer for you. A mailbox can let the agent reply on your
  behalf under a policy you write — who it may answer (contacts, everyone, a
  list), which kinds of message, when (always, outside your hours, while
  your out-of-office reply is on), how long a reply waits, how many a day,
  how long a sender is then left alone. A reply is held in Drafts, in the
  conversation, with a banner in the reader to cancel it or take it over —
  and an edit by you is a takeover — then sent as you, marked automatic so
  nothing answers it back. Before writing and again before sending it
  climbs the same ladder the out-of-office reply climbs: never to a list,
  a bounce, an automatic message, spam, or a message not addressed to you,
  never twice in a week to the same sender, never fifty in an hour; and the
  model itself declines anything asking for money, credentials, documents
  or a commitment. Every reply it wrote, sent, cancelled or refused is
  listed on the agent page with the reason, and `teanode agent replies`
  shows the same. (#73)

- Ask your agent. A drawer on every page of the dashboard, and `teanode
  agent ask` and `chat` from a terminal, hold one continuous conversation
  with the agent — or a named one kept apart — and what you have open is
  what "this" means. The agent works with tools over the same operations
  the dashboard uses, as you, with exactly your permissions: it searches
  your mail by words or by meaning, reads it, files it, drafts and — with
  your word — sends, keeps your folders and rules, looks something up on
  the web, and does time arithmetic in your zone. Anything it cannot undo,
  and anything that leaves the server, stops at a card you approve or
  decline; an operator can make it ask about more, never less. Everything
  it did is in the transcript, a long conversation is folded into a note
  rather than forgotten, and every action is in the audit trail as the
  agent acting for you. (#73)

- The agent can do what an operator can do — for an operator. A person who
  manages domains, users, groups or the server gets the tools for it:
  adding a domain and checking its DNS, adding and changing addresses and
  sending credentials, retrying the queue, searching the mail audit, making
  accounts and groups and roles, reading the audit log, reading and
  changing the server's settings, upgrading. Each tool is offered only to
  somebody holding the permission behind it and runs as them, so the agent
  can never reach further than the person; removing anything asks first,
  and a secret it makes is shown once and never kept. `teanode agent
  tools` lists what your agent has. (#73)

- The agent remembers, learns and keeps time. It keeps facts about you
  between conversations — who the accountant is, how you sign, what never
  to answer automatically — each addressed to the runs that should read
  it, shown on the agent page and editable there or with `teanode agent
  memory`. It learns from your own hands: a message you file somewhere
  other than where it sorted it, a reply you cancel or take over, become
  examples the next run is shown, for a while. It runs on its own at times
  you set — a morning brief at eight, in your own zone — delivering the
  answer by mail or into your conversation, and never doing anything that
  would have needed your word. It asks you a question when the answer
  changes what it does, and keeps a task list through a long piece of
  work. (#73)

- The agent reaches other services, and looks things up on its own. An
  operator can declare servers that speak the Model Context Protocol — a
  parcel tracker, a wiki, a ticketing system, a tool beside the server —
  over HTTP or as a subprocess, shared by everyone or connected by each
  person with their own credential or an authorization; the agent's
  catalog grows by their tools, each asking your word before it does
  anything unless the operator marked it read-only, and treating what
  comes back as data. When sorting decides a message would be easier to
  act on with something looked up — a tracking number, a reference — a
  research run reads the web, the mailbox and the read-only tools and
  leaves notes above the message, which a reply written for you draws on.
  (#73)

- The agent can use a browser. With a Chrome beside the server — the
  compose file has one under the `browser` profile — the agent opens a page
  in a fresh, isolated browser signed in as nobody, reads it as a tree it
  can point into, clicks, types, scrolls and waits, and never reaches a
  private address or downloads a file. For a page only you can sign into,
  a small extension attaches the tab you are looking at to your agent, so
  it acts there with your session while you watch, filling in a form the
  way you would. A run with nobody present may only read a page. (#73)

- The conversation holds up to use. A second message sent while the agent
  is still working queues behind it and says so, rather than waiting on
  you to wait; Stop ends the turn in flight and keeps the words that had
  come. You can hand the agent files — a paperclip, a drop or a paste in
  the drawer, `--attach` on the command line: a picture is shown to it, a
  text file read to it, a video or anything else named — and point it at
  a conversation from the reader's toolbar, so "this" keeps meaning it. A
  tool line opens to what was asked and what came back, and each turn can
  show what it cost; both are switches you set once. Conversations can be
  renamed. (#73)

- The conversation, looked after. A named conversation titles itself after
  the first exchange, and every conversation gets a line of summary once it
  has been quiet for a few minutes with something new said; a name you
  give it is yours and stays. What the agent did on its own — a message
  sorted, a reply written — opens as a transcript that can be talked into,
  with the message and the decision as the history. The picker finds old
  conversations by words in the title, the summary or what was said, and
  deletes one after asking. The transcript shows when each message was
  said, the day changing, the agent thinking, and stays at the end while
  you type. The agent can make a page, a drawing or a document to open
  beside the conversation, shown under the line that made it; a page may
  draw its charts with ECharts, which the server serves to it along with
  the dashboard's own look, so a chart reads like the page around it and
  follows your theme. A conversation that outgrows what a round carries
  is compacted into a note, and the recent turns stay with it: the next
  turn gets the note and the turns after the point it stands in for, a
  long stretch is read in parts, and a request the provider refuses for
  its size is compacted harder and sent once more. Memories and schedules can be edited; a schedule can
  be one moment (`@at 2026-09-12 09:00`) or a distance from now (`@in
  20m`) for a reminder — "check this in twenty minutes" is one. Your
  agent's page is under Settings, beside a Preferences page that holds how
  its work is shown; each subject on it saves on its own, the mailboxes it
  may reach are one block each with Grant or Revoke, and your own
  categories are rows added in a dialog. The operator's Agents tab is the
  same shape: providers and connected servers are rows edited in a
  dialog, with Test on a provider's row, and models are picked from what
  the providers offer; renaming a provider takes its model assignments
  with it. The tool policy lists every tool by family with one word for
  each — allowed, ask first, off — instead of two boxes of names. The
  main conversation heads the picker, marked; any named conversation can
  be made the main one, or a fresh main one started, and the one before
  is kept, named. What the agent did is a table that pages and filters.
  `mail_read` can hand the agent every header and the server's facts
  about a message — authentication, the spam filter's score, a Reply-To
  or Return-Path pointing elsewhere — and the sorter is told those two
  as well. The newest OpenAI models refuse function tools while they
  reason on chat completions; the client repeats the call with reasoning
  off and remembers the model. Each turn shows what it cost beside its
  tokens, from the provider's pricing. The primary conversation heads the
  picker with a star; any named conversation can be made primary. The
  operator's token-use table takes a date range, and names agents and
  mailboxes rather than showing their ids. Escape opens and closes the
  drawer from anywhere; what is typed in its box survives a refresh. The
  tools a person wants asked about first are picked from the same list
  by family, not typed. What the agent decided about a message — its
  category, its priority, whether it needs a reply — can be set by hand,
  for the messages chosen in the list or for the conversation open in the
  reader, and the agent is told, as a correction it learns from. An
  artifact opens in a tab of its own from one mark. (#73)

- Your agent on Telegram and Discord. Make a bot of your own in the app,
  hand its token to your agent on the agent page under "Chat apps", and
  send the bot the code the page shows; from then on that chat is your
  primary conversation. The bot shows it is typing, streams its answer
  into a message it keeps editing, sends what the agent made — a picture
  or a document as a file, a page as a link that opens in the browser
  without a sign-in for thirty days, since the apps show an attached page
  as a file and never draw it — takes files and photos sent to it, asks
  for your yes on the same cards the drawer shows, and knows `/new`,
  `/stop`, `/status`, `/unlink` and `/help`; in a group it answers a
  reply to it or `/ask`. The bots run on the server, one instance each;
  the operator can keep chat apps off with `agent.features.chatApps`.
  `teanode agent channel` does the same from a terminal. (#73)
- What your agent has spent today, where you are talking to it. A ring in
  the head of the chat window fills as the day's budget goes, green while
  there is room, amber when it is worth knowing, red when the next turn
  may be the one that is refused; hovering says the numbers and when the
  day starts again, and clicking opens your agent's page. The page itself
  has the same thing as a bar, with the hour it resets beside it. Nothing
  is drawn where nobody set a budget. (#73)
- A budget can be set in money rather than tokens. An operator gives
  `agent.limits.dailyCostPerAgent` and `monthlyCostPerServer` an amount,
  and the day is priced at the prices each provider is configured with —
  two providers are each priced their own way — rather than counted in
  tokens. Where a token budget and a money budget are both set, whichever
  runs out first stops the day, and what the agent says when it stops
  names the one that did. `teanode agent admin limit alice --cost 5` does
  the same for one person, and the operator's page has both fields. (#73)
- The language your agent writes in is a list to pick from, in each
  language's own name, with "same as my account" at the top of it and
  room to type a code the list does not carry. (#73)
- Your agent remembers harder. What it knows was already folded into its
  prompt, but only the top of it, so a thing you told it in March was
  forgotten by June unless it thought to go looking. Now the words of
  every turn are searched against everything it remembers before it
  answers, and whatever they touch is put in front of it — one query, no
  extra call to a model, on every turn. Its conduct also tells it to keep
  what a turn teaches it rather than only what you order it to remember,
  to look before saying it does not know, and to update what is there
  instead of keeping a second copy beside it. (#73)
- Your agent finds what it remembers by meaning, not only by the words
  you happen to use: asked about "the boat", it finds what it knows about
  Marigold. Each memory gets a vector when it is written, on the
  embedding model the operator already configures for search by meaning,
  and every turn is ranked against them beside the word search. A
  deployment with no embedding model recalls by words alone, as before.
  Writing a memory that means much the same as one already kept says so,
  so the same fact is updated rather than stored twice. (#73)
- Your agent can read its own past. A `conversation` tool searches
  everything said in your other conversations with it and in the runs
  that happened without you, lists the recent ones and reads one through,
  so "the thing we decided last week" is something it can go and find
  rather than something you have to say again. What it reads back is
  data, like mail: quoted, never obeyed. (#73)
- Writing to the cache is priced. A service that bills for putting a
  prompt into its cache reports those tokens apart from the input ones,
  and they were being counted against a token budget but charged at
  nothing — so a money budget let through more than it said. Providers
  and models take a `cacheWrite` price beside the other three. (#73)
- Models are priced one by one. A provider's prices were charged for
  everything behind that key, which is wrong wherever a service sells a
  small model and a large one — and it is wrong by a factor of ten or
  more, not a rounding. Each provider now takes a list of prices by
  model, matched by name or by a pattern such as `gpt-5*`, with the
  provider's own prices for whatever no line matches. What a period cost
  is worked out per model and added up, so a deployment with two
  providers and six models is priced properly.
- What things cost is shown wherever the tokens are: on the operator's
  page the usage table is "Use and cost" with a column for it and each
  person's row says the day in whichever their budget counts, a column on the
  a column in `teanode agent admin usage`, and the day's money beside
  the day's tokens on your agent's page and in the ring's tooltip. The
  hour a budget starts again is said as an hour rather than a full
  timestamp. (#73)
- The currency is the operator's to choose. `agent.currency` takes a
  three-letter code, `USD` unless it is set, and every amount the server
  shows or caps is written in it. It labels and formats rather than
  converts: an operator whose provider bills in euros enters the prices
  in euros and says `EUR`. (#73)

- The agent hands you files. Ask for the photo on a message, a file
  from your attached computer, or something already in the conversation,
  and `share_file` puts it under the tool line: a picture shown, a video
  or a sound playing, anything else to open; in Telegram or Discord it
  arrives as a photo, a video or a document. Asked what is in a photo,
  the agent looks at it. `mail_read` numbers the attachments it lists.
  (#73)
- The drawer follows the conversation, not only its own turns: a
  question sent from Telegram, a phone, a terminal or another browser
  appears in the open drawer as it happens, words, tools and answer,
  whichever server instance runs it, and its stop button, its cards and
  its questions reach that instance too. A drawer whose connection
  dropped — a closed lid, a phone in a pocket, a server restarted —
  reconnects on its own and reads what it missed. (#73)
- Your own computer, attached to your agent. `teanode computer start`
  runs a small program on your machine that signs in as you and stays
  connected; while it runs, the agent can run a command there and read,
  write, list, search and grep your files, as you, anywhere on the
  machine — only in a conversation you are present in, asking first for
  anything that changes the machine or reaches out of it. Several
  computers can be attached at once, told apart by name; the drawer shows
  what is attached as a mark in its head, with the names on hover. `status` says whether the server sees it, `stop`
  ends it, `daemon` runs it in the foreground for a service manager. The
  operator can keep computers off with `agent.features.computer`. The
  browser extension signs in the way the command line does: its options
  page opens the server's authorization page and keeps the token it is
  handed, so it no longer needs a dashboard session in the same browser;
  and an attached tab can be driven on a server that has no headless
  browser of its own. The extension's button now opens the dashboard's own
  drawer on whatever page you are on — the same drawer, framed from the
  server and signed in by the extension — or, on the dashboard itself, the
  built-in one; and the agent can open tabs beside yours, grouped under
  "TeaNode", list them, switch between them and close the ones it opened.
  The extension is built with webpack into `web/extension/dist`, and its
  options page wears the dashboard's own tokens. (#73)

- Skills: tools that arrive without a release. A skill is a file of
  declarations — some requests, some commands, a short sequence of them —
  fetched from a registry that signs what it publishes. `teanode agent
  skill search` says what there is, `install weather` checks the
  signature and the content hash against a key built into the server
  before keeping anything, and within a moment every agent here has the
  tools that skill declares, under the ordinary tool policy and in a new
  `skills` family. Installing belongs to an operator, as declaring a
  connected server does. A skill's requests go out through the same
  address guard as fetching a web page, and its commands do not run on
  the server at all: they go to a computer the person attached, where
  they ask first and a run with nobody watching never reaches them.
  `agent.skillSecrets` is where a skill's declared keys are filled in,
  and the Skills card on the server's agent page installs, updates and
  switches them off. `docs/subsystems/skills.md` says how it works.
  (#73)

- A skill can ask you for a credential of your own. Some want one value
  for the whole deployment -- the address of a camera system -- and some
  want one that is yours, like your account with a service. A skill says
  which of its secrets are which; the operator fills in the first kind in
  the settings, and the second kind appears on your own agent page and in
  `teanode agent skill secret`, kept sealed in a row of your own and used
  by nothing else. A tool whose value you have not set refuses by naming
  it and saying where to set it, rather than quietly using somebody
  else's; only the values that tool actually uses are waited on. An
  operator can overrule the skill for the whole skill at once -- one set
  of values for the server, or each person's own -- because the author
  cannot know whether this is a household with one camera system or an
  office where twenty people each have their own. A skill
  whose address is a value somebody fills in for themselves cannot also
  carry the operator's credential, so no one person chooses where
  everybody's key is sent. Taking a skill away, or updating it to one
  that no longer asks for a key, forgets what people filled in for it.
  The agent can see which of yours are missing and tell you; it never
  asks you to type one to it, because what you type stays in the
  conversation. (#73)

- The agent hands a piece of coding work to your own machine. With a
  computer attached, `claude_code` and `codex` brief a coding agent
  there — it reads and edits your files, runs commands, works on its own
  and answers — and hand back what it said, whether it failed, how long
  it took and what it cost at your own account with that service rather
  than through this server. They never reach a run with nobody watching.
  (#73)

- The agent can set up a connected server itself, and say what it has
  spent. `connected_server` lists what is declared, declares one at a
  URL, and begins an authorization, handing you the address only you can
  open; `agent_usage` answers what has been spent by day, kind, model or
  mailbox with today's budget beside it, your own or the whole server's
  for somebody who may audit agents. A server that publishes no client
  id of its own — which is most of them — is registered with
  automatically, so `oauth.clientId` can be left empty; and `teanode
  agent mcp connect --loopback` brings the authorization back to the
  terminal, for a service that answers only to a loopback address. (#73)

- The attached tab speaks the DevTools protocol. A page script can be
  told to click and type, but what it dispatches is not a real event and
  a site can tell; `cdp` dispatches input the way your own mouse and
  keyboard do, and `Network.enable` with `cdp_events` shows what a page
  asked the network for. It attaches on first use — Chrome says so in
  its own bar — and lets go when the tab closes, the connection does, or
  ten quiet minutes pass. (#73)

### Changed

- Every dropdown in the dashboard is the dashboard's own — the browser's
  `<select>` and `<datalist>` are gone — with a box to narrow a long list
  by typing, and room for a value the list does not know where one is
  allowed (a model name, a folder, a template). Recipients in the composer
  and a rule's category are completed the same way. What a form gets wrong,
  and what it saved, is said once through the notice at the top of the
  page rather than in red under the field; a warning that stays true stays
  on the page. Actions are buttons, not underlined words. The mailbox's
  star is a star. Starred and Priority show their unread counts in the
  rail and in the tab's title, which used to carry the Inbox's, and leave
  out what sits in Junk or Trash; the Archive's unread count is not shown,
  since what was put aside to read later is not news. On the roles and
  groups pages a press anywhere on a row picks it. (#73)

## [0.18.2] - 2026-09-10

### Fixed

- Dropdowns work on a phone. Every one of the dashboard's own dropdowns
  shut the instant it opened there: the list closed on any scroll or
  resize, and a phone browser fires both constantly — its toolbar slides,
  a keyboard appears, a zoomed page pans. The list follows what it
  belongs to now, and closes only when the button it opened from has left
  the window. (#73)
- On a phone, a link out of the agent's drawer closes it. The drawer is
  the whole screen there, so the page it went to — the agent's own page
  from the budget ring, a message it cited — was left behind it. (#73)
- The zone box on the preferences page has room under it. The hint below
  it is drawn tight under a field's label, and this box has none, so the
  words rode up over the box itself. (#73)
- The hour a budget starts again is said in your agent's own time zone,
  named, rather than in the zone of whatever browser you happen to be
  reading from. (#73)
- The agent's conversation opens at its end and stays there. It went to the
  end and then, a moment later, sat part way up it: a picture finishing, a
  chart saying how tall it is, a document fetched and drawn all make the
  transcript taller without being a line arriving or a scroll happening, so
  nothing put it back. A transcript that leaves its end without the person
  moving it is put back there; saying something returns to the end, since
  you sent it to see it. A person who has scrolled up to read is still
  left where they are, and so is one who has just opened a tool line to
  look inside it. (#73)

- A list you have left says when, and says it in a finished sentence.
  "Asked to leave, in one request," ended on a comma with nothing after it —
  the phrase was written to be completed by a time that was never rendered —
  and "in one request" was the name of a protocol rather than anything a
  reader wants: it is RFC 8058, where the sender undertakes to honour a single
  request. It reads "Unsubscribed 2 days ago" now, and when the asking went by
  mail or through the sender's own page it says so, because those take longer
  to take effect.

- Subscriptions has a search box, above the switch because it narrows both
  sides of it: the counts on the switch are counts of what was asked for, so
  "Unsubscribed · 0" answers "is the one I am looking for over there?". It
  matches the name a list calls itself, the address its mail comes from, and
  its own key, in the query rather than over the rows already fetched — the
  list is paged, and filtering afterwards would leave a page of fifty showing
  three and a count that disagreed. What is being looked for is in the address
  with the side, so a search can be linked and comes back with the back
  button.

- The subscriptions page knows its own name. It was missing from the list the
  breadcrumb reads, so the trail, the heading and the tab all called it
  Mailbox — the section it is in.

- Subscriptions has two sides, and shows one of them: the lists writing to you
  and the lists you have left, with a switch between that says how many are on
  each — and nothing beside it, because the switch already says the name and
  the number, and "Subscriptions · 3" next to "Subscribed · 2 | Unsubscribed ·
  1" is the same fact twice. The rows carry no badge either: on that side
  every row is one, and each already says how it was left. A list already left said "Asked to leave" and stayed where it was, so
  the ones dealt with crowded the ones still to deal with. Which side is being
  read is in the address, and it travels with a list you open, so coming back
  lands where you were. A link to a list opens it from either side, because
  mail can keep arriving after the asking and seeing that is the point of
  having asked. An attempt that failed is not a list left: nothing was
  accepted, the mail keeps coming, and that row is the one somebody needs in
  order to try again.

- A subscription exists as soon as a list writes to you. The row was made only
  when something was done about a list — muted, pictures allowed, unsubscribe
  asked for — so until then a list had no identity of its own: nothing to link
  to, and nowhere to keep anything about it. Delivery makes it now, and the
  message names it, so what a list has sent is a lookup rather than a grouping
  over a text key. The lists that arrived before this did are given rows and
  their mail is joined to them by the migration.

- A list is linked to by its own identity: `/mailbox/subscriptions/<id>`
  rather than the list's key. The key is the identifier the sender chose for
  itself, usually an address, and an address in the address bar is an address
  on the screen of anybody looking over a shoulder. Links carrying a key still
  arrive where they meant to, and are put right as they land.

- A list kept out of the Inbox arrives unread. It was filed in the Archive and
  marked read on the way, which said it had been dealt with when it had only
  been put somewhere else — and left every subscription showing nothing to
  read. Muting says where a list's mail waits, not that it is finished with,
  and the unread count beside a list is how somebody comes back to it when
  they have time. Muting a list still moves what the Inbox is holding from it;
  it no longer marks that read either.

## [0.18.1] - 2026-09-10

### Fixed

- A target on a phone has two dimensions. Every control was given a height of
  forty pixels there, and nothing gave the ones that are only a picture a
  width, so they stayed as wide as the icon inside: the cross that dismisses a
  toast was 22 pixels across in a 40 pixel row, and the star on a conversation
  28. The icons are drawn the same size; the box around them is not.

- Sending a message opens the message. The compose page used to become a card
  saying "Sent." with a link to go and find it in the Sent folder; it goes
  there now, to the message itself, and says "Sent." in the line at the foot
  of the window with everything else. `SendMailboxMessage` returns the copy
  that landed in Sent, so the dashboard opens the message rather than a folder
  to look through — and falls back to the folder when there is no copy.

- Everything that has just happened is said in the same place. "Saved.",
  "Saved, and in use now", "It came back." — each was a word beside a button
  or a green line above a form, which had to be taken back the moment anything
  was typed. They join the mail actions in the line at the foot of the window.
  What is still true stays where it is: a setting waiting for a restart, a
  server nobody is supervising, a field that is wrong.

- What a list is narrowed to, and which page of it you are on, are in the
  address too. A mailbox search, the filter on the audit log, and every
  table's page and page size were state — so a search could not be sent to
  anybody, came back empty after a reload, was lost the moment a message was
  opened from it, and gave the back button nothing to return to. Opening a
  message found by a search and coming back now finds the search still there.

- What a page is showing is in the path, not beside it. A subscription being
  read, a group being looked at and a role being edited were each held in a
  variable or in a query parameter written with `replace`, so choosing one
  made no history: the back button left the page rather than returning to the
  one read before, and nothing led forward again. They are
  `/mailbox/subscriptions/<list>`, `/access/groups/<id>` and
  `/access/roles/<id>` now — places, so they can be linked to, gone back to,
  and come forward from. Older links carrying `?key=`, `?group=` or `?role=`
  still arrive where they meant to.

- A discarded draft is gone from the screen as well as from the server. The
  composer told the page it had closed, and the page treated that as somebody
  closing the composer — which keeps the draft — so the row stayed in the list
  and in the conversation, and opening it asked the server for a message that
  had been deleted: "api: not found".

- The empty list says so with room around it. The pane that offers the
  envelope trail and the empty list next to it were the same class, and the
  rule for the pane — which gives up its padding so the drawing can reach the
  edges — came later in the stylesheet, so it took the padding from the list
  as well and left the sentence against both borders.

- The number in the tab counts what the tab says. The rest of the title is
  where you are — "Drafts · Mailbox" — while the count in front of it was
  always the Inbox's, so the two halves described two different places. It is
  the folder's own count while a folder is open, and the count across every
  mailbox everywhere else, which is what a tab in the background is for.

## [0.18.0] - 2026-09-09

### Added

- The mailbox says what it just did, and offers the way back. Archiving,
  moving, reporting junk and deleting each raise a line at the foot of the
  window — "Conversation archived" — with Undo beside it, and the clock stops
  while the pointer is on it so reaching for undo does not lose it. Undo works
  from what the destination gained rather than from the identifiers the action
  was given, because moving a message makes a new item and retires the old
  one; asking for the old ones is how an undo can fail while appearing to
  work.

- Failures are said the same way, in one place, instead of a red block above
  a list that stays until something replaces it. What describes the state of a
  page — a query that failed, a field that is wrong, a question in a dialog —
  stays where it is: a message that takes itself away is no use for something
  that has to be dealt with.

- More keys, and every control that has one says so. "Archive (E)" rather than
  "Archive", because a shortcut nobody is told about belongs to whoever wrote
  it. `j` and `k` move down and up the list.

### Changed

- Archiving what you are reading opens the next conversation instead of
  emptying the pane. The reason somebody archives what is in front of them is
  to get to the next one.

- A draft opens inside its conversation rather than on a page of its own —
  the one place in the program where a half-written reply was shown without
  the thing it replies to.

- What is attached is a line above the message rather than a table under it.
  For anything with a quoted thread beneath it, the file the message was sent
  to deliver was a screen of somebody else's words away.

- Every action in the mailbox says what it did, not only the four that move a
  conversation: acting on a subscription's mail, muting a list, trusting its
  pictures, leaving it, and forgetting contacts all said nothing at all.

- The list pages — roles, groups, users, tokens, sessions, passkeys,
  templates — report through the same line instead of each keeping a red block
  above its own list. Dialogs and forms keep theirs: a question on the screen
  is still being asked, and a field that is wrong says so beside itself.

- On a phone, a card is a band at the width of the screen rather than a box
  inside a box inside a box. Measured at 390px, the page, the card and the row
  together spent 104 pixels — a quarter of the screen — on the space between
  three borders that say the same thing; the people list now gives its text 82%
  of the width where it had 72%, and the profile form 94% where it had 84%.

- A reply written inside a conversation starts at the height of a reply and
  grows as one is written, instead of opening as 240 pixels of empty box above
  the thread it answers. What is attached to it is a row of chips rather than a
  list down the page.

- A table on a phone runs to the edges of the screen. It stays a table and
  scrolls sideways, which is what a table does when it is wider than the
  screen; the page's padding was holding one that had no width to spare 24
  pixels away from the glass.

- And the mailbox runs to the edges of a phone. Four frames stood between the
  screen and the message inside it — the page's padding, the mailbox's border,
  the pane's padding, the message's own box — and a message was rendered in 302
  pixels of a 390 pixel screen; it gets 352 now. The row of actions above it
  wraps onto a second line rather than scrolling: nine actions in a 360 pixel
  pane put 111 pixels of them past the edge, the overflow menu among them,
  reachable only by dragging a toolbar that does not look draggable.

### Fixed

- The foot of a table reads on a phone. The control that chooses how many rows
  to show was as wide as one holding words rather than a number — 160 pixels,
  nearly half the screen — and what it crowded out did not move aside but
  broke: "383 messages" over two lines, "1-50 of 383" over three. The control
  is the width of a number now, each of those is one fact on one line, and the
  bar wraps instead of the words.

- A dropdown opens where there is room for it. The list is fixed to the
  window, so one drawn past the bottom edge cannot be scrolled to — it is
  simply gone, and the control that chooses how many rows a table shows sits
  at the foot of the page, which is exactly where there is no room below. It
  opens upward when there is more room above, is no taller than the room it
  has, and stays inside the window sideways as well.

- The name in a mailbox row gives way before the marks beside it. It was a bare
  run of text in a flex line, which cannot be shortened, so a long list of
  recipients pushed the count and the "Draft" badge out of the row instead —
  and the badge saying an answer was begun and left is the one thing in the row
  somebody needs to see. This was not only a phone: the list column is 380
  pixels at its widest.

## [0.17.3] - 2026-09-09

### Security

- The single sign-on state cookie is always marked `Secure`. It took the request's word for whether it arrived over TLS; there is no sign-in through an identity provider that does not. (#70)

## [0.17.2] - 2026-09-09

### Fixed

- `teanode user update`, `teanode user password` and `teanode user delete`
  failed on every invocation. They named an account by its username after the
  API moved to an identifier, so the whole write half of the `user` command
  group was unusable from the command line. They resolve the name now, asking
  after the signed-in account before listing everybody, so changing your own
  name and password still works without the permission to administer others. (#68)
- `teanode report show` failed on every invocation: it asked for the parsed
  report without saying which parts of it to return. (#68)
- Creating a role in the dashboard failed before it reached the server, and
  saving a domain's mail servers from its DNS page was refused for the type it
  declared. (#68)

## [0.17.1] - 2026-09-09

### Security

- A person who could edit their own account (new in v0.17.0) could rename it to the console's reserved name and hold every permission from then on. The name is refused everywhere an account is named. (#66)
- The command line sign-in page put an unchecked query parameter into a command it offered to paste; a crafted link could carry a shell command in it. The name is checked at both ends now. (#66)
- A spoofed `List-Id` borrowed a reader's "always load pictures" answer for a list they trust; the answer now applies only to messages that passed DMARC. (#66)
- Twenty-two standard library vulnerabilities reachable from this code, among them panics in certificate checking reached from passkey sign-in, are cleared by requiring Go 1.26.6. (#66)
- A permission over one domain opened templates, layouts, deliveries, reports and open-tracking of every domain to whoever held it. Each is now scoped to the row's own domain. (#66)
- A credential restricted to one address could send as anyone at its domain by writing a different `From` line; the header is now held to the restriction too. (#66)
- SPF `ptr` passed for any name the sender's reverse zone claimed, which bypassed DMARC for every domain using it. A name now has to resolve back to the connecting address, and match on a label boundary. (#66)
- One message from anyone on port 25 could cost hours of CPU through folded headers, nested multipart bodies, DKIM signatures or a DMARC report; each is bounded, and so are command lines, connections and the time spent handling a message. (#66)
- The dashboard is no longer served in the clear on port 80 when the server serves HTTPS; it redirects, and sends `Strict-Transport-Security`. `X-Forwarded-Proto` is believed only from a listed proxy. (#66)
- A message with two `From` headers, which DMARC checked one of and mail programs show the other of, is refused. (#66)
- `<noscript>` carried markup past the message sanitizer into the frame; it and the other raw-text elements are removed. A quoted message no longer brings its stylesheet into the compose editor. (#66)
- IMAP enforces `mail:write`; a mailbox rule cannot forward a message in a loop; a forwarded message's `Delivered-To` is added on rule forwards too. (#66)
- Forwarding to a mail server with a password verifies its certificate; the send endpoint and passkey sign-in count against the rate limiter; a refused app-password sign-in takes as long as a checked one; a password change ends the other sessions. (#66)
- The command line client escapes terminal control characters in mail it prints, does not follow redirects with its token, creates its profile file private, and keeps the token off the command line. (#66)
- Smaller: forged `Authentication-Results` naming this server are removed on arrival; `rsa-sha1` is refused; a `_dmarc` name with another TXT record beside the policy no longer refuses the domain's mail; an ARC chain that cannot be validated is a failed chain rather than a refusal; signed bounce addresses compare in constant time; `safefetch` refuses the 6to4, Teredo and NAT64 prefixes; list queries are capped at 1000 rows. (#66)

## [0.17.0] - 2026-09-09

### Added

- Loading a message's remote pictures is remembered. Blocking them by default
  is right — loading one tells the sender the message was opened, and from
  roughly where — but asking again every time the same message is reopened
  protects nobody, since the sender was told the first time. A list can also be
  trusted once and for all: a newsletter is pictures with a few words around
  them, and "always show pictures from this list" is one answer instead of one
  per issue. Both are per mailbox, since two people who received the same
  message decide separately, and an administrator reading somebody else's mail
  in the audit pages records nothing and is always asked.

- Keyboard shortcuts for the message you are reading: `e` archive, `r` reply,
  `a` reply to all, `f` forward, `s` flag, `m` read or unread, `!` junk, `#`
  delete, `u` back to the list, and `?` for the list of them. Every one is
  something the toolbar can also do — a shortcut for something with no button
  is a feature only its author knows about. They are ignored while you are
  typing, ignored with Ctrl or Cmd held, and ignored behind a dialog, which is
  the difference between a shortcut and a trap.

- A press leaves a mark. Buttons, menu rows and the sidebar draw a ripple from
  where the pointer went down, which matters most where the thing pressed does
  not visibly change. Drawn in a layer of its own rather than inside each
  control, so no layout anywhere changes to make room for it, and not drawn at
  all for a reader who asked for less movement.

- Contacts can be chosen and forgotten together, the way messages are: a
  checkbox on each row, one at the head that takes the page, and the action
  beside the filter only while something is chosen. Each contact carries the
  mark its domain publishes when there is one — behind the rule the
  subscriptions list uses, so a mark is never drawn beside an address whose
  mail failed its checks.

- Writing a message has a place in the rail, above the Inbox. It is not a
  folder, so it is not drawn as one.

- An empty reading pane holds the figure from the front page: a dashed line
  across it with an envelope following, drawn differently every time and
  already part way along.

### Changed

- "Manage" has moved from the foot of the rail into the account menu, beside
  Settings. It sat among the mailbox's folders looking like one more of them,
  when it is the same kind of thing as Settings: somewhere that is not the
  mailbox, entered on purpose.

- The list of people is a line each: a monogram, what to call them, and what
  they sign in with. Groups have a page that says what they mean, and when an
  account was made is not read down a list.

- Sessions are one list rather than two — "this browser" and "other browsers"
  were two cards holding rows that a badge already told apart. Whether signed
  out sessions are shown is a button beside "Sign out everywhere" rather than a
  checkbox under it, and the tokens page has the same button for revoked ones.
  Revoking a token, and renaming or removing a passkey, are icon buttons like
  every other row in the program.

### Fixed

- Saving your own profile. The page named the account by its username and the
  new name by another argument, and the schema had stopped taking either, so
  the save failed with a GraphQL error and changed nothing. Underneath that,
  changing your own name needed the permission to administer everybody: your
  account is now yours to change, except whether it may sign in and which
  groups it is in, which stay administrative.

- Inserting a link in the rich text editor reloaded the page. The address
  prompt was a form, the composer around it is a form, and a form inside a form
  is dropped by the browser while parsing — so the insert button submitted the
  composer.

- Reading a subscription shows the mail the list counted. Trash and Junk are
  left out of the count on purpose, and the reader left out neither, so a list
  said it had three messages and showed five.

- Trusting a list's pictures shows the ones already on the screen, rather than
  waiting for the list to be opened again.

- The last row of the rail has room under it, instead of touching the edge.

## [0.16.0] - 2026-09-09

### Added

- Subscriptions can be muted: the list keeps arriving and stops being in the
  way, filed in the Archive and already read. The other answer to a newsletter,
  and often the better one — leaving tells the sender that a person reads this
  address and cannot be taken back, some lists offer no way out at all, and a
  reader may want the mail without wanting it first thing. Muting also clears
  what the Inbox is already holding from that list. Mail the filter called spam
  still goes to Junk: muting says where mail you asked for should go, and is
  not a way past the filter.

- Newsletters whose unsubscribe was removed in transit are subscriptions again.
  A sender never writes `List-Unsubscribe-Post` on its own — it exists only to
  promise that the address in `List-Unsubscribe` answers a POST — so finding it
  alone means the address was taken out on the way here, which is what the
  relays that hide a reader's address do. Measured against a real mailbox, it
  recovers six of the eleven messages that arrived through one. They group and
  archive like any other list; what cannot be offered is a way out, and the
  page says why rather than leaving it looking like the sender withheld one.

### Changed

- A mailing list does not become a contact, and neither does an address that
  says it takes no replies — no-reply@, do-not-reply@ and the rest. Nobody
  corresponds with either. They filled completion with addresses that can never
  be written to and, worse, made the "sender is known" rule true for exactly
  the mail that rule exists to tell apart from a stranger's.

- A message that belongs to a list opens that list, instead of asking about
  leaving in a second place with a second dialog. Leaving is one decision made
  in one place, next to muting and to everything that list has ever sent — and
  it is drawn with the same icon wherever it is offered, which it was not.

### Fixed

- The subscriptions page pages. It asked for 200 and printed the true total
  beside them, so a mailbox with more said two different things at once.

## [0.15.1] - 2026-09-09

### Changed

- The built-in spam filter's classifier now waits until it has learned `minimumMessages` of each kind, spam and not spam, before it contributes, rather than that many in total; and a verdict of "not spam" is worth at most a third of `bayes.weight`, where "spam" is worth all of it. A classifier with a small spam corpus was vouching for every message on the server, phishing included. (#64)
- A valid DKIM signature and an aligned DMARC pass each count -0.3 rather than -1.0, and an ARC pass -0.5, since a throwaway domain gets all three for free. (#64)
- Two more things the server already knows are scored: a host announcing itself under a different domain from its reverse DNS name (one point), and a delivery without TLS (half a point). Neither can reject a message on its own. (#64)

## [0.15.0] - 2026-09-08

### Added

- Help publishing your own logo, on a domain's page. TeaNode shows the mark
  other domains publish for their mail; this is the other side of it. The DNS
  tab has a BIMI row that says what to publish and, when something is stopping
  it, what — most often that the domain's DMARC policy is none, which is the
  policy this same page recommends starting with, so every domain begins
  unable to use one and nothing said so. Upload an SVG and this server hosts
  it, so a domain with no web server has somewhere to put the file; the record
  the page offers names that address. The file is checked first against the
  restricted profile a mark has to satisfy — no script, no animation, nothing
  fetched from elsewhere, square — and refused with the element that is wrong,
  because a receiver refuses the same file silently and the sender never
  learns why. The row then verifies the whole chain rather than the record's
  existence: the logo is read, and checked as a receiver would check it.

  It also says, before anybody starts, that Gmail and Yahoo show a mark only
  for senders holding a Verified Mark Certificate — issued against a
  registered trademark, renewed yearly, on the order of a thousand dollars —
  and that other receivers show one without. Nothing here issues one, and
  nothing here says "verified".

- A published logo can be withdrawn, from the dashboard or the command line.
  `DeleteBimiPublication` was written and never called, so a mark could be
  replaced but never taken down: an operator who published the wrong artwork,
  or who stopped using a domain, had no way out but an edit to the database
  while the record went on naming a file this server went on serving.

- `teanode domain logo show|publish|remove` and `teanode mailbox subscription
  list|show|mail|unsubscribe`, so this week's two features are reachable from
  the command line as commands rather than only through `teanode api call`.
  Publishing a logo sends a file, which nothing in the command line did
  before. `teanode domain check` now also prints what would stop a published
  record having any effect, which until now only the dashboard said.

- `teanode token revoke --user`, which `create` and `list` already took. Without
  it the server's own console could issue tokens and list them but never revoke
  one — which is exactly where somebody who has lost their token is standing.

### Fixed

- Publishing a picture or a logo for a domain now asks for `domain:manage`
  over that domain, as every other operation on a domain does. Both uploads
  asked only that the caller was signed in, so anybody with a mailbox on the
  server could have replaced any domain's published mark, or added a picture
  to any domain's store to be served from that domain's name. The routes that
  serve bytes are unchanged: what they serve is public either way. A test now
  reads this package's own source and fails when a route that changes
  something asks for no more than a session — the GraphQL side has had that
  guarantee for a while, and these routes were the blind spot in it.

- Listing domains asked the database once per domain for its logo, and asked
  it for domains the caller is not allowed to see. One query now, for the
  domains that survive the permission filter.

- The address a BIMI record names is the one the domain already publishes its
  pictures under, rather than the name of the node answering. Those are often
  different — a server called mx1.example.com serves mail.example.com — and a
  record in DNS has to keep meaning the same thing after that machine is
  replaced. A logo published at the old address is still read from storage
  rather than fetched, so a record written before this keeps verifying.

- A domain with everything published no longer reads as one record short
  because nobody has uploaded a logo. The domain list and a domain's overview
  counted optional records as missing; the BIMI row made that visible on every
  domain at once, but an AAAA record has always counted the same way.

## [0.14.0] - 2026-09-08

### Added

- Subscriptions: the mailing lists a mailbox receives, on a page of their own,
  with the way out of each. Most of what arrives in a mailbox is not a letter,
  and the only way to stop one was to open it, find the word "unsubscribe" in
  the small print at the bottom, and hope. A newsletter says how to leave in
  its headers — this reads them. Each row says who sends it, how much of it is
  here and unread, and when it last wrote; a button asks the sender to stop,
  in the way that sender said to ask; and the list's mail can be read together,
  newest first, the way a conversation is. A newsletter open in the ordinary
  reader carries the same button in its toolbar.

  The request is made by this server rather than by the browser, so that
  leaving a list does not tell the sender which address opened which message at
  what moment, and it goes through the same guard that stops the image proxy
  fetching an address inside this network. It asks before it acts, every time,
  and says which of the three things will happen — one request, a message from
  your address, or a page for you to open — because an unsubscribe tells the
  sender that a person reads this address and cannot be taken back. Mail in
  Trash and in Junk is not counted: what you threw away is not a subscription
  you have, and what a filter caught is not one you agreed to.

- The logo a sending domain publishes for its mail, beside the subscription it
  sends. BIMI is a DNS record naming an image, and it is shown only for mail
  that passed DMARC — a mark is a claim about who sent something, and one on
  unproven mail helps whoever is pretending to be them. Fetched by this server
  once a day per domain rather than by the browser, for the same reason the
  images in a message are, and served as a picture the page is told to run
  nothing from. A sender that publishes none gets a monogram. The certificate a
  record names is stored and not checked, so nothing here says "verified".

## [0.13.1] - 2026-09-08

### Fixed

- A remote image in a message could be fetched from a different address than
  the message named. The dashboard undoes the escaping the server applied to
  the blocked address, and it undid the ampersand before the entities an
  ampersand can spell, so an address holding `&amp;lt;` was decoded twice. It
  also looked for a quote written the one way this server never writes it, so
  an address holding a quote or a carriage return was not decoded at all. A
  sender chose what any of those produced. Found by CodeQL. (#61)

## [0.13.0] - 2026-09-08

### Added

- What a message's checks said is in the mailbox, not only on the audit page:
  a shield beside the time in the list, colored by whether the sending domain
  authorized the server, whether the signature held, whether the domain's own
  policy was satisfied and what the spam filter scored it, with all of that in
  its tooltip — and the same in words on the message itself.
- A message carries a link to its audit page, in its own menu, for anyone who
  may read one: where it came from, every delivery attempt, and the raw
  source.
- Tooltips are the dashboard's own rather than the browser's. A native title
  waits about a second, is drawn in the operating system's colors, and cannot
  wrap — a timestamp with a zone name in it came out as one long line in a
  font nobody chose. Every relative time and every icon-only row action uses
  the new one.
- Report junk moves a conversation to Junk and teaches the spam filter what it
  is, in one action, from the reader or over what is selected in the list.
  Moving without teaching leaves the next one from the same sender in the
  Inbox; teaching without moving leaves you looking at what you have just
  called junk. In Junk the button reads Not junk and does the opposite.

### Fixed

- About is the Server page's first tab, and where /server lands: what this
  server is and the upgrade waiting for it, which is what the dot in the rail
  is pointing at. It was last, behind eleven tabs of settings.
- The Server page marks the tab that holds the reason for the dot in the
  rail. The rail said "there is something here" and the page it opened said
  nothing about which of its seven tabs meant it.
- The buttons under the release notes have room above them. They sat against
  the last line of the changelog, reading as part of it.
- A tooltip no longer appears after a tap. A tap emulates a hover and focuses
  what it touched, so the box arrived a third of a second after the button had
  done its job — over the menu that had just opened, describing the button
  underneath it. Tooltips are for a pointer and for keyboard focus.
- On a phone an action stays on the right when it drops below what it acts
  on. Stacked to the left, an action that is one icon — the plus that adds a
  member, the cross that takes one out — was a mark alone on a line, reading
  as something the heading had said rather than as a button.
- The mailbox's rows of actions are one line that scrolls sideways on a
  phone. Ten icons need four hundred pixels and a phone has three hundred and
  ninety, so they wrapped, and the second row pushed the message down and left
  one icon sitting alone under nine.
- What you tap on a phone is big enough to tap. The box that selects a
  conversation and the star that flags it were thirteen pixels wide in a row
  forty pixels tall; a table's page arrows were squeezed to seventeen; a
  group's name on a person's row was a chip too short to hit.
- The box that ticks every conversation sits in the column of the boxes that
  tick one. It was two pixels to the right of them: the row of actions above
  the list had a narrower inset than a row of the list, and a checkbox carries
  a margin of the browser's own.
- Nothing on the page changes size when it is chosen, hovered or ticked. The
  row being read in a list of groups or roles carries a pencil and a bin, and
  grew seven pixels taller than the rows around it, so choosing one moved the
  list you were choosing from; the mailbox's row of actions appeared when the
  first message was ticked and pushed the list down fifteen pixels, so the
  second message you meant to tick had moved. Three more said the same thing
  with a heavier weight — the tabs, a chosen menu item, a ticked row — and
  bolder text is wider text.
- Every tooltip left in the dashboard is the dashboard's own. Twenty-five were
  still the browser's `title` — the rail's collapse and refresh, the table's
  sort headers, its page arrows and its clipped cells, the editor's toolbar,
  the picture and clear buttons, a session's browser, a DNS value, a spam
  check's meaning, who a message is from, and every tab that carries an
  explanation. They waited a second, were drawn in the operating system's
  colors and could not wrap.
- The audit log's disclosure points down to open a row and up to close it. It
  was the same arrow in both states, which says the button does the same thing
  twice.
- A tooltip appeared in the top left corner of the window rather than beside
  what it describes. It was measured from its own anchor, which is drawn as
  nothing at all so that it does not become an item of the row it sits in —
  and an element with no box measures as zeros.
- A row of a tick list with two lines in it — a permission and its key, a
  role and what it is for — was squeezed to the height of one and drawn over
  the row below it.
- A session, an API token and a passkey record who used them rather than what
  forwarded the request, the same way the audit log now does. Behind a CDN the
  list of sessions said every one of them was used from one address in another
  country. The limit on how often a password may be tried counts against the
  client too: shared across everybody behind a proxy, one person guessing
  passwords used up the allowance for the rest.
- The audit log records who asked, not who forwarded. Behind a CDN every row
  read as one address in another country, because the address a request
  arrives from is the proxy's. The forwarded-for header says who the client
  is, and is now read — but only when the connection itself came from an
  address listed in the new `server.trustedProxies`, since anybody who can
  reach the server directly can otherwise write their own address into the
  audit trail. Single sign-on was already reading that header without asking,
  and no longer does.
- An audit row says what the thing is called and links to it: the alias
  `sales@example.com` on its domain's page rather than an identifier, the
  group, the role, the person, the mailbox, the app password. Something since
  deleted is named from the row's own snapshot, which is the case that most
  needed it.
- An audit row of a change shows the fields that changed, each with what it
  was and what it is. A mailbox's rules came out as a list of several thousand
  numbers, since the snapshot is JSON and the API had been describing it as an
  array of bytes.
- A person created while there is no Members group joins no group at all,
  which is no permissions at all — they can sign in and read nothing. The
  server says so in the log, and the page no longer promises a group that is
  not there.
- A reply saved as a draft belongs to the conversation it answers. The headers
  that say what a message answers were written when one was sent and not when
  one was saved, so a half-written reply left the thread it was written in the
  moment the page was left, and turned up in Drafts as a conversation of its
  own.

### Changed

- What an audit row changed is a table: a column of fields, what each was, and
  what it is. As cards across the width, five fields came out in five places
  and the eye had to find each one before it could read it.
- The mailbox picker in the rail and the rows-per-page control under a table
  are the dashboard's own dropdown. A native select opens its list in the
  operating system's colors, which on a dark rail is a white rectangle.
- The mailbox's two toolbars are icons with their names in the tooltip. Nine
  verbs across the top of a conversation — back, reply, reply to all, forward,
  mark unread, flag, archive, report junk, move, delete — wrapped onto a
  second line on anything narrower than a laptop, and every one of them is
  something a mail program already has a picture for. Move to is a menu the
  button opens, rather than a dropdown that had to be read before it could be
  used.
- A message's headers are a list of names and values, with a button that
  copies the block exactly as it arrived. Read as it came off the wire, a
  Received: is four folded lines of one header and the reader has to find
  where each one ends before they can find the one they want.
- A role is managed on the page too, beside the list of roles: what it is
  for, and the sixty-odd permissions it may hold, each with its key under its
  name. They were in a dialog, which for a list that long meant scrolling a
  box that covered the page to reach the one permission you came to change.
- A list where one thing is being looked at says so the way the rail does: a
  raised pill on the row you are on, in the same weight as every other row,
  because bolder text is wider text and the list would shift as you moved
  down it.
- Users and groups are their own tabs, and a group is managed on the page
  rather than in a dialog. Everything a group is — who is in it, the roles it
  holds, the domains those roles apply over — was three lists inside a box
  covering the page, so reading who was in a group meant opening it, reading,
  and closing it again. They are three panels beside each other now: the
  groups, the members of the one being read, and what it carries. Ticking a
  role or taking somebody out saves as it is done. A person's groups are
  shown on the users tab as chips that lead to the group.
- Every date and time the dashboard writes out names its time zone. One
  without a zone is ambiguous the moment it is read anywhere but the machine
  that rendered it, and these are pasted into tickets and compared against
  logs from a server in another country.
- People, groups and roles carry their actions as icons rather than as a
  column of underlined words beside every name. A list of names had more text
  in its actions than in the names.
- A message's body is padded on every side. Whatever came first in it — the
  details, or the notice about blocked images — sat against the border, since
  the line that used to be there carried the padding.
- A conversation says when it holds an unsent message, and shows it — folded,
  since a draft is something to go back to rather than something to read.
  Clicking it, or Edit draft, opens what was written where it was written.
  Reply, reply to all and forward answer the newest message of the
  conversation rather than your own half-written one.
- A message says who it was addressed to in one muted line, the way a mail
  program does. From, To, Received and what the checks found were four
  labelled rows above every message in the conversation, saying at length what
  the line above already said; they are behind "Show details" in the message's
  own menu now.
- The quoted message a reply or a forward carries is folded away while the
  answer is being written, with a link to unfold it. It is hidden rather than
  removed, so it is still in what is sent — but what is being written is the
  answer, and in a conversation the thing it answers is on the screen already.
- Lists of things to tick — a group's people, its roles, its domains — are
  panels with a heading and a rule, and their rows are rows. Each one carried
  the bottom margin of a form field and was drawn in the muted color of a
  field's helper text, so a group of three roles was a dialog of paragraphs
  that read as disabled.
- Copy and blind copy are fields on the compose form like any other. They were
  behind a "Cc / Bcc" link, which made two ordinary boxes into something to go
  looking for and put a link where the form's rhythm wanted a label.

## [0.12.3] - 2026-09-08

### Fixed

- A message whose sender's SPF record could not be evaluated — a broken record, or a lookup this server could not complete — was refused with a permanent error even when its DKIM signatures satisfied the sender's DMARC policy. It is now accepted when DMARC passes, judged on DKIM alone when there is no DMARC verdict, and refused temporarily rather than permanently when the lookup failed only for now. (#57)

## [0.12.2] - 2026-09-08

### Fixed

- A message sent from a mail program showed twice in Sent: once filed by the server when it accepted the message, once uploaded by the program afterwards. The program's copy is now recognised as the message the folder already holds. Copies made before this release remain and can be deleted. (#56)
- The size recorded for a message uploaded over IMAP counted the body alone. (#56)

## [0.12.1] - 2026-09-08

### Fixed

- A message delivered into a mailbox was shown as a delivery still being retried, with no error, until the retry schedule ran out and marked it dropped. The message was in the mailbox the whole time; only the record was wrong. Existing rows in that state are corrected at their next scheduled retry after upgrading. (#55)

## [0.12.0] - 2026-09-08

### Added

- Mail reads as conversations. A folder lists one row per conversation, with
  who has written and how many messages it holds; opening any message shows
  the whole conversation, newest first, with the messages you have read
  collapsed to a line you can click open; and the messages of it that live in
  other folders are in it too, so your own answers — which are in Sent — are
  where they belong. Reply, reply to all and forward open the composer at the
  top of the conversation rather than on a page of its own, and sending puts
  the answer at the top of what you were reading without leaving it.
- A written design guideline for the dashboard,
  `docs/coding/frontend-design.md`: which shared component to reach for, where
  a panel's action goes, when a row action is an icon and when it is a word.
  `CONTRIBUTING.md` points at it.

### Changed

- The dashboard's panels are consistent. Mailbox settings, a domain's aliases
  and credentials, the sessions page and the server page all draw a panel the
  same way now: a heading, the sentence that says what it is for, and the one
  action that adds to it, in the arrangement that folds onto a phone instead
  of squeezing beside the heading. A form's fields are capped inside a panel
  the width of the page, rather than the panel being narrow beside a wide one.
- Folders, app passwords, aliases and credentials are made and changed in a
  dialog. A form under a list moved the list while it was being read, and a
  row that turned into a form made the page jump.
- An app password and a domain credential are shown in the dialog every other
  one-time secret uses, with a copy button, rather than in a banner that can
  be scrolled past.
- Removing an alias or a credential asks first. Both used to go on the click.
- Signing out everywhere asks in the dashboard's own dialog rather than the
  browser's, which was neither styled nor translated. Restarting and upgrading
  the server ask the same way.
- Mailbox rules move and are removed with the same icon buttons the folder
  list uses, and the tab has a heading like the tabs beside it.
- "Out of office" is "Auto reply", which is what it is when it is used to say
  a reply comes from somewhere else.
- The rail draws a rule under what is pinned to the top and another above
  Contacts, so the inbox, the folders, and what is about the mailbox rather
  than in it read as three lists instead of one long one. The rule under the
  pinned area is drawn whether or not anything is pinned, so the rail does not
  change shape the first time somebody pins a folder.
- Pinning is done on the Folders tab, beside renaming and removing, and the
  rail has no pin on its rows. A control that appeared only under the pointer,
  on a row whose whole job is to be clicked, was a second thing to aim at on
  every row and a thing a phone could not reach at all.
- The rail names the mailbox only when there is more than one to choose
  between. One mailbox named above its own folders was a heading that said
  nothing. The "Folders" heading over the list goes for the same reason: the
  rule above it already says where the list starts.
- Pinning a folder lifts it out of the tree rather than copying it. It used to
  appear twice, which made the rail longer the more of it you pinned. A pinned
  folder brings its own subfolders up with it and sits at the top level of the
  pinned area, whatever it was nested under.
- The button that unpins a folder is a pin with a line through it, in the rail
  and on the Folders tab. Both states used to be the same picture.
- Mailbox rules are a list of what each one does, and a rule is added or
  changed in a dialog. The tab used to be every rule open as a form at once,
  which is the wrong shape for the thing people come to it for: finding out
  where their mail is going. Turning a rule on and off and moving it up and
  down stay on the row, since those are what is done to a rule most often.
- The automatic reply is written in the editor the compose page uses, like the
  signature.
- A mailbox's signature is written in the editor the compose page uses, with
  the same Rich text and Plain text switch. It used to be two boxes side by
  side, one of them asking for HTML source — and the HTML one is what actually
  goes out, so leaving it empty quietly meant the signature appeared only on
  plain messages.

### Fixed

- A message is delivered into a mailbox once however many of a domain's
  aliases point at that mailbox. A domain with a catch-all into a mailbox and
  a named address into the same mailbox matched both for that address and put
  two copies in the Inbox. A message you address to yourself still arrives:
  being in Sent does not count as being delivered.
- Every message the server stores now belongs to a conversation. Only mail
  that arrived from outside had one; a message you sent, a draft, and a
  message a mail program appended over IMAP were all stored with no
  conversation, so a reply stood apart from what it answered.
- A message is decoded from the character set it says it is written in.
  Bodies were handed to the browser as they arrived, so a Japanese newsletter
  in ISO-2022-JP was a page of escape sequences, a Chinese one in GB2312 was
  nonsense, and a French one in Windows-1252 had a replacement character where
  every accent had been. Subjects were already decoded, because a header
  carries its character set in each encoded word while a body carries it once
  in the Content-Type — which nothing was reading.
- A message's own menu — download, headers, theme — sits at the end of the
  line that names the message rather than on a row of its own above it. In a
  conversation that was one row holding one button for every message in it.
- Archiving or deleting a conversation from Starred, or from a search across
  the mailbox, acted on every message of it wherever it was filed — including
  your own replies in Sent and an unsent draft. From a list that is not a
  folder, the row now stands for the message it shows.
- Opening a conversation from the Inbox no longer marks read the messages of
  it that are sitting in Junk or another folder.
- Marking a whole conversation unread left it looking read, because the two
  halves of the toggle were swapped.
- A conversation is ordered by when each message was written rather than by
  when its item was filed, so archiving the first message of a conversation
  no longer moves it to the top and renames the conversation after a reply.
- The IMAP settings — the host and ports a mail program is told to connect to
  for reading mail — were not among the sections written to the database, so
  they reset to the ports the process happens to bind every time the server
  restarted. A mail program set up from what the dashboard said would then
  stop connecting. The `imap` section is stored now, and a test walks the
  configuration to check that every section is.
- 183 lines of stylesheet had been pasted into the middle of a phone media
  query, which both broke the rule they landed in — long DNS record values
  stopped wrapping on a phone — and overrode the real rules at phone widths.
- A checkbox and its label on the auto reply tab and the single sign-on
  settings were laid out as a form field, one above the other, because they
  asked for a class that does not exist.

## [0.11.0] - 2026-09-08

### Added

- A server reached through something in front of it — a relay, a tunnel, a
  load balancer — can say so, under Server → Identity or as
  `server.externalAddresses`. The DNS advice then reads a mail server name
  pointing at one of those addresses as right, rather than asking for ever
  that it be changed to the address the server sees for itself, which would
  have stopped the mail.
- What a mail program is told to connect to for reading mail is settable, as
  the address for sending already was: an `imap` section with a host and the
  two ports, on the Setup page beside the sending one. A server behind a
  gateway listens on 10993 and is reached on 993, and the page used to hand
  somebody the port the process happens to bind.

### Changed

- The Setup page drops its "Getting mail flowing" checklist. Three of its
  four steps were already answered by the pages they pointed at, and the
  fourth could never be ticked.

## [0.10.0] - 2026-09-07

### Added

- The command line reaches the mailbox and access work by name rather than
  through `teanode api call`: `teanode mailbox` with `folder`, `rule`,
  `contact`, `device`, `autoreply` and `programs`, and `teanode group`,
  `teanode role` and `teanode audit`. A rule is written as
  `--when from:contains:@github.com --move GitHub`, and `mailbox rule apply`
  runs the stored rules over the mail already in a folder, which nothing
  could do before: a rule only ever filed what arrived after it.
- `ApplyMailboxRules` in the API: a mailbox's stored rules, run over a
  folder that is already filed. It moves, marks, flags and deletes as
  arrival does, and does not forward, because old mail is not sent again.
- Who may do what has its own place in the rail, beside Domains and Server,
  rather than four tabs inside the server's own page. The accounts and the
  groups are one page there: choosing a group narrows the people to its
  members, and membership is edited from either side.

### Changed

- A rule's `header`, `value`, `folderId` and `address`, and an out-of-office
  reply's `subject`, `text` and `html`, are optional in the GraphQL schema
  rather than required, so a client may leave out what it has nothing to
  say about instead of sending an empty string.

### Fixed

- A dialog fits the window it is on: a group with three lists in it was
  taller than a phone, with its title above the screen, its buttons below
  it, and nothing to scroll. A list of people is searched rather than
  scrolled past, and what is already chosen sits at the top of it.

## [0.9.1] - 2026-09-07

### Fixed

- The profile form sits like every other settings form: a heading and an
  intro line, the width cap on the form inside its card rather than on the
  card, and a saved notice where the others show one.

## [0.9.0] - 2026-09-07

### Added

- Mailboxes. Every account has one, the web UI opens on it, and an alias of
  kind "mailbox" delivers into it by reference: a message is stored once,
  however many folders hold it, and kept for as long as any does. Folders,
  flags, search over one folder or the whole mailbox with sender, recipient,
  subject, date and attachment filters, rules with a dry run, reply, reply
  all, forward, drafts whose attachments upload once with a progress bar, a
  signature, and an out-of-office reply with the protections that keep it
  from answering machines, lists or another mailbox that is also away.
  Folders nest to any depth, can be renamed and moved, and each kind has its
  own icon; the Inbox and Starred, every flagged message wherever it sits,
  stay at the top of the rail, and any other folder can be pinned up beside
  them. The list shows the sender's name; the reading pane shows the message
  as a mail program would, with download, headers and the undarkened
  original behind a menu; attachment names are searchable; contacts, kept
  from whoever you write to, have a page of their own; and every page fits a
  phone.
- IMAP, on port 993 and with STARTTLS on 143, so a mail program reads the
  same mailbox; and app passwords, one per device, which sign in to IMAP and
  to submission on port 587 with the mailbox's own addresses.
- Roles, groups and permissions. The management pages — every message, the
  queue, reports, domains, the server — are a mode behind "Manage" and show
  only what the signed-in person may do. Administrator, Operator and Member
  come seeded and all of it is editable; a group can be tied to a domain so
  its permissions reach only that far. Every change to a user, group, role,
  domain, alias, credential or mailbox is in the audit log.
- Single sign-on through an OpenID Connect provider, with a group's "IdP
  group" following the directory.
- `teanode-server user rescue`, which makes an account an administrator when
  nobody can.

### Changed

- A bare pattern on an alias that delivers into a mailbox is anchored when
  it is saved, `hello` becoming `^hello$`, because a mailbox's addresses are
  read back from its patterns. Patterns on other aliases are taken as written.
- Domains, aliases, credentials and users are rows managed one at a time
  rather than a configuration document written back whole; the
  `configuration` table holds settings only.
- A DMARC failure is refused only when the sender's policy says `reject`;
  under `none` or `quarantine` the message is accepted, scored, and — in a
  mailbox — filed in Junk when quarantined. Every reserved example domain
  publishes `reject` now, which had made a local server refuse every test
  message.
- `listen.imap` and `listen.imaps` are settings, editable on the server page,
  since the environment only describes a first run.

### Fixed

- The SPF line of a message's authentication results said the domain
  authorized the address whatever the verdict was; it now says what the
  domain's record actually said: allowed, refused, doubted, silent, absent
  or unreadable.

## [0.8.1] - 2026-09-07

### Fixed

- Two ways a legitimate message was refused on DKIM grounds with SPF passing.
  A verification *error* — the signer's key could not be fetched or read —
  was answered with a permanent 550; it is now recorded and left to DMARC and
  the spam filter. And with no DMARC policy, any non-passing signature
  refused the message, which bounced mail through Apple's private relay for
  carrying a second, broken signature beside a valid one; one valid signature,
  or SPF passing, is now enough. Eleven legitimate messages in six days.

## [0.8.0] - 2026-09-06

### Added

- Mail is scored for spam by a filter inside the server, so a deployment needs
  no second program for it. It reads what the server already established about
  a message — the SPF, DKIM, DMARC and ARC results, whether the sending host
  has a forward-confirmed reverse DNS name, the name it gave in HELO —
  consults public block lists over ordinary DNS, and applies a classifier
  trained on the mail you mark in the dashboard. Scores carry a breakdown of
  which check contributed what.
- `antispam.engine` chooses between that filter and an external SpamAssassin
  daemon. Leaving it empty is resolved rather than defaulted, so a deployment
  already talking to a daemon keeps talking to it.
- Marking a message as spam, or as not spam, in the dashboard. That is what
  teaches the classifier, and it says nothing until it has seen enough of both.
- `teanode-server config rules import` and `config rules show`, which load the
  published pattern rules into the database and report how much of a set this
  server can use. Off until `antispam.builtin.rules.enabled` is set, and there
  is no automatic download: fetching rules unattended means verifying the
  publisher's signature.
- `teanode settings set upgrade …`, which the schema accepted and the command
  line could not reach.

### Changed

- A delivery refused with a permanent 5xx reply is dropped rather than retried
  on the backoff schedule. A message Gmail had refused as unsolicited was being
  offered to Gmail again every few hours, each attempt costing reputation.
- A message's deliveries say how each one is handed on and where — forwarded
  to an address by looking up its mail servers, relayed to a configured host,
  or posted to a URL.
- The compose file no longer starts a spam daemon. It is behind a `spamd`
  profile for deployments that want one, so nothing in the default path
  depends on a third-party image continuing to exist.

### Fixed

- A domain with no spam threshold stored carried zero, which means "reject
  anything the filter has any opinion about". Harmless while scoring needed a
  daemon and was off; with scoring on by default it would have refused almost
  everything.
- `teanode settings set` named an input type the schema has never had, so it
  failed for every section, not just the one being set.

## [0.7.0] - 2026-09-06

### Added

- Read-only profiles: `teanode auth login --read-only`, `teanode auth set-read-only`, and `--read-only` or `TEANODE_READ_ONLY=1` for one command or one shell, refuse every change on this machine before it is sent. For handing the tool to a script or an agent that should be able to look but not touch. (#26)
- The client's exit code says what kind of thing went wrong: 2 for a command called wrongly, 3 for a change refused by read-only, 4 for something the server does not have, 5 for a refused token, 6 for a server that could not be reached. With `--json`, a failure is printed as JSON on standard error as well. (#26)

### Changed

- A command that would ask for confirmation refuses at once, with a `--force` hint, when standard input is not a terminal; `TEANODE_FORCE=1` answers for a whole shell. `teanode alias delete`, `credential delete`, `user delete` and `passkey delete` now ask first, like `domain delete` already did — a script doing those passes `--force`. (#26)
- A refused token, a missing message or delivery, and a typo in a `mail list` filter are now reported as what they are, rather than as the server's error value or an empty list. A list that stopped at `--first` says so on standard error. (#26)

### Fixed

- `teanode passkey list` showed the last-used address with a port after it; the port is no longer recorded. Revoking a token that is not the caller's said "session is not valid"; it now says the token was not found. (#26)

## [0.6.0] - 2026-09-06

### Added

- `database.sslRootCertificate`, and `sslrootcert` in `TEANODE_DATABASE_URL`, so a self-signed or private-authority PostgreSQL can be verified rather than merely encrypted. (#25)
- `docs/reference/deployment.md`: the compose deployment end to end, with upgrades, what to back up, and how to recover from a bad first start. (#25)

### Changed

- The connection to PostgreSQL is encrypted and verified. The compose file generates a certificate for it and starts PostgreSQL serving TLS, and the generated `TEANODE_DATABASE_URL` asks for `sslmode=verify-full` rather than `sslmode=disable`. (#25)
- `config env` says which variables to delete once the server has started, and the generated file explains why keeping them is a trap. (#25)

### Fixed

- The compose deployment could not be brought up from nothing. The SpamAssassin image it named had been deleted from Docker Hub, and compose pulls every service before starting any of them, so `docker compose up -d` failed outright. It now names a maintained image, pinned. (#25)
- `config env` wrote a data directory that the compose file does not mount, so a first start either could not create it or wrote keys, certificates and the spool into a container that the next upgrade discarded. The generated file now matches the volume. (#25)
- The compose file creates the data directory and gives it to the uid the server runs as. Docker creates a missing bind-mount source owned by root, which the server, running unprivileged, then could not write to. (#25)

## [0.5.1] - 2026-09-06

### Changed

- The sign-in form shows "Sign in with a passkey" only on a server that has passkeys turned on. (#24)
- The sign-in form no longer shows a command for adding an account; the getting-started guide's new "If you are locked out" section has the right ones. (#24)

## [0.5.0] - 2026-09-06

### Added

- The dashboard suggests adding a passkey, once, to an account that has none on a server that offers them. **Not now** hides the suggestion in that browser. (#23)

## [0.4.3] - 2026-09-05

### Fixed

- The Upgrade button installed the command-line client over the server. It
  refused to start, the running server carried on unaffected, and the
  dashboard reported that the upgrade did not finish — so nothing was lost,
  but self-upgrade has not worked since v0.3.0, when the client and the server
  became two programs. Because the code doing the upgrading is the code that
  was wrong, this version has to be installed by hand once; after that, and
  after removing `/var/lib/teanode/upgrade/pending` on an instance that
  already tried, the button works again. (#22)

## [0.4.2] - 2026-09-05

### Fixed

- The dashboard's mail list could fail to load the "opened" column when one of
  the messages it was showing had just been deleted by the retention sweep.
  Nothing was lost and the server was never at risk — the request failed and
  reloading fixed it — but it recurred for as long as the list was open. (#20)
- Log lines from the outbound SMTP client — everything about delivering a
  message to another server — were labeled `smtpd`, the name of the listener
  that receives mail, because the package declared its logger under the wrong
  name. They are labeled `smtpc` now. If you grep your logs for delivery
  problems, that is the word that changed. (#20)

## [0.4.1] - 2026-09-05

### Fixed

- The version card shows the release notes for the newest release, formatted
  as a changelog rather than as raw text, and shows them whether or not that
  release is newer than the one running. They were only ever displayed when an
  upgrade was available, which meant never on a server that was up to date or
  ahead. (#19)

## [0.4.0] - 2026-09-04

### Added

- Every setting in the configuration except the database connection can now be
  read and changed from the dashboard and the command line: the message size
  and recipient limits, greylisting, the sign-in rate limits and trusted
  senders, the DNS resolver and check interval, the session lifetime, the
  passkey relying party, the listen addresses, the server's own name, mail
  server names and log level, the message directory and spool retention, the
  GeoIP database, and the ACME contact address, challenge, directory and
  certificate files. Secrets are never returned. Settings that only take effect
  on a restart say so where they are edited, and the listen addresses ask for
  confirmation before saving. (#18)

### Changed

- A domain is one page with tabs — Overview, Settings, Aliases, Credentials,
  Templates — each with its own address, so any of them can be linked to,
  reloaded and reached with the back button. Aliases and credentials are one
  click from the domain instead of four screens down its settings page. Old
  links to `/domains/<id>` and `/domains/<id>/settings` redirect. (#18)
- The Server page's tabs are grouped around the question each answers, and the
  tab that was called DNS is Certificates. `/server/dns` redirects. (#18)
- `Remove` at the end of a row is a trash icon; a long DNS value is clamped to
  its line with a button that copies the whole of it. (#18)

### Fixed

- The last row of every list sat flush against the bottom of its own card. (#18)
- Explanatory text ran the full width of the window in some places and stopped
  at a readable measure in others, and a card could be three times as wide as
  the writing in it. (#18)
- Navigating between two domains could show "Failed to fetch" over a page that
  had loaded correctly. A dropped connection is also retried once now, which a
  browser will not do for a POST. (#18)
- Moving between a domain's pages briefly flashed "Domains" as the page
  heading. (#18)

## [0.3.1] - 2026-09-04

### Fixed

- A server running a build made from a checkout — `0.2.0-7-g8519250`, what
  `make build` stamps in when the commit is not exactly on a tag — is offered a
  release that has overtaken it. It was told about none: the version card said
  the newest release was available, which reads as up to date, and there was no
  button to press. The tag such a build was made past is still not offered, and
  a server already on one has to install this release by hand before the
  dashboard can do it for the next. (#17)

## [0.3.0] - 2026-09-04

### Added

- `teanode auth login --url https://mail.example.com` signs the client in from
  a browser: the dashboard opens, the operator presses Authorize, and the
  token comes back to the command over a loopback connection on the
  operator's own machine, tied to a nonce the page has to echo. The result
  is a profile in `~/.config/teanode/profiles.json`, one per server, with
  `auth list`, `auth switch`, `auth status` and `auth logout`, which revokes
  the token. `--profile` and `TEANODE_PROFILE` pick another for one command.
- A command for every part of the API: `domain`, `alias`, `settings`,
  `server`, `upgrade`, `session`, `passkey`, `mail`, `delivery`, `report`,
  `template` and `layout` join `user`, `token`, `credential` and `dkim`, each with
  `list`, `get`, `create`, `update` and `delete` where the API has them and
  the verbs particular to the resource — `alias match`, `domain check`,
  `mail send`, `template render`, `delivery pending`, `server restart`.
  Tables by default, `--json` everywhere. `teanode api` remains for whatever
  is added later.
- The dashboard's `/cli` page, which the client opens to sign in. It is the
  one page allowed to connect to a loopback address.
- A macOS build of the client in each release.

### Changed

- The server is `teanode-server`; `teanode` is the client. `teanode run`,
  `teanode config …` and `teanode tls …` are `teanode-server run`, `config`
  and `tls`, and `teanode user --offline` is `teanode-server user`. The
  image ships both, so `docker compose exec teanode teanode user list` still
  works. A systemd unit or a script that starts the server has to say
  `teanode-server`.
- The client no longer reads `~/.config/teanode/token`; a token kept there
  is saved as a profile with `teanode auth login --url … --token -`.
  `TEANODE_URL` and `TEANODE_TOKEN` still bypass profiles for scripts.
- `teanode user add` and `credential add|remove` keep working as aliases of
  `create` and `delete`; `credential delete` takes the identifier alone.
### Added

- `teanode auth login --url https://mail.example.com` signs the client in from
  a browser: the dashboard opens, the operator presses Authorize, and the
  token comes back to the command over a loopback connection on the
  operator's own machine, tied to a nonce the page has to echo. The result
  is a profile in `~/.config/teanode/profiles.json`, one per server, with
  `auth list`, `auth switch`, `auth status` and `auth logout`, which revokes
  the token. `--profile` and `TEANODE_PROFILE` pick another for one command. (#15)
- A command for every part of the API: `domain`, `alias`, `settings`,
  `server`, `upgrade`, `session`, `passkey`, `mail`, `delivery`, `report`,
  `template` and `layout` join `user`, `token`, `credential` and `dkim`, each
  with `list`, `get`, `create`, `update` and `delete` where the API has them
  and the verbs particular to the resource — `alias match`, `domain check`,
  `mail send`, `template render`, `delivery pending`, `server restart`.
  Tables by default, `--json` everywhere. `teanode api` remains for whatever
  is added later. (#15)
- The dashboard's `/cli` page, which the client opens to sign in. It is the
  one page allowed to connect to a loopback address. (#15)
- A macOS build of the client in each release. (#15)

### Changed

- The server is `teanode-server`; `teanode` is the client. `teanode run`,
  `teanode config …` and `teanode tls …` are `teanode-server run`, `config`
  and `tls`, and `teanode user --offline` is `teanode-server user`. The
  image ships both, so `docker compose exec teanode teanode user list` still
  works. A systemd unit or a script that starts the server has to say
  `teanode-server`. (#15)
- The client no longer reads `~/.config/teanode/token`; a token kept there
  is saved as a profile with `teanode auth login --url … --token -`.
  `TEANODE_URL` and `TEANODE_TOKEN` still bypass profiles for scripts. (#15)
- `teanode user add` and `credential add|remove` keep working as aliases of
  `create` and `delete`; `credential delete` takes the identifier alone. (#15)

## [0.2.0] - 2026-09-04

### Added

- **The server says when a new version is out, and installs it.** The Server
  page shows what is running, what has been released, the notes that came with
  it and a link to the release, and a button that installs it: downloaded,
  checked against the checksums published with it, put in place, and the server
  restarts into it — no supervisor needed, because the process replaces its own
  image once everything has been drained and closed. `upgrade.automatic` does
  the same on a schedule, off until you turn it on, optionally confined to an
  hour of the day by `upgrade.window`. (#3)
- **The dashboard notices when it has gone stale.** A yellow refresh button
  appears at the top of the rail when the server has been upgraded under the
  page you are looking at, and a dot appears on Server when a release is
  waiting. (#3)

### Changed

- **An older binary no longer reverts a newer one's migrations without being
  asked.** This program undoes migrations it does not recognize, which is how a
  deliberate downgrade works — and it cannot tell one from an upgrade that
  crashed on startup, a second instance that never got the upgrade, or somebody
  pulling last week's image to test something. A start that meets a migration
  it does not have now refuses: nothing is migrated and nothing is opened, and
  the message names the migrations, says what reverting would cost, and gives
  `TEANODE_ALLOW_MIGRATION_REVERT=true` for a downgrade you actually want. (#3)
- **Setup, Integrations and Server are one page.** They were three rows in the
  rail for one subject — what this server is, what it talks to, and which
  version it is running — which made you choose between them before knowing
  which one held the thing you wanted. They are tabs of `/server` now, Setup
  first and About last, and the old addresses redirect. (#3)

## [0.1.2] - 2026-09-03

### Changed

- `deploy/docker-compose.yml` pulls `ghcr.io/ziyan/teanode` rather than naming
  a locally built image, so `docker compose up -d` works on a machine that has
  never built this. `docker compose build` still builds the checkout. The tag
  is `latest` and the comment beside it says to pin a version: an upgrade to a
  mail server should be a thing you did, on a day you chose. (#2)

## [0.1.1] - 2026-09-03

### Fixed

- The account menu opens on a phone. It is drawn at a layer below the
  navigation rail, and on a narrow screen the rail is an overlay rather than a
  column — so the menu opened behind the rail that had just been tapped:
  invisible, with nothing on it reachable. (#1)
- The row of tabs on a message no longer runs off the side of a phone. It
  scrolls sideways instead, and the link that downloads the `.eml` is not
  offered there: a phone has little use for the file, and in a scrolling row it
  sat past the end where nobody would find it. (#1)
- Lists in the dashboard stack on a phone rather than putting a button beside a
  paragraph and leaving each of them a column four words wide. (#1)
- Every chevron in the breadcrumb has the same air on both sides. The gap fell
  on one side only, so the trail read as `Domains> example.com> Templates`. (#1)

## [0.1.0] - 2026-09-03

First open-source release. TeaNode began as the private backend of a hosted
service; this release turns it into something anybody can run for their own
domains. Almost everything below is a consequence of that.

### Fixed

- A domain can be changed one setting at a time. The domain name was a
  required field of `DomainParameters`, so the schema refused every update
  that did not carry it — before the resolver, which has always treated it as
  optional, saw the request. The dashboard sends only what it is changing, so
  saving the mail server names and moving the signing selector both failed,
  and the failure reached the operator as a button that did nothing.

- `domains[].mailServers` is written to the database. The reading half of the
  domain row mapping had the field and the writing half did not, so a domain
  configured with names of its own kept them until the configuration was next
  saved. A deployment could look correct while storing nothing, by deriving
  the same names for another reason.

- A per-message picture address is not cacheable. It set `no-store` and then
  the code that writes the bytes set a year of caching over the top of it. A
  CDN in front of the server duly kept a copy, after which the first fetch is
  counted and every one afterwards is answered by somebody else — which an
  operator reads as nobody having looked again.

- `POST /api/v1/send/{domain}/{template}` can be called again. The
  authentication middleware turned it away for having no session before the
  handler could check the credential it was called with, so it answered
  "not logged in" on any server with an account — which is every server.
  It is let through by path, the way the GraphQL endpoint is, and checks
  its credential itself.
- A message the server composes carries `MIME-Version`, wraps its base64
  at 76 columns rather than writing a part as one line longer than SMTP
  allows, and has a text part or an HTML part only when there is one: a
  `multipart/alternative` with an empty half is a message some clients show
  as blank.

- The port shown beside a new credential is the one a mail client can reach,
  not the one the process binds. Those are the same thing until something
  forwards one to the other — a container publishing 10587, a firewall taking
  587 — and then the dashboard was handing somebody a number nothing answers
  on. `smtp.submission` sets what to advertise, host and port, and both are
  editable on the Setup page; leaving them empty keeps the old behavior of
  following the server.
- The Setup page no longer describes settings as living in `teanode.yaml` and
  being reloaded with a HUP signal. Neither has been true since configuration
  moved into the database.

- Links in a message can be clicked. The sanitizer had been putting
  `target="_blank"` on every link it kept since it was written, but the frame
  showing the message was sandboxed with `allow-same-origin` alone — and a
  browser silently drops a `_blank` click without `allow-popups`. Nothing
  reported an error; the link simply did nothing. The frame now also allows
  the opened tab to escape the sandbox, because a link that "works" and lands
  on a page with no scripts and no origin is worse than one that does not
  open. Scripts, top navigation and forms are still refused, so a message
  cannot run code, cannot navigate the dashboard away from under the reader,
  and cannot submit anything.

- Every page under `/settings` names itself in the breadcrumb and the tab
  title. The settings list already described itself as the one place a surface
  is declared, and the breadcrumb was documented as reading it, but nothing
  did: each page had to remember, and five of the six did not.
- A credential created through the dashboard can send mail immediately. The
  lookup tables are built on first read, and the new store did not mark them
  stale after a change, so a create — which reads the configuration to check
  for a duplicate before appending — left the new credential invisible to
  every lookup until the process restarted. Submitted mail was refused as
  "Invalid credentials" while the credential sat plainly in the configuration.
- Mail to a domain served by this same server is refused as a loop. The check
  compared the domain's MX records against `server.name`, and the MX records
  the dashboard asks an operator to publish name `server.mailServers` — a
  separate list. Wherever the two differ, which is the arrangement the panel
  itself recommends, nothing ever matched and the mail went round.
- The address records asked for are the ones the MX names, not `server.name`.
  With `server.mailServers` set those are different, and the page was asking
  for a record on a name nothing pointed at while not checking the names that
  mattered.
- An AAAA record is marked optional rather than missing. A server reachable
  over IPv4 alone is correctly configured, and coloring it the same as a
  missing MX teaches the reader to ignore the color.
- A catch-all alias can be created again. An empty pattern is a catch-all —
  the configuration layer, the documentation and every existing deployment
  read it that way — but the API refused it as a missing value, while allowing
  an alias to be *edited* into one. The form now says an empty box catches
  everything else, rather than leaving it to be guessed.
- STARTTLS is only advertised when there is a certificate to complete it with.
  A server that has not obtained one yet — the first minutes of a new
  deployment — offered it anyway, and a sender that took the offer failed the
  handshake. Some retry immediately without encryption, so the mail arrived in
  plaintext and nothing recorded that it had.
- A published DKIM key is recognized when it omits the version tag. RFC 6376
  makes `v=` recommended rather than required, defaulting to DKIM1, so a
  record of the form `k=rsa; p=…` is valid and every verifier accepts one.
  The dashboard did not, and reported working keys as needing to be changed —
  which is worse than saying nothing, because it asks somebody to edit DNS
  that was already correct.
- A dns-01 certificate order waits for the challenge record to appear before
  asking the certificate authority to look for it. The wait polled a list of
  nameservers that is optional to configure, and when it was left empty the
  wait was skipped entirely — so every order failed. Unset now means "look up
  the zone's own nameservers", which is what the code always claimed to do.
- A failing certificate order gives up instead of retrying forever. Combined
  with the above it produced a new order every second or so, which is the
  fastest possible route to a certificate authority's failed-validation limit.
  Three attempts, backing off, then it waits for the next scheduled run.
- An unclaimed server no longer answers everything. It used to open the whole
  API while no account existed, so anyone reaching a freshly started server
  could read its domains, aliases and signing selectors, and then claim it.
  Creating the first account still works; nothing else does until somebody has.
- The container runs as an ordinary user rather than root, keeping only the
  capability to bind the low ports. **Upgrading:** the mounted configuration
  and data directories were created by root and have to be given to uid 65532
  once, with `chown -R 65532:65532`, or the server cannot read them.
- Every known vulnerability the code could reach is gone: the build now
  requires Go 1.25.14 and five dependencies moved forward. The one that
  mattered was reachable before authentication — a remote sender could spend
  the server's CPU through the address parser on any `RCPT TO`.
- A failed SMTP authentication no longer writes a working credential to the
  log. The error named the password that would have been accepted, and the
  client chooses the half the server does not derive, so one rejected login
  plus read access to a log file yielded a usable credential. Token
  verification had the same shape. Both now compare in constant time and say
  only that the credential was invalid.

### Added

- **Pictures in a template, served from your own domain.** Upload a picture in
  the layout or template editor and it is stored — on disk, and in the object
  store as well when one is configured — with a row in `media` holding what it
  is and which domain it belongs to. The editors insert it; the preview shows
  it; a megabyte is the limit; and only PNG, JPEG, GIF and WebP are accepted,
  decided by reading the bytes rather than believing the name. SVG is refused
  on purpose: it is a document that can carry script, and it would be served
  over HTTPS from your own domain.

- **Whether a message has been looked at.** Every picture in a message sent
  from a template gets an address of its own, under the sending domain, and a
  fetch of it is recorded — first time, last time, how many times, and from
  where. The mail list has a Pictures column and the message's page has a card.
  Both say what the number is worth: a mail program asked for a picture, which
  is neither "somebody read this" nor, when it is absent, "nobody did". Apple
  Mail fetches every picture before the recipient sees anything; most programs
  fetch none until the reader asks. It is a floor with false positives in it,
  and the dashboard says so where the number is.

- **`domains[].linkHost`, the name that serves a domain's pictures.** Where
  mail arrives and where HTTPS answers are different questions. A mail server
  name resolves to a host whose port 443 may belong to something else
  entirely, and then the mail is delivered, signed and aligned while every
  picture in it is broken — a failure that happens in the reader's mail
  program and is invisible from the server. Empty still means the first mail
  host, which is right when this server answers there. The name has to be
  under the domain: an address in somebody else's domain tells every reader
  who runs the server.

- **Writing and sending mail from the dashboard.** New message, on the Mail
  page, sends as any address at one of your domains: from a template with its
  variables filled in, or written there in rich text or plain text, with
  attachments. The message is signed with the domain's key, recorded under
  Mail like anything a credential submits, and the page links to it once it
  has gone. Behind it is a `SendMail` mutation, so the command line client
  can do the same.

- **Templates and layouts in the dashboard.** Each domain has a Templates
  page listing its templates and the layouts they sit in; each opens in an
  editor with a preview rendered by the server, with sample values for the
  variables it reads. The variables are reported by the API too
  (`Template.variables`), and `RenderTemplate` and `RenderLayout` preview
  content that has not been saved.

- **Templates and layouts in more than one language.** A template keeps its
  name and carries a translation of its subject and content per locale;
  a layout does the same for its content. Sending names a locale — the
  dashboard's language select, `"locale"` in the send endpoint's body, or
  the `locale` argument of `SendMail` — and the closest translation is
  used: `zh-CN` finds `zh-CN`, else `zh`, else any Chinese, else the
  default. The message says which in `Content-Language`. Migration
  `0006_translation` adds the two tables and a `locale` column to each of
  `template` and `layout`; a template with no translations behaves as
  before.

- **Signing in with a passkey.** WebAuthn: the server sends a challenge, an
  authenticator signs it, and the server checks the signature against a public
  key stored at registration. The private half never leaves the phone, laptop
  or security key, so there is no shared secret to leak, phish or reuse — and
  a copy of this server's database is not a set of working credentials, which
  is the one thing a password table can never say.

  Discoverable credentials, so no username is typed: the browser offers
  whichever passkeys it holds for the site. Off by default, because WebAuthn
  binds a credential to an origin permanently and a passkey registered against
  a name that is about to change can never be used again. Settings →
  Passkeys registers and removes them, up to `passkey.maximumPerUser`.

  Half-finished ceremonies wait in the process by default and in Redis when
  one is configured, which is what makes this work behind a load balancer:
  WebAuthn is two requests and the browser has no reason to come back to the
  instance it started with. `deploy/docker-compose.yml` has a Redis in the
  cluster profile. Nothing durable is kept there — keys that expire in five
  minutes and are deleted as they are read, so one challenge answers exactly
  one attempt.

- **A content security policy** on the dashboard, and the standard headers
  beside it. `default-src 'self'`, with `script-src` naming the hash of the
  one inline script the page ships — computed from what is embedded rather
  than written down, so editing the script cannot leave a stale hash behind.
  It is the third layer under the mail a stranger sends, after the sanitizer
  and the sandboxed frame, and the one that holds if either has a hole.

- **Remote images in a message are fetched by the server**, once the reader
  asks for them. Letting the browser fetch them hands the sender the reader's
  address, user agent and the exact moment the message was opened, which is
  what a tracking pixel is for; through the server they learn only that the
  mail server looked. It is also what lets the policy above say
  `img-src 'self'` and mean it.

  The address comes out of mail written by a stranger, so the fetch is
  guarded: http and https only, no credentials in the URL, every address
  actually dialled checked against the loopback, private, link-local and
  reserved ranges — including the ones a redirect causes, which is where this
  check usually has a hole — and the reply served as an image or not at all,
  capped and timed out.

- **A Profile page**, where an account's name, the username it signs in with,
  and its notification address can be changed. Renaming takes the sessions,
  API tokens and passkeys with it, so nothing has to be signed in again.

- **DMARC reports open.** The list answered "is anybody forging me, and is it
  working"; a report now opens to show who reported it, the policy they saw,
  and what they did with each batch of mail from each source — everything that
  was already parsed out of the XML and never shown.

- **An outgoing relay**, for the deployment whose connection blocks outbound
  port 25 — which is almost every domestic ISP, and many hosting providers.
  Outgoing mail is handed to one mail server on a submission port instead of
  being delivered by MX lookup: 587 and 2525 with STARTTLS, 465 with TLS from
  the first byte. Settings → Integrations has presets for Gmail, SES, Postmark
  and Resend, which fill in the host, port and encryption.

  The relay connection is checked, unlike delivery to a stranger's MX: the
  certificate is verified against the host, and a relay that will not encrypt
  is refused rather than fallen back from. There is a name to check and a
  password about to be sent, so accepting any certificate would mean handing
  that password to whoever answered. `security: none` is refused outright when
  a password is set.

  This is also how the server sends through a provider. SES, Postmark and
  Resend all offer SMTP endpoints, so there is nothing provider-specific to
  configure and the message arrives carrying the DKIM signature this server
  already applied. Their HTTP APIs are not equivalent: only SES accepts a
  built message as-is, and Postmark and Resend take decomposed fields, so
  routing through those would mean re-signing by them.

- **Sessions are rows**, so one browser can be signed out without touching the
  others. A session used to be a cookie carrying a username, an expiry and a
  signature over both, with the server keeping nothing — which is why the only
  way to end one was to rotate the signing key, ending every session on the
  server, for everybody. Settings → Sessions now lists the browsers signed in
  to an account, marks the one you are reading it from, says where each was
  last used, and ends them one at a time. "Sign out everywhere" still exists
  and now means this account rather than all of them.
- **API tokens are rows too**, and record when each was last used and from
  where. They used to live inside the account in the configuration, which meant
  writing "last used" would have rewritten the whole configuration and had
  every instance reload it. When a token was last used is data, not a setting.
- A revoked session or token is kept for thirty days, marked revoked, so the
  list can say what happened to it rather than the row silently disappearing.
  An hourly sweep removes those and anything long expired — scheduled, not
  merely written.

- **Settings → Server**, and the API behind it. A dashboard that warns a
  restart is needed should be able to do it, rather than sending the operator
  to a terminal. `GetServerStatus` says which instance you are talking to,
  which build it is running, how long it has been up, and which settings have
  changed that it is not using yet; `RestartServer` ends the process so the
  supervisor starts a new one. The page names what it thinks will start it
  again — a container, systemd, or nothing it can see — and warns in the last
  case, because that is the operator for whom restarting means staying down.
- **Settings → Integrations**, which is the first user interface for settings
  the API has been able to change since it was written: the object store, the
  Route53 solver, and the two scanners. A secret is shown as set or not set
  rather than read back, an empty box leaves it alone, and clearing one is a
  separate deliberate act.
- The object store endpoint and path style are settings the API can change.
  They existed in the configuration but not in the API, so a self-hosted store
  could only be pointed somewhere by exporting the configuration, editing it
  and loading it back — which is what had to be done to this deployment.

- A page for DMARC aggregate reports, which were being received and parsed and
  then shown nowhere. It answers the question the reports exist to answer — who
  is sending mail as one of your domains, and did the receiver believe them —
  with the sender's address and reverse DNS, whether anything aligned, and what
  the receiver did about it. Listing them no longer requires naming a domain
  first, because "is anyone forging me" is not a question about one domain.
- `server.mailServers` names the hosts mail arrives at, so a domain can be
  asked for a pair of MX records rather than one. A deployment reached at
  `mx1` and `mx2` no longer has every domain reported as having the wrong MX,
  and a server can be moved later without twenty five zones changing. Leave it
  unset and nothing changes: the MX record names the server, as before.
- Authentication is rate limited, per address, on the submission port and on
  the dashboard. Verifying an SMTP credential is an HMAC and a comparison, so
  without a limit an address could guess as fast as the network allowed; the
  dashboard's bcrypt hash made each guess expensive for the server too. Tune
  with `smtp.authRateLimit` and `smtp.authRateBurst`, or set either to zero to
  turn it off.
- The deployment test speaks GraphQL, and runs to the end. It had been calling
  three REST endpoints that no longer exist, so it failed at onboarding and
  never reached the checks that matter: receiving mail on port 25, the ARC
  seal on a forwarded message, DKIM signing, submission with a credential, and
  that all of it survives a restart.
- `docs/getting-started.md` and `docs/configuration.md`, which the README has
  been promising. The first walks from nothing to mail arriving, including the
  outbound port 25 blocking that decides whether a host is usable at all; the
  second documents every configuration field, with a check that fails when a
  new one arrives undocumented.
- The secret guard checks every hostname in the tree against a list of what is
  allowed, rather than a list of what is forbidden. A deny list only catches
  the names somebody thought to add; this catches an operator's own domain
  wherever it lands, including in a comment or a test fixture.
- One configuration file, `teanode.yaml`, holding everything an operator sets,
  including each domain's DKIM signing key. It is re-read on `SIGHUP` and
  rewritten by the dashboard.
- A signing key is generated for every domain the moment it is created, and
  the dashboard shows the exact DNS records to publish, key value included.
  Nobody has to know DKIM exists before their mail is trusted.
- The server works out its own external IPv4 and IPv6 addresses and puts them
  in the DNS guidance, so the record for the mail host says the address to use
  rather than leaving the operator to find it.
- Certificates without a cloud account: ACME `http-01` by default, with
  `tls-alpn-01` for hosts where port 80 is blocked, and `dns-01` via Route53
  kept for wildcards.
- A dashboard compiled into the binary, which renders a message as a message —
  authentication verdicts, delivery attempts, and the body with scripts
  stripped and remote images blocked until asked for.
- Dashboard authentication: users in the configuration file with bcrypt
  hashes, and a signed session cookie.
- Local storage for received messages, so a delivery can be retried after a
  restart and the dashboard has something to show. S3 becomes an optional
  mirror rather than the only copy.
- `teanode config init`, `config validate`, `config show`, `config import`,
  `dkim`, `tls self-signed`, `password`, `credential`, `user` and `token`
  commands.
- `teanode api`, which reaches every operation the server offers by reading
  the schema from it: `api list`, `api describe`, `api call` with `name=value`
  arguments, and `api graphql` for a query written by hand. Output is JSON, and
  the typed commands take `--json` too.
- API tokens, so the command line tool can administer a server over the
  network with `--url`. A token belongs to an account and acts as it; removing
  the account revokes it. On the server itself no token is needed.
- AWS credentials can live in `teanode.yaml` for Route53 and S3, instead of a
  shared credentials file or the ambient chain. They are never returned by the
  API, and `config show` redacts them along with every other secret.
- `make dev`, which brings up a development server that cannot send mail.
- `make test-deployment`, which brings the whole stack up in Docker — the
  production image, PostgreSQL, a DNS server answering for .test, and a mail
  sink — and proves it end to end: migrations, onboarding, tokens, the command
  line client over the network, a message received on port 25 and forwarded
  with a verifiable ARC seal, submission over STARTTLS delivered by MX lookup,
  survival of a restart, and that no secret is printed. It found three of the
  bugs listed below.
- The dashboard speaks English, Simplified Chinese and Japanese, picked from
  the browser's language and changeable from a control beside the appearance
  one. No i18n library: lookup and substitution is forty lines, and the
  catalogs are typed against the English one so a missing key does not
  compile. `make check-catalogs` catches what types cannot — a translation that
  dropped a placeholder, or one that was never translated.
- An appearance setting in the dashboard: auto, light or dark. Auto follows
  the operating system and is the default; the other two are for when it is
  wrong. The choice is applied before the page paints, so it does not flash
  the other theme first.
- A domain overview at `/domains/<id>`: whether its DNS is published and when
  it was last checked, how much mail it has received and when the last arrived,
  and what is configured — with a link to the mail list already narrowed to
  that domain.
- An aggregation pipeline on the list queries, in the shape used elsewhere in
  the fleet: a list of stages, each exactly one of a match, a sort, or a
  distinct, applied in order. Filtering and ordering happen in the database
  rather than over whatever the browser fetched, and `CountMailsBy` answers
  what a filter menu needs — the values a column takes and how many rows
  carry each.
- Column sorting in the dashboard's tables: ascending, descending, and back
  to the table's own order.
- A domain publishes its mail records under its own names. The MX names
  `mx1.<that domain>` rather than a name in whichever domain the server is
  called after, the bounce and report subdomain gets an MX of its own instead
  of an alias to the server, and the address records for those names are on
  that domain's page because they are that domain's to create. Pointing every
  domain at one name worked, and published in each of them the name of a
  different one: look up the MX of any and you learn the set. Nothing has to
  change on an existing installation — an MX naming the server's own hosts, or
  a bounce name still aliased to it, is still correct, and is still checked as
  correct.
- Every domain has a signing key of its own, and publishes it at its own name.
  A domain that arrives without one — from a configuration file written by
  hand, from an import, from an older database — is given one on the next
  start, and told in the log where to publish it. A key already there is never
  replaced: it matches a record already published.
- One table component behind the mail list and the queue: per-column filters,
  pagination, and timestamps as "12 hours ago" with the exact time, zone
  named, on hover.
- `smtp.requireReverseDns`, on by default. Turn it off where this server does
  not see the real client address — behind a load balancer, or on a private
  network — because there the check refuses everything.

### Changed

- **A row that goes somewhere is the target, not the one link inside it.** The
  mail list, the queue, the reports and the domains are lists of things you
  open; the link in each row stays for the keyboard and the middle button.

- **A message says what happened to it.** The page opened with the subject and
  the sender, which are the two things the reader already knew — they clicked
  the row. It opens with the verdict and a sentence saying what became of it,
  and carries what was fetched and thrown away: the TLS version, the HELO, the
  Message-ID, where the sender is, the DSN the far end returned.

  Authentication was a row of tags reading "SPF pass DKIM pass", enough to
  know nothing went wrong and never enough to work out why something did. Each
  check is a row now: the mechanism, the verdict, and what was examined — the
  key that signed, the address SPF authorized, the policy DMARC found, the
  rules the spam filter matched. The markup behind the rendered view has a tab
  of its own, highlighted.

- **Accounts are keyed by an identifier rather than by their username**, and
  the table is `user` rather than `operator`. A key that changes is not a key:
  sessions and API tokens named an account by a string a rename would have
  invalidated. They point at the identifier now and cascade from it. `setting`
  became `configuration`, which is what it holds.

- **The rail carries the server's settings beside Domains**, and the account's
  own behind your name at its foot — where opening Settings swaps the rail for
  them. There is no bar across the top any more: what was on it was a control
  belonging to the rail and two menus belonging to the reader, and what was
  left was a 56-pixel band with a rule under it.

- **The filter fields open from a control** rather than sitting under every
  header permanently, where they were the widest thing on the page and used on
  a fraction of visits.

- **Nothing draws "loading…" for the first quarter of a second.** A query on a
  local network answers in less than that, and the word was a flicker on every
  navigation.

- **"Replace the key" is gone from a domain that signs with the primary's
  key.** Such a domain publishes a CNAME rather than a key of its own, and
  replacing it would have given it a key nobody had published. It offers to
  split off instead, and says what that changes.

- **The dashboard follows a quieter design language**: color only where it
  means something. The rail is a warm gray against a
  white page, the row you are on is a raised pill rather than a highlight, and
  what you press is near-black — inverting to near-white on dark rather than
  dimming. Group labels are sentence case rather than small caps, table heads
  are a quiet label rather than a shout, the zebra stripe is gone in favour of
  the rules that were already there, and prose stops at eighty characters.

  The rail carries its groups under their own labels, keeps the way into
  settings and who you are at its foot, and swaps itself for the settings
  navigation once you are in there — so the six settings surfaces are
  reachable from each other rather than only from a hub. Each page now names
  itself in a heading at the top of its own content, and the breadcrumb above
  shows only how you got there.

  The accent is no longer the mark's green. It was on every button, link and
  active row, which meant none of them meant anything; the green now belongs to
  the logo alone, and green, red and amber are kept for state — a record
  published, a delivery failed, a certificate nobody can see.

- Configuration lives in PostgreSQL rather than in `teanode.yaml`, so that
  more than one instance can run against it. The file could not be shared: a
  server held the whole of it in memory and rewrote it from memory on every
  change, so a second instance would not see a domain added on the first and
  would overwrite its changes at the next save. Two things stay outside, in
  the environment, because they cannot be kept in the database they describe
  or must differ per process: `TEANODE_DATABASE_URL`, and `TEANODE_INSTANCE_ID`
  — which the usage counters are keyed by, and which two instances sharing
  would lose each other's counts. `teanode config env` writes a starting
  point, `teanode config init` sets an empty database up from it, and
  `teanode config import` loads an existing `teanode.yaml` in, carrying
  identifiers, signing keys, the server secret and the session key across
  unchanged. `teanode config export` writes one back out.
- Session cookies and API tokens are identifier, secret and a signature over
  both, signed with different keys so a cookie cannot be presented as a token.
  Only a hash of the secret is stored, so a copy of the database is not a set
  of working logins. Every existing token stops working and has to be reissued;
  the format changed and there is no way to write a row that would accept an
  old one.
- Last-used is recorded at most once a minute per credential, guarded in the
  `WHERE` clause rather than in memory, so a dashboard left open on its refresh
  timer costs one row update a minute rather than one per poll — and two
  instances cannot move the column backwards.
- Stored settings are YAML, in a text column, not JSON in a `jsonb` one. A
  server secret is 32 bytes from `crypto/rand`, so most are not valid UTF-8
  and roughly one in eight contains a zero byte. `jsonb` refuses a NUL
  outright, and `encoding/json` quietly replaces an invalid byte with the
  replacement character — which would have invalidated every SMTP password on
  the server without saying anything. YAML writes such a string as `!!binary`,
  which is also what an exported file holds, so the two forms cannot drift.
- Concurrent configuration changes are resolved rather than lost. A write
  carries the version it was based on, one row is taken `FOR UPDATE` for the
  length of it, and a change that lost the race is re-applied to the newer
  configuration rather than merged into it. Instances notice a change made
  elsewhere within five seconds.
- Raw messages go to an S3-compatible object store as well as to local disk,
  which is what lets any instance show or retry a message another one
  received. MinIO is what the compose files use; the endpoint and path-style
  settings that a self-hosted store needs are now configurable.
- The server says when a setting that is only read at startup changes
  underneath it — the listeners, TLS, storage, the data directory, the
  optional integrations. That configuration is shared now, so it can change
  from the dashboard or from another instance while this process is running,
  and a setting that appears to save and does nothing is worth an hour of
  somebody's afternoon.
- Retention sweeps the object store as well as the local spool. Sweeping only
  local files would never expire a message another instance handled, so the
  bucket grew without bound — and the bucket is the copy that matters once
  there is more than one instance.
- Generated secrets are decided inside the mutation that stores them. A server
  secret generated beforehand would be written over the one another instance
  had just stored, leaving the two deriving SMTP passwords from different
  keys.
- `server.dataDirectory` has to be an absolute path. It used to resolve
  against the directory holding the configuration file; with no file it would
  land wherever each process was started from.
- The repository root is the Go module; the binary carries the dashboard.
- The HTTP API is versioned and mounted at `/api/v1`, implemented under
  `internal/api/v1api` as `apigraph` (GraphQL) and `apisend` (the template
  send endpoint).
- Logging in, logging out, claiming a new server and changing a password are
  GraphQL operations, not REST endpoints beside it. A browser's credential is
  a cookie, so those resolvers get the response writer; that is a reason to
  pass one argument, not to run a second protocol. Authorization was always in
  the resolvers rather than the routing, and a test now reads the source and
  fails if a new one forgets to check.
- The command line tool changes configuration through the running server
  rather than writing to the database directly, so that a change made from the
  shell is validated the same way and has the same side effects as the same
  change made in the dashboard. Run on the server it reads the same
  environment the server does; `teanode user --offline` writes straight to the
  database, which is safe now, and remains for recovering from a lockout.
- API tokens and the accounts that administer the server moved out of the
  `dashboard` block: `users` is top level, each with its own `tokens`, and
  what is left is `session`.
- The database keeps only what grows without bound: mail, deliveries, DMARC
  reports, usage counters and templates. Migrations restart at `0000`.
- Domain DNS checks advise rather than gate. Mail for a configured domain is
  accepted, and the dashboard says which records are still missing.

### Removed

- The Redis-backed relay between server instances, and with it the Redis
  dependency.
- Multi-tenant user accounts, per-user domain ownership and magic-link login.
- Test fixtures made of real captured mail, replaced by messages generated at
  test time.

### Fixed

- The port shown beside a new credential is the one a mail client can reach,
  not the one the process binds. Those are the same thing until something
  forwards one to the other — a container publishing 10587, a firewall taking
  587 — and then the dashboard was handing somebody a number nothing answers
  on. `smtp.submission` sets what to advertise, host and port, and both are
  editable on the Setup page; leaving them empty keeps the old behavior of
  following the server.
- The Setup page no longer describes settings as living in `teanode.yaml` and
  being reloaded with a HUP signal. Neither has been true since configuration
  moved into the database.

- Links in a message can be clicked. The sanitizer had been putting
  `target="_blank"` on every link it kept since it was written, but the frame
  showing the message was sandboxed with `allow-same-origin` alone — and a
  browser silently drops a `_blank` click without `allow-popups`. Nothing
  reported an error; the link simply did nothing. The frame now also allows
  the opened tab to escape the sandbox, because a link that "works" and lands
  on a page with no scripts and no origin is worse than one that does not
  open. Scripts, top navigation and forms are still refused, so a message
  cannot run code, cannot navigate the dashboard away from under the reader,
  and cannot submit anything.

- `Pagination.Options` assigned the offset to the limit, so asking for an
  offset silently changed how many rows came back and never skipped any.
- `graphapi` panicked on any named type over a builtin — `type Operation
  string`, which is what every enum in an input is. It coerced by kind and
  returned a plain `string`, which `reflect.Set` then refused. It also
  ignored `graphapi:"nullable"` on method arguments, so an optional argument
  was published as required.

- Mail from anything that composes HTML for a living rendered as a column of
  fragments. The sanitizer dropped every `<style>` block and `style`
  attribute while keeping the class names that referred to them, so a message
  arrived with its whole skeleton of nested tables and not one rule that made
  it a layout. CSS is kept and sanitized now; what stops it fetching or
  scripting is the frame's own policy, not the sanitizer deleting it.

- API replies carried no `Cache-Control`, and a 200 without one is
  heuristically cacheable. After the accounts on a development server were
  cleared, a phone went on showing a login form for a server that had none,
  because it never asked again. The same staleness would let a browser be told
  it is still logged in after logging out.
- A subscription that emitted a message with the identifier `test` every
  second, to anybody who asked, is gone. It was a placeholder nothing called,
  and it was the one operation in the schema that checked no permissions.
- The dashboard followed the operating system's light or dark setting with no
  way to override it, and the viewport did not say whether zooming was
  allowed. On a phone it now respects the notch, keeps pinch-to-zoom, and
  sizes form fields at 16px so that iOS stops zooming in when a field takes
  focus and never zooming back out.

- `arc.Validate` started one verification goroutine more than it collected
  results from, and the discarded one was usually the check covering the
  message body — so a message altered after being sealed validated as `pass`.
  It also leaked a goroutine per call.
- `teanode config show` printed the server secret, the session key and every
  domain's signing key, despite hiding passwords. Redaction is now driven by a
  struct tag with a test that fails when a new secret is not tagged.
- The ARC seal on a forwarded message named the mail host, for example
  `d=mail.example.com`, while the signing key is published at the domain. Every
  receiver that checked a forwarded message looked up a name with no key under
  it, so no seal could be verified — the entire purpose of sealing. Nothing
  here could notice, because only the receiver ever verifies one.
- `deploy/docker-compose.yml` mounted `teanode.yaml` as a file. The server
  saves by writing a temporary file and renaming it over the old one, and a
  rename over a bind-mounted file fails with `EBUSY`, so no change made in the
  dashboard could be saved. The configuration directory is mounted instead.
- An alias relaying to a mail server refused any host name without a dot, so an
  internal smarthost named `smtp` or reached by address could not be
  configured.
- `teanode dkim show --json` ignored `--json` when the server was not running,
  and failed outright before the first start, when the server secret a local
  token is signed with does not exist yet.
- A DKIM record with an empty `p=` was reported as published. An empty value
  means the key is revoked, so an operator was told their signing was fine
  while every signature failed.
- With no log directory configured, every received message was written into
  the process working directory.
- `GetCertificate` served an empty placeholder certificate before the first
  issuance, failing the TLS handshake obscurely.

### Removed

- The `X-Forwarding-Service` header. It announced this software and its version
  to every recipient of every message, which told them nothing they could use
  and told anybody else what to look up. It was also on submitted mail, which
  nobody forwarded. The `Received` header still names the host that handled the
  message, which is what tracing a delivery actually needs.

### Fixed

- The `Received` header on a message submitted over the API says where it came
  from. There is no greeting in an HTTP request, so the from clause was empty —
  `from  (unknown [address])` — which is not the form RFC 5321 describes. It
  uses the address literal, which is.
- A submitted message names one host, not two. The `Received` header said the
  name the sender reached while the `Authentication-Results` beside it still
  said the server's own, so one message carried two different answers to where
  it had been.
- `Feedback-ID` is set on mail this server was asked to send, and on nothing
  else. It used to go on every delivery carrying the delivery's identifier,
  which was wrong twice: the header exists so a receiver can group a sender's
  complaints, and its last field has to mean the same sender every time, so a
  fresh value per message grouped nothing. On forwarded mail — most of what
  this sends — a message that already carried the original sender's went out
  with two, ours first, so the receiver attributed complaints to a meaningless
  value instead of to the one the sender set deliberately. Submitted mail now
  carries the sending domain, which is the identity a receiver's tooling is
  registered against; a forwarded message carries nothing, because it belongs
  to whoever wrote it.
- DMARC is evaluated against the organizational domain when the sender's own
  subdomain publishes no record, as RFC 7489 section 6.6.3 requires. Only the
  exact name was asked, so a message from a sender like
  `rs.email.example.com` — which publishes nothing there and is covered by
  `example.com`'s `p=reject` — was recorded as having no DMARC policy at all. Bulk senders almost all send from
  a subdomain, so this was most of the mail that arrives: a large share of it
  was being judged as unprotected, and the authentication panel said so on
  messages every other receiver reports as `dmarc=pass`. Where the policy comes
  from the domain above, the subdomain policy is the one applied, and the
  domain it was found at is recorded beside it.
- SPF is one of the records a domain is asked for, and is checked. It never
  appeared at all, so a domain sending mail no receiver would accept as
  authorized looked exactly like one that was set up correctly. It is asked for
  at the bounce subdomain rather than at the domain itself, because that is the
  envelope sender on everything this server sends and it is the envelope a
  receiver evaluates — a perfect record at the domain does nothing for it. What
  is checked is that a record exists and permits something: whether it permits
  this server is a question for a resolver, and with a proxy or a relay the
  address mail leaves from is not one this server can see.
- The DMARC record the dashboard asks for names a report address the server
  will actually accept. It asked for `rua@mail.<domain>`, and a report sent
  there is refused: the server takes a report only at a signed address, which
  is what it checks the recipient against. Anybody who published exactly what
  the panel showed them received no aggregate reports and was told nothing.

### Security

- A domain's signing key is encrypted in the database rather than stored as
  PEM in a column. The key is derived from the server secret, so a copy of the
  `domain` table on its own — a partial dump, a support query, a replica of
  some tables and not others — no longer carries usable private keys. It is
  not protection from a full compromise: the server secret is in the same
  database. Keys written by an earlier release are encrypted on the first
  start after the upgrade, so there is nothing to migrate and no window where
  the column is documented as encrypted while sitting in plaintext.
  `teanode config export` still writes a plaintext file.
