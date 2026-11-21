package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// keepaliveConnection connects to a test server that answers keepalives
// until stop is closed, and then stops reading, like a server that hangs.
func keepaliveConnection(t *testing.T, stop <-chan struct{}) *Connection {
	t.Helper()
	serverSocket, clientSocket := socketPair(t)
	_ = serverSocket.SetDeadline(time.Time{})
	_ = clientSocket.SetDeadline(time.Time{})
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
	go func() {
		conn, _, requests, err := ssh.NewServerConn(serverSocket, config)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			select {
			case <-stop:
				<-time.After(10 * time.Second) // hang without reading
				return
			case req, ok := <-requests:
				if !ok {
					return
				}
				_ = req.Reply(false, nil)
			}
		}
	}()
	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "keepalive.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{socket: clientSocket, ssh: ssh.NewClient(transport, channels, requests)}
	t.Cleanup(func() { _ = c.ssh.Close() })
	return c
}

func TestKeepaliveClosesAConnectionThatStopsAnswering(t *testing.T) {
	stop := make(chan struct{})
	c := keepaliveConnection(t, stop)
	go c.keepalive(30*time.Millisecond, 2)

	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		t.Fatalf("a server that answers should stay connected, Wait = %v", err)
	case <-time.After(200 * time.Millisecond):
	}

	close(stop)
	select {
	case err := <-done:
		if !errors.Is(err, ErrServerStopped) {
			t.Fatalf("Wait = %v, want ErrServerStopped", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the keepalive did not close a server that stopped answering")
	}
}

func TestKeepaliveSettingsComeFromTheConfig(t *testing.T) {
	home := t.TempDir()
	c := parseConfig(t, home, "Host fast\n  ServerAliveInterval 5\n  ServerAliveCountMax 2\nHost off\n  ServerAliveInterval 0\n")
	fast, err := resolveTarget(Options{Host: "fast", User: "u"}, c, home)
	if err != nil || fast.keepalive != 5*time.Second || fast.keepaliveMax != 2 {
		t.Fatalf("fast = %v / %d, %v", fast.keepalive, fast.keepaliveMax, err)
	}
	off, err := resolveTarget(Options{Host: "off", User: "u"}, c, home)
	if err != nil || off.keepalive != 0 {
		t.Fatalf("off = %v, %v", off.keepalive, err)
	}
	other, err := resolveTarget(Options{Host: "other", User: "u"}, c, home)
	if err != nil || other.keepalive != defaultKeepalive || other.keepaliveMax != defaultKeepaliveMax {
		t.Fatalf("defaults = %v / %d, %v", other.keepalive, other.keepaliveMax, err)
	}
}
