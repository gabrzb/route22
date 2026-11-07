package main

import (
	"fmt"
	"io"
	"runtime/debug"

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

A terminal SSH and SFTP client. Run it without arguments to open it.
`

// command handles the command line. handled is true when it printed something
// and the app should not open.
func command(args []string, out io.Writer) (handled bool, err error) {
	switch {
	case len(args) == 0:
		return false, nil
	case len(args) == 1 && (args[0] == "--version" || args[0] == "-v"):
		fmt.Fprintln(out, tui.AppName, currentVersion())
		return true, nil
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		fmt.Fprint(out, usage)
		return true, nil
	default:
		return true, fmt.Errorf("unknown argument %q; run route22 --help", args[0])
	}
}
