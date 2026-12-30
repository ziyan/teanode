package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/sources"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// The computer walks and extracts. The server files the entries it returns.
func (self *Service) readFromComputer(ctx context.Context, run *Run, source *models.AgentKnowledgeSource, cursor map[string]any) (string, db.SourceCounts, error) {
	counts := db.SourceCounts{}
	position, err := readDeviceCursor(cursor, time.Now())
	if err != nil {
		return "", counts, err
	}
	device := self.devices.Find(source.AgentID, source.Specification.Computer)
	if device == nil {
		return "", counts, &waitingForDevice{name: source.Specification.Computer}
	}

	after := position.After
	// The known hashes go to the daemon once a pass, under the pass's
	// name, and every later page names the pass instead of carrying the
	// map: fifty megabytes a page for a big source, which was most of
	// what a page cost. The name changes when a pass starts at the top,
	// and a daemon that no longer holds the map says so and is sent it
	// again.
	knownId := position.KnownID
	if after == "" || knownId == "" {
		knownId = source.ID + "@" + time.Now().Format(time.RFC3339)
	}
	sent := position.KnownSent
	carry := sent != knownId
	var known map[string]string
	if carry {
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			known, err = tx.ListAgentDocumentHashes(source.ID)
			return err
		}); err != nil {
			return "", counts, err
		}
	}
	most := Entries
	format := source.Specification.Format
	if format == computer.FormatRecords || format == computer.FormatTyped {
		most = RecordEntries
	}
	// The first page of a records pass is the one that runs the folder's
	// refresh script, and of a typed pass the one that brings a tool's
	// copy up to date and lists; that is the only page allowed to be slow.
	wait := DeviceWait
	if (format == computer.FormatRecords || format == computer.FormatTyped) && after == "" {
		wait = RefreshWait
	}
	// One request to a computer at a time, across the sources that read
	// it, and only for as long as the request: the claim used to be held
	// for the whole job, and a job describing a checkout held it through
	// a model call of minutes, so a pass over another source on the same
	// computer moved only in the gaps between those calls.
	if name := source.Specification.Computer; source.Kind == models.SourceComputer && name != "" {
		waited := time.Now()
		for {
			// A source somebody asked to read now goes first, every page
			// of the pass that answers the request: it is a coding
			// session that just answered asking to be read in
			// (CaptureCodingSession), and behind four sources each part
			// way through a long pass a capture waited the better part of
			// an hour. Urgent on its first page only, it still waited that
			// long, a page at a time. A scheduled pass takes its turn.
			isFree, isReading, otherId := self.devices.Claim(name, source.ID, source.RunRequestedAt)
			if isFree {
				break
			}
			// Behind a source that has waited longer: stepping aside at
			// once frees this job's slot for that source's job, where
			// waiting out the turn kept one of the few slots asking for a
			// computer it was not going to be given.
			if !isReading || time.Since(waited) > ingestTurn {
				other := self.sourceName(ctx, run, source.AgentID, otherId)
				if isReading {
					return "", counts, &waitingForDevice{name: name, readingOther: other}
				}
				return "", counts, &waitingForDevice{name: name, behindOther: other}
			}
			select {
			case <-ctx.Done():
				return "", counts, ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	// Released as soon as the answer is in, before anything is filed:
	// filing a checkout asks a model, and that is the wait the claim
	// must not cover.
	release := func() {
		if name := source.Specification.Computer; source.Kind == models.SourceComputer && name != "" {
			self.devices.Release(name, source.ID)
		}
	}
	mostAttachmentBytes := maxAttachmentBytes(source)
	// Who the person is, so that the device can tell the checkouts they
	// work in from the ones they cloned. Sent with every page rather than
	// held over there: an address added to their card takes effect on the
	// next page, and a device that keeps nothing about them cannot get it
	// wrong later.
	own := addressList(self.helpers.OwnAddresses(ctx, run.Owner))
	// A typed source is sent its type with every page, so the computer
	// runs whatever this server holds and nothing is installed there.
	var sourceType string
	var settings map[string]any
	var secrets map[string]string
	if format == computer.FormatTyped {
		if sourceType, settings, secrets, err = self.typedSourceParts(ctx, source); err != nil {
			release()
			return "", counts, err
		}
	}

	ask := func(known map[string]string) (json.RawMessage, error) {
		if err := self.CheckSourceRead(ctx, source); err != nil {
			return nil, err
		}
		return device.Ask(ctx, "scan", &computer.ScanArguments{
			Root:    source.Specification.Path,
			Format:  source.Specification.Format,
			Include: source.Specification.Include,
			Exclude: source.Specification.Exclude,
			Known:   known,
			KnownID: knownId,
			After:   after,
			Most:    most,
			// The daemon is told the bound rather than knowing it, so
			// that an operator raising it -- or one source that needs
			// more than the rest -- is a setting here and not a release
			// everybody has to install.
			MaxAttachmentBytes: mostAttachmentBytes,
			// And who they are, with what this source says about the
			// checkouts under it that nobody here ever committed to.
			OwnAddresses:      own,
			ReadEveryCheckout: source.Specification.ReadEveryCheckout,
			// And how much of a checkout's history has to be theirs
			// before its files are read, which is the same argument as
			// the one above and belongs in the same place.
			OwnCommitsAtLeast: source.Specification.OwnCommitsAtLeast,
			// How much of the history one pass over this tree carries,
			// told to the daemon for the same reason: a tree of a
			// hundred checkouts and a third of a million commits is
			// paced by what the person set here.
			CommitsPerPass: source.Specification.CommitsPerPass,
			// A typed source's type and settings, and the name of the
			// directory in the person's cache it keeps what it knows in.
			SourceType: sourceType,
			Settings:   settings,
			Secrets:    secrets,
			SourceKey:  typedSourceKey(source),
		}, wait)
	}
	answer, err := ask(known)
	if err != nil && !carry && strings.Contains(err.Error(), computer.KnownMissingWireText) { // error-text-audit: match the exact wire text from older computers.
		// The daemon was restarted mid-pass, or is an older build that
		// does not keep the map: send it, this once.
		if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
			known, err = tx.ListAgentDocumentHashes(source.ID)
			return err
		}); err != nil {
			release()
			return "", counts, err
		}
		carry = true
		answer, err = ask(known)
	}
	release()
	if err == nil {
		cursor[cursorKnownId] = knownId
		if carry {
			cursor[cursorKnownSent] = knownId
		}
	}
	if err != nil {
		// Leaving mid-answer is the same as not being there: the daemon
		// reconnects within the second, and a pass put down for its next
		// scheduled hour over that stood still until morning, twice.
		if errors.Is(err, self.helpers.ErrDeviceDetached) {
			return "", counts, &waitingForDevice{name: source.Specification.Computer}
		}
		return "", counts, scanError(errorprefix.Errorf("ingest: asking %s to read %s: %w", source.Specification.Computer, source.Specification.Path, err), secrets)
	}
	result, err := decodeIngestPage(answer, after)
	if err != nil {
		return "", counts, scanError(errorprefix.Errorf("ingest: the computer's answer is not readable: %w", err), secrets)
	}
	// Short account names and numbers can match ordinary filenames and stall every retry.
	const minimumCursorCredentialCharacters = 8
	if containsCredential(result.NextCursor, secrets, minimumCursorCredentialCharacters) {
		return "", counts, errorprefix.New("ingest: the computer returned a source credential in its cursor")
	}
	if result.IsUnfinished {
		// Some of what this pass should have read ran out of time and
		// is read next pass: this pass must not delete what it did not
		// see.
		cursor[cursorPassUnfinished] = true
	}
	next, counts, err := self.FileComputerPage(ctx, run, source, result, func(entry computer.ScanEntry) BlobFetcher {
		return func(ctx context.Context) ([]byte, error) {
			if err := self.CheckSourceRead(ctx, source); err != nil {
				return nil, err
			}
			content, err := blobFrom(device, entry, mostAttachmentBytes)(ctx)
			return content, scanError(err, secrets)
		}
	})
	return next, counts, scanError(err, secrets)
}

// notedUnknownAuthors keeps the commit addresses a source found that are
// not the person's, so that a silence becomes something they can see.
//
// Every one of them, most commits first as the profile lists them. Only
// the first eight were kept, and the rest were dropped with nothing to
// say there were more: the address that was the person's could be the
// ninth.
func (self *Service) notedUnknownAuthors(ctx context.Context, source *models.AgentKnowledgeSource, addresses []string) {
	if len(addresses) == 0 {
		return
	}
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) error {
		if err := LockSource(tx, source); err != nil {
			return err
		}
		found, err := tx.GetAgentSource(source.AgentID, source.ID)
		if err != nil || found == nil {
			return err
		}
		seen := map[string]bool{}
		for _, address := range found.UnknownAuthors {
			seen[address] = true
		}
		changed := false
		for _, address := range addresses {
			if seen[address] {
				continue
			}
			found.UnknownAuthors = append(found.UnknownAuthors, address)
			seen[address] = true
			changed = true
		}
		if !changed {
			return nil
		}
		return tx.SetAgentSourceUnknownAuthors(found.ID, found.UnknownAuthors)
	}); err != nil {
		log.Warningf("cannot note whose commits source %q could not place: %s", source.ID, err)
	}
}

// typedSourceKey names the directory a typed source keeps what it knows in
// on the computer: the source's own identifier, so two sources of one type
// never share it. Empty for any other source.
func typedSourceKey(source *models.AgentKnowledgeSource) string {
	if source.Specification.Format != computer.FormatTyped {
		return ""
	}
	return strings.ToLower(source.ID)
}

// typedSourceParts is a typed source's type, as installed, its settings,
// and the secrets its type declares, opened to be sent with the request.
func (self *Service) typedSourceParts(ctx context.Context, source *models.AgentKnowledgeSource) (string, map[string]any, map[string]string, error) {
	var installed *models.AgentSourceType
	var stored []*models.AgentSourceSecret
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		current, err := tx.GetAgentSource(source.AgentID, source.ID)
		if err != nil {
			return err
		}
		if err := checkIngestSource(current, source); err != nil {
			return err
		}
		if installed, err = tx.GetAgentSourceType(source.Specification.Type); err != nil {
			return err
		}
		stored, err = tx.ListAgentSourceSecrets(source.ID)
		return err
	}); err != nil {
		return "", nil, nil, err
	}
	if installed == nil {
		return "", nil, nil, errorprefix.Errorf("ingest: the source type %q is not installed on this server", source.Specification.Type)
	}
	settings := map[string]any{}
	if len(source.Specification.Settings) > 0 {
		if err := json.Unmarshal(source.Specification.Settings, &settings); err != nil {
			return "", nil, nil, errorprefix.Errorf("ingest: the settings of this source are not readable: %w", err)
		}
	}
	// Checked again against the type as it is now: a type replaced or
	// updated since the source was saved may ask for other settings, and
	// its commands must not run with ones it never checked.
	parsed, err := sources.Parse([]byte(installed.Content))
	if err != nil {
		return "", nil, nil, errorprefix.Errorf("ingest: the installed %s cannot be read: %w", installed.Name, err)
	}
	if _, err := parsed.CheckSettings(settings); err != nil {
		return "", nil, nil, errorprefix.Errorf("ingest: the settings of this source no longer suit %s as installed: %w", installed.Name, err)
	}
	// Only what the type declares, and every one it cannot do without.
	sealed := map[string]string{}
	for _, secret := range stored {
		sealed[secret.Key] = secret.Value
	}
	secrets := map[string]string{}
	var missing []string
	for _, secret := range parsed.Secrets {
		if ciphertext, found := sealed[secret.Key]; found {
			opened, err := self.helpers.OpenSecret(ciphertext)
			if err != nil {
				return "", nil, nil, errorprefix.Errorf("ingest: the stored value of %s cannot be read: %w", secret.Key, err)
			}
			if strings.TrimSpace(opened) != "" {
				secrets[secret.Key] = opened
				continue
			}
		}
		if !secret.Optional {
			missing = append(missing, secret.Key)
		}
	}
	if len(missing) > 0 {
		return "", nil, nil, errorprefix.Errorf("ingest: %s needs %s filled in for this source; set it on the source in the dashboard, or with `teanode agent knowledge secret set %q %s`",
			parsed.Name, strings.Join(missing, " and "), source.Name, missing[0])
	}
	return installed.Content, settings, secrets, nil
}

// sourceName is a source's name, for saying which one a computer is busy
// with; its identifier where it cannot be looked up.
func (self *Service) sourceName(ctx context.Context, run *Run, agentId, sourceId string) string {
	var found *models.AgentKnowledgeSource
	if err := self.database.TransactionContext(ctx, func(tx db.Transaction) (err error) {
		found, err = tx.GetAgentSource(agentId, sourceId)
		return err
	}); err != nil || found == nil {
		return "another source"
	}
	return found.Name
}

// A device failure and its continuation are saved on the source.
// Decoding errors can quote the input, including a credential echoed by the computer.
func scanError(err error, secrets map[string]string) error {
	if err != nil && len(secrets) != 0 && (containsCredential(err.Error(), secrets, 1) || containsCredential(errorprefix.ForPerson(err), secrets, 1)) { // error-text-audit: check both the logged and displayed text for echoed credentials.
		// Discard the wrapper but keep the reason the caller stops the scan.
		for _, sentinel := range []error{ErrSourceChanged, context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, sentinel) {
				return sentinel
			}
		}
		return errorprefix.New("ingest: the computer returned a source credential in its error")
	}
	return err
}

func containsCredential(text string, secrets map[string]string, minimumCharacters int) bool {
	for _, secret := range secrets {
		if utf8.RuneCountInString(secret) >= minimumCharacters && strings.Contains(text, secret) {
			return true
		}
	}
	return false
}
