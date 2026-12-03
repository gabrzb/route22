package tui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestPlainErrorSimplifiesCommonCausesAndKeepsContext(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	cases := []struct {
		err  error
		want string
	}{
		{refused, "the server refused the connection; check the host and port"},
		{fmt.Errorf("tunnel 8080:db:5432 closed: %w", refused), "tunnel 8080:db:5432 closed: the server refused the connection; check the host and port"},
		{&net.DNSError{Err: "no such host", Name: "nowhere.invalid", IsNotFound: true}, "host nowhere.invalid not found"},
		{fmt.Errorf("connection closed: %w", context.DeadlineExceeded), "connection closed: the server did not answer in time"},
		{fmt.Errorf("ssh: handshake failed: %w", errors.New("ssh: unable to authenticate, attempted methods [none publickey], no supported methods remain")), "authentication failed; check the user, password or key"},
		{fmt.Errorf("the editor failed: %w", &os.PathError{Op: "open", Path: "/x", Err: syscall.ENOENT}), "the editor failed: file or folder not found"},
		{errors.New("SFTP 3: Permission denied"), "permission denied"},
		{&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", syscall.Errno(10054))}, "the connection was dropped"},
		{errors.New("something new"), "something new"},
	}
	for _, c := range cases {
		if got := plainError(c.err); got != c.want {
			t.Errorf("plainError(%q) = %q, want %q", c.err, got, c.want)
		}
	}
}
