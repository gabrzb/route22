package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func socketPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server := <-accepted
	if server == nil {
		t.Fatal("test connection not accepted")
	}
	for _, conn := range []net.Conn{server, client} {
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	return server, client
}

func TestShellChannelCarriesPTYInputOutputAndSize(t *testing.T) {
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
	server := make(chan error, 1)
	go func() { server <- serveTestShell(serverSocket, config) }()

	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "terminal.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{socket: clientSocket, ssh: ssh.NewClient(transport, channels, requests)}
	defer c.ssh.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	shell, err := c.OpenShell(ctx, 70, 15)
	if err != nil {
		t.Fatal(err)
	}
	prompt := make([]byte, len("deploy$ "))
	if _, err := io.ReadFull(shell, prompt); err != nil || string(prompt) != "deploy$ " {
		t.Fatalf("prompt = %q, error = %v", prompt, err)
	}
	shell.Resize(82, 20)
	if err := shell.Send("test\r"); err != nil {
		t.Fatal(err)
	}
	msg, err := io.ReadAll(shell)
	if err != nil || string(msg) != "recebido\r\n" {
		t.Fatalf("shell output = %q, error = %v", msg, err)
	}
	if err := <-server; err != nil {
		t.Fatal(err)
	}
}

func serveTestShell(socket net.Conn, config *ssh.ServerConfig) error {
	conn, channels, requests, err := ssh.NewServerConn(socket, config)
	if err != nil {
		return err
	}
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	incoming := <-channels
	if incoming == nil || incoming.ChannelType() != "session" {
		return errors.New("missing shell session")
	}
	channel, requests, err := incoming.Accept()
	if err != nil {
		return err
	}
	defer channel.Close()
	ptyReady := false
	for req := range requests {
		switch req.Type {
		case "pty-req":
			var size struct {
				Term                string
				Width, Height, X, Y uint32
				Modes               string
			}
			if err := ssh.Unmarshal(req.Payload, &size); err != nil || size.Term != "xterm-256color" ||
				size.Width != 70 || size.Height != 15 {
				return fmt.Errorf("initial PTY = %+v, error = %v", size, err)
			}
			ptyReady = true
			if err := req.Reply(true, nil); err != nil {
				return err
			}
		case "shell":
			if !ptyReady {
				return errors.New("shell started before the PTY request")
			}
			if err := req.Reply(true, nil); err != nil {
				return err
			}
			if _, err := io.WriteString(channel, "deploy$ "); err != nil {
				return err
			}
		case "window-change":
			var size struct{ Width, Height, X, Y uint32 }
			if err := ssh.Unmarshal(req.Payload, &size); err != nil || size.Width != 82 || size.Height != 20 {
				return fmt.Errorf("resized PTY = %+v, error = %v", size, err)
			}
			command := make([]byte, len("test\r"))
			if _, err := io.ReadFull(channel, command); err != nil || string(command) != "test\r" {
				return fmt.Errorf("command = %q, error = %v", command, err)
			}
			if _, err := io.WriteString(channel, "recebido\r\n"); err != nil {
				return err
			}
			_, err := channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{130}))
			return err
		}
	}
	return errors.New("shell did not send a size update")
}
