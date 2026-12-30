// Package configstore keeps the server configuration in the database.
package configstore

import (
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/op/go-logging"

	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/util/deferutil"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

var log = logging.MustGetLogger("config")

// pollInterval is how often an instance checks whether another one changed
// the settings.
//
// It reads one row — the version — and only fetches the rest when that
// number has moved, so the cost of checking often is a single indexed lookup.
const pollInterval = 5 * time.Second

// retries is how many times a change is re-applied after losing a race with
// another instance. Two instances editing the settings at the same moment is
// rare; three of them doing it repeatedly is not a thing that happens, and
// looping forever on it would be worse than failing.
const retries = 3

type dbStore struct {
	database db.Database

	// connection is how this process reached that database. It is not stored
	// with the rest — it cannot be — so it is put back on every configuration
	// handed out.
	connection config.Database

	// secretFile holds the server secret when it is kept out of the
	// database; nil while it is kept in it.
	secretFile *config.SecretFile

	// reloadMutex makes one Reload at a time, and an Update's store wait for
	// one in progress, so that a reload that read a version cannot keep it
	// after a newer one was kept. Not "the higher version wins": a database
	// restored from a backup goes back to a lower one, and is read.
	reloadMutex sync.Mutex

	mutex   sync.RWMutex
	current *config.Configuration
	version int64

	subscribersMutex sync.Mutex
	subscribers      map[int]func(*config.Configuration)
	nextSubscriber   int

	stop chan struct{}
	done chan struct{}
}

// OpenStore reads the settings from the database and keeps them up to date.
//
// The connection is what this process used to get here, and is reported as
// part of every configuration the store hands out. The secret file, when
// there is one, is where the server secret is kept instead of the database;
// a database that still holds it has it removed once the file is shown to
// hold the same secret.
func OpenStore(database db.Database, connection config.Database, secretFile *config.SecretFile) (config.Store, error) {
	self := &dbStore{
		database:    database,
		connection:  connection,
		secretFile:  secretFile,
		subscribers: map[int]func(*config.Configuration){},
		stop:        make(chan struct{}),
		done:        make(chan struct{}),
	}
	var isSecretStillStored bool
	if secretFile != nil {
		rows, err := database.LoadConfiguration()
		if err != nil {
			return nil, err
		}
		isSecretStillStored, err = config.PrepareStoredSecret(rows, secretFile)
		if err != nil {
			return nil, err
		}
	}
	if err := self.Reload(); err != nil {
		return nil, err
	}
	if isSecretStillStored {
		// Rewritten with nothing changed: the rows are written without the
		// secret now, and with the check that ties them to the file.
		if err := self.Update(func(*config.Configuration) error { return nil }); err != nil {
			return nil, errorprefix.Errorf("configstore: config: cannot remove the server secret from the database: %w", err)
		}
		log.Noticef("removed the server secret from the database; it is read from %s from now on, "+
			"and a backup of the database no longer opens what is sealed in it", secretFile.Path)
	} else if secretFile == nil && config.IsSecretStored(self.Current()) {
		log.Warningf("the server secret is kept in the database, so a copy of the database opens everything sealed in it; " +
			"see docs/reference/deployment.md for keeping it in a file")
	}
	go self.watch()
	return self, nil
}

// validatePaths refuses a relative data directory.
//
// A relative path would land wherever the process happened to be started
// from — which is a different place for the server, for the command line, and
// for a container that changed its working directory. Two instances would
// disagree about where the spool is, and neither would say so.
func validatePaths(configuration *config.Configuration) error {
	directory := configuration.Server.DataDirectory
	if directory != "" && !filepath.IsAbs(directory) {
		return errorprefix.Errorf("configstore: config: server.dataDirectory is %q, which is relative; it has to be an absolute path now that there is no configuration file to resolve it against", directory)
	}
	return nil
}

func (self *dbStore) Current() *config.Configuration {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	return self.current
}

// Filename says where the settings live, for the messages that used to name
// a file.
func (self *dbStore) Filename() string {
	return "the database"
}

func (self *dbStore) Reload() error {
	self.reloadMutex.Lock()
	defer self.reloadMutex.Unlock()
	rows, err := self.database.LoadConfiguration()
	if err != nil {
		return err
	}
	// The version held is the one stored: nothing changed, and nobody is
	// told it did. A reload asked for to be sure of the newest (a sign-in's
	// refresh token, a certificate) costs a read and no more.
	if current, version := self.snapshot(); current != nil && rows.Version == version {
		return nil
	}
	configuration, err := config.FromRows(rows, self.secretFile)
	if err != nil {
		return err
	}
	// Validated on the way in as well as on the way out: it may have been
	// written by a newer release, or by hand.
	if err := configuration.Validate(); err != nil {
		return errorprefix.Errorf("configstore: config: the stored configuration is not usable: %w", err)
	}
	if err := validatePaths(configuration); err != nil {
		return err
	}
	configuration.Database = self.connection

	// The domain table's secrets are sealed with the server secret, which
	// has just been read.
	if err := self.database.SetSecret(configuration.Secret()); err != nil {
		return err
	}

	self.store(configuration, rows.Version)
	self.notify(configuration)
	return nil
}

func (self *dbStore) snapshot() (*config.Configuration, int64) {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	return self.current, self.version
}

func (self *dbStore) store(configuration *config.Configuration, version int64) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	self.current = configuration
	self.version = version
}

// Update applies a change, and retries it against a fresh copy when another
// instance got there first.
//
// The mutation runs again rather than being merged, because a mutation is a
// function of the configuration it was given.
func (self *dbStore) Update(mutate func(*config.Configuration) error) error {
	for attempt := 0; ; attempt++ {
		base, version := self.snapshot()

		changed, err := config.Clone(base)
		if err != nil {
			return err
		}
		if err := mutate(changed); err != nil {
			return err
		}
		changed.Database = self.connection
		if err := changed.Validate(); err != nil {
			return err
		}

		rows, err := config.ToRows(changed, version, self.secretFile)
		if err != nil {
			return err
		}
		saved, err := self.database.SaveConfiguration(rows)
		if err == nil {
			if err := self.database.SetSecret(changed.Secret()); err != nil {
				return err
			}
			self.storeSaved(changed, saved)
			self.notify(changed)
			return nil
		}
		if !errors.Is(err, db.ErrConfigurationChanged) || attempt >= retries {
			return err
		}
		log.Noticef("the configuration changed while a change was being made; retrying against the new one")
		if err := self.Reload(); err != nil {
			return err
		}
	}
}

// storeSaved keeps what was just saved, after any Reload that read the version
// before the save, so that it cannot put the older copy back over this one.
func (self *dbStore) storeSaved(configuration *config.Configuration, version int64) {
	self.reloadMutex.Lock()
	defer self.reloadMutex.Unlock()
	self.store(configuration, version)
}

func (self *dbStore) Subscribe(subscriber func(*config.Configuration)) func() {
	self.subscribersMutex.Lock()
	defer self.subscribersMutex.Unlock()
	id := self.nextSubscriber
	self.nextSubscriber++
	self.subscribers[id] = subscriber
	return func() {
		self.subscribersMutex.Lock()
		defer self.subscribersMutex.Unlock()
		delete(self.subscribers, id)
	}
}

func (self *dbStore) Close() error {
	close(self.stop)
	<-self.done
	return nil
}

// watch notices a change made by another instance, by asking for the version
// rather than by listening: one indexed read every five seconds is cheaper
// than keeping a LISTEN connection alive.
func (self *dbStore) watch() {
	defer deferutil.Recover()
	defer close(self.done)

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-self.stop:
			return
		case <-ticker.C:
			self.reloadWhenChanged()
		}
	}
}

func (self *dbStore) reloadWhenChanged() {
	defer deferutil.Recover()
	version, err := self.database.ConfigurationVersion()
	if err != nil {
		log.Warningf("could not check the configuration version: %s", err)
		return
	}
	current := self.currentVersion()
	if version == current {
		return
	}
	log.Noticef("the configuration changed elsewhere, from version %d to %d; reloading", current, version)
	if err := self.Reload(); err != nil {
		log.Errorf("could not reload the configuration: %s", err)
	}
}

func (self *dbStore) currentVersion() int64 {
	self.mutex.RLock()
	defer self.mutex.RUnlock()
	return self.version
}

func (self *dbStore) notify(configuration *config.Configuration) {
	for _, subscriber := range self.subscriberList() {
		subscriber(configuration)
	}
}

func (self *dbStore) subscriberList() []func(*config.Configuration) {
	self.subscribersMutex.Lock()
	defer self.subscribersMutex.Unlock()
	subscribers := make([]func(*config.Configuration), 0, len(self.subscribers))
	for _, subscriber := range self.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	return subscribers
}

// LoadStored reads the stored settings without judging them, for the callers
// that need to know what is there rather than to run on it.
func LoadStored(database db.Database, secretFile *config.SecretFile) (*config.Configuration, error) {
	rows, err := database.LoadConfiguration()
	if err != nil {
		return nil, err
	}
	return config.FromRows(rows, secretFile)
}

// Replace writes whole settings over whatever is stored, and reports what
// was there before. The one operation that replaces rather than changes, so
// it has nothing to reload and nobody to notify. The caller is expected to
// have validated what it is storing.
func Replace(database db.Database, configuration *config.Configuration, secretFile *config.SecretFile) (*config.Configuration, error) {
	rows, err := database.LoadConfiguration()
	if err != nil {
		return nil, err
	}
	existing, err := config.FromRows(rows, secretFile)
	if err != nil {
		return nil, err
	}
	replacement, err := config.ToRows(configuration, rows.Version, secretFile)
	if err != nil {
		return nil, err
	}
	if _, err := database.SaveConfiguration(replacement); err != nil {
		return nil, err
	}
	return existing, nil
}

// Initialize writes a seed into a database that has no settings in it yet,
// and reports whether it did. The seed is described lazily, by the function
// passed in, so that the cost and the demands of building one fall only on a
// start that actually needs it.
//
// Two instances starting against the same empty database is a race that
// resolves itself: the write carries version zero, the stored version is
// still zero only for the one that gets there first, and the other is told
// the configuration changed and reports that it did not seed.
func Initialize(database db.Database, describe func() (*config.Configuration, error), secretFile *config.SecretFile) (bool, error) {
	version, err := database.ConfigurationVersion()
	if err != nil {
		return false, err
	}
	if version != 0 {
		return false, nil
	}
	seed, err := describe()
	if err != nil {
		return false, err
	}
	rows, err := config.ToRows(seed, 0, secretFile)
	if err != nil {
		return false, err
	}
	if _, err := database.SaveConfiguration(rows); err != nil {
		if errors.Is(err, db.ErrConfigurationChanged) {
			log.Noticef("another instance configured this database first; using what it wrote")
			return false, nil
		}
		return false, err
	}
	log.Noticef("this database had no configuration; wrote the one described by the environment")
	return true, nil
}
