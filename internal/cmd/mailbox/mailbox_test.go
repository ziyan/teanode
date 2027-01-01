package mailbox

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

// A folder is named by a person, so it is found by name as well as by
// identifier; two folders of the same name under different parents are
// ambiguous, and the answer names both rather than picking one.
func TestRequireFolderFindsByNameAndSaysWhenTwoMatch(test *testing.T) {
	test.Parallel()

	view := &client.MailboxView{
		Mailbox: &client.Mailbox{ID: "m1", Name: "Personal"},
		Folders: []*client.MailboxFolder{
			{ID: "f1", Name: "Inbox", Kind: "inbox"},
			{ID: "f2", Name: "Work"},
			{ID: "f3", Name: "Receipts", ParentID: "f2"},
			{ID: "f4", Name: "Receipts"},
		},
	}

	found, err := requireFolder(view, "work")
	if err != nil || found.ID != "f2" {
		test.Errorf("requireFolder by name = %+v, %v; want the Work folder", found, err)
	}
	found, err = requireFolder(view, "f3")
	if err != nil || found.ID != "f3" {
		test.Errorf("requireFolder by identifier = %+v, %v; want f3", found, err)
	}
	if _, err := requireFolder(view, "Receipts"); err == nil || !strings.Contains(err.Error(), "f3") || !strings.Contains(err.Error(), "f4") {
		test.Errorf("an ambiguous name said %v, want both identifiers", err)
	}
	if _, err := requireFolder(view, "Nothing"); err == nil {
		test.Error("a folder that does not exist was found")
	}
}

// The path is what the rail draws as a tree, written on one line.
func TestFolderPathNamesTheParents(test *testing.T) {
	test.Parallel()

	view := &client.MailboxView{
		Folders: []*client.MailboxFolder{
			{ID: "f1", Name: "Work"},
			{ID: "f2", Name: "Projects", ParentID: "f1"},
			{ID: "f3", Name: "Travel", ParentID: "f2"},
		},
	}
	if path := folderPath(view, view.Folders[2]); path != "Work/Projects/Travel" {
		test.Errorf("folderPath = %q, want Work/Projects/Travel", path)
	}
}
