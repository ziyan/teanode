package computer

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// What a computer reports about the coding sessions on it as a team: how
// loaded the computer is, which Claude and Codex accounts it is signed in to
// and how much of each plan is left, and what each session is doing now.
//
// Everything is read from files the tools write themselves, from /proc and
// from git; no model is asked. An account is reported by its own identifier,
// its plan and its address, never with a token.

// FeatureCodingTeam says the program answers herdr_team and herdr_work.
const FeatureCodingTeam = "coding_team"

// CodingTeamReport is one computer's report.
type CodingTeamReport struct {
	Health   *ComputerHealth        `json:"health"`
	Accounts []*CodingAccount       `json:"accounts"`
	Sessions []*CodingSessionReport `json:"sessions"`
}

// ComputerHealth is how loaded a computer is. A figure this system does not
// say is nil rather than zero.
type ComputerHealth struct {
	LoadAverage        *float64        `json:"loadAverage,omitempty"`
	CoreCount          int             `json:"coreCount"`
	CPUUsedPercent     *float64        `json:"cpuUsedPercent,omitempty"`
	MemoryUsedBytes    *int64          `json:"memoryUsedBytes,omitempty"`
	MemoryTotalBytes   *int64          `json:"memoryTotalBytes,omitempty"`
	TemperatureCelsius *float64        `json:"temperatureCelsius,omitempty"`
	Disks              []*ComputerDisk `json:"disks"`
}

// ComputerDisk is one file system, by where it is mounted.
type ComputerDisk struct {
	MountPath  string `json:"mountPath"`
	FreeBytes  int64  `json:"freeBytes"`
	TotalBytes int64  `json:"totalBytes"`
}

// CodingAccount is a sign-in to Claude or Codex on this computer.
type CodingAccount struct {
	// AccountKey is the same for the same account on every computer.
	AccountKey       string `json:"accountKey"`
	CodingAgentKind  string `json:"codingAgentKind"`
	AccountEmail     string `json:"accountEmail,omitempty"`
	OrganizationName string `json:"organizationName,omitempty"`
	PlanName         string `json:"planName,omitempty"`
	// UsageObservedAt is when the tool last said its usage, and nil when it
	// has not.
	UsageObservedAt *time.Time           `json:"usageObservedAt,omitempty"`
	UsageWindows    []*CodingUsageWindow `json:"usageWindows"`
}

// CodingUsageWindow is one limit of a plan: how much of it is used, and when
// it starts again. HasReset says that moment passed since it was observed, so
// UsedPercent no longer holds.
type CodingUsageWindow struct {
	Forecast      *CodingForecast `json:"forecast,omitempty" graphapi:"nullable"`
	WindowMinutes int             `json:"windowMinutes"`
	UsedPercent   float64         `json:"usedPercent"`
	ResetsAt      *time.Time      `json:"resetsAt,omitempty"`
	HasReset      bool            `json:"hasReset,omitempty"`
}

// The states of a session's goal.
const (
	CodingGoalStateActive = "active"
	CodingGoalStateMet    = "met"
	// CodingGoalStateFailed is a goal the coding agent stopped pursuing
	// because it cannot be met.
	CodingGoalStateFailed = "failed"
)

// CodingSessionReport is what one session is doing.
type CodingSessionReport struct {
	PaneID string `json:"paneId"`
	// AccountKey is the account it runs on, empty when not known.
	AccountKey string `json:"accountKey,omitempty"`
	// TaskName is the name the session was given with /rename.
	TaskName        string     `json:"taskName,omitempty"`
	GoalText        string     `json:"goalText,omitempty"`
	CodingGoalState string     `json:"codingGoalState,omitempty"`
	GoalReason      string     `json:"goalReason,omitempty"`
	LastAgentText   string     `json:"lastAgentText,omitempty"`
	LastAgentTextAt *time.Time `json:"lastAgentTextAt,omitempty"`
	// LastWrittenAt is when anything was last written to its history.
	LastWrittenAt *time.Time `json:"lastWrittenAt,omitempty"`
	// RepositoryURL is the page of the repository it works in.
	RepositoryURL string `json:"repositoryUrl,omitempty"`
	// ChangeURLs are the pull or merge requests it opened or worked on, the
	// newest last.
	ChangeURLs           []string   `json:"changeUrls"`
	RunningCommandCount  int        `json:"runningCommandCount"`
	OldestCommandAt      *time.Time `json:"oldestCommandAt,omitempty"`
	RunningSubagentCount int        `json:"runningSubagentCount"`
}

// teamReader keeps what is expensive to read again between looks.
type teamReader struct {
	mutex sync.Mutex
	// histories are what was read of each session's history file, by path.
	histories    map[string]*codingHistory
	repositories map[string]*keptRepository
	work         map[string]*keptWork
	processor    processorReading
	antigravity  antigravityUsage
}

type keptRepository struct {
	repositoryUrl string
	readAt        time.Time
}

// repositoryKept is how long a directory's repository is taken as known.
const repositoryKept = 5 * time.Minute

func newTeamReader() *teamReader {
	return &teamReader{histories: map[string]*codingHistory{}, repositories: map[string]*keptRepository{}, work: map[string]*keptWork{}}
}

// teamReport is this computer's report now. Herdr not running leaves the
// sessions out: the computer and its accounts are still worth saying.
func (self *Herdr) teamReport(ctx context.Context) (*CodingTeamReport, error) {
	now := time.Now()
	report := &CodingTeamReport{Sessions: []*CodingSessionReport{}}
	report.Accounts = readCodingAccounts(self.home, now)
	if account := self.team.antigravity.current(self.home, now); account != nil {
		report.Accounts = append(report.Accounts, account)
	}
	accountKeyByKind := map[string]string{}
	for _, account := range report.Accounts {
		accountKeyByKind[account.CodingAgentKind] = account.AccountKey
	}
	sessions, err := self.refresh(ctx)
	if err != nil && !errors.Is(err, errHerdrNotRunning) {
		return nil, err
	}
	processes := readProcessTable()
	self.team.mutex.Lock()
	defer self.team.mutex.Unlock()
	report.Health = self.team.processor.health(self.home, now)
	isSeen := map[string]bool{}
	for _, session := range sessions {
		codexCommandCount, oldestCodexCommandAt := 0, (*time.Time)(nil)
		one := &CodingSessionReport{PaneID: session.PaneID, ChangeURLs: []string{}, AccountKey: accountKeyByKind[session.CodingAgentKind],
			RepositoryURL: self.team.repositoryOf(ctx, self.expandHome(session.WorkingDirectory), now)}
		if session.TranscriptPath != "" {
			isSeen[session.TranscriptPath] = true
			history := self.team.histories[session.TranscriptPath]
			if history == nil {
				history = &codingHistory{codingAgentKind: session.CodingAgentKind}
				self.team.histories[session.TranscriptPath] = history
			}
			// A file that cannot be read now leaves what was known of it.
			_ = history.read(session.TranscriptPath)
			history.fill(one)
			codexCommandCount, oldestCodexCommandAt = history.codexCommands.running()
		}
		if session.CodingAgentKind == CodingAgentKindCodex && one.TaskName == "" {
			one.TaskName = codexThreadName(self.home, session.CodingSessionID)
		}
		if subagents, err := self.subagentsOf(ctx, session, 0); err == nil {
			for _, subagent := range subagents.Subagents {
				if subagent.SubagentState == HerdrSubagentStateRunning {
					one.RunningSubagentCount++
				}
			}
		}
		if paneProcesses, err := self.client.paneProcesses(ctx, session.PaneID); err == nil {
			one.RunningCommandCount, one.OldestCommandAt = processes.commandsUnder(paneProcesses)
		}
		// Codex may run its commands under a program all its sessions share, so
		// that none is under the pane's own process. One that is stopped runs none:
		// a session that was killed never wrote that its command ended.
		if one.RunningCommandCount == 0 && session.HerdrSessionState == HerdrSessionStateWorking {
			one.RunningCommandCount, one.OldestCommandAt = codexCommandCount, oldestCodexCommandAt
		}
		report.Sessions = append(report.Sessions, one)
	}
	for path := range self.team.histories {
		if !isSeen[path] {
			delete(self.team.histories, path)
		}
	}
	return report, nil
}

// expandHome is a directory said from ~ as a path.
func (self *Herdr) expandHome(directory string) string {
	if directory == "~" {
		return self.home
	}
	if rest, isUnderHome := strings.CutPrefix(directory, "~/"); isUnderHome {
		return filepath.Join(self.home, rest)
	}
	return directory
}

// repositoryOf is the page of the repository a directory is in, or empty.
// Called with the lock held.
func (self *teamReader) repositoryOf(ctx context.Context, directory string, now time.Time) string {
	if directory == "" {
		return ""
	}
	if kept := self.repositories[directory]; kept != nil && now.Sub(kept.readAt) < repositoryKept {
		return kept.repositoryUrl
	}
	repositoryUrl := ""
	if remote, err := git(ctx, directory, "remote", "get-url", "origin"); err == nil {
		repositoryUrl = RepositoryPageURL(strings.TrimSpace(remote))
	}
	self.repositories[directory] = &keptRepository{repositoryUrl: repositoryUrl, readAt: now}
	return repositoryUrl
}

// RepositoryPageURL is the web page of a repository from the address git
// fetches it at, without any credentials in it; empty for a path on a disk.
func RepositoryPageURL(remote string) string {
	remote = strings.TrimSuffix(strings.TrimSpace(remote), "/")
	remote = strings.TrimSuffix(remote, ".git")
	host, path := "", ""
	if scheme, rest, hasScheme := strings.Cut(remote, "://"); hasScheme {
		if scheme == "file" {
			return ""
		}
		host, path, _ = strings.Cut(rest, "/")
		host = host[strings.LastIndex(host, "@")+1:]
		if scheme != "http" && scheme != "https" {
			host, _, _ = strings.Cut(host, ":")
		}
	} else {
		// git@host:owner/name
		before, after, isShort := strings.Cut(remote, ":")
		if !isShort || strings.Contains(before, "/") {
			return ""
		}
		host, path = before[strings.LastIndex(before, "@")+1:], strings.TrimPrefix(after, "/")
	}
	if host == "" || path == "" {
		return ""
	}
	return "https://" + host + "/" + path
}

// findProgram is where a command is: on the program's own path, or in the
// places a person installs commands that a service's path leaves out.
func findProgram(home, name string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, directory := range []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, "bin"), "/usr/local/bin", "/opt/homebrew/bin", filepath.Join("/home", "linuxbrew", ".linuxbrew", "bin")} {
		path := filepath.Join(directory, name)
		if information, err := os.Stat(path); err == nil && !information.IsDir() && information.Mode()&0o111 != 0 {
			return path
		}
	}
	return ""
}

type CodingForecast struct {
	ObservedAt       time.Time           `json:"observedAt"`
	ProjectedAt      time.Time           `json:"projectedAt"`
	ProjectedPercent float64             `json:"projectedPercent"`
	IsAverage        bool                `json:"isAverage"`
	IsStale          bool                `json:"isStale"`
	IsWarning        bool                `json:"isWarning"`
	IsFirst          bool                `json:"isFirst"`
	Samples          []*CodingUsagePoint `json:"samples"`
}

type CodingUsagePoint struct {
	ObservedAt  time.Time `json:"observedAt"`
	UsedPercent float64   `json:"usedPercent"`
}
