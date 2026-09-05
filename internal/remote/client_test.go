package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func publicKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	key, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func TestRequiresTrustedHostKey(t *testing.T) {
	const host = "server.test:2222"
	trusted, changed := publicKey(t), publicKey(t)
	file := filepath.Join(t.TempDir(), "known_hosts")
	entry := knownhosts.Line([]string{knownhosts.Normalize(host)}, trusted) + "\n"
	if err := os.WriteFile(file, []byte(entry), 0600); err != nil {
		t.Fatal(err)
	}
	verify, err := verifyHostKeys(file)
	if err != nil {
		t.Fatal(err)
	}
	addr := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 10), Port: 2222}
	if err := verify(host, addr, trusted); err != nil {
		t.Fatalf("trusted key refused: %v", err)
	}
	algorithms := preferredHostKeys(verify, host, addr, ssh.SupportedAlgorithms().HostKeys)
	if algorithms[0] != ssh.KeyAlgoED25519 {
		t.Fatalf("saved host key was not preferred: %v", algorithms)
	}
	var mismatch *knownhosts.KeyError
	if err := verify(host, addr, changed); !errors.As(err, &mismatch) || len(mismatch.Want) == 0 {
		t.Fatalf("changed key should be rejected: %v", err)
	}
	if err := verify("unknown.test:2222", addr, trusted); err == nil {
		t.Fatal("unknown host was accepted")
	}
}
