package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestTerminalsReceiveTheirEnvironment(t *testing.T) {
	serverSocket, clientSocket := socketPair(t)
	_, hostKey, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(hostKey)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	received := make(chan []string, 1)
	go func() {
		conn, channels, requests, err := ssh.NewServerConn(serverSocket, config)
		if err != nil {
			received <- nil
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		channel, sessionRequests, _ := (<-channels).Accept()
		defer channel.Close()
		var env []string
		for req := range sessionRequests {
			switch req.Type {
			case "env":
				var kv struct{ Name, Value string }
				_ = ssh.Unmarshal(req.Payload, &kv)
				env = append(env, kv.Name+"="+kv.Value)
				// Refuse one, as AcceptEnv would.
				_ = req.Reply(kv.Name != "REFUSED", nil)
			case "shell":
				_ = req.Reply(true, nil)
				received <- env
				return
			default:
				_ = req.Reply(true, nil)
			}
		}
	}()
	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "env.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{socket: clientSocket, ssh: ssh.NewClient(transport, channels, requests),
		env: []string{"LANG=C.UTF-8", "REFUSED=1", "EMPTY="}}
	defer c.ssh.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.OpenShell(ctx, 80, 24); err != nil {
		t.Fatalf("a refused variable should not stop the terminal: %v", err)
	}
	if env := <-received; !slices.Equal(env, c.env) {
		t.Fatalf("server received %q", env)
	}
}

func TestConfigSendsAndSetsVariables(t *testing.T) {
	t.Setenv("LC_ROUTE22_TEST", "pt_BR")
	home := t.TempDir()
	c := parseConfig(t, home, "Host app\n  SendEnv LC_ROUTE22_*\n  SetEnv EDITOR=vim TERM_PROGRAM=route22\n")
	target, err := resolveTarget(Options{Host: "app", User: "u"}, c, home)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"LC_ROUTE22_TEST=pt_BR", "EDITOR=vim", "TERM_PROGRAM=route22"}
	if !slices.Equal(target.env, want) {
		t.Fatalf("env = %q", target.env)
	}
}
