package remote

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// ChangedHostError reports a server whose key differs from the one saved in
// known_hosts. It is never trusted on its own: ReplaceHostKey replaces the
// saved key once the user checked the new one.
type ChangedHostError struct {
	Host string // host:port as dialed
	Key  ssh.PublicKey
	Old  []knownhosts.KnownKey // the keys saved for it, with their file and line

	// otherPort means Old was saved for port 22 and Host uses another one, so
	// those entries belong to another server and stay.
	otherPort bool
}

func (e *ChangedHostError) Error() string {
	return fmt.Sprintf("host key for %s rejected (%s): %v", e.Host, ssh.FingerprintSHA256(e.Key), e.Unwrap())
}

func (e *ChangedHostError) Unwrap() error { return &knownhosts.KeyError{Want: e.Old} }

// Fingerprint is the SHA-256 fingerprint of the new key.
func (e *ChangedHostError) Fingerprint() string { return ssh.FingerprintSHA256(e.Key) }

// Saved lists the keys known_hosts has for the host, as type and fingerprint.
func (e *ChangedHostError) Saved() []string {
	var saved []string
	for _, k := range e.Old {
		saved = append(saved, k.Key.Type()+" "+ssh.FingerprintSHA256(k.Key))
	}
	return saved
}

// KnownHost is an entry of the user's known_hosts.
type KnownHost struct {
	Line        int    // 1-based
	Text        string // the whole line, to check it before removing it
	Hosts       string // the host patterns, or "(hashed)" for hashed names
	Marker      string // @cert-authority or @revoked, if any
	Type        string
	Fingerprint string
}

func userKnownHosts() (string, error) {
	home, err := userHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "known_hosts"), nil
}

// KnownHosts lists the entries of the user's known_hosts. A missing file has none.
func KnownHosts() ([]KnownHost, error) {
	path, err := userKnownHosts()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hosts []KnownHost
	for i, line := range strings.Split(string(data), "\n") {
		marker, names, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
		if err != nil {
			continue // comments, blank lines and lines it cannot read
		}
		shown := strings.Join(names, ",")
		if strings.HasPrefix(shown, "|1|") {
			shown = "(hashed)"
		}
		if marker != "" {
			marker = "@" + marker
		}
		hosts = append(hosts, KnownHost{Line: i + 1, Text: line, Hosts: shown, Marker: marker,
			Type: key.Type(), Fingerprint: ssh.FingerprintSHA256(key)})
	}
	return hosts, nil
}

// ForgetKnownHosts removes entries from the user's known_hosts, keeping every
// other line, comments included. It refuses if a line changed since it was
// listed, and replaces the file at once, so a failed write keeps the old one.
func ForgetKnownHosts(entries ...KnownHost) error {
	path, err := userKnownHosts()
	if err != nil {
		return err
	}
	return removeLines(path, entries)
}

func removeLines(path string, entries []KnownHost) error {
	return rewriteLines(path, func(lines []string) ([]string, error) {
		drop := map[int]bool{}
		for _, e := range entries {
			if e.Line < 1 || e.Line > len(lines) || lines[e.Line-1] != e.Text {
				return nil, errKnownHostsChanged
			}
			drop[e.Line-1] = true
		}
		kept := make([]string, 0, len(lines))
		for i, line := range lines {
			if !drop[i] {
				kept = append(kept, line)
			}
		}
		return kept, nil
	})
}

var errKnownHostsChanged = errors.New("known_hosts changed since it was read; try again")

// rewriteLines replaces the file at once with what edit makes of its lines, so
// a failed write keeps the old one.
func rewriteLines(path string, edit func([]string) ([]string, error)) error {
	// The rename below would replace a link, such as one into a dotfiles
	// folder, and leave the file it points to unchanged.
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines, err := edit(strings.Split(string(data), "\n"))
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".known_hosts-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(strings.Join(lines, "\n")); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ReplaceHostKey trusts the new key of a server whose key changed: in one
// write, it takes the server out of its old entries in the user's known_hosts
// and saves the new key. Other hosts of those entries keep them. Entries in the
// system's known_hosts cannot be replaced from here.
func ReplaceHostKey(e *ChangedHostError) error {
	path, err := userKnownHosts()
	if err != nil {
		return err
	}
	if e.otherPort {
		return trustHost(path, &UnknownHostError{Host: e.Host, Key: e.Key})
	}
	host := knownhosts.Normalize(e.Host)
	return rewriteLines(path, func(lines []string) ([]string, error) {
		drop := map[int]bool{}
		for _, old := range e.Old {
			if filepath.Clean(old.Filename) != filepath.Clean(path) {
				return nil, fmt.Errorf("the old key is in %s, which Route22 does not change", old.Filename)
			}
			if old.Line < 1 || old.Line > len(lines) {
				return nil, errKnownHostsChanged
			}
			line := lines[old.Line-1]
			marker, names, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
			if err != nil || !bytes.Equal(key.Marshal(), old.Key.Marshal()) {
				return nil, errKnownHostsChanged
			}
			if marker != "" {
				continue // an authority signs for other hosts too, and is not the old key
			}
			if rest := withoutHost(names, host); rest != "" {
				lines[old.Line-1] = strings.Replace(line, strings.Join(names, ","), rest, 1)
			} else {
				drop[old.Line-1] = true
			}
		}
		var kept []string
		for i, line := range lines {
			if !drop[i] {
				kept = append(kept, line)
			}
		}
		if n := len(kept); n > 0 && kept[n-1] == "" {
			kept = kept[:n-1]
		}
		return append(kept, knownhosts.Line([]string{host}, e.Key), ""), nil
	})
}

// withoutHost returns the host patterns of an entry changed to not match host,
// or "" when they would match nothing else.
func withoutHost(names []string, host string) string {
	var rest []string
	matches, wildcard := false, false
	for _, name := range names {
		if strings.HasPrefix(name, "|") || knownhosts.Normalize(name) == host {
			continue // a hashed entry has a single name
		}
		rest = append(rest, name)
		if !strings.HasPrefix(name, "!") {
			matches = true
			wildcard = wildcard || strings.ContainsAny(name, "*?")
		}
	}
	if !matches {
		return ""
	}
	if wildcard {
		rest = append(rest, "!"+host)
	}
	return strings.Join(rest, ",")
}
