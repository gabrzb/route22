// Package profile checks, names and searches saved servers.
package profile

import (
	"errors"
	"fmt"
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
