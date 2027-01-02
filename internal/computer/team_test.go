package computer

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func jsonLine(t *testing.T, value any) string {
	t.Helper()
	// The tools write < and > as they are.
	var line strings.Builder
	encoder := json.NewEncoder(&line)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		t.Fatal(err)
	}
	return line.String()
}

func claudeGoal(condition string, isMet, hasFailed bool) map[string]any {
	return map[string]any{"type": "attachment", "attachment": map[string]any{"type": "goal_status", "condition": condition, "met": isMet, "failed": hasFailed, "reason": "because"}}
}

func claudeSaid(text string) map[string]any {
	return map[string]any{"type": "assistant", "timestamp": "2030-01-02T03:04:05Z", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": text}}}}
}

func TestASessionsNameGoalAndWordsAreReadFromItsHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	content := jsonLine(t, map[string]any{"type": "custom-title", "customTitle": "/rename Hang the door"}) + jsonLine(t, claudeGoal("The door closes.", false, false)) + jsonLine(t, claudeSaid("The hinges are on."))
	for index := range 7 {
		content += jsonLine(t, map[string]any{"type": "pr-link", "prUrl": fmt.Sprintf("https://github.com/example/kitchen/pull/%d", index)})
	}
	writeFile(t, path, content+`{"type":"custom-title","customTi`)
	history := &codingHistory{codingAgentKind: CodingAgentKindClaude}
	if err := history.read(path); err != nil {
		t.Fatal(err)
	}
	report := &CodingSessionReport{}
	history.fill(report)
	if report.TaskName != "Hang the door" || report.GoalText != "The door closes." || report.CodingGoalState != CodingGoalStateActive || report.LastAgentText != "The hinges are on." || report.LastWrittenAt == nil {
		t.Fatalf("read: %+v", report)
	}
	if len(report.ChangeURLs) != changeUrlsMost || !strings.HasSuffix(report.ChangeURLs[changeUrlsMost-1], "/6") {
		t.Fatalf("the newest pull requests: %q", report.ChangeURLs)
	}

	// Only what was added is read, the half line with its end.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteString(`tle":"Paint the door"}` + "\n" + jsonLine(t, claudeGoal("The door closes.", false, true)))
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if err := history.read(path); err != nil {
		t.Fatal(err)
	}
	if history.taskName != "Paint the door" || history.codingGoalState != CodingGoalStateFailed || history.goalReason != "because" || history.lastAgentText != "The hinges are on." {
		t.Fatalf("read on: %+v", history)
	}
	history.readLine([]byte(jsonLine(t, map[string]any{"type": "user", "message": map[string]any{"content": "<local-command-stdout>Goal cleared: The door closes.</local-command-stdout>"}})))
	if history.goalText != "" || history.codingGoalState != "" {
		t.Fatalf("a goal that was cleared is gone: %+v", history)
	}
}

func TestANameWrittenLongAgoIsSearchedFor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	filler := jsonLine(t, map[string]any{"type": "progress", "padding": strings.Repeat("x", 1<<20)})
	writeFile(t, path, jsonLine(t, map[string]any{"type": "custom-title", "customTitle": "Hang the door"})+strings.Repeat(filler, 10)+jsonLine(t, claudeSaid("Done.")))
	history := &codingHistory{codingAgentKind: CodingAgentKindClaude}
	if err := history.read(path); err != nil {
		t.Fatal(err)
	}
	if history.taskName != "Hang the door" || history.lastAgentText != "Done." {
		t.Fatalf("read: %+v", history)
	}
}

func TestAccountsSayWhatIsLeftAndNoToken(t *testing.T) {
	home := t.TempDir()
	now := time.Unix(2_000_000_000, 0)
	if accounts := readCodingAccounts(home, now); len(accounts) != 0 {
		t.Fatalf("signed in to nothing: %+v", accounts)
	}
	writeFile(t, filepath.Join(home, ".claude.json"), `{"oauthAccount":{"accountUuid":"account-one","organizationUuid":"organization-one","emailAddress":"robin@example.com","organizationType":"claude_max"}}`)
	writeFile(t, filepath.Join(home, claudePlanUsagePath), fmt.Sprintf(`{"observedAt":%d,"rateLimits":{"five_hour":{"used_percentage":40,"resets_at":%d},"seven_day":{"used_percentage":130,"resets_at":%d}}}`, now.Unix()-60, now.Unix()-1, now.Unix()+3600))
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"robin@example.com","https://api.openai.com/auth":{"chatgpt_user_id":"user-one","chatgpt_plan_type":"pro"}}`))
	writeFile(t, filepath.Join(home, ".codex", "auth.json"), `{"tokens":{"account_id":"account-two","id_token":"x.`+claims+`.x"}}`)
	accounts := readCodingAccounts(home, now)
	if len(accounts) != 2 {
		t.Fatalf("one of each: %+v", accounts)
	}
	claude, codex := accounts[0], accounts[1]
	if claude.PlanName != "max" || len(claude.UsageWindows) != 2 || !claude.UsageWindows[0].HasReset || claude.UsageWindows[1].HasReset || claude.UsageWindows[1].UsedPercent != 100 {
		t.Fatalf("Claude: %+v", claude)
	}
	if codex.PlanName != "pro" || codex.AccountEmail != "robin@example.com" || codex.UsageObservedAt != nil {
		t.Fatalf("Codex: %+v", codex)
	}
	encoded, _ := json.Marshal(accounts)
	for _, private := range []string{"account-one", "account-two", "user-one", claims} {
		if strings.Contains(string(encoded), private) {
			t.Fatalf("%q does not leave the computer: %s", private, encoded)
		}
	}
}

func TestTheRepositoryPageHasNoCredentials(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:example/kitchen.git":                      "https://github.com/example/kitchen",
		"https://robin:secret@git.example.com/group/kitchen.git/": "https://git.example.com/group/kitchen",
		"ssh://git@git.example.com:2222/group/kitchen.git":        "https://git.example.com/group/kitchen",
		"file:///srv/kitchen.git":                                 "", "/srv/kitchen.git": "", "../kitchen": "", "": "",
	} {
		if page := RepositoryPageURL(remote); page != want {
			t.Errorf("%q is at %q, not %q", remote, page, want)
		}
	}
}

func TestTheDiskOfTheHomeDirectoryComesFirst(t *testing.T) {
	disks := []*ComputerDisk{{MountPath: "/"}, {MountPath: "/data"}, {MountPath: "/home"}}
	orderDisks(disks, filepath.Join("/home", "robin"))
	if disks[0].MountPath != "/home" || disks[1].MountPath != "/" || disks[2].MountPath != "/data" {
		t.Fatalf("order: %s %s %s", disks[0].MountPath, disks[1].MountPath, disks[2].MountPath)
	}
}

func TestACancelledCheckHasNotPassed(t *testing.T) {
	passed := gitHubCheck{WorkflowName: "App", Name: "build", Status: "COMPLETED", Conclusion: "SUCCESS"}
	cancelled := gitHubCheck{WorkflowName: "App", Name: "pictures", Status: "COMPLETED", Conclusion: "CANCELLED"}
	ranAgain, runsAgain := cancelled, cancelled
	ranAgain.Conclusion = "SUCCESS"
	runsAgain.Status, runsAgain.Conclusion = "QUEUED", ""
	for _, each := range []struct {
		checks []gitHubCheck
		want   string
	}{
		{[]gitHubCheck{cancelled}, ChangeChecksFailed},
		{[]gitHubCheck{passed, cancelled}, ChangeChecksFailed},
		{[]gitHubCheck{cancelled, passed}, ChangeChecksFailed},
		{[]gitHubCheck{passed, cancelled, ranAgain}, ChangeChecksPassed},
		{[]gitHubCheck{passed, cancelled, runsAgain}, ChangeChecksRunning},
	} {
		if state := gitHubChecksState(each.checks); state != each.want {
			t.Errorf("%+v is %q, not %q", each.checks, state, each.want)
		}
	}
}

func TestChecksThatRunOrFailedAreNotPassed(t *testing.T) {
	passed, failed, running := gitHubCheck{Status: "COMPLETED", Conclusion: "SUCCESS"}, gitHubCheck{Status: "COMPLETED", Conclusion: "FAILURE"}, gitHubCheck{Status: "IN_PROGRESS"}
	for _, each := range []struct {
		checks []gitHubCheck
		want   string
	}{{nil, ""}, {[]gitHubCheck{passed}, ChangeChecksPassed}, {[]gitHubCheck{running, passed}, ChangeChecksRunning}, {[]gitHubCheck{running, failed, passed}, ChangeChecksFailed}} {
		if state := gitHubChecksState(each.checks); state != each.want {
			t.Errorf("%+v is %q, not %q", each.checks, state, each.want)
		}
	}
}

func TestCodingReadyCommitAndChecks(t *testing.T) {
	t.Parallel()
	pull := gitHubPullRequest{HeadCommit: "first", Mergeable: "UNKNOWN"}
	if change := pull.describe(); change.HeadCommit != "first" || change.IsMergeKnown {
		t.Fatalf("%+v", change)
	}
	pull.Mergeable = "CONFLICTING"
	if change := pull.describe(); !change.IsMergeKnown || !change.HasConflict {
		t.Fatalf("%+v", change)
	}
	var merge gitLabMergeRequest
	if err := json.Unmarshal([]byte(`{"sha":"second","head_pipeline":{"sha":"first","status":"success"},"detailed_merge_status":"mergeable"}`), &merge); err != nil {
		t.Fatal(err)
	}
	if change := merge.describe(); change.ChangeChecksState != ChangeChecksRunning {
		t.Fatal("old pipeline marked new commit ready")
	}
	merge.Pipeline.HeadCommit = "second"
	if change := merge.describe(); change.ChangeChecksState != ChangeChecksPassed || change.HeadCommit != "second" {
		t.Fatalf("%+v", change)
	}
	merge.Pipeline.PipelineStatus = "canceled"
	if change := merge.describe(); change.ChangeChecksState != ChangeChecksFailed {
		t.Fatal("ignored canceled pipeline")
	}
}
