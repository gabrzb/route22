package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

// exported is a saved server in the export file. Lists hold one item per
// entry, and secrets never appear: they stay in the system keychain.
type exported struct {
	Host         string   `json:"host"`
	Port         string   `json:"port,omitempty"`
	User         string   `json:"user,omitempty"`
	KeyPath      string   `json:"key_path,omitempty"`
	Alias        string   `json:"alias,omitempty"`
	Group        string   `json:"group,omitempty"`
	ForwardAgent bool     `json:"forward_agent,omitempty"`
	Command      string   `json:"startup_command,omitempty"`
	Env          []string `json:"environment,omitempty"`
	Tunnels      []string `json:"tunnels,omitempty"`
}

type exportFile struct {
	Version int        `json:"route22_profiles"`
	Servers []exported `json:"servers"`
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// exportProfiles writes the saved servers as JSON.
func exportProfiles(store *settings.Store, out io.Writer) error {
	profiles, err := store.Profiles()
	if err != nil {
		return err
	}
	file := exportFile{Version: 1, Servers: []exported{}}
	for _, p := range profiles {
		file.Servers = append(file.Servers, exported{Host: p.Host, Port: p.Port, User: p.User, KeyPath: p.KeyPath,
			Alias: p.Alias, Group: p.Group, ForwardAgent: p.ForwardAgent, Command: p.Command,
			Env: lines(p.Env), Tunnels: lines(p.Forwards)})
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(file)
}

// importProfiles saves the servers of an export file, checking each first,
// so a bad file saves nothing. A server already saved with the same host,
// port and user is updated.
func importProfiles(store *settings.Store, in io.Reader) (int, error) {
	var file exportFile
	decoder := json.NewDecoder(io.LimitReader(in, 16<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return 0, fmt.Errorf("read the export file: %w", err)
	}
	if file.Version != 1 {
		return 0, errors.New("not a Route22 export file, or one from a newer version")
	}
	profiles := make([]settings.Profile, 0, len(file.Servers))
	for i, s := range file.Servers {
		host, port, err := remote.Options{Host: s.Host, Port: s.Port}.Normalize()
		if err != nil {
			return 0, fmt.Errorf("server %d: %w", i+1, err)
		}
		var tunnels []string
		for _, spec := range s.Tunnels {
			f, err := remote.ParseForward(spec)
			if err != nil {
				return 0, fmt.Errorf("server %d: %w", i+1, err)
			}
			tunnels = append(tunnels, f.Spec())
		}
		for _, kv := range s.Env {
			if name, _, ok := strings.Cut(kv, "="); !ok || name == "" || strings.ContainsAny(name, " \t\n") {
				return 0, fmt.Errorf("server %d: %q: write variables as NAME=value", i+1, kv)
			}
		}
		if strings.ContainsAny(s.Command, "\n\r") {
			return 0, fmt.Errorf("server %d: the startup command must be one line", i+1)
		}
		profiles = append(profiles, settings.Profile{Host: host, Port: port, User: strings.TrimSpace(s.User),
			KeyPath: s.KeyPath, Alias: strings.TrimSpace(s.Alias), Group: strings.TrimSpace(s.Group),
			ForwardAgent: s.ForwardAgent, Command: s.Command, Env: strings.Join(s.Env, "\n"), Forwards: strings.Join(tunnels, "\n")})
	}
	for _, p := range profiles {
		if err := store.SaveProfile(p); err != nil {
			return 0, err
		}
	}
	return len(profiles), nil
}
