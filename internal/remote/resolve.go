package remote

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// defaultKeys are the identity files OpenSSH offers when none is named.
var defaultKeys = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

// target is where and how to connect once ~/.ssh/config applies: what the user
// typed wins, then the configuration, then OpenSSH's defaults.
type target struct {
	address string   // host:port, as known_hosts checks it
	user    string   // the account on the server
	keys    []string // identity files to offer when the user named no key
	jumps   []string // ProxyJump hosts, in order
	// keepalive is ServerAliveInterval, 0 when off, and keepaliveMax ServerAliveCountMax.
	keepalive    time.Duration
	keepaliveMax int
	forwardAgent bool      // ForwardAgent yes
	forwards     []Forward // LocalForward, RemoteForward and DynamicForward
	env          []string  // SendEnv's local variables, then SetEnv's
}

const (
	defaultKeepalive    = 15 * time.Second
	defaultKeepaliveMax = 3
)

func resolveTarget(o Options, cfg *sshConfig, home string) (target, error) {
	alias, ok := parseHost(o.Host)
	if !ok {
		return target{}, errors.New("enter a valid host")
	}
	h := cfg.lookup(alias)
	if h.ProxyCommand != "" && !strings.EqualFold(h.ProxyCommand, "none") {
		return target{}, fmt.Errorf("~/.ssh/config sets ProxyCommand for %s, which Route22 does not support; use ProxyJump instead", alias)
	}
	host := alias
	if h.HostName != "" {
		expanded, err := expandTokens(h.HostName, map[byte]string{'h': alias}, home)
		if err != nil {
			return target{}, err
		}
		if host, ok = parseHost(expanded); !ok {
			return target{}, fmt.Errorf("~/.ssh/config sets an invalid HostName for %s", alias)
		}
	}
	port, err := parsePort(cmp.Or(strings.TrimSpace(o.Port), h.Port, "22"))
	if err != nil {
		return target{}, err
	}
	user := cmp.Or(strings.TrimSpace(o.User), h.User, localUser())
	if user == "" {
		return target{}, errors.New("enter a user")
	}
	t := target{address: net.JoinHostPort(host, port), user: user, keepalive: defaultKeepalive, keepaliveMax: defaultKeepaliveMax}
	t.forwardAgent = strings.EqualFold(h.value("forwardagent"), "yes")
	t.env = configEnv(h)
	for _, kind := range []ForwardKind{LocalForward, RemoteForward, DynamicForward} {
		keyword := map[ForwardKind]string{LocalForward: "localforward", RemoteForward: "remoteforward", DynamicForward: "dynamicforward"}[kind]
		for _, args := range h.lists[keyword] {
			// LocalForward [bind:]port host:hostport is the -L form with a space.
			f, err := ParseForward(string(kind) + " " + strings.Join(args, ":"))
			if err != nil {
				return target{}, fmt.Errorf("~/.ssh/config: %w", err)
			}
			t.forwards = append(t.forwards, f)
		}
	}
	if v := h.value("serveraliveinterval"); v != "" {
		seconds, err := strconv.Atoi(v)
		if err != nil || seconds < 0 {
			return target{}, fmt.Errorf("~/.ssh/config sets an invalid ServerAliveInterval for %s", alias)
		}
		t.keepalive = time.Duration(seconds) * time.Second
	}
	if v := h.value("serveralivecountmax"); v != "" {
		count, err := strconv.Atoi(v)
		if err != nil || count < 1 {
			return target{}, fmt.Errorf("~/.ssh/config sets an invalid ServerAliveCountMax for %s", alias)
		}
		t.keepaliveMax = count
	}
	tokens := map[byte]string{'h': host, 'p': port, 'r': user, 'u': localUser(), 'd': home}
	for _, file := range h.IdentityFiles {
		expanded, err := expandTokens(file, tokens, home)
		if err != nil {
			return target{}, err
		}
		t.keys = append(t.keys, expanded)
	}
	if len(h.IdentityFiles) == 0 {
		for _, name := range defaultKeys {
			t.keys = append(t.keys, filepath.Join(home, ".ssh", name))
		}
	}
	if h.ProxyJump != "" && !strings.EqualFold(h.ProxyJump, "none") {
		for _, jump := range strings.Split(h.ProxyJump, ",") {
			if jump = strings.TrimSpace(jump); jump != "" {
				t.jumps = append(t.jumps, jump)
			}
		}
	}
	return t, nil
}

// parseJump reads a ProxyJump host: [user@]host[:port], with IPv6 in brackets.
func parseJump(spec string) Options {
	var o Options
	spec = strings.TrimPrefix(spec, "ssh://")
	if i := strings.LastIndex(spec, "@"); i >= 0 {
		o.User, spec = spec[:i], spec[i+1:]
	}
	if host, port, err := net.SplitHostPort(spec); err == nil {
		o.Host, o.Port = host, port
	} else {
		o.Host = spec
	}
	return o
}

// fileSigners loads the identity files that exist and need no passphrase.
// Others are skipped, as an encrypted key needs its passphrase typed in the
// Private key field.
func fileSigners(paths []string) []ssh.Signer {
	var signers []ssh.Signer
	for _, p := range paths {
		data, err := readKey(p)
		if err != nil {
			continue
		}
		if signer, err := ssh.ParsePrivateKey(data); err == nil {
			signers = append(signers, signer)
		}
		clear(data)
	}
	return signers
}

// keysAndAgent offers the agent's keys, then the identity files. It returns
// nil when there are none.
func keysAndAgent(ctx context.Context, keys []string) (ssh.AuthMethod, io.Closer, error) {
	files := fileSigners(keys)
	conn, agentErr := dialAgent(ctx)
	if conn == nil && len(files) == 0 {
		if agentErr != nil && !errors.Is(agentErr, errNoAgent) {
			return nil, nil, fmt.Errorf("connect to ssh-agent: %w", agentErr)
		}
		return nil, nil, nil
	}
	var closer io.Closer
	if conn != nil {
		closer = conn
	}
	return ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
		var signers []ssh.Signer
		if conn != nil {
			if fromAgent, err := agent.NewClient(conn).Signers(); err == nil {
				signers = append(signers, fromAgent...)
			}
		}
		return append(signers, files...), nil
	}), closer, nil
}

// dialJumps connects through each ProxyJump host in turn and opens a channel
// to address from the last one. Jump hosts sign in with the agent or their
// identity files; their keys are checked like any server's.
func dialJumps(connect context.Context, cfg *sshConfig, home string, verify ssh.HostKeyCallback,
	jumps []string, address string) (_ net.Conn, _ func(), err error) {
	var clients []*ssh.Client
	closeAll := func() {
		for i := len(clients) - 1; i >= 0; i-- {
			_ = clients[i].Close()
		}
	}
	defer func() {
		if err != nil {
			closeAll()
		}
	}()
	next := func(addr string) (net.Conn, error) {
		if len(clients) == 0 {
			return (&net.Dialer{}).DialContext(connect, "tcp", addr)
		}
		conn, err := clients[len(clients)-1].DialContext(connect, "tcp", addr)
		if err != nil {
			return nil, err
		}
		return &timedConn{Conn: conn}, nil
	}
	deadline, _ := connect.Deadline()
	hop := func(spec string) (*ssh.Client, error) {
		jump, err := resolveTarget(parseJump(spec), cfg, home)
		if err != nil {
			return nil, err
		}
		auth, agentConn, err := keysAndAgent(connect, jump.keys)
		if err == nil && auth == nil {
			err = errors.New("no SSH key found; jump hosts sign in with ssh-agent or a key in ~/.ssh")
		}
		if err != nil {
			return nil, err
		}
		if agentConn != nil {
			defer agentConn.Close()
		}
		conn, err := next(jump.address)
		if err != nil {
			return nil, err
		}
		_ = conn.SetDeadline(deadline)
		transport, channels, requests, err := ssh.NewClientConn(conn, jump.address,
			clientConfig(verify, jump.address, conn, jump.user, []ssh.AuthMethod{auth}))
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		return ssh.NewClient(transport, channels, requests), nil
	}
	for _, spec := range jumps {
		client, err := hop(spec)
		if err != nil {
			return nil, nil, fmt.Errorf("jump host %s: %w", spec, err)
		}
		clients = append(clients, client)
	}
	conn, err := next(address)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s through the jump host: %w", address, err)
	}
	return conn, closeAll, nil
}

// timedConn gives a channel through a jump host the deadlines it lacks, by
// closing it when the deadline passes. Handshakes and shell opening rely on them.
type timedConn struct {
	net.Conn
	mu    sync.Mutex
	timer *time.Timer
}

func (c *timedConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if !t.IsZero() {
		c.timer = time.AfterFunc(time.Until(t), func() { _ = c.Conn.Close() })
	}
	return nil
}

func (c *timedConn) SetReadDeadline(t time.Time) error  { return c.SetDeadline(t) }
func (c *timedConn) SetWriteDeadline(t time.Time) error { return c.SetDeadline(t) }

// userHome is the folder holding ~/.ssh. Tests point it elsewhere.
var userHome = os.UserHomeDir

// configEnv lists the variables ~/.ssh/config sends: the local ones whose
// names match a SendEnv pattern, then those SetEnv sets.
func configEnv(h hostConfig) []string {
	var env []string
	for _, patterns := range h.lists["sendenv"] {
		for _, pattern := range patterns {
			for _, kv := range os.Environ() {
				if name, _, _ := strings.Cut(kv, "="); name != "" {
					if ok, _ := path.Match(pattern, name); ok {
						env = append(env, kv)
					}
				}
			}
		}
	}
	for _, values := range h.lists["setenv"] {
		for _, kv := range values {
			if strings.Contains(kv, "=") {
				env = append(env, kv)
			}
		}
	}
	return env
}
