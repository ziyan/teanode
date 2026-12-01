# Files sent to the feed

This ExecPlan is a living document. The sections Progress, Surprises & Discoveries, Decision Log, and Outcomes & Retrospective must be kept up to date as work proceeds. It follows `~/.claude/PLAN.md`.

## Purpose / Big Picture

A program over MCP, the agent in another conversation, or the person from the command line can already send a file to the person's main chat (`docs/planning/files-sent-to-main-chat-execplan.md`). After this change the same file can go to the feed instead: it arrives as a card of its own, the phone is told, the card shows the file (a picture drawn in place, any other file as a row with its name, type and size that opens it), and pressing Discuss on the card starts a message in the main chat that carries the file, so the agent reads or looks at it like a file the person attached.

To see it working: over MCP call `share_file` with `source: upload`, `to: feed`, a name and a caption, PUT the bytes to the answered address, and a card titled with the caption appears in the feed on the dashboard, the iPhone and Android. Press Discuss, ask "what is in this file?", and the agent answers from the file.

## Progress

- [x] (2026-12-01) Server: the file media kind, keeping and sweeping a card's file, `share_file` `to: feed`, uploads posted to the feed, the GraphQL mutation and view, Discuss carrying the file into the turn.
- [x] (2026-12-01) CLI: `teanode agent send-file --to feed`, `feed show` naming the file.
- [x] (2026-12-01) Dashboard, iPhone and Android: the file on a card; the iPhone built and shot on the Mac, Android compiled on station.
- [x] (2026-12-01) Docs: `docs/reference/command-line.md`, the feed subsystem page.
- [x] (2026-12-01) Every file the person can look at opens in place, never as a download: one rule on the server (`internal/api/file_view.go`), a preview on the dashboard, Quick Look on the iPhone from the root of the app, a PDF and text viewer on Android.
- [x] (2026-12-01) Used for real on the server: a PDF sent over MCP arrived as a card, served inline as a PDF, and opened in the dashboard's preview and, from the build after the fix below, the iPhone's Quick Look.

## Surprises & Discoveries

- Observation: most files could not be looked at without a download. The agent file route served a PDF in place only when it had been sent to the main chat, text never; the mail route put every attachment, PDFs included, under a `sandbox` policy, which stops Chrome's PDF viewer; the archive route showed only pictures. Evidence: a read-only audit of every file link and route, 2026-12-01.
- Observation: on the iPhone, tapping a file row on a feed card did nothing. `AppModel.preview` read the file and set `previewAddress`, but only a conversation presented it in Quick Look, so a file opened from the feed, mail or knowledge outside a conversation was read and never shown. Quick Look and the "Cannot open the file" alert now present once at the root, from the top of the window, as the in-app browser and the lightbox do. Evidence: the person's tap on a real card.
- Observation: `TestEveryOperationAuthorizes` reads the source and needs every resolver to call a require helper itself; one shared helper that authorized for both send-file mutations failed it. Each resolver authorizes and passes the agent in.

## Decision Log

- Decision: a new feed media kind, `file`, that names one of the agent's attachments, rather than a new card layout. Rationale: a card already carries pictures and videos as media, every app already draws media above the body, and a file is one more kind of it; a layout would replace the body the command line and older apps read. Date: 2026-12-01.
- Decision: a card's file is an agent attachment kept with the message marker `feed` while the card holds it; deleting the card makes it an orphan, which the existing sweep removes with its bytes. Rationale: the bytes, the size limit, the download route and the viewer of chat files are reused as they are, with no migration. Date: 2026-12-01.
- Decision: an upload for the feed is kept with the marker `upload_feed` until its bytes arrive, and is posted when they do; one never uploaded is an orphan like an upload for the main chat. Rationale: the two destinations differ only in what happens when the bytes arrive. Date: 2026-12-01.
- Decision: the card is a `now` card, so the phone is told, posted by the agent (`agent` source), titled with the caption or else the file's name, and its body says who sent it. Rationale: the person asked for the file, as with the main chat, which also tells the phone. Date: 2026-12-01.
- Decision: Discuss needs no change in the apps: they already put the card in the composer as a reference. When the person sends a message pointing at a card that holds a file, the server moves the file onto that message, so it shows under the message, is read for the model like any attached file, and outlives the card. The card keeps showing it. Date: 2026-12-01.

- Decision: one rule for how a file is served to be looked at, `api.ViewOfFile`, used by the agent file, mail attachment and archive routes: pictures, video and sound as themselves; a PDF inline with only `frame-ancestors 'self' chrome-extension:` (a sandbox would stop the browser's viewer, which runs nothing of this origin's); text, pages included, as plain text in a sandbox; anything else a download. Rationale: the person asked never to download a file to see it, and three routes had three different answers. Date: 2026-12-01.
- Decision: a video or a sound sent to the feed plays on its card; a picture opens in the lightbox; a PDF or text opens in a preview over the page on the dashboard, in Quick Look on the iPhone, and in an in-app viewer on Android. Date: 2026-12-01.

## Outcomes & Retrospective

A file sent over MCP, from the command line or by the agent arrives as a feed card on every app, and Discuss carries it into the main chat. Files the person can look at (pictures, video, sound, PDFs, text) open in place on every route and app; anything else is still a download. Left out: no new viewer for office documents, which download as before.

## Context and Orientation

Files the agent hands over are `models.AgentAttachment` rows (`internal/models/insight.go`), their bytes in the blob store under the attachment's id, served to the agent's person at `/api/v1/agent/attachments/{id}` (`internal/api/v1api/apigraph/agent_attachment.go`). `MessageID` is a real message's id, or a marker: `shared` (handed over), `upload` (waiting for a program's PUT). `ListOrphanAgentAttachments` (`internal/db/database_attachment.go`) sweeps rows marked `''` or `upload` after a while.

`share_file` (`internal/agent/tools/share/share.go`) sends to `here` or `main_chat`; the run implements `tools.MainChatSending` (`internal/agent/main_chat_file.go`). The upload address is answered by `agentAttachmentUploadView` (`internal/api/v1api/apigraph/agent_attachment_upload.go`), which posts the file to the main chat when the bytes arrive. The CLI's `teanode agent send-file` uses the `SendAgentFileToMainChat` mutation.

Feed cards are `models.AgentFeedItem` (`internal/models/agent_feed.go`), with `FeedMedia` entries drawn by `feedMediaViews` (`internal/api/v1api/apigraph/agent_feed.go`) as `AgentFeedMediaView`. Posting goes through `Agent.PostFeedItem` (`internal/agent/agent_feed_post.go`). A message that points at a card has a `models.AgentReference` with `FeedItemID`, resolved in `resolveFeedReference` (`internal/agent/reference_feed.go`) from `keepPersonTurn` (`internal/agent/steer.go`).

## Plan of Work

Server. Add `FeedMediaFile` with `FileAttachmentID`, `FileName`, `FileContentType`, `FileSize` on `FeedMedia`, shown when it names a file. Add the markers `AttachmentMessageFeed` and `AttachmentMessageUploadFeed`. Add `Agent.SendFileToFeed(ctx, agentId, attachmentId, caption, sentBy)`, which marks the attachment `feed` and posts the card, and `SendToFeed` and an upload counterpart on the runs. `share_file` takes `to: feed` from every source. The upload handler posts to the feed when the waiting row was marked `upload_feed`. Deleting a card turns its files into orphans. The view gives a file entry `fileName`, `fileContentType`, `fileSize`, `fileUrl` (the attachment route), and `imageUrl` for a picture. `resolveFeedReference` returns the card's file ids, and `keepPersonTurn` adds them to the message's attachments. A `SendAgentFileToFeed` mutation mirrors `SendAgentFileToMainChat`.

CLI. `teanode agent send-file --to feed`; `feed show` prints each file.

Apps. The dashboard, the iPhone and Android draw a file entry: a picture through `imageUrl` as they draw a card's picture, any other file as a row with a document symbol, the name, the type and size, opening `fileUrl` in the same viewer the main chat opens a file in.

## Validation and Acceptance

Server tests: a file sent to the feed makes one `now` card with the file and marks it `feed`; an upload for the feed posts when its bytes arrive and not before; a deleted card's file is swept; a message pointing at a file card carries the file. `go test ./internal/agent/... ./internal/api/v1api/apigraph/ ./internal/db/`, the dashboard's vitest, the iPhone and Android CI screenshots of a file card, then the walk-through in Purpose against the server.

## Idempotence and Recovery

No migration. A card's file follows the card; reverting the change leaves `feed` rows the sweep does not know, which a later deploy of this change sweeps again.

## Interfaces and Dependencies

No new packages.
