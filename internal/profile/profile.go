// Package profile checks, names and searches saved servers.
package profile

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

// Normalize checks a profile and returns it as it is saved: the host and port
// as remote.Options.Normalize leaves them, the user, alias, group and startup
// command trimmed, and the tunnels and variables one per line, dropping empty
// lines. An empty port or user stays empty, so ~/.ssh/config or the defaults
// fill it in when connecting.
func Normalize(p settings.Profile) (settings.Profile, error) {
	host, port, err := remote.Options{Host: p.Host, Port: p.Port}.Normalize()
	if err != nil {
		return settings.Profile{}, err
	}
	var tunnels []string
	for _, spec := range strings.Split(p.Forwards, "\n") {
		if spec = strings.TrimSpace(spec); spec == "" {
			continue
		}
		f, err := remote.ParseForward(spec)
		if err != nil {
			return settings.Profile{}, err
		}
		tunnels = append(tunnels, f.Spec())
	}
	var vars []string
	for _, kv := range strings.Split(p.Env, "\n") {
		if kv = strings.TrimSpace(kv); kv == "" {
			continue
		}
		if name, _, ok := strings.Cut(kv, "="); !ok || name == "" || strings.ContainsAny(name, " \t") {
			return settings.Profile{}, fmt.Errorf("%q: write variables as NAME=value", kv)
		}
		vars = append(vars, kv)
	}
	if strings.ContainsAny(p.Command, "\n\r") {
		return settings.Profile{}, errors.New("the startup command must be one line")
	}
	p.Host, p.Port = host, port
	p.User, p.Alias, p.Group = strings.TrimSpace(p.User), strings.TrimSpace(p.Alias), strings.TrimSpace(p.Group)
	p.Command = strings.TrimSpace(p.Command)
	p.Forwards, p.Env = strings.Join(tunnels, "\n"), strings.Join(vars, "\n")
	return p, nil
}

// Endpoint names a profile by user:port, leaving out the user and the
// port when they come from ~/.ssh/config. It also names the saved password.
func Endpoint(p settings.Profile) string {
	endpoint := p.Host
	if p.Port != "" {
		endpoint = net.JoinHostPort(p.Host, p.Port)
	}
	if p.User != "" {
		endpoint = p.User + "@" + endpoint
	}
	return endpoint
}

// accents are the Portuguese accents Fold drops.
var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e",
	"í", "i", "ì", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c",
)

// Fold lowercases and drops Portuguese accents, so "producao" finds "Produção".
func Fold(s string) string { return accents.Replace(strings.ToLower(s)) }

// Match keeps the profiles whose alias, user, host or port contain every
// word of the query, ignoring case and accents. Substrings suit short, structured
// names better than fuzzy matching, which would match "10.5" in most addresses.
// Profiles whose alias or host starts with the first word come first.
func Match(profiles []settings.Profile, query string) []settings.Profile {
	terms := strings.Fields(Fold(query))
	if len(terms) == 0 {
		return profiles
	}
	var matches []settings.Profile
	for _, p := range profiles {
		text := Fold(p.Alias + " " + Endpoint(p) + " " + p.Group)
		if !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) }) {
			matches = append(matches, p)
		}
	}
	prefix := func(p settings.Profile) bool {
		return strings.HasPrefix(Fold(p.Alias), terms[0]) || strings.HasPrefix(Fold(p.Host), terms[0])
	}
	slices.SortStableFunc(matches, func(a, b settings.Profile) int {
		switch {
		case prefix(a) == prefix(b):
			return 0
		case prefix(a):
			return -1
		default:
			return 1
		}
	})
	return matches
}
