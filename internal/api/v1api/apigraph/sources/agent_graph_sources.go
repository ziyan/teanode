package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/agent/indexed"
	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/api/v1api/contracts"
	"github.com/ziyan/teanode/internal/api/v1api/graphaccess"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/ingest"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

type AgentGraphQuery interface {
	// The places the person has pointed their agent at. Needs agent:use.
	ListAgentKnowledgeSources(ctx context.Context) ([]*models.AgentKnowledgeSource, error)

	// What became of the pictures and files each of those places
	// carried: how many wait for a decision, how many the night decided
	// against, how many it opened and read. Needs agent:use.
	ListAgentSourceAttachments(ctx context.Context) ([]*AgentSourceAttachments, error)

	// The files the night decided against opening, newest first, with
	// the reason each was passed over. Needs agent:use.
	ListAgentDeclinedAttachments(ctx context.Context, arguments ListAgentDeclinedAttachmentsArguments) ([]*contracts.AgentAttachmentFile, error)

	// Passages from what those places indexed, by words: the same search
	// the agent's knowledge tool runs, so that a person can look through
	// their own documents without asking their agent to. Needs agent:use.
	SearchAgentDocuments(ctx context.Context, arguments SearchAgentDocumentsArguments) (*indexed.Found, error)

	// One of those documents, from an offset: the heading a search cites
	// and as much of the text as was asked for. Needs agent:use.
	ReadAgentDocument(ctx context.Context, arguments ReadAgentDocumentArguments) (*indexed.Extract, error)
}

type AgentGraphMutation interface {
	// Add, change or remove a knowledge source. Needs agent:use.
	SaveAgentKnowledgeSource(ctx context.Context, arguments SaveAgentKnowledgeSourceArguments) (*models.AgentKnowledgeSource, error)
	DeleteAgentKnowledgeSource(ctx context.Context, arguments DeleteAgentKnowledgeSourceArguments) (bool, error)

	// Read a source again now, rather than waiting for its time. Needs
	// agent:use.
	SyncAgentKnowledgeSource(ctx context.Context, arguments DeleteAgentKnowledgeSourceArguments) (bool, error)

	// Put back into the night's queue everything marked read in the last
	// so many minutes, for a night that marked what it never read. Says
	// how many. Needs agent:use.
	RereadAgentDocuments(ctx context.Context, arguments RereadAgentDocumentsArguments) (int, error)
}

type RereadAgentDocumentsArguments struct {
	Minutes int `json:"minutes"`
}

type SaveAgentKnowledgeSourceArguments struct {
	SourceID string  `json:"sourceId" graphapi:"nullable"`
	Kind     string  `json:"kind" graphapi:"nullable"`
	Name     string  `json:"name" graphapi:"nullable"`
	Computer string  `json:"computer" graphapi:"nullable"`
	Path     string  `json:"path" graphapi:"nullable"`
	Format   string  `json:"format" graphapi:"nullable"`
	RootPath string  `json:"rootPath" graphapi:"nullable"`
	Cron     *string `json:"cron" graphapi:"nullable"`
	Enabled  *bool   `json:"enabled" graphapi:"nullable"`

	// MailboxID is which mailbox a sent source reads.
	MailboxID string `json:"mailboxId" graphapi:"nullable"`

	// Type is the installed source type to read this source as, and
	// Settings what is filled in for it, as a JSON object. A type naming
	// a reader built into TeaNode sets the kind, format and fields that
	// reader takes from its settings; any other is read by running it on
	// the computer. Settings not given keep what the source had.
	Type     string          `json:"type" graphapi:"nullable"`
	Settings json.RawMessage `json:"settings" graphapi:"nullable"`

	// MaxAttachmentBytes is the largest file this source carries off the
	// person's machine. Not given leaves it alone; zero puts it back to
	// the server's own limit, which is what nearly every source wants.
	MaxAttachmentBytes *int64 `json:"maxAttachmentBytes" graphapi:"nullable"`

	// ReadEveryCheckout reads the files of every checkout under this
	// source, including the ones barely any of whose history is the
	// person's own work. Not given leaves it alone.
	ReadEveryCheckout *bool `json:"readEveryCheckout" graphapi:"nullable"`

	// CommitsPerPass is how many commits one pass over this source's
	// tree carries. Not given leaves it alone; zero puts it back to the
	// pace the program on the machine reads at.
	CommitsPerPass *int `json:"commitsPerPass" graphapi:"nullable"`

	// OwnCommitsAtLeast is the fewest commits of the person's own a
	// checkout under this source must hold before its files are read.
	// Not given leaves it alone; zero puts it back to the floor the
	// program on the machine reads at.
	OwnCommitsAtLeast *int `json:"ownCommitsAtLeast" graphapi:"nullable"`
}

type DeleteAgentKnowledgeSourceArguments struct {
	SourceID string `json:"sourceId"`
}

// SearchAgentDocumentsArguments is what to look for in what was indexed.
type SearchAgentDocumentsArguments struct {
	// Query is words, a name, or an identifier out of a log: an
	// identifier is looked up exactly as well as searched for.
	Query string `json:"query"`

	// First is how many passages; zero is indexed.SearchLimit.
	First int `json:"first" graphapi:"nullable"`

	// Offset is how many passages of the ranking to pass over, to read
	// the page after one already shown; the result's nextOffset is the
	// one to ask for next.
	Offset int `json:"offset" graphapi:"nullable"`

	// SourceID narrows the search to one source, by its identifier or by
	// its name, because a person types the name and a script has the
	// identifier.
	SourceID string `json:"sourceId" graphapi:"nullable"`

	// Directory narrows the search to what a source of files read under
	// one directory, written as the source's path joined with the folder,
	// the way the result's directories name them; ComputerName says which
	// computer's, where several sources have that path.
	Directory    string `json:"directory" graphapi:"nullable"`
	ComputerName string `json:"computerName" graphapi:"nullable"`
}

// ReadAgentDocumentArguments is which document to read and how much of it.
type ReadAgentDocumentArguments struct {
	// DocumentID is the document, or the "document#passage" a search
	// cites.
	DocumentID string `json:"documentId"`

	// From is where in the text to start, in characters, and First how
	// many to return; zero is indexed.ReadLimit. A read that does not
	// reach the end says where the next one starts.
	From  int `json:"from" graphapi:"nullable"`
	First int `json:"first" graphapi:"nullable"`
}

// ListAgentDeclinedAttachmentsArguments names whose files to list.
type ListAgentDeclinedAttachmentsArguments struct {
	// SourceID is one source; empty is every source of the agent's.
	SourceID string `json:"sourceId" graphapi:"nullable"`

	// First is how many, newest first; zero is a hundred.
	First int `json:"first" graphapi:"nullable"`
}

// AgentSourceAttachments is what became of one source's files.
type AgentSourceAttachments struct {
	SourceID string `json:"sourceId"`

	// Undecided is waiting for the night to decide about it, Declined
	// was decided against, and Described was opened and read.
	Undecided int64 `json:"undecided"`
	Declined  int64 `json:"declined"`
	Described int64 `json:"described"`
}

func (self *SourcesResolver) ListAgentKnowledgeSources(ctx context.Context) ([]*models.AgentKnowledgeSource, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	sources, err := api.ContextTransaction(ctx).ListAgentSources(found.ID)
	if err != nil {
		return nil, err
	}
	if sources == nil {
		sources = []*models.AgentKnowledgeSource{}
	}
	return sources, nil
}

// ListAgentSourceAttachments is what became of each source's files.
//
// Apart from the source itself because these are counted rather than
// kept: a night deciding about a file writes the decision on the
// document, and a number on the source's row would be one more thing to
// keep right.
func (self *SourcesResolver) ListAgentSourceAttachments(ctx context.Context) ([]*AgentSourceAttachments, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := api.ContextTransaction(ctx).CountAgentAttachmentsBySource(found.ID)
	if err != nil {
		return nil, err
	}
	attachments := make([]*AgentSourceAttachments, 0, len(counts))
	for sourceId, count := range counts {
		attachments = append(attachments, &AgentSourceAttachments{
			SourceID:  sourceId,
			Undecided: count.Undecided,
			Declined:  count.Declined,
			Described: count.Described,
		})
	}
	// In a settled order, so that a card refreshing itself does not
	// reorder rows under somebody reading them.
	sort.Slice(attachments, func(first, second int) bool {
		return attachments[first].SourceID < attachments[second].SourceID
	})
	return attachments, nil
}

// ListAgentDeclinedAttachments is what the night passed over, and why.
//
// Shown rather than kept quiet: the decision is the agent's own judgement
// about the person's files, and a judgement nobody can read is one nobody
// can disagree with.
func (self *SourcesResolver) ListAgentDeclinedAttachments(ctx context.Context, arguments ListAgentDeclinedAttachmentsArguments) ([]*contracts.AgentAttachmentFile, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	tx := api.ContextTransaction(ctx)
	sourceId := strings.TrimSpace(arguments.SourceID)
	if sourceId != "" {
		// Their own source, so that an identifier from somewhere else
		// lists nothing rather than somebody else's files.
		source, err := tx.GetAgentSource(found.ID, sourceId)
		if err != nil {
			return nil, err
		}
		if source == nil {
			return nil, api.ErrNotFound
		}
	}
	limit := arguments.First
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	documents, err := tx.ListAgentAttachmentsDeclined(found.ID, sourceId, limit)
	if err != nil {
		return nil, err
	}
	files := make([]*contracts.AgentAttachmentFile, 0, len(documents))
	for _, document := range documents {
		files = append(files, graphaccess.AttachmentFileOf(document))
	}
	return files, nil
}

// SearchAgentDocuments is the knowledge tool's search, run for the person
// rather than for their agent.
//
// It is indexed.Search either way: the tool prints the rows into a turn
// and this hands them back as data, and neither can find something the
// other cannot. What the deployment has decides how they are ranked --
// with an embedding model, what the words find and what the question
// means, fused; without one, the words alone, which the result says.
func (self *SourcesResolver) SearchAgentDocuments(ctx context.Context, arguments SearchAgentDocumentsArguments) (*indexed.Found, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	tx := api.ContextTransaction(ctx)
	var sourceIds []string
	if named := strings.TrimSpace(arguments.SourceID); named != "" {
		source, err := self.agentSourceNamed(tx, found.ID, named)
		if err != nil {
			return nil, err
		}
		sourceIds = []string{source.ID}
	}
	// Nil where agents are off, which searches by words rather than
	// refusing: what was indexed is still theirs to look through.
	var meaning indexed.Meaning
	if worker := self.AgentWorker(); worker != nil {
		meaning = worker.KnowledgeMeaning(found.ID)
	}
	result, err := indexed.Search(ctx, tx, meaning, found.ID, indexed.Query{
		Words: arguments.Query, SourceIDs: sourceIds, Limit: arguments.First, Offset: arguments.Offset,
		Directory: arguments.Directory, ComputerName: arguments.ComputerName,
	})
	if errors.Is(err, indexed.ErrNoSourceHoldsDirectory) {
		return nil, fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
	}
	return result, err
}

// ReadAgentDocument reads one of the caller's own documents.
//
// A document is found under the caller's agent, so an identifier out of
// somebody else's search is not there: not found, not somebody else's
// text.
func (self *SourcesResolver) ReadAgentDocument(ctx context.Context, arguments ReadAgentDocumentArguments) (*indexed.Extract, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	extract, err := indexed.Read(api.ContextTransaction(ctx), found.ID, arguments.DocumentID, arguments.From, arguments.First)
	if err != nil {
		return nil, err
	}
	if extract == nil {
		return nil, api.ErrNotFound
	}
	return extract, nil
}

// agentSourceNamed is a source by its identifier or by its name, which is
// what the command line's --source takes.
func (self *SourcesResolver) agentSourceNamed(tx db.Transaction, agentId, wanted string) (*models.AgentKnowledgeSource, error) {
	source, err := tx.GetAgentSourceByIDOrName(agentId, wanted)
	if err != nil {
		return nil, err
	}
	if source == nil {
		return nil, api.ErrNotFound
	}
	return source, nil
}

// --- sources ----------------------------------------------------------

func (self *SourcesResolver) SaveAgentKnowledgeSource(ctx context.Context, arguments SaveAgentKnowledgeSourceArguments) (*models.AgentKnowledgeSource, error) {
	principal, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return nil, err
	}
	tx := self.Writing(ctx)
	source := &models.AgentKnowledgeSource{AgentID: found.ID, Enabled: true}
	if arguments.SourceID != "" {
		existing, err := tx.LockAgentSource(found.ID, arguments.SourceID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, errorprefix.Errorf("apigraph: there is no source %q", arguments.SourceID)
		}
		source = existing
		if source.Kind == models.SourceRecording && arguments.Name != "" && arguments.Name != source.Name {
			return nil, fmt.Errorf("%w: a recording source keeps its internal name; change the recording title instead", api.ErrInvalidArguments)
		}
		// A finance source was made by its link and is described by it:
		// what the person may change here is its name, its schedule and
		// whether it is on. Anything else would leave a source whose
		// credential no longer matches what it says it reads.
		if source.Kind.IsMadeByLinking() {
			for name, given := range map[string]bool{
				"kind": arguments.Kind != "", "computer": arguments.Computer != "", "path": arguments.Path != "",
				"format": arguments.Format != "", "rootPath": arguments.RootPath != "", "mailboxId": arguments.MailboxID != "",
				"type": arguments.Type != "", "settings": len(arguments.Settings) > 0,
				"maxAttachmentBytes": arguments.MaxAttachmentBytes != nil, "readEveryCheckout": arguments.ReadEveryCheckout != nil,
				"commitsPerPass": arguments.CommitsPerPass != nil, "ownCommitsAtLeast": arguments.OwnCommitsAtLeast != nil,
			} {
				if given {
					return nil, fmt.Errorf("%w: a %s source changes only its name, schedule and whether it is on, not %s", api.ErrInvalidArguments, source.Kind, name)
				}
			}
		}
	} else {
		source.Kind = models.AgentKnowledgeKind(strings.TrimSpace(arguments.Kind))
		source.Specification.Format = models.FormatFiles
	}
	isExistingLinkedSource := arguments.SourceID != "" && source.Kind.IsMadeByLinking()
	// A source of a type is described by its settings alone: a path or a
	// format set beside them would disagree with them, and the next save
	// of the settings would put the old path back and sweep what was
	// read from the new one.
	if source.Specification.Type != "" || arguments.Type != "" {
		for name, given := range map[string]bool{
			"kind": arguments.Kind != "", "path": arguments.Path != "", "format": arguments.Format != "",
			"mailboxId": arguments.MailboxID != "", "readEveryCheckout": arguments.ReadEveryCheckout != nil,
			"commitsPerPass": arguments.CommitsPerPass != nil, "ownCommitsAtLeast": arguments.OwnCommitsAtLeast != nil,
		} {
			if given {
				return nil, fmt.Errorf("%w: this source is of a type, so %s is one of its settings; change it there", api.ErrInvalidArguments, name)
			}
		}
	}
	if kind := models.AgentKnowledgeKind(strings.TrimSpace(arguments.Kind)); kind != "" {
		source.Kind = kind
	}
	if arguments.Name != "" {
		source.Name = arguments.Name
	}
	if arguments.Computer != "" {
		source.Specification.Computer = arguments.Computer
	}
	if arguments.Path != "" {
		source.Specification.Path = arguments.Path
	}
	if arguments.Format != "" {
		source.Specification.Format = arguments.Format
	}
	if arguments.MailboxID != "" {
		// Theirs, and one that exists. A source naming a mailbox is read
		// by the ingest run with no check of its own -- it opens the Sent
		// folder of whatever identifier it was handed -- so naming a
		// stranger's here would file their sent mail into this agent's
		// pages.
		if _, err := self.RequireMailbox(ctx, models.PermissionMailRead, arguments.MailboxID); err != nil {
			return nil, err
		}
		source.Specification.MailboxID = arguments.MailboxID
	}
	if arguments.MaxAttachmentBytes != nil {
		if *arguments.MaxAttachmentBytes < 0 {
			return nil, errorprefix.Errorf("apigraph: the largest file this source may carry cannot be negative; zero is the server's own limit")
		}
		source.Specification.MaxAttachmentBytes = *arguments.MaxAttachmentBytes
	}
	if arguments.ReadEveryCheckout != nil {
		source.Specification.ReadEveryCheckout = *arguments.ReadEveryCheckout
	}
	if arguments.CommitsPerPass != nil {
		if *arguments.CommitsPerPass < 0 {
			return nil, errorprefix.Errorf("apigraph: the commits one pass carries cannot be negative; zero is the pace the program on the machine reads at")
		}
		source.Specification.CommitsPerPass = *arguments.CommitsPerPass
	}
	if arguments.OwnCommitsAtLeast != nil {
		if *arguments.OwnCommitsAtLeast < 0 {
			return nil, errorprefix.Errorf("apigraph: the commits of your own a checkout needs cannot be negative; zero is the floor the program on the machine reads at")
		}
		source.Specification.OwnCommitsAtLeast = *arguments.OwnCommitsAtLeast
	}
	if arguments.Type != "" || (source.Specification.Type != "" && len(arguments.Settings) > 0) {
		if err := self.applySourceType(ctx, tx, source, arguments.Type, arguments.Settings); err != nil {
			return nil, err
		}
	}
	if arguments.RootPath != "" {
		source.RootPath = models.NormalizePath(arguments.RootPath)
	}
	if arguments.Cron != nil {
		source.Cron = *arguments.Cron
		if strings.TrimSpace(source.Cron) == "" {
			source.NextRunAt = nil
		} else if source.Kind == models.SourceRecording {
			nextRun, err := tools.NextCron(source.Cron, time.Now(), agent.Location(principal.User))
			if err != nil {
				return nil, fmt.Errorf("%w: %s", api.ErrInvalidArguments, errorprefix.ForPerson(err))
			}
			source.NextRunAt = &nextRun
		}
	}
	if arguments.Enabled != nil {
		source.Enabled = *arguments.Enabled
	}
	if source.Name == "" {
		source.Name = models.Slug(source.Specification.Path)
		if source.Name == "" {
			source.Name = source.Specification.Type
		}
		if source.Name == "" {
			source.Name = string(source.Kind)
		}
	}
	// Only when the source is new. An empty cron means "only when they
	// ask" (migration 0068), and filling it in on every save made that
	// impossible to keep: pausing a source, resuming it, or renaming it
	// each handed it a nightly schedule it had been deliberately set
	// without.
	if arguments.SourceID == "" && source.Cron == "" {
		source.Cron = "17 3 * * *"
	}
	// Due now when it is new or has just been switched on: the person
	// asked for it, so the first pass should start rather than wait for
	// the small hours.
	if arguments.SourceID == "" || (arguments.Enabled != nil && *arguments.Enabled) {
		now := time.Now()
		source.NextRunAt = &now
	}
	// A finance source needs the credential its provider hands over at the
	// end of a link, so it is made only by linking: a row without one would
	// be a source that can never sync. Nor may another source become one.
	// A chat source is made by a member's switch on the chat itself.
	if source.Kind.IsMadeByLinking() && !isExistingLinkedSource {
		if source.Kind == models.SourceRecording {
			return nil, fmt.Errorf("%w: a recording source is created automatically from its transcript; change the recording title and metadata instead", api.ErrInvalidArguments)
		}
		if source.Kind == models.SourceChat {
			return nil, fmt.Errorf("%w: a chat is remembered from the chat itself: turn on \"My agent remembers this chat\" in its members panel", api.ErrInvalidArguments)
		}
		if source.Kind == models.SourceLocation {
			return nil, fmt.Errorf("%w: a location source is made by the TeaNode app on your phone when it records where you go", api.ErrInvalidArguments)
		}
		if source.Kind == models.SourcePhoto {
			return nil, fmt.Errorf("%w: a photo source is made by itself when a photo of a whiteboard, notes or a document is kept", api.ErrInvalidArguments)
		}
		return nil, fmt.Errorf("%w: a %s source is made by linking an institution, from the Finance tab of the agent page, teanode finance link-plaid or link-simplefin, or the finance tool", api.ErrInvalidArguments, source.Kind)
	}
	return tx.PutAgentSource(source)
}

func (self *SourcesResolver) DeleteAgentKnowledgeSource(ctx context.Context, arguments DeleteAgentKnowledgeSourceArguments) (bool, error) {
	principal, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return false, err
	}
	tx := self.Writing(ctx)
	source, err := tx.LockAgentSource(found.ID, arguments.SourceID)
	if err != nil {
		return false, err
	}
	if source == nil {
		return false, api.ErrNotFound
	}
	// A finance source is ended at its provider first, best effort, so the
	// operator stops paying for a link nobody can reach, and its assets
	// keep their history as manual ones, closed on the day before, so net
	// worth stops counting an account nothing values any more from today:
	// an institution linked again today, through either provider, then
	// counts each account once on the day of the move.
	closedOn := self.PersonYesterday(principal)
	if worker := self.AgentWorker(); worker != nil {
		if err := worker.BeforeDeletingSource(ctx, tx, source, closedOn); err != nil {
			return false, err
		}
	} else if source.Kind == models.SourceFinance {
		if _, err := tx.DetachAssetsOfSource(found.ID, source.ID, closedOn); err != nil {
			return false, err
		}
	}
	return true, tx.DeleteAgentSource(found.ID, source.ID)
}

func (self *SourcesResolver) SyncAgentKnowledgeSource(ctx context.Context, arguments DeleteAgentKnowledgeSourceArguments) (bool, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return false, err
	}
	tx := self.Writing(ctx)
	source, err := tx.LockAgentSource(found.ID, arguments.SourceID)
	if err != nil || source == nil {
		return false, err
	}
	now := time.Now()
	source.NextRunAt = &now
	source.Enabled = true
	ingest.RequestExactScan(source)
	_, err = tx.PutAgentSource(source)
	return err == nil, err
}

func (self *SourcesResolver) RereadAgentDocuments(ctx context.Context, arguments RereadAgentDocumentsArguments) (int, error) {
	_, found, err := self.RequireAgentPerson(ctx)
	if err != nil {
		return 0, err
	}
	if arguments.Minutes <= 0 {
		return 0, errorprefix.Errorf("apigraph: how far back? give minutes")
	}
	put, err := self.Writing(ctx).UnmarkAgentDocumentsDigested(found.ID, time.Now().Add(-time.Duration(arguments.Minutes)*time.Minute))
	return int(put), err
}
