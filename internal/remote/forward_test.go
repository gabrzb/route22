package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestLocalForwardCanStopWithoutClosingSSH(t *testing.T) {
	serverSocket, clientSocket := socketPair(t)
	local, forwarded := socketPair(t)
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	incoming := make(chan ssh.NewChannel, 1)
	go func() {
		defer close(incoming)
		conn, channels, requests, err := ssh.NewServerConn(serverSocket, config)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		for channel := range channels {
			incoming <- channel
		}
	}()

	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "server.test:1157", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{ssh: ssh.NewClient(transport, channels, requests)}
	defer c.ssh.Close()
	forward, err := ParseForward("L 3030:127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tunnel := &Tunnel{forward: forward, ctx: ctx, conn: c}
	go tunnel.handle(forwarded)

	var channel ssh.NewChannel
	select {
	case channel = <-incoming:
	case <-ctx.Done():
		t.Fatal("server did not receive a forwarded connection")
	}
	if channel == nil || channel.ChannelType() != "direct-tcpip" {
		t.Fatal("server did not receive a direct-tcpip channel")
	}
	var addresses struct {
		Host       string
		Port       uint32
		Origin     string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(channel.ExtraData(), &addresses); err != nil || addresses.Host != "127.0.0.1" || addresses.Port != 8080 {
		t.Fatalf("forwarded destination = %+v, err = %v", addresses, err)
	}
	target, channelRequests, err := channel.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go ssh.DiscardRequests(channelRequests)
	if _, err := io.WriteString(local, "ping"); err != nil {
		t.Fatal(err)
	}
	if err := local.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	payload, err := io.ReadAll(target)
	if err != nil || string(payload) != "ping" {
		t.Fatalf("server received %q, err = %v", payload, err)
	}
	if _, err := io.WriteString(target, "pong"); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(local, reply); err != nil || string(reply) != "pong" {
		t.Fatalf("local client received %q, err = %v", reply, err)
	}

	cancel()
	if _, err := local.Read(reply); err != io.EOF {
		t.Fatalf("local connection did not end: %v", err)
	}
	if _, _, err := c.ssh.SendRequest("keepalive@openssh.com", true, nil); err != nil {
		t.Fatalf("closing the tunnel also closed SSH: %v", err)
	}
}

func TestForwardReleasesItsLoopbackPort(t *testing.T) {
	c := &Connection{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	forward, err := ParseForward("L 3030:127.0.0.1:3030")
	if err != nil {
		t.Fatal(err)
	}
	forward.listen = "127.0.0.1:0"
	tunnel, err := c.ListenForward(ctx, forward)
	if errors.Is(err, os.ErrPermission) {
		t.Skipf("loopback TCP unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Close()
	addr := tunnel.listener.Addr().(*net.TCPAddr)
	if !addr.IP.IsLoopback() {
		t.Fatalf("listener is not bound to loopback: %s", addr)
	}

	done := make(chan error, 1)
	go func() { done <- tunnel.Serve() }()
	tunnel.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	listener, err := net.ListenTCP("tcp4", addr)
	if err != nil {
		t.Fatalf("could not reuse closed tunnel port: %v", err)
	}
	_ = listener.Close()
}

func TestTunnelThatNeverListenedIsSafe(t *testing.T) {
	forward, err := ParseForward("L 3030:127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	tunnel := &Tunnel{forward: forward}
	if got := tunnel.String(); got != "127.0.0.1:3030 → 127.0.0.1:8080" || forward.Spec() != "L 127.0.0.1:3030:127.0.0.1:8080" {
		t.Fatalf("String = %q", got)
	}
	tunnel.Close()
	var zero Tunnel
	_ = zero.String()
	zero.Close()
}
