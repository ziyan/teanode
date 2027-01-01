package computer

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/util/deferutil"
)

// The Grok and Antigravity accounts of a computer. Grok writes its usage into
// its log while it is open. Antigravity writes it nowhere, and has a command
// that prints it and uses none of the plan. Neither sign-in file is opened.

const (
	// grokLogTailBytes is how much of the end of Grok's log is looked in.
	grokLogTailBytes = 4 << 20
	// antigravityUsageEvery is how often Antigravity is asked, and
	// antigravityUsageWait how long it may take.
	antigravityUsageEvery = 15 * time.Minute
	antigravityUsageWait  = 30 * time.Second
)

func readGrokAccount(home string, now time.Time) *CodingAccount {
	if _, err := os.Stat(filepath.Join(home, ".grok", "auth.json")); err != nil {
		return nil
	}
	file, err := os.Open(filepath.Join(home, ".grok", "logs", "unified.jsonl"))
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	information, err := file.Stat()
	if err != nil {
		return nil
	}
	lines, _, err := tailLines(file, information.Size(), grokLogTailBytes)
	if err != nil {
		return nil
	}
	account := &CodingAccount{CodingAgentKind: CodingAgentKindGrok, UsageWindows: []*CodingUsageWindow{}}
	userId := ""
	for _, line := range lines {
		if !bytes.Contains(line, []byte(`"user_id"`)) && !bytes.Contains(line, []byte(`"creditUsagePercent"`)) {
			continue
		}
		var record struct {
			At      time.Time `json:"ts"`
			Context struct {
				UserID string `json:"user_id"`
				Tier   string `json:"subscriptionTier"`
				Config struct {
					UsedPercent *float64 `json:"creditUsagePercent"`
					Period      struct {
						Start time.Time `json:"start"`
						End   time.Time `json:"end"`
					} `json:"currentPeriod"`
				} `json:"config"`
			} `json:"ctx"`
		}
		if json.Unmarshal(line, &record) != nil {
			continue
		}
		if record.Context.UserID != "" {
			if record.Context.UserID != userId {
				// Somebody else signed in: what was said before is not theirs.
				account.PlanName, account.UsageObservedAt, account.UsageWindows = "", nil, []*CodingUsageWindow{}
			}
			userId = record.Context.UserID
		}
		period := record.Context.Config.Period
		windowMinutes := int(period.End.Sub(period.Start).Minutes())
		if record.Context.Config.UsedPercent == nil || windowMinutes <= 0 {
			continue
		}
		observedAt := record.At
		account.PlanName, account.UsageObservedAt = record.Context.Tier, &observedAt
		account.UsageWindows = []*CodingUsageWindow{usageWindow(windowMinutes, *record.Context.Config.UsedPercent, period.End.Unix(), now)}
	}
	account.AccountKey = accountKeyOf(CodingAgentKindGrok, userId)
	return account
}

// antigravityUsage keeps what Antigravity last said about its plan.
type antigravityUsage struct {
	mutex    sync.Mutex
	isAsking bool
	askedAt  time.Time
	account  *CodingAccount
}

// current is the account as last heard, and asks again behind the caller's
// back when that is old: the command calls its server, and a report does not
// wait for it.
func (self *antigravityUsage) current(home string, now time.Time) *CodingAccount {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if !self.isAsking && now.Sub(self.askedAt) >= antigravityUsageEvery {
		if program := antigravityProgram(home); program != "" {
			self.isAsking, self.askedAt = true, now
			go func() {
				defer deferutil.Recover()
				var account *CodingAccount
				defer func() {
					self.mutex.Lock()
					defer self.mutex.Unlock()
					self.isAsking = false
					if account != nil {
						self.account = account
					}
				}()
				account = askAntigravityUsage(program)
			}()
		}
	}
	if self.account == nil {
		return nil
	}
	account := *self.account
	account.UsageWindows = make([]*CodingUsageWindow, 0, len(self.account.UsageWindows))
	for _, window := range self.account.UsageWindows {
		one := *window
		one.HasReset = one.ResetsAt != nil && !one.ResetsAt.After(now)
		account.UsageWindows = append(account.UsageWindows, &one)
	}
	return &account
}

// antigravityProgram is the command of an Antigravity somebody has used on
// this computer, or empty. A service's PATH often lacks the home directory's.
func antigravityProgram(home string) string {
	if _, err := os.Stat(filepath.Join(home, ".gemini", "antigravity-cli", "conversations")); err != nil {
		return ""
	}
	if program := filepath.Join(home, ".local", "bin", "agy"); isProgram(program) {
		return program
	}
	program, err := exec.LookPath("agy")
	if err != nil {
		return ""
	}
	return program
}

func isProgram(path string) bool {
	information, err := os.Stat(path)
	return err == nil && information.Mode().IsRegular() && information.Mode().Perm()&0o111 != 0
}

// askAntigravityUsage runs Antigravity's usage command. Who is signed in is
// said only in the log of the run, which goes to a file that is removed.
func askAntigravityUsage(program string) *CodingAccount {
	ctx, cancel := context.WithTimeout(context.Background(), antigravityUsageWait)
	defer cancel()
	log, err := os.CreateTemp("", "antigravity-usage-*.log")
	if err != nil {
		return nil
	}
	defer func() { _ = os.Remove(log.Name()) }()
	_ = log.Close()
	output, err := exec.CommandContext(ctx, program, "--log-file", log.Name(), "usage", "--json").Output()
	if err != nil {
		return nil
	}
	logged, _ := os.ReadFile(log.Name())
	return antigravityAccountOf(output, logged, time.Now())
}

var antigravitySignedIn = regexp.MustCompile(`authenticated successfully as (\S+@\S+)`)

func antigravityAccountOf(output, logged []byte, now time.Time) *CodingAccount {
	var answer struct {
		Command struct {
			Data struct {
				Groups []struct {
					Buckets []struct {
						Window            string    `json:"window"`
						RemainingFraction *float64  `json:"remaining_fraction"`
						ResetTime         time.Time `json:"reset_time"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(output, &answer) != nil {
		return nil
	}
	// The models come in groups, each with a limit of its own: the one
	// nearest its end is the one that stops the work.
	var weekly *CodingUsageWindow
	for _, group := range answer.Command.Data.Groups {
		for _, bucket := range group.Buckets {
			if bucket.Window != "weekly" || bucket.RemainingFraction == nil {
				continue
			}
			resetsAtSeconds := int64(0)
			if !bucket.ResetTime.IsZero() {
				resetsAtSeconds = bucket.ResetTime.Unix()
			}
			window := usageWindow(claudeLongWindowMinutes, 100*(1-*bucket.RemainingFraction), resetsAtSeconds, now)
			if weekly == nil || window.UsedPercent > weekly.UsedPercent {
				weekly = window
			}
		}
	}
	if weekly == nil {
		return nil
	}
	email := ""
	if match := antigravitySignedIn.FindSubmatch(logged); match != nil {
		email = strings.TrimRight(string(match[1]), ".,")
	}
	return &CodingAccount{
		AccountKey: accountKeyOf(CodingAgentKindAntigravity, email), CodingAgentKind: CodingAgentKindAntigravity,
		AccountEmail: email, UsageObservedAt: &now, UsageWindows: []*CodingUsageWindow{weekly},
	}
}
