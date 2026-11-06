package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func parseConfig(t *testing.T, home, text string) *sshConfig {
	t.Helper()
	c := &sshConfig{}
	if err := c.parse(strings.NewReader(text), home, nil, 0); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSSHConfigFollowsOpenSSHRules(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh", "conf.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "conf.d", "work.conf"), []byte("Host build\n  HostName build.internal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := parseConfig(t, home, `
# comments and blank lines are ignored
Include conf.d/*.conf

Host vps prod-*
  HostName=203.0.113.7
  User deploy
  Port 4060
  IdentityFile "~/.ssh/my key"
  IdentityFile ~/.ssh/id_vps

Host prod-* !prod-legacy
  User root
  ProxyJump bastion

Match host vps
  User ignored

Host *
  User fallback
  IdentityFile ~/.ssh/id_all
`)
	vps := c.lookup("VPS")
	if vps.HostName != "203.0.113.7" || vps.User != "deploy" || vps.Port != "4060" {
		t.Fatalf("vps = %+v", vps)
	}
	if !slices.Equal(vps.IdentityFiles, []string{"~/.ssh/my key", "~/.ssh/id_vps", "~/.ssh/id_all"}) {
		t.Fatalf("every IdentityFile should add a key, in order: %q", vps.IdentityFiles)
	}
	if prod := c.lookup("prod-api"); prod.User != "deploy" || prod.ProxyJump != "bastion" {
		t.Fatalf("the first User found should win: %+v", prod)
	}
	if legacy := c.lookup("prod-legacy"); legacy.ProxyJump != "" {
		t.Fatalf("a negated pattern should exclude the host: %+v", legacy)
	}
	if other := c.lookup("other"); other.User != "fallback" || other.HostName != "" {
		t.Fatalf("Host * should apply to every host: %+v", other)
	}
	if build := c.lookup("build"); build.HostName != "build.internal" {
		t.Fatalf("Include should add the files it names: %+v", build)
	}
}

func TestTargetPrefersTypedValuesThenConfigThenDefaults(t *testing.T) {
	home := t.TempDir()
	c := parseConfig(t, home, `
Host vps
  HostName %h.example.net
  User deploy
  Port 4060
  IdentityFile ~/.ssh/id_%r_%p
  ProxyJump admin@bastion:2222,gate

Host old
  ProxyCommand nc %h %p
`)
	got, err := resolveTarget(Options{Host: "vps"}, c, home)
	if err != nil {
		t.Fatal(err)
	}
	if got.address != "vps.example.net:4060" || got.user != "deploy" {
		t.Fatalf("the config should fill in the address and user: %+v", got)
	}
	if want := filepath.Join(home, ".ssh", "id_deploy_4060"); !slices.Equal(got.keys, []string{want}) {
		t.Fatalf("keys = %q, want %q", got.keys, want)
	}
	if !slices.Equal(got.jumps, []string{"admin@bastion:2222", "gate"}) {
		t.Fatalf("jumps = %q", got.jumps)
	}
	if jump := parseJump(got.jumps[0]); jump.User != "admin" || jump.Host != "bastion" || jump.Port != "2222" {
		t.Fatalf("jump = %+v", jump)
	}

	typed, err := resolveTarget(Options{Host: "vps", Port: "22", User: "root"}, c, home)
	if err != nil || typed.address != "vps.example.net:22" || typed.user != "root" {
		t.Fatalf("typed values should win over the config: %+v, %v", typed, err)
	}

	plain, err := resolveTarget(Options{Host: "203.0.113.9"}, c, home)
	if err != nil || plain.address != "203.0.113.9:22" || plain.user != localUser() || len(plain.keys) != len(defaultKeys) || plain.jumps != nil {
		t.Fatalf("without config the defaults should apply: %+v, %v", plain, err)
	}

	if _, err := resolveTarget(Options{Host: "old"}, c, home); err == nil || !strings.Contains(err.Error(), "ProxyCommand") {
		t.Fatalf("an unsupported ProxyCommand must not be bypassed silently: %v", err)
	}
}

func writeKey(t *testing.T, path string, passphrase string) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(private, "")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func noAgent(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("SSH_AUTH_SOCK", `\\.\pipe\route22-test-no-agent`)
	} else {
		// t.TempDir is too long for a socket path on macOS (104 bytes), so the
		// dial would fail with EINVAL instead of finding no socket.
		dir, err := os.MkdirTemp("/tmp", "r22-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		t.Setenv("SSH_AUTH_SOCK", filepath.Join(dir, "no-agent.sock"))
	}
}

func TestDefaultKeysSkipMissingAndEncryptedFiles(t *testing.T) {
	noAgent(t)
	dir := t.TempDir()
	plain := writeKey(t, filepath.Join(dir, "id_ed25519"), "")
	writeKey(t, filepath.Join(dir, "id_ecdsa"), "secret")
	signers := fileSigners([]string{filepath.Join(dir, "id_ed25519"), filepath.Join(dir, "id_ecdsa"), filepath.Join(dir, "id_rsa")})
	if len(signers) != 1 || string(signers[0].PublicKey().Marshal()) != string(plain.PublicKey().Marshal()) {
		t.Fatalf("only the unencrypted key that exists should be offered, got %d", len(signers))
	}
	if method, _, err := keysAndAgent(context.Background(), []string{filepath.Join(dir, "id_rsa")}); method != nil || err != nil {
		t.Fatalf("with no agent and no key there is nothing to offer: %v, %v", method, err)
	}
}

// keyServer accepts only the given key and records the users that signed in.
// It forwards direct-tcpip channels, so it can act as a jump host.
func keyServer(t *testing.T, client ssh.PublicKey, users chan<- string) (addr string, hostKey ssh.PublicKey) {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if string(key.Marshal()) != string(client.Marshal()) {
			return nil, errors.New("unknown key")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			socket, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				conn, channels, requests, err := ssh.NewServerConn(socket, config)
				if err != nil {
					return
				}
				users <- conn.User()
				go ssh.DiscardRequests(requests)
				for incoming := range channels {
					if incoming.ChannelType() != "direct-tcpip" {
						_ = incoming.Reject(ssh.UnknownChannelType, "")
						continue
					}
					var dest struct {
						Host       string
						Port       uint32
						Origin     string
						OriginPort uint32
					}
					if err := ssh.Unmarshal(incoming.ExtraData(), &dest); err != nil {
						_ = incoming.Reject(ssh.ConnectionFailed, "")
						continue
					}
					upstream, err := net.Dial("tcp", net.JoinHostPort(dest.Host, strconv.Itoa(int(dest.Port))))
					if err != nil {
						_ = incoming.Reject(ssh.ConnectionFailed, err.Error())
						continue
					}
					channel, channelRequests, err := incoming.Accept()
					if err != nil {
						_ = upstream.Close()
						continue
					}
					go ssh.DiscardRequests(channelRequests)
					go func() { _, _ = io.Copy(channel, upstream); _ = channel.Close() }()
					go func() { _, _ = io.Copy(upstream, channel); _ = upstream.Close() }()
				}
			}()
		}
	}()
	return listener.Addr().String(), signer.PublicKey()
}

func TestDialFollowsTheConfigThroughAJumpHost(t *testing.T) {
	noAgent(t)
	home := t.TempDir()
	key := writeKey(t, filepath.Join(home, ".ssh", "id_ed25519"), "")
	jumpUsers, targetUsers := make(chan string, 4), make(chan string, 4)
	jumpAddr, jumpKey := keyServer(t, key.PublicKey(), jumpUsers)
	targetAddr, targetKey := keyServer(t, key.PublicKey(), targetUsers)
	_, targetPort, _ := net.SplitHostPort(targetAddr)

	config := "Host app\n  HostName 127.0.0.1\n  Port " + targetPort + "\n  User deploy\n  ProxyJump jumper@" + jumpAddr + "\n"
	known := knownhosts.Line([]string{knownhosts.Normalize(jumpAddr)}, jumpKey) + "\n" +
		knownhosts.Line([]string{knownhosts.Normalize(targetAddr)}, targetKey) + "\n"
	for name, text := range map[string]string{"config": config, "known_hosts": known} {
		if err := os.WriteFile(filepath.Join(home, ".ssh", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	userHome = func() (string, error) { return home, nil }
	defer func() { userHome = os.UserHomeDir }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := Dial(ctx, Options{Host: "app", SkipSFTP: true})
	if err != nil {
		t.Fatalf("Dial through the jump host: %v", err)
	}
	defer cancel()
	if got := <-jumpUsers; got != "jumper" {
		t.Fatalf("the jump host saw user %q", got)
	}
	if got := <-targetUsers; got != "deploy" {
		t.Fatalf("the target saw user %q", got)
	}
	if session, err := c.ssh.NewSession(); err == nil {
		_ = session.Close()
	}
}
