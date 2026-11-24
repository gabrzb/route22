package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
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

func TestHostOnOtherPortFallsBackToEntryWithoutPort(t *testing.T) {
	trusted, other := publicKey(t), publicKey(t)
	file := filepath.Join(t.TempDir(), "known_hosts")
	lines := knownhosts.Line([]string{"server.test"}, trusted) + "\n" +
		knownhosts.Line([]string{knownhosts.Normalize("pinned.test:4060")}, other) + "\n" +
		knownhosts.Line([]string{"pinned.test"}, trusted) + "\n"
	if err := os.WriteFile(file, []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}
	verify, err := verifyHostKeys(file)
	if err != nil {
		t.Fatal(err)
	}
	addr := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 10), Port: 4060}
	if err := verify("server.test:4060", addr, trusted); err != nil {
		t.Fatalf("key saved without a port refused on another port: %v", err)
	}
	if algorithms := preferredHostKeys(verify, "server.test:4060", addr, ssh.SupportedAlgorithms().HostKeys); algorithms[0] != ssh.KeyAlgoED25519 {
		t.Fatalf("key saved without a port was not preferred: %v", algorithms)
	}
	if err := verify("server.test:4060", addr, other); err == nil {
		t.Fatal("a different key was accepted through the entry without a port")
	}
	// An entry for the exact port wins over the one without a port.
	if err := verify("pinned.test:4060", addr, trusted); err == nil {
		t.Fatal("the entry for the exact port was ignored")
	}
	if err := verify("pinned.test:4060", addr, other); err != nil {
		t.Fatalf("key saved for the exact port refused: %v", err)
	}
}

func TestSavedConnectionPromptsForPasswordWhenOffered(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	methods, socket, err := authentication(context.Background(), Options{PromptForPassword: true}, &login{offered: new(bool)})
	if err != nil || socket != nil {
		t.Fatalf("password fallback could not be prepared: %v", err)
	}

	serverSocket, clientSocket := socketPair(t)
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan bool, 1)
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, _ []byte) (*ssh.Permissions, error) {
			received <- true
			return nil, errors.New("unexpected password")
		},
	}
	config.AddHostKey(signer)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, _, _, err := ssh.NewServerConn(serverSocket, config)
		if err == nil {
			_ = conn.Close()
		}
	}()

	conn, _, _, err := ssh.NewClientConn(clientSocket, "server.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Auth: methods,
	})
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("missing password prompt: %v", err)
	}
	<-done
	if len(received) != 0 {
		t.Fatal("the prompt should be requested before a password is sent")
	}
}

func TestHostAndPortValidation(t *testing.T) {
	tests := []struct {
		host, port, want string
	}{
		{"example.com", "22", "example.com:22"},
		{" 10.0.0.1 ", " 2222 ", "10.0.0.1:2222"},
		{"::1", "22", "[::1]:22"},
		{"[::1]", "22", "[::1]:22"},
		{"example.com:22", "22", ""},
		{"exa mple", "22", ""},
		{"a/b", "22", ""},
		{"", "22", ""},
		{"example.com", "0", ""},
		{"example.com", "65536", ""},
	}
	for _, tt := range tests {
		host, port, err := Options{Host: tt.host, Port: tt.port}.Normalize()
		if got := net.JoinHostPort(host, port); (err == nil && got != tt.want) || (err == nil) != (tt.want != "") {
			t.Errorf("Normalize(%q, %q) = %q, %v; want %q", tt.host, tt.port, got, err, tt.want)
		}
		host = tt.host
		if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
			host = "[" + host + "]"
		}
		forward, err := ParseForward("L 3030:" + host + ":" + tt.port)
		if forward.target != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("ParseForward(%q, %q) = %q, %v; want %q", tt.host, tt.port, forward.target, err, tt.want)
		}
	}
}

func TestRejectedSecretsAreRecognized(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte("certa"))
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := authMethod(context.Background(), Options{KeyPath: keyPath, Secret: "errada"}, &login{offered: new(bool)}); !errors.Is(err, ErrSecretRejected) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	if _, _, err := authMethod(context.Background(), Options{KeyPath: keyPath, Secret: "certa"}, &login{offered: new(bool)}); err != nil {
		t.Fatalf("right passphrase: %v", err)
	}

	serverSocket, clientSocket := socketPair(t)
	config := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
		return nil, errors.New("wrong password")
	}}
	hostKey, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(hostKey)
	go func() { _, _, _, _ = ssh.NewServerConn(serverSocket, config) }()
	var offered bool
	methods, _, err := authentication(context.Background(), Options{Secret: "errada"}, &login{offered: &offered})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = ssh.NewClientConn(clientSocket, "server.test:22", &ssh.ClientConfig{
		User: "deploy", Auth: methods, HostKeyCallback: ssh.FixedHostKey(hostKey.PublicKey()),
	})
	if err == nil || !offered {
		t.Fatalf("a refused password should be marked as offered: offered=%v, err=%v", offered, err)
	}
}
