// Package memory is the tool the agent keeps what it knows about the
// person with: a graph of pages, each addressed by a path, with facts on
// them and links between them.
//
// Everything here is addressed by path. "people/alice-chen" is an address
// a model can guess, and a guess that lands on a page is a read that would
// otherwise have been a search; a ULID is an address it copies wrongly and
// never remembers between rounds. A fact is cited as "people/alice-chen#3".
//
// The top of the graph is folded into every prompt by the loop, and what
// the turn's own words touch is put in front of the model before it
// answers. This tool is for the rest: going deeper, and writing.
package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/recordlink"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The bounds.
const (
	// indexDepth is how deep the tree goes when nobody says.
	indexDepth = 2

	// factsShown is how many of a page's facts a get answers with, and
	// searchLimit how many rows a search answers with. A get of a page
	// with more facts, and a search that found more, end with a line
	// saying how many more and the call that reads them.
	factsShown  = 60
	searchLimit = 20

	// everyFact is the limit that reads every live fact on a page: one
	// far past any page, since a page past forty facts is divided.
	everyFact = 100000

	// indexShown is how many lines an index answers with when nobody
	// says, and childrenShown how many of the pages under a page a get
	// names. searchCounted is how many rows past searchLimit the first
	// round of a search reads by words, so that the answer can say how
	// many more there are than it shows.
	indexShown    = 200
	childrenShown = 24
	searchCounted = 200

	// linksShown is how many of a page's links a get lists. A page that
	// everything points at, such as self, had over a thousand, and their
	// lines were three quarters of a get that a client cut short without
	// a word; the rest are read with link_offset.
	linksShown = 40

	// historyShown is how many changes a history answers with when nobody
	// says; the rest is read with offset.
	historyShown = 50
)

func init() {
	tools.Register(func() []*tools.Tool {
		kinds := make([]string, 0, len(models.AgentNodeKinds))
		for _, kind := range models.AgentNodeKinds {
			kinds = append(kinds, string(kind))
		}
		factKinds := make([]string, 0, len(models.AgentFactKindsFiled))
		for _, kind := range models.AgentFactKindsFiled {
			factKinds = append(factKinds, string(kind))
		}
		relations := make([]string, 0, len(models.AgentEdgeRelations)+len(models.AgentRecordRelations))
		seenRelations := map[string]bool{}
		for _, relation := range models.AgentEdgeRelations {
			relations = append(relations, string(relation))
			seenRelations[string(relation)] = true
		}
		for _, relation := range models.AgentRecordRelations {
			if !seenRelations[string(relation)] {
				relations = append(relations, string(relation))
			}
		}
		recordKinds := make([]string, 0, len(models.AgentRecordKinds))
		for _, recordKind := range models.AgentRecordKinds {
			recordKinds = append(recordKinds, string(recordKind))
		}
		audiences := make([]string, 0, len(models.AgentAudiences))
		for _, audience := range models.AgentAudiences {
			audiences = append(audiences, string(audience))
		}
		return []*tools.Tool{
			{
				Name: "memory", Family: tools.FamilyGeneral, Core: true, Risk: tools.RiskWrite,
				Description: "What you know about the person, kept between conversations as pages with facts on them. Every page has a path: people/alice-chen, projects/portal, self, time/2026/09. A fact on a page is cited as people/alice-chen#3. Your prompt carries the top of the graph and whatever this turn's words touched; `get` a path before telling them you do not know something about them, and `search` when you cannot guess the path. A partial answer ends with how many more there are and the call that reads them: `get` with `from` for facts and `link_offset` for links, `index` and `search` with `offset`. You need not file what you learn -- a run after this conversation does that -- but `note` anything they ask you to remember, and correct a page that is wrong: `note` with the fact's number rewrites that one sentence where it stands. `history` says what has happened to a page and who did it, which is how a line nobody recognizes is accounted for. `look` shows you the picture a fact was read out of, when the answer is in the screenshot rather than in the sentence about it. `checkout` shows what a Claude Code or Codex session in a directory is shown of this memory by the hooks the person installed, and `capture` has the transcripts of a computer's Claude Code or Codex sessions read again now, so that a session's latest answer is searchable within a minute. Other people can share pages with the person, read only and read where they live: `get`, `index` and `search` take `owner`, the username of whoever shared, and a `search` without it covers what is shared too. `share` gives somebody a page of the person's own, `shares` lists those shares and `unshare` takes one back.",
				Parameters: tools.Object(map[string]any{
					"action": tools.EnumProperty("what to do; move files a page under another, or with number moves one fact onto another page; share gives another person read-only sight of a page and everything under it, preview shows what a share would show them and how many pages it reaches before the person decides, and shared lists what others shared with the person; shares lists the person's own shares with their ids, unshare takes one back by share_id",
						"index", "get", "search", "look", "checkout", "capture", "note", "page", "history", "link", "unlink", "links", "backlinks", "move", "merge", "forget", "share", "preview", "unshare", "shares", "shared", "batch"),
					"assistant":       tools.EnumProperty("for capture: whose transcripts to read now", "claude-code", "codex"),
					"directory":       tools.StringProperty("for checkout: a directory on one of the person's computers; shows what a Claude Code or Codex session there is shown of memory by the hooks they install, and with query, what that prompt would recall"),
					"computer":        tools.StringProperty("for checkout: the computer the directory is on, where several have it. For capture: the computer the sessions run on"),
					"path":            tools.StringProperty("the page: a path like people/alice-chen. For note, the page the fact goes on; it is made if it is missing"),
					"depth":           tools.IntegerProperty("for index: how many levels below the path, 2 by default"),
					"query":           tools.StringProperty("for search: words. For checkout: a prompt typed in the session"),
					"document":        tools.StringProperty("for look: one file on its own, by the document identifier knowledge search and read give; not needed when you give path and number"),
					"text":            tools.StringProperty("for note: the fact, in a sentence or two; with number, the whole sentence as it should now read"),
					"fact_kind":       tools.EnumProperty("for note: what sort of statement it is, 'fact' by default; 'preference' and 'decision' are only for what the person themselves said", factKinds...),
					"happened":        tools.StringProperty("for note: when it was true, if that is not now -- 2023-06, 2023-06-14, or a date the person gave"),
					"kind":            tools.EnumProperty("for note and page: what the page is about, needed when the page is new", kinds...),
					"name":            tools.StringProperty("for note and page: what the page is called, when it is new or being renamed"),
					"summary":         tools.StringProperty("for page: what the page says, rewritten whole"),
					"aliases":         tools.ArrayProperty("for page: what else they call it", tools.StringProperty("an alias")),
					"pinned":          tools.BooleanProperty("for page: always in your prompt"),
					"applies_to":      tools.ArrayProperty("for note: which runs besides the conversation read it; any of "+strings.Join(audiences, ", "), tools.StringProperty("an audience")),
					"to":              tools.StringProperty("for link: the other page's path. For move: the path of the page it goes under, or with number the page the fact goes on. For merge: the page that survives"),
					"relation":        tools.EnumProperty("for link: what the first page is to the second, or with record what the page is to the record (is_contact, wrote, received, attended, organized, spoke_in, mentioned_in, paid, paid_by, receipt_for, about)", relations...),
					"record":          tools.StringProperty("for link, unlink and backlinks: one of the person's own records, written kind:id with kind one of " + strings.Join(recordKinds, ", ") + "; a passage of a recording is recording_passage:ID@START-END in milliseconds. link joins path to it, unlink takes it away, backlinks lists the pages linked to it. The ids are the ones the mail, calendar, contact, finance and recording tools give. Only a record you may read can be linked"),
					"link_status":     tools.EnumProperty("for link with record: 'proposed' by default, which reads as your guess; 'stated' only when the person asked for this link in their own words, which you must quote in quote", "proposed", "stated"),
					"quote":           tools.StringProperty("for link with record as stated, and unlink of a stated one: the person's own words asking for it, copied from their last message"),
					"transcript_run":  tools.StringProperty("for link with a recording passage: the transcript the range is counted in, when you know it"),
					"number":          tools.IntegerProperty("for note: the fact to rewrite where it stands, keeping its number, its evidence and the day it was learned, rather than adding another one. For forget: the fact's number on the page; without it the whole page goes. For move: the fact to move onto the page in to, rather than the page itself. For look: the fact whose picture to show you"),
					"limit":           tools.IntegerProperty("for search, index and history: how many"),
					"from":            tools.IntegerProperty("for get: list the page's facts in number order starting at this fact number, 60 at a time; 1 starts at the first. Without it get shows the 60 most recently used"),
					"offset":          tools.IntegerProperty("for index and history: how many lines or changes to skip, and for search: how many pages and facts of the ranking to pass over; to read on from where a listing stopped"),
					"link_offset":     tools.IntegerProperty("for get: how many of the page's links to pass over; a get with it answers with the next 40 links alone, to read on from where a get stopped listing them"),
					"owner":           tools.StringProperty("for get, index and search: the username of someone who shared pages with the person, to read what they shared, read only; search without it also searches what is shared. Every write refuses an owner other than the person"),
					"with":            tools.StringProperty("for share and preview: who to share the page with, the username of somebody the person shares a circle with, or a circle they are in by its name or id (a name that more than one circle has is refused with their ids)"),
					"is_quote_shared": tools.BooleanProperty("for share and preview: show the words each fact was read in as well; only when the person said to, since they are quoted from their mail, chat and documents"),
					"share_id":        tools.StringProperty("for unshare: the share to take back, from shares"),
					"items":           tools.ArrayProperty("for batch: several of the above, each with its own action", map[string]any{"type": "object"}),
				}, "action"),
				Guidance: "memory: what is known about the person lives on `self`; a people page about them is a duplicate to `merge` into self, never the other way. Correct a wrong fact with `note` and its number, and `move` one on the wrong page by number: both keep its evidence and the day it was learned, which forgetting and writing it again loses. A fact addressed to triage or to reply changes how mail is sorted or answered from the next message on; prefer a rule for anything rule-shaped.",
				Preview: tools.PreviewOf(func(call struct {
					Action string `json:"action"`
					Path   string `json:"path"`
					Text   string `json:"text"`
					To     string `json:"to"`
					Number int    `json:"number"`
					Record string `json:"record"`
					With   string `json:"with"`

					IsQuoteShared bool `json:"is_quote_shared"`
				}) string {
					page := tools.Named(call.Path, "the graph")
					switch call.Action {
					case "index":
						return "Look over what it knows"
					case "get":
						return "Read " + page
					case "search":
						return "Search what it knows"
					case "checkout":
						return "Read what a coding session there is shown"
					case "capture":
						return "Read a computer's new coding sessions now"
					case "look":
						if call.Number > 0 {
							return "Look at the picture behind one thing it knows about " + page
						}
						return "Look at a picture it has kept"
					case "note":
						if call.Number > 0 {
							return "Correct one thing it knows about " + page
						}
						return "Remember something about " + page
					case "page":
						return "Rewrite " + page
					case "history":
						return "Look at what has changed on " + page
					case "link":
						if call.Record != "" {
							return "Link " + page + " to one of their records"
						}
						return "Link " + page + " to " + tools.Named(call.To, "another page")
					case "unlink":
						if call.Record != "" {
							return "Unlink " + page + " from one of their records"
						}
						return "Unlink " + page + " from " + tools.Named(call.To, "another page")
					case "links":
						return "Look at the records " + page + " is linked to"
					case "backlinks":
						return "Look at the pages linked to one of their records"
					case "move":
						if call.Number > 0 {
							return "Move one thing it knows about " + page + " to " + tools.Named(call.To, "another page")
						}
						return "File " + page + " under " + tools.Named(call.To, "somewhere else")
					case "merge":
						return "Merge " + page + " into " + tools.Named(call.To, "another page")
					case "forget":
						if call.Number > 0 {
							return "Forget one thing about " + page
						}
						return "Forget " + page
					case "share":
						return shareCard(page, tools.Named(call.With, "someone"), call.IsQuoteShared)
					case "preview":
						return "Look at what sharing " + page + " would show"
					case "unshare":
						return "Take back a share of one of their pages"
					case "shares":
						return "Look at what they have shared"
					case "shared":
						return "Look at what others shared with them"
					case "batch":
						return "Change several things it knows"
					}
					return "Change what it knows"
				}),
				PreviewIn: func(ctx context.Context, arguments json.RawMessage) string {
					var call struct {
						Action string `json:"action"`
						Path   string `json:"path"`
						With   string `json:"with"`

						IsQuoteShared bool `json:"is_quote_shared"`
					}
					if err := json.Unmarshal(arguments, &call); err != nil || call.Action != "share" {
						return ""
					}
					return shareCard(tools.Named(call.Path, "the graph"), tools.GranteeWords(ctx, call.With), call.IsQuoteShared)
				},
				Run:     runMemory,
				RiskOf:  riskOfMemory,
				Overlay: recalledOverlay,
			},
		}
	})
}

// riskOfMemory judges the call, not the tool: reading changes nothing.
// Without it the whole tool counts as writing, and a run that may only
// read loses it altogether -- which is how a research run came to be
// offered memory in its allow list and never see it.
func riskOfMemory(arguments json.RawMessage) tools.Risk {
	var call memoryArguments
	if err := json.Unmarshal(arguments, &call); err != nil {
		return tools.RiskWrite
	}
	switch call.Action {
	case "index", "get", "search", "look", "checkout", "history", "links", "backlinks", "preview", "shares", "shared":
		return tools.RiskRead
	case "share":
		// Showing the person's memory to somebody else.
		return tools.RiskGranting
	case "forget":
		// Forgetting a whole page takes its facts with it.
		if call.Number <= 0 {
			return tools.RiskDestructive
		}
		return tools.RiskWrite
	case "merge":
		// A page goes, even though what was on it stays.
		return tools.RiskDestructive
	case "batch":
		risk := tools.RiskRead
		for _, item := range call.Items {
			switch item.Action {
			case "index", "get", "search", "look", "checkout", "history", "links", "backlinks", "preview", "shares", "shared":
			case "forget":
				if item.Number <= 0 {
					return tools.RiskDestructive
				}
				if risk != tools.RiskGranting {
					risk = tools.RiskWrite
				}
			case "share":
				risk = tools.RiskGranting
			default:
				if risk != tools.RiskGranting {
					risk = tools.RiskWrite
				}
			}
		}
		return risk
	}
	return tools.RiskWrite
}

type memoryItem struct {
	Action    string   `json:"action"`
	Path      string   `json:"path"`
	Text      string   `json:"text"`
	FactKind  string   `json:"fact_kind"`
	Happened  string   `json:"happened"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Summary   string   `json:"summary"`
	Aliases   []string `json:"aliases"`
	Pinned    *bool    `json:"pinned"`
	AppliesTo []string `json:"applies_to"`
	To        string   `json:"to"`
	Relation  string   `json:"relation"`
	Number    int      `json:"number"`
	// What search and index take. They live on the item, not only on the
	// call, so that a batch of searches keeps its words: for a while they
	// were on the call alone, and every search inside a batch was asked
	// "search what?".
	Query string `json:"query"`
	Depth int    `json:"depth"`
	Limit int    `json:"limit"`

	// Directory and Computer are where a checkout is, for checkout.
	Directory string `json:"directory"`
	Computer  string `json:"computer"`

	// Assistant is whose transcripts a capture reads: claude-code or
	// codex.
	Assistant string `json:"assistant"`

	// From is the fact number a get lists a page's facts from, and
	// Offset how many lines of an index, or how many pages and facts of a
	// search, to skip: how a partial answer is read on from where it
	// stopped.
	From   int `json:"from"`
	Offset int `json:"offset"`

	// LinkOffset is how many of a page's links a get passes over, and
	// with it a get answers with the links alone.
	LinkOffset int `json:"link_offset"`

	// Document is one file on its own, for look: the identifier the
	// knowledge tool answers a search and a read with.
	Document string `json:"document"`

	// Owner is whose shared pages get, index and search read; With,
	// IsQuoteShared and ShareID are for sharing the person's own: see
	// shared.go.
	Owner         string `json:"owner"`
	With          string `json:"with"`
	IsQuoteShared bool   `json:"is_quote_shared"`
	ShareID       string `json:"share_id"`

	// Record, LinkStatus, Quote and TranscriptRun are for the links
	// between a page and the person's own records: see records.go.
	Record        string `json:"record"`
	LinkStatus    string `json:"link_status"`
	Quote         string `json:"quote"`
	TranscriptRun string `json:"transcript_run"`
}

type memoryArguments struct {
	memoryItem
	Items []memoryItem `json:"items"`
}

func runMemory(ctx context.Context, call *tools.Call) (*tools.Result, error) {
	arguments, err := tools.DecodeArguments[memoryArguments](call)
	if err != nil {
		return nil, err
	}
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return nil, err
	}
	return runMemoryItem(ctx, run, call, &arguments)
}

func runMemoryItem(ctx context.Context, run tools.Run, call *tools.Call, arguments *memoryArguments) (*tools.Result, error) {
	if err := refuseWritingToAnotherOwner(run, &arguments.memoryItem); err != nil {
		return nil, err
	}
	owner, isOther := otherOwner(run, &arguments.memoryItem)
	switch arguments.Action {
	case "index":
		if isOther {
			return sharedIndexAction(ctx, run, &arguments.memoryItem, owner)
		}
		return indexAction(ctx, run, arguments)
	case "get":
		if isOther {
			return sharedGetAction(ctx, run, &arguments.memoryItem, owner)
		}
		return getAction(ctx, run, arguments)
	case "search":
		if isOther {
			return searchSharedAction(ctx, run, &arguments.memoryItem, owner)
		}
		own, err := searchAction(ctx, run, arguments)
		if err != nil {
			return nil, err
		}
		return withSharedSearch(ctx, run, &arguments.memoryItem, own), nil
	case "share":
		return shareAction(ctx, run, &arguments.memoryItem)
	case "preview":
		return previewShareAction(ctx, run, &arguments.memoryItem)
	case "unshare":
		return unshareAction(ctx, run, &arguments.memoryItem)
	case "shares":
		return sharesAction(ctx, run)
	case "shared":
		return sharedListing(ctx, run, &arguments.memoryItem, "")
	case "look":
		return lookAction(ctx, run, arguments)
	case "checkout":
		return checkoutAction(ctx, run, arguments)
	case "capture":
		return captureAction(ctx, run, arguments)
	case "note":
		return noteAction(ctx, run, arguments)
	case "page":
		return pageAction(ctx, run, arguments)
	case "history":
		return historyAction(ctx, run, arguments)
	case "link":
		if arguments.Record != "" {
			return recordLinkAction(ctx, run, arguments)
		}
		return linkAction(ctx, run, arguments)
	case "unlink":
		if arguments.Record != "" {
			return recordUnlinkAction(ctx, run, arguments)
		}
		return unlinkAction(ctx, run, arguments)
	case "links":
		return linksAction(ctx, run, arguments)
	case "backlinks":
		return backlinksAction(ctx, run, arguments)
	case "move":
		return moveAction(ctx, run, arguments)
	case "merge":
		return mergeAction(ctx, run, arguments)
	case "forget":
		return forgetAction(ctx, run, arguments)
	case "batch":
		return batchAction(ctx, run, call, arguments)
	}
	return nil, errorprefix.Errorf("memory: %q is not an action of memory", arguments.Action)
}

// ownPath is the path as the graph has it: a page under people that names
// the person themselves is "self", where what is known about them lives,
// so a model that writes people/<their name> reads and files there rather
// than making a second page about them.
func ownPath(run tools.Run, path string) string {
	path = models.NormalizePath(path)
	if !strings.HasPrefix(path, models.PathPeople+"/") {
		return path
	}
	var selfPage *models.AgentNode
	_ = run.Database().Transaction(func(tx db.Transaction) (err error) {
		selfPage, err = tx.GetAgentNode(run.Agent().ID, models.PathSelf)
		return err
	})
	if models.IsThePerson(path, run.Owner(), selfPage) {
		return models.PathSelf
	}
	return path
}

// --- reading ----------------------------------------------------------

// indexAction is the tree, as lines. Not the whole graph: a tree under a
// path, to a depth, so that a model looking for where something lives can
// walk down rather than read everything. A listing that stops before the
// end says how many more lines there are and the offset that reads on.
func indexAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	root := models.NormalizePath(arguments.Path)
	depth := arguments.Depth
	if depth <= 0 {
		depth = indexDepth
	}
	limit := arguments.Limit
	if limit <= 0 {
		limit = indexShown
	}
	offset := max(arguments.Offset, 0)
	// Read with room to spare, since the pages deeper than the depth are
	// read and passed over: what is under the root comes back by path,
	// all of it.
	readLimit := (offset + limit + 1) * 4
	var nodes []*models.AgentNode
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		nodes, err = tx.ListAgentNodesUnder(run.Agent().ID, root, readLimit)
		return err
	}); err != nil {
		return nil, err
	}
	isReadCut := len(nodes) >= readLimit
	rootDepth := 0
	if root != "" {
		rootDepth = strings.Count(root, "/") + 1
	}
	lines := make([]string, 0, min(len(nodes), limit))
	lineCount := 0
	for _, node := range nodes {
		if node.Dormant {
			continue
		}
		level := strings.Count(node.Path, "/") + 1
		if level-rootDepth > depth {
			continue
		}
		lineCount++
		if lineCount <= offset || len(lines) >= limit {
			continue
		}
		indent := strings.Repeat("  ", max(level-rootDepth-1, 0))
		lines = append(lines, indent+node.IndexLine(120))
	}
	if len(lines) == 0 {
		if offset > 0 && lineCount > 0 {
			return tools.TextResult("nothing past line %d under %s; it has %d", offset, tools.Named(root, "the graph"), lineCount), nil
		}
		return tools.TextResult("nothing under %s yet", tools.Named(root, "the graph")), nil
	}
	next := offset + len(lines)
	switch moreCount := lineCount - next; {
	case moreCount > 0 && isReadCut:
		lines = append(lines, fmt.Sprintf("\n… at least %d more; index again with offset: %d", moreCount, next))
	case moreCount > 0:
		lines = append(lines, fmt.Sprintf("\n… %d more; index again with offset: %d", moreCount, next))
	case isReadCut:
		lines = append(lines, fmt.Sprintf("\n… there may be more; index again with offset: %d", next))
	}
	return tools.WithRecordingMemoryEvidence(ctx, run, tools.TextResult("%s", strings.Join(lines, "\n")), nodes, nil, nil)
}

// getAction is one page: what it says, its facts numbered, what it is
// joined to, and what is under it.
func getAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := ownPath(run, arguments.Path)
	if path == "" {
		return nil, errorprefix.Errorf("memory: which page? give a path, like people/alice-chen")
	}
	var node *models.AgentNode
	var facts []*models.AgentFact
	var edges []*models.AgentEdge
	var children []*models.AgentNode
	var more string
	var cardLines []string
	var hasCard bool
	var recordLinkCount int
	agentId := run.Agent().ID
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if node, err = tx.GetAgentNode(agentId, path); err != nil || node == nil {
			return err
		}
		if arguments.LinkOffset == 0 {
			if cardLines, hasCard, err = linkedContactLines(tx, run, node); err != nil {
				return err
			}
			recordLinks, err := tx.ListAgentRecordLinks(agentId, node.ID)
			if err != nil {
				return err
			}
			recordLinkCount = len(recordlink.GroupPassages(recordLinks))
		}
		if arguments.LinkOffset > 0 {
			edges, err = tx.ListAgentEdges(agentId, node.ID)
			return err
		}
		every, err := tx.ListAgentFacts(agentId, node.ID, false, everyFact)
		if err != nil {
			return err
		}
		if facts, more, err = factsToGet(tx, agentId, node, every, arguments.From); err != nil {
			return err
		}
		if edges, err = tx.ListAgentEdges(agentId, node.ID); err != nil {
			return err
		}
		if children, err = tx.ListAgentNodeChildren(agentId, node.ID); err != nil {
			return err
		}
		if err := tx.TouchAgentNodes([]string{node.ID}, time.Now()); err != nil {
			return err
		}
		ids := make([]string, 0, len(facts))
		for _, fact := range facts {
			ids = append(ids, fact.ID)
		}
		return tx.TouchAgentFacts(ids, time.Now())
	}); err != nil {
		return nil, err
	}
	if node == nil {
		// Where the page does not exist, say what is near rather than
		// only "no": a model that guessed the path wrongly can then
		// guess again from the answer instead of searching.
		return notThere(ctx, run, path)
	}
	if arguments.LinkOffset > 0 {
		return tools.TextResult("%s", pageHeading(node)+renderLinks(node, edges, arguments.LinkOffset)), nil
	}
	page := renderPage(node, facts, edges, children)
	if len(cardLines) > 0 {
		page += "\n\n" + strings.Join(cardLines, "\n")
	}
	if recordLinkCount > 0 {
		page += fmt.Sprintf("\n\nlinked to %d of the person's records: links with this path lists them", recordLinkCount)
	}
	if more != "" {
		page += "\n\n" + more
	}
	result := tools.TextResult("%s", page)
	// A card is written by whoever made it, and its names and addresses
	// are read as data.
	result.Untrusted = hasCard
	return tools.WithRecordingMemoryEvidence(ctx, run, result, append([]*models.AgentNode{node}, children...), facts, nil)
}

// factsToGet is the facts a get shows of a page's live facts, which are in
// number order, and the line that says what it left out.
//
// Without from, the liveliest sixty, shown in number order: a page of two
// hundred is not read whole, and the sixty oldest were the wrong sixty.
// With from, sixty in number order from that number, which a model can
// read on from to the end. Either way a page with more says how many more
// and the call that reads them: a list that stops without a word reads as
// all the page knows.
func factsToGet(tx db.Transaction, agentId string, node *models.AgentNode, every []*models.AgentFact, from int) ([]*models.AgentFact, string, error) {
	if from > 0 {
		var facts []*models.AgentFact
		for _, fact := range every {
			if fact.Number >= from {
				facts = append(facts, fact)
			}
		}
		if len(facts) == 0 {
			if len(every) == 0 {
				return nil, "", nil
			}
			return nil, fmt.Sprintf("… no facts numbered %d or above; the last is #%d, and get again with from: 1 starts at the first", from, every[len(every)-1].Number), nil
		}
		if moreCount := len(facts) - factsShown; moreCount > 0 {
			facts = facts[:factsShown]
			next := facts[len(facts)-1].Number + 1
			return facts, fmt.Sprintf("… %d more facts after #%d; get again with from: %d", moreCount, next-1, next), nil
		}
		return facts, "", nil
	}
	if len(every) <= factsShown {
		return every, "", nil
	}
	facts, err := tx.ListAgentFactsLively(agentId, node.ID, factsShown)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(facts, func(left, right int) bool { return facts[left].Number < facts[right].Number })
	return facts, fmt.Sprintf("… %d more facts on this page are not shown: these are the %d most recently used of %d. get again with from: 1 to list every fact in number order, %d at a time", len(every)-len(facts), len(facts), len(every), factsShown), nil
}

// pageHeading is the line a page opens with: its path, name and kind,
// and what else it is called.
func pageHeading(node *models.AgentNode) string {
	var builder strings.Builder
	builder.WriteString(node.Path)
	if node.Name != "" {
		builder.WriteString(" — " + node.Name)
	}
	builder.WriteString(" (" + string(node.Kind) + ")")
	if len(node.Aliases) > 0 {
		builder.WriteString("\nalso called: " + strings.Join(node.Aliases, ", "))
	}
	return builder.String()
}

// renderPage is a page as the model reads it.
func renderPage(node *models.AgentNode, facts []*models.AgentFact, edges []*models.AgentEdge, children []*models.AgentNode) string {
	var builder strings.Builder
	builder.WriteString(pageHeading(node))
	if summary := strings.TrimSpace(node.Summary); summary != "" {
		builder.WriteString("\n\n" + summary)
	}
	// The overview under the opening: how the thing works, as the night
	// last wrote it from this page and the pages under and beside it.
	// Dated, because it is a summary of the facts below as they were
	// then, and the facts are what to trust where the two disagree.
	if overview := strings.TrimSpace(node.Overview); overview != "" {
		heading := "Overview"
		if node.OverviewWrittenAt != nil {
			heading += ", written " + node.OverviewWrittenAt.Format("2 January 2006")
		}
		builder.WriteString("\n\n" + heading + ":\n\n" + overview)
	}
	// The night's reflections apart from the facts, each with what it
	// cites: an observation over the pages this one groups is the night's
	// own reasoning, and read among the facts it looked like something
	// somebody had said.
	var reflections, stated []*models.AgentFact
	for _, fact := range facts {
		if fact.Kind == models.FactReflection {
			reflections = append(reflections, fact)
		} else {
			stated = append(stated, fact)
		}
	}
	if len(reflections) > 0 {
		builder.WriteString("\n\nReflections, the night's own observations, each citing what it rests on:\n")
		for _, fact := range reflections {
			builder.WriteString("\n#" + strconv.Itoa(fact.Number) + " " + strings.TrimSpace(fact.Text))
			if reflectionKind := fact.ReflectionKind(); reflectionKind != "" {
				builder.WriteString(" [" + reflectionKind + "]")
			}
			if citations := fact.Citations(); len(citations) > 0 {
				builder.WriteString(" (citing " + strings.Join(citations, ", ") + ")")
			}
		}
	}
	facts = stated
	if len(facts) > 0 {
		builder.WriteString("\n")
		for _, fact := range facts {
			builder.WriteString("\n#" + strconv.Itoa(fact.Number) + " " + fact.Line())
			if fact.Kind != models.FactPlain {
				builder.WriteString(" [" + string(fact.Kind) + "]")
			}
			if source := evidenceLine(fact); source != "" {
				builder.WriteString("  " + source)
			}
		}
	}
	builder.WriteString(renderLinks(node, edges, 0))
	if len(children) > 0 {
		builder.WriteString("\n\nunder it: ")
		paths := make([]string, 0, min(len(children), childrenShown))
		for _, child := range children[:min(len(children), childrenShown)] {
			paths = append(paths, models.LastSegment(child.Path))
		}
		builder.WriteString(strings.Join(paths, ", "))
		// The rest named by count, with the call that lists them.
		if moreCount := len(children) - childrenShown; moreCount > 0 {
			fmt.Fprintf(&builder, " … and %d more: index with path %s and depth 1 lists them", moreCount, node.Path)
		}
	}
	return builder.String()
}

// renderLinks is linksShown of a page's links from offset, each on a line
// of its own, and the line that says how many more there are and the get
// that reads them. A link that files the page under another is left out:
// the path already says it.
func renderLinks(node *models.AgentNode, edges []*models.AgentEdge, offset int) string {
	links := make([]*models.AgentEdge, 0, len(edges))
	for _, edge := range edges {
		if edge.Relation != models.EdgePartOf {
			links = append(links, edge)
		}
	}
	// The order the API pages them in as well, so a get read on from an
	// offset neither repeats a link nor skips one.
	models.SortAgentEdgesFrom(node.Path, links)
	if len(links) == 0 {
		return ""
	}
	if offset >= len(links) {
		return fmt.Sprintf("\n\n… no links past the first %d; the page has %d, and a get without link_offset starts at the first", offset, len(links))
	}
	var builder strings.Builder
	builder.WriteString("\n")
	if offset > 0 {
		fmt.Fprintf(&builder, "\nlinks %d to %d of %d:", offset+1, min(offset+linksShown, len(links)), len(links))
	}
	for _, edge := range links[offset:min(offset+linksShown, len(links))] {
		// "perhaps" in front and whose guess it was at the end. A link
		// the nightly walk invented is a hypothesis, and read as a bare
		// relation it was repeated to the person as fact.
		relation := string(edge.Relation)
		guess := ""
		if edge.Proposed() {
			relation = "perhaps " + relation
			guess = " (the agent's guess)"
		}
		if edge.FromPath == node.Path {
			builder.WriteString("\n→ " + relation + " " + edge.ToPath + guess)
		} else {
			builder.WriteString("\n← " + edge.FromPath + " " + relation + " this" + guess)
		}
	}
	if next := offset + linksShown; next < len(links) {
		fmt.Fprintf(&builder, "\n… %d more links; get again with link_offset: %d", len(links)-next, next)
	}
	return builder.String()
}

// evidenceLine says where a fact came from, briefly.
func evidenceLine(fact *models.AgentFact) string {
	if len(fact.Evidence) == 0 {
		return ""
	}
	kinds := make([]string, 0, 3)
	seen := map[models.EvidenceKind]bool{}
	for _, evidence := range fact.Evidence {
		if seen[evidence.Kind] || len(kinds) >= 3 {
			continue
		}
		seen[evidence.Kind] = true
		kinds = append(kinds, string(evidence.Kind))
	}
	return "(from " + strings.Join(kinds, ", ") + ")"
}

// notThere answers a get for a page that is not there with whatever is
// nearest by name, so a wrong guess costs one call rather than two.
func notThere(ctx context.Context, run tools.Run, path string) (*tools.Result, error) {
	words := strings.ReplaceAll(models.LastSegment(path), "-", " ")
	var nodes []*models.AgentNode
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		found, _, err := tx.SearchAgentGraph(run.Agent().ID, words, 8)
		nodes = found
		return err
	}); err != nil {
		return nil, err
	}
	answer := "there is no page at " + path
	if len(nodes) > 0 {
		paths := make([]string, 0, len(nodes))
		for _, node := range nodes {
			paths = append(paths, node.Path)
		}
		answer += ". Nearest by name: " + strings.Join(paths, ", ")
	} else {
		answer += ", and nothing like it. Use search, or note something on it to make it."
	}
	return tools.TextResult("%s", answer), nil
}

// searchAction finds pages and facts by words, and by meaning where the
// deployment can say what a page means. Pages and facts are two lists, and
// an offset reads both of them on from the same place.
func searchAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	query := strings.TrimSpace(arguments.Query)
	if query == "" {
		query = strings.TrimSpace(arguments.Text)
	}
	if query == "" {
		return nil, errorprefix.Errorf("memory: search what? give some words")
	}
	limit := arguments.Limit
	if limit <= 0 {
		limit = searchLimit
	}
	offset := max(arguments.Offset, 0)
	ranked, err := rankGraph(ctx, run, query, offset+limit*2)
	if err != nil {
		return nil, err
	}
	nodes := pageOf(ranked.nodes, offset, limit)
	facts := pageOf(ranked.facts, offset, limit)
	if len(nodes) == 0 && len(facts) == 0 {
		if offset > 0 && (len(ranked.nodes) > 0 || len(ranked.facts) > 0) {
			return tools.TextResult("nothing past the first %d; it found %d pages and %d facts, and search again with offset: 0 starts at the first",
				offset, len(ranked.nodes), len(ranked.facts)), nil
		}
		return tools.TextResult("nothing about that"), nil
	}

	paths, err := pathsOf(ctx, run, facts)
	if err != nil {
		return nil, err
	}
	var builder strings.Builder
	for _, node := range nodes {
		builder.WriteString(node.IndexLine(160) + "\n")
	}
	for _, fact := range facts {
		builder.WriteString(fact.Reference(paths[fact.NodeID]) + " " + fact.Line() + "\n")
	}
	end := offset + max(len(nodes), len(facts))
	moreNodeCount := max(len(ranked.nodes)-offset-len(nodes), 0)
	moreFactCount := max(len(ranked.facts)-offset-len(facts), 0)
	if more := searchMore(moreNodeCount, !ranked.isNodesComplete, moreFactCount, !ranked.isFactsComplete, end, arguments.Limit); more != "" {
		builder.WriteString("\n" + more + "\n")
	}
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		nodeIds := make([]string, 0, len(nodes))
		for _, node := range nodes {
			nodeIds = append(nodeIds, node.ID)
		}
		factIds := make([]string, 0, len(facts))
		for _, fact := range facts {
			factIds = append(factIds, fact.ID)
		}
		if err := tx.TouchAgentNodes(nodeIds, time.Now()); err != nil {
			return err
		}
		return tx.TouchAgentFacts(factIds, time.Now())
	}); err != nil {
		return nil, err
	}
	return tools.WithRecordingMemoryEvidence(ctx, run, tools.TextResult("%s", strings.TrimRight(builder.String(), "\n")), nodes, facts, nil)
}

// rankedGraph is what a search of the graph found, best first, and
// whether each list is all the search can find.
type rankedGraph struct {
	nodes           []*models.AgentNode
	facts           []*models.AgentFact
	isNodesComplete bool
	isFactsComplete bool
}

// rankGraph is the ranking a search pages through: the pages and the facts
// from the top to at least wanted of each, or to the last of them.
//
// It goes in rounds. The first reads searchLimit rows by meaning and
// searchLimit plus searchCounted by words, the meaning's in front: a
// person asking about "the boat" means the page that says "Marigold", and
// no word of theirs appears in it. Each round after reads twice as many
// and adds what the rounds before did not have, behind them. Every round
// reads lists of a fixed depth whichever page is asked for, so the second
// page of a search carries on from exactly where the first stopped; lists
// as deep as the page would put a deeper meaning list in front of words
// the first page already showed.
func rankGraph(ctx context.Context, run tools.Run, query string, wanted int) (*rankedGraph, error) {
	agentId := run.Agent().ID
	searcher, isMeaningful := run.(tools.GraphSearching)
	ranked := &rankedGraph{}
	seenNodes := map[string]bool{}
	seenFacts := map[string]bool{}
	for round := 0; ; round++ {
		meaningDepth := searchLimit << round
		wordsDepth := (searchLimit + searchCounted) << round
		var nodes []*models.AgentNode
		var facts []*models.AgentFact
		if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
			nodes, facts, err = tx.SearchAgentGraph(agentId, query, wordsDepth)
			return err
		}); err != nil {
			return nil, err
		}
		// A list shorter than was asked for is all there is. For the
		// meaning that includes what the similarity floor left out, which
		// no deeper read would bring back either, so it is not counted as
		// more.
		isNodesComplete := len(nodes) < wordsDepth
		isFactsComplete := len(facts) < wordsDepth
		if isMeaningful {
			nearNodes, nearFacts := searcher.SearchGraphByMeaning(ctx, query, meaningDepth)
			isNodesComplete = isNodesComplete && len(nearNodes) < meaningDepth
			isFactsComplete = isFactsComplete && len(nearFacts) < meaningDepth
			nodes = mergeNodes(nearNodes, nodes, len(nearNodes)+len(nodes))
			facts = mergeFacts(nearFacts, facts, len(nearFacts)+len(facts))
		}
		for _, node := range nodes {
			if !seenNodes[node.ID] {
				seenNodes[node.ID] = true
				ranked.nodes = append(ranked.nodes, node)
			}
		}
		for _, fact := range facts {
			if !seenFacts[fact.ID] {
				seenFacts[fact.ID] = true
				ranked.facts = append(ranked.facts, fact)
			}
		}
		// Each list is read until it is long enough or there is no more
		// of it; one that ran out first is not read to the end of the
		// other.
		if (isNodesComplete || len(ranked.nodes) >= wanted) && (isFactsComplete || len(ranked.facts) >= wanted) {
			ranked.isNodesComplete = isNodesComplete
			ranked.isFactsComplete = isFactsComplete
			return ranked, nil
		}
	}
}

// pageOf is the rows of one page: limit of them from the offset.
func pageOf[Row any](rows []Row, offset, limit int) []Row {
	if offset >= len(rows) {
		return nil
	}
	return rows[offset:min(offset+limit, len(rows))]
}

// searchMore is the line a search ends with when it found more than it
// shows: how many more pages and facts, "at least" where the search
// stopped counting that list, and the offset that reads the next page.
func searchMore(moreNodeCount int, isNodeCountCut bool, moreFactCount int, isFactCountCut bool, next, limit int) string {
	if moreNodeCount <= 0 && moreFactCount <= 0 {
		return ""
	}
	nodesMore := fmt.Sprintf("%d more pages", moreNodeCount)
	if isNodeCountCut {
		nodesMore = "at least " + nodesMore
	}
	factsMore := fmt.Sprintf("%d more facts", moreFactCount)
	if isFactCountCut {
		factsMore = "at least " + factsMore
	}
	more := nodesMore + " and " + factsMore + " match"
	call := "search again with offset: " + strconv.Itoa(next)
	if limit > 0 && limit != searchLimit {
		call += " and limit: " + strconv.Itoa(limit)
	}
	return "… " + more + "; " + call
}

// pathsOf is the path of every page these facts sit on.
func pathsOf(ctx context.Context, run tools.Run, facts []*models.AgentFact) (map[string]string, error) {
	if len(facts) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(facts))
	for _, fact := range facts {
		ids = append(ids, fact.NodeID)
	}
	var nodes []*models.AgentNode
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		nodes, err = tx.GetAgentNodes(run.Agent().ID, ids)
		return err
	}); err != nil {
		return nil, err
	}
	paths := make(map[string]string, len(nodes))
	for _, node := range nodes {
		paths[node.ID] = node.Path
	}
	return paths, nil
}

func mergeNodes(first, second []*models.AgentNode, limit int) []*models.AgentNode {
	seen := map[string]bool{}
	merged := make([]*models.AgentNode, 0, limit)
	for _, list := range [][]*models.AgentNode{first, second} {
		for _, node := range list {
			if seen[node.ID] || len(merged) >= limit {
				continue
			}
			seen[node.ID] = true
			merged = append(merged, node)
		}
	}
	return merged
}

func mergeFacts(first, second []*models.AgentFact, limit int) []*models.AgentFact {
	seen := map[string]bool{}
	merged := make([]*models.AgentFact, 0, limit)
	for _, list := range [][]*models.AgentFact{first, second} {
		for _, fact := range list {
			if seen[fact.ID] || len(merged) >= limit {
				continue
			}
			seen[fact.ID] = true
			merged = append(merged, fact)
		}
	}
	return merged
}

// historyAction is what has happened to a page, newest first.
//
// A page a nightly run wrote and a page the person wrote themselves read
// exactly alike until somebody asks this: it is the only place the graph
// says where a sentence came from, and it is what the agent needs when
// the person says "I never said that" or asks why a page changed.
func historyAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := ownPath(run, arguments.Path)
	if path == "" {
		return nil, errorprefix.Errorf("memory: which page? give a path, like people/alice-chen")
	}
	limit := arguments.Limit
	if limit <= 0 {
		limit = historyShown
	}
	offset := max(arguments.Offset, 0)
	agentId := run.Agent().ID
	var node *models.AgentNode
	var revisions []*models.AgentRevision
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if node, err = tx.GetAgentNode(agentId, path); err != nil || node == nil {
			return err
		}
		// One past the page, to know whether there is more.
		revisions, err = tx.ListAgentRevisions(agentId, node.ID, offset+limit+1)
		return err
	}); err != nil {
		return nil, err
	}
	if node == nil {
		return notThere(ctx, run, path)
	}
	hasMore := len(revisions) > offset+limit
	revisions = revisions[min(offset, len(revisions)):min(offset+limit, len(revisions))]
	if len(revisions) == 0 {
		if offset > 0 {
			return tools.TextResult("%s has no changes after the first %d", node.Path, offset), nil
		}
		return tools.TextResult("nothing has happened to %s yet", node.Path), nil
	}
	location := tools.Location(run.Owner())
	var builder strings.Builder
	for _, revision := range revisions {
		builder.WriteString("#" + strconv.Itoa(revision.Revision) + " " +
			revision.CreatedAt.In(location).Format("2 Jan 2006 15:04") + " — " + revision.Describe() + "\n")
		// The words either side, where words moved. A summary rewritten
		// overnight is the change somebody most often wants back, and a
		// history that only says "rewrote what this page says" cannot
		// give it to them.
		if was := revision.TextBefore(); was != "" {
			builder.WriteString("  was: " + tools.FirstWords(was, 25) + "\n")
		}
		if now := revision.TextAfter(); now != "" {
			builder.WriteString("  now: " + tools.FirstWords(now, 25) + "\n")
		}
	}
	if hasMore {
		fmt.Fprintf(&builder, "… there are earlier changes; history again with offset: %d\n", offset+len(revisions))
	}
	return tools.WithRecordingRevisionEvidence(ctx, run, tools.TextResult("%s", strings.TrimRight(builder.String(), "\n")), node, revisions)
}

// --- writing ----------------------------------------------------------

// noteAction puts a fact on a page, making the page if it is missing, or
// with a number rewrites the fact that is already there.
func noteAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := ownPath(run, arguments.Path)
	text := strings.TrimSpace(arguments.Text)
	if text == "" {
		return nil, errorprefix.Errorf("memory: note what? give the fact as text")
	}
	// Shared knowledge is read where it lives: a note that only repeats
	// what a page somebody else shared said is the copy that goes stale.
	if shared, ok := run.(tools.SharedMemory); ok && shared.RestsOnSharedPages(ctx, text) {
		return nil, errorprefix.Errorf("memory: %s", tools.SharedPageRefusal)
	}
	if arguments.Number > 0 {
		return editFactAction(ctx, run, arguments, path, text)
	}
	if path == "" {
		// A fact with nowhere to go goes in notes rather than being
		// refused: a refusal here is answered with the same call again,
		// and the nightly run files it properly.
		path = models.JoinPath(models.PathNotes, tools.FirstWords(text, 5))
	}
	kind := models.AgentFactKind(strings.ToLower(strings.TrimSpace(arguments.FactKind)))
	if kind == "" {
		kind = models.FactPlain
	}
	if !models.IsAgentFactKind(kind) || kind.FromItsOwnReasoning() {
		return nil, errorprefix.Errorf("memory: %q is not a kind of fact; use one of %s", arguments.FactKind, joinKinds())
	}
	happened, happenedPrecision, err := whenItWasTrue(run, arguments.Happened)
	if err != nil {
		return nil, err
	}

	preparedPage := preparePage(ctx, run, path,
		models.AgentNodeKind(strings.ToLower(strings.TrimSpace(arguments.Kind))),
		strings.TrimSpace(arguments.Name))
	agentId := run.Agent().ID
	var node *models.AgentNode
	var fact *models.AgentFact
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		if err := tx.EnsureAgentRoots(agentId); err != nil {
			return err
		}
		existing, err := preparedPage(tx)
		if err != nil {
			return err
		}
		if existing == nil {
			return errorprefix.Errorf("memory: there is nowhere to put that")
		}
		node = existing
		fact, err = tx.AddAgentFact(&models.AgentFact{
			AgentID: agentId, NodeID: node.ID, Kind: kind, Text: text,
			HappenedAt: happened, HappenedPrecision: happenedPrecision, Confidence: 1,
			Evidence:  []models.Evidence{conversationEvidence(run, text)},
			Audiences: factAudiences(arguments.AppliesTo),
		})
		return err
	}); err != nil {
		return nil, err
	}

	return factWritten(ctx, run, node, fact, "remembered: "+tools.FirstWords(text, 8)), nil
}

// editFactAction rewrites one fact where it stands.
//
// The alternative, and what a model did while this was missing, is to
// forget the sentence and write it again. That gives it a new number,
// throws away the words it came from and the day it was learned, and
// leaves whatever cited the old number pointing at nothing. Correcting it
// in place keeps all three, and the page's history carries what it used
// to say, so the correction can be read and undone.
//
// The page is not made on the way and the fact is not invented: a number
// for a fact that is not there is a typo, and answering it by writing a
// new fact would file the correction of one sentence as a second one.
func editFactAction(ctx context.Context, run tools.Run, arguments *memoryArguments, path, text string) (*tools.Result, error) {
	if path == "" {
		return nil, errorprefix.Errorf("memory: which fact? give the page's path as well as the number")
	}
	// The kind and the date change only where the call gives them. A
	// correction is nearly always to the words alone, and reading a
	// missing kind as "fact" and a missing date as "now" would turn a
	// decision made in June into an undated fact every time a word in
	// it was fixed.
	kind := models.AgentFactKind(strings.ToLower(strings.TrimSpace(arguments.FactKind)))
	if kind != "" && (!models.IsAgentFactKind(kind) || kind.FromItsOwnReasoning()) {
		return nil, errorprefix.Errorf("memory: %q is not a kind of fact; use one of %s", arguments.FactKind, joinKinds())
	}
	var happened *time.Time
	var happenedPrecision string
	if strings.TrimSpace(arguments.Happened) != "" {
		var err error
		if happened, happenedPrecision, err = whenItWasTrue(run, arguments.Happened); err != nil {
			return nil, err
		}
	}

	agentId := run.Agent().ID
	var node *models.AgentNode
	var fact *models.AgentFact
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		found, err := tx.GetAgentNode(agentId, path)
		if err != nil {
			return err
		}
		if found == nil {
			return errorprefix.Errorf("memory: there is no page at %s", path)
		}
		node = found
		existing, err := tx.GetAgentFact(agentId, node.ID, arguments.Number)
		if err != nil {
			return err
		}
		if existing == nil {
			return errorprefix.Errorf("memory: there is no %s", path+"#"+strconv.Itoa(arguments.Number))
		}
		fact, err = tx.UpdateAgentFact(agentId, existing.ID, func(fact *models.AgentFact) error {
			fact.Text = text
			if kind != "" {
				fact.Kind = kind
			}
			if happened != nil {
				fact.HappenedAt, fact.HappenedPrecision = happened, happenedPrecision
			}
			// Only where this call said who reads it. Audiences are set
			// once and hardly ever repeated, and a correction that
			// quietly took a fact out of triage would change how mail is
			// sorted from the next message on without anybody asking.
			if len(arguments.AppliesTo) > 0 {
				fact.Audiences = factAudiences(arguments.AppliesTo)
			}
			// Corrected, so it is no longer a guess, and what it was
			// learned from stays: the correction joins the evidence
			// rather than replacing it, so the page still says where the
			// sentence came from originally.
			fact.Inferred = false
			fact.Confidence = 1
			fact.Evidence = models.MergeEvidence(fact.Evidence, []models.Evidence{conversationEvidence(run, text)})
			return nil
		})
		return err
	}); err != nil {
		return nil, err
	}
	return factWritten(ctx, run, node, fact, "corrected "+fact.Reference(node.Path)), nil
}

// factWritten is the answer to a fact written or rewritten: the fact as
// it now reads, and whatever on the same page it turns out to repeat.
func factWritten(ctx context.Context, run tools.Run, node *models.AgentNode, fact *models.AgentFact, note string) *tools.Result {
	answer := fact.Reference(node.Path) + " " + fact.Line()
	// What it means is worked out as it is written, which is how the same
	// thing written twice is caught. The prompt asks the model to read the
	// page first; this is for the times it does not. It is also what gives
	// an edited fact its vector back, since changing the words throws the
	// old one away.
	if twins := noteMeaning(ctx, run, fact); len(twins) > 0 {
		// An imperative naming both, not a hedge: a warning that
		// something "may be" a duplicate was read and ignored, and the
		// same fact was kept twice.
		answer += "\n\nThis says what " + twins[0].Reference(node.Path) + " already says: \"" +
			twins[0].Line() + "\". Put whatever is new into that one and forget " +
			fact.Reference(node.Path) + ". Do it now, in this turn."
	}
	result := tools.TextResult("%s", answer)
	result.Note = note
	return result
}

// whenItWasTrue reads the date the model gave, in the person's zone.
// Empty means now, which the store leaves unset.
func whenItWasTrue(run tools.Run, said string) (*time.Time, string, error) {
	said = strings.TrimSpace(said)
	if said == "" {
		return nil, "", nil
	}
	// A month or a year on its own -- "2023-06", which is how a model says
	// when something was true -- is not a time the general parser takes,
	// and it is the commonest thing written here. Each keeps how precisely
	// it was said, or it reads back as the first day of it.
	for _, layout := range []struct{ format, happenedPrecision string }{
		{"2006-01", models.HappenedMonth}, {"2006", models.HappenedYear},
	} {
		if when, err := time.ParseInLocation(layout.format, said, tools.Location(run.Owner())); err == nil {
			return &when, layout.happenedPrecision, nil
		}
	}
	when, err := tools.ParseTime(said, tools.Location(run.Owner()), time.Now())
	if err != nil {
		return nil, "", errorprefix.Errorf("memory: %q is not a date I can read: %w", said, err)
	}
	return &when, models.HappenedDay, nil
}

// conversationEvidence is where a fact the model wrote came from.
func conversationEvidence(run tools.Run, text string) models.Evidence {
	evidence := models.Evidence{Kind: models.EvidenceConversation, Quote: tools.FirstWords(text, 20)}
	if conversation := run.Conversation(); conversation != nil {
		evidence.ID = conversation.ID
	}
	return evidence
}

// kindFromPath guesses what a page is about from where it was filed,
// which is right often enough to be worth not asking.
func kindFromPath(path string) models.AgentNodeKind {
	switch strings.Split(path, "/")[0] {
	case models.PathPeople:
		return models.NodePerson
	case models.PathProjects:
		return models.NodeProject
	case models.PathPlaces:
		return models.NodePlace
	case models.PathThings:
		return models.NodeThing
	case models.PathTopics:
		return models.NodeTopic
	case models.PathTime:
		return models.NodePeriod
	case models.PathSelf:
		return models.NodeSelf
	}
	return models.NodeTopic
}

// titleFromSlug is a path segment as a name: dashes back to spaces, first
// letter up. A page the model made without naming still reads as
// something rather than as a slug.
func titleFromSlug(slug string) string {
	words := strings.Split(strings.ReplaceAll(slug, "-", " "), " ")
	for index, word := range words {
		if word == "" {
			continue
		}
		runes := []rune(word)
		words[index] = strings.ToUpper(string(runes[0])) + string(runes[1:])
	}
	return strings.Join(words, " ")
}

func joinKinds() string {
	names := make([]string, 0, len(models.AgentFactKindsFiled))
	for _, kind := range models.AgentFactKindsFiled {
		names = append(names, string(kind))
	}
	return strings.Join(names, ", ")
}

// pageAction rewrites what a page says.
func pageAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := ownPath(run, arguments.Path)
	if path == "" {
		return nil, errorprefix.Errorf("memory: which page? give a path")
	}
	agentId := run.Agent().ID
	var node *models.AgentNode
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		if err := tx.EnsureAgentRoots(agentId); err != nil {
			return err
		}
		existing, err := tx.GetAgentNode(agentId, path)
		if err != nil {
			return err
		}
		written := &models.AgentNode{AgentID: agentId, Path: path}
		if existing != nil {
			written = existing
		} else {
			written.Kind = kindFromPath(path)
			written.Name = titleFromSlug(models.LastSegment(path))
		}
		if kind := models.AgentNodeKind(strings.ToLower(strings.TrimSpace(arguments.Kind))); kind != "" && models.IsAgentNodeKind(kind) {
			written.Kind = kind
		}
		if name := strings.TrimSpace(arguments.Name); name != "" {
			written.Name = name
		}
		if arguments.Summary != "" {
			written.Summary = strings.TrimSpace(arguments.Summary)
		}
		if arguments.Aliases != nil {
			written.Aliases = arguments.Aliases
		}
		if arguments.Pinned != nil {
			written.Pinned = *arguments.Pinned
		}
		node, err = tx.PutAgentNode(written)
		return err
	}); err != nil {
		return nil, err
	}
	noteNodeMeaning(ctx, run, node)
	result := tools.TextResult("%s", node.Path+" — "+node.Name+"\n"+node.Summary)
	result.Note = "wrote the page " + node.Path
	return result, nil
}

// linkAction joins two pages.
func linkAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	from := ownPath(run, arguments.Path)
	to := ownPath(run, arguments.To)
	if from == "" || to == "" {
		return nil, errorprefix.Errorf("memory: link what to what? give path and to")
	}
	relation := models.AgentEdgeRelation(strings.ToLower(strings.TrimSpace(arguments.Relation)))
	if relation == "" {
		relation = models.EdgeRelatedTo
	}
	if !models.IsAgentEdgeRelation(relation) {
		names := make([]string, 0, len(models.AgentEdgeRelations))
		for _, known := range models.AgentEdgeRelations {
			names = append(names, string(known))
		}
		return nil, errorprefix.Errorf("memory: %q is not a relation; use one of %s", arguments.Relation, strings.Join(names, ", "))
	}
	agentId := run.Agent().ID
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		fromNode, err := tx.GetAgentNode(agentId, from)
		if err != nil {
			return err
		}
		if fromNode == nil {
			return errorprefix.Errorf("memory: there is no page at %s", from)
		}
		toNode, err := tx.GetAgentNode(agentId, to)
		if err != nil {
			return err
		}
		if toNode == nil {
			return errorprefix.Errorf("memory: there is no page at %s", to)
		}
		return tx.PutAgentEdge(&models.AgentEdge{
			AgentID: agentId, FromID: fromNode.ID, ToID: toNode.ID, Relation: relation,
			Evidence: []models.Evidence{conversationEvidence(run, from+" "+string(relation)+" "+to)},
		})
	}); err != nil {
		return nil, err
	}
	result := tools.TextResult("%s", from+" "+string(relation)+" "+to)
	result.Note = "linked " + from + " to " + to
	return result, nil
}

// unlinkAction takes a join away: the person said two pages are not
// what the notes say they are to each other.
func unlinkAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	from := models.NormalizePath(arguments.Path)
	to := models.NormalizePath(arguments.To)
	if from == "" || to == "" {
		return nil, errorprefix.Errorf("memory: unlink what from what? give path and to")
	}
	relation := models.AgentEdgeRelation(strings.ToLower(strings.TrimSpace(arguments.Relation)))
	if relation == "" {
		relation = models.EdgeRelatedTo
	}
	agentId := run.Agent().ID
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		fromNode, err := tx.GetAgentNode(agentId, from)
		if err != nil {
			return err
		}
		if fromNode == nil {
			return errorprefix.Errorf("memory: there is no page at %s", from)
		}
		toNode, err := tx.GetAgentNode(agentId, to)
		if err != nil {
			return err
		}
		if toNode == nil {
			return errorprefix.Errorf("memory: there is no page at %s", to)
		}
		return tx.DeleteAgentEdge(agentId, fromNode.ID, toNode.ID, relation)
	}); err != nil {
		return nil, err
	}
	result := tools.TextResult("%s and %s are no longer joined by %s", from, to, relation)
	result.Note = "unlinked " + from + " from " + to
	return result, nil
}

// mergeAction folds one page into another: two pages for one thing is
// the graph's commonest wrong shape, and the person notices it first.
func mergeAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := models.NormalizePath(arguments.Path)
	into := models.NormalizePath(arguments.To)
	if path == "" || into == "" {
		return nil, errorprefix.Errorf("memory: merge what into what? give path and to")
	}
	for _, root := range models.AgentRoots {
		if root.Path == path {
			return nil, errorprefix.Errorf("memory: %s is one of the places things are filed, and cannot be merged away", path)
		}
	}
	var survivor *models.AgentNode
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		survivor, err = tx.MergeAgentNodes(run.Agent().ID, path, into)
		return err
	}); err != nil {
		return nil, err
	}
	result := tools.TextResult("%s is now part of %s", path, survivor.Path)
	result.Note = "merged " + path + " into " + survivor.Path
	return result, nil
}

// moveAction files a page somewhere else, or one fact onto another page.
func moveAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := models.NormalizePath(arguments.Path)
	under := models.NormalizePath(arguments.To)
	if path == "" {
		return nil, errorprefix.Errorf("memory: move what? give a path")
	}
	if arguments.Number > 0 {
		return moveFactAction(ctx, run, path, under, arguments.Number)
	}
	var moved *models.AgentNode
	var sharedBefore, sharedAfter string
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) (err error) {
		if sharedBefore, err = sharedWithText(tx, run.Owner().ID, path); err != nil {
			return err
		}
		if moved, err = tx.MoveAgentNode(run.Agent().ID, path, under); err != nil {
			return err
		}
		sharedAfter, err = sharedWithText(tx, run.Owner().ID, moved.Path)
		return err
	}); err != nil {
		return nil, err
	}
	answer := path + " is now " + moved.Path
	// A share is a path: it moves with the page, and a page moved into or out
	// of a shared subtree is shared or not with it. Say which, since the
	// person did not ask about sharing.
	switch {
	case sharedAfter != "" && sharedAfter != sharedBefore:
		answer += ", and it is now shared with " + sharedAfter + ", read only"
	case sharedAfter == "" && sharedBefore != "":
		answer += ", and it is no longer shared with " + sharedBefore
	}
	result := tools.TextResult("%s", answer)
	result.Note = "filed " + path + " under " + tools.Named(under, "the top")
	return result, nil
}

// moveFactAction puts one fact on another page.
//
// Without it the only way to correct a sentence filed under the wrong
// name is to forget it and write it again, which loses the words it came
// from and the day it was learned. The page it lands on is not made on
// the way: a mistyped path would otherwise hide the sentence on a page
// nobody reads.
func moveFactAction(ctx context.Context, run tools.Run, path, to string, number int) (*tools.Result, error) {
	if to == "" {
		return nil, errorprefix.Errorf("memory: move the fact to which page? give to")
	}
	agentId := run.Agent().ID
	var answer string
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		node, err := tx.GetAgentNode(agentId, path)
		if err != nil {
			return err
		}
		if node == nil {
			return errorprefix.Errorf("memory: there is no page at %s", path)
		}
		fact, err := tx.GetAgentFact(agentId, node.ID, number)
		if err != nil {
			return err
		}
		if fact == nil {
			return errorprefix.Errorf("memory: there is no %s", path+"#"+strconv.Itoa(number))
		}
		destination, err := tx.GetAgentNode(agentId, to)
		if err != nil {
			return err
		}
		if destination == nil {
			return errorprefix.Errorf("memory: there is no page at %s", to)
		}
		moved, err := tx.MoveAgentFact(agentId, fact.ID, destination.ID)
		if err != nil {
			return err
		}
		answer = path + "#" + strconv.Itoa(number) + " is now " + moved.Reference(to)
		return nil
	}); err != nil {
		return nil, err
	}
	result := tools.TextResult("%s", answer)
	result.Note = answer
	return result, nil
}

// forgetAction removes a fact, or a whole page.
func forgetAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	path := models.NormalizePath(arguments.Path)
	if path == "" {
		return nil, errorprefix.Errorf("memory: forget what? give a path, and a number for one fact")
	}
	agentId := run.Agent().ID
	var answer string
	if err := run.Database().TransactionContext(ctx, func(tx db.Transaction) error {
		node, err := tx.GetAgentNode(agentId, path)
		if err != nil {
			return err
		}
		if node == nil {
			return errorprefix.Errorf("memory: there is no page at %s", path)
		}
		if arguments.Number > 0 {
			fact, err := tx.GetAgentFact(agentId, node.ID, arguments.Number)
			if err != nil {
				return err
			}
			if fact == nil {
				return errorprefix.Errorf("memory: there is no %s", path+"#"+strconv.Itoa(arguments.Number))
			}
			// Kept as struck, as a fact struck on the dashboard is, or the
			// next filing of the same conversation writes it back.
			if _, err := tx.CreateAgentFeedback(&models.AgentFeedback{AgentID: agentId, Kind: models.FeedbackUnlearned, Said: fact.Text}); err != nil {
				return err
			}
			if err := tx.DeleteAgentFact(agentId, fact.ID); err != nil {
				return err
			}
			answer = "forgot " + fact.Reference(path)
			return nil
		}
		removed, err := tx.DeleteAgentNode(agentId, path)
		if err != nil {
			return err
		}
		answer = fmt.Sprintf("forgot %s and %d page(s) under it", path, removed-1)
		return nil
	}); err != nil {
		return nil, err
	}
	result := tools.TextResult("%s", answer)
	result.Note = answer
	return result, nil
}

// batchAction runs several of the above. Each answers for itself, so one bad
// path does not lose the rest.
func batchAction(ctx context.Context, run tools.Run, call *tools.Call, arguments *memoryArguments) (*tools.Result, error) {
	lines := make([]string, 0, len(arguments.Items))
	hasRecordingEvidence, isUntrusted := false, false
	for _, item := range arguments.Items {
		inner := &memoryArguments{memoryItem: item}
		result, err := runMemoryItem(ctx, run, call, inner)
		if result != nil {
			hasRecordingEvidence = hasRecordingEvidence || result.HasRecordingEvidence
			isUntrusted = isUntrusted || result.Untrusted
		}
		if err != nil {
			lines = append(lines, item.Action+" "+item.Path+": "+errorprefix.ForPerson(err))
			continue
		}
		lines = append(lines, result.Content)
	}
	result := tools.TextResult("%s", strings.Join(lines, "\n"))
	result.HasRecordingEvidence = hasRecordingEvidence
	result.Untrusted = isUntrusted
	return result, nil
}

// --- meaning ----------------------------------------------------------

// preparePage keeps model work outside the transaction that files the fact.
func preparePage(ctx context.Context, run tools.Run, path string, kind models.AgentNodeKind, name string) tools.PreparedPage {
	if remembering, ok := run.(tools.Remembering); ok {
		return remembering.PreparePage(ctx, path, kind, name)
	}
	return func(tx db.Transaction) (*models.AgentNode, error) {
		existing, err := tx.GetAgentNode(run.Agent().ID, path)
		if err != nil || existing != nil {
			return existing, err
		}
		if !models.IsAgentNodeKind(kind) {
			kind = kindFromPath(path)
		}
		if name == "" {
			name = titleFromSlug(models.LastSegment(path))
		}
		return tx.PutAgentNode(&models.AgentNode{AgentID: run.Agent().ID, Path: path, Kind: kind, Name: name})
	}
}

// noteMeaning gives a fact its vector and names whatever on the same page
// it may be a copy of, where the deployment can say what a fact means.
func noteMeaning(ctx context.Context, run tools.Run, fact *models.AgentFact) []*models.AgentFact {
	remembering, ok := run.(tools.Remembering)
	if !ok || fact == nil {
		return nil
	}
	return remembering.NoteFact(ctx, fact)
}

func noteNodeMeaning(ctx context.Context, run tools.Run, node *models.AgentNode) {
	if remembering, ok := run.(tools.Remembering); ok && node != nil {
		remembering.NoteNode(ctx, node)
	}
}

// recalledOverlay is what this turn's words already brought back, so the
// model does not go looking for what is in front of it.
func recalledOverlay(ctx context.Context) string {
	run, err := tools.RunFrom(ctx)
	if err != nil {
		return ""
	}
	lines := run.Recalled()
	if len(lines) == 0 {
		return ""
	}
	return "<recalled>\n" + strings.Join(lines, "\n") + "\n</recalled>"
}

// factAudiences is the runs a fact is addressed to, as the model named
// them: lowercased, unknown names dropped, and always the conversation. A
// person who says "remember this" expects the agent they said it to to
// remember it; a fact kept for sorting alone is one the conversation never
// sees, and the agent then says it knows nothing.
func factAudiences(names []string) []models.AgentAudience {
	audiences := []models.AgentAudience{models.AudienceAsk}
	for _, name := range names {
		audience := models.AgentAudience(strings.ToLower(strings.TrimSpace(name)))
		if audience == models.AudienceAsk {
			continue
		}
		for _, known := range models.AgentAudiences {
			if audience == known {
				audiences = append(audiences, audience)
				break
			}
		}
	}
	return audiences
}

// checkoutAction is what a coding session in a directory is shown, as the
// hooks show it, so the agent can see what Claude Code or Codex sees there.
func checkoutAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	directory := strings.TrimSpace(arguments.Directory)
	if directory == "" {
		return nil, errorprefix.Errorf("memory: which directory? give the checkout's directory on the person's computer")
	}
	remembering, isCoding := run.(tools.CodingRemembering)
	if !isCoding {
		return nil, errorprefix.Errorf("memory: this run cannot read what a coding session is shown")
	}
	text, err := remembering.CodingMemory(ctx, directory, strings.TrimSpace(arguments.Computer), strings.TrimSpace(arguments.Query))
	if err != nil {
		return nil, err
	}
	if text == "" {
		return tools.TextResult("nothing: no checkout you know holds %s, or the prompt recalls nothing from its project", directory), nil
	}
	return tools.TextResult("%s", text), nil
}

// captureAction has a computer's coding transcripts read again now, as the
// hooks do after each answer, so a session's latest answer is searchable
// within a minute.
func captureAction(ctx context.Context, run tools.Run, arguments *memoryArguments) (*tools.Result, error) {
	assistant := strings.TrimSpace(arguments.Assistant)
	if assistant != "claude-code" && assistant != "codex" {
		return nil, errorprefix.Errorf("memory: which assistant? claude-code or codex")
	}
	remembering, isCoding := run.(tools.CodingRemembering)
	if !isCoding {
		return nil, errorprefix.Errorf("memory: this run cannot read coding sessions")
	}
	computerName := strings.TrimSpace(arguments.Computer)
	isAsked, err := remembering.CaptureCodingSession(ctx, computerName, assistant)
	if err != nil {
		return nil, err
	}
	if !isAsked {
		return tools.TextResult("nothing: no enabled %s source reads sessions on that computer", assistant), nil
	}
	return tools.TextResult("reading the new %s sessions again; they are searchable within a minute", assistant), nil
}
