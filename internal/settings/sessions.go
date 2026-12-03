package settings

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
)

func (s *Store) Sessions() ([]Session, error) {
	rows, err := s.db.Query("SELECT id, " + profileColumns + " FROM sessions ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []Session
	for rows.Next() {
		var session Session
		if err := rows.Scan(append([]any{&session.ID}, session.pointers()...)...); err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (s *Store) AddSession(p Profile) (int64, error) {
	result, err := s.db.Exec("INSERT INTO sessions ("+profileColumns+") VALUES ("+profilePlaceholders+")", p.values()...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateSession saves the tab and its saved server profile atomically.
func (s *Store) UpdateSession(session Session, previous Profile) error {
	return inTx(s.db, func(tx *sql.Tx) error {
		result, err := tx.Exec("UPDATE sessions SET "+profileAssignments+" WHERE id = ?", append(session.values(), session.ID)...)
		if err := requireSession(result, err); err != nil {
			return err
		}
		return updateProfile(tx, previous, session.Profile)
	})
}

// DeleteSession removes the tab and its saved server profile atomically.
func (s *Store) DeleteSession(session Session) error {
	return inTx(s.db, func(tx *sql.Tx) error {
		result, err := tx.Exec("DELETE FROM sessions WHERE id = ?", session.ID)
		if err := requireSession(result, err); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM settings WHERE key = ?", recentTunnelsKey(session.ID)); err != nil {
			return err
		}
		return deleteProfile(tx, session.Profile)
	})
}

func requireSession(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return errors.New("session not found in the database")
	}
	return err
}

func recentTunnelsKey(sessionID int64) string {
	return "recent_tunnels:" + strconv.FormatInt(sessionID, 10)
}

// RecentTunnels returns the tunnels last opened by hand in a session, the
// latest first.
func (s *Store) RecentTunnels(sessionID int64) ([]string, error) {
	value, err := s.Setting(recentTunnelsKey(sessionID))
	if value == "" {
		return nil, err
	}
	return strings.Split(value, "\n"), err
}

func (s *Store) SaveRecentTunnels(sessionID int64, specs []string) error {
	return s.SaveSetting(recentTunnelsKey(sessionID), strings.Join(specs, "\n"))
}
