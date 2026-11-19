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
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"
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

const PreviewLimit = 64 << 10

func (c *Connection) Preview(p string) (string, bool, error) {
	var out bytes.Buffer
	if err := c.Files.Read(p, &out, PreviewLimit+1); err != nil {
		return "", false, err
	}
	return decodePreview(out.Bytes())
}

func PreviewLocal(p string) (string, bool, error) {
	file, _, err := openRegular(p)
	if err != nil {
		return "", false, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, PreviewLimit+1))
	if err != nil {
		return "", false, err
	}
	return decodePreview(data)
}

func decodePreview(data []byte) (string, bool, error) {
	truncated := len(data) > PreviewLimit
	if truncated {
		data = data[:PreviewLimit]
		// A preview may end in the middle of a UTF-8 sequence.
		for i := len(data) - 1; i >= max(0, len(data)-utf8.UTFMax); i-- {
			if utf8.RuneStart(data[i]) {
				if !utf8.FullRune(data[i:]) {
					data = data[:i]
				}
				break
			}
		}
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", false, errors.New("preview is only available for UTF-8 text")
	}
	return string(data), truncated, nil
}

// Download copies a remote file to a new local path, counting the bytes in
// progress, which may be nil.
func (c *Connection) Download(remotePath, localPath string, progress *Progress) (err error) {
	dest, err := ExpandHome(localPath)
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
	src, err := ExpandHome(localPath)
	if err != nil {
		return err
	}
	file, info, err := openRegular(src)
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

func openRegular(p string) (*os.File, os.FileInfo, error) {
	file, err := os.OpenFile(p, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, errors.New("select a regular local file")
	}
	return file, info, nil
}

// ReadLocalDir lists a local folder, folders first, up to 20,000 entries.
func ReadLocalDir(dir string) ([]os.DirEntry, error) {
	f, err := os.OpenFile(dir, os.O_RDONLY|dirFlags, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	const maxEntries = 20_000
	entries, err := f.ReadDir(maxEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > maxEntries {
		return nil, errors.New("listing has more than 20,000 entries")
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name(), b.Name())
	})
	return entries, nil
}
