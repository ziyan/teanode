package agent

import (
	"context"
	"fmt"
	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/memoryjobs"
	"github.com/ziyan/teanode/internal/models"
	"strings"
)

const decidersAtOnce = memoryjobs.DecidersAtOnce
const (
	// pictureLargest is the largest picture the night sends to a model.
	// The same number the memory tool's `look` holds the person's own
	// question to, so that what the night would not open is not opened
	// for them either; tools.PictureLargest says why.
	pictureLargest = tools.PictureLargest
)

// emptyFileBytes is below the size of any file with something in it: a
// blank line, a byte order mark.
const emptyFileBytes = 8

// unopenable is why nothing here can open this file, and "" for a picture
// the night could put to a model.
//
// Decided from the content type the scan recorded rather than from the
// bytes, which is the point: this runs before anything is fetched, and a
// file that is not a picture is never carried out of the store at all.
func unopenable(document *models.AgentDocument) string {
	contentType := document.ContentType()
	if contentType == "" {
		return "nothing said what kind of file it is, and only a picture can be read here"
	}
	if !IsImageAttachment(contentType) {
		// A text file is read as text where it arrives; one that reached
		// the night had nothing to read in it, which is the reason to
		// give, not that it is not a picture.
		if document.Bytes < emptyFileBytes {
			return "it is empty, so there is nothing in it to read"
		}
		if strings.HasPrefix(contentType, "text/") {
			return fmt.Sprintf("a %s file, and no words could be read out of it", contentType)
		}
		// A PDF or an office file is read on the computer, and one that
		// arrives here empty is one it could not read: a scan, most often,
		// which it reads once it has an OCR program, and then files again.
		if isReadOnTheComputer(contentType) {
			return fmt.Sprintf("a %s with no text the computer could read in it; a scan is read there "+
				"once pdftoppm and tesseract are installed, and filed again", documentKindName(contentType))
		}
		return fmt.Sprintf("a file of type %s is not a picture, and only a picture can be read here", contentType)
	}
	if document.Bytes > pictureLargest {
		return fmt.Sprintf("%s, larger than the %s a picture may be to be worth sending to a model",
			formatBytes(document.Bytes), formatBytes(pictureLargest))
	}
	return ""
}

// isReadOnTheComputer says whether a kind of file is one the computer
// turns into text itself: a PDF or an office document.
func isReadOnTheComputer(contentType string) bool {
	for _, marker := range []string{"pdf", "officedocument", "msword", "ms-excel", "ms-powerpoint", "opendocument", "rtf"} {
		if strings.Contains(contentType, marker) {
			return true
		}
	}
	return false
}

// documentKindName is what to call a PDF or an office file in a sentence.
func documentKindName(contentType string) string {
	switch {
	case strings.Contains(contentType, "pdf"):
		return "PDF"
	case strings.Contains(contentType, "presentation"), strings.Contains(contentType, "powerpoint"):
		return "presentation"
	case strings.Contains(contentType, "sheet"), strings.Contains(contentType, "excel"):
		return "spreadsheet"
	}
	return "document"
}

// attachmentLine is one file as the deciding call is shown it: everything
// that is free to know about it and nothing that costs anything.
//
// One line each, with what was said folded onto a second and its own
// newlines collapsed, because a message of six lines would otherwise read
// as six files.
func attachmentLine(document *models.AgentDocument) string {
	parts := []string{document.Cite()}
	if document.Bytes > 0 {
		parts = append(parts, formatBytes(document.Bytes))
	}
	if contentType := document.ContentType(); contentType != "" {
		parts = append(parts, contentType)
	}
	if where := attachmentWhere(document); where != "" {
		parts = append(parts, where)
	}
	if document.HappenedAt != nil {
		parts = append(parts, document.HappenedAt.Format("2 Jan 2006"))
	}
	line := strings.Join(parts, " — ")
	said := strings.Join(strings.Fields(metadataText(document, "said")), " ")
	if said == "" {
		return line
	}
	who := document.Author()
	if who != "" {
		who += ": "
	}
	return line + "\n    " + who + said
}

// attachmentWhere is where a file came from, in the words a person would
// use: the channel and the thread the record it arrived with was in.
func attachmentWhere(document *models.AgentDocument) string {
	var parts []string
	if channel := document.Channel(); channel != "" {
		parts = append(parts, "in "+channel)
	}
	if thread := document.Thread(); thread != "" {
		parts = append(parts, "thread "+thread)
	}
	return strings.Join(parts, ", ")
}

// metadataText is one string a scan recorded about a document.
func metadataText(document *models.AgentDocument, key string) string {
	if document == nil || document.Metadata == nil {
		return ""
	}
	if value, ok := document.Metadata[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

// deciderFor is the decision model, and whether there is one at all.
//
// Beside embedderFor, and for the same reason: it is a capability some
// providers have and most do not, so it is asked for by name. Empty
// configuration is the whole of "off" and every caller has a path that asks
// a language model instead.
func (self *Agent) deciderFor() (llm.Decider, bool) {
	configuration := self.settings.Configuration()
	if self.settings.Registry == nil || configuration.Agent.Models.Decide == "" {
		return nil, false
	}
	found, _, err := self.settings.Registry.Deciding()
	if err != nil {
		log.Warningf("no decision model: %s", err)
		return nil, false
	}
	return found, true
}

// readPicture sends one picture to the model and makes what it says the
// document's text. It answers whether the document ended with passages.
//
// Every way of failing leaves the document exactly as it was: no text, no
// decline, nothing marked read. The bytes may be there tomorrow, the
// model may answer tomorrow, and a file the night meant to open is worth
// coming back to. Marking it read on a failure is the one outcome that
// cannot be undone by trying again, because nothing ever comes back for a
// document that says it was read.
func (self *Agent) readPicture(ctx context.Context, run *Run, budget *dreamBudget,
	document *models.AgentDocument, why string) bool {
	content, err := DocumentBytes(ctx, run.Storage(), document)
	if err != nil {
		log.Warningf("cannot read the bytes of %s: %s", document.Cite(), err)
		return false
	}
	prompt, err := render("picture.txt", map[string]any{
		"PersonName": personName(run.Owner),
		"Name":       document.Cite(),
		"Where":      attachmentWhere(document),
		"Said":       metadataText(document, "said"),
		"Why":        why,
	})
	if err != nil {
		return false
	}
	thinking, err := self.dreamThoughtAbout(ctx, run, budget, "Looked at "+document.Cite(), prompt,
		[]llm.ContentPart{{Type: "image", MediaType: document.ContentType(), Data: content}}, false)
	if err != nil {
		log.Warningf("a dream could not look at %s: %s", document.Cite(), err)
		return false
	}
	// A model that answered with nothing has described nothing. Filing an
	// empty text would give the document no passages and leave it in the
	// same place, but it would also look, on the row, like a picture that
	// had been read and found to hold nothing.
	text := strings.TrimSpace(thinking.Text)
	if text == "" {
		return false
	}
	// Without the cancellation, as the reading's own marking is: a night
	// out of time has still paid for this description and losing it would
	// mean paying again.
	if err := keepDreamPicture(ctx, run, document, text); err != nil {
		log.Warningf("cannot keep what %s turned out to show: %s", document.Cite(), err)
		return false
	}
	self.retitle(ctx, run, thinking.Conversation, "Read the picture "+document.Cite())
	return true
}
