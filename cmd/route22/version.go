package main

import (
	"fmt"
	"io"
	"runtime/debug"

	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui"
)

// version is set by release builds with -ldflags "-X main.version=v1.2.3".
var version = ""

// currentVersion is the release version, the module version for go install,
// or the commit a development build came from.
func currentVersion() string {
	if version != "" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	revision, modified := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if revision == "" {
		return "dev"
	}
	revision = revision[:min(12, len(revision))]
	if modified {
		revision += "-dirty"
	}
	return "dev-" + revision
}

const usage = `Usage: route22 [--version | --help]
       route22 [-p port] [-l user] [-i key] [ssh://][user@]host[:port]
       route22 <saved alias>
       route22 export > servers.json
       route22 import servers.json

A terminal SSH and SFTP client. Run it without arguments to open it, or
with a destination to open it and connect: a saved session with the same
alias or destination is reused, and a new one is saved otherwise.

export writes the saved servers as JSON, and import saves them from such a
file (- reads the standard input). Passwords never leave the keychain.
`

// command handles the command line. handled is true when it printed something
// and the app should not open; otherwise dest, when set, is where to connect.
func command(args []string, out io.Writer) (handled bool, dest *settings.Profile, err error) {
	switch {
	case len(args) == 0:
		return false, nil, nil
	case len(args) == 1 && (args[0] == "--version" || args[0] == "-v"):
		fmt.Fprintln(out, tui.AppName, currentVersion())
		return true, nil, nil
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		fmt.Fprint(out, usage)
		return true, nil, nil
	default:
		p, err := parseDestination(args)
		if err != nil {
			return true, nil, err
		}
		return false, &p, nil
	}
}
