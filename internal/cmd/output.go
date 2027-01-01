package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"text/tabwriter"
	"time"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// PrintJSON writes a value to standard output as indented JSON, which is what
// every command prints with --json and what "teanode api" prints always.
func PrintJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// jsonRequested records that the command that ran asked for JSON, so that
// when it fails the error can be printed the same way. Set by the flag's own
// action, which runs once the flags are parsed and before the command does,
// and by the commands that print JSON without being asked. Atomic, since
// tests run commands side by side in one process.
var jsonRequested atomic.Bool

// JSONRequested says whether the command that ran wanted JSON.
func JSONRequested() bool {
	return jsonRequested.Load()
}

// JSONFlag is offered by every command that prints a table, so that a script
// or a language model driving the tool gets structured output from the same
// command a person reads.
func JSONFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:  "json",
		Usage: "print the result as JSON",
		Action: func(ctx context.Context, command *cli.Command, value bool) error {
			jsonRequested.Store(value)
			return nil
		},
	}
}

// AlwaysJSONMetadata marks a command that prints JSON whether or not it was
// asked to, so that its errors are JSON as well: the ones the library
// reports before the command runs, through NoteUsageError, and the ones the
// command returns, through AlwaysJSON.
const AlwaysJSONMetadata = "alwaysJson"

// AlwaysJSON is the Before of a command marked with AlwaysJSONMetadata.
func AlwaysJSON(ctx context.Context, command *cli.Command) (context.Context, error) {
	jsonRequested.Store(true)
	return ctx, nil
}

// NoteUsageError records whether JSON was asked for when the library refused
// the arguments before any flag action or Before could run: --json is looked
// for in the arguments as they were typed, and a command that always prints
// JSON is known by its metadata.
func NoteUsageError(failed *cli.Command, arguments []string) {
	if failed != nil && failed.Metadata[AlwaysJSONMetadata] == true {
		jsonRequested.Store(true)
	}
	for _, argument := range arguments {
		if argument == "--json" || argument == "--json=true" {
			jsonRequested.Store(true)
		}
	}
}

// PrintError writes a failed command's error the way its output would have
// been written: as JSON when JSON was asked for, so a script parses failure
// the same way it parses success, and as text otherwise. Always to standard
// error, so that a failure is never mistaken for a result.
func PrintError(err error) {
	text := errorprefix.ForPerson(err)
	if !jsonRequested.Load() {
		// A server's error can carry what a stranger wrote.
		fmt.Fprintf(os.Stderr, "%s\n", ForTerminal(text))
		return
	}
	encoded, encodeError := json.Marshal(map[string]any{"error": text, "exitCode": ExitCode(err)})
	if encodeError != nil {
		fmt.Fprintf(os.Stderr, "%s\n", text)
		return
	}
	fmt.Fprintf(os.Stderr, "%s\n", encoded)
}

// ForceFlag is offered by every command that would otherwise ask before doing
// something that cannot be undone. TEANODE_FORCE sets it for every command
// in a shell, for a script that has already decided.
func ForceFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:    "force",
		Usage:   "do not ask for confirmation",
		Sources: cli.EnvVars("TEANODE_FORCE"),
	}
}

// PrintTable writes rows under a header, columns aligned. An empty cell is
// left empty rather than printed as a placeholder, because a column of dashes
// draws the eye to what is not there.
func PrintTable(headers []string, rows [][]string) error {
	writer := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(writer, strings.Join(headers, "\t"))
	for _, row := range rows {
		cells := make([]string, len(row))
		for index, cell := range row {
			cells[index] = ForTableCell(cell)
		}
		_, _ = fmt.Fprintln(writer, strings.Join(cells, "\t"))
	}
	return writer.Flush()
}

// ForTerminal makes a string from somebody else — a subject line, a sender's
// name, a server's error — safe to write to a terminal. Terminals obey
// control characters: an escape sequence in a subject can rewrite the row
// above it, so a rejected message reads as delivered, or load the clipboard
// with a command. Each such character is shown as its escape instead, so
// what was in the message is visible rather than acted on. Tabs are kept;
// the table writer aligns on them and they do nothing else.
func ForTerminal(text string) string {
	if !strings.ContainsFunc(text, IsTerminalControl) {
		return text
	}
	var builder strings.Builder
	for _, character := range text {
		if IsTerminalControl(character) {
			fmt.Fprintf(&builder, "\\x%02x", character)
			continue
		}
		builder.WriteRune(character)
	}
	return builder.String()
}

// ForTableCell is ForTerminal for one cell of a table, where a tab or a line
// break would also do something: a tab starts the next column and a line
// break starts a row, so a name somebody else chose (an item shared with you)
// could write a row of its own with whatever columns it likes. Each is shown
// as its escape instead.
func ForTableCell(text string) string {
	return ForTerminal(cellEscapes.Replace(text))
}

var cellEscapes = strings.NewReplacer("\n", `\n`, "\r", `\r`, "\t", `\t`)

// IsTerminalControl is a character a terminal would act on: the C0 controls
// other than tab and newline, delete, and the C1 controls, which include a
// bare control sequence introducer.
func IsTerminalControl(character rune) bool {
	switch {
	case character == '\t' || character == '\n':
		return false
	case character < 0x20 || character == 0x7f:
		return true
	case character >= 0x80 && character <= 0x9f:
		return true
	}
	return false
}

// PrintFields writes one record as aligned "name: value" lines, for the
// commands that show a single thing rather than a list.
func PrintFields(fields [][2]string) error {
	writer := tabwriter.NewWriter(os.Stdout, 0, 0, 1, ' ', 0)
	for _, field := range fields {
		// An empty name is a continuation of the field above — the checks
		// behind a spam score, say. Printing the colon anyway left a column
		// of bare punctuation down the page.
		if field[0] == "" {
			_, _ = fmt.Fprintf(writer, "\t%s\n", ForTerminal(field[1]))
			continue
		}
		_, _ = fmt.Fprintf(writer, "%s:\t%s\n", ForTerminal(field[0]), ForTerminal(field[1]))
	}
	return writer.Flush()
}

// Confirm asks before something irreversible, unless --force was given.
//
// A question is only asked of somebody who can answer it. When standard
// input is not a terminal — a script, a pipe, an agent — the command refuses
// at once and says what to pass, rather than printing a prompt nobody sees
// and failing with "canceled" after standard input runs dry.
func Confirm(command *cli.Command, warning string) error {
	if command.Bool("force") {
		return nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return usage(fmt.Sprintf("%s\nRefusing without confirmation, and standard input is not a terminal to ask on; pass --force to proceed", warning))
	}
	fmt.Printf("%s Type 'yes' to continue: ", warning)
	var answer string
	_, _ = fmt.Scanln(&answer)
	if answer != "yes" {
		return fmt.Errorf("canceled")
	}
	return nil
}

// PageSize is how many to ask the server for when --first is wanted: one
// more, so that a list which comes back longer than asked is known to have
// been cut short, rather than guessed at from a page that is exactly full.
// Zero asks for everything, and stays zero.
func PageSize(first int) int {
	if first <= 0 {
		return 0
	}
	return first + 1
}

// CapPage trims a list fetched with PageSize back to --first, and says
// whether there was more.
func CapPage[Item any](items []Item, first int) ([]Item, bool) {
	if first <= 0 || len(items) <= first {
		return items, false
	}
	return items[:first], true
}

// NoteCapped says on standard error when a list was cut short at --first,
// so that a page is never mistaken for the whole. The same command with
// --first 0 is the one to run: the filters that produced the page are its
// own, and are not repeated here.
func NoteCapped(more bool, first int) {
	if !more {
		return
	}
	fmt.Fprintf(os.Stderr, "note: showing the first %d of more; add --first 0 to the same command for every one\n", first)
}

// FormatTime renders a time for a table, or "never" for one that has not
// happened.
func FormatTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "never"
	}
	return value.Local().Format(time.RFC3339)
}

// YesNo renders a boolean for a table.
func YesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

// Truncate shortens a cell so that a subject line does not push every other
// column off the right of the terminal. Counted in characters, not bytes, so
// a subject in Japanese is cut between letters rather than inside one.
func Truncate(text string, limit int) string {
	text = ForTerminal(strings.Join(strings.Fields(text), " "))
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// CountWords formats a count with a regular plural.
func CountWords(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

// FirstLine returns the first line of a description.
func FirstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

// Indent prefixes each line of a trimmed block of text.
func Indent(text, prefix string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for index, line := range lines {
		lines[index] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func indent(text, prefix string) string {
	return Indent(text, prefix)
}

// DescribeStorageBytes writes a size in 1024-based units, one decimal from a
// megabyte up, as the server's own warning does.
func DescribeStorageBytes(sizeBytes int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	size := float64(sizeBytes)
	index := 0
	for size >= 1024 && index < len(units)-1 {
		size /= 1024
		index++
	}
	if index < 2 {
		return fmt.Sprintf("%.0f %s", size, units[index])
	}
	return fmt.Sprintf("%.1f %s", size, units[index])
}

func describeStorageBytes(sizeBytes int64) string {
	return DescribeStorageBytes(sizeBytes)
}
