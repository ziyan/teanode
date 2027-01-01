package turns

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/models"
)

// A phone's video player asks for a range of bytes, then for more, and
// gives up on a server that answers each with the whole file.
func TestAnAttachmentIsServedByTheByteRangeAskedFor(test *testing.T) {
	test.Parallel()
	attachment := &models.AgentAttachment{ID: "attachment-1", Name: "walkthrough.mp4", ContentType: "video/mp4", CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	content := []byte("0123456789")

	request := httptest.NewRequest(http.MethodGet, "/api/v1/agent/attachments/attachment-1", nil)
	request.Header.Set("Range", "bytes=2-5")
	recorder := httptest.NewRecorder()
	writeAgentAttachment(recorder, request, attachment, content)
	if recorder.Code != http.StatusPartialContent || recorder.Body.String() != "2345" {
		test.Fatalf("a range: %d %q", recorder.Code, recorder.Body.String())
	}
	if contentRange := recorder.Header().Get("Content-Range"); contentRange != "bytes 2-5/10" {
		test.Fatalf("Content-Range: %q", contentRange)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "video/mp4" {
		test.Fatalf("Content-Type: %q", contentType)
	}

	request = httptest.NewRequest(http.MethodHead, "/api/v1/agent/attachments/attachment-1", nil)
	recorder = httptest.NewRecorder()
	writeAgentAttachment(recorder, request, attachment, content)
	if recorder.Code != http.StatusOK || recorder.Body.Len() != 0 || recorder.Header().Get("Accept-Ranges") != "bytes" || recorder.Header().Get("Content-Length") != "10" {
		test.Fatalf("HEAD: %d %q %v", recorder.Code, recorder.Body.String(), recorder.Header())
	}
}

// A text file, a page handed over in a conversation included, is shown as
// its words, in a sandbox; a file that is not a picture, a sound, a video, a
// PDF, text or an artifact is handed over as a download, whatever type it
// was uploaded as.
func TestAnUnknownAttachmentIsADownload(test *testing.T) {
	test.Parallel()
	attachment := &models.AgentAttachment{ID: "attachment-2", Name: "page.html", ContentType: "text/html"}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/agent/attachments/attachment-2", nil)
	recorder := httptest.NewRecorder()
	writeAgentAttachment(recorder, request, attachment, []byte("<p>hello</p>"))
	if recorder.Header().Get("Content-Type") != "text/plain; charset=utf-8" || recorder.Header().Get("Content-Disposition") != `inline; filename="page.html"` ||
		!strings.Contains(recorder.Header().Get("Content-Security-Policy"), "sandbox") || recorder.Body.String() != "<p>hello</p>" {
		test.Fatalf("a page as its words: %v %q", recorder.Header(), recorder.Body.String())
	}

	sheet := &models.AgentAttachment{ID: "attachment-6", Name: "budget.xlsx", ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
	recorder = httptest.NewRecorder()
	writeAgentAttachment(recorder, request, sheet, []byte("PK"))
	if recorder.Header().Get("Content-Type") != "application/octet-stream" || recorder.Header().Get("Content-Disposition") != `attachment; filename="budget.xlsx"` {
		test.Fatalf("download: %v", recorder.Header())
	}
}

// A page or a PDF sent to the main chat opens in place: the page in the
// sandbox an artifact is shown in. A PDF handed over in a conversation opens
// in place too.
func TestAPageSentToTheMainChatOpensInItsSandbox(test *testing.T) {
	test.Parallel()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/agent/attachments/attachment-3", nil)
	recorder := httptest.NewRecorder()
	page := &models.AgentAttachment{ID: "attachment-3", Name: "notes.html", ContentType: "text/html; charset=utf-8", SentBy: "Example Coder"}
	writeAgentAttachment(recorder, request, page, []byte("<p>notes</p>"))
	if !strings.HasPrefix(recorder.Header().Get("Content-Disposition"), "inline") || !strings.Contains(recorder.Header().Get("Content-Security-Policy"), "sandbox allow-scripts") {
		test.Errorf("a sent page: %v", recorder.Header())
	}

	recorder = httptest.NewRecorder()
	document := &models.AgentAttachment{ID: "attachment-4", Name: "report.pdf", ContentType: "application/pdf", SentBy: "Example Coder"}
	writeAgentAttachment(recorder, request, document, []byte("%PDF-1.4"))
	if recorder.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(recorder.Header().Get("Content-Disposition"), "inline") ||
		!strings.Contains(recorder.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		test.Errorf("a sent PDF: %v", recorder.Header())
	}

	recorder = httptest.NewRecorder()
	handed := &models.AgentAttachment{ID: "attachment-5", Name: "report.pdf", ContentType: "application/pdf", MessageID: models.AttachmentMessageShared}
	writeAgentAttachment(recorder, request, handed, []byte("%PDF-1.4"))
	if recorder.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(recorder.Header().Get("Content-Disposition"), "inline") {
		test.Errorf("a PDF handed over in a conversation does not open in place: %v", recorder.Header())
	}
}
