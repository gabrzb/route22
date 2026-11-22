package main

import (
	"io"
	"strings"
	"testing"

	"github.com/gabrzb/route22/internal/settings"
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
		handled, _, err := command(tt.args, &out)
		if handled != tt.handled || (err != nil) != tt.err || !strings.HasPrefix(out.String(), tt.out) {
			t.Errorf("command(%q) = %v, %v, %q", tt.args, handled, err, out.String())
		}
	}
}

func TestDestinations(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want settings.Profile
	}{
		{[]string{"deploy@example.com"}, settings.Profile{Host: "example.com", User: "deploy"}},
		{[]string{"ssh://deploy@example.com:2222"}, settings.Profile{Host: "example.com", Port: "2222", User: "deploy"}},
		{[]string{"-p", "22", "-l", "root", "-i", "~/.ssh/k", "web"}, settings.Profile{Host: "web", Port: "22", User: "root", KeyPath: "~/.ssh/k"}},
		{[]string{"web", "-p", "2200"}, settings.Profile{Host: "web", Port: "2200"}},
		{[]string{"[2001:db8::1]:2222"}, settings.Profile{Host: "2001:db8::1", Port: "2222"}},
		{[]string{"2001:db8::1"}, settings.Profile{Host: "2001:db8::1"}},
		{[]string{"-l", "typed", "other@host"}, settings.Profile{Host: "host", User: "typed"}},
	} {
		handled, dest, err := command(tt.args, io.Discard)
		if handled || err != nil || dest == nil || *dest != tt.want {
			t.Errorf("command(%q) = %v, %+v, %v; want %+v", tt.args, handled, dest, err, tt.want)
		}
	}
	for _, args := range [][]string{{"-p"}, {"host", "uptime"}, {"bad host"}, {"host", "-p", "0"}} {
		if handled, _, err := command(args, io.Discard); !handled || err == nil {
			t.Errorf("command(%q) should fail", args)
		}
	}
}

func TestDevelopmentBuildsNameTheirCommit(t *testing.T) {
	if v := currentVersion(); v == "" {
		t.Fatal("a build should always report a version")
	}
}
