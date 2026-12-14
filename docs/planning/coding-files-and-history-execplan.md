# Find files and older messages in Coding

Coding sessions should offer a Files view and a conversation view that can hide tool calls. A long run of tool calls should not prevent someone from finding an earlier message or artifact.

## Progress

- [x] Inspect transcript records and the dashboard and phone pagination limits.
- [x] Read conversation and file pages with a stable boundary.
- [x] Show Coding files and let people page through older messages on the dashboard and phones.
- [x] Verify the shared read and the client controls.
- [x] Verify that tapping the iPhone menu action hides and restores tool calls.
- [x] Expose file creation and modification dates in Coding on the dashboard and both phones.
- [x] Check the updated Files rows and deploy the matching server before releasing the phone builds.

## Decision Log

Use the ordering of the session transcript. Give each recorded turn an identifier based on its line position and index in that line. Use the oldest fetched turn to anchor the next older page so new activity cannot move the boundary.

Use the existing turn-file metadata and preview controls. Resolve hosted artifact references on the server and verify ownership before listing them. Serve hosted content through the existing attachment route.

Read creation and modification dates from the file's storage metadata. Omit either date when storage does not provide it. The time a tool mentioned a file does not determine either date.

## Validation

Read two pages while new turns arrive. Check that the second read starts before the first page's oldest turn. Verify that conversation pages skip intervening tools and that a file page returns files from both tool and conversation turns. Check that successful artifact records are shown and unrelated attachments cannot be opened as artifacts.

Go race tests covered the transcript reader. The dashboard and Android tests exercised the file list, the tool toggle, and earlier pages. The iPhone kit tests covered the query and decoding for the new pages.

The iPhone simulator test tapped Hide tool calls and Show tool calls at the largest text size while the session worked. The dashboard and phone tests exercised file dates. The live Files API returned dates from disk on two Coding clients.
