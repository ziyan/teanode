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

// RepositoryWork is a repository's open and lately merged work.
type RepositoryWork struct {
	RepositoryURL string              `json:"repositoryUrl"`
	OpenChanges   []*RepositoryChange `json:"openChanges"`
	MergedChanges []*RepositoryChange `json:"mergedChanges"`
	OpenIssues    []*RepositoryIssue  `json:"openIssues"`
	// IsTruncated says there are more open changes or tickets than are here.
	IsTruncated bool      `json:"isTruncated,omitempty"`
	ReadAt      time.Time `json:"readAt"`
}

// RepositoryChange is a pull or merge request of the person's.
type RepositoryChange struct {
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
	ChangeChecksState string     `json:"changeChecksState,omitempty"`
	UpdatedAt         *time.Time `json:"updatedAt,omitempty"`
	MergedAt          *time.Time `json:"mergedAt,omitempty"`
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

// repositoryWork is the work of one repository, read at most every two
// minutes.
func (self *Herdr) repositoryWork(ctx context.Context, repositoryUrl string, mergedSince *time.Time) (*RepositoryWork, error) {
	parsed, err := url.Parse(repositoryUrl)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || strings.Trim(parsed.Path, "/") == "" {
		return nil, fmt.Errorf("%q is not the page of a repository", repositoryUrl)
	}
	now := time.Now()
	since := now.Add(-24 * time.Hour)
	if mergedSince != nil && mergedSince.Before(now) {
		since = *mergedSince
	}
	self.team.mutex.Lock()
	kept := self.team.work[repositoryUrl]
	self.team.mutex.Unlock()
	if kept != nil && now.Sub(kept.readAt) < workKept && !kept.since.After(since) {
		return kept.work, nil
	}
	ctx, cancel := context.WithTimeout(ctx, workWait)
	defer cancel()
	path := strings.Trim(parsed.Path, "/")
	var work *RepositoryWork
	if parsed.Host == "github.com" {
		work, err = self.gitHubWork(ctx, path, since)
	} else {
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
	self.team.work[repositoryUrl] = &keptWork{work: work, since: since, readAt: now}
	return work, nil
}

// runJSON runs a program that prints JSON and decodes it.
func (self *Herdr) runJSON(ctx context.Context, result any, name string, arguments ...string) error {
	program := findProgram(self.home, name)
	if program == "" {
		return fmt.Errorf("%s is not installed on this computer", name)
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
			said = err.Error()
		}
		return fmt.Errorf("%s: %s", name, said)
	}
	if err := json.Unmarshal(output.Bytes(), result); err != nil {
		return fmt.Errorf("%s answered something unreadable: %w", name, err)
	}
	return nil
}

func (self *Herdr) gitHubWork(ctx context.Context, repository string, since time.Time) (*RepositoryWork, error) {
	type pullRequest struct {
		Number           int              `json:"number"`
		Title            string           `json:"title"`
		URL              string           `json:"url"`
		HeadRefName      string           `json:"headRefName"`
		IsDraft          bool             `json:"isDraft"`
		Mergeable        string           `json:"mergeable"`
		AutoMergeRequest *json.RawMessage `json:"autoMergeRequest"`
		UpdatedAt        *time.Time       `json:"updatedAt"`
		MergedAt         *time.Time       `json:"mergedAt"`
		Checks           []gitHubCheck    `json:"statusCheckRollup"`
	}
	describe := func(each *pullRequest) *RepositoryChange {
		return &RepositoryChange{ChangeNumber: each.Number, ChangeTitle: each.Title, ChangeURL: each.URL, BranchName: each.HeadRefName,
			IsDraft: each.IsDraft, HasConflict: each.Mergeable == "CONFLICTING", IsMergingItself: each.AutoMergeRequest != nil && string(*each.AutoMergeRequest) != "null",
			ChangeChecksState: gitHubChecksState(each.Checks), UpdatedAt: each.UpdatedAt, MergedAt: each.MergedAt}
	}
	var login struct {
		Login string `json:"login"`
	}
	if err := self.runJSON(ctx, &login, "gh", "api", "user"); err != nil {
		return nil, err
	}
	// In a repository of their own every ticket is theirs; in somebody
	// else's, those assigned to them.
	owner, _, _ := strings.Cut(repository, "/")
	issueArguments := []string{"issue", "list", "--repo", repository, "--state", "open", "--limit", fmt.Sprint(workIssueCount), "--json", "number,title,url,labels,updatedAt"}
	if !strings.EqualFold(owner, login.Login) {
		issueArguments = append(issueArguments, "--assignee", "@me")
	}
	var open, merged []*pullRequest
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
			return self.runJSON(ctx, &open, "gh", "pr", "list", "--repo", repository, "--author", "@me", "--state", "open", "--limit", fmt.Sprint(workPageCount),
				"--json", "number,title,url,headRefName,isDraft,mergeable,autoMergeRequest,updatedAt,statusCheckRollup")
		},
		func() error {
			return self.runJSON(ctx, &merged, "gh", "pr", "list", "--repo", repository, "--author", "@me", "--state", "merged", "--limit", fmt.Sprint(workMergedCount),
				"--search", "merged:>="+since.UTC().Format("2006-01-02T15:04:05Z"), "--json", "number,title,url,headRefName,mergedAt")
		},
		func() error {
			err := self.runJSON(ctx, &issues, "gh", issueArguments...)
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
		work.OpenChanges = append(work.OpenChanges, describe(each))
	}
	for _, each := range merged {
		work.MergedChanges = append(work.MergedChanges, describe(each))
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
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

func gitHubChecksState(checks []gitHubCheck) string {
	state := ""
	for _, check := range checks {
		switch {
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

func (self *Herdr) gitLabWork(ctx context.Context, host, project string, since time.Time) (*RepositoryWork, error) {
	type mergeRequest struct {
		Number          int        `json:"iid"`
		Title           string     `json:"title"`
		URL             string     `json:"web_url"`
		SourceBranch    string     `json:"source_branch"`
		IsDraft         bool       `json:"draft"`
		HasConflicts    bool       `json:"has_conflicts"`
		IsMergingItself bool       `json:"merge_when_pipeline_succeeds"`
		MergeStatus     string     `json:"detailed_merge_status"`
		UpdatedAt       *time.Time `json:"updated_at"`
		MergedAt        *time.Time `json:"merged_at"`
	}
	describe := func(each *mergeRequest) *RepositoryChange {
		change := &RepositoryChange{ChangeNumber: each.Number, ChangeTitle: each.Title, ChangeURL: each.URL, BranchName: each.SourceBranch,
			IsDraft: each.IsDraft, HasConflict: each.HasConflicts, IsMergingItself: each.IsMergingItself, UpdatedAt: each.UpdatedAt, MergedAt: each.MergedAt}
		switch each.MergeStatus {
		case "ci_still_running":
			change.ChangeChecksState = ChangeChecksRunning
		case "ci_must_pass":
			change.ChangeChecksState = ChangeChecksFailed
		case "mergeable":
			change.ChangeChecksState = ChangeChecksPassed
		}
		return change
	}
	prefix := "projects/" + url.PathEscape(project) + "/"
	perPage := fmt.Sprintf("&per_page=%d", workPageCount)
	var open, merged []*mergeRequest
	var issues []struct {
		Number    int        `json:"iid"`
		Title     string     `json:"title"`
		URL       string     `json:"web_url"`
		Labels    []string   `json:"labels"`
		UpdatedAt *time.Time `json:"updated_at"`
	}
	if err := together(
		func() error {
			return self.runJSON(ctx, &open, "glab", "api", "--hostname", host, prefix+"merge_requests?state=opened&scope=created_by_me"+perPage)
		},
		func() error {
			return self.runJSON(ctx, &merged, "glab", "api", "--hostname", host, prefix+"merge_requests?state=merged&scope=created_by_me&updated_after="+since.UTC().Format("2006-01-02T15:04:05Z")+perPage)
		},
		func() error {
			return self.runJSON(ctx, &issues, "glab", "api", "--hostname", host, prefix+"issues?state=opened&scope=assigned_to_me"+perPage)
		},
	); err != nil {
		return nil, err
	}
	work := newRepositoryWork(len(open) >= workPageCount || len(issues) >= workPageCount)
	for _, each := range open {
		work.OpenChanges = append(work.OpenChanges, describe(each))
	}
	for _, each := range merged {
		if each.MergedAt != nil && !each.MergedAt.Before(since) {
			work.MergedChanges = append(work.MergedChanges, describe(each))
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
		go func() { failures <- run() }()
	}
	var failed []error
	for range runs {
		if err := <-failures; err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}
