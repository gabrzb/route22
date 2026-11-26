package remote

import (
	"bytes"
	"errors"
	"io"
	"sync/atomic"

	"github.com/gabrzb/route22/internal/localfs"
)

// ErrCanceled is the error of a transfer stopped with Progress.Cancel.
var ErrCanceled = errors.New("transfer canceled")

// Progress counts the bytes of a transfer while it runs, so the interface can
// read it from another goroutine. Total is 0 while the size is unknown;
// transfers add to it as they learn their sizes, so several can share one.
type Progress struct {
	Done, Total atomic.Int64
	canceled    atomic.Bool
}

// Cancel stops the transfer before its next block, which then fails with
// ErrCanceled and leaves nothing behind: a download removes its partial
// file and an upload its temporary remote one.
func (p *Progress) Cancel() { p.canceled.Store(true) }

// Canceled reports whether Cancel was called.
func (p *Progress) Canceled() bool { return p.canceled.Load() }

// counter adds the bytes that pass through it to a Progress, which may be nil.
type counter struct {
	progress *Progress
	r        io.Reader
	w        io.Writer
}

func (c counter) Read(p []byte) (int, error) {
	if c.canceled() {
		return 0, ErrCanceled
	}
	n, err := c.r.Read(p)
	c.add(n)
	return n, err
}

func (c counter) Write(p []byte) (int, error) {
	if c.canceled() {
		return 0, ErrCanceled
	}
	n, err := c.w.Write(p)
	c.add(n)
	return n, err
}

func (c counter) canceled() bool { return c.progress != nil && c.progress.Canceled() }

func (c counter) add(n int) {
	if c.progress != nil {
		c.progress.Done.Add(int64(n))
	}
}

func (c *Connection) Preview(p string) (string, bool, error) {
	var out bytes.Buffer
	if err := c.Files.Read(p, &out, localfs.PreviewLimit+1); err != nil {
		return "", false, err
	}
	return localfs.DecodePreview(out.Bytes())
}
