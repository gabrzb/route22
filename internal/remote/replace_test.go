package remote

import (
	"bytes"
	"errors"
	"io"
	"path"
	"path/filepath"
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
