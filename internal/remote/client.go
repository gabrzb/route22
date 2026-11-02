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
	"time"
	"unicode"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"

	"ssh-client/internal/sftp"
)

type Options struct {
	Host, Port, User, KeyPath, Secret string
	PromptForPassword                 bool
	SkipSFTP                          bool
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
	socket net.Conn
	ssh    *ssh.Client
	Files  *sftp.Client
	Home   string
}

func (o Options) Address() (string, error) {
	host, ok := parseHost(o.Host)
	if !ok || o.User == "" {
		return "", errors.New("enter a valid host and user")
	}
	port, err := parsePort(o.Port)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, port), nil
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

func ExpandHome(p string) (string, error) {
	rest, ok := strings.CutPrefix(p, "~")
	if ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	return p, nil
}

var errNoAgent = errors.New("ssh-agent unavailable")

func dialAgentSocket(ctx context.Context, p string) (io.ReadWriteCloser, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", p)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline)
	}
	return c, nil
}

func hostVerifier() (ssh.HostKeyCallback, error) {
	home, err := os.UserHomeDir()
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
		if name, port, splitErr := net.SplitHostPort(host); errors.As(err, &unknown) && len(unknown.Want) == 0 && splitErr == nil && port != "22" {
			// Like OpenSSH, a host with no entry for its own port is checked
			// against its entry without a port, so a server moved off port 22
			// keeps its trusted key.
			err = verify(net.JoinHostPort(name, "22"), addr, key)
		}
		if errors.As(err, &unknown) && len(unknown.Want) == 0 {
			return &UnknownHostError{Host: host, Key: key}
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
func authMethod(ctx context.Context, o Options, offered *bool) (ssh.AuthMethod, io.Closer, error) {
	switch {
	case o.KeyPath != "":
		p, err := ExpandHome(o.KeyPath)
		if err != nil {
			return nil, nil, err
		}
		file, _, err := openRegular(p)
		if err != nil {
			return nil, nil, err
		}
		defer file.Close()
		const limit = 1 << 20
		key, err := io.ReadAll(io.LimitReader(file, limit+1))
		defer clear(key)
		if err != nil {
			return nil, nil, err
		}
		if len(key) > limit {
			return nil, nil, errors.New("private key file is larger than 1 MiB")
		}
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
		return ssh.PublicKeys(signer), nil, nil
	case o.Secret != "":
		return ssh.PasswordCallback(func() (string, error) {
			*offered = true
			return o.Secret, nil
		}), nil, nil
	default:
		c, err := dialAgent(ctx)
		if err != nil {
			if o.PromptForPassword {
				return nil, nil, nil
			}
			if errors.Is(err, errNoAgent) {
				return nil, nil, errors.New("enter a key or password, or start ssh-agent")
			}
			return nil, nil, fmt.Errorf("connect to ssh-agent: %w", err)
		}
		return ssh.PublicKeysCallback(agent.NewClient(c).Signers), c, nil
	}
}

func authentication(ctx context.Context, o Options, l *login) ([]ssh.AuthMethod, io.Closer, error) {
	method, socket, err := authMethod(ctx, o, l.offered)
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
	address, err := o.Address()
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
	l := &login{session: ctx, offered: &offered}
	auth, agentSocket, err := authentication(connect, o, l)
	if err != nil {
		return nil, err
	}
	if agentSocket != nil {
		defer agentSocket.Close()
	}
	socket, err := (&net.Dialer{}).DialContext(connect, "tcp", address)
	if err != nil {
		return nil, err
	}
	l.socket = socket
	stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
	ok := false
	defer func() {
		if !ok {
			stop()
			_ = socket.Close()
		}
	}()

	deadline, _ := connect.Deadline()
	_ = socket.SetDeadline(deadline)
	algorithms := ssh.SupportedAlgorithms()
	config := &ssh.ClientConfig{
		Config: ssh.Config{
			KeyExchanges: algorithms.KeyExchanges,
			Ciphers:      algorithms.Ciphers,
			MACs:         algorithms.MACs,
		},
		HostKeyAlgorithms: preferredHostKeys(verify, address, socket.RemoteAddr(), algorithms.HostKeys),
		User:              o.User,
		HostKeyCallback:   verify,
		Auth:              auth,
	}
	transport, channels, requests, err := ssh.NewClientConn(socket, address, config)
	if err != nil && offered {
		return nil, fmt.Errorf("%w: %v", ErrSecretRejected, err)
	}
	if err != nil {
		return nil, err
	}
	c := &Connection{socket: socket, ssh: ssh.NewClient(transport, channels, requests)}
	if !o.SkipSFTP {
		c.Files, c.Home, err = c.OpenSFTP()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Keep SSH usable when the server does not offer SFTP.
			err = fmt.Errorf("SFTP unavailable: %w", err)
		}
	}
	_ = socket.SetDeadline(time.Time{})
	ok = true
	return c, err
}

func (c *Connection) OpenSFTP() (*sftp.Client, string, error) {
	session, err := c.ssh.NewSession()
	if err != nil {
		return nil, "", err
	}
	ok := false
	defer func() {
		if !ok {
			_ = session.Close()
		}
	}()
	in, err := session.StdinPipe()
	if err != nil {
		return nil, "", err
	}
	out, err := session.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err := session.RequestSubsystem("sftp"); err != nil {
		return nil, "", err
	}
	files, err := sftp.New(in, out, session)
	if err != nil {
		return nil, "", err
	}
	home, err := files.RealPath(".")
	if err != nil {
		return nil, "", err
	}
	ok = true
	return files, home, nil
}

func (c *Connection) Deadline(t time.Time) { _ = c.socket.SetDeadline(t) }

func (c *Connection) Wait() error { return c.ssh.Wait() }
