package localfs

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandTilde(t *testing.T) {
	home := filepath.Join("home", "me")
	for in, want := range map[string]string{
		"~":           home,
		"~/.ssh/key":  filepath.Join(home, ".ssh", "key"),
		"~user/key":   "~user/key",
		"/etc/hosts":  "/etc/hosts",
		"relative/~/": "relative/~/",
	} {
		if got := ExpandTilde(in, home); got != want {
			t.Errorf("ExpandTilde(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDecodePreviewCutsOnAWholeCharacter(t *testing.T) {
	// "é" takes two bytes, so the limit falls inside the last one.
	data := strings.Repeat("a", PreviewLimit-1) + "é"
	text, truncated, err := DecodePreview([]byte(data))
	if err != nil || !truncated || text != data[:PreviewLimit-1] {
		t.Fatalf("got %d bytes, truncated=%v, err=%v", len(text), truncated, err)
	}
	if _, _, err := DecodePreview([]byte("binary\x00")); err == nil {
		t.Fatal("data with NUL bytes should not preview")
	}
}

func TestOpenRegularRefusesFolders(t *testing.T) {
	if f, _, err := OpenRegular(t.TempDir()); err == nil {
		f.Close()
		t.Fatal("a folder should be refused")
	}
	if entries, err := ReadDir(t.TempDir()); err != nil || len(entries) != 0 {
		t.Fatalf("ReadDir = %v, %v", entries, err)
	}
}
