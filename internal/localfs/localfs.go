// Package localfs reads the local files the app shows or sends: folder
// listings, text previews and files opened only when they are regular. It
// also names the local editor that opens them.
package localfs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// PreviewLimit is the most bytes of a file a preview shows.
const PreviewLimit = 64 << 10

// Preview reads the start of a local text file, as DecodePreview describes.
func Preview(p string) (string, bool, error) {
	file, _, err := OpenRegular(p)
	if err != nil {
		return "", false, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, PreviewLimit+1))
	if err != nil {
		return "", false, err
	}
	return DecodePreview(data)
}

// DecodePreview returns the data as text, cut to PreviewLimit on a whole
// character, and whether it was cut. Data that is not UTF-8 text is refused.
func DecodePreview(data []byte) (string, bool, error) {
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

// OpenRegular opens a file for reading only if it is a regular file, so a
// FIFO, device or folder given as a path is refused instead of blocking.
func OpenRegular(p string) (*os.File, os.FileInfo, error) {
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

// ReadDir lists a local folder, folders first, up to 20,000 entries.
func ReadDir(dir string) ([]os.DirEntry, error) {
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

// JoinInside joins a slash-separated name sent by a server to dir, refusing
// one that would leave it. A backslash or a drive letter is part of a name on
// Unix servers, but a path on Windows.
func JoinInside(dir, name string) (string, error) {
	local := filepath.FromSlash(name)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("the name %q cannot be saved on this computer", name)
	}
	return filepath.Join(dir, local), nil
}

// ExpandHome replaces a leading ~ with the user's home folder.
func ExpandHome(p string) (string, error) {
	if !strings.HasPrefix(p, "~") {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return ExpandTilde(p, home), nil
}

// ExpandTilde replaces a leading ~, alone or before a slash, with home. Other
// paths, such as ~user, stay as they are.
func ExpandTilde(p, home string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[1:])
	}
	return p
}
