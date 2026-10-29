package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// sessionServer answers session channels on one connection: it refuses them
// when refuse is set, and otherwise accepts the PTY and shell and keeps the
// channel open until the client closes it.
func sessionServer(t *testing.T, refuse bool) *Connection {
	t.Helper()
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
	go func() {
		_, channels, requests, err := ssh.NewServerConn(serverSocket, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for incoming := range channels {
			if refuse {
				_ = incoming.Reject(ssh.Prohibited, "open failed")
				continue
			}
			channel, channelRequests, err := incoming.Accept()
			if err != nil {
				return
			}
			go func() {
				for request := range channelRequests {
					_ = request.Reply(request.Type == "pty-req" || request.Type == "shell", nil)
				}
			}()
			go func() { _, _ = io.Copy(io.Discard, channel) }()
		}
	}()
	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "terminal.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{socket: clientSocket, ssh: ssh.NewClient(transport, channels, requests)}
	t.Cleanup(func() { _ = c.ssh.Close() })
	return c
}

func TestRefusedTerminalExplainsTheSessionLimit(t *testing.T) {
	c := sessionServer(t, true)
	_, err := c.OpenShell(context.Background(), 80, 24)
	if err == nil || !strings.Contains(err.Error(), "MaxSessions") {
		t.Fatalf("err = %v, want a hint about MaxSessions", err)
	}
}

func TestClosingATerminalKeepsTheConnection(t *testing.T) {
	c := sessionServer(t, false)
	first, err := c.OpenShell(context.Background(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	first.Close()
	read := make(chan error, 1)
	go func() {
		_, err := first.Read(make([]byte, 16))
		read <- err
	}()
	select {
	case err := <-read:
		if err == nil {
			t.Fatal("a closed terminal should not read")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not stop the terminal")
	}
	second, err := c.OpenShell(context.Background(), 80, 24)
	if err != nil {
		t.Fatalf("the connection should still open terminals: %v", err)
	}
	second.Close()
}
