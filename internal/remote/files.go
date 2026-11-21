package remote

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sync/atomic"

	"github.com/gabrzb/route22/internal/localfs"
)

// ErrCanceled is the error of a transfer stopped with Progress.Cancel.
var ErrCanceled = errors.New("transfer canceled")

// Progress counts the bytes of a transfer while it runs, so the interface can
// read it from another goroutine. Total is 0 while the size is unknown.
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

// Download copies a remote file to a new local path, counting the bytes in
// progress, which may be nil.
func (c *Connection) Download(remotePath, localPath string, progress *Progress) (err error) {
	dest, err := localfs.ExpandHome(localPath)
	if err != nil {
		return err
	}
	// Claim the name first so an existing path is never replaced. Renaming over
	// the claim publishes only a complete file and, unlike a hard link, works
	// on exFAT, FAT and network shares.
	claim, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_ = claim.Close()
	defer func() {
		if err != nil {
			_ = os.Remove(dest)
		}
	}()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".route22-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := errors.Join(c.Files.Read(remotePath, counter{progress: progress, w: tmp}, -1), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

// Upload copies a local file into a remote folder, counting the bytes in
// progress, which may be nil and learns the file's size once it is open.
func (c *Connection) Upload(localPath, remoteDir string, progress *Progress) error {
	src, err := localfs.ExpandHome(localPath)
	if err != nil {
		return err
	}
	file, info, err := localfs.OpenRegular(src)
	if err != nil {
		return err
	}
	defer file.Close()
	var suffix [16]byte
	rand.Read(suffix[:])
	tmp := path.Join(remoteDir, ".route22-upload-"+hex.EncodeToString(suffix[:]))
	dest := path.Join(remoteDir, filepath.Base(src))
	// Copy the size seen at open, even if another process appends to the source.
	if progress != nil {
		progress.Total.Store(info.Size())
	}
	if err := c.Files.WriteNew(tmp, counter{progress: progress, r: file}, info.Size()); err != nil {
		return err
	}
	if err := c.Files.Rename(tmp, dest); err != nil {
		return errors.Join(err, c.Files.Remove(tmp, false))
	}
	return nil
}
