package computer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRepositoryRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test commands are shell scripts")
	}
	directory := t.TempDir()
	t.Setenv("PATH", directory)
	reader := &Herdr{home: directory}
	for _, program := range []string{"gh", "glab"} {
		if err := os.WriteFile(filepath.Join(directory, program), []byte(`#!/bin/sh
echo "$*" >> requests
case "$*" in
    "api --hostname github.com repos/example/garden/actions/runs/1") echo '{"status":"in_progress"}' ;;
    "api --hostname github.com repos/example/garden/actions/runs/2") echo '{"status":"completed","run_attempt":3,"name":"Check","head_branch":"next","conclusion":"failure"}' ;;
    *"/runs/2/attempts/3/jobs?per_page=100&page=1") echo '{"total_count":101,"jobs":[{"name":"build","conclusion":"failure"},{"name":"lint","conclusion":"success"}]}' ;;
    *"/runs/2/attempts/3/jobs?per_page=100&page=2") echo '{"total_count":101,"jobs":[{"name":"test","conclusion":"timed_out"}]}' ;;
    "api --hostname git.example.org projects/group%2Fsubgroup%2Fgarden/pipelines/3") echo '{"ref":"main","status":"failed"}' ;;
    *"/pipelines/3/jobs?scope[]=failed&per_page=100&page=1") echo '[{"name":"test","status":"failed"}]' ;;
    *"/4") echo "not found (HTTP 404)" >&2; exit 1 ;;
    *"/5") echo "HTTP 403: rate limit exceeded" >&2; exit 1 ;;
    *"/6") echo "403 Forbidden" >&2; exit 1 ;;
    *) echo "unexpected request $*" >&2; exit 1 ;;
esac
`), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	const repository = "https://github.com/example/garden"
	const project = "https://git.example.org/group/subgroup/garden"
	read := func(address string, runId int64) *RepositoryRun {
		t.Helper()
		work, err := reader.repositoryRun(t.Context(), address, runId)
		if err != nil {
			t.Fatal(err)
		}
		return work.AskedRun
	}
	if run := read(repository, 1); run.Outcome != "" || run.IsUnavailable {
		t.Fatalf("pending: %+v", run)
	}
	if run := read(repository, 2); run.Outcome != "failure" || run.RunName != "Check" || run.BranchName != "next" || strings.Join(run.FailedJobs, ",") != "build,test" {
		t.Fatalf("run: %+v", run)
	}
	if run := read(project, 3); run.Outcome != "failed" || run.BranchName != "main" || strings.Join(run.FailedJobs, ",") != "test" {
		t.Fatalf("pipeline: %+v", run)
	}
	if !read(repository, 4).IsUnavailable || !read(project, 6).IsUnavailable {
		t.Fatal("expected a final refusal")
	}
	if _, err := reader.repositoryRun(t.Context(), repository, 5); err == nil {
		t.Fatal("a rate limit should be retried")
	}
	requests, err := os.ReadFile(filepath.Join(directory, "requests"))
	if err != nil || strings.Count(string(requests), "\n") != 9 {
		t.Fatalf("requests: %s (%v)", requests, err)
	}
}
