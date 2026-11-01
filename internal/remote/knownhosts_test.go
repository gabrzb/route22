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

func TestUnknownHostIsTrustedOnFirstUse(t *testing.T) {
	trusted, other, changed := publicKey(t), publicKey(t), publicKey(t)
	addr := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 10), Port: 22}

	verify, err := verifyHostKeys() // no known_hosts file yet
	if err != nil {
		t.Fatal(err)
	}
	var unknown *UnknownHostError
	if err := verify("server.test:22", addr, trusted); !errors.As(err, &unknown) || unknown.Fingerprint() != ssh.FingerprintSHA256(trusted) {
		t.Fatalf("a host without a file should be unknown with its key, got %v", err)
	}
	if algorithms := preferredHostKeys(verify, "server.test:22", addr, ssh.SupportedAlgorithms().HostKeys); algorithms[0] != ssh.CertAlgoED25519v01 || algorithms[1] != ssh.KeyAlgoED25519 {
		t.Fatalf("an unknown host should be asked for Ed25519 first: %v", algorithms[:3])
	}

	path := filepath.Join(t.TempDir(), ".ssh", "known_hosts")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	// An existing file that does not end with a newline.
	if err := os.WriteFile(path, []byte(knownhosts.Line([]string{"other.test"}, other)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trustHost(path, unknown); err != nil {
		t.Fatal(err)
	}
	if err := trustHost(path, &UnknownHostError{Host: "server.test:4060", Key: other}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[1], "server.test ") || !strings.HasPrefix(lines[2], "[server.test]:4060 ") {
		t.Fatalf("known_hosts =\n%s", data)
	}

	verify, err = verifyHostKeys(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := verify("server.test:22", addr, trusted); err != nil {
		t.Fatalf("a trusted host should be accepted: %v", err)
	}
	if err := verify("other.test:22", addr, other); err != nil {
		t.Fatalf("the entry already in the file should still work: %v", err)
	}
	if err := verify("server.test:22", addr, changed); err == nil || errors.As(err, &unknown) {
		t.Fatalf("a changed key must be refused, not offered for trust: %v", err)
	}
}

func TestHandshakeReportsUnknownHost(t *testing.T) {
	serverSocket, clientSocket := socketPair(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	go func() { _, _, _, _ = ssh.NewServerConn(serverSocket, config) }()

	verify, err := verifyHostKeys()
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = ssh.NewClientConn(clientSocket, "new.test:22", &ssh.ClientConfig{User: "deploy", HostKeyCallback: verify})
	var unknown *UnknownHostError
	if !errors.As(err, &unknown) || unknown.Fingerprint() != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatalf("the handshake should report the unknown host with its key, got %v", err)
	}
}
