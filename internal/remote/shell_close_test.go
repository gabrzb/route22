package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// sessionServer answers session channels on one connection: it refuses them
// when refuse is set, and otherwise accepts the PTY and shell and keeps the
// channel open until the client closes it.
func sessionServer(t *testing.T, refuse bool) *Connection {
	t.Helper()
	return channelServer(t, func(incoming ssh.NewChannel) {
		if refuse {
			_ = incoming.Reject(ssh.Prohibited, "open failed")
			return
		}
		serveSession(incoming)
	})
}

func serveSession(incoming ssh.NewChannel) {
	channel, requests, err := incoming.Accept()
	if err != nil {
		return
	}
	go func() { _, _ = io.Copy(io.Discard, channel) }()
	for request := range requests {
		_ = request.Reply(request.Type == "pty-req" || request.Type == "shell", nil)
	}
}

// channelServer connects to a test server that runs serve for each channel.
func channelServer(t *testing.T, serve func(ssh.NewChannel)) *Connection {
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
			go serve(incoming)
		}
	}()
	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "terminal.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{ssh: ssh.NewClient(transport, channels, requests)}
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

func TestAStalledChannelTimesOutAlone(t *testing.T) {
	previous := openTimeout
	openTimeout = 200 * time.Millisecond
	t.Cleanup(func() { openTimeout = previous })

	openShell := func(c *Connection) error {
		_, err := c.OpenShell(context.Background(), 80, 24)
		return err
	}
	openSFTP := func(c *Connection) error {
		_, _, err := c.OpenSFTP()
		return err
	}
	for name, test := range map[string]struct {
		open       func(*Connection) error
		lateAccept bool
	}{
		"terminal never opened":   {openShell, true},
		"terminal never answered": {openShell, false},
		"SFTP never opened":       {openSFTP, true},
		"SFTP never answered":     {openSFTP, false},
	} {
		t.Run(name, func(t *testing.T) {
			var opened atomic.Int32
			timedOut, released := make(chan struct{}), make(chan struct{})
			c := channelServer(t, func(incoming ssh.NewChannel) {
				if opened.Add(1) != 2 {
					serveSession(incoming)
					return
				}
				if test.lateAccept {
					<-timedOut
				}
				_, requests, err := incoming.Accept()
				if err != nil {
					return
				}
				for range requests { // never answered
				}
				close(released)
			})
			first, err := c.OpenShell(context.Background(), 80, 24)
			if err != nil {
				t.Fatal(err)
			}
			if err := test.open(c); err == nil || !strings.Contains(err.Error(), "did not answer") {
				t.Fatalf("err = %v, want a timeout", err)
			}
			close(timedOut)
			select {
			case <-first.done:
				t.Fatal("the other terminal closed")
			case <-released:
			case <-time.After(3 * time.Second):
				t.Fatal("the stalled channel was not closed")
			}
			third, err := c.OpenShell(context.Background(), 80, 24)
			if err != nil {
				t.Fatalf("the connection should still open terminals: %v", err)
			}
			third.Close()
			first.Close()
		})
	}
}
