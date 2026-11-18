package remote

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestCounterAddsWhatPassesThrough(t *testing.T) {
	var p Progress
	var out bytes.Buffer
	if _, err := io.Copy(counter{progress: &p, w: &out}, counter{progress: &p, r: strings.NewReader("hello")}); err != nil {
		t.Fatal(err)
	}
	// Both ends count, so the five bytes add up twice.
	if p.Done.Load() != 10 || out.String() != "hello" {
		t.Fatalf("done = %d, out = %q", p.Done.Load(), out.String())
	}
	if _, err := (counter{w: io.Discard}).Write([]byte("no progress")); err != nil {
		t.Fatal("a counter without progress should still write")
	}
}

func TestCanceledCounterStopsTheCopy(t *testing.T) {
	var p Progress
	p.Cancel()
	if _, err := (counter{progress: &p, r: strings.NewReader("x")}).Read(make([]byte, 1)); !errors.Is(err, ErrCanceled) {
		t.Fatalf("read after cancel = %v", err)
	}
	if _, err := (counter{progress: &p, w: io.Discard}).Write([]byte("x")); !errors.Is(err, ErrCanceled) {
		t.Fatalf("write after cancel = %v", err)
	}
}
