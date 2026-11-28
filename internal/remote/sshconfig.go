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
	block
	keyword string // lower case
	args    []string
}

// block is the Host or Match block an entry belongs to.
type block struct {
	patterns []string    // Host patterns; nil applies to every host; a "!" prefix excludes
	match    []criterion // set for a Match block, whose criteria all must hold
}

// criterion is one condition of a Match line, such as "host *.prod" or "!user root".
type criterion struct {
	negate   bool
	kind     string // all, host, originalhost, user, localuser, or never for one Route22 cannot evaluate
	patterns []string
}

// matchContext is what Match criteria are checked against.
type matchContext struct {
	original string // the host as typed
	host     string // after HostName
	user     string // the remote user
	local    string // the local user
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
	err := c.read(filepath.Join(home, ".ssh", "config"), home, block{}, 0)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	return c, err
}

func (c *sshConfig) read(file, home string, b block, depth int) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return c.parse(f, home, b, depth)
}

// parse adds the entries of a file. b is the block an Include appeared in,
// which its contents stay under, as OpenSSH does.
func (c *sshConfig) parse(r io.Reader, home string, b block, depth int) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		keyword, args := splitConfigLine(scanner.Text())
		switch keyword {
		case "":
			continue
		case "host":
			b = block{patterns: args}
			continue
		case "match":
			b = block{match: parseMatch(args)}
			continue
		}
		if keyword == "include" {
			if depth >= maxIncludeDepth {
				return errors.New("~/.ssh/config: Include is nested too deeply")
			}
			for _, pattern := range args {
				if err := c.include(pattern, home, b, depth+1); err != nil {
					return err
				}
			}
			continue
		}
		c.entries = append(c.entries, configEntry{block: b, keyword: keyword, args: args})
	}
	return scanner.Err()
}

func (c *sshConfig) include(pattern, home string, b block, depth int) error {
	pattern = localfs.ExpandTilde(pattern, home)
	if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(home, ".ssh", pattern)
	}
	files, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := c.read(file, home, b, depth); err != nil && !errors.Is(err, os.ErrNotExist) {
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

// parseMatch reads the criteria of a Match line. A criterion Route22 cannot
// evaluate, such as exec, makes the block never apply, which is safer than
// applying settings meant for other cases.
func parseMatch(args []string) []criterion {
	var criteria []criterion
	for i := 0; i < len(args); i++ {
		c := criterion{kind: strings.ToLower(args[i])}
		c.kind, c.negate = strings.CutPrefix(c.kind, "!")
		switch c.kind {
		case "all", "canonical", "final":
			// Route22 resolves names once, so canonical and final always hold.
			c.kind = "all"
		case "host", "originalhost", "user", "localuser":
			if i+1 >= len(args) {
				return []criterion{{kind: "never"}}
			}
			i++
			c.patterns = strings.Split(args[i], ",")
		default:
			return []criterion{{kind: "never"}}
		}
		criteria = append(criteria, c)
	}
	if len(criteria) == 0 {
		return []criterion{{kind: "never"}}
	}
	return criteria
}

func (b block) applies(ctx matchContext) bool {
	if b.match == nil {
		return matchesHost(b.patterns, ctx.original)
	}
	for _, c := range b.match {
		var ok bool
		switch c.kind {
		case "all":
			ok = true
		case "host":
			ok = matchesHost(c.patterns, ctx.host)
		case "originalhost":
			ok = matchesHost(c.patterns, ctx.original)
		case "user":
			ok = matchesHost(c.patterns, ctx.user)
		case "localuser":
			ok = matchesHost(c.patterns, ctx.local)
		default:
			return false
		}
		if ok == c.negate {
			return false
		}
	}
	return true
}

// lookup returns what the configuration says about host, for Host blocks
// and Match blocks that need no more than the name.
func (c *sshConfig) lookup(host string) hostConfig {
	return c.lookupFor(matchContext{original: host, host: host})
}

// lookupFor returns what the configuration says in ctx.
func (c *sshConfig) lookupFor(ctx matchContext) hostConfig {
	h := hostConfig{values: map[string][]string{}, lists: map[string][][]string{}}
	for _, e := range c.entries {
		if len(e.args) == 0 || !e.applies(ctx) {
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

// ConfigHosts lists the hosts ~/.ssh/config names without wildcards, in
// order, to save them as servers.
func ConfigHosts() ([]string, error) {
	home, err := userHome()
	if err != nil {
		return nil, err
	}
	cfg, err := loadSSHConfig(home)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var hosts []string
	for _, e := range cfg.entries {
		for _, p := range e.patterns {
			if strings.ContainsAny(p, "*?!") || seen[strings.ToLower(p)] {
				continue
			}
			if _, ok := parseHost(p); ok {
				seen[strings.ToLower(p)] = true
				hosts = append(hosts, p)
			}
		}
	}
	return hosts, nil
}
