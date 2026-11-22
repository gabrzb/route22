package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func TestTerminalsSeeTheForwardedAgent(t *testing.T) {
	_, userKey, _ := ed25519.GenerateKey(rand.Reader)
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: userKey, Comment: "local key"}); err != nil {
		t.Fatal(err)
	}
	previous := localAgent
	localAgent = func() (io.ReadWriteCloser, error) {
		client, server := net.Pipe()
		go func() { _ = agent.ServeAgent(keyring, server) }()
		return client, nil
	}
	t.Cleanup(func() { localAgent = previous })

	serverSocket, clientSocket := socketPair(t)
	_, hostKey, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(hostKey)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	seen := make(chan error, 1)
	go func() { seen <- serveAgentRequest(serverSocket, config) }()

	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "agent.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{socket: clientSocket, ssh: ssh.NewClient(transport, channels, requests)}
	defer c.ssh.Close()
	c.forwardAgent = c.serveAgent() == nil
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.OpenShell(ctx, 80, 24); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-seen:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server never reached the forwarded agent")
	}
}

// serveAgentRequest accepts a terminal and, once it asks for agent
// forwarding, lists the client's agent through the channel it opens back.
func serveAgentRequest(socket net.Conn, config *ssh.ServerConfig) error {
	conn, channels, requests, err := ssh.NewServerConn(socket, config)
	if err != nil {
		return err
	}
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	channel, sessionRequests, err := (<-channels).Accept()
	if err != nil {
		return err
	}
	defer channel.Close()
	forwarded := false
	for req := range sessionRequests {
		switch req.Type {
		case "auth-agent-req@openssh.com":
			forwarded = true
			_ = req.Reply(true, nil)
		case "shell":
			_ = req.Reply(true, nil)
			if !forwarded {
				return errors.New("the terminal did not ask for agent forwarding")
			}
			agentChannel, agentRequests, err := conn.OpenChannel("auth-agent@openssh.com", nil)
			if err != nil {
				return err
			}
			go ssh.DiscardRequests(agentRequests)
			keys, err := agent.NewClient(agentChannel).List()
			if err != nil || len(keys) != 1 || keys[0].Comment != "local key" {
				return errors.New("the forwarded agent did not list the local key")
			}
			return nil
		default:
			_ = req.Reply(req.Type == "pty-req", nil)
		}
	}
	return errors.New("the terminal closed before its shell started")
}
