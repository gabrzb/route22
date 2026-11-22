package main

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

// parseDestination reads what to connect to on start, as ssh takes it:
// [-p port] [-l user] [-i key] [ssh://][user@]host[:port]. Options may come
// before or after the destination.
func parseDestination(args []string) (settings.Profile, error) {
	var p settings.Profile
	var dest string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-p", "-l", "-i":
			if i+1 >= len(args) {
				return p, fmt.Errorf("%s needs a value", arg)
			}
			i++
			switch arg {
			case "-p":
				p.Port = args[i]
			case "-l":
				p.User = args[i]
			case "-i":
				p.KeyPath = args[i]
			}
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return p, fmt.Errorf("unknown option %q; run route22 --help", arg)
		}
		if dest != "" {
			return p, errors.New("give a single destination; route22 does not run remote commands")
		}
		dest = arg
	}
	if dest == "" {
		return p, errors.New("give a destination such as user@host")
	}
	dest = strings.TrimPrefix(dest, "ssh://")
	if at := strings.LastIndex(dest, "@"); at >= 0 {
		if p.User == "" {
			p.User = dest[:at]
		}
		dest = dest[at+1:]
	}
	// host:port, or [IPv6]:port. A bare IPv6 address keeps its colons.
	if host, port, err := net.SplitHostPort(dest); err == nil {
		dest = host
		if p.Port == "" {
			p.Port = port
		}
	}
	host, port, err := remote.Options{Host: dest, Port: p.Port}.Normalize()
	if err != nil {
		return p, err
	}
	p.Host, p.Port = host, port
	return p, nil
}
