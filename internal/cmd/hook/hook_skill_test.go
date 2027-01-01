package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheSkillIsInstalledAndOneSomebodyWroteIsLeft(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tool := range hookTools {
		file, err := installTeamSkill(tool)
		if err != nil {
			t.Fatal(err)
		}
		if installed, err := os.ReadFile(file); err != nil || !strings.HasPrefix(string(installed), "---\nname: teanode-team\n") {
			t.Fatalf("installed for %s: %v", tool, err)
		}
		if _, err := installTeamSkill(tool); err != nil {
			t.Fatalf("again: %s", err)
		}
		if err := uninstallTeamSkill(tool); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
			t.Fatalf("nothing is left behind: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := installTeamSkill(tool); err == nil {
			t.Fatal("one somebody wrote is not replaced")
		}
		if err := uninstallTeamSkill(tool); err != nil {
			t.Fatal(err)
		}
		if kept, err := os.ReadFile(file); err != nil || string(kept) != "mine" {
			t.Fatalf("nor removed: %q %v", kept, err)
		}
	}
}

func TestTheStatusLineKeepsHowMuchOfThePlanIsUsed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	line, err := statusLine(strings.NewReader(`{"model":{"display_name":"Opus"},"rate_limits":{"five_hour":{"used_percentage":12.4,"resets_at":1},"seven_day":{"used_percentage":70,"resets_at":2}}}`), time.Unix(100, 0))
	if err != nil || line != "Opus · 5 h 12% used · week 70% used" {
		t.Fatalf("the line: %q %v", line, err)
	}
	usageFile := filepath.Join(home, ".cache", "claude-plan-usage.json")
	kept, err := os.ReadFile(usageFile)
	if err != nil || !strings.Contains(string(kept), `"observedAt":100`) || !strings.Contains(string(kept), `"used_percentage":70`) {
		t.Fatalf("kept: %s %v", kept, err)
	}
	// Before the first answer of a session there are no limits yet.
	if line, err := statusLine(strings.NewReader(`{"model":{"display_name":"Opus"}}`), time.Unix(200, 0)); err != nil || line != "Opus" {
		t.Fatalf("the line without limits: %q %v", line, err)
	}
	if still, _ := os.ReadFile(usageFile); string(still) != string(kept) {
		t.Fatalf("what was kept stands: %s", still)
	}
}

func TestAStatusLineOfTheirOwnIsLeft(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	settingsFile := filepath.Join(home, ".claude", "settings.json")
	if isOther, err := setStatusLine("/opt/bin/teanode hook status-line"); err != nil || isOther {
		t.Fatalf("installed where there is none: %v %v", isOther, err)
	}
	if _, err := setStatusLine(""); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadFile(settingsFile); strings.Contains(string(left), "statusLine") {
		t.Fatalf("taken out again: %s", left)
	}
	if err := os.WriteFile(settingsFile, []byte(`{"statusLine":{"type":"command","command":"my-line"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, statusCommand := range []string{"/opt/bin/teanode hook status-line", ""} {
		if isOther, err := setStatusLine(statusCommand); err != nil || !isOther {
			t.Fatalf("theirs is recognized: %v %v", isOther, err)
		}
	}
	if left, _ := os.ReadFile(settingsFile); !strings.Contains(string(left), "my-line") {
		t.Fatalf("theirs is left: %s", left)
	}
}
