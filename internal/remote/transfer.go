package remote

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/gabrzb/route22/internal/localfs"
	"github.com/gabrzb/route22/internal/sftp"
)

// PartSuffix ends the name of a file still being transferred. A transfer that
// fails keeps it, and the next transfer to the same place resumes from it; one
// that is canceled removes it.
const PartSuffix = ".route22-part"

// maxTreeEntries bounds the files and folders of one folder transfer.
const maxTreeEntries = 100_000

// Download copies a remote file or folder to localPath, counting the bytes in
// progress, which may be nil. An existing file is kept unless replace is set;
// a folder merges into an existing one.
func (c *Connection) Download(remotePath, localPath string, progress *Progress, replace bool) error {
	dest, err := localfs.ExpandHome(localPath)
	if err != nil {
		return err
	}
	info, err := c.Files.Stat(remotePath)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if progress != nil && info.HasSize {
			progress.Total.Add(int64(info.Size))
		}
		return c.downloadFile(remotePath, dest, info, progress, replace)
	}
	files, dirs, total, err := c.remoteTree(remotePath)
	if err != nil {
		return err
	}
	if progress != nil {
		progress.Total.Add(total)
	}
	for _, dir := range dirs {
		local, err := localfs.JoinInside(dest, dir)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(local, 0o700); err != nil {
			return err
		}
	}
	for _, f := range files {
		local, err := localfs.JoinInside(dest, f.rel)
		if err != nil {
			return err
		}
		if err := c.downloadFile(path.Join(remotePath, f.rel), local, f.entry, progress, replace); err != nil {
			return fmt.Errorf("%s: %w", f.rel, err)
		}
	}
	return nil
}

// downloadFile copies one file through dest+PartSuffix, resuming a part left
// by a failed attempt, and keeps the remote modification time.
func (c *Connection) downloadFile(remotePath, dest string, info sftp.Entry, progress *Progress, replace bool) (err error) {
	if !replace {
		// Claim the name first so an existing file is never replaced. Renaming
		// over the claim publishes only a complete file and, unlike a hard
		// link, works on exFAT, FAT and network shares.
		claim, claimErr := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if claimErr != nil {
			return claimErr
		}
		_ = claim.Close()
		// err is the result, so any failure below removes the claim.
		defer func() {
			if err != nil {
				_ = os.Remove(dest)
			}
		}()
	}
	part := dest + PartSuffix
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	offset, err := file.Seek(0, io.SeekEnd)
	partInfo, statErr := file.Stat()
	err = errors.Join(err, statErr)
	if err == nil && (info.HasSize && offset > int64(info.Size) || !resumable(partInfo.ModTime(), info.Modified)) {
		offset, err = 0, file.Truncate(0)
		if err == nil {
			_, err = file.Seek(0, io.SeekStart)
		}
	}
	if err != nil {
		_ = file.Close()
		return err
	}
	counter{progress: progress}.add(int(offset))
	err = errors.Join(c.Files.ReadAt(remotePath, offset, counter{progress: progress, w: file}, -1), file.Close())
	if errors.Is(err, ErrCanceled) {
		_ = os.Remove(part)
	}
	if err != nil {
		return err
	}
	if replace {
		if old, err := os.Stat(dest); err == nil {
			_ = os.Chmod(part, old.Mode().Perm())
		}
	}
	if err := os.Rename(part, dest); err != nil {
		return err
	}
	if !info.Modified.IsZero() {
		_ = os.Chtimes(dest, info.Modified, info.Modified)
	}
	return nil
}

// resumable reports whether a part last written at part can belong to a source
// last changed at source, in the whole seconds SFTP has. A source changed since
// would leave a file made of two versions.
// shortcut: compares two computers' clocks, save the source's time with the part if skew causes trouble.
func resumable(part, source time.Time) bool { return !part.Before(source.Truncate(time.Second)) }

type treeFile struct {
	rel   string // slash-separated, below the folder transferred
	entry sftp.Entry
}

// remoteTree lists the files and folders below dir, folders first in the
// order to create them, with the size of all files. Links and other special
// files are left out.
func (c *Connection) remoteTree(dir string) (files []treeFile, dirs []string, total int64, err error) {
	dirs = []string{"."}
	for i := 0; i < len(dirs); i++ {
		entries, err := c.Files.ReadDir(path.Join(dir, dirs[i]))
		if err != nil {
			return nil, nil, 0, err
		}
		for _, e := range entries {
			rel := path.Join(dirs[i], e.Name)
			switch {
			case e.IsDir():
				dirs = append(dirs, rel)
			case e.IsFile():
				files = append(files, treeFile{rel, e})
				total += int64(e.Size)
			}
			if len(dirs)+len(files) > maxTreeEntries {
				return nil, nil, 0, fmt.Errorf("the folder has more than %d entries", maxTreeEntries)
			}
		}
	}
	return files, dirs, total, nil
}

// Upload copies a local file or folder into a remote folder, counting the
// bytes in progress, which may be nil. An existing file is kept unless
// replace is set; a folder merges into an existing one.
func (c *Connection) Upload(localPath, remoteDir string, progress *Progress, replace bool) error {
	src, err := localfs.ExpandHome(localPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	dest := path.Join(remoteDir, filepath.Base(src))
	if !info.IsDir() {
		return c.uploadFile(src, dest, progress, replace, true)
	}
	type file struct{ local, remote string }
	var files []file
	var total int64
	count := 0
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if count++; count > maxTreeEntries {
			return fmt.Errorf("the folder has more than %d entries", maxTreeEntries)
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := path.Join(dest, filepath.ToSlash(rel))
		switch {
		case d.IsDir():
			return c.mkdirAll(target)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			files = append(files, file{p, target})
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return err
	}
	if progress != nil {
		progress.Total.Add(total)
	}
	for _, f := range files {
		if err := c.uploadFile(f.local, f.remote, progress, replace, false); err != nil {
			return fmt.Errorf("%s: %w", f.local, err)
		}
	}
	return nil
}

// mkdirAll creates a remote folder unless it exists.
func (c *Connection) mkdirAll(dir string) error {
	if info, err := c.Files.Stat(dir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s exists and is not a folder", dir)
		}
		return nil
	}
	return c.Files.Mkdir(dir)
}

// uploadFile copies one file through a hidden part next to dest, resuming a
// part a failed attempt left, and keeps the local modification time.
// sizeIsTotal sets the progress total from the file, for a single file.
func (c *Connection) uploadFile(src, dest string, progress *Progress, replace, sizeIsTotal bool) error {
	file, info, err := localfs.OpenRegular(src)
	if err != nil {
		return err
	}
	defer file.Close()
	// Copy the size seen at open, even if another process appends to the source.
	size := info.Size()
	if progress != nil && sizeIsTotal {
		progress.Total.Add(size)
	}
	part := path.Join(path.Dir(dest), "."+path.Base(dest)+PartSuffix)
	var offset int64
	if existing, err := c.Files.Stat(part); err == nil && existing.HasSize && int64(existing.Size) <= size &&
		resumable(existing.Modified, info.ModTime()) {
		offset = int64(existing.Size)
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	counter{progress: progress}.add(int(offset))
	if err := c.Files.WriteAt(part, counter{progress: progress, r: file}, offset, size); err != nil {
		if errors.Is(err, ErrCanceled) && c.Files.Err() == nil {
			_ = c.Files.Remove(part, false)
		}
		return err
	}
	if replace {
		// The part starts private. The replacement keeps who may read or run
		// the file, but not setuid, which a write clears too.
		if old, err := c.Files.Stat(dest); err == nil && old.HasMode {
			_ = c.Files.Chmod(part, old.Mode&0o777)
		}
	}
	if err := c.publish(part, dest, replace); err != nil {
		_ = c.Files.Remove(part, false)
		return err
	}
	_ = c.Files.Chtimes(dest, info.ModTime())
	return nil
}

// backupSuffix ends the name an existing file has while a part takes its place.
const backupSuffix = ".route22-old"

// publish renames a finished part to dest. SFTP v3 renames never replace, so
// replacing uses posix-rename when the server has it, or moves dest aside
// first and back if the part cannot take its place.
func (c *Connection) publish(part, dest string, replace bool) error {
	if !replace {
		return c.Files.Rename(part, dest)
	}
	err := c.Files.PosixRename(part, dest)
	if !errors.Is(err, sftp.ErrUnsupported) {
		return err
	}
	info, err := c.Files.Stat(dest)
	if err != nil {
		return c.Files.Rename(part, dest) // nothing to replace
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a folder", dest)
	}
	backup := path.Join(path.Dir(dest), "."+path.Base(dest)+backupSuffix)
	if err := c.Files.Rename(dest, backup); err != nil {
		return err
	}
	if err := c.Files.Rename(part, dest); err != nil {
		if restoreErr := c.Files.Rename(backup, dest); restoreErr != nil {
			return fmt.Errorf("the previous file is kept at %s: %w", backup, err)
		}
		return err
	}
	_ = c.Files.Remove(backup, false)
	return nil
}

// RemoveAll deletes a remote file, or a folder with everything in it.
// Links are removed, never followed.
func (c *Connection) RemoveAll(p string, isDir bool) error {
	if !isDir {
		return c.Files.Remove(p, false)
	}
	entries, err := c.Files.ReadDir(p)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := c.RemoveAll(path.Join(p, e.Name), e.IsDir()); err != nil {
			return err
		}
	}
	return c.Files.Remove(p, true)
}

// CountTree counts everything below a remote folder, links included, up to
// maxTreeEntries, to say what deleting it removes.
func (c *Connection) CountTree(dir string) (int, error) {
	count := 0
	for dirs := []string{dir}; len(dirs) > 0; dirs = dirs[1:] {
		entries, err := c.Files.ReadDir(dirs[0])
		if err != nil {
			return 0, err
		}
		if count += len(entries); count > maxTreeEntries {
			return 0, fmt.Errorf("the folder has more than %d entries", maxTreeEntries)
		}
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, path.Join(dirs[0], e.Name))
			}
		}
	}
	return count, nil
}
