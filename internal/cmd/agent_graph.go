package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/agent/indexed"
	"github.com/ziyan/teanode/internal/agent/reading"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The graph from a terminal.
//
// Addressed by path, as the model addresses it: `teanode agent memory get
// people/alice-chen` is the same page the agent reads, and a fact is
// cited the same way in both places. That is the point of paths -- one
// address a person, a model and a command line all use.

func newAgentGraphCommands() []*cli.Command {
	return []*cli.Command{
		{
			Name:      "index",
			Usage:     "the pages, as a tree",
			ArgsUsage: "[path]",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.IntFlag{Name: "depth", Usage: "how many levels below the path", Value: 3},
				&cli.IntFlag{Name: "first", Usage: "how many pages to ask for; the tree is cut at this and says so", Value: indexPages},
			},
			Action: runAgentGraphIndex,
		},
		{
			Name:      "get",
			Usage:     "one page: what it says, its facts, and what it is linked to",
			ArgsUsage: "<path>",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.IntFlag{Name: "link-limit", Usage: "how many of the page's links to show; every one when left out"},
				&cli.IntFlag{Name: "link-offset", Usage: "how many of the page's links to skip, for the next part of them"},
				&cli.StringFlag{Name: "owner", Usage: "read a page another person shared with you instead of one of your own: their username, from 'teanode agent memory shared'"},
			},
			Action: runAgentGraphGet,
		},
		{
			Name:      "overview",
			Usage:     "how the thing a page is about works, as the last dream wrote it from the page and the pages under and beside it",
			ArgsUsage: "<path>",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.BoolFlag{Name: "rewrite", Usage: "have the next dream write it again, whether or not what it is written from has changed"},
			},
			Action: runAgentGraphOverview,
		},
		{
			Name:      "search",
			Usage:     "find pages and facts by words",
			ArgsUsage: "<words>",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.IntFlag{Name: "first", Usage: "how many", Value: 40},
				&cli.IntFlag{Name: "offset", Usage: "how many pages and facts to pass over, to read the next page of results"},
			},
			Action: runAgentGraphSearch,
		},
		{
			Name:      "note",
			Usage:     "put a fact on a page; the page is made if it is missing",
			ArgsUsage: "<path> <fact | ->",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.StringFlag{Name: "kind", Usage: "fact, preference, decision, event or howto", Value: "fact"},
				&cli.StringFlag{Name: "happened", Usage: "when it was true: 2023-06, 2023-06-14"},
				&cli.StringFlag{Name: "applies-to", Usage: "which runs read it, comma-separated: triage, reply, research, summaries"},
				&cli.IntFlag{Name: "number", Usage: "change the fact with this number rather than adding one"},
			},
			Action: runAgentGraphNote,
		},
		{
			Name:      "page",
			Usage:     "write what a page says",
			ArgsUsage: "<path> <summary | ->",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.StringFlag{Name: "kind", Usage: "person, project, organization, place, thing, topic, folder or period"},
				&cli.StringFlag{Name: "name", Usage: "what it is called"},
				&cli.StringSliceFlag{Name: "alias", Usage: "another name the page is known by, so that words find it; repeatable, and what you give replaces the aliases that are there"},
				&cli.BoolFlag{Name: "pin", Usage: "always in the agent's prompt"},
				&cli.BoolFlag{Name: "unpin", Usage: "not always in the prompt"},
			},
			Action: runAgentGraphPage,
		},
		{
			Name:      "move",
			Usage:     "file a page under another, or one fact (with --number) onto another page",
			ArgsUsage: "<path> <under | to>",
			Flags:     []cli.Flag{&cli.IntFlag{Name: "number", Usage: "move the fact with this number rather than the page"}},
			Action:    runAgentGraphMove,
		},
		{
			Name:      "forget",
			Usage:     "forget one fact (with --number) or a whole page and what is under it; a whole page asks first",
			ArgsUsage: "<path>",
			Flags: []cli.Flag{
				&cli.IntFlag{Name: "number", Usage: "the fact's number on the page"},
				ForceFlag(),
			},
			Action: runAgentGraphForget,
		},
		{
			Name:      "merge",
			Usage:     "fold one page into another: its facts, links and children move over, its name becomes an alias, and it goes",
			ArgsUsage: "<path> <into>",
			Action:    runAgentGraphMerge,
		},
		{
			Name:      "link",
			Usage:     "join two pages: what the first is to the second; or with --record, a page and one of your own records",
			ArgsUsage: "<path> <to> | <path> --record <kind>:<id>",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "relation", Usage: "part_of, works_on, member_of, knows, owns, uses, located_in, related_to, decided_in, about or depends_on; with --record, what the page is to the record: is_contact, wrote, received, attended, organized, spoke_in, mentioned_in, paid, paid_by, receipt_for or about", Value: "related_to"},
				&cli.StringFlag{Name: "note", Usage: "a few words on the link, such as 'led the controls work on it in 2024'"},
				&cli.StringFlag{Name: "record", Usage: "link the page to a record of your own instead of a page: " + recordReferenceUsage},
				&cli.StringFlag{Name: "transcript-run", Usage: "with a recording passage, the transcript its range is counted in"},
			},
			Action: runAgentGraphLink,
		},
		{
			Name:      "unlink",
			Usage:     "take a join between two pages away; or with --record, a page's link to one of your records",
			ArgsUsage: "<path> <to> | <path> --record <kind>:<id>",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "relation", Usage: "which join, when there are several; with --record, every relation when left out", Value: "related_to"},
				&cli.StringFlag{Name: "record", Usage: "take the page's link to a record of your own away: " + recordReferenceUsage},
			},
			Action: runAgentGraphUnlink,
		},
		{
			Name:      "links",
			Usage:     "the records of your own a page is linked to: contact card, mail, events, transactions, receipts, recording passages",
			ArgsUsage: "<path>",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.IntFlag{Name: "first", Usage: "how many, up to 200 at a time"},
				&cli.IntFlag{Name: "offset", Usage: "how many to skip, for the next part"},
			},
			Action: runAgentGraphRecordLinks,
		},
		{
			Name:  "backlinks",
			Usage: "the pages linked to one of your records, such as a mail message or a passage of a recording",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.StringFlag{Name: "record", Required: true, Usage: recordReferenceUsage},
			},
			Action: runAgentGraphRecordBacklinks,
		},
		{
			Name:      "confirm",
			Usage:     "state the links to your records that the agent only guessed: those of one record, or every one on the page with --all",
			ArgsUsage: "<path>",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "record", Usage: "confirm the guesses about one record: " + recordReferenceUsage},
				&cli.StringFlag{Name: "relation", Usage: "only the guess of this relation, when the record has several"},
				&cli.BoolFlag{Name: "all", Usage: "every guess on the page"},
			},
			Action: runAgentGraphConfirmRecords,
		},
		{
			Name:      "contact",
			Usage:     "name the contact card a person's page is about, from your own address books; never makes a card",
			ArgsUsage: "<path> <contact-id>",
			Flags:     []cli.Flag{&cli.BoolFlag{Name: "clear", Usage: "take the card away from the page"}},
			Action:    runAgentGraphContact,
		},
		{
			Name:      "history",
			Usage:     "what has happened to a page: every change, and who made it",
			ArgsUsage: "<path>",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.IntFlag{Name: "first", Usage: "how many", Value: 50},
			},
			Action: runAgentGraphHistory,
		},
		{
			Name:      "recall",
			Usage:     "what a question would carry into a turn: the pages recall would expand and the facts on each. Nothing is said to a model, and nothing is marked as used",
			ArgsUsage: "<question>",
			Flags: []cli.Flag{JSONFlag(),
				&cli.BoolFlag{Name: "explain", Usage: "say why as well: what each search found, where each page and fact ranked in each, and what carried it or kept it out"},
				&cli.StringSliceFlag{Name: "search", Usage: "follow a retrieval plan, as a live turn follows its depth judgement's: a focused search beside the question's own words; at most two. No model is asked for a plan"},
				&cli.BoolFlag{Name: "broad", Usage: "follow a retrieval plan for a question about a whole area: pages whose overview sections it matched count twice"},
			},
			Action: runAgentGraphRecall,
		},
		{
			Name:      "checkout",
			Usage:     "what a coding session in a directory is shown by the hooks (teanode hook): the checkout's page and the last session there; with --prompt, what that prompt would recall. Nothing is marked as used",
			ArgsUsage: "[directory]",
			Flags: []cli.Flag{JSONFlag(),
				&cli.StringFlag{Name: "prompt", Usage: "what a prompt typed there would recall, rather than what a session starting there is shown"},
				&cli.StringFlag{Name: "computer", Usage: "the computer the directory is on, as attached; this one's host name by default", Sources: cli.EnvVars("TEANODE_COMPUTER_NAME")},
				&cli.BoolFlag{Name: "everywhere", Usage: "with --prompt, recall from all of memory rather than the checkout's project and what it links to"},
			},
			Action: runAgentGraphCheckout,
		},
		{
			Name:      "capture",
			Usage:     "read a computer's new Claude Code or Codex sessions now, so the latest answer is searchable within a minute rather than at the source's next pass; what the hooks ask after each answer",
			ArgsUsage: "<claude-code|codex>",
			Flags: []cli.Flag{JSONFlag(),
				&cli.StringFlag{Name: "computer", Usage: "the computer whose sessions to read, as attached; this one's host name by default", Sources: cli.EnvVars("TEANODE_COMPUTER_NAME")},
			},
			Action: runAgentGraphCapture,
		},
		{
			Name:      "evaluate",
			Usage:     "replay a set of questions through recall and say which ones got the facts they needed",
			ArgsUsage: "<file>",
			Flags: []cli.Flag{JSONFlag(),
				&cli.StringFlag{Name: "mode", Value: "basic", Usage: "basic: each question's own search alone; planned: follow the retrieval plan a question in the file carries, as a live turn follows its depth judgement's. No model is asked for a plan"},
			},
			Action: runAgentGraphEvaluate,
		},
		{
			Name: "answers",
			Usage: "answer a set of questions from memory, from the sources, or both, and grade each answer against the expected one; " +
				"two model calls a question and source, priced as runs of kind evaluate",
			ArgsUsage: "<file>",
			Flags: []cli.Flag{JSONFlag(),
				&cli.StringFlag{Name: "from", Value: "memory,sources,both", Usage: "what to answer from: memory, sources, both, or a turn of the agent itself (agent, or agent@low, agent@medium, agent@high to set how hard it thinks); a comma list of them"},
				&cli.BoolFlag{Name: "stored", Usage: "grade against the memory check's questions on the server instead of a file, as the weekly run does; see 'agent memory check runs'"},
			},
			Action: runAgentGraphAnswers,
		},
		{
			Name: "plan",
			Usage: "ask the depth judgement what retrieval plan a live turn would follow for each question, and write the questions back with it, " +
				"for evaluate --mode planned and answers --from memory@planned; one call to the fast model a question, priced as a run of kind evaluate",
			ArgsUsage: "<file>",
			Flags: []cli.Flag{JSONFlag(),
				&cli.BoolFlag{Name: "stored", Usage: "plan the memory check's confirmed and corrected questions on the server instead of a file's"},
				&cli.StringFlag{Name: "output", Usage: "the question file to write; the plans are printed alone when it is not given"},
			},
			Action: runAgentGraphPlan,
		},
		{
			Name:  "check",
			Usage: "the memory check: the questions your agent asked you about what it remembers, and the answers you gave",
			Commands: []*cli.Command{
				{
					Name:   "list",
					Usage:  "the questions on record, newest first",
					Flags:  []cli.Flag{JSONFlag(), &cli.StringFlag{Name: "state", Usage: "asked, confirmed, corrected, dropped or unsure; all by default"}},
					Action: runAgentMemoryCheckList,
				},
				{
					Name:   "runs",
					Usage:  "the runs that graded your agent against the questions, newest first, with the score from each source",
					Flags:  []cli.Flag{JSONFlag(), &cli.IntFlag{Name: "first", Usage: "how many", Value: 10}},
					Action: runAgentMemoryCheckRuns,
				},
				{
					Name:      "import",
					Usage:     "add the questions of a question file that have an expectedAnswer, as confirmed; those already on record are skipped",
					ArgsUsage: "<file>",
					Action:    runAgentMemoryCheckImport,
				},
			},
		},
		{
			Name:  "learned",
			Usage: "what the agent has filed lately, newest first",
			Flags: []cli.Flag{
				JSONFlag(),
				&cli.IntFlag{Name: "days", Usage: "how far back", Value: 1},
				&cli.IntFlag{Name: "first", Usage: "how many", Value: 100},
			},
			Action: runAgentGraphLearned,
		},
	}
}

func newAgentKnowledgeCommand() *cli.Command {
	return &cli.Command{
		Name:  "knowledge",
		Usage: "the places your agent reads: a checkout, a chat archive, your notes",
		Commands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "the sources, with how far each has got",
				Flags:  []cli.Flag{JSONFlag()},
				Action: runKnowledgeList,
			},
			{
				Name:      "search",
				Usage:     "find passages in what has been indexed: your code, your chat, your notes",
				ArgsUsage: "<words>",
				Flags: []cli.Flag{
					JSONFlag(),
					&cli.IntFlag{Name: "first", Usage: "how many passages", Value: indexed.SearchLimit},
					&cli.IntFlag{Name: "offset", Usage: "how many passages to pass over, to read the next page of results"},
					&cli.StringFlag{Name: "source", Usage: "narrow to one source, by name or identifier"},
					&cli.StringFlag{Name: "directory", Usage: "narrow to what a source of files read under one directory, as a search's 'where these are' names them; search a large tree once, then inside the directory most hits are in"},
					&cli.StringFlag{Name: "computer", Usage: "with --directory, the computer it is on, where sources on several have that path"},
				},
				Action: runKnowledgeSearch,
			},
			{
				Name:      "read",
				Usage:     "read one of those documents, by the identifier a search prints",
				ArgsUsage: "<document-id>",
				Flags: []cli.Flag{
					JSONFlag(),
					&cli.IntFlag{Name: "from", Usage: "where in the document to start, in characters"},
					&cli.IntFlag{Name: "first", Usage: "how many characters", Value: indexed.ReadLimit},
				},
				Action: runKnowledgeRead,
			},
			{
				Name:      "add",
				Usage:     "point the agent at a directory on one of your computers, or add a source of an installed type",
				ArgsUsage: "<name> [path]",
				Flags: []cli.Flag{
					JSONFlag(),
					&cli.StringFlag{Name: "type", Usage: "an installed source type (teanode agent source-type list); its settings are given with --setting"},
					&cli.StringSliceFlag{Name: "setting", Usage: "one of the type's settings, name=value; a list is comma-separated (repeatable)"},
					&cli.StringFlag{Name: "computer", Usage: "which of your computers it is on"},
					&cli.StringFlag{Name: "kind", Usage: "computer, archive or sent", Value: "computer"},
					&cli.StringFlag{Name: "format", Usage: "files, journal or records", Value: "files"},
					&cli.StringFlag{Name: "under", Usage: "where in the graph what it finds is filed, such as projects"},
					&cli.StringFlag{Name: "cron", Usage: "how often to read it, five fields in your zone"},
					&cli.StringFlag{Name: "mailbox", Usage: "for a sent source: which mailbox"},
				},
				Action: runKnowledgeAdd,
			},
			{
				Name:      "set",
				Usage:     "change a source that already exists, leaving everything you do not give alone",
				ArgsUsage: "<source-id-or-name>",
				Flags: []cli.Flag{
					JSONFlag(),
					&cli.StringFlag{Name: "name", Usage: "what to call it"},
					&cli.StringFlag{Name: "path", Usage: "the directory it reads"},
					&cli.StringFlag{Name: "under", Usage: "where in the graph what it finds is filed, such as projects"},
					&cli.StringFlag{Name: "cron", Usage: "how often to read it, five fields in your zone"},
					&cli.StringFlag{Name: "format", Usage: "files, journal or records"},
					&cli.StringFlag{Name: "mailbox", Usage: "for a sent source: which mailbox"},
					&cli.StringFlag{Name: "type", Usage: "read it as another installed source type"},
					&cli.StringFlag{Name: "computer", Usage: "read it on another of your computers"},
					&cli.StringSliceFlag{Name: "setting", Usage: "change one of its type's settings, name=value; the others stay as they are (repeatable)"},
					&cli.BoolFlag{Name: "read-every-checkout", Usage: "read the files of checkouts barely any of which is your work, not only their profile"},
					&cli.IntFlag{Name: "commits-per-pass", Usage: "how many commits one pass over the tree carries, shared among its checkouts; 0 is the program's own pace"},
					&cli.IntFlag{Name: "own-commits-at-least", Usage: "how many commits of your own a checkout needs before its files are read, however long its history; 0 lets the program work it out, which asks more of a long one"},
				},
				Action: runKnowledgeSet,
			},
			{
				Name:  "secret",
				Usage: "the secrets a source's type asks for, such as a token for a service; yours, one set for each source",
				Commands: []*cli.Command{
					{
						Name:      "list",
						Usage:     "what a source asks for, and whether each is filled in",
						ArgsUsage: "<source-id-or-name>",
						Flags:     []cli.Flag{JSONFlag()},
						Action:    runKnowledgeSecretList,
					},
					{
						Name:      "set",
						Usage:     "keep one value for a source; with no value it is read without echoing",
						ArgsUsage: "<source-id-or-name> <key> [value]",
						Action:    runKnowledgeSecretSet,
					},
					{
						Name:      "clear",
						Usage:     "forget one value of a source",
						ArgsUsage: "<source-id-or-name> <key>",
						Action:    runKnowledgeSecretClear,
					},
				},
			},
			{
				Name:      "pause",
				Usage:     "stop reading a source for now, keeping everything it found; resume puts it back",
				ArgsUsage: "<source-id-or-name>",
				Action:    runKnowledgePause,
			},
			{
				Name:      "resume",
				Usage:     "read a paused source again",
				ArgsUsage: "<source-id-or-name>",
				Action:    runKnowledgeResume,
			},
			{
				Name:      "sync",
				Usage:     "read a source again now",
				ArgsUsage: "<source-id-or-name>",
				Action:    runKnowledgeSync,
			},
			{
				Name:      "remove",
				Usage:     "stop reading a source, and forget what it found; asks first",
				ArgsUsage: "<source-id-or-name>",
				Flags:     []cli.Flag{ForceFlag()},
				Action:    runKnowledgeRemove,
			},
		},
	}
}

func newAgentDreamCommand() *cli.Command {
	return &cli.Command{
		Name:  "dream",
		Usage: "what your agent dreams: the runs that read, file and rehearse, and when",
		Commands: []*cli.Command{
			{
				Name:   "log",
				Usage:  "the dreams, newest first",
				Flags:  []cli.Flag{JSONFlag(), &cli.IntFlag{Name: "first", Usage: "how many", Value: 14}},
				Action: runDreamLog,
			},
			{
				Name:      "runs",
				Usage:     "the runs one dream made, newest first: every call it made to a model, each openable with 'agent run show'",
				ArgsUsage: "<dream id>",
				Flags:     []cli.Flag{JSONFlag()},
				Action:    runDreamRuns,
			},
			{
				Name:   "reread",
				Usage:  "put back into the queue what a dream marked read in the last so many minutes, for a dream that marked what it never read",
				Flags:  []cli.Flag{&cli.IntFlag{Name: "minutes", Usage: "how far back", Value: 60}},
				Action: runDreamReread,
			},
			{
				Name:   "now",
				Usage:  "dream now, whatever the agent's hours, instead of waiting for its turn",
				Action: runDreamNow,
			},
			{
				Name:      "bootstrap",
				Usage:     "switch bootstrapping on or off: a dream at every tick with wider limits until nothing waits to be read, for a first ingest -- best with a model of your own doing the reading",
				ArgsUsage: "on|off",
				Action:    runDreamBootstrap,
			},
			{
				Name:   "progress",
				Usage:  "how far the reading has got: what is read, what waits, and how long the rest takes at the pace of the last dreams",
				Flags:  []cli.Flag{JSONFlag()},
				Action: runDreamProgress,
			},
		},
	}
}

func runDreamReread(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	put, err := client.RereadAgentDocuments(ctx, connection, int(command.Int("minutes")))
	if err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%d document(s) are waiting to be read again\n", put)
	return nil
}

func runDreamBootstrap(ctx context.Context, command *cli.Command) error {
	var on bool
	switch command.Args().First() {
	case "on":
		on = true
	case "off":
	default:
		return fmt.Errorf("on or off? teanode agent dream bootstrap on")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.DreamAgentNow(ctx, connection, &on); err != nil {
		return describeError(command, err)
	}
	if on {
		_, _ = fmt.Fprintln(command.Writer, "bootstrapping: a dream starts within the minute and runs again until nothing waits to be read; it switches itself off then")
	} else {
		_, _ = fmt.Fprintln(command.Writer, "dreaming is back to its hours")
	}
	return nil
}

func runDreamNow(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	if err := client.DreamAgentNow(ctx, connection, nil); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintln(command.Writer, "the dream starts within the minute")
	return nil
}

// --- the graph --------------------------------------------------------

func runAgentGraphIndex(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	under := command.Args().First()
	first := command.Int("first")
	if first <= 0 {
		first = indexPages
	}
	nodes, err := client.AgentGraphIndex(ctx, connection, under, first)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(nodes)
	}
	depth := command.Int("depth")
	rootDepth := 0
	if under != "" {
		rootDepth = strings.Count(under, "/") + 1
	}
	for _, node := range nodes {
		level := strings.Count(node.Path, "/") + 1
		if depth > 0 && level-rootDepth > depth {
			continue
		}
		indent := strings.Repeat("  ", maximum(level-rootDepth-1, 0))
		line := indent + node.Path
		if node.Name != "" && !strings.EqualFold(node.Name, lastSegmentOf(node.Path)) {
			line += " — " + node.Name
		}
		if node.Pinned {
			line += "  (pinned)"
		}
		if node.Dormant {
			line += "  (dormant)"
		}
		_, _ = fmt.Fprintln(command.Writer, line)
	}
	if len(nodes) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "nothing filed yet")
	}
	// The pages come back sorted by path and cut at a count, and the depth
	// above is applied here rather than there. So a graph with more pages
	// than the cut simply ends, alphabetically, part way through -- and
	// what is missing is a whole branch of the tree, silently, with the
	// last line before it looking exactly like the last line of the graph.
	//
	// An audit of this graph was run against a quarter of it that way, and
	// read as though it had covered all of it. Saying so costs a line.
	if len(nodes) >= first {
		_, _ = fmt.Fprintf(command.Writer,
			"\n(cut at %d pages, sorted by path: anything after the last line is not shown. "+
				"Ask for a folder to see inside it, or raise --first.)\n", first)
	}
	return nil
}

// indexPages is how many pages the tree asks for when nobody says.
//
// The answer is sorted by path and cut here, so this is not a page size to
// be walked through: it is the whole of what will be shown. Raised where a
// graph is larger, which the line above tells the person to do.
const indexPages = 1000

// printOverview writes a page's overview under a heading that says when
// it was written, and nothing for a page that has none.
func printOverview(command *cli.Command, node *client.AgentNode) {
	overview := strings.TrimSpace(node.Overview)
	if overview == "" {
		return
	}
	heading := "Overview"
	if node.OverviewWrittenAt != nil {
		heading += ", written " + node.OverviewWrittenAt.Local().Format("2 Jan 2006")
	}
	_, _ = fmt.Fprintf(command.Writer, "\n%s:\n\n%s\n", heading, overview)
}

// printReflections writes the night's observations on a page under their
// own heading, apart from the facts, each with its kind and what it
// cites, since an observation is only as good as what it rests on.
func printReflections(command *cli.Command, reflections []*client.AgentFact) {
	if len(reflections) == 0 {
		return
	}
	_, _ = fmt.Fprintf(command.Writer, "\nReflections:\n\n")
	for _, fact := range reflections {
		line := fmt.Sprintf("#%d %s", fact.Number, fact.Text)
		var citations []string
		for _, evidence := range fact.Evidence {
			switch {
			case evidence.Kind == string(models.EvidenceDream) && strings.HasPrefix(evidence.Quote, models.ReflectionEvidencePrefix):
				line += "  (" + strings.TrimPrefix(evidence.Quote, models.ReflectionEvidencePrefix) + ")"
			case evidence.Kind == string(models.EvidenceMemory) && evidence.Quote != "":
				citations = append(citations, evidence.Quote)
			}
		}
		_, _ = fmt.Fprintln(command.Writer, line)
		if len(citations) > 0 {
			_, _ = fmt.Fprintf(command.Writer, "   citing %s\n", strings.Join(citations, ", "))
		}
	}
}

func runAgentGraphOverview(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("which page? teanode agent memory overview projects/example-app")
	}
	path := command.Args().First()
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	if command.Bool("rewrite") {
		if err := client.RewriteAgentOverview(ctx, connection, path); err != nil {
			return describeError(command, err)
		}
		if command.Bool("json") {
			return PrintJSON(map[string]any{"path": path, "isRewriteAsked": true})
		}
		_, _ = fmt.Fprintf(command.Writer, "the next dream writes the overview of %s again; the one it has stays until then\n", path)
		return nil
	}
	page, err := client.AgentGraphPageOf(ctx, connection, path)
	if err != nil {
		return describeError(command, err)
	}
	if page == nil || page.Node == nil {
		return fmt.Errorf("there is no page at %s", path)
	}
	state, err := client.GetAgentOverviewState(ctx, connection, path)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(map[string]any{"path": page.Node.Path, "overview": page.Node.Overview, "overviewWrittenAt": page.Node.OverviewWrittenAt,
			"overviewState": state})
	}
	if strings.TrimSpace(page.Node.Overview) == "" {
		_, _ = fmt.Fprintf(command.Writer, "%s has no overview yet: a dream writes one for a page with at least three facts or pages under it\n", page.Node.Path)
		return nil
	}
	printOverview(command, page.Node)
	if state != nil {
		_, _ = fmt.Fprintf(command.Writer, "\n%s\n", describeOverviewState(state))
	}
	return nil
}

// describeOverviewState says in a line or two what an overview covers and
// whether it is current, from the counts the server made.
func describeOverviewState(state *client.AgentOverviewState) string {
	var parts []string
	shown := func(shownCount, count, withoutOverviewCount int, noun string) {
		if count == 0 {
			return
		}
		part := fmt.Sprintf("%d of the %d %s", shownCount, count, noun)
		if shownCount == count {
			part = fmt.Sprintf("all %d %s", count, noun)
		}
		if withoutOverviewCount > 0 {
			part += fmt.Sprintf(" (%d of them by their opening alone, having no overview yet)", withoutOverviewCount)
		}
		parts = append(parts, part)
	}
	shown(state.ChildShownCount, state.ChildCount, state.ChildWithoutOverviewCount, "pages under it")
	shown(state.MemberShownCount, state.MemberCount, state.MemberWithoutOverviewCount, "pages in the theme")
	shown(state.LinkShownCount, state.LinkCount, 0, "links")
	inputs := "its facts"
	if len(parts) > 0 {
		inputs += " and " + strings.Join(parts, ", ")
	}
	if state.IsOverviewStale {
		return "What it would be written from now: " + inputs + ". That has changed since it was written; the next dream writes it again."
	}
	return "Written from " + inputs + "."
}

func runAgentGraphGet(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("which page? teanode agent memory get people/alice-chen")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	if owner := strings.TrimSpace(command.String("owner")); owner != "" {
		return runAgentMemoryGetShared(ctx, command, connection, owner, command.Args().First())
	}
	linkOffset, linkLimit := int(command.Int("link-offset")), int(command.Int("link-limit"))
	page, err := client.AgentGraphPageWithLinks(ctx, connection, command.Args().First(), linkOffset, linkLimit)
	if err != nil {
		return describeError(command, err)
	}
	if page == nil || page.Node == nil {
		return fmt.Errorf("there is no page at %s", command.Args().First())
	}
	if command.Bool("json") {
		return PrintJSON(page)
	}
	node := page.Node
	header := node.Path
	if node.Name != "" {
		header += " — " + node.Name
	}
	_, _ = fmt.Fprintf(command.Writer, "%s (%s)\n", header, node.Kind)
	if len(node.Aliases) > 0 {
		_, _ = fmt.Fprintf(command.Writer, "also called: %s\n", strings.Join(node.Aliases, ", "))
	}
	if page.Contact != nil {
		_, _ = fmt.Fprintf(command.Writer, "contact: %s", page.Contact.Name)
		if len(page.Contact.Emails) > 0 {
			_, _ = fmt.Fprintf(command.Writer, " <%s>", page.Contact.Emails[0])
		}
		_, _ = fmt.Fprintln(command.Writer)
	}
	if summary := strings.TrimSpace(node.Summary); summary != "" {
		_, _ = fmt.Fprintf(command.Writer, "\n%s\n", summary)
	}
	printOverview(command, node)
	var facts []*client.AgentFact
	var reflections []*client.AgentFact
	for _, fact := range page.Facts {
		if fact.Kind == string(models.FactReflection) {
			reflections = append(reflections, fact)
		} else {
			facts = append(facts, fact)
		}
	}
	printReflections(command, reflections)
	if len(facts) > 0 {
		_, _ = fmt.Fprintln(command.Writer)
		for _, fact := range facts {
			line := fmt.Sprintf("#%d %s", fact.Number, fact.Text)
			var notes []string
			if fact.Kind != "fact" {
				notes = append(notes, fact.Kind)
			}
			if fact.Inferred {
				notes = append(notes, "inferred")
			}
			if fact.HappenedAt != nil {
				notes = append(notes, fact.HappenedAt.Format("Jan 2006"))
			}
			if len(fact.Evidence) > 0 {
				notes = append(notes, "from "+fact.Evidence[0].Kind)
			}
			if len(notes) > 0 {
				line += "  (" + strings.Join(notes, ", ") + ")"
			}
			_, _ = fmt.Fprintln(command.Writer, line)
		}
	}
	for _, edge := range page.Edges {
		// Every relation, part_of included. It was skipped here, with
		// nothing rendering it anywhere else, so a hundred and eight links
		// somebody had deliberately made -- "portal is part of northwind" --
		// could not be seen on either page they joined. The guess was
		// presumably that part_of says what the folder already says, and
		// it does not: where a page is filed is its parent, and this is a
		// page saying it belongs to something that may be filed anywhere.
		//
		// A link the night guessed from a walk reads as a guess here as
		// well as in the agent's own words, so somebody reading a page
		// knows which lines nobody has confirmed.
		relation, guess := edge.Relation, ""
		if edge.Status == string(models.EdgeProposed) {
			relation, guess = "perhaps "+relation, " (the agent's guess)"
		}
		if edge.FromPath == node.Path {
			_, _ = fmt.Fprintf(command.Writer, "→ %s %s%s\n", relation, edge.ToPath, guess)
		} else {
			_, _ = fmt.Fprintf(command.Writer, "← %s %s this%s\n", edge.FromPath, relation, guess)
		}
	}
	if len(page.Children) > 0 {
		names := make([]string, 0, len(page.Children))
		for _, child := range page.Children {
			names = append(names, lastSegmentOf(child.Path))
		}
		_, _ = fmt.Fprintf(command.Writer, "\nunder it: %s\n", strings.Join(names, ", "))
	}
	if page.RecordLinkCount > 0 {
		_, _ = fmt.Fprintf(command.Writer, "\nlinked to %d of your records: teanode agent memory links %s\n", page.RecordLinkCount, node.Path)
	}
	if note := linkPageNote(len(page.Edges), linkOffset, linkLimit, page.LinkCount, page.NextLinkOffset); note != "" {
		_, _ = fmt.Fprintln(command.ErrWriter, note)
	}
	return nil
}

// linkPageNote says which of a page's links a part of them holds and the
// flags that read the next part, the limit among them. Empty when every
// link is shown.
func linkPageNote(shownCount, linkOffset, linkLimit, linkCount, nextLinkOffset int) string {
	// A negative flag is not sent, so the page is read from the start.
	linkOffset, linkLimit = max(linkOffset, 0), max(linkLimit, 0)
	if linkOffset == 0 && linkLimit == 0 {
		return ""
	}
	if shownCount == 0 && linkOffset >= linkCount {
		return fmt.Sprintf("note: --link-offset %d is past the end, the page has %d links", linkOffset, linkCount)
	}
	shown := fmt.Sprintf("note: links %d to %d of %d", linkOffset+1, linkOffset+shownCount, linkCount)
	if nextLinkOffset == 0 {
		return shown
	}
	next := fmt.Sprintf("--link-offset %d", nextLinkOffset)
	if linkLimit > 0 {
		next += fmt.Sprintf(" --link-limit %d", linkLimit)
	}
	return fmt.Sprintf("%s; add %s for the next part", shown, next)
}

func runAgentGraphSearch(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("search for what? teanode agent memory search \"the boat\"")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	found, err := client.SearchAgentGraph(ctx, connection, strings.Join(command.Args().Slice(), " "), int(command.Int("first")), int(command.Int("offset")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(found)
	}
	if found == nil || (len(found.Nodes) == 0 && len(found.Facts) == 0) {
		_, _ = fmt.Fprintln(command.Writer, "nothing about that")
		return nil
	}
	for _, node := range found.Nodes {
		line := node.Path
		if node.Name != "" {
			line += " — " + node.Name
		}
		_, _ = fmt.Fprintln(command.Writer, line)
	}
	for _, row := range found.Facts {
		_, _ = fmt.Fprintf(command.Writer, "%s#%d %s\n", row.Path, row.Fact.Number, row.Fact.Text)
	}
	if found.NextOffset > 0 {
		_, _ = fmt.Fprintf(command.Writer, "\n… %s and %s match; search again with --offset %d\n",
			countMore(found.MoreNodeCount, found.IsMoreNodeCountLowerBound, "pages"),
			countMore(found.MoreFactCount, found.IsMoreFactCountLowerBound, "facts"), found.NextOffset)
	}
	return nil
}

// countMore is "12 more facts", or "at least 12 more facts" where the
// search stopped counting.
func countMore(count int, isLowerBound bool, what string) string {
	more := fmt.Sprintf("%d more %s", count, what)
	if isLowerBound {
		more = "at least " + more
	}
	return more
}

func runAgentGraphNote(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 2 {
		return fmt.Errorf("give a page and the fact: teanode agent memory note people/alice-chen \"Runs the platform team\"")
	}
	text, err := readValue(command, strings.Join(command.Args().Slice()[1:], " "))
	if err != nil {
		return err
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	fields := map[string]any{
		"path": command.Args().First(),
		"text": text,
		"kind": command.String("kind"),
	}
	if happened := command.String("happened"); happened != "" {
		fields["happened"] = happened
	}
	if audiences := splitList(command.String("applies-to")); len(audiences) > 0 {
		fields["audiences"] = audiences
	}
	if number := command.Int("number"); number > 0 {
		fields["number"] = number
	}
	fact, err := client.SaveAgentFact(ctx, connection, fields)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(fact)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s#%d %s\n", command.Args().First(), fact.Number, fact.Text)
	return nil
}

func runAgentGraphPage(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("which page? teanode agent memory page people/alice-chen \"Runs the platform team at Acme.\"")
	}
	summary := ""
	if command.Args().Len() > 1 {
		read, err := readValue(command, strings.Join(command.Args().Slice()[1:], " "))
		if err != nil {
			return err
		}
		summary = read
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	fields := map[string]any{"path": command.Args().First(), "summary": summary}
	if kind := command.String("kind"); kind != "" {
		fields["kind"] = kind
	}
	if name := command.String("name"); name != "" {
		fields["name"] = name
	}
	// Aliases are sent only when the flag was given: the server replaces
	// them with whatever arrives and leaves them alone when nothing does,
	// so sending an empty list on every write would drop the names a
	// merge folded into the page.
	if command.IsSet("alias") {
		fields["aliases"] = command.StringSlice("alias")
	}
	if command.Bool("pin") {
		fields["pinned"] = true
	}
	if command.Bool("unpin") {
		fields["pinned"] = false
	}
	node, err := client.SaveAgentNode(ctx, connection, fields)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(node)
	}
	_, _ = fmt.Fprintf(command.Writer, "wrote %s\n", node.Path)
	return nil
}

func runAgentGraphMove(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 2 {
		return fmt.Errorf("give a page and where it goes: teanode agent memory move notes/marigold things")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	path, to := command.Args().First(), command.Args().Get(1)
	// With a number it is one sentence that is on the wrong page, not
	// the page itself; the fact takes a new number where it lands,
	// because numbers belong to the page.
	if number := command.Int("number"); number > 0 {
		fact, err := client.MoveAgentFact(ctx, connection, path, int(number), to)
		if err != nil {
			return describeError(command, err)
		}
		_, _ = fmt.Fprintf(command.Writer, "%s#%d is now %s#%d\n", path, number, to, fact.Number)
		return nil
	}
	node, err := client.MoveAgentNode(ctx, connection, path, to)
	if err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s is now %s\n", path, node.Path)
	return nil
}

func runAgentGraphMerge(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 2 {
		return fmt.Errorf("merge what into what? teanode agent memory merge people/ziyan self")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	into, err := client.MergeAgentNodes(ctx, connection, command.Args().First(), command.Args().Get(1))
	if err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s is now part of %s\n", command.Args().First(), into.Path)
	return nil
}

// recordReferenceUsage says how a record is named on the command line.
const recordReferenceUsage = "kind:id, with kind one of contact, mail, calendar_event, reminder, conversation_message, finance_transaction, finance_receipt, recording_passage, photo, place_visit, agent_document, chat_message, recording, calendar_occurrence, health_day, note, idea or goal; a passage is recording_passage:<recording id>@<start ms>-<end ms>, an occurrence calendar_occurrence:<event id>@<start, RFC 3339> and a Health day health_day:<type>@<YYYY-MM-DD>"

func runAgentGraphLink(ctx context.Context, command *cli.Command) error {
	if reference := command.String("record"); reference != "" {
		return runAgentGraphLinkRecord(ctx, command, reference)
	}
	if command.Args().Len() < 2 {
		return fmt.Errorf("link what to what? teanode agent memory link people/alice-chen projects/portal --relation works_on")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	from, to := command.Args().First(), command.Args().Get(1)
	if err := client.LinkAgentNodes(ctx, connection, from, to, command.String("relation"), command.String("note")); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s %s %s\n", from, command.String("relation"), to)
	return nil
}

func runAgentGraphLinkRecord(ctx context.Context, command *cli.Command, reference string) error {
	if command.Args().Len() != 1 {
		return fmt.Errorf("link which page? teanode agent memory link people/alice-chen --record contact:<id> --relation is_contact")
	}
	// The default relation is the one for pages, which means nothing here.
	if !command.IsSet("relation") {
		return fmt.Errorf("what is the page to the record? give --relation, one of %s", joinRecordRelations())
	}
	recordKind, recordId, startMs, endMs, err := models.ParseRecordReference(reference)
	if err != nil {
		return err
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	path := command.Args().First()
	link, err := client.LinkAgentRecord(ctx, connection, path, string(recordKind), recordId, command.String("relation"), startMs, endMs, command.String("transcript-run"), command.String("note"))
	if err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s %s %s\n", path, link.RecordRelation, describeRecordLink(link))
	return nil
}

// runAgentGraphConfirmRecords states the links to records the agent only
// guessed, which is what the dashboard's Confirm does: a person stating a
// link again confirms it.
func runAgentGraphConfirmRecords(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() != 1 {
		return fmt.Errorf("confirm which page? teanode agent memory confirm people/alice-chen --record mail:<id>")
	}
	reference := command.String("record")
	if reference == "" && !command.Bool("all") {
		return fmt.Errorf("confirm which guess? give --record <kind>:<id>, or --all for every guess on the page")
	}
	var recordKind models.AgentRecordKind
	var recordId string
	var startMs, endMs int64
	if reference != "" {
		var err error
		if recordKind, recordId, startMs, endMs, err = models.ParseRecordReference(reference); err != nil {
			return err
		}
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	path := command.Args().First()
	confirmed := 0
	for offset := 0; ; {
		part, err := client.ListAgentRecordLinks(ctx, connection, path, 200, offset)
		if err != nil {
			return describeError(command, err)
		}
		for _, link := range part.RecordLinks {
			if link.LinkStatus != string(models.EdgeProposed) {
				continue
			}
			isPassage := link.RecordKind == string(models.RecordRecordingPassage)
			// A row of a recording stands for all its passages, so it is
			// matched by the recording, and a range given narrows the
			// confirmation on the server rather than the row.
			if reference != "" && (link.RecordKind != string(recordKind) || link.RecordID != recordId) {
				continue
			}
			if relation := command.String("relation"); relation != "" && link.RecordRelation != relation {
				continue
			}
			if isPassage {
				passageCount, err := client.ConfirmAgentRecord(ctx, connection, path, link.RecordKind, link.RecordID, link.RecordRelation, startMs, endMs)
				if err != nil {
					return describeError(command, err)
				}
				confirmed += passageCount
				row := *link
				row.PassageCount = 0
				_, _ = fmt.Fprintf(command.Writer, "%s %s %s (%d %s confirmed)\n", path, link.RecordRelation, describeRecordLink(&row), passageCount, pluralPassages(passageCount))
				continue
			}
			stated, err := client.LinkAgentRecord(ctx, connection, path, link.RecordKind, link.RecordID, link.RecordRelation, link.PassageStartMS, link.PassageEndMS, link.TranscriptRunID, "")
			if err != nil {
				return describeError(command, err)
			}
			confirmed++
			_, _ = fmt.Fprintf(command.Writer, "%s %s %s\n", path, stated.RecordRelation, describeRecordLink(stated))
		}
		// Past the end, or no further on than this part: done, rather than
		// asking for the same part for ever.
		if part.NextOffset <= offset || len(part.RecordLinks) == 0 {
			break
		}
		offset = part.NextOffset
	}
	if confirmed == 0 {
		_, _ = fmt.Fprintf(command.Writer, "%s has no guess to confirm\n", path)
	}
	return nil
}

func pluralPassages(count int) string {
	if count == 1 {
		return "passage"
	}
	return "passages"
}

func joinRecordRelations() string {
	names := make([]string, 0, len(models.AgentRecordRelations))
	for _, relation := range models.AgentRecordRelations {
		names = append(names, string(relation))
	}
	return strings.Join(names, ", ")
}

// describeRecordLink is a link's record as one line: its kind, what it is
// called, when, and what is wrong with it.
func describeRecordLink(link *client.AgentRecordLink) string {
	reference := models.FormatRecordReference(models.AgentRecordKind(link.RecordKind), link.RecordID, link.PassageStartMS, link.PassageEndMS)
	if link.IsUnavailable {
		return reference + " (no longer available)"
	}
	line := reference
	if link.PassageCount > 1 {
		// The reference is the first passage; the page has this many.
		line = fmt.Sprintf("%s (%d passages, the first shown)", reference, link.PassageCount)
	}
	if link.RecordTitle != "" {
		line += "  " + link.RecordTitle
	}
	if link.RecordHappenedAt != nil {
		line += "  (" + link.RecordHappenedAt.Format("2 Jan 2006") + ")"
	}
	return line
}

func runAgentGraphUnlink(ctx context.Context, command *cli.Command) error {
	if reference := command.String("record"); reference != "" {
		if command.Args().Len() != 1 {
			return fmt.Errorf("unlink which page? teanode agent memory unlink people/alice-chen --record contact:<id>")
		}
		recordKind, recordId, startMs, endMs, err := models.ParseRecordReference(reference)
		if err != nil {
			return err
		}
		relation := ""
		if command.IsSet("relation") {
			relation = command.String("relation")
		}
		connection, err := OpenClient(command)
		if err != nil {
			return err
		}
		path := command.Args().First()
		wasLinked, err := client.UnlinkAgentRecord(ctx, connection, path, string(recordKind), recordId, relation, startMs, endMs)
		if err != nil {
			return describeError(command, err)
		}
		if !wasLinked {
			return fmt.Errorf("%s is not linked to %s", path, reference)
		}
		_, _ = fmt.Fprintf(command.Writer, "%s is no longer linked to %s\n", path, reference)
		return nil
	}
	if command.Args().Len() < 2 {
		return fmt.Errorf("unlink what from what? teanode agent memory unlink people/alice-chen projects/portal --relation works_on")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	from, to := command.Args().First(), command.Args().Get(1)
	if err := client.UnlinkAgentNodes(ctx, connection, from, to, command.String("relation")); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s and %s are no longer joined by %s\n", from, to, command.String("relation"))
	return nil
}

func runAgentGraphRecordLinks(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("which page? teanode agent memory links people/alice-chen")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	path := command.Args().First()
	links, err := client.ListAgentRecordLinks(ctx, connection, path, int(command.Int("first")), int(command.Int("offset")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(links)
	}
	if len(links.RecordLinks) == 0 {
		_, _ = fmt.Fprintf(command.Writer, "%s is not linked to any of your records\n", path)
		return nil
	}
	for _, link := range links.RecordLinks {
		line := fmt.Sprintf("%s %s", link.RecordRelation, describeRecordLink(link))
		if link.LinkStatus == string(models.EdgeProposed) {
			line = "perhaps " + line + " (the agent's guess)"
		}
		_, _ = fmt.Fprintln(command.Writer, line)
	}
	if links.NextOffset > 0 {
		_, _ = fmt.Fprintf(command.ErrWriter, "note: %d of %d links; add --offset %d for the next part\n", len(links.RecordLinks), links.RecordLinkCount, links.NextOffset)
	}
	return nil
}

func runAgentGraphRecordBacklinks(ctx context.Context, command *cli.Command) error {
	recordKind, recordId, startMs, endMs, err := models.ParseRecordReference(command.String("record"))
	if err != nil {
		return err
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	links, err := client.ReadRecordMemoryLinks(ctx, connection, string(recordKind), recordId, startMs, endMs)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(links)
	}
	if len(links) == 0 {
		_, _ = fmt.Fprintf(command.Writer, "no page is linked to %s\n", command.String("record"))
		return nil
	}
	for _, link := range links {
		line := fmt.Sprintf("%s %s this", link.NodePath, link.RecordRelation)
		if link.RecordKind == string(models.RecordRecordingPassage) && (link.PassageStartMS != 0 || link.PassageEndMS != 0) {
			line += fmt.Sprintf(" (%d-%d ms)", link.PassageStartMS, link.PassageEndMS)
		}
		if link.LinkStatus == string(models.EdgeProposed) {
			line = "perhaps " + line + " (the agent's guess)"
		}
		_, _ = fmt.Fprintln(command.Writer, line)
	}
	return nil
}

func runAgentGraphContact(ctx context.Context, command *cli.Command) error {
	wantsClear := command.Bool("clear")
	if command.Args().Len() < 1 || (!wantsClear && command.Args().Len() < 2) {
		return fmt.Errorf("which page and which card? teanode agent memory contact people/alice-chen <contact-id>, or --clear")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	path, contactId := command.Args().First(), command.Args().Get(1)
	if wantsClear {
		contactId = ""
	}
	if err := client.SetAgentNodeContact(ctx, connection, path, contactId); err != nil {
		return describeError(command, err)
	}
	if contactId == "" {
		_, _ = fmt.Fprintf(command.Writer, "%s no longer names a contact card\n", path)
		return nil
	}
	_, _ = fmt.Fprintf(command.Writer, "%s is now about contact %s\n", path, contactId)
	return nil
}

func runAgentGraphForget(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("forget what? teanode agent memory forget people/alice-chen --number 2")
	}
	path := command.Args().First()
	number := int(command.Int("number"))
	// Without a number the whole subtree goes, and none of it is
	// recoverable: the page, every fact on it, and whatever was filed
	// underneath -- which for a root is most of what the agent knows.
	// One fact is not asked about, because taking out one sentence is what
	// this command is mostly used for. That fact is deleted, not struck:
	// what is left of it is its words in the page's history and a note to
	// the agent that it was unlearned, and it comes back only by filing it
	// again.
	//
	// Asked before the connection is opened, so that a refusal costs
	// nothing and a script finds out what it needs from the first line
	// rather than after authenticating.
	if number <= 0 {
		if err := Confirm(command, fmt.Sprintf("This forgets %s and every page and fact under it, and cannot be undone.", path)); err != nil {
			return err
		}
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	if number > 0 {
		if err := client.DeleteAgentFact(ctx, connection, path, number); err != nil {
			return describeError(command, err)
		}
		_, _ = fmt.Fprintf(command.Writer, "forgot %s#%d\n", path, number)
		return nil
	}
	if err := client.DeleteAgentNode(ctx, connection, path); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "forgot %s and everything under it\n", path)
	return nil
}

// A page says what it says now; this says how it got there. The column
// that matters is who: a sentence the person wrote stands, and one a
// nightly run wrote is a summary that can be rewritten.
func runAgentGraphHistory(ctx context.Context, command *cli.Command) error {
	path := command.Args().First()
	if path == "" {
		return fmt.Errorf("which page?")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	revisions, err := client.ListAgentPageHistory(ctx, connection, path, int(command.Int("first")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(revisions)
	}
	if len(revisions) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "nothing has happened to that page yet")
		return nil
	}
	rows := make([][]string, 0, len(revisions))
	for _, revision := range revisions {
		// The words as they were, where words moved: a summary rewritten
		// overnight is the change somebody most often wants to undo.
		was := revision.Before
		if len(was) > 60 {
			was = was[:60] + "…"
		}
		rows = append(rows, []string{
			strconv.Itoa(revision.Revision),
			revision.CreatedAt.Format("2 Jan 15:04"),
			revision.Summary,
			was,
		})
	}
	return PrintTable([]string{"#", "when", "what happened", "was"}, rows)
}

func runAgentGraphLearned(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	facts, err := client.ListAgentLearned(ctx, connection, int(command.Int("days")), int(command.Int("first")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(facts)
	}
	if len(facts) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "nothing filed in that time")
		return nil
	}
	rows := make([][]string, 0, len(facts))
	for _, row := range facts {
		quote := ""
		if len(row.Fact.Evidence) > 0 {
			quote = row.Fact.Evidence[0].Quote
		}
		rows = append(rows, []string{
			row.Fact.CreatedAt.Format("2 Jan 15:04"),
			row.Path + "#" + strconv.Itoa(row.Fact.Number),
			row.Fact.Text,
			quote,
		})
	}
	return PrintTable([]string{"filed", "where", "what", "from"}, rows)
}

// --- knowledge --------------------------------------------------------

func runKnowledgeList(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	sources, err := client.ListAgentKnowledgeSources(ctx, connection)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(sources)
	}
	if len(sources) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "nothing is indexed yet. teanode agent knowledge add <name> <path> --computer <name>")
		return nil
	}
	rows := make([][]string, 0, len(sources))
	for _, source := range sources {
		rows = append(rows, knowledgeSourceRow(source))
	}
	return PrintTable(knowledgeSourceHeaders, rows)
}

var knowledgeSourceHeaders = []string{"id", "name", "kind", "where", "state", "documents", "passages", ""}

// knowledgeSourceRow is one source as the list prints it, so that a
// source printed on its own after a change reads the same as the line it
// will be in the list.
func knowledgeSourceRow(source *client.AgentKnowledgeSource) []string {
	state := "idle"
	switch {
	case !source.Enabled:
		state = "off"
	case source.More:
		state = "reading"
	case source.LastError != "":
		state = "waiting"
	}
	where := source.Specification.Path
	if source.Specification.Format == models.FormatTyped || where == "" {
		where = source.Specification.Type
	}
	if source.Specification.Computer != "" {
		where += " on " + source.Specification.Computer
	}
	if source.Specification.Type != "" && source.Specification.Format != models.FormatTyped {
		where += " (" + source.Specification.Type + ")"
	}
	note := source.LastError
	// Whose commits it could not place comes first: it is the one
	// that makes everything downstream quietly empty, and the one a
	// person can fix in a minute by marking their own card.
	if note == "" && len(source.UnknownAuthors) > 0 {
		note = "commits by " + strings.Join(source.UnknownAuthors, ", ") +
			"; none of them is you — teanode contact me <id>"
	}
	// Then what it read less of than the path it was given: the checkouts
	// under it too little of whose history is the person's own, kept to
	// what git says about them. Said with the way to disagree, because a
	// program that quietly reads less than it was pointed at is one
	// nobody can argue with.
	if note == "" && source.CheckoutsKeptToProfile > 0 {
		note = plural(source.CheckoutsKeptToProfile, "checkout", "checkouts") +
			" barely any of which is your work: kept to their profile, " +
			plural(source.FilesKeptToProfile, "file", "files") +
			" not read — --own-commits-at-least sets the bar, --read-every-checkout removes it"
	}
	return []string{
		source.ID, source.Name, source.Kind, where, state,
		strconv.Itoa(source.DocumentCount), strconv.Itoa(source.ChunkCount), note,
	}
}

// runKnowledgeSearch searches what the sources indexed.
//
// The same search the agent's knowledge tool runs, printed the way the
// tool reads it: an identifier looked up exactly first, then the
// passages, each under the document it came from. A passage is somebody
// else's text -- a commit message, a chat post -- so it goes through
// ForTerminal before it is written out.
func runKnowledgeSearch(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("search for what? teanode agent knowledge search \"the migration that failed\"")
	}
	if command.String("computer") != "" && command.String("directory") == "" {
		return usage("--computer says which computer's --directory to search; give the directory too")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	found, err := client.SearchAgentDocuments(ctx, connection, &client.AgentDocumentQuery{
		Words: strings.Join(command.Args().Slice(), " "), First: int(command.Int("first")), Offset: int(command.Int("offset")),
		SourceID: command.String("source"), Directory: command.String("directory"), ComputerName: command.String("computer"),
	})
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(found)
	}
	if found == nil || (len(found.Passages) == 0 && len(found.Definitions) == 0) {
		if command.Int("offset") > 0 {
			_, _ = fmt.Fprintf(command.Writer, "no passages past the first %d\n", command.Int("offset"))
			return nil
		}
		_, _ = fmt.Fprintln(command.Writer, "nothing in what has been indexed is about that")
		return nil
	}
	if len(found.Definitions) > 0 {
		_, _ = fmt.Fprintln(command.Writer, "Defined in:")
		for _, definition := range found.Definitions {
			_, _ = fmt.Fprintf(command.Writer, "  %s (%s) — %s:%d  [%s]\n",
				ForTerminal(definition.Symbol), ForTerminal(definition.Kind),
				ForTerminal(definition.ExternalID), definition.Line, definition.DocumentID)
		}
		_, _ = fmt.Fprintln(command.Writer)
	}
	if len(found.Directories) > 0 {
		_, _ = fmt.Fprintln(command.Writer, "Where these are (--directory searches inside one):")
		for _, hits := range found.Directories {
			_, _ = fmt.Fprintf(command.Writer, "  %s — %s, %s\n", ForTerminal(hits.Directory), plural(hits.PassageCount, "1 passage", "%d passages"), ForTerminal(hits.Source))
		}
		_, _ = fmt.Fprintln(command.Writer)
	}
	for _, passage := range found.Passages {
		heading := ForTerminal(passage.Title)
		if passage.Author != "" {
			heading += " — " + ForTerminal(passage.Author)
		}
		if passage.HappenedAt != nil {
			heading += " — " + passage.HappenedAt.Format("2 Jan 2006")
		}
		if passage.Source != "" {
			heading += " — " + ForTerminal(passage.Source)
		}
		_, _ = fmt.Fprintf(command.Writer, "%s  [%s#%d]\n", heading, passage.DocumentID, passage.Number)
		_, _ = fmt.Fprintln(command.Writer, indent(ForTerminal(passage.Text), "  "))
		_, _ = fmt.Fprintln(command.Writer)
	}
	if !found.Meaningful {
		_, _ = fmt.Fprintln(command.Writer, "(found by words alone; this deployment cannot search by meaning)")
	}
	if found.NextOffset > 0 {
		_, _ = fmt.Fprintf(command.Writer, "… %s; search again with --offset %d\n",
			countMore(found.MoreCount, found.IsMoreCountLowerBound, "passages"), found.NextOffset)
	}
	if found.IsSearchPartial {
		_, _ = fmt.Fprintln(command.Writer, "This search looked at part of the matching passages. Narrow it to one source or use more specific words.")
	}
	return nil
}

// runKnowledgeRead reads one indexed document, a slice at a time.
func runKnowledgeRead(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("read which? give the identifier a search printed: teanode agent knowledge read <document-id>")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	extract, err := client.ReadAgentDocument(ctx, connection,
		command.Args().First(), int(command.Int("from")), int(command.Int("first")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(extract)
	}
	if extract == nil {
		return fmt.Errorf("there is no document %q", command.Args().First())
	}
	_, _ = fmt.Fprintln(command.Writer, ForTerminal(extract.Title))
	if extract.URL != "" {
		_, _ = fmt.Fprintln(command.Writer, ForTerminal(extract.URL))
	}
	if extract.Author != "" {
		_, _ = fmt.Fprintln(command.Writer, "by "+ForTerminal(extract.Author))
	}
	if extract.Source != "" {
		_, _ = fmt.Fprintln(command.Writer, "from "+ForTerminal(extract.Source))
	}
	_, _ = fmt.Fprintln(command.Writer)
	_, _ = fmt.Fprintln(command.Writer, ForTerminal(extract.Text))
	if extract.Next > 0 {
		_, _ = fmt.Fprintf(command.Writer, "\n… %d characters more: teanode agent knowledge read %s --from %d\n",
			extract.Total-extract.Next, extract.DocumentID, extract.Next)
	}
	return nil
}

func runKnowledgeAdd(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("give it a name and a path: teanode agent knowledge add work ~/projects --computer laptop")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	fields := map[string]any{
		"name":   command.Args().First(),
		"kind":   command.String("kind"),
		"format": command.String("format"),
	}
	if sourceType := command.String("type"); sourceType != "" {
		// The type says the kind and the format; its settings say the rest.
		settings, err := knowledgeSettings(command.StringSlice("setting"))
		if err != nil {
			return err
		}
		fields = map[string]any{"name": command.Args().First(), "type": sourceType, "settings": settings}
	}
	if command.Args().Len() > 1 {
		fields["path"] = command.Args().Get(1)
	}
	for flag, name := range map[string]string{
		"computer": "computer", "under": "rootPath", "cron": "cron", "mailbox": "mailboxId",
	} {
		if value := command.String(flag); value != "" {
			fields[name] = value
		}
	}
	source, err := client.SaveAgentKnowledgeSource(ctx, connection, fields)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(source)
	}
	what := command.Args().Get(1)
	if what == "" {
		what = source.Specification.Type
	}
	_, _ = fmt.Fprintf(command.Writer, "indexing %s as %q; the first pass starts within the minute\n", what, source.Name)
	// A records folder is empty until something fills it, and a person who
	// adds one and waits for documents that never come has no way of
	// knowing that from the source's page. Say here what has to happen
	// next, and where the shape of a record is written down.
	if source.Specification.Format == models.FormatRecords {
		_, _ = fmt.Fprintln(command.Writer, "write records as JSON lines under that folder; a refresh script there runs before each scan (see docs/subsystems/memory.md)")
	}
	return nil
}

// runKnowledgeSet changes a source that already exists.
//
// Until now the only way to move a source's directory, file what it finds
// somewhere else, or read it at another hour was to remove it and add it
// again -- and removing one forgets every document and chunk it ever
// produced, which for a checkout or a chat archive is hours of reading
// and the embedding bill that went with it. Only the flags given are
// sent, and the API leaves a field it is not given alone, so changing the
// cron cannot quietly reset where what it finds is filed.
func runKnowledgeSet(ctx context.Context, command *cli.Command) error {
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	fields := map[string]any{"sourceId": source.ID}
	for flag, name := range map[string]string{
		"name": "name", "path": "path", "under": "rootPath",
		"cron": "cron", "format": "format", "mailbox": "mailboxId", "computer": "computer",
	} {
		if value := command.String(flag); value != "" {
			fields[name] = value
		}
	}
	// A flag that is a yes or a no cannot be told apart from one nobody
	// gave by its value, so it is sent only when it was actually typed:
	// otherwise `set work --cron ...` would quietly turn this off.
	if command.IsSet("read-every-checkout") {
		fields["readEveryCheckout"] = command.Bool("read-every-checkout")
	}
	// The same, for a number whose zero means something: nobody typing
	// --name should have the pace of the history put back to the
	// program's own.
	if command.IsSet("commits-per-pass") {
		fields["commitsPerPass"] = command.Int("commits-per-pass")
	}
	if command.IsSet("own-commits-at-least") {
		fields["ownCommitsAtLeast"] = command.Int("own-commits-at-least")
	}
	if sourceType := command.String("type"); sourceType != "" {
		fields["type"] = sourceType
	}
	if given := command.StringSlice("setting"); len(given) > 0 {
		// The settings the source has, with the ones given changed: the
		// server keeps them whole, so the ones not given are sent as
		// they are.
		settings := map[string]any{}
		// Another type's settings mean nothing to this one.
		sameType := command.String("type") == "" || command.String("type") == source.Specification.Type
		if sameType && len(source.Specification.Settings) > 0 {
			if err := json.Unmarshal(source.Specification.Settings, &settings); err != nil {
				return err
			}
		}
		changed, err := knowledgeSettings(given)
		if err != nil {
			return err
		}
		// Only what the type declares now: a setting an update of the
		// type renamed or dropped would otherwise make the save refused.
		typeName := command.String("type")
		if typeName == "" {
			typeName = source.Specification.Type
		}
		if installed, err := client.ListAgentSourceTypes(ctx, connection); err == nil {
			for _, sourceType := range installed {
				if sourceType.Name != typeName {
					continue
				}
				declared := map[string]bool{}
				for _, setting := range sourceType.Settings {
					declared[setting.Name] = true
				}
				for name := range settings {
					if !declared[name] {
						delete(settings, name)
					}
				}
			}
		}
		if settings == nil {
			// A source without settings yet stores them as null.
			settings = map[string]any{}
		}
		for name, value := range changed {
			settings[name] = value
		}
		fields["settings"] = settings
	}
	if len(fields) == 1 {
		return fmt.Errorf("what should change? --name, --path, --under, --cron, --format, --mailbox, --type, --setting, --computer, --read-every-checkout, --commits-per-pass or --own-commits-at-least")
	}
	changed, err := client.SaveAgentKnowledgeSource(ctx, connection, fields)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(changed)
	}
	return PrintTable(knowledgeSourceHeaders, [][]string{knowledgeSourceRow(changed)})
}

func runKnowledgeSync(ctx context.Context, command *cli.Command) error {
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	if err := client.SyncAgentKnowledgeSource(ctx, connection, source.ID); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "reading %s again; it starts within the minute\n", source.Name)
	return nil
}

// Pausing is what a person wants when a source turns out to be far larger
// than they meant, and the only way to stop it used to be to forget
// everything it had found. Everything stays; it just is not read again
// until resumed.
func runKnowledgePause(ctx context.Context, command *cli.Command) error {
	return setKnowledgeEnabled(ctx, command, false, "paused %s; nothing it found is lost, and resume reads it again\n")
}

func runKnowledgeResume(ctx context.Context, command *cli.Command) error {
	return setKnowledgeEnabled(ctx, command, true, "reading %s again; it starts within the minute\n")
}

func setKnowledgeEnabled(ctx context.Context, command *cli.Command, enabled bool, said string) error {
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	if _, err := client.SaveAgentKnowledgeSource(ctx, connection, map[string]any{
		"sourceId": source.ID, "enabled": enabled,
	}); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, said, source.Name)
	return nil
}

func runKnowledgeRemove(ctx context.Context, command *cli.Command) error {
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	// Removing a source throws away every document and chunk it ever
	// found, which for a checkout or a chat archive is hours of reading
	// and the embedding bill that went with it. `pause` is what somebody
	// who only wants it to stop reading is after.
	if err := Confirm(command, fmt.Sprintf("This stops reading %s and forgets everything it found; reading it again costs what the first pass cost. Pause keeps it.", source.Name)); err != nil {
		return err
	}
	if err := client.DeleteAgentKnowledgeSource(ctx, connection, source.ID); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "stopped reading %s, and forgot what it found\n", source.Name)
	return nil
}

// knowledgeSourceNamed finds a source by its identifier or its name,
// because a person types the name and a script has the identifier.
func knowledgeSourceNamed(ctx context.Context, command *cli.Command) (*client.Client, *client.AgentKnowledgeSource, error) {
	if command.Args().Len() < 1 {
		return nil, nil, fmt.Errorf("which source? teanode agent knowledge list")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return nil, nil, err
	}
	sources, err := client.ListAgentKnowledgeSources(ctx, connection)
	if err != nil {
		return nil, nil, describeError(command, err)
	}
	wanted := command.Args().First()
	for _, source := range sources {
		if source.ID == wanted || strings.EqualFold(source.Name, wanted) {
			return connection, source, nil
		}
	}
	return nil, nil, fmt.Errorf("there is no source %q; teanode agent knowledge list", wanted)
}

// --- the nightly run --------------------------------------------------

// runDreamRuns lists the runs of one dream: it finds the dream in the log
// for the job that ran it, and lists the runs tagged with that job.
func runDreamRuns(ctx context.Context, command *cli.Command) error {
	dreamId := command.Args().First()
	if dreamId == "" {
		return fmt.Errorf("which dream? give its id, as `teanode agent dream log --json` shows it")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	dreams, err := client.ListAgentDreams(ctx, connection, 200)
	if err != nil {
		return describeError(command, err)
	}
	jobId := ""
	for _, dream := range dreams {
		if dream.ID == dreamId {
			jobId = dream.JobID
		}
	}
	if jobId == "" {
		return fmt.Errorf("no dream %q in the last two hundred, or one from before dreams kept their job", dreamId)
	}
	runs, total, err := client.ListAgentRuns(ctx, connection, 200, 0, jobId)
	if err != nil {
		return describeError(command, err)
	}
	if int64(len(runs)) < total {
		_, _ = fmt.Fprintf(command.Writer, "the first %d of %d\n", len(runs), total)
	}
	if command.Bool("json") {
		return PrintJSON(runs)
	}
	rows := make([][]string, 0, len(runs))
	for _, run := range runs {
		rows = append(rows, []string{run.ID, run.LastAt.Local().Format("15:04:05"),
			fmt.Sprintf("%d/%d", run.Usage.PromptTokens+run.Usage.CacheReadTokens, run.Usage.CompletionTokens), fmt.Sprintf("%.4f", run.Usage.Cost), run.Title})
	}
	return PrintTable([]string{"id", "when", "tokens in/out", "cost", "what"}, rows)
}

func runDreamProgress(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	progress, err := client.ReadAgentReadingProgress(ctx, connection)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(progress)
	}
	_, _ = fmt.Fprintln(command.Writer, (&reading.Progress{Waiting: progress.Waiting, Read: progress.Read, PerHour: progress.PerHour, HoursLeft: progress.HoursLeft, Bootstrapping: progress.Bootstrapping}).Describe())
	return nil
}

func runDreamLog(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	dreams, err := client.ListAgentDreams(ctx, connection, int(command.Int("first")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(dreams)
	}
	if len(dreams) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "it has not dreamed yet")
		return nil
	}
	for _, dream := range dreams {
		_, _ = fmt.Fprintf(command.Writer, "%s  %s\n", dream.StartedAt.Format("Mon 2 Jan, 15:04"), dream.ID)
		var parts []string
		for _, pair := range []struct {
			count int
			what  string
		}{
			{dream.Digested, "read"}, {dream.Filed, "filed"}, {dream.Rewritten, "rewritten"},
			{dream.Moved, "filed away"}, {dream.Dormant, "retired"}, {dream.Embedded, "embedded"},
			{dream.Strengthened, "links reweighted"}, {dream.Associated, "connections noticed"},
			{dream.Rehearsed, "questions rehearsed"},
			// Beside the count, because "12 rehearsed" alone reads as
			// twelve questions memory answered.
			{dream.Gaps, "it could not answer"}, {dream.Unknown, "it could not try"},
			{dream.Revised, "lines an older version left"},
			{dream.OverviewsWritten, "overviews written"},
			{dream.ThemesMade, "themes made"}, {dream.ThemesUpdated, "themes updated"},
			{dream.ReflectionsWritten, "reflections written"},
			{dream.JournalDaysWritten, "journal days written"}, {dream.JournalPeriodsWritten, "journal periods written"},
			{dream.JournalNarrativesRefused, "journal narratives refused"},
			{dream.Merged, "said twice, merged"},
		} {
			if pair.count > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", pair.count, pair.what))
			}
		}
		// A run that has not finished has not decided that nothing needed
		// doing; it has not got to the end of its first phase.
		switch {
		case dream.FinishedAt == nil:
			parts = append([]string{"still working"}, parts...)
		case len(parts) == 0 && dream.LastError == "":
			parts = []string{"nothing needed doing"}
		case len(parts) == 0:
			// The line under it says why there is nothing to count.
			parts = []string{"cut short"}
		}
		if dream.Cost > 0 {
			parts = append(parts, fmt.Sprintf("cost %.2f %s", dream.Cost, dream.Currency))
		}
		_, _ = fmt.Fprintf(command.Writer, "  %s\n", strings.Join(parts, ", "))
		if dream.Backlog > 0 {
			// The pace this run actually read at, and not a number
			// standing in for one. The line said "at this pace" while
			// dividing by a constant two thousand, so a night that read
			// four thousand two hundred reported twice as many nights
			// left as it had -- and the person watching a hundred and
			// fifty thousand documents go by was reading that line to
			// decide whether to wait up.
			//
			// A run still going has not set its pace yet: what it has
			// read so far is what it has read so far, and dividing by
			// that early says ten times too many. That line says what
			// waits and leaves the counting to the run before it.
			if needed, known := dreamsLeft(dream.Backlog, dream.Digested, dream.FinishedAt != nil); known {
				_, _ = fmt.Fprintf(command.Writer, "  %d still waiting, about %d dream(s) at this pace\n", dream.Backlog, needed)
			} else {
				_, _ = fmt.Fprintf(command.Writer, "  %d still waiting\n", dream.Backlog)
			}
		}
		if dream.Coarse {
			_, _ = fmt.Fprintln(command.Writer, "  worked a stretch at a time to keep up; a later dream can go back over it")
		}
		for _, proposal := range dream.Proposals {
			switch proposal.Kind {
			case "gap":
				// Not a suggestion but a question memory could not answer,
				// which is what a night of rehearsal is for.
				_, _ = fmt.Fprintf(command.Writer, "  could not answer: %s\n", proposal.Reason)
			case "linked":
				_, _ = fmt.Fprintf(command.Writer, "  noticed: %s → %s (%s)\n", proposal.Path, proposal.To, proposal.Reason)
			default:
				_, _ = fmt.Fprintf(command.Writer, "  suggests: %s %s → %s (%s)\n", proposal.Kind, proposal.Path, proposal.To, proposal.Reason)
			}
		}
		if dream.LastError != "" {
			_, _ = fmt.Fprintf(command.Writer, "  %s\n", dream.LastError)
		}
	}
	return nil
}

// --- the evaluation ---------------------------------------------------

// A question set is replayed through recall alone: for each question, the
// pages and facts a turn would have been carried, graded against what the
// question says it needs. No model is asked anything, so the whole set
// runs in seconds, costs nothing, and gives the same answer twice over
// the same graph -- which is what makes it worth running before and after
// a night to see what the night was worth.
//
// What it does not measure is the answer. Whether the model then used the
// facts it was given is a second evaluation, with a grader and a bill;
// this one says whether it had them at all, which is the failure the
// memory work of this plan is about.

// The kinds of question a set holds, spelled out because the totals are
// per kind and a typo would otherwise become a kind of its own.
const (
	questionDirect     = "direct"     // the words of the fact itself
	questionParaphrase = "paraphrase" // the same thing said another way
	questionChanged    = "changed"    // a fact that was corrected; the old one must not come back
	questionMultihop   = "multihop"   // needs two pages
	questionAbstain    = "abstain"    // there is nothing to carry, and nothing should be
)

// questionKinds is the same list in the order the totals are printed.
var questionKinds = []string{questionDirect, questionParaphrase, questionChanged, questionMultihop, questionAbstain}

// evaluationQuestion is one question of the set as the file holds it.
// docs/evaluation/README.md describes the shape.
type evaluationQuestion struct {
	ID       string            `json:"id"`
	Question string            `json:"question"`
	Kind     string            `json:"kind"`
	Expects  []evaluationClaim `json:"expects"`
	Forbids  []evaluationClaim `json:"forbids"`

	// ExpectedAnswer is the answer the person gave as right, for the
	// answer evaluation; "not known" for an abstain question.
	// OutdatedAnswer is what was true once, for a changed question.
	ExpectedAnswer string `json:"expectedAnswer,omitempty"`
	OutdatedAnswer string `json:"outdatedAnswer,omitempty"`

	// Plan is the retrieval plan a live turn would follow for the
	// question, replayed with --mode planned.
	Plan *client.AgentRetrievalPlan `json:"plan,omitempty"`
}

// evaluationClaim is a fact the question needs recall to carry, or must
// not carry: the page it sits on and the words it says. A claim with no
// words is about the page alone -- anything carried from it answers it --
// which is how an abstain question says "nothing from here".
type evaluationClaim struct {
	Path  string   `json:"path"`
	Words []string `json:"words"`
}

// evaluationOutcome is how one question did, and why when it missed.
type evaluationOutcome struct {
	Hit bool `json:"hit"`

	// Failed names the first expectation that was not met, in the words a
	// person would use to look for it themselves.
	Failed string `json:"failed,omitempty"`
}

// evaluationResult is one row of the table and of the JSON.
type evaluationResult struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Question string `json:"question"`
	Hit      bool   `json:"hit"`
	Failed   string `json:"failed,omitempty"`

	// Carried is every fact recall would have put in front of the model,
	// as the page cites it, so a miss can be read without running the
	// question again by hand.
	Carried []string `json:"carried"`
}

// evaluationTotal is how one kind of question did.
type evaluationTotal struct {
	Kind  string `json:"kind"`
	Hits  int    `json:"hits"`
	Asked int    `json:"asked"`
}

// evaluationReport is the whole run, for --json.
type evaluationReport struct {
	// RetrievalMode is how recall ran: basic, the question's own search
	// alone, or planned, following each question's plan where it has one;
	// PlannedCount is how many questions did follow a plan.
	RetrievalMode string `json:"retrievalMode"`
	PlannedCount  int    `json:"plannedCount"`

	Questions []*evaluationResult `json:"questions"`
	Totals    []*evaluationTotal  `json:"totals"`
	Hits      int                 `json:"hits"`
	Asked     int                 `json:"asked"`
}

// gradeRecall says whether what recall carried holds the facts a question
// needs, and names the first expectation that was not met.
//
// Given the carried set rather than a connection, so that the grading --
// which is the part with rules in it -- is tested without a server.
func gradeRecall(question evaluationQuestion, carried []*client.AgentRecalledPage) evaluationOutcome {
	// An abstain question is the one kind whose expectations are only
	// negative: it exists to catch memory that answers anyway. One that
	// lists expects is a mistake in the file rather than a graph that
	// forgot something, and saying so is more use than grading it.
	if question.Kind == questionAbstain && len(question.Expects) > 0 {
		return evaluationOutcome{Failed: "an abstain question expects nothing; drop its expects or change its kind"}
	}
	for _, claim := range question.Expects {
		if !carriesClaim(carried, claim) {
			return evaluationOutcome{Failed: "did not carry " + describeClaim(claim)}
		}
	}
	for _, claim := range question.Forbids {
		if carriesClaim(carried, claim) {
			return evaluationOutcome{Failed: "carried " + describeClaim(claim)}
		}
	}
	return evaluationOutcome{Hit: true}
}

// carriesClaim says whether the carried pages hold a fact on the claim's
// page containing every one of its words, compared without case, or carry
// them in the page's opening or its overview section: what a turn is
// shown is what counts, and an overview's paragraph is shown as much as a
// fact's sentence.
func carriesClaim(carried []*client.AgentRecalledPage, claim evaluationClaim) bool {
	path := strings.TrimSpace(claim.Path)
	for _, page := range carried {
		if page == nil || !claimReaches(path, strings.TrimSpace(page.Path)) {
			continue
		}
		for _, fact := range page.Facts {
			if fact == nil {
				continue
			}
			if factSays(fact.Text, claim.Words) {
				return true
			}
		}
		if len(claim.Words) > 0 && (factSays(page.Summary, claim.Words) || factSays(page.Overview, claim.Words)) {
			return true
		}
	}
	return false
}

// claimReaches says whether a page answers for a path the question set
// names: the page itself, or one filed under it.
//
// A night divides a page that has grown too long, and what was
// work/portal#12 becomes work/portal/deployments#3. That is the graph
// working, not the graph losing the fact -- but a question set written
// before the division names the parent, and grading on the exact path
// turned every division into a failed question. Six of twenty failed
// that way the first afternoon the pages were big enough to divide,
// which reads as recall regressing and is nothing of the kind.
func claimReaches(wanted, carried string) bool {
	return strings.EqualFold(carried, wanted) ||
		strings.HasPrefix(strings.ToLower(carried), strings.ToLower(wanted)+"/")
}

// factSays is whether one fact contains every word of a claim.
func factSays(text string, words []string) bool {
	lowered := strings.ToLower(text)
	for _, word := range words {
		if !strings.Contains(lowered, strings.ToLower(strings.TrimSpace(word))) {
			return false
		}
	}
	return true
}

// describeClaim is a claim as a person would say it out loud.
func describeClaim(claim evaluationClaim) string {
	if len(claim.Words) == 0 {
		return "anything on " + claim.Path
	}
	return claim.Path + " saying \"" + strings.Join(claim.Words, " ") + "\""
}

// readQuestionSet reads the file and refuses anything the grading could
// only misreport: a question of no kind, one that asks nothing, two with
// the same identifier.
func readQuestionSet(path string) ([]evaluationQuestion, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var questions []evaluationQuestion
	if err := json.Unmarshal(content, &questions); err != nil {
		return nil, fmt.Errorf("%s is not a list of questions: %w", path, err)
	}
	if len(questions) == 0 {
		return nil, fmt.Errorf("%s holds no questions", path)
	}
	seen := map[string]bool{}
	for index, question := range questions {
		where := question.ID
		if where == "" {
			where = "question " + strconv.Itoa(index+1)
		}
		if strings.TrimSpace(question.ID) == "" {
			return nil, fmt.Errorf("%s has no id; the table and the totals are read by it", where)
		}
		if strings.TrimSpace(question.Question) == "" {
			return nil, fmt.Errorf("%s asks nothing", where)
		}
		if !knownQuestionKind(question.Kind) {
			return nil, fmt.Errorf("%s is of kind %q; it has to be one of %s", where, question.Kind, strings.Join(questionKinds, ", "))
		}
		if seen[question.ID] {
			return nil, fmt.Errorf("two questions are called %q", question.ID)
		}
		seen[question.ID] = true
	}
	return questions, nil
}

func knownQuestionKind(kind string) bool {
	for _, known := range questionKinds {
		if kind == known {
			return true
		}
	}
	return false
}

// surveyPollEvery is how often the command asks whether a survey it
// started has finished; a read that failed for a passing reason is tried
// again after twice as long each time, up to surveyRetryLongest; and
// after surveyWaitLongest the command stops waiting and says how to look
// again. A survey is bounded at about twenty minutes on the server, so a
// wait that long is a server that has not been answering. Variables so
// that a test need not wait.
var (
	surveyPollEvery    = 3 * time.Second
	surveyRetryLongest = time.Minute
	surveyWaitLongest  = 30 * time.Minute
)

func newAgentSurveyCommand() *cli.Command {
	return &cli.Command{
		Name: "survey",
		Usage: "answer a broad question about a whole area of what your agent knows -- a theme, a page and what is under it, or everything -- " +
			"by asking each overview in it for its part and combining the parts into a report with citations; " +
			"minutes, about one model call a page and one more, priced as runs of kind survey",
		Description: "The survey runs on the server as background work. This command starts it and asks every few\n" +
			"seconds whether it has finished, so no request is held open for the minutes it takes. A read that\n" +
			"fails for a passing reason is tried again; after thirty minutes it stops waiting. Stopping the\n" +
			"command leaves the survey running, to be read with 'teanode agent background show <id>'.",
		ArgsUsage: "<question>",
		Flags: []cli.Flag{JSONFlag(),
			&cli.StringFlag{Name: "scope", Usage: "the page to survey under, such as themes/<one> or projects/<one>; everything when left out"},
			&cli.BoolFlag{Name: "no-wait", Usage: "print the id of the survey and return; 'teanode agent background show <id>' reads it"},
		},
		Action: runAgentSurvey,
	}
}

func runAgentSurvey(ctx context.Context, command *cli.Command) error {
	question := strings.TrimSpace(strings.Join(command.Args().Slice(), " "))
	if question == "" {
		return fmt.Errorf("ask something: teanode agent survey \"what are the strengths and weaknesses of these projects?\"")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	work, err := client.StartAgentSurvey(ctx, connection, question, strings.TrimSpace(command.String("scope")))
	if err != nil {
		return describeError(command, err)
	}
	if work == nil {
		return fmt.Errorf("the server started no survey")
	}
	if command.Bool("no-wait") {
		if command.Bool("json") {
			return PrintJSON(work)
		}
		_, _ = fmt.Fprintf(command.Writer, "%s\n", work.ID)
		return nil
	}
	work, err = waitForSurvey(ctx, command, connection, work.ID)
	if err != nil {
		return err
	}
	if command.Bool("json") {
		return PrintJSON(work)
	}
	if work.WorkStatus != "done" {
		return fmt.Errorf("the survey %s %s: %s", work.ID, backgroundWorkState(work), work.ErrorMessage)
	}
	_, _ = fmt.Fprintln(command.Writer, strings.TrimSpace(ForTerminal(work.ResultText)))
	if len(work.RunIDs) > 0 {
		_, _ = fmt.Fprintf(command.Writer, "\nThe runs, each openable with 'teanode agent run show': %s\n", strings.Join(work.RunIDs, ", "))
	}
	_, _ = fmt.Fprintf(command.Writer, "The survey is %s; 'teanode agent background show %s' reads it again.\n", work.ID, work.ID)
	return nil
}

// waitForSurvey asks for a survey until it has finished. A read that
// fails for a passing reason -- the server restarting behind its proxy, a
// network that dropped -- is tried again, less often each time, since the
// survey goes on on the server regardless. Every way out other than the
// survey finishing names it, so that it can be looked at again.
func waitForSurvey(ctx context.Context, command *cli.Command, connection *client.Client, workId string) (*client.AgentBackgroundWork, error) {
	lookAgain := fmt.Sprintf("'teanode agent background show %s' reads it", workId)
	giveUpAt := time.Now().Add(surveyWaitLongest)
	wait := surveyPollEvery
	for {
		work, err := client.GetAgentBackgroundWork(ctx, connection, workId)
		switch {
		case ctx.Err() != nil:
			return nil, fmt.Errorf("stopped waiting; the survey goes on as %s, and %s", workId, lookAgain)
		case err == nil && work == nil:
			return nil, fmt.Errorf("the server has no survey %s any more", workId)
		case err == nil && work.IsFinished():
			return work, nil
		case err == nil:
			wait = surveyPollEvery
		case client.IsTransient(err):
			wait = min(2*wait, surveyRetryLongest)
			_, _ = fmt.Fprintf(command.ErrWriter, "cannot read the survey %s just now, trying again in %s: %s\n", workId, wait, errorprefix.ForPerson(err))
		default:
			return nil, describeError(command, fmt.Errorf("cannot read the survey %s, which may go on; %s: %w", workId, lookAgain, err))
		}
		if time.Now().Add(wait).After(giveUpAt) {
			return nil, fmt.Errorf("stopped waiting after %s; the survey %s may go on, and %s", surveyWaitLongest, workId, lookAgain)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("stopped waiting; the survey goes on as %s, and %s", workId, lookAgain)
		case <-time.After(wait):
		}
	}
}

// runAgentGraphRecall is one question through the same recall a turn
// uses, printed rather than graded.
//
// The query behind it was reachable only by writing a question set and
// running `memory evaluate` over it, which answers hit or miss and not
// "why did it not know that?". Asking costs nothing -- no model is asked
// anything, and a page recall expands here is not marked as used, so the
// same graph answers the same twice and asking does not itself change
// what tomorrow's night reads.
func runAgentGraphRecall(ctx context.Context, command *cli.Command) error {
	question := strings.TrimSpace(strings.Join(command.Args().Slice(), " "))
	if question == "" {
		return fmt.Errorf("ask something: teanode agent memory recall \"when does the portal ship?\"")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	plan := retrievalPlanOf(command)
	if command.Bool("explain") {
		return explainAgentGraphRecall(ctx, command, connection, question, plan)
	}
	recalled, err := client.RecallAgentMemory(ctx, connection, question, plan)
	if err != nil {
		return describeError(command, err)
	}
	var carried []*client.AgentRecalledPage
	if recalled != nil {
		carried = recalled.Pages
	}
	if command.Bool("json") {
		return PrintJSON(carried)
	}
	if len(carried) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "that question carries nothing from the graph")
		return nil
	}
	for index, page := range carried {
		if page == nil {
			continue
		}
		if index > 0 {
			_, _ = fmt.Fprintln(command.Writer)
		}
		_, _ = fmt.Fprintln(command.Writer, page.Path)
		for _, fact := range page.Facts {
			if fact == nil {
				continue
			}
			_, _ = fmt.Fprintf(command.Writer, "#%d %s\n", fact.Number, fact.Text)
		}
	}
	return nil
}

// retrievalPlanOf is the plan the --search and --broad flags describe, or
// nil for basic recall.
func retrievalPlanOf(command *cli.Command) *client.AgentRetrievalPlan {
	searches := command.StringSlice("search")
	if len(searches) == 0 && !command.Bool("broad") {
		return nil
	}
	return &client.AgentRetrievalPlan{Searches: searches, IsBroad: command.Bool("broad")}
}

// explainAgentGraphRecall prints why recall carried what it did for a
// question: the mode and plan, each query and what its lists found, then
// every page and every fact the queries found, with its fused rank, its
// rank in each list, and what became of it.
func explainAgentGraphRecall(ctx context.Context, command *cli.Command, connection *client.Client, question string, plan *client.AgentRetrievalPlan) error {
	recalled, err := client.ExplainAgentRecall(ctx, connection, question, plan)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(recalled)
	}
	if recalled == nil || recalled.Explanation == nil {
		_, _ = fmt.Fprintln(command.Writer, "that question carries nothing from the graph")
		return nil
	}
	explanation := recalled.Explanation
	writer := command.Writer
	_, _ = fmt.Fprintf(writer, "retrieval %s\n", explanation.RetrievalMode)
	for _, query := range explanation.Queries {
		_, _ = fmt.Fprintf(writer, "\n%s (%s): %s\n", query.QueryID, query.QueryKind, query.QueryText)
		for _, search := range explanation.Searches {
			if search.QueryID == query.QueryID {
				_, _ = fmt.Fprintf(writer, "  %-50s %d\n", search.SearchName, search.FoundCount)
			}
		}
	}
	if explanation.IsBroadNoteCarried {
		_, _ = fmt.Fprintln(writer, "\nthe turn is told a survey reads the whole area")
	}
	_, _ = fmt.Fprintf(writer, "\ntokens spent %d of %d\n\npages (fused rank, then where each list put it)\n", explanation.TokensSpent, explanation.TokenBudget)
	for _, page := range explanation.Pages {
		line := fmt.Sprintf("%3s  %-18s %s  [%s]", rankText(page.FusedRank), page.RecallDecision, page.Path, ranksText(page.Ranks))
		if page.RecallDecision == "carried" {
			line += fmt.Sprintf("  (%d facts, %d tokens", page.CarriedFactCount, page.TokenCount)
			if page.OverviewSectionHeading != "" {
				line += ", section \"" + page.OverviewSectionHeading + "\" " + page.SectionChoice
			} else if page.SectionChoice != "none" {
				line += ", section " + page.SectionChoice
			}
			line += ")"
		}
		_, _ = fmt.Fprintln(writer, line)
	}
	_, _ = fmt.Fprintln(writer, "\nfacts (fused rank, then where each list put it)")
	for _, fact := range explanation.Facts {
		_, _ = fmt.Fprintf(writer, "%3s  %-18s %s  [%s]\n", rankText(fact.FusedRank), fact.RecallDecision, fact.Reference, ranksText(fact.Ranks))
	}
	return nil
}

// rankText is a rank, or a dash for none.
func rankText(rank int) string {
	if rank == 0 {
		return "-"
	}
	return strconv.Itoa(rank)
}

// ranksText is where each list put a page or fact, as "query list #rank".
func ranksText(ranks []*client.AgentRecallRank) string {
	parts := make([]string, 0, len(ranks))
	for _, rank := range ranks {
		parts = append(parts, fmt.Sprintf("%s %s #%d", rank.QueryID, strings.TrimPrefix(strings.TrimPrefix(rank.SearchName, "pages "), "facts "), rank.Rank))
	}
	return strings.Join(parts, "; ")
}

func runAgentGraphEvaluate(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("which question set? teanode agent memory evaluate docs/evaluation/memory-questions.json")
	}
	questions, err := readQuestionSet(command.Args().First())
	if err != nil {
		return err
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	mode := command.String("mode")
	if mode != "basic" && mode != "planned" {
		return fmt.Errorf("--mode is basic or planned, not %q", mode)
	}
	report := &evaluationReport{RetrievalMode: mode, Questions: make([]*evaluationResult, 0, len(questions)), Asked: len(questions)}
	for _, question := range questions {
		var plan *client.AgentRetrievalPlan
		if command.String("mode") == "planned" {
			plan = question.Plan
		}
		recalled, err := client.RecallAgentMemory(ctx, connection, question.Question, plan)
		if err != nil {
			return describeError(command, err)
		}
		if recalled != nil && recalled.RetrievalMode == "planned" {
			report.PlannedCount++
		}
		var carried []*client.AgentRecalledPage
		if recalled != nil {
			carried = recalled.Pages
		}
		outcome := gradeRecall(question, carried)
		if outcome.Hit {
			report.Hits++
		}
		report.Questions = append(report.Questions, &evaluationResult{
			ID:       question.ID,
			Kind:     question.Kind,
			Question: question.Question,
			Hit:      outcome.Hit,
			Failed:   outcome.Failed,
			Carried:  citeCarried(carried),
		})
	}
	report.Totals = totalsByKind(report.Questions)

	if command.Bool("json") {
		if err := PrintJSON(report); err != nil {
			return err
		}
		return missedQuestions(report)
	}
	rows := make([][]string, 0, len(report.Questions))
	for _, result := range report.Questions {
		outcome := "hit"
		if !result.Hit {
			outcome = "miss"
		}
		rows = append(rows, []string{result.Kind, result.ID, outcome, result.Failed})
	}
	if err := PrintTable([]string{"kind", "id", "", "what it missed"}, rows); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(command.Writer)
	for _, total := range report.Totals {
		_, _ = fmt.Fprintf(command.Writer, "%s: %d of %d\n", total.Kind, total.Hits, total.Asked)
	}
	_, _ = fmt.Fprintf(command.Writer, "all: %d of %d\n", report.Hits, report.Asked)
	_, _ = fmt.Fprintf(command.Writer, "retrieval %s (%d of %d questions followed a plan)\n", report.RetrievalMode, report.PlannedCount, report.Asked)
	return missedQuestions(report)
}

// answerResult is one question answered from one source, and graded.
type answerResult struct {
	ID               string  `json:"id"`
	Kind             string  `json:"kind"`
	AnswerFrom       string  `json:"answerFrom"`
	AnswerVerdict    string  `json:"answerVerdict"`
	VerdictReason    string  `json:"verdictReason"`
	AnswerText       string  `json:"answerText"`
	Cost             float64 `json:"cost"`
	AnswerDurationMS int     `json:"answerDurationMS"`
}

// answerTotal is how one source did over the whole set.
type answerTotal struct {
	AnswerFrom string `json:"answerFrom"`
	Asked      int    `json:"asked"`
	// ScorePercent counts a right answer, and a right "not known" to an
	// abstain question, as one, and a partial answer as a half.
	ScorePercent float64        `json:"scorePercent"`
	Verdicts     map[string]int `json:"verdicts"`
	Cost         float64        `json:"cost"`
	Currency     string         `json:"currency"`
	// MeanAnswerMS is how long an answer took on average, grading aside.
	MeanAnswerMS int `json:"meanAnswerMS"`
}

// answerScore is what one graded answer is worth.
func answerScore(kind, verdict string) float64 {
	switch {
	case kind == questionAbstain:
		if verdict == "not_known" {
			return 1
		}
		return 0
	case verdict == "correct":
		return 1
	case verdict == "partial":
		return 0.5
	}
	return 0
}

// runAgentGraphAnswers answers each question from each source asked for,
// has each answer graded against the one the person gave, and totals the
// grades by source: the numbers that say what extracted memory is worth
// over the documents it was read from.
func runAgentGraphAnswers(ctx context.Context, command *cli.Command) error {
	if command.Bool("stored") {
		return runAgentMemoryCheckEvaluate(ctx, command)
	}
	if command.Args().Len() < 1 {
		return fmt.Errorf("which question set? teanode agent memory answers <file>")
	}
	questions, err := readQuestionSet(command.Args().First())
	if err != nil {
		return err
	}
	var sources []string
	for _, source := range strings.Split(command.String("from"), ",") {
		source = strings.TrimSpace(source)
		switch source {
		case "memory", "sources", "both", "memory@planned", "both@planned":
			sources = append(sources, source)
		case "agent", "agent@low", "agent@medium", "agent@high",
			"agent+research", "agent@low+research", "agent@medium+research", "agent@high+research":
			sources = append(sources, source)
		case "":
		default:
			return fmt.Errorf("--from %q: memory, sources, both, memory@planned or both@planned (following each question's plan; see agent memory plan), or the agent's own turn: agent, agent@low, agent@medium, agent@high", source)
		}
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	// A turn of the agent itself, thinking hard, runs longer than the
	// minute a request is otherwise given.
	for _, source := range sources {
		if strings.HasPrefix(source, "agent") {
			connection.SetTimeout(10 * time.Minute)
			break
		}
	}
	results := []*answerResult{}
	totals := map[string]*answerTotal{}
	durations := map[string]int{}
	for _, source := range sources {
		totals[source] = &answerTotal{AnswerFrom: source, Verdicts: map[string]int{}}
	}
	for _, question := range questions {
		if strings.TrimSpace(question.ExpectedAnswer) == "" {
			continue
		}
		for _, source := range sources {
			// A question the judgement gave no plan is answered as basic
			// recall would answer it: that is what a live turn does with it.
			answerFrom := source
			var plan *client.AgentRetrievalPlan
			if strings.HasSuffix(source, "@planned") {
				plan = question.Plan
				if plan == nil || (len(plan.Searches) == 0 && !plan.IsBroad) {
					answerFrom = strings.TrimSuffix(source, "@planned")
					plan = nil
				}
			}
			evaluated, err := client.EvaluateAgentAnswer(ctx, connection, question.Question, question.ExpectedAnswer, question.OutdatedAnswer, answerFrom, plan)
			if err != nil {
				return describeError(command, err)
			}
			result := &answerResult{
				ID: question.ID, Kind: question.Kind, AnswerFrom: source,
				AnswerVerdict: evaluated.AnswerVerdict, VerdictReason: evaluated.VerdictReason, AnswerText: evaluated.AnswerText,
				Cost: evaluated.Cost, AnswerDurationMS: evaluated.AnswerDurationMS,
			}
			results = append(results, result)
			total := totals[source]
			total.Asked++
			total.ScorePercent += answerScore(question.Kind, evaluated.AnswerVerdict)
			total.Verdicts[evaluated.AnswerVerdict]++
			total.Cost += evaluated.Cost
			total.Currency = evaluated.Currency
			durations[source] += evaluated.AnswerDurationMS
			if !command.Bool("json") {
				_, _ = fmt.Fprintf(command.Writer, "%-8s %-14s %-9s %s\n", source, question.ID, evaluated.AnswerVerdict, firstRunesOf(evaluated.VerdictReason, 90))
			}
		}
	}
	ordered := make([]*answerTotal, 0, len(sources))
	for _, source := range sources {
		total := totals[source]
		if total.Asked > 0 {
			total.ScorePercent = total.ScorePercent / float64(total.Asked) * 100
			total.MeanAnswerMS = durations[source] / total.Asked
		}
		ordered = append(ordered, total)
	}
	if command.Bool("json") {
		return PrintJSON(map[string]any{"answers": results, "totals": ordered})
	}
	_, _ = fmt.Fprintln(command.Writer)
	for _, total := range ordered {
		verdicts := make([]string, 0, len(total.Verdicts))
		for _, verdict := range []string{"correct", "partial", "not_known", "missed", "stale", "invented", "wrong", "ungraded"} {
			if count := total.Verdicts[verdict]; count > 0 {
				verdicts = append(verdicts, fmt.Sprintf("%d %s", count, verdict))
			}
		}
		_, _ = fmt.Fprintf(command.Writer, "%s: %.0f%% of %d (%s), cost %.2f %s, %.1f s an answer\n",
			total.AnswerFrom, total.ScorePercent, total.Asked, strings.Join(verdicts, ", "), total.Cost, total.Currency, float64(total.MeanAnswerMS)/1000)
	}
	return nil
}

// firstRunesOf is the start of a line, for a table cell.
func firstRunesOf(text string, count int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= count {
		return string(runes)
	}
	return string(runes[:count]) + "…"
}

// missedQuestions is the error a set with a miss in it ends on, so that a
// script running the set before and after a night fails on the set and
// not on the reading of it.
func missedQuestions(report *evaluationReport) error {
	if report.Hits == report.Asked {
		return nil
	}
	return fmt.Errorf("%d of %d questions did not get the facts they needed", report.Asked-report.Hits, report.Asked)
}

// citeCarried is everything recall carried, as the page cites it.
func citeCarried(carried []*client.AgentRecalledPage) []string {
	cited := []string{}
	for _, page := range carried {
		if page == nil {
			continue
		}
		for _, fact := range page.Facts {
			if fact == nil {
				continue
			}
			cited = append(cited, page.Path+"#"+strconv.Itoa(fact.Number))
		}
	}
	return cited
}

// totalsByKind counts the hits of each kind that was asked about, in the
// order the kinds are declared.
func totalsByKind(results []*evaluationResult) []*evaluationTotal {
	hits := map[string]int{}
	asked := map[string]int{}
	for _, result := range results {
		asked[result.Kind]++
		if result.Hit {
			hits[result.Kind]++
		}
	}
	totals := make([]*evaluationTotal, 0, len(questionKinds))
	for _, kind := range questionKinds {
		if asked[kind] == 0 {
			continue
		}
		totals = append(totals, &evaluationTotal{Kind: kind, Hits: hits[kind], Asked: asked[kind]})
	}
	return totals
}

// --- small helpers ----------------------------------------------------

func lastSegmentOf(path string) string {
	if index := strings.LastIndexByte(path, '/'); index >= 0 {
		return path[index+1:]
	}
	return path
}

func maximum(left, right int) int {
	if left > right {
		return left
	}
	return right
}

// dreamsLeft is how many more nights the backlog is, at the pace of the
// night just described, and whether that can be said at all.
//
// A run still going has no pace yet: what it has read so far is what it
// has read so far, and a night a minute old would report a hundred times
// the nights it needs. Its line says what waits and leaves the counting
// to the night before it.
func dreamsLeft(backlog, digested int, finished bool) (int, bool) {
	if !finished || digested <= 0 || backlog <= 0 {
		return 0, false
	}
	return (backlog + digested - 1) / digested, true
}

// knowledgeSettings reads --setting name=value flags. Every value goes as
// text; the server reads it as the type says, a list from a line with
// commas in it and a number or a flag from its spelling.
func knowledgeSettings(pairs []string) (map[string]any, error) {
	settings := map[string]any{}
	for _, pair := range pairs {
		name, value, found := strings.Cut(pair, "=")
		if !found || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("%q is not name=value", pair)
		}
		settings[strings.TrimSpace(name)] = value
	}
	return settings, nil
}

func runKnowledgeSecretList(ctx context.Context, command *cli.Command) error {
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	asked, err := client.ListAgentKnowledgeSourceSecrets(ctx, connection, source.ID)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(asked)
	}
	if len(asked) == 0 {
		_, _ = fmt.Fprintf(command.Writer, "%s asks for no secrets\n", source.Name)
		return nil
	}
	rows := make([][]string, 0, len(asked))
	for _, secret := range asked {
		secretState := "not set"
		if secret.IsSet {
			secretState = "set"
		} else if secret.IsOptional {
			secretState = "not set, optional"
		}
		rows = append(rows, []string{secret.Key, secretState, secret.Description})
	}
	return PrintTable([]string{"key", "state", "what it is"}, rows)
}

func runKnowledgeSecretSet(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 2 {
		return fmt.Errorf("give the source and the key: teanode agent knowledge secret set feed token")
	}
	// A value on the command line is in the shell's history; with none
	// given it is read from the terminal without echoing, or from standard
	// input when there is no terminal.
	given := command.Args().Get(2)
	if given == "" || given == "-" {
		typed, err := ReadSecret("value: ")
		if err != nil {
			return err
		}
		given = typed
	}
	if strings.TrimSpace(given) == "" {
		return fmt.Errorf("give a value, or use `teanode agent knowledge secret clear` to take one away")
	}
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	secret, err := client.SetAgentKnowledgeSourceSecret(ctx, connection, source.ID, command.Args().Get(1), given)
	if err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "kept %s for %s\n", secret.Key, source.Name)
	return nil
}

func runKnowledgeSecretClear(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 2 {
		return fmt.Errorf("give the source and the key")
	}
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	if err := client.ClearAgentKnowledgeSourceSecret(ctx, connection, source.ID, command.Args().Get(1)); err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "forgot %s for %s\n", command.Args().Get(1), source.Name)
	return nil
}

// plannedQuestion is one question's judged plan, as plan prints it.
type plannedQuestion struct {
	ID          string                     `json:"id"`
	Depth       string                     `json:"depth"`
	DepthReason string                     `json:"depthReason"`
	Plan        *client.AgentRetrievalPlan `json:"plan,omitempty"`
	Cost        float64                    `json:"cost"`
	Currency    string                     `json:"currency"`
}

func runAgentGraphPlan(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	var questions []evaluationQuestion
	if command.Bool("stored") {
		stored, err := client.ListAgentEvaluationQuestions(ctx, connection, []string{"confirmed", "corrected"})
		if err != nil {
			return describeError(command, err)
		}
		for _, question := range stored {
			kind := question.QuestionKind
			if !knownQuestionKind(kind) {
				kind = questionDirect
			}
			questions = append(questions, evaluationQuestion{
				ID: question.ID, Question: question.QuestionText, Kind: kind,
				ExpectedAnswer: question.ExpectedAnswer, OutdatedAnswer: question.OutdatedAnswer,
			})
		}
		if len(questions) == 0 {
			return fmt.Errorf("the memory check has no confirmed or corrected questions yet")
		}
	} else {
		if command.Args().Len() < 1 {
			return fmt.Errorf("which question set? teanode agent memory plan <file>, or --stored")
		}
		if questions, err = readQuestionSet(command.Args().First()); err != nil {
			return err
		}
	}
	planned := make([]*plannedQuestion, 0, len(questions))
	var cost float64
	var currency string
	for index := range questions {
		question := &questions[index]
		judged, err := client.JudgeAgentRetrievalPlan(ctx, connection, question.Question)
		if err != nil {
			return describeError(command, err)
		}
		// A question the judgement gave no plan keeps none: a live turn
		// answers it with the question's own search alone.
		question.Plan = nil
		if len(judged.PlannedSearches) > 0 || judged.IsBroad {
			question.Plan = &client.AgentRetrievalPlan{Searches: judged.PlannedSearches, IsBroad: judged.IsBroad}
		}
		planned = append(planned, &plannedQuestion{
			ID: question.ID, Depth: judged.Depth, DepthReason: judged.DepthReason, Plan: question.Plan,
			Cost: judged.Cost, Currency: judged.Currency,
		})
		cost += judged.Cost
		currency = judged.Currency
		if !command.Bool("json") {
			searches := "no plan"
			if question.Plan != nil {
				searches = strings.Join(question.Plan.Searches, "; ")
				if question.Plan.IsBroad {
					searches = strings.TrimPrefix(searches+"; broad", "; ")
				}
			}
			_, _ = fmt.Fprintf(command.Writer, "%-14s %-7s %s\n", question.ID, judged.Depth, firstRunesOf(searches, 100))
		}
	}
	if output := command.String("output"); output != "" {
		content, err := json.MarshalIndent(questions, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(output, append(content, '\n'), 0o600); err != nil {
			return err
		}
	}
	if command.Bool("json") {
		return PrintJSON(planned)
	}
	withPlan := 0
	for _, question := range planned {
		if question.Plan != nil {
			withPlan++
		}
	}
	_, _ = fmt.Fprintf(command.Writer, "%d of %d questions have a plan; %.4f %s\n", withPlan, len(planned), cost, currency)
	return nil
}

func runAgentMemoryCheckList(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	var states []string
	if state := strings.TrimSpace(command.String("state")); state != "" {
		states = []string{state}
	}
	questions, err := client.ListAgentEvaluationQuestions(ctx, connection, states)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(questions)
	}
	if len(questions) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "no questions on record yet")
		return nil
	}
	rows := make([][]string, 0, len(questions))
	for _, question := range questions {
		answer := question.ExpectedAnswer
		if question.OutdatedAnswer != "" {
			answer += " (was: " + question.OutdatedAnswer + ")"
		}
		if question.IsAnswerFiledAfter {
			answer += " [filed after]"
		}
		rows = append(rows, []string{question.CreatedAt.Format("2006-01-02"), question.QuestionState, question.QuestionKind, question.QuestionText, answer})
	}
	return PrintTable([]string{"ASKED", "STATE", "KIND", "QUESTION", "ANSWER"}, rows)
}

func runAgentMemoryCheckImport(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 {
		return fmt.Errorf("which question file? teanode agent memory check import <file>")
	}
	questions, err := readQuestionSet(command.Args().First())
	if err != nil {
		return err
	}
	imported := []client.ImportedEvaluationQuestion{}
	for _, question := range questions {
		if strings.TrimSpace(question.ExpectedAnswer) == "" {
			continue
		}
		imported = append(imported, client.ImportedEvaluationQuestion{
			QuestionKind: question.Kind, QuestionText: question.Question,
			ExpectedAnswer: question.ExpectedAnswer, OutdatedAnswer: question.OutdatedAnswer,
		})
	}
	if len(imported) == 0 {
		return fmt.Errorf("no question in the file has an expectedAnswer; see docs/evaluation/README.md")
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	addedCount, err := client.ImportAgentEvaluationQuestions(ctx, connection, imported)
	if err != nil {
		return describeError(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "%d question(s) added, %d already on record\n", addedCount, len(imported)-addedCount)
	return nil
}

func runAgentMemoryCheckEvaluate(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	run, err := client.EvaluateAgentMemoryNow(ctx, connection)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(run)
	}
	_, _ = fmt.Fprintf(command.Writer, "run %s started %s; its scores are in 'teanode agent memory check runs' when it finishes\n", run.ID, run.StartedAt.Format("15:04"))
	return nil
}

func runAgentMemoryCheckRuns(ctx context.Context, command *cli.Command) error {
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	runs, err := client.ListAgentEvaluationRuns(ctx, connection, int(command.Int("first")))
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(runs)
	}
	if len(runs) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "no runs yet")
		return nil
	}
	rows := make([][]string, 0, len(runs))
	for _, run := range runs {
		finished := "running"
		if run.FinishedAt != nil {
			finished = run.FinishedAt.Format("2006-01-02 15:04")
		}
		scores := []string{}
		for _, scored := range run.SourceScores {
			score := fmt.Sprintf("%s %.0f%%", scored.AnswerFrom, scored.ScorePercent)
			if scored.FiledAfterCount > 0 {
				score += fmt.Sprintf(" (%.0f%% without %d filed after)", scored.ScorePercentWithoutFiledAfter, scored.FiledAfterCount)
			}
			scores = append(scores, score)
		}
		rows = append(rows, []string{run.ID, finished, fmt.Sprint(run.QuestionCount), strings.Join(scores, ", "), fmt.Sprintf("%.2f", run.Cost)})
	}
	return PrintTable([]string{"RUN", "FINISHED", "QUESTIONS", "SCORES", "COST"}, rows)
}

// runAgentGraphCapture asks the computer's sources of a coding tool's
// transcripts to read again now, as the hooks do after each answer.
func runAgentGraphCapture(ctx context.Context, command *cli.Command) error {
	assistant := command.Args().First()
	if !slices.Contains(models.CodingAssistantTypes, assistant) {
		return fmt.Errorf("say whose sessions to read: %s", strings.Join(models.CodingAssistantTypes, " or "))
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	computerName := computerNameOf(command)
	isAsked, err := client.CaptureAgentCodingSession(ctx, connection, computerName, assistant)
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(map[string]any{"isAsked": isAsked, "computerName": computerName, "assistant": assistant})
	}
	if !isAsked {
		_, _ = fmt.Fprintf(command.Root().Writer, "Nothing: no enabled %s source reads sessions on %s.\n", assistant, computerName)
		if command.String("computer") == "" {
			_, _ = fmt.Fprintln(command.Root().Writer, "If the computer is attached under another name, pass --computer with that name.")
		}
		return nil
	}
	_, _ = fmt.Fprintf(command.Root().Writer, "Reading the new %s sessions on %s again; they are searchable within a minute.\n", assistant, computerName)
	return nil
}

// runAgentGraphCheckout prints what a coding session in a directory is
// shown, as the hooks would show it.
func runAgentGraphCheckout(ctx context.Context, command *cli.Command) error {
	directory := command.Args().First()
	if directory == "" {
		directory = "."
	}
	directory, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	connection, err := OpenClient(command)
	if err != nil {
		return err
	}
	place := codingPlaceAt(ctx, command, directory, "")
	var shown *client.AgentCodingContext
	if prompt := command.String("prompt"); prompt != "" {
		shown, err = client.RecallAgentCodingMemory(ctx, connection, place, prompt, nil, nil, command.Bool("everywhere"))
	} else {
		shown, err = client.ReadAgentCodingContext(ctx, connection, place)
	}
	if err != nil {
		return describeError(command, err)
	}
	if command.Bool("json") {
		return PrintJSON(shown)
	}
	if shown.Text == "" {
		_, _ = fmt.Fprintln(command.Root().Writer, "Nothing: memory knows no checkout holding this directory, or the prompt recalls nothing from its project.")
		return nil
	}
	// Through ForTerminal: the block quotes what was said in a session,
	// which is somebody else's text as far as the terminal is concerned.
	_, _ = fmt.Fprintln(command.Root().Writer, ForTerminal(shown.Text))
	return nil
}
