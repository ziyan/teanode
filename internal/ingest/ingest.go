package ingest

import (
	"context"
	"errors"
	"time"

	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/llm"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The bounds.
const (
	// Entries is how many things one pass asks a device for, and
	// RecordEntries how many units of a records folder. A page is
	// bounded by bytes as well, and a chat unit is a few hundred bytes:
	// 256 of them was a page of 150 kilobytes against a bound of three
	// megabytes, and an archive of four hundred thousand units read at a
	// twentieth of what the socket allowed.
	Entries       = 256
	RecordEntries = 2048

	// ingestPasses is how many pages one job reads before handing the
	// queue back, so that one source cannot hold a slot for ever. The
	// job's own deadline bounds it too.
	ingestPasses = 16

	// ingestTurn is how long a source waits when another is reading the
	// same computer, and ingestRetry how long a pass that failed mid-tree
	// waits before trying the page again.
	ingestTurn  = 30 * time.Second
	ingestRetry = 5 * time.Minute

	// ingestEmbedBatch is how many chunks go in one call to the embedding
	// model. A hundred is what the providers take comfortably.
	ingestEmbedBatch = 100

	// ingestSoon is how long a source waits when it cannot run now --
	// its computer is not attached, the budget is spent.
	//
	// Minutes rather than the hour it was: a laptop that closes for a
	// meeting should not put a first pass an hour behind, and a source
	// that still has more to read stays due anyway, so this is really
	// only the bound for one that has nothing waiting.
	ingestSoon = 15 * time.Second

	// ingestAgain is how long a source with more to read waits before its
	// next slot.
	//
	// Its cron line is how often to *look* for new work, not how fast to
	// get through a backlog. Waiting for tomorrow's slot after every
	// batch of pages meant a first pass over a checkout moved about twenty
	// megabytes a day, so a home directory would have taken weeks. The
	// ingestPasses limit is what keeps one source from holding the queue;
	// this is what keeps it from crawling.
	ingestAgain = 20 * time.Second

	// DeviceWait is how long a scan may take on the device. A first
	// pass over a large repository walks the whole tree.
	DeviceWait = 10 * time.Minute

	// RefreshWait is the same for the first page of a records
	// source, which runs the folder's refresh script before it reads
	// anything: a script asking a wiki or a drive for everything that
	// changed can take half an hour, and the daemon gives it thirty
	// minutes, so waiting ten here would abandon a scan that was working.
	// Only the first page runs the script, so the pages after it wait the
	// ordinary time.
	RefreshWait = 35 * time.Minute

	// Longest is how long one ingest job may run, which has to
	// cover that wait and leave room to file what the scan came back
	// with. The job's deadline is the context the device wait selects on,
	// so a job bounded at ten minutes made the thirty-five above a number
	// nothing could reach.
	//
	// It is the ceiling for a job that is waiting, not what one costs: a
	// pass with pages to read writes down where it got to and comes back
	// in twenty seconds.
	Longest = RefreshWait + 5*time.Minute

	// cursorPassStarted is where a pass writes down when it began, and
	// cursorPassSeen how many things it has been shown since. Both live
	// in the source's cursor because a pass over a large tree is many
	// jobs long and the cursor is the one thing written down after every
	// page; both go when the pass reaches the end of the tree.
	// Older servers do not know the new start key and cannot sweep a pass
	// whose unchanged documents this version did not rewrite.
	cursorPassStarted       = "passStartedAtWithWindow"
	cursorLegacyPassStarted = "passStartedAt"

	// cursorRequestKeptSince is when the last unfinished pass began, which
	// kept the request to read the source for the pass after it; that
	// pass answers what was asked before it, finished or not.
	cursorRequestKeptSince = "requestKeptSince"
	cursorPassSeen         = "passSeen"

	// cursorPassRefused is how many things this pass refused, kept the
	// same way, so that the count on the source's row is this pass's
	// rather than every pass's added together: the row said thirty-two
	// refused for a source whose reader no longer refused anything.
	cursorPassRefused = "passRefused"

	// cursorPassUnfinished says a page of this pass ran out of time part
	// way through what it should have read, which it reads next pass; a
	// pass that did not see everything must not delete what it missed.
	cursorPassUnfinished = "passUnfinished"
	cursorPassExact      = "passExact"
	cursorExactRequested = "exactScanRequested"
	cursorExactRetry     = "exactScanRetry"
	cursorPassExactRetry = "passExactRetry"

	// cursorPassMarksGone says this pass's first page ran on a server that
	// marks the containers that are gone. A pass begun by an older one
	// never marked them, and its sweep spares what is kept when gone.
	cursorPassMarksGone = "passMarksGone"
)

// Read files a pass of a source that the agent has authorized.
func (self *Service) Read(ctx context.Context, run *Run, source *models.AgentKnowledgeSource) error {
	counts := db.SourceCounts{
		Documents: source.DocumentCount,
		Chunks:    source.ChunkCount,
		Refused:   source.RefusedCount,
		// Carried from the row so that a job that never got a page --
		// the computer is not attached -- writes back what the source
		// already said rather than zero.
		CheckoutsKeptToProfile: source.CheckoutsKeptToProfile,
		FilesKeptToProfile:     source.FilesKeptToProfile,
	}
	cursor := source.Cursor
	if cursor == nil {
		cursor = map[string]any{}
	}
	source.Cursor = cursor
	if walksAWholeTree(source) {
		if _, err := readDeviceCursor(cursor, time.Now()); err != nil {
			return err
		}
	}
	more := false
	failure := ""

	for pass := 0; pass < ingestPasses; pass++ {
		if ctx.Err() != nil {
			more = true
			break
		}
		// Written down before the page is asked for, so that the time the
		// sweep at the end compares against is older than anything the
		// pass can possibly have been shown.
		startedPass := markPassStart(source, cursor, time.Now())
		next, passCounts, err := self.ReadPage(ctx, run, source, cursor)
		if errors.Is(err, ErrSourceChanged) {
			return nil
		}
		counts.Documents += passCounts.Documents
		counts.Chunks += passCounts.Chunks
		counts.Refused += passCounts.Refused
		if err == nil {
			// Not added up: what the page says is what the whole tree
			// holds, counted afresh by the walk behind it.
			counts.CheckoutsKeptToProfile = passCounts.CheckoutsKeptToProfile
			counts.FilesKeptToProfile = passCounts.FilesKeptToProfile
		}
		if !startedPass.IsZero() {
			cursor[cursorPassSeen] = countInCursor(cursor, cursorPassSeen) + passCounts.Seen
			cursor[cursorPassRefused] = countInCursor(cursor, cursorPassRefused) + passCounts.Refused
		}
		if err != nil {
			var waiting *waitingForDevice
			if errorsAs(err, &waiting) {
				// The computer is not attached. Not a failure: it is a
				// laptop, and it will be back.
				//
				// What it knew about having more to read is kept rather
				// than cleared. A source with more waiting is due
				// whatever its next run says, so keeping it means the
				// work resumes the moment the computer is there --
				// clearing it meant a first pass stalled until the hour
				// was up, which is what happened here every time the
				// server was restarted.
				// Mid-tree counts as more, whatever the source said last
				// time: a source resumed by hand had More off from the
				// pass before its pause, lost the computer on its first
				// page, and sat until its hour with the cursor halfway.
				midway := partWayThroughTree(cursor)
				isAttached := self.devices.Find(source.AgentID, waiting.name) != nil
				when := waitedUntil(waiting, isAttached, source.More || midway, self.helpers.NextRun(source, run.Owner), time.Now())
				return self.MarkSource(ctx, source, cursor, counts, source.More || midway, errorprefix.ForPerson(waiting), when)
			}
			failure = errorprefix.ForPerson(err)
			more = true
			break
		}
		if next == "" {
			// A pass that ran out of time on part of what it read goes
			// on with the next one straight away rather than at its hour.
			isUnfinished, _ := cursor[cursorPassUnfinished].(bool)
			if isUnfinished {
				more = true
			}
			completion, err := self.completeIngestPass(ctx, source, cursor, startedPass, counts)
			if errors.Is(err, ErrSourceChanged) {
				return nil
			}
			if err != nil {
				failure = errorprefix.ForPerson(err)
				more = true
				break
			}
			cursor, counts = completion.Cursor, completion.Counts
			source.Cursor = cursor
			// The pass that has just read the whole tree answers every
			// request made before it began; one made since stands, and
			// MarkSource runs the source again for it. Cleared at the end
			// rather than the start, so that the request keeps the pass
			// at the front of its computer's queue page after page.
			// A pass with a page that ran out of time keeps the request for
			// one more pass, which is what reads what it missed; but only
			// one, or a file that never reads in time would keep its source
			// at the front of the computer's queue for ever. So it answers
			// the requests made before the unfinished pass before it.
			if clearedBefore := requestsAnsweredBefore(cursor, startedPass, isUnfinished); !clearedBefore.IsZero() {
				if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
					// The pass's start is rounded down to the second, so a
					// request made in that second, perhaps after the pass
					// had read the transcript, stands: it costs at most one
					// pass more, where clearing it could leave an answer
					// unread until the next dream.
					return tx.ClearAgentSourceRunRequest(source.ID, clearedBefore)
				}); err != nil {
					log.Warningf("cannot clear the request to read source %q: %s", source.ID, err)
				}
			}
			break
		}

		// A files source pages by path and a sent source by date; both
		// call it "where we got to".
		if source.Kind == models.SourceSent {
			cursor["before"] = next
		} else {
			cursor["after"] = next
		}
		// Written down after every page, not only at the end of the run:
		// a run the deadline ends between pages used to lose all of them,
		// and read the same pages again next time.
		if err := self.MarkSource(ctx, source, cursor, counts, true, "", time.Now().Add(ingestAgain)); err != nil {
			log.Warningf("cannot record where source %q got to: %s", source.ID, err)
		}
		if pass == ingestPasses-1 {
			more = true
		}
	}

	// Whether the scan itself has unread pages, before the embedding step
	// adds its own reasons to come back.
	hasUnreadPages := more

	// Embed what is waiting, bounded.
	embedded, left, err := self.EmbedChunks(ctx, run.Agent, ChunksPerRun)
	limit, isLimit := llm.LimitOf(err)
	if err != nil && !isLimit {
		log.Warningf("cannot embed what source %q found: %s", source.ID, err)
	}
	if left > 0 || isLimit {
		more = true
	}
	if embedded > 0 {
		log.Debugf("embedded %d chunk(s) of source %s, %d left", embedded, source.ID, left)
	}

	nextRun := self.helpers.NextRun(source, run.Owner)
	if more && failure == "" {
		nextRun = time.Now().Add(ingestAgain)
	}
	nextRun = nextRunAfterEmbeddingLimit(nextRun, limit, isLimit, hasUnreadPages, failure != "")
	// A failure with the cursor mid-tree is tried again in a few
	// minutes, not at the next scheduled hour: the page that failed is
	// named in the error and the person can see it, and most such
	// failures -- a deadline, a computer that blinked -- do not repeat.
	if failure != "" && partWayThroughTree(cursor) {
		nextRun = time.Now().Add(ingestRetry)
		more = true
	}
	// With a context that outlives the deadline: this is the write that
	// says where the run got to, and it is the one write that must not be
	// the deadline's victim.
	completionContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = self.MarkSource(completionContext, source, cursor, counts, more, failure, nextRun)
	if errors.Is(err, ErrSourceChanged) {
		return nil
	}
	return err
}

// nextRunAfterEmbeddingLimit is when a source runs again after the embedding
// model refused for want of allowance. When the only work left is chunks
// waiting for vectors, the next slot is when the model takes requests again,
// not in twenty seconds, when it would be asked, and refuse, once more. When
// the scan still has pages to read, or the run failed, the normal schedule
// stands: reading pages needs no embedding model, and pausing the scan until
// the reset would hold it for hours (the next run's embedding step is refused
// by the hold without a request, so it costs nothing).
func nextRunAfterEmbeddingLimit(nextRun time.Time, limit *llm.LimitError, isLimit, hasUnreadPages, hasFailed bool) time.Time {
	if isLimit && !hasFailed && !hasUnreadPages && limit.Until.After(nextRun) {
		return limit.Until
	}
	return nextRun
}

// requestsAnsweredBefore is the moment before which the requests to read
// a source are answered by a pass that has just read to the end of its
// tree, zero for none; it keeps in the cursor when an unfinished pass
// began. A finished pass answers what was asked before it started. An
// unfinished one leaves the request for the pass after it, which reads
// what it missed, and answers only what was asked before the unfinished
// pass before it: so a file that never reads in time costs one pass at the
// front of the computer's queue, not every pass.
func requestsAnsweredBefore(cursor map[string]any, startedPass time.Time, isUnfinished bool) time.Time {
	if !isUnfinished {
		delete(cursor, cursorRequestKeptSince)
		return startedPass
	}
	var keptSince time.Time
	if said, isSaid := cursor[cursorRequestKeptSince].(string); isSaid {
		keptSince, _ = time.Parse(time.RFC3339, said)
	}
	if !startedPass.IsZero() {
		cursor[cursorRequestKeptSince] = startedPass.Format(time.RFC3339)
	}
	return keptSince
}

// waitedUntil is when a source that could not reach its computer tries
// again: soon where the computer is there, and where it is away, at its
// next scheduled time or in a few minutes, whichever comes first.
func waitedUntil(waiting *waitingForDevice, isAttached, hasMore bool, scheduled, now time.Time) time.Time {
	switch {
	case waiting.readingOther != "" || waiting.behindOther != "":
		// The computer is there and busy with another source: this one's
		// turn comes when that one is done, not at its hour tomorrow,
		// which is where a pass that had not started was put, and so
		// never ran while one long source was reading. Soon, too: at five
		// minutes it asked so seldom that sources partway through a pass,
		// which ask again at once, had the computer every time it came
		// free, and a pass that had not started waited behind them for
		// hours.
		return now.Add(ingestSoon)
	case isAttached:
		// Attached again already: the answer was cut off by the server
		// restarting or the connection dropping, not by a laptop
		// closing. A pass cut off on its first page has no cursor and
		// nothing marked as more, so it was put off to its hour though
		// the computer was back within seconds.
		return now.Add(ingestSoon)
	case hasMore:
		return now.Add(ingestSoon)
	}
	// Away. Not only until the hour: the daemon restarting is away too,
	// for the seconds it takes, and a source whose first pass it cut off
	// was put off to three in the morning. Asking a computer that is not
	// there every few minutes costs a job that ends at once.
	if retry := now.Add(ingestRetry); scheduled.IsZero() || retry.Before(scheduled) {
		return retry
	}
	return scheduled
}

// waitingForDevice is a source whose computer is not attached.
type waitingForDevice struct {
	name string

	// readingOther is the source the computer is busy reading, by its
	// name, when it is attached and this source is waiting its turn; and
	// behindOther the one that has waited longer and goes first.
	readingOther string
	behindOther  string
}

func (self *waitingForDevice) Error() string {
	if self.readingOther != "" {
		return "waiting its turn on " + self.name + ", which is reading " + self.readingOther
	}
	if self.behindOther != "" {
		return "waiting its turn on " + self.name + ", after " + self.behindOther + ", which has waited longer"
	}
	return "waiting for the computer " + self.name + " to be attached"
}

// errorsAs is errors.As without the import, for the one use here.
func errorsAs(err error, target **waitingForDevice) bool {
	waiting, ok := err.(*waitingForDevice)
	if ok {
		*target = waiting
	}
	return ok
}

// The cursor keys under which a pass remembers the name of its known
// map and whether the daemon has been sent it.
const (
	cursorKnownId   = "knownId"
	cursorKnownSent = "knownSent"
)

// ReadPage asks the source for one page and files it.
func (self *Service) ReadPage(ctx context.Context, run *Run, source *models.AgentKnowledgeSource, cursor map[string]any) (string, db.SourceCounts, error) {
	if err := self.CheckSourceRead(ctx, source); err != nil {
		return "", db.SourceCounts{}, err
	}
	switch source.Kind {
	case models.SourceComputer, models.SourceArchive:
		return self.readFromComputer(ctx, run, source, cursor)
	case models.SourceSent:
		return self.ReadSentMail(ctx, run, source, cursor)
	case models.SourceChat:
		return self.ReadChat(ctx, run, source, cursor)
	}
	return "", db.SourceCounts{}, errorprefix.Errorf("ingest: reading a %q source is not built yet", source.Kind)
}

// languageNames is the language a file extension means, for the ones
// worth naming. Anything not here is not a language a page should claim
// a project is "written in": the first version named the three commonest
// extensions in the tree, and told the person their main project was
// written mostly in gitignore.
var languageNames = map[string]string{
	"go": "Go", "py": "Python", "ts": "TypeScript", "tsx": "TypeScript",
	"js": "JavaScript", "jsx": "JavaScript", "rs": "Rust", "java": "Java",
	"kt": "Kotlin", "c": "C", "h": "C", "cc": "C++", "cpp": "C++", "hpp": "C++",
	"cs": "C#", "rb": "Ruby", "php": "PHP", "swift": "Swift", "m": "Objective-C",
	"scala": "Scala", "sh": "shell", "bash": "shell", "sql": "SQL",
	"html": "HTML", "css": "CSS", "scss": "CSS", "vue": "Vue", "dart": "Dart",
	"lua": "Lua", "pl": "Perl", "r": "R", "jl": "Julia", "ex": "Elixir",
	"exs": "Elixir", "erl": "Erlang", "hs": "Haskell", "ml": "OCaml",
	"clj": "Clojure", "zig": "Zig", "tf": "Terraform", "proto": "Protocol Buffers",
	"ipynb": "Jupyter", "cmake": "CMake", "make": "Make",
}

// MarkSource records what a pass did.
func (self *Service) MarkSource(ctx context.Context, source *models.AgentKnowledgeSource, cursor map[string]any, counts db.SourceCounts, more bool, failure string, nextRun time.Time) error {
	var next *time.Time
	if !nextRun.IsZero() {
		next = &nextRun
	}
	return self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		current, err := tx.LockAgentSource(source.AgentID, source.ID)
		if err != nil {
			return err
		}
		if err = checkIngestSource(current, source); err != nil {
			return err
		}
		// Somebody asked for a pass while this one ran -- a coding
		// session that just answered (CaptureCodingSession) -- and this
		// pass may have read the files before what they wanted read was
		// written. At the end of the pass their request stands rather
		// than being put off to the next scheduled time.
		// Not when the pass failed, or the computer is away: a request
		// a pass cannot answer would bring the source back every few
		// seconds instead of when its computer is likely to be there.
		if !more && failure == "" && (current.RunRequestedAt != nil || cursor[cursorExactRequested] == true) {
			now := time.Now()
			next = &now
		}
		return tx.MarkAgentSourceRun(source.ID, cursor, counts, more, failure, next)
	})
}
