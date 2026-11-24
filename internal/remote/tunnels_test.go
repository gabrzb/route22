package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestParseForward(t *testing.T) {
	for spec, want := range map[string]string{
		"L 8080:localhost:80":           "L 127.0.0.1:8080:localhost:80",
		"l *:8080:db.internal:5432":     "L 0.0.0.0:8080:db.internal:5432",
		"R 9000:localhost:3000":         "R 127.0.0.1:9000:localhost:3000",
		"D 1080":                        "D 127.0.0.1:1080",
		"D [::1]:1080":                  "D [::1]:1080",
		"L [::1]:8080:[2001:db8::5]:80": "L [::1]:8080:[2001:db8::5]:80",
	} {
		f, err := ParseForward(spec)
		if err != nil || f.Spec() != want {
			t.Errorf("ParseForward(%q) = %q, %v; want %q", spec, f.Spec(), err, want)
		}
	}
	for _, spec := range []string{"", "X 1:a:2", "L 8080", "L 8080:host", "D 0", "L 1:a b:2", "R 1:[::1:2", "D a:b:c"} {
		if _, err := ParseForward(spec); err == nil {
			t.Errorf("ParseForward(%q) should fail", spec)
		}
	}
}

// echoServer answers every connection with what it receives.
func echoServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return l.Addr().String()
}

// tunnelServer is an SSH server that reaches hosts for direct-tcpip channels
// and listens for tcpip-forward requests, as sshd does.
func tunnelServer(t *testing.T) *Connection {
	t.Helper()
	serverSocket, clientSocket := socketPair(t)
	_ = serverSocket.SetDeadline(time.Time{})
	_ = clientSocket.SetDeadline(time.Time{})
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	go func() {
		conn, channels, requests, err := ssh.NewServerConn(serverSocket, config)
		if err != nil {
			return
		}
		defer conn.Close()
		go func() {
			for req := range requests {
				if req.Type != "tcpip-forward" {
					_ = req.Reply(false, nil)
					continue
				}
				l, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					_ = req.Reply(false, nil)
					continue
				}
				t.Cleanup(func() { _ = l.Close() })
				port := uint32(l.Addr().(*net.TCPAddr).Port)
				_ = req.Reply(true, binary.BigEndian.AppendUint32(nil, port))
				go func() {
					for {
						c, err := l.Accept()
						if err != nil {
							return
						}
						payload := ssh.Marshal(struct {
							Addr       string
							Port       uint32
							Origin     string
							OriginPort uint32
						}{"127.0.0.1", port, "127.0.0.1", 1})
						ch, reqs, err := conn.OpenChannel("forwarded-tcpip", payload)
						if err != nil {
							_ = c.Close()
							continue
						}
						go ssh.DiscardRequests(reqs)
						go relay(context.Background(), c, sshChannelConn{ch})
					}
				}()
			}
		}()
		for incoming := range channels {
			var dest struct {
				Host       string
				Port       uint32
				Origin     string
				OriginPort uint32
			}
			if incoming.ChannelType() != "direct-tcpip" || ssh.Unmarshal(incoming.ExtraData(), &dest) != nil {
				_ = incoming.Reject(ssh.UnknownChannelType, "")
				continue
			}
			target, err := net.Dial("tcp", net.JoinHostPort(dest.Host, strconv.Itoa(int(dest.Port))))
			if err != nil {
				_ = incoming.Reject(ssh.ConnectionFailed, err.Error())
				continue
			}
			ch, reqs, _ := incoming.Accept()
			go ssh.DiscardRequests(reqs)
			go relay(context.Background(), target, sshChannelConn{ch})
		}
	}()
	transport, channels, requests, err := ssh.NewClientConn(clientSocket, "tunnel.test:22", &ssh.ClientConfig{
		User: "deploy", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &Connection{socket: clientSocket, ssh: ssh.NewClient(transport, channels, requests)}
	t.Cleanup(func() { _ = c.ssh.Close() })
	return c
}

// sshChannelConn lets relay treat a server-side channel as a connection.
type sshChannelConn struct{ ssh.Channel }

func (sshChannelConn) LocalAddr() net.Addr                { return nil }
func (sshChannelConn) RemoteAddr() net.Addr               { return nil }
func (sshChannelConn) SetDeadline(time.Time) error        { return nil }
func (sshChannelConn) SetReadDeadline(time.Time) error    { return nil }
func (sshChannelConn) SetWriteDeadline(time.Time) error   { return nil }
func (c sshChannelConn) Read(p []byte) (int, error)       { return c.Channel.Read(p) }
func (c sshChannelConn) Write(p []byte) (int, error)      { return c.Channel.Write(p) }
func (c sshChannelConn) Close() error                     { return c.Channel.Close() }
func (c sshChannelConn) CloseWrite() error                { return c.Channel.CloseWrite() }
func (c sshChannelConn) Stderr() io.ReadWriter            { return c.Channel.Stderr() }
func (c sshChannelConn) SendRequest(string, bool, []byte) {}

// openTunnel opens spec listening on any free port.
func openTunnel(t *testing.T, c *Connection, spec string) *Tunnel {
	t.Helper()
	f, err := ParseForward(spec)
	if err != nil {
		t.Fatal(err)
	}
	f.listen = "127.0.0.1:0"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	tunnel, err := c.ListenForward(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tunnel.Close)
	go func() { _ = tunnel.Serve() }()
	return tunnel
}

func expectEcho(t *testing.T, c net.Conn) {
	t.Helper()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(c, reply); err != nil || string(reply) != "ping" {
		t.Fatalf("echo = %q, %v", reply, err)
	}
}

func TestDynamicForwardServesSOCKS5(t *testing.T) {
	echo := echoServer(t)
	_, echoPort, _ := net.SplitHostPort(echo)
	port, _ := strconv.Atoi(echoPort)
	c := tunnelServer(t)
	tunnel := openTunnel(t, c, "D 1080")

	for _, address := range [][]byte{
		append([]byte{1}, net.IPv4(127, 0, 0, 1).To4()...),        // IPv4
		append([]byte{3, byte(len("localhost"))}, "localhost"...), // a name the server resolves
	} {
		client, err := net.Dial("tcp", tunnel.listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		request := append([]byte{5, 1, 0, 5, 1, 0}, address...)
		request = binary.BigEndian.AppendUint16(request, uint16(port))
		if _, err := client.Write(request); err != nil {
			t.Fatal(err)
		}
		reply := make([]byte, 12)
		if _, err := io.ReadFull(client, reply); err != nil || !bytes.Equal(reply[:4], []byte{5, 0, 5, 0}) {
			t.Fatalf("SOCKS handshake = %v, %v", reply, err)
		}
		expectEcho(t, client)
		_ = client.Close()
	}
	if got := tunnel.String(); got != tunnel.listener.Addr().String()+" → SOCKS5 proxy" {
		t.Fatalf("String = %q", got)
	}
}

func TestRemoteForwardReachesAHostFromHere(t *testing.T) {
	echo := echoServer(t)
	c := tunnelServer(t)
	tunnel := openTunnel(t, c, "R 9000:"+echo)
	_, port, _ := net.SplitHostPort(tunnel.listener.Addr().String())
	// The test server listens where it said, as sshd would on the server.
	client, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	expectEcho(t, client)
}

func TestConfigOpensItsForwards(t *testing.T) {
	home := t.TempDir()
	c := parseConfig(t, home, "Host app\n  LocalForward 8080 localhost:80\n  DynamicForward 1080\n  RemoteForward 127.0.0.1:9000 localhost:3000\n")
	target, err := resolveTarget(Options{Host: "app", User: "u"}, c, home)
	if err != nil {
		t.Fatal(err)
	}
	var specs []string
	for _, f := range target.forwards {
		specs = append(specs, f.Spec())
	}
	want := []string{"L 127.0.0.1:8080:localhost:80", "R 127.0.0.1:9000:localhost:3000", "D 127.0.0.1:1080"}
	if len(specs) != len(want) || specs[0] != want[0] || specs[1] != want[1] || specs[2] != want[2] {
		t.Fatalf("forwards = %q", specs)
	}
}
