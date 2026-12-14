package computer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pngForTest is a small picture of one color, as PNG bytes.
func pngForTest(t *testing.T, widthPixels, heightPixels int) []byte {
	t.Helper()
	drawn := image.NewRGBA(image.Rect(0, 0, widthPixels, heightPixels))
	for row := 0; row < heightPixels; row++ {
		for column := 0; column < widthPixels; column++ {
			drawn.Set(column, row, color.RGBA{R: 40, G: 160, B: 90, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, drawn); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// claudeSessionForTest is a Claude Code session in a fake herdr pane, with
// its history written from lines, in a project folder that is its working
// directory.
func claudeSessionForTest(t *testing.T, paneId, herdrStatus string, lines []string) (*Herdr, string, string) {
	t.Helper()
	home := t.TempDir()
	project := filepath.Join(home, "project")
	if err := os.MkdirAll(filepath.Join(project, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	codingSessionId := "11111111-2222-3333-4444-555555555555"
	history := filepath.Join(home, ".claude", "projects", "-example-project", codingSessionId+".jsonl")
	if err := os.MkdirAll(filepath.Dir(history), 0o700); err != nil {
		t.Fatal(err)
	}
	for index := range lines {
		lines[index] = strings.ReplaceAll(lines[index], "PROJECT", project)
	}
	if err := os.WriteFile(history, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	screen := "claude-idle"
	if herdrStatus == "working" {
		screen = "claude-working"
	}
	fake := startFakeHerdr(t, home)
	fake.setAgent(paneId, CodingAgentKindClaude, herdrStatus, codingSessionId, readHerdrFixture(t, screen))
	return NewHerdr(home), project, history
}

func fileForTest(t *testing.T, herdr *Herdr, paneId string, file *HerdrTurnFile, isThumbnail bool) (*HerdrFileResult, error) {
	t.Helper()
	result, err := RunHerdr(context.Background(), herdr, "herdr_file", &HerdrArguments{PaneID: paneId, HerdrFileReference: file.HerdrFileReference, IsThumbnail: isThumbnail})
	if err != nil {
		return nil, err
	}
	return result.(*HerdrFileResult), nil
}

// TestATurnShowsThePicturesItHeldAndTheFilesItNamed checks that a read
// lists the picture a tool answered with and the files on disk the session
// named, without their bytes, and that each is read whole, or as a small
// JPEG, only when asked for.
func TestATurnShowsThePicturesItHeldAndTheFilesItNamed(t *testing.T) {
	picture := pngForTest(t, 1200, 600)
	encoded := base64.StdEncoding.EncodeToString(picture)
	lines := []string{
		`{"type":"assistant","cwd":"PROJECT","message":{"content":[{"type":"tool_use","id":"call-1","name":"Read","input":{"file_path":"PROJECT/shot.png"}}]}}`,
		`{"type":"user","cwd":"PROJECT","message":{"content":[{"type":"tool_result","tool_use_id":"call-1","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + encoded + `"}}]}]}}`,
		`{"type":"assistant","cwd":"PROJECT","message":{"content":[{"type":"tool_use","id":"call-2","name":"Bash","input":{"command":"python make_report.py"}}]}}`,
		`{"type":"user","cwd":"PROJECT","message":{"content":[{"type":"tool_result","tool_use_id":"call-2","content":"wrote out/report.pdf and out/missing.pdf"}]}}`,
		`{"type":"assistant","cwd":"PROJECT","message":{"content":[{"type":"text","text":"The report is at out/report.pdf (see https://example.com/report.pdf for the old one); the key is in ~/.ssh/key.png."}]}}`,
	}
	herdr, project, _ := claudeSessionForTest(t, "w1:p1", "idle", lines)
	report := []byte("%PDF-1.7\nthe report")
	reportPath := filepath.Join(project, "out", "report.pdf")
	if err := os.WriteFile(reportPath, report, 0o600); err != nil {
		t.Fatal(err)
	}
	modifiedAt := time.Unix(600, 0)
	if err := os.Chtimes(reportPath, modifiedAt, modifiedAt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "shot.png"), picture, 0o600); err != nil {
		t.Fatal(err)
	}
	home := filepath.Dir(project)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "key.png"), picture, 0o600); err != nil {
		t.Fatal(err)
	}

	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Turns) != 3 {
		t.Fatalf("turns: %+v", read.Turns)
	}
	// The picture the tool answered with; the file it read is that picture,
	// so it is not listed again.
	shown := read.Turns[0].TurnFiles
	if len(shown) != 1 || shown[0].FileContentType != "image/png" || shown[0].FilePath != "" || !shown[0].HasThumbnail || shown[0].FileByteCount != int64(len(picture)) {
		t.Fatalf("the picture of the Read: %+v", shown)
	}
	// The PDF the script wrote, named in its answer; the one it did not
	// write is not there to list.
	written := read.Turns[1].TurnFiles
	if len(written) != 1 || written[0].FileName != "report.pdf" || written[0].FileContentType != "application/pdf" || written[0].FileByteCount != int64(len(report)) || written[0].HasThumbnail {
		t.Fatalf("the PDF of the command: %+v", written)
	}
	if written[0].FileModifiedAt == nil || !written[0].FileModifiedAt.Equal(modifiedAt) {
		t.Errorf("the PDF's modification date: %v", written[0].FileModifiedAt)
	}
	if shown[0].FileCreatedAt != nil || shown[0].FileModifiedAt != nil {
		t.Error("the picture held in the transcript has no file dates")
	}
	// The agent's words name it again; an address and a file in a folder of
	// keys are not listed.
	said := read.Turns[2].TurnFiles
	if len(said) != 1 || said[0].FilePath != filepath.Join(project, "out", "report.pdf") {
		t.Fatalf("the files the words name: %+v", said)
	}
	if encoded, _ := json.Marshal(read); bytes.Contains(encoded, []byte(base64.StdEncoding.EncodeToString(picture[:30]))) {
		t.Error("a read carries the picture's bytes")
	}

	whole, err := fileForTest(t, herdr, "w1:p1", shown[0], false)
	if err != nil || !bytes.Equal(whole.FileContent, picture) || !whole.IsUnchanging {
		t.Fatalf("the picture whole: %v", err)
	}
	thumbnail, err := fileForTest(t, herdr, "w1:p1", shown[0], true)
	if err != nil {
		t.Fatal(err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(thumbnail.FileContent))
	if err != nil || format != "jpeg" || config.Width != herdrThumbnailPixels || thumbnail.FileContentType != "image/jpeg" {
		t.Fatalf("the preview: %s %d by %d, %v", format, config.Width, config.Height, err)
	}
	document, err := fileForTest(t, herdr, "w1:p1", written[0], false)
	if err != nil || !bytes.Equal(document.FileContent, report) || document.IsUnchanging {
		t.Fatalf("the PDF: %v", err)
	}
	if _, err := fileForTest(t, herdr, "w1:p1", written[0], true); err == nil {
		t.Error("a PDF has a preview")
	}
}

// TestAReferenceReadsOnlyWhatTheSessionNamed checks that a reference made up,
// or one to a line the history no longer has where it was, reads nothing.
func TestAReferenceReadsOnlyWhatTheSessionNamed(t *testing.T) {
	lines := []string{
		`{"type":"assistant","cwd":"PROJECT","message":{"content":[{"type":"text","text":"Wrote out/chart.png."}]}}`,
	}
	herdr, project, history := claudeSessionForTest(t, "w1:p1", "idle", lines)
	if err := os.WriteFile(filepath.Join(project, "out", "chart.png"), pngForTest(t, 20, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(project, "notes.pdf")
	if err := os.WriteFile(other, []byte("%PDF-1.7\nprivate"), 0o600); err != nil {
		t.Fatal(err)
	}
	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil || len(read.Turns) != 1 || len(read.Turns[0].TurnFiles) != 1 {
		t.Fatalf("read: %+v, %v", read, err)
	}
	named, _ := decodeHerdrFileReference(read.Turns[0].TurnFiles[0].HerdrFileReference)

	forged := *named
	forged.FilePath = other
	if _, err := fileForTest(t, herdr, "w1:p1", &HerdrTurnFile{HerdrFileReference: forged.encoded()}, false); err == nil || !strings.Contains(err.Error(), "does not name") {
		t.Errorf("a file the line does not name: %v", err)
	}
	sent := &herdrFileReference{ReferenceKind: herdrReferenceKindSent, FilePath: other}
	if _, err := fileForTest(t, herdr, "w1:p1", &HerdrTurnFile{HerdrFileReference: sent.encoded()}, false); err == nil {
		t.Error("a file outside the sent files read as one sent")
	}
	if _, err := fileForTest(t, herdr, "w1:p1", &HerdrTurnFile{HerdrFileReference: "not a reference"}, false); err == nil {
		t.Error("a made-up reference read something")
	}
	// The history written again with another line where that one was.
	if err := os.WriteFile(history, []byte(`{"type":"assistant","cwd":"`+project+`","message":{"content":[{"type":"text","text":"Wrote out/chart.png!"}]}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := fileForTest(t, herdr, "w1:p1", read.Turns[0].TurnFiles[0], false); err == nil || !strings.Contains(err.Error(), "read it again") {
		t.Errorf("a line that changed: %v", err)
	}
}

// TestACodexToolsPicturesAreItsTurns checks that the pictures a Codex tool
// answered with are listed on its call, and read back by their number.
func TestACodexToolsPicturesAreItsTurns(t *testing.T) {
	first, second := pngForTest(t, 8, 8), pngForTest(t, 16, 4)
	line := fmt.Sprintf(`{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call-3","output":[{"type":"input_text","text":"Script completed"},{"type":"input_image","image_url":"data:image/png;base64,%s"},{"type":"input_image","image_url":"data:image/png;base64,%s"}]}}`,
		base64.StdEncoding.EncodeToString(first), base64.StdEncoding.EncodeToString(second))
	codex := `{"type":"response_item","payload":{"type":"custom_tool_call","name":"js","input":"await page.screenshot()","call_id":"call-3"}}` + "\n" + line
	turns, _, err := readTurnsFrom(strings.NewReader(codex), int64(len(codex)), CodingAgentKindCodex, 10, 0)
	if err != nil || len(turns) != 1 {
		t.Fatalf("turns: %+v, %v", turns, err)
	}
	if len(turns[0].pictures) != 2 || turns[0].ToolResultText != "Script completed\n(a picture)\n(a picture)" {
		t.Fatalf("pictures %d, result %q", len(turns[0].pictures), turns[0].ToolResultText)
	}
	second64 := turns[0].pictures[1]
	if second64.pictureNumber != 2 || second64.lineHash != hashOfLine([]byte(line)) || second64.lineOffset != int64(strings.Index(codex, line)) {
		t.Errorf("the second picture is placed at %d, %s, number %d", second64.lineOffset, second64.lineHash, second64.pictureNumber)
	}
}

func TestHerdrFiltersHistoryBeforePaging(t *testing.T) {
	home := t.TempDir()
	fake := startFakeHerdr(t, home)
	const paneId = "w1:p1"
	const sessionId = "session-example"
	fake.setAgent(paneId, CodingAgentKindCodex, "working", sessionId, readHerdrFixture(t, "codex-idle"))
	filePath := filepath.Join(home, "layout.pdf")
	if err := os.WriteFile(filePath, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}
	message := func(role, words string) string {
		return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":%q,"content":[{"type":"output_text","text":%q}]}}`+"\n", role, words)
	}
	const artifactId = "01aaaaaaaaaaaaaaaaaaaaaaaa"
	artifactRecord := fmt.Sprintf(
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"McpToolCall","server":"teanode","tool":"artifact","status":"completed","result":{"content":[{"type":"text","text":%q}]}}}}`+"\n",
		`{"artifact_id":"`+artifactId+`","title":"Layout notes","kind":"html","url":"/api/v1/agent/attachments/`+artifactId+`"}`,
	)
	history := message("assistant", "Earlier answer.") +
		message("user", "Update the layout.") +
		artifactRecord +
		`{"type":"response_item","payload":{"type":"function_call","name":"draw","call_id":"draw-layout","arguments":"{}"}}` + "\n" +
		message("assistant", "The layout is ready.") +
		fmt.Sprintf(`{"type":"response_item","payload":{"type":"function_call_output","call_id":"draw-layout","output":%q}}`+"\n", filePath)
	transcriptPath := writeCodexHistory(t, home, sessionId, history)
	herdr := NewHerdr(home)
	read := func(filter, beforeTurnId string, turnCount int) *HerdrReadResult {
		t.Helper()
		result, err := herdr.read(context.Background(), &HerdrArguments{
			PaneID: paneId, TurnCount: turnCount, HerdrTurnFilter: filter, BeforeTurnID: beforeTurnId,
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	conversation := read(HerdrTurnFilterConversation, "", 2)
	if !conversation.IsTruncated || len(conversation.Turns) != 2 ||
		conversation.Turns[0].TurnText != "Update the layout." || conversation.Turns[1].TurnText != "The layout is ready." {
		t.Fatalf("unexpected conversation page: %+v", conversation)
	}
	if err := os.WriteFile(transcriptPath, []byte(history+message("assistant", "A later answer.")), 0o600); err != nil {
		t.Fatal(err)
	}
	older := read(HerdrTurnFilterConversation, conversation.Turns[0].TurnID, 2)
	if older.IsTruncated || len(older.Turns) != 1 || older.Turns[0].TurnText != "Earlier answer." {
		t.Fatalf("the older page moved when a turn arrived: %+v", older)
	}
	files := read(HerdrTurnFilterFiles, "", 2)
	if files.IsTruncated || len(files.Turns) != 2 {
		t.Fatalf("unexpected files page: %+v", files)
	}
	artifact := files.Turns[0].TurnFiles[0]
	if HerdrArtifactID(artifact.HerdrFileReference) != artifactId || artifact.FileName != "Layout notes" ||
		files.Turns[1].TurnFiles[0].FilePath != filePath {
		t.Fatalf("unexpected files: artifact %+v, disk file %+v", artifact, files.Turns[1].TurnFiles[0])
	}
	beforeAnswer := read("", conversation.Turns[1].TurnID, 1)
	if len(beforeAnswer.Turns) != 1 || len(beforeAnswer.Turns[0].TurnFiles) != 1 ||
		beforeAnswer.Turns[0].TurnFiles[0].FilePath != filePath {
		t.Fatalf("a result after the page boundary was lost: %+v", beforeAnswer)
	}
}

func TestClaudeArtifactIsAttachedToItsToolCall(t *testing.T) {
	const artifactId = "01aaaaaaaaaaaaaaaaaaaaaaaa"
	artifactJSON := `{"artifact_id":"` + artifactId + `","title":"Layout notes","kind":"html","url":"/api/v1/agent/attachments/` + artifactId + `"}`
	transcript := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__teanode__artifact","id":"make-layout","input":{}}]}}` +
		"\n" + fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"make-layout","content":%q}]}}`, artifactJSON)
	turns, _, err := readTurnsFrom(strings.NewReader(transcript), int64(len(transcript)), CodingAgentKindClaude, 10, 0)
	if err != nil || len(turns) != 1 || len(turns[0].TurnFiles) != 1 ||
		HerdrArtifactID(turns[0].TurnFiles[0].HerdrFileReference) != artifactId {
		t.Fatalf("the artifact did not follow its tool call: %+v, %v", turns, err)
	}
}

// TestAPromptShowsQueuedUntilTheHistoryHasIt checks that a prompt typed into
// a session at work is a queued turn of the person's at once, that it goes
// when the history holds it, and that one an idle session never took goes
// after a while.
func TestAPromptShowsQueuedUntilTheHistoryHasIt(t *testing.T) {
	lines := []string{`{"type":"user","timestamp":"2026-01-01T00:00:00Z","message":{"content":"Fix the footer"}}`}
	herdr, _, history := claudeSessionForTest(t, "w1:p1", "working", lines)
	ctx := context.Background()
	if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: "w1:p1", Text: "and  the header too"}); err != nil {
		t.Fatal(err)
	}
	read, err := readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	last := read.Turns[len(read.Turns)-1]
	if len(read.Turns) != 2 || !last.IsQueued || last.HerdrTurnRole != HerdrTurnRolePerson || last.TurnText != "and  the header too" {
		t.Fatalf("turns after the send: %+v", read.Turns)
	}
	// An older read, of turns before the newest, has none.
	older, err := RunHerdr(ctx, herdr, "herdr_read", &HerdrArguments{PaneID: "w1:p1", Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, turn := range older.(*HerdrReadResult).Turns {
		if turn.IsQueued {
			t.Error("a read of older turns shows the queued prompt")
		}
	}
	// The session takes it at its next step, as a prompt typed during a turn.
	taken := `{"type":"attachment","timestamp":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","attachment":{"type":"queued_command","humanTurn":true,"prompt":"and the header too"}}`
	file, err := os.OpenFile(history, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(taken + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	read, err = readTurnsForTest(t, herdr, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Turns) != 2 || read.Turns[1].IsQueued || read.Turns[1].TurnText != "and the header too" {
		t.Fatalf("turns once taken: %+v", read.Turns)
	}

	// An idle session that never took one.
	sentAt := time.Now()
	herdr.rememberSent("w1:p1", "", "never typed", nil, sentAt, nil)
	idle := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateIdle}
	if queued := herdr.queuedTurns(idle, nil, sentAt.Add(time.Minute)); len(queued) != 1 {
		t.Errorf("a minute on: %d queued", len(queued))
	}
	if queued := herdr.queuedTurns(idle, nil, sentAt.Add(3*time.Minute)); len(queued) != 0 {
		t.Errorf("three minutes on, idle: %d queued", len(queued))
	}
}

func TestHerdrClearsAcceptedPromptOutsideNewestPage(t *testing.T) {
	const paneId = "w1:p1"
	const promptText = "Check the attached diagram."
	for _, codingAgentKind := range []string{CodingAgentKindCodex, CodingAgentKindClaude} {
		t.Run(codingAgentKind, func(t *testing.T) {
			var herdr *Herdr
			var historyPath, personRecord, agentRecord string
			switch codingAgentKind {
			case CodingAgentKindCodex:
				home := t.TempDir()
				codingSessionId := "0000-aaaa"
				historyPath = writeCodexHistory(t, home, codingSessionId, `{"type":"event_msg","payload":{"type":"task_started"}}`+"\n")
				fake := startFakeHerdr(t, home)
				fake.setAgent(paneId, codingAgentKind, "working", codingSessionId, readHerdrFixture(t, "codex-idle"))
				herdr = NewHerdr(home)
				personRecord = `{"timestamp":%q,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,%s"},{"type":"input_text","text":%q}]}}`
				agentRecord = `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Checking the diagram."}]}}`
			case CodingAgentKindClaude:
				herdr, _, historyPath = claudeSessionForTest(t, paneId, "working", nil)
				personRecord = `{"timestamp":%q,"type":"attachment","attachment":{"type":"queued_command","humanTurn":true,"prompt":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":%q}},{"type":"text","text":%q}]}}`
				agentRecord = `{"type":"assistant","message":{"content":"Checking the diagram."}}`
			}

			ctx := context.Background()
			pictureBytes := pngForTest(t, 8, 8)
			if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{
				PaneID: paneId, Text: promptText, HerdrFiles: []*HerdrFile{{FileName: "diagram.png", FileContent: pictureBytes}},
			}); err != nil {
				t.Fatal(err)
			}
			readPage := func() *HerdrReadResult {
				t.Helper()
				read, err := RunHerdr(ctx, herdr, "herdr_read", &HerdrArguments{PaneID: paneId, TurnCount: 2})
				if err != nil {
					t.Fatal(err)
				}
				return read.(*HerdrReadResult)
			}
			if page := readPage(); len(page.Turns) != 1 || !page.Turns[0].IsQueued || len(page.Turns[0].TurnFiles) != 1 {
				t.Fatal("the prompt and its picture should appear while still queued")
			}

			transcript, err := os.OpenFile(historyPath, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = transcript.Close() })
			if _, err := fmt.Fprintf(transcript, personRecord+"\n"+strings.Repeat(agentRecord+"\n", 3),
				time.Now().UTC().Format(time.RFC3339Nano), base64.StdEncoding.EncodeToString(pictureBytes), promptText); err != nil {
				t.Fatal(err)
			}
			const stillWaitingText = "Also check the caption."
			if _, err := RunHerdr(ctx, herdr, "herdr_send", &HerdrArguments{PaneID: paneId, Text: stillWaitingText}); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				page := readPage()
				if !page.IsTruncated || page.NextOffset != 2 || len(page.Turns) != 3 {
					t.Fatalf("expected two recorded turns and one queued turn, got %d turns with offset %d", len(page.Turns), page.NextOffset)
				}
				for _, turn := range page.Turns[:2] {
					if turn.HerdrTurnRole != HerdrTurnRoleAgent || turn.IsQueued {
						t.Fatal("expected only recent agent turns on the displayed page")
					}
				}
				if turn := page.Turns[2]; !turn.IsQueued || turn.TurnText != stillWaitingText {
					t.Fatal("expected only the prompt still waiting to show as queued")
				}
			}
		})
	}
}

// What never becomes a turn of the person's is not shown as waiting: a slash
// command, what was typed before a prompt the session has taken since (an
// answer to a form, a key's name), and what was typed into a session the
// pane has since left.
func TestPromptsThatNeverBecomeTurnsAreNotShownWaiting(t *testing.T) {
	herdr := NewHerdr(t.TempDir())
	working := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking, CodingSessionID: "session-one"}
	sentAt := time.Now()
	herdr.rememberSent("w1:p1", "session-one", "/restart", nil, sentAt, nil)
	herdr.rememberSent("w1:p1", "session-one", "an answer typed into a form", nil, sentAt.Add(time.Second), nil)
	herdr.rememberSent("w1:p1", "session-one", "then a real message", nil, sentAt.Add(2*time.Second), nil)
	herdr.rememberSent("w1:p1", "session-one", "and one still waiting", nil, sentAt.Add(3*time.Second), nil)
	takenAt := sentAt.Add(4 * time.Second)
	turns := []*HerdrTurn{{HerdrTurnRole: HerdrTurnRolePerson, TurnText: "then a real message", TurnAt: &takenAt}}
	queued := herdr.queuedTurns(working, turns, sentAt.Add(5*time.Second))
	if len(queued) != 1 || queued[0].TurnText != "and one still waiting" {
		t.Fatalf("waiting: %+v", queued)
	}
	restarted := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking, CodingSessionID: "session-two"}
	if queued := herdr.queuedTurns(restarted, nil, sentAt.Add(6*time.Second)); len(queued) != 0 {
		t.Fatalf("after the pane moved to another session: %+v", queued)
	}
}

// Only a slash command is left out: a prompt that opens with a path is text.
func TestOnlySlashCommandsAreNotShownWaiting(t *testing.T) {
	herdr := NewHerdr(t.TempDir())
	working := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking}
	sentAt := time.Now()
	herdr.rememberSent("w1:p1", "", "/compact", nil, sentAt, nil)
	herdr.rememberSent("w1:p1", "", "/model small", nil, sentAt, nil)
	herdr.rememberSent("w1:p1", "", "/example/project/README.md needs a shorter introduction", nil, sentAt.Add(time.Second), nil)
	queued := herdr.queuedTurns(working, nil, sentAt.Add(2*time.Second))
	if len(queued) != 1 || !strings.HasPrefix(queued[0].TurnText, "/example/project/README.md") {
		t.Fatalf("waiting: %+v", queued)
	}
}

// Files sent alone match a turn already in the history, which is no proof
// that the text typed before them was taken.
func TestFilesSentAloneDoNotClearAnEarlierPromptByAnOldTurn(t *testing.T) {
	herdr := NewHerdr(t.TempDir())
	working := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking}
	sentAt := time.Now()
	oldAt := sentAt.Add(-2 * time.Second)
	turns := []*HerdrTurn{{HerdrTurnRole: HerdrTurnRolePerson, TurnText: "an older request", TurnAt: &oldAt}}
	herdr.rememberSent("w1:p1", "", "a text prompt", nil, sentAt, nil)
	herdr.rememberSent("w1:p1", "", "", []string{"/example/one.png"}, sentAt.Add(time.Second), nil)
	queued := herdr.queuedTurns(working, turns, sentAt.Add(2*time.Second))
	if len(queued) != 1 || queued[0].TurnText != "a text prompt" {
		t.Fatalf("waiting: %+v", queued)
	}
}

// A read that saw an older session leaves the prompts of the newer one alone,
// and prompts arriving out of order are kept in send order.
func TestStaleReadKeepsOtherSessionsPromptsAndOrder(t *testing.T) {
	herdr := NewHerdr(t.TempDir())
	sentAt := time.Now()
	herdr.rememberSent("w1:p1", "session-two", "second", nil, sentAt.Add(time.Second), nil)
	herdr.rememberSent("w1:p1", "session-two", "first", nil, sentAt, nil)
	stale := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking, CodingSessionID: "session-one"}
	if queued := herdr.queuedTurns(stale, nil, sentAt.Add(2*time.Second)); len(queued) != 0 {
		t.Fatalf("stale read shows: %+v", queued)
	}
	current := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking, CodingSessionID: "session-two"}
	queued := herdr.queuedTurns(current, nil, sentAt.Add(3*time.Second))
	if len(queued) != 2 || queued[0].TurnText != "first" || queued[1].TurnText != "second" {
		t.Fatalf("waiting: %+v", queued)
	}
}

// A turn that holds a prompt's words but began before it was typed, inside the
// grace window, is taken by that prompt without proving that an earlier prompt
// was taken too.
func TestTextMatchOlderThanTheSendDoesNotClearAnEarlierPrompt(t *testing.T) {
	herdr := NewHerdr(t.TempDir())
	working := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking}
	sentAt := time.Now()
	olderAt := sentAt.Add(time.Second - herdrSentSlack/2)
	turns := []*HerdrTurn{{HerdrTurnRole: HerdrTurnRolePerson, TurnText: "repeat the last step", TurnAt: &olderAt}}
	herdr.rememberSent("w1:p1", "", "an earlier request", nil, sentAt, nil)
	herdr.rememberSent("w1:p1", "", "repeat the last step", nil, sentAt.Add(time.Second), nil)
	queued := herdr.queuedTurns(working, turns, sentAt.Add(2*time.Second))
	if len(queued) != 1 || queued[0].TurnText != "an earlier request" {
		t.Fatalf("waiting: %+v", queued)
	}
}

// Prompts of another session of the pane stay in send order beside the
// waiting ones, even when they were sent later than a waiting one.
func TestKeptPromptsStayInSendOrderAcrossSessions(t *testing.T) {
	herdr := NewHerdr(t.TempDir())
	sentAt := time.Now()
	herdr.rememberSent("w1:p1", "session-one", "oldest", nil, sentAt, nil)
	herdr.rememberSent("w1:p1", "session-two", "newest", nil, sentAt.Add(2*time.Second), nil)
	one := &HerdrSession{PaneID: "w1:p1", HerdrSessionState: HerdrSessionStateWorking, CodingSessionID: "session-one"}
	if queued := herdr.queuedTurns(one, nil, sentAt.Add(3*time.Second)); len(queued) != 1 {
		t.Fatalf("session one: %+v", queued)
	}
	sent := herdr.sentPrompts["w1:p1"]
	if len(sent) != 2 || sent[0].wordsText != "oldest" || sent[1].wordsText != "newest" {
		t.Fatalf("kept order: %+v", sent)
	}
}

// A slash command is a name after the slash that is not a path on this
// computer: a lone slash and an existing directory are prompts.
func TestIsSlashCommand(t *testing.T) {
	existing := t.TempDir()
	cases := map[string]bool{
		"/compact":                      true,
		"/model small":                  true,
		"/":                             false,
		existing:                        false,
		existing + " needs a clean-up":  false,
		"/example/project/README.md hi": false,
		"plain words":                   false,
		"":                              false,
	}
	for text, expected := range cases {
		if observed := isSlashCommand(text); observed != expected {
			t.Errorf("isSlashCommand(%q) = %v, expected %v", text, observed, expected)
		}
	}
	// A single-component path that exists is a path.
	if entries, err := os.ReadDir("/"); err == nil && len(entries) > 0 {
		for _, entry := range entries {
			if name := "/" + entry.Name(); slashCommandPattern.MatchString(name) && isSlashCommand(name) {
				t.Errorf("isSlashCommand(%q) is true for an existing path", name)
			}
		}
	}
}
