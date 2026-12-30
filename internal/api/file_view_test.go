package api

import "testing"

// A file the person can look at is served in place, and nothing a sender
// chose is ever run: a page is its words, and an unknown type is a download.
func TestAFileIsShownInPlaceWhenItCanBeLookedAt(t *testing.T) {
	for _, example := range []struct {
		name, contentType, servedType, disposition string
	}{
		{"report.pdf", "application/pdf", "application/pdf", "inline"},
		{"walk.mp4", "video/mp4", "video/mp4", "inline"},
		{"memo.m4a", "audio/mp4", "audio/mp4", "inline"},
		{"scan.png", "image/png", "image/png", "inline"},
		{"notes.txt", "text/plain; charset=utf-8", "text/plain; charset=utf-8", "inline"},
		{"page.html", "text/html", "text/plain; charset=utf-8", "inline"},
		{"data.csv", "application/octet-stream", "text/plain; charset=utf-8", "inline"},
		{"drawing.svg", "image/svg+xml", "application/octet-stream", "attachment"},
		{"budget.xlsx", "application/vnd.ms-excel", "application/octet-stream", "attachment"},
	} {
		view := ViewOfFile(example.name, example.contentType)
		if view.ContentType != example.servedType || view.Disposition != example.disposition || view.ContentSecurityPolicy == "" {
			t.Errorf("%s: %+v", example.name, view)
		}
	}
	if view := ViewOfFile("page.html", "text/html"); view.ContentSecurityPolicy != filePolicySandboxed {
		t.Errorf("a page is not sandboxed: %q", view.ContentSecurityPolicy)
	}
}

// A file called a PDF is shown in place only when it begins as one, since a
// PDF is served without the sandbox; anything else under that name is a
// download.
func TestFileCalledPDFMustContainPDFData(t *testing.T) {
	if view := ViewOfContent("report.pdf", "application/pdf", []byte("%PDF-1.7\n...")); view.Disposition != "inline" || view.ContentSecurityPolicy != filePolicyPdf {
		t.Errorf("a PDF is %+v", view)
	}
	if view := ViewOfContent("report.pdf", "application/pdf", []byte("<html><script>alert(1)</script></html>")); view.Disposition != "attachment" || view.ContentType != "application/octet-stream" || view.ContentSecurityPolicy != filePolicySandboxed {
		t.Errorf("a page called a PDF is %+v", view)
	}
	if view := ViewOfContent("scan.png", "image/png", []byte("not checked")); view.Disposition != "inline" {
		t.Errorf("a picture is %+v", view)
	}
}
