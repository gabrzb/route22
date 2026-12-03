package tui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"slices"
	"strings"
	"syscall"
)

// plainError puts the common network, login and file errors in a few words.
// The context route22 wrapped around them stays, such as "tunnel x closed: ",
// while the chain of the libraries below it goes.
func plainError(err error) string {
	cause := commonCause(err)
	if cause == "" {
		return err.Error()
	}
	var context []string
	for e := err; ; e = errors.Unwrap(e) {
		inner := errors.Unwrap(e)
		if inner == nil || fmt.Sprintf("%T", e) != "*fmt.wrapError" {
			break
		}
		own, ok := strings.CutSuffix(e.Error(), ": "+inner.Error())
		if !ok || strings.HasPrefix(own, "ssh: ") {
			break
		}
		context = append(context, own)
	}
	return strings.Join(append(context, cause), ": ")
}

// Windows reports socket failures with its own WSA codes, in the user's
// language, so they are matched by number next to the Unix errnos.
var (
	refused     = []syscall.Errno{syscall.ECONNREFUSED, 10061}
	timedOut    = []syscall.Errno{syscall.ETIMEDOUT, 10060}
	unreachable = []syscall.Errno{syscall.EHOSTUNREACH, syscall.ENETUNREACH, 10065, 10051}
	dropped     = []syscall.Errno{syscall.ECONNRESET, syscall.ECONNABORTED, syscall.EPIPE, 10054, 10053}
	portInUse   = []syscall.Errno{syscall.EADDRINUSE, 10048}
)

// commonCause names a well-known failure, or returns "".
func commonCause(err error) string {
	is := func(codes []syscall.Errno) bool {
		return slices.ContainsFunc(codes, func(c syscall.Errno) bool { return errors.Is(err, c) })
	}
	// SSH and SFTP servers answer in English.
	text := strings.ToLower(err.Error())
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		return "host " + dns.Name + " not found"
	case is(refused):
		return "the server refused the connection; check the host and port"
	case is(timedOut), errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "the server did not answer in time"
	case is(unreachable):
		return "the server cannot be reached from this network"
	case is(dropped):
		return "the connection was dropped"
	case is(portInUse):
		return "the local port is already in use"
	case strings.Contains(text, "unable to authenticate"):
		return "authentication failed; check the user, password or key"
	case errors.Is(err, fs.ErrPermission), strings.Contains(text, "permission denied"):
		return "permission denied"
	case errors.Is(err, fs.ErrNotExist), strings.Contains(text, "no such file"):
		return "file or folder not found"
	}
	return ""
}
