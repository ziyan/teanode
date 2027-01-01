package computer

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The Claude and Codex accounts a computer is signed in to, and how much of
// each plan is used, from the files the two tools keep. Grok's and
// Antigravity's are in team_accounts_other.go.
//
// Claude Code says its usage only to its status line, so it is read from the
// file a status line script saves it in (docs/subsystems/coding-team.md has a
// script). Codex writes its usage into its history files. Neither tool is
// run, no service is asked, and no token leaves the computer: Codex's sign-in
// file is read for the account's identifier, address and plan alone.

// claudePlanUsagePath is where the status line script saves what Claude Code
// told it: {"observedAt": seconds, "rateLimits": {"five_hour": ..., "seven_day": ...}}.
var claudePlanUsagePath = filepath.Join(".cache", "claude-plan-usage.json")

const (
	claudeShortWindowMinutes = 5 * 60
	claudeLongWindowMinutes  = 7 * 24 * 60
	// codexUsageFilesMost is how many of the newest history files are looked
	// in for the usage, and codexUsageTailBytes how much of each one's end.
	codexUsageFilesMost = 6
	codexUsageTailBytes = 2 << 20
)

// accountKeyOf names an account the same on every computer without giving its
// identifier away.
func accountKeyOf(parts ...string) string {
	hash := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(hash[:])[:16]
}

func readCodingAccounts(home string, now time.Time) []*CodingAccount {
	accounts := []*CodingAccount{}
	if account := readClaudeAccount(home, now); account != nil {
		accounts = append(accounts, account)
	}
	if account := readCodexAccount(home, now); account != nil {
		accounts = append(accounts, account)
	}
	if account := readGrokAccount(home, now); account != nil {
		accounts = append(accounts, account)
	}
	return accounts
}

func readClaudeAccount(home string, now time.Time) *CodingAccount {
	content, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		return nil
	}
	var settings struct {
		Account *struct {
			AccountID        string `json:"accountUuid"`
			OrganizationID   string `json:"organizationUuid"`
			EmailAddress     string `json:"emailAddress"`
			OrganizationName string `json:"organizationName"`
			OrganizationType string `json:"organizationType"`
			PlanDisplayName  string `json:"planDisplayName"`
		} `json:"oauthAccount"`
	}
	if err := json.Unmarshal(content, &settings); err != nil || settings.Account == nil || settings.Account.AccountID == "" {
		return nil
	}
	account := &CodingAccount{
		AccountKey:      accountKeyOf(CodingAgentKindClaude, settings.Account.AccountID, settings.Account.OrganizationID),
		CodingAgentKind: CodingAgentKindClaude, AccountEmail: settings.Account.EmailAddress, OrganizationName: settings.Account.OrganizationName,
		PlanName: settings.Account.PlanDisplayName, UsageWindows: []*CodingUsageWindow{},
	}
	if account.PlanName == "" {
		account.PlanName = strings.TrimPrefix(settings.Account.OrganizationType, "claude_")
	}
	content, err = os.ReadFile(filepath.Join(home, claudePlanUsagePath))
	if err != nil {
		return account
	}
	type window struct {
		UsedPercent *float64 `json:"used_percentage"`
		ResetsAt    int64    `json:"resets_at"`
	}
	var usage struct {
		ObservedAt int64 `json:"observedAt"`
		RateLimits struct {
			FiveHour *window `json:"five_hour"`
			SevenDay *window `json:"seven_day"`
		} `json:"rateLimits"`
	}
	if err := json.Unmarshal(content, &usage); err != nil || usage.ObservedAt == 0 {
		return account
	}
	for _, each := range []struct {
		minutes int
		window  *window
	}{{claudeShortWindowMinutes, usage.RateLimits.FiveHour}, {claudeLongWindowMinutes, usage.RateLimits.SevenDay}} {
		if each.window != nil && each.window.UsedPercent != nil {
			account.UsageWindows = append(account.UsageWindows, usageWindow(each.minutes, *each.window.UsedPercent, each.window.ResetsAt, now))
		}
	}
	if len(account.UsageWindows) > 0 {
		observedAt := time.Unix(usage.ObservedAt, 0)
		account.UsageObservedAt = &observedAt
	}
	return account
}

func usageWindow(windowMinutes int, usedPercent float64, resetsAtSeconds int64, now time.Time) *CodingUsageWindow {
	window := &CodingUsageWindow{WindowMinutes: windowMinutes, UsedPercent: min(max(usedPercent, 0), 100)}
	if resetsAtSeconds > 0 {
		resetsAt := time.Unix(resetsAtSeconds, 0)
		window.ResetsAt, window.HasReset = &resetsAt, !resetsAt.After(now)
	}
	return window
}

func readCodexAccount(home string, now time.Time) *CodingAccount {
	content, err := os.ReadFile(filepath.Join(home, ".codex", "auth.json"))
	if err != nil {
		return nil
	}
	var signIn struct {
		Tokens struct {
			AccountID string `json:"account_id"`
			IDToken   string `json:"id_token"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(content, &signIn); err != nil || signIn.Tokens.AccountID == "" {
		return nil
	}
	email, userId, planName := codexClaims(signIn.Tokens.IDToken)
	account := &CodingAccount{
		// A business account has many people, each with limits of their own.
		AccountKey:      accountKeyOf(CodingAgentKindCodex, signIn.Tokens.AccountID, userId),
		CodingAgentKind: CodingAgentKindCodex, AccountEmail: email, PlanName: planName, UsageWindows: []*CodingUsageWindow{},
	}
	usage, observedAt := newestCodexUsage(home)
	if usage == nil {
		return account
	}
	if usage.PlanType != "" {
		account.PlanName = usage.PlanType
	}
	for _, window := range []*codexUsageWindow{usage.Primary, usage.Secondary} {
		if window != nil {
			account.UsageWindows = append(account.UsageWindows, usageWindow(window.WindowMinutes, window.UsedPercent, window.ResetsAt, now))
		}
	}
	sort.SliceStable(account.UsageWindows, func(left, right int) bool {
		return account.UsageWindows[left].WindowMinutes < account.UsageWindows[right].WindowMinutes
	})
	if len(account.UsageWindows) > 0 {
		account.UsageObservedAt = observedAt
	}
	return account
}

// codexClaims is who a Codex sign-in is for, read from the middle part of its
// identity token without checking its signature: it only labels the account.
func codexClaims(identityToken string) (email, userId, planName string) {
	parts := strings.Split(identityToken, ".")
	if len(parts) != 3 {
		return "", "", ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", "", ""
	}
	var claims struct {
		Email string `json:"email"`
		Auth  struct {
			UserID   string `json:"chatgpt_user_id"`
			PlanType string `json:"chatgpt_plan_type"`
		} `json:"https://api.openai.com/auth"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", "", ""
	}
	return claims.Email, claims.Auth.UserID, claims.Auth.PlanType
}

type codexUsageWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

type codexUsage struct {
	Primary   *codexUsageWindow `json:"primary"`
	Secondary *codexUsageWindow `json:"secondary"`
	PlanType  string            `json:"plan_type"`
}

// newestCodexUsage is the usage written last in any of the newest history
// files, and when.
func newestCodexUsage(home string) (*codexUsage, *time.Time) {
	type historyFile struct {
		path       string
		modifiedAt time.Time
	}
	var files []historyFile
	_ = filepath.WalkDir(filepath.Join(home, ".codex", "sessions"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		if information, err := entry.Info(); err == nil {
			files = append(files, historyFile{path: path, modifiedAt: information.ModTime()})
		}
		return nil
	})
	sort.Slice(files, func(left, right int) bool { return files[left].modifiedAt.After(files[right].modifiedAt) })
	var newest *codexUsage
	var newestAt *time.Time
	for _, each := range files[:min(len(files), codexUsageFilesMost)] {
		// A file last written before the newest usage found cannot hold a
		// newer one.
		if newestAt != nil && each.modifiedAt.Before(*newestAt) {
			break
		}
		if usage, observedAt := lastCodexUsage(each.path); usage != nil && (newestAt == nil || observedAt.After(*newestAt)) {
			newest, newestAt = usage, observedAt
		}
	}
	return newest, newestAt
}

func lastCodexUsage(path string) (*codexUsage, *time.Time) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = file.Close() }()
	information, err := file.Stat()
	if err != nil {
		return nil, nil
	}
	lines, _, err := tailLines(file, information.Size(), codexUsageTailBytes)
	if err != nil {
		return nil, nil
	}
	for index := len(lines) - 1; index >= 0; index-- {
		if !bytes.Contains(lines[index], []byte(`"rate_limits"`)) {
			continue
		}
		var record struct {
			Timestamp *time.Time `json:"timestamp"`
			Payload   struct {
				Type       string      `json:"type"`
				RateLimits *codexUsage `json:"rate_limits"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(lines[index], &record); err == nil && record.Payload.Type == "token_count" && record.Timestamp != nil &&
			record.Payload.RateLimits != nil && record.Payload.RateLimits.Primary != nil {
			return record.Payload.RateLimits, record.Timestamp
		}
	}
	return nil, nil
}
