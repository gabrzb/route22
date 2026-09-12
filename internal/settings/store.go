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

type Profile struct {
	Host, Port, User, KeyPath string
}

type Store struct{ db *sql.DB }

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("diretório de configuração inválido")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	return open(filepath.Join(dir, "settings.sqlite"))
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
			return nil, errors.New("arquivo de configuração inválido")
		}
		if err := os.Chmod(path, 0600); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}

	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(1500)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS profiles (
			host TEXT NOT NULL,
			port TEXT NOT NULL,
			username TEXT NOT NULL,
			key_path TEXT NOT NULL,
			PRIMARY KEY (host, port, username)
		);
	`)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Theme() (string, error) {
	var theme string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = 'theme'").Scan(&theme)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return theme, err
}

func (s *Store) SaveTheme(theme string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES ('theme', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, theme)
	return err
}

func (s *Store) SaveProfile(p Profile) error {
	_, err := s.db.Exec(`INSERT INTO profiles (host, port, username, key_path) VALUES (?, ?, ?, ?)
		ON CONFLICT (host, port, username) DO UPDATE SET key_path = excluded.key_path`,
		p.Host, p.Port, p.User, p.KeyPath)
	return err
}

// UpdateProfile replaces the saved endpoint or creates it if the session was never saved.
func (s *Store) UpdateProfile(previous, next Profile) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`UPDATE OR IGNORE profiles SET host = ?, port = ?, username = ?, key_path = ?
		WHERE host = ? AND port = ? AND username = ?`,
		next.Host, next.Port, next.User, next.KeyPath, previous.Host, previous.Port, previous.User)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		result, err = tx.Exec(`INSERT OR IGNORE INTO profiles (host, port, username, key_path) VALUES (?, ?, ?, ?)`,
			next.Host, next.Port, next.User, next.KeyPath)
		if err != nil {
			return err
		}
		changed, err = result.RowsAffected()
		if err != nil {
			return err
		}
		if changed == 0 {
			return errors.New("já existe um perfil salvo para esse host, porta e usuário")
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteProfile(p Profile) error {
	_, err := s.db.Exec("DELETE FROM profiles WHERE host = ? AND port = ? AND username = ?", p.Host, p.Port, p.User)
	return err
}

func (s *Store) Profiles() ([]Profile, error) {
	rows, err := s.db.Query("SELECT host, port, username, key_path FROM profiles ORDER BY host, username, port")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var profiles []Profile
	for rows.Next() {
		var p Profile
		if err := rows.Scan(&p.Host, &p.Port, &p.User, &p.KeyPath); err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	return profiles, rows.Err()
}
