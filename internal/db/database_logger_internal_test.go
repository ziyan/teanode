package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type recordedLines struct{ lines []string }

func (self *recordedLines) Printf(format string, arguments ...interface{}) {
	self.lines = append(self.lines, strings.TrimSpace(format))
	for _, argument := range arguments {
		if text, isText := argument.(string); isText {
			self.lines = append(self.lines, text)
		}
	}
}

// The values bound to a statement are what a person keeps, so a statement that
// fails or is slow is logged with its placeholders and never with them.
func TestLoggerKeepsBoundValuesOutOfTheLog(t *testing.T) {
	t.Parallel()
	recorded := &recordedLines{}
	configured := newLogger(recorded)

	filter, isFilter := configured.(gorm.ParamsFilter)
	if !isFilter {
		t.Fatal("the logger does not filter the parameters of a statement")
	}
	statement, parameters := filter.ParamsFilter(context.Background(), "INSERT INTO health_sample (quantity_value) VALUES (?)", 72.5)
	if len(parameters) != 0 {
		t.Errorf("the logger kept the bound values: %v", parameters)
	}
	if !strings.Contains(statement, "?") {
		t.Errorf("the statement lost its placeholders: %q", statement)
	}

	// A slow statement and a failed one are the two that reach the log by default.
	configured.Trace(context.Background(), time.Now().Add(-time.Second), func() (string, int64) { return statement, 1 }, nil)
	configured.Trace(context.Background(), time.Now(), func() (string, int64) { return statement, 0 }, context.DeadlineExceeded)
	if len(recorded.lines) == 0 {
		t.Fatal("neither a slow nor a failed statement was logged")
	}
	for _, line := range recorded.lines {
		if strings.Contains(line, "72.5") {
			t.Errorf("a bound value reached the log: %q", line)
		}
	}
}

// refusingConnection fails every statement, which is one way into the log.
type refusingConnection struct{}

var errRefused = errors.New("db: fixture refusal")

func (refusingConnection) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errRefused
}

func (refusingConnection) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errRefused
}

func (refusingConnection) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errRefused
}

func (refusingConnection) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

// Scan records its statement with a recorder of GORM's own, which knows
// nothing of how the logger is configured.
func TestScanKeepsBoundValuesOutOfTheLog(t *testing.T) {
	t.Parallel()
	recorded := &recordedLines{}
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: refusingConnection{}}), &gorm.Config{Logger: newLogger(recorded), DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	if err := database.Raw(`SELECT "text" FROM "agent_chunk" WHERE "search" @@ plainto_tsquery(?)`, "lantern").Scan(&found).Error; !errors.Is(err, errRefused) {
		t.Fatalf("the statement answered %v", err)
	}
	logged := strings.Join(recorded.lines, "\n")
	if !strings.Contains(logged, "plainto_tsquery($1") {
		t.Errorf("the failed statement was not logged with its placeholder: %q", logged)
	}
	if strings.Contains(logged, "lantern") {
		t.Errorf("a bound value reached the log: %q", logged)
	}
}
