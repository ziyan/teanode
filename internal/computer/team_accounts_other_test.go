package computer

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGrokSaysItsWeekInItsLog(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 5, 3, 12, 0, 0, 0, time.UTC)
	logPath := filepath.Join(home, ".grok", "logs", "unified.jsonl")
	billing := func(at, used string) string {
		return `{"ts":"2026-05-0` + at + `T10:00:00Z","msg":"billing","ctx":{"config":{"creditUsagePercent":` + used + `,"currentPeriod":{"start":"2026-05-01T00:00:00+00:00","end":"2026-05-08T00:00:00+00:00"}},"subscriptionTier":"SuperGrok"}}` + "\n"
	}
	signIn := func(userId string) string {
		return `{"ts":"2026-05-01T09:00:00Z","msg":"auth","ctx":{"user_id":"` + userId + `"}}` + "\n"
	}
	writeFile(t, logPath, signIn("user-plum")+billing("1", "3.0")+billing("2", "12.5"))
	if account := readGrokAccount(home, now); account != nil {
		t.Fatalf("nobody is signed in: %+v", account)
	}
	writeFile(t, filepath.Join(home, ".grok", "auth.json"), "not read")
	account := readGrokAccount(home, now)
	if account == nil || account.PlanName != "SuperGrok" || len(account.UsageWindows) != 1 || account.UsageObservedAt.Day() != 2 {
		t.Fatalf("Grok: %+v", account)
	}
	if week := account.UsageWindows[0]; week.WindowMinutes != claudeLongWindowMinutes || week.UsedPercent != 12.5 || week.HasReset {
		t.Fatalf("its week: %+v", week)
	}
	if later := readGrokAccount(home, now.AddDate(0, 0, 7)); !later.UsageWindows[0].HasReset {
		t.Error("a week that ended still counts")
	}
	writeFile(t, logPath, signIn("user-plum")+billing("1", "90")+signIn("user-pear"))
	if other := readGrokAccount(home, now); len(other.UsageWindows) != 0 || other.AccountKey == account.AccountKey {
		t.Errorf("somebody else's usage was shown: %+v", other)
	}
}

func TestAntigravityUsageIsTheLimitNearestItsEnd(t *testing.T) {
	now := time.Date(2026, 5, 3, 12, 0, 0, 0, time.UTC)
	const output = `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Plum models","buckets":[{"window":"weekly","remaining_fraction":0.75,"reset_time":"2026-05-08T00:00:00Z"}]},
		{"name":"Pear models","buckets":[{"window":"weekly","remaining_fraction":0.25,"reset_time":"2026-05-09T00:00:00Z"},{"window":"yearly","remaining_fraction":0}]}]}}}`
	account := antigravityAccountOf([]byte(output), []byte("OAuth: authenticated successfully as robin@example.com\n"), now)
	if account == nil || account.AccountEmail != "robin@example.com" || len(account.UsageWindows) != 1 {
		t.Fatalf("Antigravity: %+v", account)
	}
	if week := account.UsageWindows[0]; week.UsedPercent != 75 || week.WindowMinutes != claudeLongWindowMinutes || week.ResetsAt.UTC().Day() != 9 {
		t.Fatalf("its week: %+v", week)
	}
	if account := antigravityAccountOf([]byte("You are not signed in"), nil, now); account != nil {
		t.Errorf("no answer gave %+v", account)
	}
}
