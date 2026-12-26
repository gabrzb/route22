package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func hostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestKnownHostsCanBeListedForgottenAndReplaced(t *testing.T) {
	home := t.TempDir()
	previous := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = previous })
	file := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	old, other := hostKey(t), hostKey(t)
	content := "# my servers\n" + knownhosts.Line([]string{"web.test"}, old) + "\n" +
		knownhosts.Line([]string{"[db.test]:2222"}, other) + "\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := KnownHosts()
	if err != nil || len(entries) != 2 || entries[0].Hosts != "web.test" || entries[1].Line != 3 {
		t.Fatalf("KnownHosts = %+v, %v", entries, err)
	}
	if entries[0].Fingerprint != ssh.FingerprintSHA256(old) {
		t.Fatal("entries should show their fingerprint")
	}

	// A server whose key changed gets an error that can replace it.
	verify, err := verifyHostKeys(file)
	if err != nil {
		t.Fatal(err)
	}
	fresh := hostKey(t)
	err = verify("web.test:22", &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}, fresh)
	var changed *ChangedHostError
	if !errors.As(err, &changed) || len(changed.Saved()) != 1 || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("a changed key should be reported as such: %v", err)
	}
	if err := ReplaceHostKey(changed); err != nil {
		t.Fatal(err)
	}
	if verify, _ = verifyHostKeys(file); verify("web.test:22", &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}, fresh) != nil {
		t.Fatal("the new key should be trusted after replacing it")
	}
	if verify("web.test:22", &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}, old) == nil {
		t.Fatal("the old key should be gone")
	}

	entries, _ = KnownHosts()
	db := entries[0]
	if db.Hosts != "[db.test]:2222" {
		t.Fatalf("entries = %+v", entries)
	}
	stale := db
	stale.Text += " changed"
	if err := ForgetKnownHosts(stale); err == nil {
		t.Fatal("a line that changed since it was listed must not be removed")
	}
	if err := ForgetKnownHosts(db); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(data), "# my servers\n") || strings.Contains(string(data), "db.test") {
		t.Fatalf("known_hosts = %q", data)
	}
}

func TestForgettingAKeyKeepsALinkedKnownHosts(t *testing.T) {
	dir := t.TempDir()
	file, link := filepath.Join(dir, "dotfiles"), filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(file, []byte("first\nsecond\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Skip("symbolic links are unavailable:", err)
	}
	if err := removeLines(link, []KnownHost{{Line: 1, Text: "first"}}); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(link); err != nil || target != file {
		t.Fatalf("known_hosts should stay a link: %q, %v", target, err)
	}
	if data, _ := os.ReadFile(file); string(data) != "second\n" {
		t.Fatalf("the linked file = %q", data)
	}
}

func TestReplacingAKeyKeepsTheOtherHosts(t *testing.T) {
	old, ca := hostKey(t), hostKey(t)
	key := func(k ssh.PublicKey) string { return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) }
	for name, test := range map[string]struct{ host, saved, kept string }{
		"several names": {"web1.test:22", "web1.test,web2.test " + key(old) + " note", "web2.test " + key(old) + " note"},
		"port":          {"web1.test:2222", "[web1.test]:2222,web1.test " + key(old), "web1.test " + key(old)},
		"wildcard":      {"web1.test:22", "*.test " + key(old), "*.test,!web1.test " + key(old)},
		"IPv6 wildcard": {"[::1]:22", "* " + key(old), "*,!::1 " + key(old)},
		"hashed":        {"web1.test:22", knownhosts.HashHostname("web1.test") + " " + key(old), ""},
		"only name":     {"web1.test:22", "web1.test,!web2.test " + key(old), ""},
		// The entry without a port belongs to the server on port 22.
		"entry of port 22": {"web1.test:2222", "web1.test " + key(old), "web1.test " + key(old)},
		"authority":        {"web1.test:22", "@cert-authority *.test " + key(ca), "@cert-authority *.test " + key(ca)},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			previous := userHome
			userHome = func() (string, error) { return home, nil }
			t.Cleanup(func() { userHome = previous })
			file := filepath.Join(home, ".ssh", "known_hosts")
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("# mine\n"+test.saved), 0o600); err != nil {
				t.Fatal(err)
			}
			check := func(k ssh.PublicKey) error {
				verify, err := verifyHostKeys(file)
				if err != nil {
					t.Fatal(err)
				}
				return verify(test.host, &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}, k)
			}
			fresh := hostKey(t)
			var changed *ChangedHostError
			if err := check(fresh); !errors.As(err, &changed) {
				t.Fatalf("err = %v, want a changed key", err)
			}
			if err := ReplaceHostKey(changed); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(file)
			lines := strings.Split(string(data), "\n")
			if test.kept != "" && (len(lines) < 2 || lines[1] != test.kept) || test.kept == "" && len(lines) != 3 || lines[0] != "# mine" {
				t.Fatalf("known_hosts = %q, want the line %q", data, test.kept)
			}
			if err := check(fresh); err != nil {
				t.Fatalf("the new key should be trusted: %v", err)
			}
			if check(old) == nil {
				t.Fatal("the old key should not be trusted")
			}
		})
	}
}

func TestReplacingAKeyRefusesAFileThatChanged(t *testing.T) {
	home := t.TempDir()
	previous := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = previous })
	file := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	content := knownhosts.Line([]string{"other.test"}, hostKey(t)) + "\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	err := ReplaceHostKey(&ChangedHostError{Host: "web.test:22", Key: hostKey(t),
		Old: []knownhosts.KnownKey{{Key: hostKey(t), Filename: file, Line: 1}}})
	if data, _ := os.ReadFile(file); err == nil || string(data) != content {
		t.Fatalf("err = %v, known_hosts = %q", err, data)
	}
}
