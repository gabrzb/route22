package remote

import (
	"context"
	"strings"
	"testing"
)

func TestFailedProxyCommandSaysWhy(t *testing.T) {
	conn, err := dialCommand(context.Background(), "echo first>&2&& echo no route to bastion>&2", "h.test:22")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Read(make([]byte, 8)); err == nil || err.Error() != "ProxyCommand: no route to bastion" {
		t.Fatalf("err = %v", err)
	}
}

func TestStderrTailIsBounded(t *testing.T) {
	var s stderrTail
	for range 100 {
		_, _ = s.Write([]byte(strings.Repeat("x", 100) + "\n"))
	}
	_, _ = s.Write([]byte("last\n\n"))
	if len(s.data) > maxStderr || s.lastLine() != "last" {
		t.Fatalf("kept %d bytes, last line %q", len(s.data), s.lastLine())
	}
}
