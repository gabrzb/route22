package sftp

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestStalledServerClosesOnlyTheChannel(t *testing.T) {
	replies, _ := io.Pipe()
	c := &Client{out: io.Discard, in: replies, closer: replies, timeout: 20 * time.Millisecond}
	if _, err := c.RealPath("."); err == nil || !strings.Contains(err.Error(), "não respondeu") {
		t.Fatalf("a missing reply should time out, got %v", err)
	}
	if c.Err() == nil {
		t.Fatal("a timed out client should stay closed")
	}
	if _, err := c.RealPath("."); err != c.Err() {
		t.Fatalf("later requests should fail with the original error, got %v", err)
	}
}
