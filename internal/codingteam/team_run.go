package codingteam

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/models"
)

const updateForRun = "update teanode computer to watch a GitHub Actions run or GitLab pipeline"

func canReadRuns(one *Computer) bool {
	return one.HasFeature(computer.FeatureCodingTeam) && one.HasFeature(computer.FeatureTeamRuns)
}

type watchPage struct {
	kind          models.CodingWatchKind
	address       string
	repositoryUrl string
	runId         int64
}

var gitHubPage = regexp.MustCompile(`^(/[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+)/(pull|actions/runs)/([1-9][0-9]*)(/.*)?$`)
var gitLabPage = regexp.MustCompile(`^(/[\pL\pN_.-]+(?:/[\pL\pN_.-]+)+)/-/(merge_requests|pipelines)/([1-9][0-9]*)(/.*)?$`)

// Keep only the repository and number, never a query, fragment or tab name.
func watchPageOf(address string) *watchPage {
	page, err := url.Parse(address)
	if err != nil || page.Scheme != "https" || page.Hostname() == "" || page.User != nil || strings.ContainsAny(page.Host, "\"' ") {
		return nil
	}
	pattern := gitLabPage
	if page.Host == "github.com" {
		pattern = gitHubPage
	}
	match := pattern.FindStringSubmatch(page.Path)
	if match == nil || strings.Contains(match[1]+"/", "/../") || strings.Contains(match[1]+"/", "/./") {
		return nil
	}
	number, err := strconv.ParseInt(match[3], 10, 64)
	if err != nil {
		return nil
	}
	page.Path, page.RawPath, page.RawQuery, page.Fragment, page.ForceQuery = match[1], "", "", "", false
	watched := &watchPage{kind: models.CodingWatchChange, repositoryUrl: page.String()}
	page.Path = strings.TrimSuffix(match[0], match[4])
	watched.address = page.String()
	if match[2] == "actions/runs" || match[2] == "pipelines" {
		if match[4] != "" && match[4] != "/" {
			return nil
		}
		watched.kind, watched.runId = models.CodingWatchRun, number
	}
	return watched
}

func quotedRunName(name string) string {
	name = strings.Map(func(character rune) rune {
		if !unicode.IsPrint(character) {
			return -1
		}
		return character
	}, typableText(name))
	return strconv.Quote(cutMarked(name, 80))
}

func runNews(address string, run *computer.RepositoryRun) string {
	var line strings.Builder
	line.WriteString(address)
	if run.RunName != "" {
		fmt.Fprintf(&line, " name %s", quotedRunName(run.RunName))
	}
	if run.BranchName != "" {
		fmt.Fprintf(&line, " branch %s", quotedRunName(run.BranchName))
	}
	fmt.Fprintf(&line, " ended with %s", run.Outcome)
	if len(run.FailedJobs) > 0 {
		line.WriteString(", failed jobs ")
		shown := min(10, len(run.FailedJobs))
		for index, name := range run.FailedJobs[:shown] {
			if index > 0 {
				line.WriteString(", ")
			}
			line.WriteString(quotedRunName(name))
		}
		if others := run.FailedJobCount - shown; others > 0 {
			fmt.Fprintf(&line, " and %d more", others)
		}
	}
	return line.String()
}
