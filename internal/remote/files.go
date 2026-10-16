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
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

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
		return "", false, errors.New("prévia disponível apenas para texto UTF-8")
	}
	return string(data), truncated, nil
}

func (c *Connection) Download(remotePath, localPath string) (err error) {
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
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".ssh-client-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := errors.Join(c.Files.Read(remotePath, tmp, -1), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

func (c *Connection) Upload(localPath, remoteDir string) error {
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
	tmp := path.Join(remoteDir, ".ssh-client-upload-"+hex.EncodeToString(suffix[:]))
	dest := path.Join(remoteDir, filepath.Base(src))
	// Copy the size seen at open, even if another process appends to the source.
	if err := c.Files.WriteNew(tmp, file, info.Size()); err != nil {
		return err
	}
	if err := c.Files.Rename(tmp, dest); err != nil {
		return errors.Join(err, c.Files.Remove(tmp, false))
	}
	return nil
}

func openRegular(p string) (*os.File, os.FileInfo, error) {
	file, err := os.OpenFile(p, os.O_RDONLY|unix.O_NONBLOCK, 0)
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
		return nil, nil, errors.New("selecione um arquivo local regular")
	}
	return file, info, nil
}
