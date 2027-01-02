package computer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The open work of a repository: its pull or merge requests and its tickets,
// read with the person's own gh or glab, which are signed in where they work.
// Nothing here changes anything.

const (
	workKept        = 2 * time.Minute
	workWait        = 40 * time.Second
	workPageCount   = 100
	workIssueCount  = 200
	workMergedCount = 300
	workKeptMost    = 64
)

// The states of a change's checks.
const (
	ChangeChecksPassed  = "passed"
	ChangeChecksFailed  = "failed"
	ChangeChecksRunning = "running"
)

// The states of a change.
const (
	ChangeStateOpen   = "open"
	ChangeStateMerged = "merged"
	ChangeStateClosed = "closed"
)

// RepositoryWork is a repository's open and lately merged work.
type RepositoryWork struct {
	AskedRun      *RepositoryRun      `json:"askedRun,omitempty"`
	RepositoryURL string              `json:"repositoryUrl"`
	OpenChanges   []*RepositoryChange `json:"openChanges"`
	MergedChanges []*RepositoryChange `json:"mergedChanges"`
	OpenIssues    []*RepositoryIssue  `json:"openIssues"`
	// AskedChange is the one change that was asked about, whoever wrote it;
	// the lists are empty then.
	AskedChange *RepositoryChange `json:"askedChange,omitempty"`
	// IsTruncated says there are more open changes or tickets than are here.
	IsTruncated bool      `json:"isTruncated,omitempty"`
	ReadAt      time.Time `json:"readAt"`
}

// RepositoryChange is a pull or merge request of the person's.
type RepositoryChange struct {
	HeadCommit   string `json:"headCommit,omitempty"`
	IsMergeKnown bool   `json:"isMergeKnown,omitempty"`
	ChangeNumber int    `json:"changeNumber"`
	ChangeTitle  string `json:"changeTitle"`
	ChangeURL    string `json:"changeUrl"`
	BranchName   string `json:"branchName,omitempty"`
	IsDraft      bool   `json:"isDraft,omitempty"`
	HasConflict  bool   `json:"hasConflict,omitempty"`
	// IsMergingItself says it merges by itself once its checks pass.
	IsMergingItself bool `json:"isMergingItself,omitempty"`
	// ChangeChecksState is passed, failed or running, and empty when the
	// service does not say.
	ChangeChecksState string `json:"changeChecksState,omitempty"`
	// ChangeState is open, merged or closed, said of an asked change.
	ChangeState string     `json:"changeState,omitempty"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
	MergedAt    *time.Time `json:"mergedAt,omitempty"`
}

// RepositoryIssue is an open ticket.
type RepositoryIssue struct {
	IssueNumber int        `json:"issueNumber"`
	IssueTitle  string     `json:"issueTitle"`
	IssueURL    string     `json:"issueUrl"`
	LabelNames  []string   `json:"labelNames"`
	UpdatedAt   *time.Time `json:"updatedAt,omitempty"`
}

type keptWork struct {
	work   *RepositoryWork
	since  time.Time
	readAt time.Time
}

// repositoryWork is the work of one repository, or one change of it when
// changeNumber is given, read at most every two minutes.
func (self *Herdr) repositoryWork(ctx context.Context, repositoryUrl string, changeNumber int, mergedSince *time.Time) (*RepositoryWork, error) {
	parsed, err := url.Parse(repositoryUrl)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || strings.Trim(parsed.Path, "/") == "" {
		return nil, fmt.Errorf("computer: %q is not the page of a repository", repositoryUrl)
	}
	now := time.Now()
	since := now.Add(-24 * time.Hour)
	if mergedSince != nil && mergedSince.Before(now) {
		since = *mergedSince
	}
	key := fmt.Sprintf("%s %d", repositoryUrl, changeNumber)
	kept := self.team.lookupWork(key)
	if kept != nil && now.Sub(kept.readAt) < workKept && !kept.since.After(since) {
		return kept.work, nil
	}
	ctx, cancel := context.WithTimeout(ctx, workWait)
	defer cancel()
	path := strings.Trim(parsed.Path, "/")
	var work *RepositoryWork
	switch {
	case parsed.Host == "github.com" && changeNumber > 0:
		work, err = self.gitHubChange(ctx, path, changeNumber)
	case parsed.Host == "github.com":
		work, err = self.gitHubWork(ctx, path, since)
	case changeNumber > 0:
		work, err = self.gitLabChange(ctx, parsed.Host, path, changeNumber)
	default:
		work, err = self.gitLabWork(ctx, parsed.Host, path, since)
	}
	if err != nil {
		return nil, err
	}
	work.RepositoryURL, work.ReadAt = repositoryUrl, now
	self.team.mutex.Lock()
	defer self.team.mutex.Unlock()
	if len(self.team.work) >= workKeptMost {
		self.team.work = map[string]*keptWork{}
	}
	self.team.work[key] = &keptWork{work: work, since: since, readAt: now}
	return work, nil
}

func (self *teamReader) lookupWork(key string) *keptWork {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	return self.work[key]
}

// runJSON runs a program that prints JSON and decodes it.
func (self *Herdr) runJson(ctx context.Context, result any, name string, arguments ...string) error {
	program := findProgram(self.home, name)
	if program == "" {
		return fmt.Errorf("computer: %s is not installed on this computer", name)
	}
	command := exec.CommandContext(ctx, program, arguments...)
	command.Dir = self.home
	command.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "NO_COLOR=1", "GLAB_CHECK_UPDATE=false",
		"PATH="+filepath.Join(self.home, ".local", "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	var output, failure bytes.Buffer
	command.Stdout, command.Stderr = &output, &failure
	if err := command.Run(); err != nil {
		said := firstCharacters(strings.TrimSpace(failure.String()), 300)
		if said == "" {
			said = errorprefix.ForPerson(err)
		}
		return fmt.Errorf("computer: %s: %s", name, said)
	}
	if err := json.Unmarshal(output.Bytes(), result); err != nil {
		return fmt.Errorf("computer: %s answered something unreadable: %w", name, err)
	}
	return nil
}

type gitHubPullRequest struct {
	HeadCommit        string           `json:"headRefOid"`
	Number            int              `json:"number"`
	Title             string           `json:"title"`
	URL               string           `json:"url"`
	State             string           `json:"state"`
	HeadReferenceName string           `json:"headRefName"`
	IsDraft           bool             `json:"isDraft"`
	Mergeable         string           `json:"mergeable"`
	AutoMergeRequest  *json.RawMessage `json:"autoMergeRequest"`
	UpdatedAt         *time.Time       `json:"updatedAt"`
	MergedAt          *time.Time       `json:"mergedAt"`
	Checks            []gitHubCheck    `json:"statusCheckRollup"`
}

func (self *gitHubPullRequest) describe() *RepositoryChange {
	return &RepositoryChange{HeadCommit: self.HeadCommit, IsMergeKnown: self.Mergeable == "MERGEABLE" || self.Mergeable == "CONFLICTING", ChangeNumber: self.Number, ChangeTitle: self.Title, ChangeURL: self.URL, BranchName: self.HeadReferenceName,
		IsDraft: self.IsDraft, HasConflict: self.Mergeable == "CONFLICTING", IsMergingItself: self.AutoMergeRequest != nil && string(*self.AutoMergeRequest) != "null",
		ChangeChecksState: gitHubChecksState(self.Checks), UpdatedAt: self.UpdatedAt, MergedAt: self.MergedAt}
}

const gitHubOpenFields = "number,title,url,headRefName,headRefOid,isDraft,mergeable,autoMergeRequest,updatedAt,statusCheckRollup"

// gitHubChange is one pull request, whoever wrote it.
func (self *Herdr) gitHubChange(ctx context.Context, repository string, number int) (*RepositoryWork, error) {
	var found gitHubPullRequest
	if err := self.runJson(ctx, &found, "gh", "pr", "view", fmt.Sprint(number), "--repo", repository, "--json", gitHubOpenFields+",state,mergedAt"); err != nil {
		return nil, err
	}
	change := found.describe()
	switch found.State {
	case "OPEN":
		change.ChangeState = ChangeStateOpen
	case "MERGED":
		change.ChangeState = ChangeStateMerged
	case "CLOSED":
		change.ChangeState = ChangeStateClosed
	}
	work := newRepositoryWork(false)
	work.AskedChange = change
	return work, nil
}

func (self *Herdr) gitHubWork(ctx context.Context, repository string, since time.Time) (*RepositoryWork, error) {
	var login struct {
		Login string `json:"login"`
	}
	if err := self.runJson(ctx, &login, "gh", "api", "user"); err != nil {
		return nil, err
	}
	// In a repository of their own every ticket is theirs; in somebody
	// else's, those assigned to them.
	owner, _, _ := strings.Cut(repository, "/")
	issueArguments := []string{"issue", "list", "--repo", repository, "--state", "open", "--limit", fmt.Sprint(workIssueCount), "--json", "number,title,url,labels,updatedAt"}
	if !strings.EqualFold(owner, login.Login) {
		issueArguments = append(issueArguments, "--assignee", "@me")
	}
	var open, merged []*gitHubPullRequest
	var issues []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		URL    string `json:"url"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		UpdatedAt *time.Time `json:"updatedAt"`
	}
	if err := together(
		func() error {
			return self.runJson(ctx, &open, "gh", "pr", "list", "--repo", repository, "--author", "@me", "--state", "open", "--limit", fmt.Sprint(workPageCount),
				"--json", gitHubOpenFields)
		},
		func() error {
			return self.runJson(ctx, &merged, "gh", "pr", "list", "--repo", repository, "--author", "@me", "--state", "merged", "--limit", fmt.Sprint(workMergedCount),
				"--search", "merged:>="+since.UTC().Format("2006-01-02T15:04:05Z"), "--json", "number,title,url,headRefName,mergedAt")
		},
		func() error {
			err := self.runJson(ctx, &issues, "gh", issueArguments...)
			if err != nil && strings.Contains(err.Error(), "disabled issues") {
				return nil
			}
			return err
		},
	); err != nil {
		return nil, err
	}
	work := newRepositoryWork(len(open) >= workPageCount || len(issues) >= workIssueCount)
	for _, each := range open {
		work.OpenChanges = append(work.OpenChanges, each.describe())
	}
	for _, each := range merged {
		work.MergedChanges = append(work.MergedChanges, each.describe())
	}
	for _, each := range issues {
		issue := &RepositoryIssue{IssueNumber: each.Number, IssueTitle: each.Title, IssueURL: each.URL, LabelNames: []string{}, UpdatedAt: each.UpdatedAt}
		for _, label := range each.Labels {
			issue.LabelNames = append(issue.LabelNames, label.Name)
		}
		work.OpenIssues = append(work.OpenIssues, issue)
	}
	return work, nil
}

// gitHubCheck is a check run, which has a status and a conclusion, or an
// older commit status, which has a state.
type gitHubCheck struct {
	Name         string `json:"name"`
	WorkflowName string `json:"workflowName"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	State        string `json:"state"`
}

func (self gitHubCheck) isCancelled() bool {
	return self.Conclusion == "CANCELLED" || self.Conclusion == "STALE"
}

// gitHubChecksState says how the checks stand together. A cancelled check
// proved nothing, so it counts as failed, unless the same check also ran in
// another run.
func gitHubChecksState(checks []gitHubCheck) string {
	type checkName struct{ workflowName, name string }
	ran := map[checkName]bool{}
	for _, check := range checks {
		if !check.isCancelled() {
			ran[checkName{check.WorkflowName, check.Name}] = true
		}
	}
	state := ""
	for _, check := range checks {
		switch {
		case check.isCancelled():
			if !ran[checkName{check.WorkflowName, check.Name}] {
				return ChangeChecksFailed
			}
		case check.State == "FAILURE" || check.State == "ERROR",
			check.Conclusion == "FAILURE", check.Conclusion == "TIMED_OUT", check.Conclusion == "STARTUP_FAILURE", check.Conclusion == "ACTION_REQUIRED":
			return ChangeChecksFailed
		case check.State == "PENDING" || check.State == "EXPECTED" || (check.State == "" && check.Status != "COMPLETED"):
			state = ChangeChecksRunning
		case state == "":
			state = ChangeChecksPassed
		}
	}
	return state
}

type gitLabMergeRequest struct {
	HeadCommit string `json:"sha"`
	Pipeline   *struct {
		HeadCommit     string `json:"sha"`
		PipelineStatus string `json:"status"`
	} `json:"head_pipeline"`
	Number          int        `json:"iid"`
	Title           string     `json:"title"`
	URL             string     `json:"web_url"`
	State           string     `json:"state"`
	SourceBranch    string     `json:"source_branch"`
	IsDraft         bool       `json:"draft"`
	HasConflicts    bool       `json:"has_conflicts"`
	IsMergingItself bool       `json:"merge_when_pipeline_succeeds"`
	MergeStatus     string     `json:"detailed_merge_status"`
	UpdatedAt       *time.Time `json:"updated_at"`
	MergedAt        *time.Time `json:"merged_at"`
}

func (self *gitLabMergeRequest) describe() *RepositoryChange {
	change := &RepositoryChange{HeadCommit: self.HeadCommit, IsMergeKnown: self.MergeStatus != "" && self.MergeStatus != "unchecked" && self.MergeStatus != "checking" && self.MergeStatus != "preparing", ChangeNumber: self.Number, ChangeTitle: self.Title, ChangeURL: self.URL, BranchName: self.SourceBranch,
		IsDraft: self.IsDraft, HasConflict: self.HasConflicts, IsMergingItself: self.IsMergingItself, UpdatedAt: self.UpdatedAt, MergedAt: self.MergedAt}
	switch self.MergeStatus {
	case "ci_still_running":
		change.ChangeChecksState = ChangeChecksRunning
	case "ci_must_pass":
		change.ChangeChecksState = ChangeChecksFailed
	case "mergeable":
		change.ChangeChecksState = ChangeChecksPassed
	}
	if self.Pipeline != nil {
		change.ChangeChecksState = ChangeChecksRunning
		if self.Pipeline.HeadCommit == self.HeadCommit {
			switch self.Pipeline.PipelineStatus {
			case "success":
				change.ChangeChecksState = ChangeChecksPassed
			case "failed", "canceled":
				change.ChangeChecksState = ChangeChecksFailed
			}
		}
	}
	return change
}

// gitLabChange is one merge request, whoever wrote it.
func (self *Herdr) gitLabChange(ctx context.Context, host, project string, number int) (*RepositoryWork, error) {
	var found gitLabMergeRequest
	if err := self.runJson(ctx, &found, "glab", "api", "--hostname", host, fmt.Sprintf("projects/%s/merge_requests/%d", url.PathEscape(project), number)); err != nil {
		return nil, err
	}
	change := found.describe()
	if found.Pipeline == nil || found.Pipeline.HeadCommit != found.HeadCommit {
		change.IsMergeKnown = false
	}
	switch found.State {
	case "opened", "locked":
		change.ChangeState = ChangeStateOpen
	case "merged":
		change.ChangeState = ChangeStateMerged
	case "closed":
		change.ChangeState = ChangeStateClosed
	}
	work := newRepositoryWork(false)
	work.AskedChange = change
	return work, nil
}

func (self *Herdr) gitLabWork(ctx context.Context, host, project string, since time.Time) (*RepositoryWork, error) {
	prefix := "projects/" + url.PathEscape(project) + "/"
	perPage := fmt.Sprintf("&per_page=%d", workPageCount)
	var open, merged []*gitLabMergeRequest
	var issues []struct {
		Number    int        `json:"iid"`
		Title     string     `json:"title"`
		URL       string     `json:"web_url"`
		Labels    []string   `json:"labels"`
		UpdatedAt *time.Time `json:"updated_at"`
	}
	if err := together(
		func() error {
			return self.runJson(ctx, &open, "glab", "api", "--hostname", host, prefix+"merge_requests?state=opened&scope=created_by_me"+perPage)
		},
		func() error {
			return self.runJson(ctx, &merged, "glab", "api", "--hostname", host, prefix+"merge_requests?state=merged&scope=created_by_me&updated_after="+since.UTC().Format("2006-01-02T15:04:05Z")+perPage)
		},
		func() error {
			return self.runJson(ctx, &issues, "glab", "api", "--hostname", host, prefix+"issues?state=opened&scope=assigned_to_me"+perPage)
		},
	); err != nil {
		return nil, err
	}
	work := newRepositoryWork(len(open) >= workPageCount || len(issues) >= workPageCount)
	for _, each := range open {
		work.OpenChanges = append(work.OpenChanges, each.describe())
	}
	for _, each := range merged {
		if each.MergedAt != nil && !each.MergedAt.Before(since) {
			work.MergedChanges = append(work.MergedChanges, each.describe())
		}
	}
	for _, each := range issues {
		work.OpenIssues = append(work.OpenIssues, &RepositoryIssue{IssueNumber: each.Number, IssueTitle: each.Title, IssueURL: each.URL,
			LabelNames: append([]string{}, each.Labels...), UpdatedAt: each.UpdatedAt})
	}
	return work, nil
}

func newRepositoryWork(isTruncated bool) *RepositoryWork {
	return &RepositoryWork{OpenChanges: []*RepositoryChange{}, MergedChanges: []*RepositoryChange{}, OpenIssues: []*RepositoryIssue{}, IsTruncated: isTruncated}
}

// together runs each at once and gives every failure.
func together(runs ...func() error) error {
	failures := make(chan error, len(runs))
	for _, run := range runs {
		go func() {
			defer deferutil.Recover()
			failures <- deferutil.Protect(run)
		}()
	}
	var failed []error
	for range runs {
		if err := <-failures; err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
