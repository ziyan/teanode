package folder

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/models"
)

// folderOperations answers a mailbox with a few invented folders and keeps
// the changes it is asked for.
type folderOperations struct {
	changes []map[string]any
}

func (self *folderOperations) Permissions() *models.EffectivePermissions {
	return models.NewEffectivePermissions([]models.Grant{{Permission: models.PermissionMailboxManage}})
}

func (self *folderOperations) Execute(_ context.Context, document string, variables map[string]any, response any) error {
	if strings.Contains(document, "ListMailboxes") {
		return json.Unmarshal([]byte(`{"ListMailboxes":[{"mailbox":{"id":"mailbox-one","name":"Main","agent":{"granted":true}},"folders":[
			{"id":"inbox","name":"Inbox","kind":"inbox","total":4},
			{"id":"plants","parentId":"inbox","name":"Plants","total":2},
			{"id":"seeds","parentId":"plants","name":"Seeds","total":3},
			{"id":"empty","name":"Empty"}]}]}`), response)
	}
	self.changes = append(self.changes, variables)
	return json.Unmarshal([]byte(`{}`), response)
}

type folderRun struct {
	tools.Run
	operations *folderOperations
}

func (self *folderRun) Operations() tools.Operations { return self.operations }

func folderWorld() (context.Context, *folderOperations) {
	operations := &folderOperations{}
	return tools.WithRun(context.Background(), &folderRun{operations: operations}), operations
}

// Moving a folder to the top sends an empty parent. A null one reads as a
// parent not given: the folder stayed where it was and the answer said done.
func TestMovingAFolderToTheTopSendsAnEmptyParent(test *testing.T) {
	ctx, operations := folderWorld()
	result, err := runFolderManage(ctx, &tools.Call{Arguments: []byte(`{"action":"move","folder":"Plants","parent":""}`)})
	if err != nil {
		test.Fatal(err)
	}
	if len(operations.changes) != 1 || operations.changes[0]["parentId"] != "" || operations.changes[0]["folderId"] != "plants" {
		test.Fatalf("the parent sent is empty, not null: %#v", operations.changes)
	}
	if !strings.Contains(result.Content, `"Inbox/Plants"`) || !strings.Contains(result.Content, `top level, where it is "Plants"`) {
		test.Errorf("the answer says where it was and where it is: %s", result.Content)
	}
}

// A rename answers with the whole path, and a change that changes nothing
// says so.
func TestAChangedFolderIsAnsweredByItsPath(test *testing.T) {
	ctx, operations := folderWorld()
	result, err := runFolderManage(ctx, &tools.Call{Arguments: []byte(`{"action":"rename","folder":"Seeds","name":"Bulbs"}`)})
	if err != nil || !strings.Contains(result.Content, `"Inbox/Plants/Bulbs"`) {
		test.Fatalf("%v, %v", result, err)
	}
	result, err = runFolderManage(ctx, &tools.Call{Arguments: []byte(`{"action":"move","folder":"Empty"}`)})
	if err != nil || !strings.Contains(result.Content, "nothing was changed") {
		test.Fatalf("%v, %v", result, err)
	}
	if len(operations.changes) != 1 {
		test.Errorf("only the rename is sent: %v", operations.changes)
	}
}

// What is asked about a delete: nothing when it cannot work, else the path
// and everything that goes with it, the folders inside included.
func TestDeletingAFolderIsCheckedAndDescribedBeforeItIsAsked(test *testing.T) {
	ctx, _ := folderWorld()
	for arguments, wanted := range map[string]string{
		`{"action":"delete","folder":"Gone"}`:   "no folder",
		`{"action":"delete","folder":"Inbox"}`:  "cannot be deleted",
		`{"action":"delete","folder":"Plants"}`: "",
		`{"action":"pin","folder":"Gone"}`:      "",
	} {
		err := precheckFolderDelete(ctx, json.RawMessage(arguments))
		if (wanted == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), wanted)) {
			test.Errorf("%s: %v, wanted %q", arguments, err, wanted)
		}
	}
	for folder, wanted := range map[string]string{
		"Plants": `Delete the folder "Inbox/Plants" and the 1 folder in it, with 5 messages`,
		"Empty":  `Delete the folder "Empty", with no messages`,
	} {
		if line := previewFolderDelete(ctx, json.RawMessage(`{"action":"delete","folder":"`+folder+`"}`)); line != wanted {
			test.Errorf("%q, wanted %q", line, wanted)
		}
	}
}
