package apigraph

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/graphtest"
	"github.com/ziyan/teanode/internal/codingteam"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/models"
)

// A program's upload goes to the address it was given, once, and the file is
// then posted to the person's main chat; an address with a bad signature, or
// one used already, takes nothing.
func TestAFileUploadedForTheMainChatIsPostedOnce(test *testing.T) {
	test.Parallel()
	world, worker := newUploadWorld(test)
	userId := world.Person("upload-sender", models.PermissionAgentUse)
	person := world.GiveAgent(userId, true)
	var waiting *models.AgentAttachment
	dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
		var err error
		if waiting, err = tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: person.ID, MessageID: models.AttachmentMessageUpload, Name: "notes.html", ContentType: "text/html"}); err != nil {
			test.Fatal(err)
		}
	})
	if err := worker.SendFileToMainChat(test.Context(), person.ID, waiting.ID, "Notes from the build", "Example Coder"); err != nil {
		test.Fatalf("SendFileToMainChat: %s", err)
	}
	link := worker.UploadLinkFrom(world.Server.URL, waiting.ID)
	put := func(address string, content []byte) int {
		test.Helper()
		request, err := http.NewRequest(http.MethodPut, address, bytes.NewReader(content))
		if err != nil {
			test.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			test.Fatal(err)
		}
		_ = response.Body.Close()
		return response.StatusCode
	}

	if status := put(strings.Replace(link, "upload=", "upload=1", 1), []byte("<p>forged</p>")); status != http.StatusNotFound {
		test.Errorf("a forged address answered %d", status)
	}
	if status := put(link, nil); status != http.StatusBadRequest {
		test.Errorf("an empty upload answered %d", status)
	}
	if status := put(link, []byte("<p>the notes</p>")); status != http.StatusOK {
		test.Fatalf("the upload answered %d", status)
	}
	if status := put(link, []byte("<p>again</p>")); status != http.StatusConflict {
		test.Errorf("a second upload answered %d", status)
	}
	content, err := world.Files.GetFile(test.Context(), waiting.ID)
	if err != nil || string(content) != "<p>the notes</p>" {
		test.Fatalf("the bytes kept are %q, %v", content, err)
	}
	var messages []*models.AgentMessage
	dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
		main, err := tx.MainAgentConversation(person.ID, "drawer")
		if err != nil {
			test.Fatal(err)
		}
		if messages, err = tx.ListAgentMessages(main.ID, nil); err != nil {
			test.Fatal(err)
		}
	})
	if len(messages) != 4 || messages[3].Content != "Notes from the build" {
		test.Fatalf("the file was not posted to the main chat once: %+v", messages)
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

// An upload for the feed becomes a card once its bytes arrive, and not
// before; the card shows the file at the address that hands it back.
func TestAFileUploadedForTheFeedIsACardOnceItArrives(test *testing.T) {
	test.Parallel()
	world, worker := newUploadWorld(test)
	userId := world.Person("feed-sender", models.PermissionAgentUse)
	person := world.GiveAgent(userId, true)
	var waiting *models.AgentAttachment
	dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
		var err error
		if waiting, err = tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: person.ID, MessageID: models.AttachmentMessageUploadFeed, Name: "chart.png", ContentType: "image/png", Caption: "The week's chart", SentBy: "Example Coder"}); err != nil {
			test.Fatal(err)
		}
	})
	cards := func() []*models.AgentFeedItem {
		test.Helper()
		var items []*models.AgentFeedItem
		dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
			var err error
			if items, _, err = tx.ListAgentFeedItems(userId, nil, 10, false, time.Now()); err != nil {
				test.Fatal(err)
			}
		})
		return items
	}
	if len(cards()) != 0 {
		test.Fatal("a card was posted before the file arrived")
	}
	request, err := http.NewRequest(http.MethodPut, worker.UploadLinkFrom(world.Server.URL, waiting.ID), bytes.NewReader([]byte("\x89PNG a picture")))
	if err != nil {
		test.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		test.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		test.Fatalf("the upload answered %d", response.StatusCode)
	}
	posted := cards()
	if len(posted) != 1 || posted[0].Title != "The week's chart" || len(posted[0].FeedMedia) != 1 || posted[0].FeedMedia[0].FileAttachmentID != waiting.ID {
		test.Fatalf("the feed has %+v", posted)
	}
	views := feedMediaViews(posted[0])
	if len(views) != 1 || views[0].FeedMediaKind != "file" || views[0].FileURL != "/api/v1/agent/attachments/"+waiting.ID || views[0].ImageURL != views[0].FileURL || views[0].FileName != "chart.png" {
		test.Errorf("the card's file is drawn as %+v", views)
	}
	var kept *models.AgentAttachment
	dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
		if kept, err = tx.GetAgentAttachment(waiting.ID); err != nil {
			test.Fatal(err)
		}
	})
	if kept.MessageID != models.AttachmentMessageFeed {
		test.Errorf("the file is kept as %q", kept.MessageID)
	}
}

// The picture a report names is shown on its project once its bytes arrive,
// and only a picture is.
func TestAProjectsPictureIsShownOnceItArrives(test *testing.T) {
	test.Parallel()
	world, worker := newUploadWorld(test)
	person := world.GiveAgent(world.Person("lead", models.PermissionAgentUse), true)
	var project *models.CodingProject
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		test.Fatal(err)
	}
	shown := ""
	names := map[string]string{"broken.png": "not a picture", "notes.png": "<p>not a picture</p>", "beds.png": encoded.String(), "short.png": encoded.String()[:encoded.Len()-8]}
	for _, name := range []string{"beds.png", "notes.png", "broken.png", "short.png"} {
		var waiting *models.AgentAttachment
		dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
			var err error
			if project == nil {
				if project, err = tx.CreateCodingProject(&models.CodingProject{AgentID: person.ID, ProjectName: "Garden", ProjectKey: "GAR", QuestionAsker: models.CodingQuestionAskerLead, CommandPromptPolicy: models.CodingCommandPromptAsk}); err != nil {
					test.Fatal(err)
				}
			}
			contentType := "image/png"
			if name == "notes.png" {
				contentType = "text/html"
			}
			if waiting, err = tx.CreateAgentAttachment(&models.AgentAttachment{AgentID: person.ID, MessageID: models.AttachmentMessageUploadCodingProject, Name: name, ContentType: contentType}); err != nil {
				test.Fatal(err)
			}
		})
		if _, err := worker.Team().ReportCodingProject(test.Context(), person.ID, &codingteam.CodingProjectReport{ProjectSaid: "GAR", PictureAttachmentID: &waiting.ID}); err != nil {
			test.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPut, worker.UploadLinkFrom(world.Server.URL, waiting.ID), strings.NewReader(names[name]))
		if err != nil {
			test.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			test.Fatal(err)
		}
		_ = response.Body.Close()
		want := http.StatusUnsupportedMediaType
		if name == "beds.png" {
			want, shown = http.StatusOK, waiting.ID
		}
		dbtest.RunTransactionOn(test, world.Database, func(tx db.Transaction) {
			if project, err = tx.GetCodingProject(person.ID, project.ID); err != nil {
				test.Fatal(err)
			}
		})
		if response.StatusCode != want || project.PictureAttachmentID != shown {
			test.Errorf("%s answered %d and shows %q", name, response.StatusCode, project.PictureAttachmentID)
		}
	}
}

func newUploadWorld(test *testing.T) (*graphtest.Media, *agent.Agent) {
	test.Helper()
	world := graphtest.NewMedia(test)
	worker := world.NewWorker()
	settings := &api.Settings{}
	component, err := New(world.Database, world.Config, world.Files, nil, nil, nil, nil, nil, nil, settings)
	if err != nil {
		test.Fatal(err)
	}
	settings.Agent = worker
	world.Serve(component)
	return world, worker
}
