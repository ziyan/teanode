package mailbox

import (
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/models"
)

// A path wins over a name, and a name that fits several nested folders is
// refused with their paths rather than taken for whichever came first.
func TestFindFolderTellsFoldersOfOneNameApart(test *testing.T) {
	view := &MailboxView{Mailbox: &models.Mailbox{ID: "mailbox-one", Name: "Main"}, Folders: []*models.MailboxFolder{
		{ID: "inbox", Name: "Inbox", Kind: models.MailboxFolderKindInbox},
		{ID: "archive", Name: "Archive", Kind: models.MailboxFolderKindArchive},
		{ID: "nested-plants", ParentID: "inbox", Name: "Plants"},
		{ID: "top-plants", Name: "Plants"},
		{ID: "inbox-seeds", ParentID: "inbox", Name: "Seeds"},
		{ID: "archive-seeds", ParentID: "archive", Name: "Seeds"},
		{ID: "inbox-tools", ParentID: "inbox", Name: "Tools"},
	}}
	for asked, wanted := range map[string]string{
		"Plants": "top-plants", "inbox/plants": "nested-plants", "nested-plants": "nested-plants",
		"Tools": "inbox-tools", "Archive/Seeds": "archive-seeds", "inbox": "inbox",
	} {
		folder, err := FindFolder(view, asked)
		if err != nil || folder.ID != wanted {
			test.Errorf("%q found %+v, %v; wanted %s", asked, folder, err, wanted)
		}
	}
	_, err := FindFolder(view, "Seeds")
	if err == nil || !strings.Contains(err.Error(), `"Inbox/Seeds"`) || !strings.Contains(err.Error(), `"Archive/Seeds"`) {
		test.Errorf("a name of two nested folders is refused with both paths: %v", err)
	}
}
