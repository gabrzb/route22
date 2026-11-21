package remote

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strings"

	"github.com/gabrzb/route22/internal/localfs"
)

// sshConfig holds the parts of an OpenSSH client configuration that Route22
// uses. Like OpenSSH, the first value found for a keyword wins, and every
// IdentityFile adds a key.
type sshConfig struct {
	entries []configEntry
}

type configEntry struct {
	patterns []string // nil applies to every host; a "!" prefix excludes
	keyword  string   // lower case
	args     []string
}

// hostConfig is what the configuration says about one host.
type hostConfig struct {
	HostName, User, Port string
	IdentityFiles        []string
	ProxyJump            string
	ProxyCommand         string
	// values holds the first arguments of every other keyword, and lists every
	// occurrence of the keywords that add up, such as LocalForward.
	values map[string][]string
	lists  map[string][][]string
}

// additive keywords add a value each time they appear instead of keeping the first.
var additive = map[string]bool{
	"identityfile": true, "certificatefile": true, "sendenv": true, "setenv": true,
	"localforward": true, "remoteforward": true, "dynamicforward": true,
}

// value is the first argument of keyword, or "".
func (h hostConfig) value(keyword string) string {
	if args := h.values[keyword]; len(args) > 0 {
		return args[0]
	}
	return ""
}

const maxIncludeDepth = 16

// loadSSHConfig reads ~/.ssh/config. A missing file is an empty configuration.
func loadSSHConfig(home string) (*sshConfig, error) {
	c := &sshConfig{}
	err := c.read(filepath.Join(home, ".ssh", "config"), home, nil, 0)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	return c, err
}

func (c *sshConfig) read(file, home string, patterns []string, depth int) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return c.parse(f, home, patterns, depth)
}

// parse adds the entries of a file. patterns is the Host block an Include
// appeared in, which its contents stay under, as OpenSSH does.
func (c *sshConfig) parse(r io.Reader, home string, patterns []string, depth int) error {
	inMatch := false
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		keyword, args := splitConfigLine(scanner.Text())
		switch keyword {
		case "":
			continue
		case "host":
			patterns, inMatch = args, false
			continue
		case "match":
			// Match blocks need runtime conditions Route22 does not evaluate,
			// so their settings never apply.
			inMatch = true
			continue
		}
		if inMatch {
			continue
		}
		if keyword == "include" {
			if depth >= maxIncludeDepth {
				return errors.New("~/.ssh/config: Include is nested too deeply")
			}
			for _, pattern := range args {
				if err := c.include(pattern, home, patterns, depth+1); err != nil {
					return err
				}
			}
			continue
		}
		c.entries = append(c.entries, configEntry{patterns: patterns, keyword: keyword, args: args})
	}
	return scanner.Err()
}

func (c *sshConfig) include(pattern, home string, patterns []string, depth int) error {
	pattern = localfs.ExpandTilde(pattern, home)
	if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(home, ".ssh", pattern)
	}
	files, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := c.read(file, home, patterns, depth); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// splitConfigLine returns the lower-case keyword and its arguments. Keyword
// and arguments are separated by spaces or "=", and arguments may be quoted.
func splitConfigLine(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	keyword := strings.ToLower(line[:end])
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimLeft(strings.TrimPrefix(rest, "="), " \t")
	var args []string
	for rest != "" {
		var arg string
		if rest[0] == '"' {
			closing := strings.IndexByte(rest[1:], '"')
			if closing < 0 {
				arg, rest = rest[1:], ""
			} else {
				arg, rest = rest[1:closing+1], rest[closing+2:]
			}
		} else if i := strings.IndexAny(rest, " \t"); i >= 0 {
			arg, rest = rest[:i], rest[i:]
		} else {
			arg, rest = rest, ""
		}
		args = append(args, arg)
		rest = strings.TrimLeft(rest, " \t")
	}
	return keyword, args
}

// matchesHost applies OpenSSH's rules: the host must match one pattern and no
// negated one, ignoring case.
func matchesHost(patterns []string, host string) bool {
	if patterns == nil {
		return true
	}
	host = strings.ToLower(host)
	matched := false
	for _, p := range patterns {
		negated := strings.HasPrefix(p, "!")
		ok, _ := path.Match(strings.ToLower(strings.TrimPrefix(p, "!")), host)
		if ok && negated {
			return false
		}
		matched = matched || ok
	}
	return matched
}

// lookup returns what the configuration says about host.
func (c *sshConfig) lookup(host string) hostConfig {
	h := hostConfig{values: map[string][]string{}, lists: map[string][][]string{}}
	for _, e := range c.entries {
		if len(e.args) == 0 || !matchesHost(e.patterns, host) {
			continue
		}
		if additive[e.keyword] {
			h.lists[e.keyword] = append(h.lists[e.keyword], e.args)
			if e.keyword == "identityfile" {
				h.IdentityFiles = append(h.IdentityFiles, e.args[0])
			}
			continue
		}
		if _, set := h.values[e.keyword]; set {
			continue
		}
		h.values[e.keyword] = e.args
		switch e.keyword {
		case "hostname":
			h.HostName = e.args[0]
		case "user":
			h.User = e.args[0]
		case "port":
			h.Port = e.args[0]
		case "proxyjump":
			h.ProxyJump = e.args[0]
		case "proxycommand":
			h.ProxyCommand = strings.Join(e.args, " ")
		}
	}
	return h
}

// expandTokens replaces the OpenSSH tokens Route22 knows: %h host, %p port,
// %r remote user, %u local user, %d home and %%, then a leading ~.
func expandTokens(s string, tokens map[byte]string, home string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			return "", fmt.Errorf("~/.ssh/config: %q ends with %%", s)
		}
		i++
		if s[i] == '%' {
			b.WriteByte('%')
			continue
		}
		value, ok := tokens[s[i]]
		if !ok {
			return "", fmt.Errorf("~/.ssh/config: %%%c in %q is not supported", s[i], s)
		}
		b.WriteString(value)
	}
	return localfs.ExpandTilde(b.String(), home), nil
}

// localUser is the account name OpenSSH uses when nothing names a user.
func localUser() string {
	if u, err := user.Current(); err == nil {
		name := u.Username
		if i := strings.LastIndexAny(name, `\/`); i >= 0 {
			name = name[i+1:] // Windows reports DOMAIN\name
		}
		if name != "" {
			return name
		}
	}
	for _, key := range []string{"USER", "USERNAME"} {
		if name := os.Getenv(key); name != "" {
			return name
		}
	}
	return ""
}
