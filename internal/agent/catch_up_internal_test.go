package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/storage"
)

// catchUpFixture is a person with an agent, a mailbox it may sort and search,
// and a provider whose embedding endpoint can be made to refuse as an account
// out of allowance does.
type catchUpFixture struct {
	database db.Database
	worker   *Agent
	owner    *models.User
	agent    *models.Agent
	mailbox  *models.Mailbox

	mutex           sync.Mutex
	embeddingStatus int
}

func newCatchUpFixture(test *testing.T, triageBackfill string) *catchUpFixture {
	test.Helper()
	database, closeDatabase := dbtest.AcquireDatabase(test)
	test.Cleanup(closeDatabase)
	fixture := &catchUpFixture{database: database}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(request.Body).Decode(&body)
		var status int
		func() {
			fixture.mutex.Lock()
			defer fixture.mutex.Unlock()
			status = fixture.embeddingStatus
		}()
		if status != 0 {
			writer.WriteHeader(status)
			_, _ = writer.Write([]byte(`{"error":{"message":"rate limit reached"}}`))
			return
		}
		data := make([]map[string]any, 0, len(body.Input))
		for index := range body.Input {
			data = append(data, map[string]any{"index": index, "embedding": []float32{0, 1, 0}})
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"data": data, "usage": map[string]int{"prompt_tokens": 7, "total_tokens": 7}})
	}))
	test.Cleanup(server.Close)
	configuration := config.Default()
	configuration.Agent.Enabled = true
	configuration.Agent.Features.Dreaming = new(bool)
	configuration.Agent.Providers = []config.AgentProvider{{Name: "p", Kind: "openai", BaseURL: server.URL, APIKey: "k"}}
	configuration.Agent.Models.Default = "p:thinker"
	configuration.Agent.Models.Embedding = "p:embedder"
	registry, err := llm.Open(&configuration.Agent)
	if err != nil {
		test.Fatal(err)
	}
	store, err := storage.Open(&storage.Settings{Directory: test.TempDir()})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = store.Close() })
	fixture.worker = New(&Settings{Database: database, Storage: store, Registry: registry, Configuration: func() *config.Configuration { return configuration }, Instance: "test", Tick: time.Hour})
	dbtest.RunTransactionOn(test, database, func(tx db.Transaction) {
		var err error
		if fixture.owner, err = tx.CreateUser(&models.User{Username: "robin", Name: "Robin Example", Timezone: "UTC"}); err != nil {
			test.Fatal(err)
		}
		if fixture.agent, err = tx.CreateAgent(&models.Agent{UserID: fixture.owner.ID, Enabled: true}); err != nil {
			test.Fatal(err)
		}
		fixture.mailbox, err = tx.CreateMailbox(&models.Mailbox{UserID: fixture.owner.ID, Name: "Personal", Agent: &models.AgentMailbox{
			Granted: true, Search: true, Triage: &models.AgentTriage{Enabled: true, Backfill: triageBackfill},
		}})
		if err != nil {
			test.Fatal(err)
		}
	})
	return fixture
}

// refuseEmbedding makes the provider answer every embedding request with the
// status, a rate limit or a payment required, and asks it once so that the
// registry holds back the embedding model or the whole provider.
func (self *catchUpFixture) refuseEmbedding(test *testing.T, status int) {
	test.Helper()
	func() {
		self.mutex.Lock()
		defer self.mutex.Unlock()
		self.embeddingStatus = status
	}()
	selection, err := self.worker.settings.Registry.Embedding()
	if err != nil {
		test.Fatal(err)
	}
	_, _, err = selection.Embedder.Embed(context.Background(), llm.EmbedRequest{Model: selection.Model, Inputs: []string{"anything"}})
	if _, isLimit := llm.LimitOf(err); !isLimit {
		test.Fatalf("the refusal should be a LimitError, got %v", err)
	}
	if len(self.worker.ProviderLimits()) != 1 {
		test.Fatalf("the embedding model or the provider should be held back: %v", self.worker.ProviderLimits())
	}
}

// addMail files an invented message in the Inbox as added the given number
// of hours ago.
func (self *catchUpFixture) addMail(test *testing.T, subject string, hoursAgo int) *models.Mail {
	test.Helper()
	var mail *models.Mail
	dbtest.RunTransactionOn(test, self.database, func(tx db.Transaction) {
		var err error
		if mail, err = tx.CreateMail(&models.Mail{Subject: subject, Sender: "sender@example.org", Kind: models.MailKindIncoming, ReceivedAt: time.Now().Add(-time.Duration(hoursAgo) * time.Hour)}, nil); err != nil {
			test.Fatal(err)
		}
		inbox, err := tx.GetFolderByKind(self.mailbox.ID, models.MailboxFolderKindInbox)
		if err != nil || inbox == nil {
			test.Fatalf("GetFolderByKind: %v %v", inbox, err)
		}
		if _, err := tx.AddItem(inbox.ID, mail.ID, "", models.MailboxItemFlags{}); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, self.database, fmt.Sprintf(`UPDATE mailbox_item SET added_at = now() - interval '%d hours' WHERE mail_id = '%s'`, hoursAgo, mail.ID))
	return mail
}

// sort gives a message the insight triage would have written, written the
// given number of hours ago.
func (self *catchUpFixture) sort(test *testing.T, mail *models.Mail, hoursAgo int) {
	test.Helper()
	dbtest.RunTransactionOn(test, self.database, func(tx db.Transaction) {
		if err := tx.PutMailInsight(&models.MailInsight{MailboxID: self.mailbox.ID, MailID: mail.ID, AgentID: self.agent.ID, Category: "other", Priority: "low", AlertSignal: models.AlertSignalNone}); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, self.database, fmt.Sprintf(`UPDATE mail_insight SET created_at = now() - interval '%d hours' WHERE mail_id = '%s'`, hoursAgo, mail.ID))
}

// endJob gives a message a job of the kind that ended in the status.
func (self *catchUpFixture) endJob(test *testing.T, kind models.AgentJobKind, mail *models.Mail, status models.AgentJobStatus) {
	test.Helper()
	dbtest.RunTransactionOn(test, self.database, func(tx db.Transaction) {
		if _, err := self.worker.Enqueue(tx, kind, self.agent.ID, self.mailbox.ID, mail.ID); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, self.database, fmt.Sprintf(`UPDATE agent_job SET status = '%s', finished_at = now() WHERE subject_id = '%s' AND kind = '%s'`, status, mail.ID, kind))
}

// queuedSubjects is the messages with a job of the kind that has not ended.
func (self *catchUpFixture) queuedSubjects(test *testing.T, kind models.AgentJobKind) []string {
	test.Helper()
	var subjects []string
	dbtest.RunTransactionOn(test, self.database, func(tx db.Transaction) {
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: self.agent.ID, Kinds: []models.AgentJobKind{kind}, Statuses: []models.AgentJobStatus{models.AgentJobQueued, models.AgentJobRunning}}, nil)
		if err != nil {
			test.Fatal(err)
		}
		for _, job := range jobs {
			subjects = append(subjects, job.SubjectID)
		}
	})
	return subjects
}

func sameIds(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]bool{}
	for _, id := range got {
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			return false
		}
	}
	return true
}

// Mail that has no insight and whose triage nobody remembers is queued, from
// the grant on; what was there before the grant is only reached when the
// mailbox was granted with "all"; and mail whose triage already ended, however
// it ended, is not offered again by every look.
func TestTheCatchUpSweepQueuesTriageForMailWithNoInsight(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "none")
	// The first insight is when the mailbox was granted, as far as anything
	// records it: five days ago.
	grantAnchor := fixture.addMail(test, "Sorted at the grant", 120)
	fixture.sort(test, grantAnchor, 120)
	beforeGrant := fixture.addMail(test, "From before the grant", 200)
	_ = beforeGrant
	afterGrant := fixture.addMail(test, "After the grant", 48)
	givenUp := fixture.addMail(test, "Triage died on it", 24)
	fixture.endJob(test, models.AgentJobTriage, givenUp, models.AgentJobDead)
	ended := fixture.addMail(test, "Triage ended without an insight", 20)
	fixture.endJob(test, models.AgentJobTriage, ended, models.AgentJobDone)

	now := time.Now()
	fixture.worker.queueCatchUp(context.Background(), now)
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); !sameIds(got, afterGrant.ID) {
		test.Fatalf("only the mail after the grant should be queued, got %v (after %s)", got, afterGrant.ID)
	}

	// Another look, as the next sweep: the same mail, once.
	fixture.worker.queueCatchUp(context.Background(), now.Add(2*catchUpEvery))
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); !sameIds(got, afterGrant.ID) {
		test.Fatalf("a second look should queue nothing more, got %v", got)
	}

	// Granted with "all": the mail from before the grant is reached too.
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if _, err := tx.UpdateMailbox(fixture.mailbox.ID, func(mailbox *models.Mailbox) error {
			mailbox.Agent.Triage.Backfill = "all"
			return nil
		}); err != nil {
			test.Fatal(err)
		}
	})
	fixture.worker.queueCatchUp(context.Background(), now.Add(4*catchUpEvery))
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); !sameIds(got, afterGrant.ID, beforeGrant.ID) {
		test.Fatalf("mode all should reach the mail from before the grant too, got %v", got)
	}
}

// A mailbox that has sorted nothing has no grant time to bound the sweep by,
// so it is left to the jobs queued on delivery.
func TestTheCatchUpSweepLeavesAMailboxThatSortedNothingToDelivery(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "recent")
	fixture.addMail(test, "Waiting", 5)
	fixture.worker.queueCatchUp(context.Background(), time.Now())
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); len(got) != 0 {
		test.Fatalf("nothing should be queued, got %v", got)
	}
}

// While the provider is held back the sweep queues nothing, and does not use
// up its turn: the first look after the reset queues it all.
func TestTheCatchUpSweepQueuesNothingWhileTheProviderIsHeld(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "all")
	fixture.addMail(test, "Waiting", 30)
	fixture.refuseEmbedding(test, http.StatusPaymentRequired)
	now := time.Now()
	fixture.worker.queueCatchUp(context.Background(), now)
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); len(got) != 0 {
		test.Fatalf("triage queued during the outage: %v", got)
	}
	if got := fixture.queuedSubjects(test, models.AgentJobEmbed); len(got) != 0 {
		test.Fatalf("embedding queued during the outage: %v", got)
	}
}

// A rate limit on the embedding model holds back the vectors alone: triage
// runs on another model of the same provider, and is still queued.
func TestTheCatchUpSweepQueuesTriageWhileOnlyTheEmbeddingModelIsHeld(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "all")
	waiting := fixture.addMail(test, "Waiting", 30)
	fixture.refuseEmbedding(test, http.StatusTooManyRequests)
	fixture.worker.queueCatchUp(context.Background(), time.Now())
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); !sameIds(got, waiting.ID) {
		test.Fatalf("triage should be queued while only the embedding model is held, got %v", got)
	}
	if got := fixture.queuedSubjects(test, models.AgentJobEmbed); len(got) != 0 {
		test.Fatalf("embedding queued while its model is held: %v", got)
	}
}

// moveMail gives a message a mailbox item added the given number of hours
// ago, as moving it to another folder or importing a folder does, while the
// message keeps the time it was received.
func (self *catchUpFixture) moveMail(test *testing.T, mail *models.Mail, hoursAgo int) {
	test.Helper()
	dbtest.Exec(test, self.database, fmt.Sprintf(`UPDATE mailbox_item SET added_at = now() - interval '%d hours' WHERE mail_id = '%s'`, hoursAgo, mail.ID))
}

// Old mail that was moved or imported after the boundary has a new mailbox
// item, but it is still mail from before the boundary: the sweep leaves it
// alone for triage and for vectors, unless the backfill is "all".
func TestTheCatchUpSweepLeavesOldMailMovedAfterTheBoundary(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "none")
	anchor := fixture.addMail(test, "Sorted and embedded at the grant", 120)
	fixture.sort(test, anchor, 120)
	fixture.embedFirst(test, anchor, 120)
	moved := fixture.addMail(test, "Received long before, moved since", 400)
	fixture.moveMail(test, moved, 10)
	fresh := fixture.addMail(test, "Received after the grant", 10)

	now := time.Now()
	fixture.worker.queueCatchUp(context.Background(), now)
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); !sameIds(got, fresh.ID) {
		test.Fatalf("only the mail received after the grant should be sorted, got %v", got)
	}
	if got := fixture.queuedSubjects(test, models.AgentJobEmbed); !sameIds(got, fresh.ID) {
		test.Fatalf("only the mail received after the first vector should be embedded, got %v", got)
	}

	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if _, err := tx.UpdateMailbox(fixture.mailbox.ID, func(mailbox *models.Mailbox) error {
			mailbox.Agent.Triage.Backfill = "all"
			return nil
		}); err != nil {
			test.Fatal(err)
		}
	})
	fixture.worker.queueCatchUp(context.Background(), now.Add(2*catchUpEvery))
	if got := fixture.queuedSubjects(test, models.AgentJobTriage); !sameIds(got, fresh.ID, moved.ID) {
		test.Fatalf("mode all should reach the moved mail too, got %v", got)
	}
}

// embedFirst gives a message the vector delivery would have written, written
// the given number of hours ago: the mailbox's first vector is what the
// catch-up takes for the time the mailbox began to search by meaning.
func (self *catchUpFixture) embedFirst(test *testing.T, mail *models.Mail, hoursAgo int) {
	test.Helper()
	dbtest.RunTransactionOn(test, self.database, func(tx db.Transaction) {
		if err := tx.PutMailEmbedding(self.mailbox.ID, mail.ID, "p:embedder", []float32{0, 1, 0}); err != nil {
			test.Fatal(err)
		}
	})
	dbtest.Exec(test, self.database, fmt.Sprintf(`UPDATE mail_embedding SET created_at = now() - interval '%d hours' WHERE mail_id = '%s'`, hoursAgo, mail.ID))
}

// Mail with no vector is queued for one, newest first, unless an embed job of
// it already ended; and mail from before the mailbox's first vector is only
// reached when the mailbox was granted with "all", so that a first look does
// not embed a whole archive.
func TestTheCatchUpSweepQueuesVectorsForMailWithNone(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "none")
	anchor := fixture.addMail(test, "Embedded at the grant", 100)
	fixture.embedFirst(test, anchor, 100)
	beforeGrant := fixture.addMail(test, "From before the grant", 200)
	waiting := fixture.addMail(test, "Waiting for a vector", 30)
	givenUp := fixture.addMail(test, "Embedding died on it", 40)
	fixture.endJob(test, models.AgentJobEmbed, givenUp, models.AgentJobDead)
	now := time.Now()
	fixture.worker.queueCatchUp(context.Background(), now)
	if got := fixture.queuedSubjects(test, models.AgentJobEmbed); !sameIds(got, waiting.ID) {
		test.Fatalf("only the message after the first vector with no ended job should be queued, got %v", got)
	}

	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if _, err := tx.UpdateMailbox(fixture.mailbox.ID, func(mailbox *models.Mailbox) error {
			mailbox.Agent.Triage.Backfill = "all"
			return nil
		}); err != nil {
			test.Fatal(err)
		}
	})
	fixture.worker.queueCatchUp(context.Background(), now.Add(2*catchUpEvery))
	if got := fixture.queuedSubjects(test, models.AgentJobEmbed); !sameIds(got, waiting.ID, beforeGrant.ID) {
		test.Fatalf("mode all should reach the mail from before the grant too, got %v", got)
	}
}

// A mailbox that searches but has no vector yet has no time to bound the
// sweep by, so it is left to the jobs queued on delivery and the grant's
// backfill; and a mailbox that does not triage is bounded the same way.
func TestTheCatchUpSweepLeavesAMailboxWithNoVectorToDelivery(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "none")
	fixture.addMail(test, "Waiting", 5)
	fixture.worker.queueCatchUp(context.Background(), time.Now())
	if got := fixture.queuedSubjects(test, models.AgentJobEmbed); len(got) != 0 {
		test.Fatalf("nothing should be queued, got %v", got)
	}
}

// A message filed in two mailboxes of one person is looked at for each: a job
// that ended for the first mailbox does not hide it from the second.
func TestTheCatchUpSweepScopesEndedJobsToTheMailboxBeingScanned(test *testing.T) {
	test.Parallel()
	fixture := newCatchUpFixture(test, "all")
	mail := fixture.addMail(test, "Filed twice", 5)
	var second *models.Mailbox
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		var err error
		second, err = tx.CreateMailbox(&models.Mailbox{UserID: fixture.owner.ID, Name: "Shared", Agent: &models.AgentMailbox{
			Granted: true, Search: true, Triage: &models.AgentTriage{Enabled: true, Backfill: "all"},
		}})
		if err != nil {
			test.Fatal(err)
		}
		inbox, err := tx.GetFolderByKind(second.ID, models.MailboxFolderKindInbox)
		if err != nil || inbox == nil {
			test.Fatalf("GetFolderByKind: %v %v", inbox, err)
		}
		if _, err := tx.AddItem(inbox.ID, mail.ID, "", models.MailboxItemFlags{}); err != nil {
			test.Fatal(err)
		}
	})
	fixture.endJob(test, models.AgentJobTriage, mail, models.AgentJobDone)
	fixture.endJob(test, models.AgentJobEmbed, mail, models.AgentJobDone)
	fixture.worker.queueCatchUp(context.Background(), time.Now())
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		jobs, err := tx.ListAgentJobs(&db.AgentJobFilter{AgentID: fixture.agent.ID, Statuses: []models.AgentJobStatus{models.AgentJobQueued}}, nil)
		if err != nil {
			test.Fatal(err)
		}
		kinds := map[models.AgentJobKind]bool{}
		for _, job := range jobs {
			if job.MailboxID != second.ID {
				test.Errorf("a %s job was queued for mailbox %q, not the second", job.Kind, job.MailboxID)
			}
			kinds[job.Kind] = true
		}
		if !kinds[models.AgentJobTriage] || !kinds[models.AgentJobEmbed] {
			test.Fatalf("the second mailbox should have triage and embedding queued: %v", kinds)
		}
	})
}

// A photo described while the embedding model refused keeps its description
// and gets its vector from the sweep once the model answers.
func TestTheCatchUpSweepGivesDescribedPhotosTheirVector(test *testing.T) {
	test.Parallel()
	fixture := newPhotoJobFixture(test, true, "unused")
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if err := tx.SetPhotoDescription(fixture.owner.ID, fixture.photo.ID, &db.PhotoDescription{PhotoDescription: "A white lighthouse on a rock", ModelName: "p:thinker"}); err != nil {
			test.Fatal(err)
		}
	})
	listWithout := func() []*models.Photo {
		var photos []*models.Photo
		dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
			var err error
			if photos, err = tx.ListDescribedPhotosWithoutVector(fixture.owner.ID, "p:embedder", 10); err != nil {
				test.Fatal(err)
			}
		})
		return photos
	}
	if photos := listWithout(); len(photos) != 1 {
		test.Fatalf("the described photo has no vector yet: %d", len(photos))
	}

	// Refused: the photo is still without, and nothing is lost.
	func() {
		fixture.provider.mutex.Lock()
		defer fixture.provider.mutex.Unlock()
		fixture.provider.embeddingStatus = http.StatusTooManyRequests
	}()
	fixture.worker.fillPhotoVectors(context.Background(), fixture.agent)
	if photos := listWithout(); len(photos) != 1 {
		test.Fatalf("a refused embedding should leave the photo without a vector: %d", len(photos))
	}

	// The queue sweep does not even ask while the model is held.
	before := len(fixture.provider.embedded)
	fixture.worker.queueCatchUp(context.Background(), time.Now())
	if len(fixture.provider.embedded) != before {
		test.Fatal("the sweep asked the embedding model while it was held back")
	}
	if len(fixture.worker.ProviderLimits()) != 1 {
		test.Fatalf("the provider should be held after the refusal: %v", fixture.worker.ProviderLimits())
	}

	// Answering again: a fresh worker has no hold in memory, as after a
	// restart.
	func() {
		fixture.provider.mutex.Lock()
		defer fixture.provider.mutex.Unlock()
		fixture.provider.embeddingStatus = 0
	}()
	registry, err := llm.Open(&fixture.configuration.Agent)
	if err != nil {
		test.Fatal(err)
	}
	fixture.worker.settings.Registry = registry
	fixture.worker.queueCatchUp(context.Background(), time.Now().Add(2*catchUpEvery))
	// The vectors are made beside the tick, not in it.
	fixture.worker.Wait()
	if photos := listWithout(); len(photos) != 0 {
		test.Fatalf("the sweep should have given the photo its vector: %d left", len(photos))
	}
	found := fixture.search(test, "lighthouse")
	if len(found) != 1 || found[0] != fixture.photo.ID {
		test.Fatalf("the photo should be found by meaning: %v", found)
	}
	if strings.Contains(strings.Join(fixture.provider.embedded, "\n"), "unused") {
		test.Fatal("the vector was made of the wrong words")
	}
}

// Making photo vectors is a call to another service for each photo, so the
// sweep starts it beside the tick and returns: a slow embedding model must
// not keep the worker from claiming jobs.
func TestTheCatchUpSweepDoesNotWaitForPhotoVectors(test *testing.T) {
	test.Parallel()
	fixture := newPhotoJobFixture(test, true, "unused")
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		if err := tx.SetPhotoDescription(fixture.owner.ID, fixture.photo.ID, &db.PhotoDescription{PhotoDescription: "A white lighthouse on a rock", ModelName: "p:thinker"}); err != nil {
			test.Fatal(err)
		}
	})
	release := make(chan struct{})
	fixture.provider.onEmbed = func() { <-release }
	returned := make(chan struct{})
	go func() {
		fixture.worker.queueCatchUp(context.Background(), time.Now())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(10 * time.Second):
		close(release)
		test.Fatal("the sweep waited for the embedding model")
	}
	close(release)
	fixture.worker.Wait()
	dbtest.RunTransactionOn(test, fixture.database, func(tx db.Transaction) {
		photos, err := tx.ListDescribedPhotosWithoutVector(fixture.owner.ID, "p:embedder", 10)
		if err != nil || len(photos) != 0 {
			test.Fatalf("the photo should have its vector once the model answered: %d left, %v", len(photos), err)
		}
	})
}
