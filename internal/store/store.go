// Package store keeps Tracks' data in a SQLite database: schema,
// migrations and queries.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrNameTaken = errors.New("name already taken")
	ErrPathTaken = errors.New("path already taken")
	// ErrTooNew is returned for a database written by a newer Tracks.
	ErrTooNew = errors.New("database is newer than this Tracks")
	// ErrNoDatabase is returned by OpenReadOnly when there is no database yet.
	ErrNoDatabase = errors.New("no database yet")
	// ErrOutdated is returned by OpenReadOnly for a database an older
	// Tracks wrote, which only opening it for writing migrates.
	ErrOutdated = errors.New("database is older than this Tracks: start Tracks once to update it")
)

// Store is an open database.
type Store struct {
	db *sql.DB
}

// Open opens the database at path, creating it if needed, and migrates
// it to the current schema.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := private(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	// One connection: writes never compete inside the process, and the
	// pragmas below hold for every query.
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	all, err := steps()
	if err == nil {
		err = migrate(ctx, db, path, all)
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

// OpenReadOnly opens the database at path for reading only, for commands
// that must work where the state folder isn't writable. It creates no
// folder or file, changes no mode and migrates nothing: it returns
// ErrNoDatabase when path doesn't exist and ErrOutdated or ErrTooNew
// when the schema isn't this Tracks'. In a folder it can't write to, it
// reads a WAL database while another connection, the daemon's, has it
// open; SQLite can't make the shared-memory file there itself.
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoDatabase
	} else if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("mode", "ro")
	for _, p := range []string{"busy_timeout(5000)", "foreign_keys(1)", "query_only(1)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	all, err := steps()
	var version int
	if err == nil {
		version, err = userVersion(ctx, db)
	}
	switch {
	case err != nil:
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	case version > len(all):
		_ = db.Close()
		return nil, fmt.Errorf("%w: schema %d, this Tracks knows %d", ErrTooNew, version, len(all))
	case version < len(all):
		_ = db.Close()
		return nil, ErrOutdated
	}
	return &Store{db: db}, nil
}

// private keeps the database to its owner: it holds prompts and session
// IDs. The folder gets 0700 and the files 0600; SQLite gives the WAL and
// shared-memory files it creates the database's mode.
func private(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(p, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// dsn sets up every connection:
//   - WAL lets other processes read while one writes;
//   - busy_timeout waits for another process's write lock instead of
//     failing;
//   - synchronous=NORMAL is safe with WAL: a crash loses nothing, a
//     power cut at most the last transaction;
//   - foreign_keys is off per connection unless turned on;
//   - _txlock=immediate takes the write lock when a transaction
//     begins, so two writers wait instead of failing mid-transaction.
func dsn(path string) string {
	q := url.Values{}
	for _, p := range []string{"journal_mode(WAL)", "busy_timeout(5000)", "synchronous(NORMAL)", "foreign_keys(1)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	return (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String()
}

// constraint maps a unique-constraint failure to the error for its
// column, and leaves other errors alone.
func constraint(err error) error {
	var e *sqlite.Error
	if !errors.As(err, &e) || e.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return err
	}
	switch msg := e.Error(); {
	case strings.Contains(msg, ".name"):
		return ErrNameTaken
	case strings.Contains(msg, ".path"):
		return ErrPathTaken
	}
	return err
}
