package ingest

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// FileComputerPage returns continuation only after every entry was recorded.
// Already committed entries can be replayed by their source and external ID.
func (self *Service) FileComputerPage(ctx context.Context, run *Run, source *models.AgentKnowledgeSource, result Page, fetchAttachment func(computer.ScanEntry) BlobFetcher) (string, db.SourceCounts, error) {
	counts := db.SourceCounts{}
	if result.IsComplete != (result.NextCursor == "") {
		return "", counts, errorprefix.Errorf("ingest: source page completion disagrees with its cursor")
	}
	if err := self.CheckSourceRead(ctx, source); err != nil {
		return "", counts, err
	}
	for index := range result.Entries {
		takeTheNullsOut(&result.Entries[index])
		namePerson(&result.Entries[index], run.Owner)
	}
	// What the device left where it was: the checkouts under this source
	// nobody here has ever committed to, kept to their profile. Whole-tree
	// numbers, the same on every page, so they are carried rather than
	// counted up.
	counts.CheckoutsKeptToProfile = result.CheckoutsKeptToProfile
	counts.FilesKeptToProfile = result.FilesKeptToProfile

	// What the source named but this pass did not file: the unchanged,
	// the refused, and the ones nothing could be made of. Their documents
	// need their seen time written by hand, where a document that is
	// filed has it written by the filing.
	named := make([]string, 0, len(result.Entries))
	// The named ones of those whose documents outlive their container:
	// filed, a document is marked by the filing.
	var namedKeptWhenGone []string
	nameUnfiled := func(entry computer.ScanEntry) {
		named = append(named, entry.ExternalID)
		if entry.IsKeptWhenGone {
			namedKeptWhenGone = append(namedKeptWhenGone, entry.ExternalID)
		}
	}
	var renamed []*models.AgentDocument
	var checkouts *checkoutIndex
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		checkouts = newCheckoutIndex(tx, source, result.Entries)
		return nil
	}); err != nil {
		return "", counts, err
	}
	for _, entry := range result.Entries {
		if ctx.Err() != nil {
			return "", counts, ctx.Err()
		}
		counts.Seen++
		if entry.Refused != "" {
			counts.Refused++
			nameUnfiled(entry)
			continue
		}
		// A repository's profile before the unchanged check, not after.
		// The profile is what git says about the checkout -- its head,
		// its languages, who committed and when -- and it is recomputed
		// every pass; the hash beside it is the hash of one file. Filing
		// it only when that file had changed meant a checkout whose tree
		// was untouched never had its facts refreshed and never got the
		// link to the person who works on it, which is why a graph of
		// forty projects had no edges at all.
		if entry.Repository != nil {
			self.fileRepository(ctx, run, source, entry, checkouts)
		}
		// Before the unchanged check and before the empty-text one,
		// both of which an attachment would fall through: it has no text
		// by design, and whether it has changed says nothing about
		// whether its bytes ever reached the store.
		if entry.Kind == computer.KindAttachment {
			filed, err := self.fileAttachment(ctx, run, source, entry,
				fetchAttachment(entry))
			if err != nil {
				return "", counts, errorprefix.Errorf("ingest: filing source entry %q: %w", entry.ExternalID, err)
			}
			if filed {
				counts.Documents++
			} else {
				nameUnfiled(entry)
			}
			continue
		}
		if entry.Unchanged {
			nameUnfiled(entry)
			// The same text under a new name -- a conversation titled
			// after it was filed -- is renamed where it is, without being
			// read or embedded again.
			if entry.Title != "" {
				renamed = append(renamed, unchangedDocument(source, entry))
			}
			continue
		}
		if strings.TrimSpace(entry.Text) == "" {
			nameUnfiled(entry)
			continue
		}
		chunks, err := self.fileDocument(ctx, run, source, entry, "")
		if err != nil {
			return "", counts, errorprefix.Errorf("ingest: filing source entry %q: %w", entry.ExternalID, err)
		}
		counts.Documents++
		counts.Chunks += chunks
	}
	self.linkCheckoutDependencies(ctx, source, checkouts)
	// The page that began a pass says which of the containers whose
	// documents outlive them it listed; such a document whose container it
	// did not list is one whose container is gone, and is marked so here
	// that the sweep at the end of the pass leaves it. Every first page,
	// whatever the source: a source whose computer runs an older program,
	// which says nothing, keeps every such document.
	isKeepingGone := result.IsFirstOfPass && walksAWholeTree(source)
	// Before the page is called done, and its failure fails the pass: a
	// pass that forgot a page of names and then reached the end of the
	// tree would take that page's documents for gone.
	if len(named) > 0 || isKeepingGone {
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
			if err := LockSource(tx, source); err != nil {
				return err
			}
			now := time.Now()
			isExactScan, _ := source.Cursor[cursorPassExact].(bool)
			if err := tx.MarkAgentDocumentsSeen(source.ID, named, now, isExactScan); err != nil {
				return err
			}
			if err := tx.MarkAgentDocumentsKeptWhenGone(source.ID, namedKeptWhenGone); err != nil {
				return err
			}
			if isKeepingGone {
				if _, err := tx.MarkAgentDocumentsContainerGone(source.ID, result.KeptContainers); err != nil {
					return err
				}
			}
			_, err := tx.RetitleAgentDocuments(source.ID, renamed)
			return err
		}); err != nil {
			return "", counts, errorprefix.Errorf("ingest: recording what %s still has of %s: %w", source.Specification.Computer, source.Specification.Path, err)
		}
	}
	return result.NextCursor, counts, nil
}

// unchangedDocument is what an unchanged entry says about its document
// besides its text: its title, and its metadata as fileDocument files it.
func unchangedDocument(source *models.AgentKnowledgeSource, entry computer.ScanEntry) *models.AgentDocument {
	metadata := map[string]any{}
	for key, value := range entry.Metadata {
		metadata[key] = value
	}
	metadata["source"] = source.Name
	return &models.AgentDocument{ExternalID: entry.ExternalID, Title: entry.Title, Metadata: metadata}
}

// personAuthorLine is a post by computer.PersonAuthor as a chat unit
// renders it: its time, the author and a colon, at the start of a line.
var personAuthorLine = regexp.MustCompile(`(?m)^(\d{2}:\d{2} )` + regexp.QuoteMeta(computer.PersonAuthor) + `: `)

// namePerson writes the owner's username where a source marked the
// person's own posts as computer.PersonAuthor, in the text and among the
// participants, so the night, which reads only the chat the person was
// in, reads them. A source that reads the person's own tools (a coding
// agent's sessions) knows which turns are theirs but not what they are
// called here. The hash is left as the reader made it, so an unchanged
// conversation still matches.
func namePerson(entry *computer.ScanEntry, owner *models.User) {
	if owner == nil || owner.Username == "" || entry.Kind != string(models.DocumentChat) {
		return
	}
	marker, username := computer.PersonAuthor, strings.ToLower(owner.Username)
	// Only as the author of a post, which opens its line with its time:
	// the same words inside what somebody wrote are theirs to keep.
	entry.Text = personAuthorLine.ReplaceAllString(entry.Text, "${1}"+username+": ")
	switch participants := entry.Metadata["participants"].(type) {
	case []any:
		for index, participant := range participants {
			if participant == marker {
				participants[index] = username
			}
		}
	case []string:
		for index, participant := range participants {
			if participant == marker {
				participants[index] = username
			}
		}
	}
}
