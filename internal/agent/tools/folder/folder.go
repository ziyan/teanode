// Package folder lists and manages a mailbox's folders.
package folder

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/agent/tools/mailbox"
	"github.com/ziyan/teanode/internal/models"
)

func init() {
	tools.Register(func() []*tools.Tool {
		return []*tools.Tool{
			{
				Name: "folder_list", Family: tools.FamilyMailbox, Risk: tools.RiskRead,
				Permissions: []models.Permission{models.PermissionMailRead},
				Description: "The folders of a mailbox, with unread and total counts.",
				Parameters:  tools.Object(map[string]any{"mailbox": mailbox.MailboxProperty}),
				Run:         runFolderList,
			},
			{
				Name: "folder_manage", Family: tools.FamilyMailbox, Risk: tools.RiskWrite,
				Permissions: []models.Permission{models.PermissionMailboxManage},
				Description: "Make, rename, move, pin, unpin or delete a folder. Deleting a folder deletes what is in it, so it asks the person first.",
				Parameters: tools.Object(map[string]any{
					"action":  tools.EnumProperty("what to do", "create", "rename", "move", "pin", "unpin", "delete"),
					"mailbox": mailbox.MailboxProperty,
					"folder":  tools.StringProperty("the folder, by name or by path such as Inbox/Receipts; for create, the new name"),
					"name":    tools.StringProperty("for rename: the new name"),
					"parent":  tools.StringProperty("for create and move: the parent folder, or empty for the top"),
				}, "action", "folder"),
				Preview: func(arguments json.RawMessage) string {
					var call folderManageArguments
					_ = json.Unmarshal(arguments, &call)
					named := tools.Named(call.Folder, "a folder")
					switch call.Action {
					case "create":
						return "Make the folder " + named
					case "rename":
						return "Rename the folder " + named
					case "move":
						return "Move the folder " + named
					case "delete":
						return "Delete the folder " + named + ", with whatever is in it"
					case "pin", "unpin":
						return strings.ToUpper(call.Action[:1]) + call.Action[1:] + " the folder " + named
					}
					return "Change the folder " + named
				},
				RiskOf: func(arguments json.RawMessage) tools.Risk {
					var call folderManageArguments
					_ = json.Unmarshal(arguments, &call)
					if call.Action == "delete" {
						return tools.RiskDestructive
					}
					return tools.RiskWrite
				},
				PreviewIn: previewFolderDelete,
				Precheck:  precheckFolderDelete,
				Run:       runFolderManage,
			},
		}
	})
}

func runFolderList(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	arguments, err := tools.DecodeArguments[mailbox.MailboxArguments](call)
	if err != nil {
		return nil, err
	}
	views, err := mailbox.GrantedMailboxes(ctx, run.Operations())
	if err != nil {
		return nil, err
	}
	targets := views
	if arguments.Mailbox != "" {
		view, err := mailbox.FindMailbox(views, arguments.Mailbox)
		if err != nil {
			return nil, err
		}
		targets = []*mailbox.MailboxView{view}
	}
	type folderRow struct {
		Mailbox string `json:"mailbox"`
		Folder  string `json:"folder"`
		Kind    string `json:"kind,omitempty"`
		Unread  int64  `json:"unread"`
		Total   int64  `json:"total"`
		Pinned  bool   `json:"pinned,omitempty"`
	}
	var rows []folderRow
	for _, view := range targets {
		for _, folder := range view.Folders {
			rows = append(rows, folderRow{Mailbox: view.Mailbox.Name, Folder: mailbox.FolderPath(view, folder), Kind: string(folder.Kind), Unread: folder.Unread, Total: folder.Total, Pinned: folder.PinnedAt != nil})
		}
	}
	return tools.JSONResult(map[string]any{"folders": rows})
}

type folderManageArguments struct {
	Action  string `json:"action"`
	Mailbox string `json:"mailbox"`
	Folder  string `json:"folder"`
	Name    string `json:"name"`
	Parent  string `json:"parent"`
}

// folderToDelete is the folder a delete names, or nil when the call is another
// action.
func folderToDelete(ctx context.Context, arguments json.RawMessage) (*mailbox.MailboxView, *models.MailboxFolder, error) {
	var call folderManageArguments
	if err := json.Unmarshal(arguments, &call); err != nil || call.Action != "delete" {
		return nil, nil, nil
	}
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, nil, err
	}
	views, err := mailbox.GrantedMailboxes(ctx, run.Operations())
	if err != nil {
		return nil, nil, err
	}
	view, err := mailbox.FindMailbox(views, call.Mailbox)
	if err != nil {
		return nil, nil, err
	}
	folder, err := mailbox.FindFolder(view, call.Folder)
	if err != nil {
		return nil, nil, err
	}
	return view, folder, nil
}

// precheckFolderDelete refuses to delete a folder that is not there, or one
// every mailbox has, before the person is asked about it.
func precheckFolderDelete(ctx context.Context, arguments json.RawMessage) error {
	view, folder, err := folderToDelete(ctx, arguments)
	if err != nil {
		return err
	}
	if folder != nil && folder.Kind != models.MailboxFolderKindCustom {
		return fmt.Errorf("folder: %q is a folder every mailbox has and cannot be deleted", mailbox.FolderPath(view, folder))
	}
	return nil
}

// previewFolderDelete names the folder by its path, and says how much goes
// with it: the folders under it are deleted too.
func previewFolderDelete(ctx context.Context, arguments json.RawMessage) string {
	view, folder, err := folderToDelete(ctx, arguments)
	if err != nil || folder == nil {
		return ""
	}
	path := mailbox.FolderPath(view, folder)
	messageCount, subfolderCount := folder.Total, 0
	for _, candidate := range view.Folders {
		if strings.HasPrefix(mailbox.FolderPath(view, candidate), path+"/") {
			messageCount += candidate.Total
			subfolderCount++
		}
	}
	counted := func(count int64, one, many string) string {
		if count == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", count, many)
	}
	line := fmt.Sprintf("Delete the folder %q", path)
	if subfolderCount > 0 {
		line += " and the " + counted(int64(subfolderCount), "folder", "folders") + " in it"
	}
	if messageCount == 0 {
		return line + ", with no messages"
	}
	return line + ", with " + counted(messageCount, "message", "messages")
}

func runFolderManage(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	arguments, err := tools.DecodeArguments[folderManageArguments](call)
	if err != nil {
		return nil, err
	}
	operations := run.Operations()
	views, err := mailbox.GrantedMailboxes(ctx, operations)
	if err != nil {
		return nil, err
	}
	view, err := mailbox.FindMailbox(views, arguments.Mailbox)
	if err != nil {
		return nil, err
	}
	execute := func(document string, variables map[string]any) error {
		var discard map[string]any
		return operations.Execute(ctx, document, variables, &discard)
	}
	// The parent folder, or nil for the top level.
	parentFolder := func() (*models.MailboxFolder, error) {
		if strings.TrimSpace(arguments.Parent) == "" {
			return nil, nil
		}
		return mailbox.FindFolder(view, arguments.Parent)
	}
	switch arguments.Action {
	case "create":
		parent, err := parentFolder()
		if err != nil {
			return nil, err
		}
		variables := map[string]any{"mailboxId": view.Mailbox.ID, "name": strings.TrimSpace(arguments.Folder)}
		if parent != nil {
			variables["parentId"] = parent.ID
		}
		if err := execute(`mutation ($mailboxId: String!, $name: String!, $parentId: String) { CreateMailboxFolder(mailboxId: $mailboxId, name: $name, parentId: $parentId) { id } }`, variables); err != nil {
			return nil, err
		}
		made := strings.TrimSpace(arguments.Folder)
		if parent != nil {
			made = mailbox.FolderPath(view, parent) + "/" + made
		}
		return tools.TextResult("made the folder %q in %q", made, view.Mailbox.Name), nil
	case "rename", "move":
		folder, err := mailbox.FindFolder(view, arguments.Folder)
		if err != nil {
			return nil, err
		}
		before := mailbox.FolderPath(view, folder)
		variables := map[string]any{"folderId": folder.ID}
		changed := *folder
		if arguments.Action == "rename" {
			if strings.TrimSpace(arguments.Name) == "" {
				return nil, fmt.Errorf("folder: rename needs name")
			}
			changed.Name = strings.TrimSpace(arguments.Name)
			variables["name"] = changed.Name
		} else {
			parent, err := parentFolder()
			if err != nil {
				return nil, err
			}
			// The top level is an empty parent. A null one is a parent not
			// given, which leaves the folder where it is.
			changed.ParentID = ""
			if parent != nil {
				changed.ParentID = parent.ID
			}
			variables["parentId"] = changed.ParentID
		}
		after := mailbox.FolderPath(view, &changed)
		if after == before {
			return tools.TextResult("the folder is already %q; nothing was changed", before), nil
		}
		if err := execute(`mutation ($folderId: String!, $name: String, $parentId: String) { UpdateMailboxFolder(folderId: $folderId, name: $name, parentId: $parentId) { id } }`, variables); err != nil {
			return nil, err
		}
		if arguments.Action == "move" && changed.ParentID == "" {
			return tools.TextResult("moved the folder %q to the top level, where it is %q", before, after), nil
		}
		return tools.TextResult("the folder %q is now %q", before, after), nil
	case "pin", "unpin":
		folder, err := mailbox.FindFolder(view, arguments.Folder)
		if err != nil {
			return nil, err
		}
		if err := execute(`mutation ($folderId: String!, $pinned: Boolean!) { SetMailboxFolderPinned(folderId: $folderId, pinned: $pinned) { id } }`, map[string]any{"folderId": folder.ID, "pinned": arguments.Action == "pin"}); err != nil {
			return nil, err
		}
		return tools.TextResult("%s done for %q", arguments.Action, arguments.Folder), nil
	case "delete":
		if !call.Confirmed {
			return nil, fmt.Errorf("folder: deleting a folder needs the person's confirmation")
		}
		folder, err := mailbox.FindFolder(view, arguments.Folder)
		if err != nil {
			return nil, err
		}
		if err := execute(`mutation ($folderId: String!) { DeleteMailboxFolder(folderId: $folderId) }`, map[string]any{"folderId": folder.ID}); err != nil {
			return nil, err
		}
		return tools.TextResult("deleted the folder %q and what was in it", arguments.Folder), nil
	}
	return nil, fmt.Errorf("folder: %q is not an action of folder_manage", arguments.Action)
}

// --- rules --------------------------------------------------------------
