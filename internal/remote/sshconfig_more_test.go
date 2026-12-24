package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestMatchBlocksApplyWhenTheirCriteriaHold(t *testing.T) {
	home := t.TempDir()
	c := parseConfig(t, home, `
Host web
  HostName web.prod.example

Match host *.prod.example user deploy
  Port 2200

Match originalhost web !user deploy
  Port 2300

Match exec "true"
  User nobody

Match all
  ServerAliveInterval 7
`)
	deploy, err := resolveTarget(Options{Host: "web", User: "deploy"}, c, home)
	if err != nil || deploy.address != "web.prod.example:2200" || deploy.user != "deploy" || deploy.keepalive != 7*time.Second {
		t.Fatalf("Match host and user = %+v, %v", deploy, err)
	}
	root, err := resolveTarget(Options{Host: "web", User: "root"}, c, home)
	if err != nil || root.address != "web.prod.example:2300" || root.user != "root" {
		t.Fatalf("Match originalhost with a negated user = %+v, %v", root, err)
	}
	other, err := resolveTarget(Options{Host: "db"}, c, home)
	if err != nil || other.user == "nobody" || other.address != "db:22" {
		t.Fatalf("a Match Route22 cannot check must not apply: %+v, %v", other, err)
	}
}

func TestCertificatesComeBeforeTheirKey(t *testing.T) {
	dir := t.TempDir()
	signer := writeKey(t, filepath.Join(dir, "id_ed25519"), "")
	_, caKey, _ := ed25519.GenerateKey(rand.Reader)
	ca, _ := ssh.NewSignerFromKey(caKey)
	cert := &ssh.Certificate{Key: signer.PublicKey(), CertType: ssh.UserCert, ValidPrincipals: []string{"deploy"},
		ValidBefore: ssh.CertTimeInfinity}
	if err := cert.SignCert(rand.Reader, ca); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id_ed25519-cert.pub"), ssh.MarshalAuthorizedKey(cert), 0o600); err != nil {
		t.Fatal(err)
	}
	// A certificate of another key is skipped.
	other := writeKey(t, filepath.Join(dir, "other"), "")
	wrong := &ssh.Certificate{Key: other.PublicKey(), CertType: ssh.UserCert, ValidPrincipals: []string{"deploy"},
		ValidBefore: ssh.CertTimeInfinity}
	if err := wrong.SignCert(rand.Reader, ca); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "wrong-cert.pub"), ssh.MarshalAuthorizedKey(wrong), 0o600)

	signers := fileSigners([]string{filepath.Join(dir, "id_ed25519")}, []string{filepath.Join(dir, "wrong-cert.pub")})
	if len(signers) != 2 {
		t.Fatalf("signers = %d, want the certificate and the key", len(signers))
	}
	if _, ok := signers[0].PublicKey().(*ssh.Certificate); !ok {
		t.Fatal("the certificate should be offered first")
	}
}

// TestProxyHelper is not a test: TestProxyCommandConnects runs the test
// binary through it as a ProxyCommand that relays to ROUTE22_PROXY_TO.
func TestProxyHelper(t *testing.T) {
	addr := os.Getenv("ROUTE22_PROXY_TO")
	if addr == "" {
		t.Skip("only runs as a ProxyCommand")
	}
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		os.Exit(2)
	}
	go func() { _, _ = io.Copy(conn, os.Stdin); _ = conn.Close() }()
	_, _ = io.Copy(os.Stdout, conn)
	os.Exit(0)
}

func TestProxyCommandConnects(t *testing.T) {
	echo := echoServer(t)
	t.Setenv("ROUTE22_PROXY_TO", echo)
	command := `"` + os.Args[0] + `" -test.run=^TestProxyHelper$`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := dialCommand(ctx, command, "db.internal:22")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if conn.RemoteAddr().String() != "db.internal:22" {
		t.Fatalf("RemoteAddr = %s", conn.RemoteAddr())
	}
	expectEcho(t, conn)
}

func TestConfigHostsListsNamedHosts(t *testing.T) {
	home := t.TempDir()
	previous := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = previous })
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	config := "Host web db\n  User deploy\nHost *.prod !legacy\n  Port 2\nHost Web\n  Port 3\nMatch all\n  User x\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	hosts, err := ConfigHosts()
	if err != nil || !slices.Equal(hosts, []string{"web", "db"}) {
		t.Fatalf("ConfigHosts = %q, %v", hosts, err)
	}
}
