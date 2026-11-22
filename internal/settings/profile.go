package settings

import (
	"database/sql"
	"strings"
)

// Profile is a saved server: where to connect and how. The lists among its
// options hold one entry per line, so a Profile stays comparable with ==.
type Profile struct {
	Host, Port, User, KeyPath, Alias string

	ForwardAgent bool   // pass the local ssh-agent on to the terminals
	Group        string // a name that groups saved servers
	Command      string // typed into the first terminal once it opens
	Env          string // NAME=value lines, sent to every terminal
	Forwards     string // tunnel lines, such as "L 8080:localhost:80"
}

// columns are a profile's columns, in the order of Profile. The first three
// identify a saved server; columns after alias came later and are added to
// older databases.
var columns = []struct{ name, decl string }{
	{"host", "TEXT NOT NULL"},
	{"port", "TEXT NOT NULL"},
	{"username", "TEXT NOT NULL"},
	{"key_path", "TEXT NOT NULL"},
	{"alias", "TEXT NOT NULL DEFAULT ''"},
	{"forward_agent", "INTEGER NOT NULL DEFAULT 0"},
	{"group_name", "TEXT NOT NULL DEFAULT ''"},
	{"command", "TEXT NOT NULL DEFAULT ''"},
	{"env", "TEXT NOT NULL DEFAULT ''"},
	{"forwards", "TEXT NOT NULL DEFAULT ''"},
}

// addedColumns starts at alias, the first column older databases may lack.
const addedColumns = 4

func (p *Profile) pointers() []any {
	return []any{&p.Host, &p.Port, &p.User, &p.KeyPath, &p.Alias, &p.ForwardAgent, &p.Group, &p.Command, &p.Env, &p.Forwards}
}

func (p Profile) values() []any {
	return []any{p.Host, p.Port, p.User, p.KeyPath, p.Alias, p.ForwardAgent, p.Group, p.Command, p.Env, p.Forwards}
}

// columnSQL joins the columns for SQL: "host, port, ...", "?, ?, ...",
// "host = ?, port = ?, ..." and, for an upsert, the columns after the key set
// from excluded.
func columnSQL() (names, placeholders, assignments, fromExcluded string) {
	var n, p, a, e []string
	for i, c := range columns {
		n = append(n, c.name)
		p = append(p, "?")
		a = append(a, c.name+" = ?")
		if i >= 3 {
			e = append(e, c.name+" = excluded."+c.name)
		}
	}
	return strings.Join(n, ", "), strings.Join(p, ", "), strings.Join(a, ", "), strings.Join(e, ", ")
}

var profileColumns, profilePlaceholders, profileAssignments, profileFromExcluded = columnSQL()

// addMissingColumns brings a table created by an older version up to date.
func addMissingColumns(tx *sql.Tx, table string) error {
	for _, c := range columns[addedColumns:] {
		var has bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name = ?)", table, c.name).Scan(&has); err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := tx.Exec("ALTER TABLE " + table + " ADD COLUMN " + c.name + " " + c.decl); err != nil {
			return err
		}
	}
	return nil
}
