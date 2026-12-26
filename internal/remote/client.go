// Package remote owns the SSH transport and its SFTP and terminal channels.
package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/gabrzb/route22/internal/localfs"
	"github.com/gabrzb/route22/internal/sftp"
)

type Options struct {
	Host, Port, User, KeyPath, Secret string
	PromptForPassword                 bool
	SkipSFTP                          bool
	// Keepalive overrides ServerAliveInterval: 0 keeps the configuration's or
	// the default, and a negative value turns keepalives off.
	Keepalive time.Duration
	// ForwardAgent passes the local ssh-agent on to every terminal, as
	// ssh -A does. ForwardAgent yes in ~/.ssh/config turns it on too.
	ForwardAgent bool
	// Env holds NAME=value variables for every terminal, after those of
	// SetEnv and SendEnv in ~/.ssh/config. Servers accept only the names
	// their AcceptEnv allows.
	Env []string
	// Prompt answers keyboard-interactive rounds beyond the password. Without
	// it, servers that ask for more, such as a one-time code, cannot be used.
	Prompt Prompter
}

var (
	ErrPasswordRequired   = errors.New("SSH password required")
	ErrPassphraseRequired = errors.New("private key passphrase required")
	ErrSecretRejected     = errors.New("password or passphrase rejected")
)

type Connection struct {
	ssh   *ssh.Client
	Files *sftp.Client
	Home  string
	// stalled is set when keepalives went unanswered and closed the connection.
	stalled atomic.Bool
	// forwardAgent asks each terminal for agent forwarding.
	forwardAgent bool
	// ConfigForwards are the tunnels ~/.ssh/config opens with the connection.
	ConfigForwards []Forward
	env            []string // NAME=value variables sent to each terminal
}

// ErrServerStopped is what Wait returns when the server stopped answering keepalives.
var ErrServerStopped = errors.New("the server stopped responding")

// Normalize checks what the user typed and returns the host and port to save.
// The port and the user may be empty: ~/.ssh/config or the defaults fill them in.
func (o Options) Normalize() (host, port string, err error) {
	host, ok := parseHost(o.Host)
	if !ok {
		return "", "", errors.New("enter a host or ~/.ssh/config alias")
	}
	if port = strings.TrimSpace(o.Port); port != "" {
		if port, err = parsePort(port); err != nil {
			return "", "", err
		}
	}
	return host, port, nil
}

// parseHost accepts a host name or IP address without a port. IPv6 may be bracketed.
func parseHost(host string) (string, bool) {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if host == "" || strings.ContainsAny(host, "/\\,[]*?!") ||
		strings.ContainsFunc(host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", false
	}
	if strings.Contains(host, ":") {
		if addr, err := netip.ParseAddr(host); err != nil || !addr.Is6() {
			return "", false
		}
	}
	return host, true
}

func parsePort(value string) (string, error) {
	port, err := strconv.ParseUint(strings.TrimSpace(value), 10, 16)
	if err != nil || port == 0 {
		return "", errors.New("enter a port between 1 and 65535")
	}
	return strconv.FormatUint(port, 10), nil
}

// maxKeySize bounds a private key file; real keys take a few KiB.
const maxKeySize = 1 << 20

// readKey reads a private key file. The caller clears the bytes once parsed.
func readKey(p string) ([]byte, error) {
	file, _, err := localfs.OpenRegular(p)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	key, err := io.ReadAll(io.LimitReader(file, maxKeySize+1))
	if err == nil && len(key) > maxKeySize {
		err = errors.New("private key file is larger than 1 MiB")
	}
	if err != nil {
		clear(key)
		return nil, err
	}
	return key, nil
}

// clientConfig is the SSH configuration of a hop: the target or a jump host.
func clientConfig(verify ssh.HostKeyCallback, address string, conn net.Conn, user string, auth []ssh.AuthMethod) *ssh.ClientConfig {
	algorithms := ssh.SupportedAlgorithms()
	return &ssh.ClientConfig{
		Config:            ssh.Config{KeyExchanges: algorithms.KeyExchanges, Ciphers: algorithms.Ciphers, MACs: algorithms.MACs},
		HostKeyAlgorithms: preferredHostKeys(verify, address, conn.RemoteAddr(), algorithms.HostKeys),
		User:              user,
		HostKeyCallback:   verify,
		Auth:              auth,
	}
}

var errNoAgent = errors.New("ssh-agent unavailable")

func dialAgentSocket(ctx context.Context, p string) (io.ReadWriteCloser, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", p)
	// Like OpenSSH, a stale SSH_AUTH_SOCK (the socket is gone or nobody
	// listens on it anymore) means there is no agent, not a failure.
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil, errNoAgent
	}
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline)
	}
	return c, nil
}

func hostVerifier() (ssh.HostKeyCallback, error) {
	home, err := userHome()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, p := range []string{filepath.Join(home, ".ssh", "known_hosts"), systemKnownHosts} {
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	// With no file yet, every host is unknown and can be trusted on first use.
	return verifyHostKeys(files...)
}

func verifyHostKeys(files ...string) (ssh.HostKeyCallback, error) {
	verify, err := knownhosts.New(files...)
	if err != nil {
		return nil, err
	}
	return func(host string, addr net.Addr, key ssh.PublicKey) error {
		err := verify(host, addr, key)
		var unknown *knownhosts.KeyError
		otherPort := false
		if name, port, splitErr := net.SplitHostPort(host); errors.As(err, &unknown) && len(unknown.Want) == 0 && splitErr == nil && port != "22" {
			// Like OpenSSH, a host with no entry for its own port is checked
			// against its entry without a port, so a server moved off port 22
			// keeps its trusted key.
			err = verify(net.JoinHostPort(name, "22"), addr, key)
			otherPort = true
		}
		if errors.As(err, &unknown) && len(unknown.Want) == 0 {
			return &UnknownHostError{Host: host, Key: key}
		}
		if errors.As(err, &unknown) {
			return &ChangedHostError{Host: host, Key: key, Old: unknown.Want, otherPort: otherPort}
		}
		if err != nil {
			return fmt.Errorf("host key for %s rejected (%s): %w", host, ssh.FingerprintSHA256(key), err)
		}
		return nil
	}, nil
}

func preferredHostKeys(verify ssh.HostKeyCallback, address string, remote net.Addr, algorithms []string) []string {
	// knownhosts reports the saved keys for an address when an unrelated key is checked.
	probe, _ := ssh.NewPublicKey(make(ed25519.PublicKey, ed25519.PublicKeySize))
	var match *knownhosts.KeyError
	if !errors.As(verify(address, remote, probe), &match) || len(match.Want) == 0 {
		// For an unknown host, ask for Ed25519 first, as OpenSSH does, so the key
		// saved on first use is the one OpenSSH would have saved.
		ed25519First := func(a string) bool { return a == ssh.KeyAlgoED25519 || a == ssh.CertAlgoED25519v01 }
		sort.SliceStable(algorithms, func(i, j int) bool { return ed25519First(algorithms[i]) && !ed25519First(algorithms[j]) })
		return algorithms
	}
	wanted := make(map[string]bool, len(match.Want))
	for _, known := range match.Want {
		keyType := known.Key.Type()
		wanted[keyType] = true
		if keyType == ssh.KeyAlgoRSA {
			wanted[ssh.KeyAlgoRSASHA256] = true
			wanted[ssh.KeyAlgoRSASHA512] = true
		}
	}
	sort.SliceStable(algorithms, func(i, j int) bool {
		return wanted[algorithms[i]] && !wanted[algorithms[j]]
	})
	return algorithms
}

// authMethod sets *offered when the password reaches the server, so a failed
// handshake can be told apart from other errors.
func authMethod(ctx context.Context, o Options, l *login) (ssh.AuthMethod, io.Closer, error) {
	offered := l.offered
	switch {
	case o.KeyPath != "":
		p, err := localfs.ExpandHome(o.KeyPath)
		if err != nil {
			return nil, nil, err
		}
		key, err := readKey(p)
		if err != nil {
			return nil, nil, err
		}
		defer clear(key)
		signer, err := ssh.ParsePrivateKey(key)
		var locked *ssh.PassphraseMissingError
		if errors.As(err, &locked) {
			if o.Secret == "" {
				return nil, nil, ErrPassphraseRequired
			}
			pass := []byte(o.Secret)
			defer clear(pass)
			signer, err = ssh.ParsePrivateKeyWithPassphrase(key, pass)
			if errors.Is(err, x509.IncorrectPasswordError) {
				return nil, nil, ErrSecretRejected
			}
		}
		if err != nil {
			return nil, nil, fmt.Errorf("read private key: %w", err)
		}
		return ssh.PublicKeys(withCertificates(signer, p, l.certs)...), nil, nil
	case o.Secret != "":
		return ssh.PasswordCallback(func() (string, error) {
			*offered = true
			return o.Secret, nil
		}), nil, nil
	default:
		// Like OpenSSH: the agent's keys, then the identity files of the host.
		method, closer, err := keysAndAgent(ctx, l.keys, l.certs)
		if o.PromptForPassword && (err != nil || method == nil) {
			return nil, nil, nil
		}
		if err != nil {
			return nil, nil, err
		}
		if method == nil {
			return nil, nil, errors.New("no SSH key found: enter a key or password, add a key to ~/.ssh, or start ssh-agent")
		}
		return method, closer, nil
	}
}

func authentication(ctx context.Context, o Options, l *login) ([]ssh.AuthMethod, io.Closer, error) {
	method, socket, err := authMethod(ctx, o, l)
	if err != nil {
		return nil, nil, err
	}
	var methods []ssh.AuthMethod
	if method != nil {
		methods = append(methods, method)
	}
	if o.PromptForPassword && o.KeyPath == "" && o.Secret == "" {
		// The callback runs only if the verified server offers password login.
		methods = append(methods, ssh.PasswordCallback(func() (string, error) {
			return "", ErrPasswordRequired
		}))
	}
	return append(methods, keyboardInteractive(o, l)), socket, nil
}

func Dial(ctx context.Context, o Options) (*Connection, error) {
	home, err := userHome()
	if err != nil {
		return nil, err
	}
	cfg, err := loadSSHConfig(home)
	if err != nil {
		return nil, err
	}
	t, err := resolveTarget(o, cfg, home)
	if err != nil {
		return nil, err
	}
	verify, err := hostVerifier()
	if err != nil {
		return nil, err
	}
	connect, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	var offered bool
	l := &login{session: ctx, offered: &offered, keys: t.keys, certs: t.certs}
	auth, agentSocket, err := authentication(connect, o, l)
	if err != nil {
		return nil, err
	}
	if agentSocket != nil {
		defer agentSocket.Close()
	}
	var socket net.Conn
	closeJumps := func() {}
	switch {
	case t.command != "":
		socket, err = dialCommand(connect, t.command, t.address)
	case len(t.jumps) == 0:
		socket, err = (&net.Dialer{}).DialContext(connect, "tcp", t.address)
	default:
		socket, closeJumps, err = dialJumps(connect, cfg, home, verify, t.jumps, t.address)
	}
	if err != nil {
		return nil, err
	}
	l.socket = socket
	stop := context.AfterFunc(ctx, func() { _ = socket.Close(); closeJumps() })
	ok := false
	defer func() {
		if !ok {
			stop()
			_ = socket.Close()
			closeJumps()
		}
	}()

	deadline, _ := connect.Deadline()
	_ = socket.SetDeadline(deadline)
	transport, channels, requests, err := ssh.NewClientConn(socket, t.address, clientConfig(verify, t.address, socket, t.user, auth))
	if err != nil {
		if offered {
			return nil, fmt.Errorf("%w: %v", ErrSecretRejected, err)
		}
		return nil, err
	}
	_ = socket.SetDeadline(time.Time{})
	c := &Connection{ssh: ssh.NewClient(transport, channels, requests)}
	if !o.SkipSFTP {
		c.Files, c.Home, err = c.openSFTP(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Keep SSH usable when the server does not offer SFTP.
			err = fmt.Errorf("SFTP unavailable: %w", err)
		}
	}
	c.ConfigForwards = t.forwards
	c.env = append(t.env, o.Env...)
	if o.ForwardAgent || t.forwardAgent {
		c.forwardAgent = c.serveAgent() == nil
	}
	interval := t.keepalive
	if o.Keepalive != 0 {
		interval = o.Keepalive
	}
	if interval > 0 {
		go c.keepalive(interval, t.keepaliveMax)
	}
	ok = true
	return c, err
}

// keepalive asks the server for a reply every interval, as OpenSSH's
// ServerAliveInterval does, and closes the connection after max intervals
// in a row without one. It ends with the connection.
func (c *Connection) keepalive(interval time.Duration, max int) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	replies := make(chan error, max+1)
	missed := 0
	for range ticker.C {
		go func() {
			// Servers answer an unknown request with a failure, which still proves they are alive.
			_, _, err := c.ssh.SendRequest("keepalive@openssh.com", true, nil)
			replies <- err
		}()
		select {
		case err := <-replies:
			if err != nil {
				return
			}
			missed = 0
		case <-time.After(interval):
			if missed++; missed >= max {
				c.stalled.Store(true)
				_ = c.ssh.Close()
				return
			}
		}
	}
}

// openTimeout bounds opening a channel on a connection that is already up. Tests shorten it.
var openTimeout = 15 * time.Second

// OpenSFTP opens another SFTP channel, as after the last one failed.
func (c *Connection) OpenSFTP() (*sftp.Client, string, error) {
	return c.openSFTP(context.Background())
}

// openSession opens a session channel and runs setup on it. When that takes
// longer than openTimeout only the channel is given up: the connection's other
// channels go on. setup may still be running then, so callers must not touch
// what it sets after an error.
func (c *Connection) openSession(ctx context.Context, setup func(*ssh.Session) error) (*ssh.Session, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, openTimeout, fmt.Errorf("the server did not answer within %s", openTimeout))
	defer cancel()
	type result struct {
		session *ssh.Session
		err     error
	}
	opened := make(chan result) // unbuffered, so a session is either taken or closed
	go func() {
		session, err := c.ssh.NewSession()
		if err == nil {
			// Closing ends a setup that waits, and frees the channel on the server.
			stop := context.AfterFunc(ctx, func() { _ = session.Close() })
			err = setup(session)
			if stop(); err != nil {
				_ = session.Close()
			}
		}
		select {
		case opened <- result{session, err}:
		case <-ctx.Done():
			if session != nil {
				_ = session.Close()
			}
		}
	}()
	select {
	case r := <-opened:
		if r.err != nil {
			return nil, r.err
		}
		return r.session, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func (c *Connection) openSFTP(ctx context.Context) (*sftp.Client, string, error) {
	var files *sftp.Client
	var home string
	_, err := c.openSession(ctx, func(session *ssh.Session) error {
		in, err := session.StdinPipe()
		if err != nil {
			return err
		}
		out, err := session.StdoutPipe()
		if err != nil {
			return err
		}
		if err := session.RequestSubsystem("sftp"); err != nil {
			return err
		}
		if files, err = sftp.New(in, out, session); err != nil {
			return err
		}
		home, err = files.RealPath(".")
		return err
	})
	if err != nil {
		return nil, "", err
	}
	return files, home, nil
}

// Wait blocks until the connection ends and says why.
func (c *Connection) Wait() error {
	err := c.ssh.Wait()
	if c.stalled.Load() {
		return ErrServerStopped
	}
	return err
}
