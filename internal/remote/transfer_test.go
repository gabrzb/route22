package remote

import (
	"bytes"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readRemote(t *testing.T, c *Connection, p string) string {
	t.Helper()
	var out bytes.Buffer
	if err := c.Files.Read(p, &out, -1); err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return out.String()
}

func writeLocal(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestFolderTransfersResumeAndReplace checks the server only through SFTP, so
// it also runs against sftp-servers whose paths differ from local ones.
func TestFolderTransfersResumeAndReplace(t *testing.T) {
	c := openSSHFiles(t, t.TempDir())
	home, err := c.Files.RealPath(".")
	if err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	src := filepath.Join(local, "src")
	writeLocal(t, filepath.Join(src, "a.txt"), "first file")
	writeLocal(t, filepath.Join(src, "sub", "b.txt"), "second")

	// A folder uploads with everything in it, and a second upload keeps what is there.
	var sent Progress
	if err := c.Upload(src, home, &sent, false); err != nil {
		t.Fatal(err)
	}
	if got := readRemote(t, c, path.Join(home, "src", "sub", "b.txt")); got != "second" {
		t.Fatalf("b.txt = %q", got)
	}
	if sent.Total.Load() != 16 || sent.Done.Load() != 16 {
		t.Fatalf("progress = %d of %d", sent.Done.Load(), sent.Total.Load())
	}
	if err := c.Upload(src, home, nil, false); err == nil {
		t.Fatal("an upload should not replace existing files unless asked")
	}
	writeLocal(t, filepath.Join(src, "a.txt"), "replaced")
	if err := c.Upload(src, home, nil, true); err != nil {
		t.Fatal(err)
	}
	if got := readRemote(t, c, path.Join(home, "src", "a.txt")); got != "replaced" {
		t.Fatalf("replaced a.txt = %q", got)
	}
	if n, err := c.CountTree(path.Join(home, "src")); err != nil || n != 3 {
		t.Fatalf("CountTree = %d, %v", n, err)
	}

	// A folder downloads whole, and files keep their modification time.
	copyDir := filepath.Join(local, "copy")
	if err := c.Download(path.Join(home, "src"), copyDir, nil, false); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(copyDir, "sub", "b.txt"))
	if err != nil || string(got) != "second" {
		t.Fatalf("downloaded b.txt = %q, %v", got, err)
	}
	remoteInfo, _ := c.Files.Stat(path.Join(home, "src", "a.txt"))
	localInfo, err := os.Stat(filepath.Join(copyDir, "a.txt"))
	if err != nil || localInfo.ModTime().Unix() != remoteInfo.Modified.Unix() {
		t.Fatalf("modification time = %v, want %v", localInfo.ModTime(), remoteInfo.Modified)
	}

	// A part left by a failed download resumes where it stopped.
	big := strings.Repeat("0123456789", 10_000)
	if err := c.Files.WriteNew(path.Join(home, "big.txt"), strings.NewReader(big), int64(len(big))); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(local, "big.txt")
	writeLocal(t, dest+PartSuffix, big[:40_000])
	var received Progress
	if err := c.Download(path.Join(home, "big.txt"), dest, &received, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); string(got) != big || received.Done.Load() != int64(len(big)) {
		t.Fatalf("resumed download has %d bytes, progress %d", len(got), received.Done.Load())
	}
	if _, err := os.Stat(dest + PartSuffix); !os.IsNotExist(err) {
		t.Fatal("the part should be gone once the download completes")
	}

	// A part left by a failed upload resumes too.
	writeLocal(t, filepath.Join(local, "up.txt"), big)
	part := path.Join(home, ".up.txt"+PartSuffix)
	if err := c.Files.WriteNew(part, strings.NewReader(big[:55_000]), 55_000); err != nil {
		t.Fatal(err)
	}
	var resumed Progress
	if err := c.Upload(filepath.Join(local, "up.txt"), home, &resumed, false); err != nil {
		t.Fatal(err)
	}
	if got := readRemote(t, c, path.Join(home, "up.txt")); got != big {
		t.Fatalf("resumed upload has %d bytes", len(got))
	}
	if _, err := c.Files.Stat(part); err == nil {
		t.Fatal("the remote part should be gone once the upload completes")
	}

	// A download that fails, here because it is canceled, leaves no file behind.
	var stop Progress
	stop.Cancel()
	canceled := filepath.Join(local, "canceled.txt")
	if err := c.Download(path.Join(home, "big.txt"), canceled, &stop, false); !errors.Is(err, ErrCanceled) {
		t.Fatalf("canceled download = %v", err)
	}
	for _, p := range []string{canceled, canceled + PartSuffix} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Fatalf("a canceled download left %s behind", p)
		}
	}

	if err := c.Files.Chtimes(path.Join(home, "up.txt"), time.Unix(1_000_000_000, 0)); err != nil {
		t.Fatal(err)
	}
	if info, _ := c.Files.Stat(path.Join(home, "up.txt")); info.Modified.Unix() != 1_000_000_000 {
		t.Fatalf("Chtimes = %v", info.Modified)
	}
	if err := c.RemoveAll(path.Join(home, "src"), true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Files.Stat(path.Join(home, "src")); err == nil {
		t.Fatal("RemoveAll should delete the folder and its contents")
	}
}

func TestCountTreeCountsLinks(t *testing.T) {
	dir := t.TempDir()
	c := openSSHFiles(t, dir)
	home, err := c.Files.RealPath(".")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "links", "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(dir, "links", "sub", "link")); err != nil {
		t.Skip("symbolic links are unavailable:", err)
	}
	if n, err := c.CountTree(path.Join(home, "links")); err != nil || n != 2 {
		t.Fatalf("CountTree = %d, %v", n, err)
	}
}
