// Package knowledge manages knowledge sources, documents and search.
package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/agent/indexed"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/models"
)

func NewKnowledgeCommand() *cli.Command {
	return &cli.Command{
		Name:  "knowledge",
		Usage: "the places your agent reads: a checkout, a chat archive, your notes",
		Commands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "the sources, with how far each has got",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runKnowledgeList,
			},
			{
				Name:      "search",
				Usage:     "find passages in what has been indexed: your code, your chat, your notes",
				ArgsUsage: "<words>",
				Flags: []cli.Flag{
					cmd.JSONFlag(),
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
					cmd.JSONFlag(),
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
					cmd.JSONFlag(),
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
					cmd.JSONFlag(),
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
						Flags:     []cli.Flag{cmd.JSONFlag()},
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
				Flags:     []cli.Flag{cmd.ForceFlag()},
				Action:    runKnowledgeRemove,
			},
		},
	}
}

// --- knowledge --------------------------------------------------------

func runKnowledgeList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	sources, err := client.ListAgentKnowledgeSources(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(sources)
	}
	if len(sources) == 0 {
		_, _ = fmt.Fprintln(command.Writer, "nothing is indexed yet. teanode agent knowledge add <name> <path> --computer <name>")
		return nil
	}
	rows := make([][]string, 0, len(sources))
	for _, source := range sources {
		rows = append(rows, knowledgeSourceRow(source))
	}
	return cmd.PrintTable(knowledgeSourceHeaders, rows)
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
		note = cmd.Plural(source.CheckoutsKeptToProfile, "checkout", "checkouts") +
			" barely any of which is your work: kept to their profile, " +
			cmd.Plural(source.FilesKeptToProfile, "file", "files") +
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
		return cmd.Usage("--computer says which computer's --directory to search; give the directory too")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	found, err := client.SearchAgentDocuments(ctx, connection, &client.AgentDocumentQuery{
		Words: strings.Join(command.Args().Slice(), " "), First: int(command.Int("first")), Offset: int(command.Int("offset")),
		SourceID: command.String("source"), Directory: command.String("directory"), ComputerName: command.String("computer"),
	})
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(found)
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
				cmd.ForTerminal(definition.Symbol), cmd.ForTerminal(definition.Kind),
				cmd.ForTerminal(definition.ExternalID), definition.Line, definition.DocumentID)
		}
		_, _ = fmt.Fprintln(command.Writer)
	}
	if len(found.Directories) > 0 {
		_, _ = fmt.Fprintln(command.Writer, "Where these are (--directory searches inside one):")
		for _, hits := range found.Directories {
			_, _ = fmt.Fprintf(command.Writer, "  %s — %s, %s\n", cmd.ForTerminal(hits.Directory), cmd.Plural(hits.PassageCount, "1 passage", "%d passages"), cmd.ForTerminal(hits.Source))
		}
		_, _ = fmt.Fprintln(command.Writer)
	}
	for _, passage := range found.Passages {
		heading := cmd.ForTerminal(passage.Title)
		if passage.Author != "" {
			heading += " — " + cmd.ForTerminal(passage.Author)
		}
		if passage.HappenedAt != nil {
			heading += " — " + passage.HappenedAt.Format("2 Jan 2006")
		}
		if passage.Source != "" {
			heading += " — " + cmd.ForTerminal(passage.Source)
		}
		_, _ = fmt.Fprintf(command.Writer, "%s  [%s#%d]\n", heading, passage.DocumentID, passage.Number)
		_, _ = fmt.Fprintln(command.Writer, cmd.Indent(cmd.ForTerminal(passage.Text), "  "))
		_, _ = fmt.Fprintln(command.Writer)
	}
	if !found.Meaningful {
		_, _ = fmt.Fprintln(command.Writer, "(found by words alone; this deployment cannot search by meaning)")
	}
	if found.NextOffset > 0 {
		_, _ = fmt.Fprintf(command.Writer, "… %s; search again with --offset %d\n",
			cmd.CountMore(found.MoreCount, found.IsMoreCountLowerBound, "passages"), found.NextOffset)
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
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	extract, err := client.ReadAgentDocument(ctx, connection,
		command.Args().First(), int(command.Int("from")), int(command.Int("first")))
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(extract)
	}
	if extract == nil {
		return fmt.Errorf("there is no document %q", command.Args().First())
	}
	_, _ = fmt.Fprintln(command.Writer, cmd.ForTerminal(extract.Title))
	if extract.URL != "" {
		_, _ = fmt.Fprintln(command.Writer, cmd.ForTerminal(extract.URL))
	}
	if extract.Author != "" {
		_, _ = fmt.Fprintln(command.Writer, "by "+cmd.ForTerminal(extract.Author))
	}
	if extract.Source != "" {
		_, _ = fmt.Fprintln(command.Writer, "from "+cmd.ForTerminal(extract.Source))
	}
	_, _ = fmt.Fprintln(command.Writer)
	_, _ = fmt.Fprintln(command.Writer, cmd.ForTerminal(extract.Text))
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
	connection, err := cmd.OpenClient(command)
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
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(source)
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
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(changed)
	}
	return cmd.PrintTable(knowledgeSourceHeaders, [][]string{knowledgeSourceRow(changed)})
}

func runKnowledgeSync(ctx context.Context, command *cli.Command) error {
	connection, source, err := knowledgeSourceNamed(ctx, command)
	if err != nil {
		return err
	}
	if err := client.SyncAgentKnowledgeSource(ctx, connection, source.ID); err != nil {
		return cmd.Describe(command, err)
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
		return cmd.Describe(command, err)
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
	if err := cmd.Confirm(command, fmt.Sprintf("This stops reading %s and forgets everything it found; reading it again costs what the first pass cost. Pause keeps it.", source.Name)); err != nil {
		return err
	}
	if err := client.DeleteAgentKnowledgeSource(ctx, connection, source.ID); err != nil {
		return cmd.Describe(command, err)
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
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return nil, nil, err
	}
	sources, err := client.ListAgentKnowledgeSources(ctx, connection)
	if err != nil {
		return nil, nil, cmd.Describe(command, err)
	}
	wanted := command.Args().First()
	for _, source := range sources {
		if source.ID == wanted || strings.EqualFold(source.Name, wanted) {
			return connection, source, nil
		}
	}
	return nil, nil, fmt.Errorf("there is no source %q; teanode agent knowledge list", wanted)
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
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(asked)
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
	return cmd.PrintTable([]string{"key", "state", "what it is"}, rows)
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
		typed, err := cmd.ReadSecret("value: ")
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
		return cmd.Describe(command, err)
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
		return cmd.Describe(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "forgot %s for %s\n", command.Args().Get(1), source.Name)
	return nil
}
