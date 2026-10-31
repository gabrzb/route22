package main

import (
	"strings"
	"testing"
)

func TestCommandLine(t *testing.T) {
	version = "v1.2.3"
	defer func() { version = "" }()
	for _, tt := range []struct {
		args    []string
		handled bool
		out     string
		err     bool
	}{
		{nil, false, "", false},
		{[]string{"--version"}, true, "Route22 v1.2.3\n", false},
		{[]string{"-v"}, true, "Route22 v1.2.3\n", false},
		{[]string{"--help"}, true, "Usage: route22", false},
		{[]string{"--bogus"}, true, "", true},
		{[]string{"--version", "extra"}, true, "", true},
	} {
		var out strings.Builder
		handled, err := command(tt.args, &out)
		if handled != tt.handled || (err != nil) != tt.err || !strings.HasPrefix(out.String(), tt.out) {
			t.Errorf("command(%q) = %v, %v, %q", tt.args, handled, err, out.String())
		}
	}
}

func TestDevelopmentBuildsNameTheirCommit(t *testing.T) {
	if v := currentVersion(); v == "" {
		t.Fatal("a build should always report a version")
	}
}
