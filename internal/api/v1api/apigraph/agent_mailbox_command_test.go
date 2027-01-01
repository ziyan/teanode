package apigraph_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"

	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/apigraph"
	"github.com/ziyan/teanode/internal/api/v1api/apimail"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

func TestAgentCommandMailboxGrants(test *testing.T) {
	for _, scenario := range []struct {
		name                string
		isCommand, hasGrant bool
	}{
		{"no grants", true, false},
		{"one grant", true, true},
		{"owner", false, true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			world := graphtest.NewMedia(test)
			const username = "garden-owner"
			userId := world.Person(username, models.PermissionMailRead, models.PermissionMailWrite, models.PermissionMailboxManage, models.PermissionAgentUse, models.PermissionContactsUse)
			world.GiveAgent(userId, true)
			graphComponent, err := apigraph.New(world.Database, world.Config, world.Files, nil, nil, nil, nil, nil, nil, nil)
			if err != nil {
				test.Fatal(err)
			}
			downloads, err := apimail.New(world.Database, world.Config, world.Files)
			if err != nil {
				test.Fatal(err)
			}
			router := mux.NewRouter()
			if err := graphComponent.AddRoutes(router); err != nil {
				test.Fatal(err)
			}
			if err := downloads.AddRoutes(router); err != nil {
				test.Fatal(err)
			}
			send := func(method, path, contentType string, body []byte) *httptest.ResponseRecorder {
				request := httptest.NewRequest(method, path, bytes.NewReader(body))
				request.Header.Set(api.AuthenticatedUsernameHeader, username)
				request.Header.Set("Content-Type", contentType)
				if scenario.isCommand {
					request.Header.Set(api.AgentCommandHeader, "1")
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				return response
			}
			check := func(test *testing.T, canAccess bool, document string) {
				test.Helper()
				body, err := json.Marshal(map[string]string{"query": document})
				if err != nil {
					test.Fatal(err)
				}
				response := send(http.MethodPost, api.PathGraphQL, "application/json", body)
				var answer struct {
					Data   map[string]any
					Errors []struct{ Message string }
				}
				if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
					test.Fatal(response.Body.String())
				}
				if canAccess {
					if len(answer.Errors) != 0 || len(answer.Data) == 0 {
						test.Errorf("%s: %s", document, response.Body)
					}
				} else if len(answer.Errors) != 1 || !strings.Contains(answer.Errors[0].Message, "not found") {
					test.Errorf("%s: expected not found, got %s", document, response.Body)
				}
			}
			var bookId string
			dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
				book, err := tx.CreateAddressBook(&models.AddressBook{UserID: userId, Name: "Plants", AgentGranted: true})
				if err != nil {
					test.Fatal(err)
				}
				bookId = book.ID
			})
			for _, name := range []string{"Orchard", "Garden"} {
				test.Run(name, func(test *testing.T) {
					isGranted := scenario.hasGrant && name == "Orchard"
					canAccess := !scenario.isCommand || isGranted
					var boxId, archiveId, threadId, mailId, itemId, deleteId, draftId, appPasswordId string
					dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
						box, err := tx.CreateMailbox(&models.Mailbox{UserID: userId, Name: name})
						if err != nil {
							test.Fatal(err)
						}
						boxId = box.ID
						appPassword, err := tx.CreateAppPassword(&models.MailboxAppPassword{MailboxID: boxId, Name: "Test reader", PasswordHash: "unused"})
						if err != nil {
							test.Fatal(err)
						}
						appPasswordId = appPassword.ID
						if isGranted {
							if _, err := tx.UpdateMailbox(boxId, func(box *models.Mailbox) error { box.Agent = &models.AgentMailbox{Granted: true}; return nil }); err != nil {
								test.Fatal(err)
							}
						}
						archive, err := tx.GetFolderByKind(boxId, models.MailboxFolderKindArchive)
						if err != nil {
							test.Fatal(err)
						}
						archiveId = archive.ID
						add := func(kind models.MailboxFolderKind) *models.MailboxItem {
							folder, err := tx.GetFolderByKind(boxId, kind)
							if err != nil {
								test.Fatal(err)
							}
							stored, err := tx.CreateMail(&models.Mail{Kind: models.MailKindIncoming, Subject: "Seeds"}, nil)
							if err != nil {
								test.Fatal(err)
							}
							headers := []string{"Subject: Seeds", "Content-Type: text/plain", "Content-Disposition: attachment; filename=seeds.txt"}
							if err := world.Files.Put(test.Context(), stored.ID, headers, []byte("Seeds")); err != nil {
								test.Fatal(err)
							}
							item, err := tx.AddItem(folder.ID, stored.ID, "", models.MailboxItemFlags{Draft: new(kind == models.MailboxFolderKindDrafts)})
							if err != nil {
								test.Fatal(err)
							}
							return item
						}
						item := add(models.MailboxFolderKindInbox)
						itemId, mailId, threadId = item.ID, item.MailID, item.MailID
						deleteId = add(models.MailboxFolderKindInbox).ID
						draftId = add(models.MailboxFolderKindDrafts).ID
					})
					for _, operation := range []string{
						fmt.Sprintf(`{ GetMailboxThread(itemId:%q) { threadId } }`, itemId),
						fmt.Sprintf(`{ GetMailboxThread(threadId:%q) { threadId } }`, threadId),
						fmt.Sprintf(`{ GetMailContent(mailId:%q) { available } }`, mailId),
						fmt.Sprintf(`{ GetMailboxDraft(itemId:%q) { itemId } }`, draftId),
						fmt.Sprintf(`mutation { SetMailboxItemFlags(itemIds:[%q],flagged:true) }`, itemId),
						fmt.Sprintf(`mutation { MoveMailboxItems(itemIds:[%q],folderId:%q) { id } }`, itemId, archiveId),
						fmt.Sprintf(`mutation { DeleteMailboxItems(itemIds:[%q]) }`, deleteId),
						fmt.Sprintf(`mutation { DeleteMailboxAppPassword(appPasswordId:%q) }`, appPasswordId),
						fmt.Sprintf(`mutation { CreateMailboxFolder(mailboxId:%q,name:"Packets") { id } }`, boxId),
					} {
						check(test, canAccess, operation)
					}
					for _, path := range []string{api.PathMailRaw, api.PathMailAttachment, api.PathDraftAttachments, api.PathNewDraftAttachments} {
						method, want := http.MethodGet, http.StatusOK
						// A missing multipart body is rejected only after the mailbox check.
						if path == api.PathDraftAttachments {
							method, want = http.MethodPut, http.StatusBadRequest
						}
						if path == api.PathNewDraftAttachments {
							method, want = http.MethodPost, http.StatusBadRequest
						}
						if !canAccess {
							want = http.StatusNotFound
						}
						route := strings.NewReplacer("{mailId}", mailId, "{index}", "0", "{itemId}", draftId, "{mailboxId}", boxId).Replace(path)
						if response := send(method, route, "", nil); response.Code != want {
							test.Errorf("%s: got %d, want %d: %s", path, response.Code, want, response.Body)
						}
					}
					check(test, !scenario.isCommand, fmt.Sprintf(`mutation { GrantAgentMailbox(mailboxId:%q) { agent { id } } }`, boxId))
					if isGranted {
						check(test, true, fmt.Sprintf(`mutation { RevokeAgentMailbox(mailboxId:%q) { agent { id } } }`, boxId))
					}
				})
			}
			check(test, true, fmt.Sprintf(`mutation { GrantAgentSource(kind:"addressBook",id:%q,granted:false) { agent { id } } }`, bookId))
			check(test, !scenario.isCommand, fmt.Sprintf(`mutation { GrantAgentSource(kind:"addressBook",id:%q,granted:true) { agent { id } } }`, bookId))
		})
	}
}
