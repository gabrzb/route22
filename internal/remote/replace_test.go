package remote

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gabrzb/route22/internal/sftp"
)

// withoutPosixRename hides the extension from the server's announcement.
type withoutPosixRename struct{ io.Reader }

func (r withoutPosixRename) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	copy(p, bytes.ReplaceAll(p[:n], []byte("posix-rename@"), []byte("other-rename@")))
	return n, err
}

func TestReplacingWithoutPosixRenameNeverLosesTheFile(t *testing.T) {
	c := openSSHFilesThrough(t, t.TempDir(), func(r io.Reader) io.Reader { return withoutPosixRename{r} })
	home, err := c.Files.RealPath(".")
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "a.txt")
	for _, content := range []string{"old", "new"} {
		writeLocal(t, src, content)
		if err := c.Upload(src, home, nil, true); err != nil {
			t.Fatal(err)
		}
	}
	dest := path.Join(home, "a.txt")
	if err := c.Files.PosixRename(dest, dest); !errors.Is(err, sftp.ErrUnsupported) {
		t.Fatalf("the test needs a server without posix-rename: %v", err)
	}
	if err := c.publish(path.Join(home, "missing"), dest, true); err == nil {
		t.Fatal("a part that is gone cannot be published")
	}
	if got := readRemote(t, c, dest); got != "new" {
		t.Fatalf("a failed replacement left %q", got)
	}
	if entries, err := c.Files.ReadDir(home); err != nil || len(entries) != 1 {
		t.Fatalf("leftovers: %+v, %v", entries, err)
	}
}

func TestReplacingKeepsPermissions(t *testing.T) {
	c := openSSHFiles(t, t.TempDir())
	home, err := c.Files.RealPath(".")
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "run.sh")
	writeLocal(t, src, "old")
	if err := c.Upload(src, home, nil, false); err != nil {
		t.Fatal(err)
	}
	dest := path.Join(home, "run.sh")
	if err := c.Files.Chmod(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := c.Upload(src, home, nil, true); err != nil {
		t.Fatal(err)
	}
	if info, err := c.Files.Stat(dest); err != nil || info.Mode&0o777 != 0o755 {
		t.Fatalf("uploaded mode = %o, %v", info.Mode, err)
	}
	if runtime.GOOS == "windows" {
		return // it has no permission bits
	}
	if err := os.Chmod(src, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := c.Download(dest, src, nil, true); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(src); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("downloaded mode = %v, %v", info.Mode(), err)
	}
}
