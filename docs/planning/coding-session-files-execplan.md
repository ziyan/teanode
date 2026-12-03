# Pictures and files of a coding session, and prompts still queued

This ExecPlan is a living document. Its sections Progress, Surprises and
Discoveries, Decision Log and Outcomes are kept up to date as work goes on.

## Purpose

A person following one of their Claude Code or Codex sessions from the
Coding page or the phone sees what the session said and the tools it called,
but a picture it looked at is the words "(a picture)", and a PDF it made is a
path in a line of text. To see either they ask the session to send it, or go
to the computer.

After this change a turn shows the pictures it held as small previews that
open full size in the lightbox (the iPhone's Quick Look), and the files it
read, wrote or named (a PDF, a picture, a video, a sound, a text document) as
rows that open in place, on the dashboard, the iPhone and Android, without a
download. Nothing moves until it is looked at: a read of the session carries
each file's name, type and size; a preview is a small JPEG made on the
computer when it scrolls into view; the whole file is read only when it is
opened. Nothing is kept on the server.

A prompt typed into a session through TeaNode shows at once, marked queued,
until the session's history has it: a session at work takes a prompt only at
its next step, and until then the history does not hold it.

## What exists

- `internal/computer/herdr_transcript.go` reads a session's history file from
  its end and turns each line into turns. Pictures become "(a picture)".
- `internal/computer/herdr.go` answers the server's herdr actions;
  `send` types a prompt with `agent.prompt`.
- `internal/agent/herdr.go` asks the computer; `apigraph/agent_herdr.go` is
  the GraphQL; `internal/client`, `internal/cmd/computer_herdr.go` the CLI;
  `internal/agent/tools/computer/herdr.go` the agent's tool, whose
  `HerdrActions` table a test holds every surface to.
- The in-place viewers from the feed's file cards: `web/src/components/
  filePreview.tsx` (`useFilePreview`, the lightbox), the iPhone's
  `AppModel.preview` (Quick Look) and `FeedMediaImage`, Android's
  `ServerFileViewer`, `PictureLightbox` and `rememberServerPicture`.

## Design

**A file of a turn** (`computer.HerdrTurnFile`): its name, content type, size,
the path on the computer for a file on disk, whether a preview can be made,
and `herdrFileReference`, an opaque string the computer reads back.

- A picture held in the history (a tool's answer, a pasted image; Claude
  Code's `image` blocks and Codex's `input_image`) is referred to by the byte
  offset of its history line, a hash of that line and its number in the line.
  Reading it reads that one line again, checks the hash, and decodes it.
- A file on disk is one a tool was given by path (`file_path`, `path`,
  `notebook_path`), or a path in a command, a tool's answer or the agent's
  words that ends in `.pdf` or a picture, video or sound ending. It is listed
  only when it is a regular file there now, under 64 MB, and outside the
  folders that hold keys (`.ssh`, `.gnupg`, `.aws`, `.secrets`,
  `.password-store`). A relative path is taken from the line's working
  directory. Its reference names the line too, and reading it checks that the
  line names that path, so only files the session itself named are read.
- A file sent with a queued prompt is referred to by its path under the
  folder sent files are written to.

A disk picture beside a picture the same turn holds is left out: it is the
same picture. A turn lists eight files at most.

**Reading one**: the computer action `herdr_file`, with `isThumbnail` for a
JPEG no longer than 480 pixels. Behind it, `Agent.ReadHerdrFile`, the route
`GET /api/v1/agent/herdr/file?computer=&paneId=&reference=&thumbnail=1`
served with `api.ViewOfContent` and byte ranges (for the apps' viewers and
the dashboard's lightbox), the GraphQL query `ReadAgentHerdrFile` (base64, for
the CLI), `teanode computer herdr file`, and the tool's `file` action, which
gives the model a picture to look at or a text file's words. The read view's
files carry `fileUrl` and `thumbnailUrl`, built by the server.

**Queued prompts**: `send` remembers, by pane, the person's words, the time
and the files written. A read of the newest turns adds each one the history
does not yet hold as a person turn with `isQueued`. It goes when a person
turn from five seconds before it on holds its words (any person turn, for
files alone), when the session is idle two minutes after it, or after half
an hour.

A computer whose program predates this lists no files and refuses
`herdr_file`; the feature `herdr_turn_files` says which can.

## Out of scope

Edits drawn as changes, and pictures inside a subagent's own history.

## Progress

- [ ] Computer: files of turns, `herdr_file`, thumbnails, queued prompts, tests.
- [ ] Server: worker, route, GraphQL view and query, tool action, tests.
- [ ] CLI: `teanode computer herdr file`, files in `read`.
- [ ] Dashboard: previews, lightbox, file rows, queued bubble, tests.
- [ ] iPhone: the same, demo data, strings, screenshot.
- [ ] Android: the same, demo data, strings, screenshot.
- [ ] Docs: `docs/subsystems/coding-sessions.md`, `docs/reference/command-line.md`.

## Surprises and Discoveries

## Decision Log

- Previews are made on the computer, not the server, and only when shown:
  the person rarely opens the full file (2026-12-01).
- The queued prompt is the computer's memory, not the client's, so every
  surface and every device shows it.

## Outcomes
