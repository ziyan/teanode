package api

import (
	"bytes"
	"path/filepath"
	"strings"
)

// How a file is handed to a browser so that the person can look at it
// without downloading it: a picture, a video or a sound as itself, a PDF in
// the browser's own viewer, and a text file as its words. Anything else is a
// download under a type that says nothing about how to run it, so a browser
// never runs what somebody sent.

// FileView is the headers a file is served with.
type FileView struct {
	ContentType string
	// Disposition is inline or attachment.
	Disposition string
	// ContentSecurityPolicy is the policy the file is served under.
	ContentSecurityPolicy string
}

// filePolicySandboxed is a file that loads nothing and runs nothing, which
// the dashboard may still frame in its preview.
const filePolicySandboxed = "default-src 'none'; sandbox; frame-ancestors 'self' chrome-extension:"

// filePolicyPDF only says who may frame the file: the dashboard and the
// extension's side panel. A sandbox would stop the browser's PDF viewer, which
// runs nothing of this origin's.
const filePolicyPDF = "frame-ancestors 'self' chrome-extension:"

// ViewOfFile is how a file of this name and type is served to be looked at.
func ViewOfFile(name, contentType string) FileView {
	mediaType := MediaTypeOf(contentType)
	switch {
	case strings.HasPrefix(mediaType, "image/") && mediaType != "image/svg+xml":
		return FileView{ContentType: mediaType, Disposition: "inline", ContentSecurityPolicy: filePolicySandboxed}
	case strings.HasPrefix(mediaType, "video/"), strings.HasPrefix(mediaType, "audio/"):
		return FileView{ContentType: mediaType, Disposition: "inline", ContentSecurityPolicy: filePolicySandboxed}
	case mediaType == "application/pdf":
		return FileView{ContentType: mediaType, Disposition: "inline", ContentSecurityPolicy: filePolicyPDF}
	case IsTextFile(name, mediaType):
		// A page or a script included: shown as its words, never run.
		return FileView{ContentType: "text/plain; charset=utf-8", Disposition: "inline", ContentSecurityPolicy: filePolicySandboxed}
	}
	return FileView{ContentType: "application/octet-stream", Disposition: "attachment", ContentSecurityPolicy: filePolicySandboxed}
}

// ViewOfContent is ViewOfFile for these bytes: a file called a PDF that does
// not begin as one is a download. A PDF is the one kind served without the
// sandbox, so it is held to being what the sender says it is.
func ViewOfContent(name, contentType string, content []byte) FileView {
	view := ViewOfFile(name, contentType)
	if view.ContentType == "application/pdf" && !IsPDF(content) {
		return FileView{ContentType: "application/octet-stream", Disposition: "attachment", ContentSecurityPolicy: filePolicySandboxed}
	}
	return view
}

// IsPDF says whether the bytes begin as a PDF does: `%PDF-` within the first
// kilobyte, where readers look for it.
func IsPDF(content []byte) bool {
	return bytes.Contains(content[:min(len(content), 1024)], []byte("%PDF-"))
}

// IsTextFile says whether a file is text a person reads as it is, by its
// type or else by its name.
func IsTextFile(name, contentType string) bool {
	mediaType := MediaTypeOf(contentType)
	switch {
	case strings.HasPrefix(mediaType, "text/"):
		return true
	case mediaType == "application/json", mediaType == "application/xml", mediaType == "application/yaml",
		mediaType == "application/x-yaml", mediaType == "application/javascript", mediaType == "application/x-sh":
		return true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".yaml", ".yml", ".xml", ".log", ".ini", ".toml", ".sh", ".py", ".go", ".js", ".ts", ".eml":
		return true
	}
	return false
}

// MediaTypeOf is a content type without its parameters, in lower case.
func MediaTypeOf(contentType string) string {
	mediaType, _, _ := strings.Cut(contentType, ";")
	return strings.ToLower(strings.TrimSpace(mediaType))
}
