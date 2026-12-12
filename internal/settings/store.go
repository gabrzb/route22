// Package settings persists UI preferences and connection metadata.
package settings

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Session struct {
	ID int64
	Profile
}

type Store struct {
	db  *sql.DB
	dir string // the settings folder; empty for a store opened by path alone
}

// ThemesDir is the folder of the user's theme files, next to the database.
func (s *Store) ThemesDir() string {
	if s.dir == "" {
		return ""
	}
	return filepath.Join(s.dir, "themes")
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("invalid settings directory")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	s, err := open(filepath.Join(dir, "settings.sqlite"))
	if err != nil {
		return nil, err
	}
	s.dir = dir
	return s, nil
}

func open(path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	switch {
	case err == nil:
		if err := f.Close(); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrExist):
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("invalid settings file")
		}
		if err := os.Chmod(path, 0600); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}

	// A Windows path becomes file:///C:/..., the form SQLite expects.
	uriPath := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" {
		uriPath = "/" + uriPath
	}
	dsn := url.URL{Scheme: "file", Path: uriPath, RawQuery: "_pragma=busy_timeout(1500)&_txlock=immediate"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := initialize(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// inTx runs f in a transaction, committing only when it succeeds.
func inTx(db *sql.DB, f func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func initialize(db *sql.DB) error { return inTx(db, migrate) }

func migrate(tx *sql.Tx) error {
	_, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS snippets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			command TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS tunnels (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			spec TEXT NOT NULL
		);
		CREATE UNIQUE INDEX IF NOT EXISTS tunnels_name ON tunnels (session_id, name COLLATE NOCASE);
		CREATE TABLE IF NOT EXISTS profiles (
			host TEXT NOT NULL,
			port TEXT NOT NULL,
			username TEXT NOT NULL,
			key_path TEXT NOT NULL,
			alias TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (host, port, username)
		);
	`)
	if err != nil {
		return err
	}
	if err := addMissingColumns(tx, "profiles"); err != nil {
		return err
	}

	var hasSessions bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'sessions')`).Scan(&hasSessions); err != nil {
		return err
	}
	if !hasSessions {
		// Import saved servers once, including installations that predate persistent tabs.
		_, err := tx.Exec(`
			CREATE TABLE sessions (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				host TEXT NOT NULL,
				port TEXT NOT NULL,
				username TEXT NOT NULL,
				key_path TEXT NOT NULL,
				alias TEXT NOT NULL
			);
			INSERT INTO sessions (host, port, username, key_path, alias)
				SELECT host, port, username, key_path, alias FROM profiles
				ORDER BY host, username, port;
		`)
		if err != nil {
			return err
		}
	}
	return addMissingColumns(tx, "sessions")
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Theme() (string, error) { return s.Setting("theme") }

func (s *Store) SaveTheme(theme string) error { return s.SaveSetting("theme", theme) }

// Setting returns a preference, or "" when it was never saved.
func (s *Store) Setting(key string) (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (s *Store) SaveSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) SaveProfile(p Profile) error {
	_, err := s.db.Exec("INSERT INTO profiles ("+profileColumns+") VALUES ("+profilePlaceholders+
		") ON CONFLICT (host, port, username) DO UPDATE SET "+profileFromExcluded, p.values()...)
	return err
}

func updateProfile(tx *sql.Tx, previous, next Profile) error {
	result, err := tx.Exec("UPDATE OR IGNORE profiles SET "+profileAssignments+" WHERE host = ? AND port = ? AND username = ?",
		append(next.values(), previous.Host, previous.Port, previous.User)...)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		result, err = tx.Exec("INSERT OR IGNORE INTO profiles ("+profileColumns+") VALUES ("+profilePlaceholders+")", next.values()...)
		if err != nil {
			return err
		}
		changed, err = result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			return errors.New("a profile for this host, port and user is already saved")
		}
	}
	return nil
}

func (s *Store) DeleteProfile(p Profile) error { return deleteProfile(s.db, p) }

// deleteProfile runs on the database or inside a transaction.
func deleteProfile(db interface {
	Exec(string, ...any) (sql.Result, error)
}, p Profile) error {
	_, err := db.Exec("DELETE FROM profiles WHERE host = ? AND port = ? AND username = ?", p.Host, p.Port, p.User)
	return err
}

func (s *Store) Profiles() ([]Profile, error) {
	rows, err := s.db.Query("SELECT " + profileColumns + " FROM profiles ORDER BY host, username, port")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var profiles []Profile
	for rows.Next() {
		var p Profile
		if err := rows.Scan(p.pointers()...); err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	return profiles, rows.Err()
}

// Snippet is a saved command, pasted into a terminal by name.
type Snippet struct {
	ID            int64
	Name, Command string
}

func (s *Store) Snippets() ([]Snippet, error) {
	rows, err := s.db.Query("SELECT id, name, command FROM snippets ORDER BY name COLLATE NOCASE, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var snippets []Snippet
	for rows.Next() {
		var sn Snippet
		if err := rows.Scan(&sn.ID, &sn.Name, &sn.Command); err != nil {
			return nil, err
		}
		snippets = append(snippets, sn)
	}
	return snippets, rows.Err()
}

// SaveSnippet adds a snippet without an ID and replaces the one with its ID.
func (s *Store) SaveSnippet(sn Snippet) error {
	if sn.ID == 0 {
		_, err := s.db.Exec("INSERT INTO snippets (name, command) VALUES (?, ?)", sn.Name, sn.Command)
		return err
	}
	_, err := s.db.Exec("UPDATE snippets SET name = ?, command = ? WHERE id = ?", sn.Name, sn.Command, sn.ID)
	return err
}

func (s *Store) DeleteSnippet(id int64) error {
	_, err := s.db.Exec("DELETE FROM snippets WHERE id = ?", id)
	return err
}

// LogsDir is the folder terminal logs are written to, next to the database.
func (s *Store) LogsDir() string {
	if s.dir == "" {
		return ""
	}
	return filepath.Join(s.dir, "logs")
}
