package computer

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// FeatureTeamRuns distinguishes computers that understand RunID in herdr_work.
const FeatureTeamRuns = "team_runs"

// RepositoryRun has an empty Outcome until the run ends.
type RepositoryRun struct {
	RunName        string   `json:"runName"`
	BranchName     string   `json:"branchName"`
	Outcome        string   `json:"outcome"`
	FailedJobs     []string `json:"failedJobs"`
	FailedJobCount int      `json:"failedJobCount"`
	IsUnavailable  bool     `json:"isUnavailable"`
}

type runJob struct {
	Name       string `json:"name"`
	Conclusion string `json:"conclusion"`
	JobStatus  string `json:"status"`
}

var unavailableRun = regexp.MustCompile(`(?i)\b(HTTP (401|403|404|410)|401 unauthorized|403 forbidden|404 not found|410 gone)\b|: (401|403|404|410)\b|not installed on this computer|auth login|authentication required`)

func (self *Herdr) repositoryRun(ctx context.Context, repositoryUrl string, runId int64) (*RepositoryWork, error) {
	page, err := url.Parse(repositoryUrl)
	if err != nil || page.Scheme != "https" || page.Host == "" || page.User != nil || page.Path == "" {
		return nil, fmt.Errorf("computer: expected an HTTPS repository page")
	}
	ctx, cancel := context.WithTimeout(ctx, workWait)
	defer cancel()
	project := strings.Trim(page.Path, "/")
	run := &RepositoryRun{}
	if page.Host == "github.com" {
		err = self.gitHubRun(ctx, project, runId, run)
	} else {
		err = self.gitLabPipeline(ctx, page.Host, project, runId, run)
	}
	if err != nil {
		if !unavailableRun.MatchString(err.Error()) || strings.Contains(strings.ToLower(err.Error()), "rate limit") {
			return nil, err
		}
		run = &RepositoryRun{IsUnavailable: true}
	}
	return &RepositoryWork{RepositoryURL: repositoryUrl, AskedRun: run}, nil
}

func (self *Herdr) gitHubRun(ctx context.Context, project string, runId int64, run *RepositoryRun) error {
	endpoint := fmt.Sprintf("repos/%s/actions/runs/%d", project, runId)
	var found struct {
		Name       string `json:"name"`
		HeadBranch string `json:"head_branch"`
		RunStatus  string `json:"status"`
		Conclusion string `json:"conclusion"`
		RunAttempt int    `json:"run_attempt"`
	}
	if err := self.runJson(ctx, &found, "gh", "api", "--hostname", "github.com", endpoint); err != nil {
		return err
	}
	if found.RunStatus != "completed" {
		return nil
	}
	run.RunName, run.BranchName, run.Outcome = found.Name, found.HeadBranch, found.Conclusion
	// A rerun can start between the two reads.
	for page := 1; ; page++ {
		var batch struct {
			Jobs       []runJob `json:"jobs"`
			TotalCount int      `json:"total_count"`
		}
		jobs := fmt.Sprintf("%s/attempts/%d/jobs?per_page=%d&page=%d", endpoint, found.RunAttempt, workPageCount, page)
		if err := self.runJson(ctx, &batch, "gh", "api", "--hostname", "github.com", jobs); err != nil {
			return err
		}
		run.noteFailures(batch.Jobs)
		if page*workPageCount >= batch.TotalCount || len(batch.Jobs) == 0 {
			return nil
		}
	}
}

func (self *Herdr) gitLabPipeline(ctx context.Context, host, project string, runId int64, run *RepositoryRun) error {
	endpoint := fmt.Sprintf("projects/%s/pipelines/%d", url.PathEscape(project), runId)
	var found struct {
		Name           string `json:"name"`
		Ref            string `json:"ref"`
		PipelineStatus string `json:"status"`
	}
	if err := self.runJson(ctx, &found, "glab", "api", "--hostname", host, endpoint); err != nil {
		return err
	}
	switch found.PipelineStatus {
	case "success", "failed", "canceled", "skipped":
		run.RunName, run.BranchName, run.Outcome = found.Name, found.Ref, found.PipelineStatus
	default:
		return nil
	}
	for page := 1; ; page++ {
		var jobs []runJob
		path := fmt.Sprintf("%s/jobs?scope[]=failed&per_page=%d&page=%d", endpoint, workPageCount, page)
		if err := self.runJson(ctx, &jobs, "glab", "api", "--hostname", host, path); err != nil {
			return err
		}
		run.noteFailures(jobs)
		if len(jobs) < workPageCount {
			return nil
		}
	}
}

func (self *RepositoryRun) noteFailures(jobs []runJob) {
	for _, job := range jobs {
		if job.Conclusion == "failure" || job.Conclusion == "timed_out" || job.Conclusion == "startup_failure" || job.JobStatus == "failed" {
			self.FailedJobCount++
			if len(self.FailedJobs) < 10 {
				self.FailedJobs = append(self.FailedJobs, job.Name)
			}
		}
	}
}
