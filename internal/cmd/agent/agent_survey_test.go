package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/cmd/cmdtest"
)

// backgroundWorkServer answers the background work documents: a survey
// started is running for the first askCount reads of it, and then has
// finished with finishedWork.
func backgroundWorkServer(test *testing.T, askCount int, finishedWork string) (*httptest.Server, func() []map[string]any) {
	test.Helper()
	var mutex sync.Mutex
	var asked []map[string]any
	readCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var document struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(request.Body).Decode(&document); err != nil {
			response.WriteHeader(http.StatusBadRequest)
			return
		}
		mutex.Lock()
		defer mutex.Unlock()
		asked = append(asked, document.Variables)
		response.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(document.Query, "StartAgentSurvey"):
			_, _ = response.Write([]byte(`{"data":{"StartAgentSurvey":{"id":"work-1","workKind":"survey","workStatus":"queued","title":"Survey: the orchards","createdAt":"2026-09-29T10:00:00Z"}}}`))
		case strings.Contains(document.Query, "GetAgentBackgroundWork"):
			readCount++
			if readCount <= askCount {
				_, _ = response.Write([]byte(`{"data":{"GetAgentBackgroundWork":{"id":"work-1","workKind":"survey","workStatus":"running","createdAt":"2026-09-29T10:00:00Z"}}}`))
				return
			}
			_, _ = response.Write([]byte(`{"data":{"GetAgentBackgroundWork":` + finishedWork + `}}`))
		case strings.Contains(document.Query, "ListAgentBackgroundWork"):
			_, _ = response.Write([]byte(`{"data":{"ListAgentBackgroundWork":[{"id":"work-2","workKind":"subagent","workStatus":"running","title":"count the invoices","createdAt":"2026-09-29T10:00:00Z"},` +
				`{"id":"work-1","workKind":"survey","workStatus":"done","title":"Survey: the orchards","createdAt":"2026-09-29T09:00:00Z"}]}}`))
		case strings.Contains(document.Query, "StopAgentBackgroundWork"):
			_, _ = response.Write([]byte(`{"data":{"StopAgentBackgroundWork":{"id":"work-2","workKind":"subagent","workStatus":"stopped","title":"count the invoices","createdAt":"2026-09-29T10:00:00Z"}}}`))
		default:
			response.WriteHeader(http.StatusBadRequest)
		}
	}))
	test.Cleanup(server.Close)
	return server, func() []map[string]any {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]map[string]any(nil), asked...)
	}
}

const finishedSurvey = `{"id":"work-1","workKind":"survey","workStatus":"done","createdAt":"2026-09-29T10:00:00Z",` +
	`"resultText":"## Strengths\n\nThe orchards are pruned (projects/orchard-north#1).\n\n---\n\nCovered: ` + "`projects/orchard-north`" + `.","runIds":["run-1","run-2"]}`

// The survey command starts a survey and asks for it until it has
// finished, rather than holding one request open, then prints the report
// and the runs it made.
func TestTheSurveyCommandStartsASurveyAndWaitsForItsReport(test *testing.T) {
	setSurveyPollEvery(test, 10*time.Millisecond)
	server, asked := backgroundWorkServer(test, 2, finishedSurvey)

	printed := cmdtest.RunAgainst(test, NewCommand(), server, "survey", "--scope", "themes/orchard-work", "what are the strengths of the orchards?")
	if !strings.HasPrefix(printed, "## Strengths") || !strings.Contains(printed, "Covered: `projects/orchard-north`.") ||
		!strings.Contains(printed, "'teanode agent run show': run-1, run-2") {
		test.Errorf("the survey printed %q", printed)
	}
	sent := asked()
	if len(sent) != 4 || sent[0]["scopePath"] != "themes/orchard-work" || sent[0]["question"] != "what are the strengths of the orchards?" {
		test.Fatalf("one start and three reads: %v", sent)
	}
	for _, read := range sent[1:] {
		if read["id"] != "work-1" {
			test.Errorf("a read of another: %v", read)
		}
	}
}

// With --no-wait it prints the id and returns; a survey of everything
// sends no scope; one that failed says why.
func TestTheSurveyCommandReturnsAtOnceOrSaysWhyItFailed(test *testing.T) {
	setSurveyPollEvery(test, 10*time.Millisecond)
	server, asked := backgroundWorkServer(test, 0, `{"id":"work-1","workKind":"survey","workStatus":"failed","errorMessage":"nothing in that scope has an overview yet","createdAt":"2026-09-29T10:00:00Z"}`)

	if printed := cmdtest.RunAgainst(test, NewCommand(), server, "survey", "--no-wait", "what", "is", "everything?"); strings.TrimSpace(printed) != "work-1" {
		test.Errorf("--no-wait printed %q", printed)
	}
	if sent := asked(); len(sent) != 1 || sent[0]["question"] != "what is everything?" {
		test.Fatalf("one start and no read: %v", sent)
	} else if _, isSent := sent[0]["scopePath"]; isSent {
		test.Errorf("a survey of everything sent a scope: %v", sent[0])
	}

	var written bytes.Buffer
	command := &cli.Command{
		Name: "fixture", Writer: &written,
		Flags:    []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}},
		Commands: []*cli.Command{NewCommand()},
	}
	err := command.Run(test.Context(), []string{"fixture", "agent", "survey", "what went wrong?"})
	if err == nil || !strings.Contains(err.Error(), "failed") || !strings.Contains(err.Error(), "nothing in that scope has an overview yet") {
		test.Errorf("a failed survey says why: %v", err)
	}
}

// The background work is listed newest first, one line each, and one is
// stopped by its id.
func TestTheBackgroundCommandListsAndStops(test *testing.T) {
	server, asked := backgroundWorkServer(test, 0, finishedSurvey)
	listed := cmdtest.RunAgainst(test, NewCommand(), server, "background", "list")
	lines := strings.Split(strings.TrimSpace(listed), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "work-2  subagent  running") || !strings.Contains(lines[1], "work-1  survey  finished") ||
		!strings.HasSuffix(lines[1], "Survey: the orchards") {
		test.Errorf("listed %q", listed)
	}
	if stopped := cmdtest.RunAgainst(test, NewCommand(), server, "background", "stop", "work-2"); strings.TrimSpace(stopped) != "work-2: stopped" {
		test.Errorf("stopped %q", stopped)
	}
	if shown := cmdtest.RunAgainst(test, NewCommand(), server, "background", "show", "work-1"); !strings.HasPrefix(shown, "## Strengths") {
		test.Errorf("shown %q", shown)
	}
	if sent := asked(); sent[1]["id"] != "work-2" || sent[2]["id"] != "work-1" {
		test.Errorf("sent %v", sent)
	}
}

// runSurveyAgainst runs the survey command against a server and hands
// back what it printed, what it said on the side, and how it ended.
func runSurveyAgainst(ctx context.Context, server *httptest.Server, question string) (string, string, error) {
	var written, said bytes.Buffer
	command := &cli.Command{
		Name: "fixture", Writer: &written, ErrWriter: &said,
		Flags:    []cli.Flag{&cli.StringFlag{Name: "url", Value: server.URL}, &cli.StringFlag{Name: "token", Value: "fixture-token"}},
		Commands: []*cli.Command{NewCommand()},
	}
	err := command.Run(ctx, []string{"fixture", "agent", "survey", question})
	return written.String(), said.String(), err
}

// A read the proxy in front of a restarting server fails is asked again,
// and the report is printed with the survey's id once it has finished.
func TestTheSurveyCommandAsksAgainAfterAPassingFailure(test *testing.T) {
	surveyWaitFor(test, 10*time.Millisecond, time.Minute)
	inner, _ := backgroundWorkServer(test, 1, finishedSurvey)
	var mutex sync.Mutex
	readCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		if strings.Contains(string(body), "GetAgentBackgroundWork") {
			var isFirstRead bool
			func() {
				mutex.Lock()
				defer mutex.Unlock()
				readCount++
				isFirstRead = readCount == 1
			}()
			if isFirstRead {
				response.WriteHeader(http.StatusBadGateway)
				_, _ = response.Write([]byte("<html>Bad Gateway</html>"))
				return
			}
		}
		forwarded, err := http.Post(inner.URL+request.URL.Path, "application/json", bytes.NewReader(body))
		if err != nil {
			response.WriteHeader(http.StatusInternalServerError)
			return
		}
		defer func() { _ = forwarded.Body.Close() }()
		response.Header().Set("Content-Type", "application/json")
		_, _ = io.Copy(response, forwarded.Body)
	}))
	test.Cleanup(server.Close)

	printed, said, err := runSurveyAgainst(test.Context(), server, "what are the strengths of the orchards?")
	if err != nil {
		test.Fatalf("a passing failure ended the wait: %s", err)
	}
	if !strings.HasPrefix(printed, "## Strengths") || !strings.Contains(printed, "'teanode agent background show work-1'") {
		test.Errorf("the report and its id: %q", printed)
	}
	if !strings.Contains(said, "cannot read the survey work-1 just now") || !strings.Contains(said, "502") {
		test.Errorf("the failure is said on the side: %q", said)
	}
	mutex.Lock()
	defer mutex.Unlock()
	if readCount < 3 {
		test.Errorf("read %d times", readCount)
	}
}

// Waiting stops after its bound, or when the command is interrupted, and
// either way names the survey and how to read it later; a failure that
// is not a passing one ends the wait at once, naming it too.
func TestTheSurveyCommandNamesTheSurveyWhenItStopsWaiting(test *testing.T) {
	surveyWaitFor(test, 10*time.Millisecond, 50*time.Millisecond)
	server, _ := backgroundWorkServer(test, 1000, finishedSurvey)
	_, _, err := runSurveyAgainst(test.Context(), server, "what is everything?")
	if err == nil || !strings.Contains(err.Error(), "stopped waiting after") || !strings.Contains(err.Error(), "'teanode agent background show work-1'") {
		test.Errorf("the bound: %v", err)
	}

	surveyWaitFor(test, 10*time.Millisecond, time.Minute)
	ctx, cancel := context.WithTimeout(test.Context(), 100*time.Millisecond)
	defer cancel()
	_, _, err = runSurveyAgainst(ctx, server, "what is everything?")
	if err == nil || !strings.Contains(err.Error(), "goes on as work-1") || !strings.Contains(err.Error(), "'teanode agent background show work-1'") {
		test.Errorf("interrupted: %v", err)
	}

	refusing := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		response.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(body), "StartAgentSurvey") {
			_, _ = response.Write([]byte(`{"data":{"StartAgentSurvey":{"id":"work-1","workKind":"survey","workStatus":"queued","createdAt":"2026-09-29T10:00:00Z"}}}`))
			return
		}
		_, _ = response.Write([]byte(`{"errors":[{"message":"the agent is off"}]}`))
	}))
	test.Cleanup(refusing.Close)
	_, _, err = runSurveyAgainst(test.Context(), refusing, "what is everything?")
	if err == nil || !strings.Contains(err.Error(), "the agent is off") || !strings.Contains(err.Error(), "work-1") {
		test.Errorf("a refusal: %v", err)
	}
}

func setSurveyPollEvery(test *testing.T, pollEvery time.Duration) {
	test.Helper()
	polled := surveyPollEvery
	surveyPollEvery = pollEvery
	test.Cleanup(func() { surveyPollEvery = polled })
}

// surveyWaitFor sets how the survey command waits, for one test.
func surveyWaitFor(test *testing.T, pollEvery, waitLongest time.Duration) {
	test.Helper()
	polled, retried, waited := surveyPollEvery, surveyRetryLongest, surveyWaitLongest
	surveyPollEvery, surveyRetryLongest, surveyWaitLongest = pollEvery, 4*pollEvery, waitLongest
	test.Cleanup(func() { surveyPollEvery, surveyRetryLongest, surveyWaitLongest = polled, retried, waited })
}
