package remote

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gabrzb/route22/internal/sftp"

	"github.com/gabrzb/route22/internal/localfs"
)

func openSSHFiles(t *testing.T, dir string) *Connection {
	t.Helper()
	return openSSHFilesThrough(t, dir, func(r io.Reader) io.Reader { return r })
}

// openSSHFilesThrough reads the server's replies through wrap.
func openSSHFilesThrough(t *testing.T, dir string, wrap func(io.Reader) io.Reader) *Connection {
	t.Helper()
	binary, err := exec.LookPath("sftp-server")
	if err != nil {
		for _, p := range []string{"/usr/libexec/sftp-server", "/usr/lib/openssh/sftp-server", "/usr/libexec/openssh/sftp-server"} {
			if _, err := os.Stat(p); err == nil {
				binary = p
				break
			}
		}
	}
	if binary == "" {
		t.Skip("OpenSSH sftp-server is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = dir
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait()
	})
	files, err := sftp.New(in, wrap(out), in)
	if err != nil {
		t.Fatal(err)
	}
	return &Connection{Files: files}
}

func TestSFTPFileWorkflow(t *testing.T) {
	if runtime.GOOS == "windows" {
		// The Win32-OpenSSH sftp-server names paths like /D:/dir and keeps no
		// Unix permissions, while this test checks remote paths against the
		// local file system and expects modes such as 0600.
		t.Skip("the test assumes a Unix sftp-server")
	}
	root := t.TempDir()
	c := openSSHFiles(t, root)
	home, err := c.Files.RealPath(".")
	if err != nil {
		t.Fatal(err)
	}
	remoteDir := filepath.Join(home, "projeto")
	if err := c.Files.Mkdir(remoteDir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(remoteDir)
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := c.Files.ReadDir(home)
	if err != nil || len(dirs) != 1 || !dirs[0].IsDir() || !dirs[0].HasSize || !dirs[0].HasMode ||
		dirs[0].Size != uint64(info.Size()) || dirs[0].Mode&0777 != uint32(info.Mode().Perm()) {
		t.Fatalf("directory metadata should be included in the listing: %+v, error=%v", dirs, err)
	}

	local := t.TempDir()
	name := "café notes [a]*.txt"
	src := filepath.Join(local, name)
	content := strings.Repeat("Café\n", 14_000)
	if err := os.WriteFile(src, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	var sent Progress
	if err := c.Upload(src, remoteDir, &sent, false); err != nil {
		t.Fatal(err)
	}
	if sent.Done.Load() != int64(len(content)) || sent.Total.Load() != int64(len(content)) {
		t.Fatalf("upload progress = %d of %d, want %d", sent.Done.Load(), sent.Total.Load(), len(content))
	}
	if err := c.Upload(src, remoteDir, nil, false); err == nil {
		t.Fatal("upload replaced an existing destination")
	}
	entries, err := c.Files.ReadDir(remoteDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != name || !entries[0].IsFile() ||
		!entries[0].HasSize || entries[0].Size != uint64(len(content)) || !entries[0].HasMode || entries[0].Mode&0777 != 0600 {
		t.Fatalf("unexpected remote listing: %+v", entries)
	}
	if modified := entries[0].Modified; time.Since(modified) > time.Minute || time.Until(modified) > time.Minute {
		t.Fatalf("listing should carry the modification time, got %v", modified)
	}

	remotePath := filepath.Join(remoteDir, "renomeado.txt")
	if err := c.Files.Rename(filepath.Join(remoteDir, name), remotePath); err != nil {
		t.Fatal(err)
	}
	preview, truncated, err := c.Preview(remotePath)
	if err != nil || !truncated || len(preview) > localfs.PreviewLimit || !strings.HasPrefix(content, preview) {
		t.Fatalf("unexpected preview: %d bytes, truncated=%v, error=%v", len(preview), truncated, err)
	}
	dest := filepath.Join(local, "download.txt")
	var received Progress
	if err := c.Download(remotePath, dest, &received, false); err != nil {
		t.Fatal(err)
	}
	if received.Done.Load() != int64(len(content)) {
		t.Fatalf("download progress = %d, want %d", received.Done.Load(), len(content))
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, []byte(content)) {
		t.Fatalf("unexpected downloaded data: %d bytes, error=%v", len(got), err)
	}
	original := []byte("existing local file")
	if err := os.WriteFile(dest, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.Download(remotePath, dest, nil, false); err == nil {
		t.Fatal("download replaced an existing destination")
	}
	got, err = os.ReadFile(dest)
	if err != nil || !slices.Equal(got, original) {
		t.Fatalf("existing file changed: %q, error=%v", got, err)
	}
	missing := filepath.Join(local, "ausente.txt")
	if err := c.Download(filepath.Join(remoteDir, "inexistente"), missing, nil, false); err == nil {
		t.Fatal("downloading a missing remote file succeeded")
	}
	if _, err := os.Lstat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a failed download left its destination behind: %v", err)
	}

	// A canceled transfer leaves nothing behind on either side.
	var stop Progress
	stop.Cancel()
	canceled := filepath.Join(local, "cancelado.txt")
	if err := c.Download(remotePath, canceled, &stop, false); !errors.Is(err, ErrCanceled) {
		t.Fatalf("canceled download = %v", err)
	}
	if _, err := os.Lstat(canceled); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a canceled download left its destination behind: %v", err)
	}
	if err := c.Upload(src, remoteDir, &stop, false); !errors.Is(err, ErrCanceled) {
		t.Fatalf("canceled upload = %v", err)
	}
	if entries, err := c.Files.ReadDir(remoteDir); err != nil || len(entries) != 1 || entries[0].Name != "renomeado.txt" {
		t.Fatalf("a canceled upload left files behind: %+v, %v", entries, err)
	}

	if err := c.Files.Remove(remoteDir, true); err == nil {
		t.Fatal("nonempty directory was removed")
	}
	if err := c.Files.Remove(remotePath, false); err != nil {
		t.Fatal(err)
	}
	if err := c.Files.Remove(remoteDir, true); err != nil {
		t.Fatal(err)
	}
}
