package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// ForwardKind is the kind of a tunnel, named by its ssh option.
type ForwardKind byte

const (
	LocalForward   ForwardKind = 'L' // a local port reaches a host through the server
	RemoteForward  ForwardKind = 'R' // a port on the server reaches a host from here
	DynamicForward ForwardKind = 'D' // a local SOCKS5 proxy reaches any host through the server
)

// Forward is a tunnel, as ssh -L, -R and -D describe it.
type Forward struct {
	Kind   ForwardKind
	listen string // host:port it listens on: here for L and D, on the server for R
	target string // host:port it connects to; empty for D, whose clients name it
}

// dialTimeout bounds reaching a tunnel's destination.
const dialTimeout = 10 * time.Second

// ParseForward reads a tunnel the way ssh takes it: "L [bind:]port:host:hostport",
// "R [bind:]port:host:hostport" or "D [bind:]port". Without a bind address a
// tunnel listens on loopback only; "*" listens on every address.
func ParseForward(spec string) (Forward, error) {
	kind, rest, _ := strings.Cut(strings.TrimSpace(spec), " ")
	if len(kind) != 1 {
		return Forward{}, fmt.Errorf("%q: start with L, R or D, as in L 8080:localhost:80", spec)
	}
	f := Forward{Kind: ForwardKind(strings.ToUpper(kind)[0])}
	parts, err := splitColons(strings.TrimSpace(rest))
	if err != nil {
		return Forward{}, fmt.Errorf("%q: %w", spec, err)
	}
	switch f.Kind {
	case LocalForward, RemoteForward:
		if len(parts) == 3 {
			parts = append([]string{""}, parts...)
		}
		if len(parts) != 4 {
			return Forward{}, fmt.Errorf("%q: use %c [bind:]port:host:hostport", spec, f.Kind)
		}
		host, ok := parseHost(parts[2])
		if !ok {
			return Forward{}, fmt.Errorf("%q: %q is not a valid destination host", spec, parts[2])
		}
		port, err := parsePort(parts[3])
		if err != nil {
			return Forward{}, fmt.Errorf("%q: destination port: %w", spec, err)
		}
		f.target = net.JoinHostPort(host, port)
	case DynamicForward:
		if len(parts) == 1 {
			parts = append([]string{""}, parts...)
		}
		if len(parts) != 2 {
			return Forward{}, fmt.Errorf("%q: use D [bind:]port", spec)
		}
	default:
		return Forward{}, fmt.Errorf("%q: start with L, R or D, as in L 8080:localhost:80", spec)
	}
	bind := parts[0]
	switch bind {
	case "":
		bind = "127.0.0.1"
	case "*":
		bind = "0.0.0.0"
	default:
		var ok bool
		if bind, ok = parseHost(bind); !ok {
			return Forward{}, fmt.Errorf("%q: %q is not a valid bind address", spec, parts[0])
		}
	}
	port, err := parsePort(parts[1])
	if err != nil {
		return Forward{}, fmt.Errorf("%q: listening port: %w", spec, err)
	}
	f.listen = net.JoinHostPort(bind, port)
	return f, nil
}

// splitColons splits at colons outside brackets, so [::1]:22 stays one address.
func splitColons(s string) ([]string, error) {
	var parts []string
	depth, start := 0, 0
	for i, r := range s {
		switch {
		case r == '[':
			depth++
		case r == ']':
			depth--
		case r == ':' && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
		if depth < 0 || depth > 1 {
			return nil, errors.New("unbalanced brackets")
		}
	}
	if depth != 0 {
		return nil, errors.New("unbalanced brackets")
	}
	return append(parts, s[start:]), nil
}

// Spec is the forward in the form ParseForward reads, to save it.
func (f Forward) Spec() string {
	if f.Kind == DynamicForward {
		return string(f.Kind) + " " + f.listen
	}
	return string(f.Kind) + " " + f.listen + ":" + f.target
}

type Tunnel struct {
	forward  Forward
	listener net.Listener
	ctx      context.Context
	cancel   context.CancelFunc
	conn     *Connection
}

// ListenForward opens the tunnel's listening port, here or, for a remote
// forward, on the server, which may refuse addresses other than loopback.
func (c *Connection) ListenForward(ctx context.Context, forward Forward) (*Tunnel, error) {
	var listener net.Listener
	var err error
	if forward.Kind == RemoteForward {
		var addr *net.TCPAddr
		if addr, err = net.ResolveTCPAddr("tcp", forward.listen); err == nil {
			listener, err = c.ssh.ListenTCP(addr)
		}
		if err != nil {
			return nil, fmt.Errorf("open the port on the server: %w", err)
		}
	} else if listener, err = (&net.ListenConfig{}).Listen(ctx, "tcp", forward.listen); err != nil {
		return nil, fmt.Errorf("open local port: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	return &Tunnel{forward: forward, listener: listener, ctx: ctx, cancel: cancel, conn: c}, nil
}

// Forward is what the tunnel forwards, to open it again on a new connection.
func (t *Tunnel) Forward() Forward { return t.forward }

// String shows where the tunnel listens and where it leads. Once it listens,
// the address is the one it got, such as the port picked for port 0.
func (t *Tunnel) String() string {
	listen := t.forward.listen
	if t.listener != nil {
		listen = t.listener.Addr().String()
	}
	switch t.forward.Kind {
	case RemoteForward:
		return "server " + listen + " → " + t.forward.target
	case DynamicForward:
		return listen + " → SOCKS5 proxy"
	}
	return listen + " → " + t.forward.target
}

// Close stops the tunnel. It is safe on a tunnel that never listened.
func (t *Tunnel) Close() {
	if t.cancel != nil {
		t.cancel()
	}
	if t.listener != nil {
		_ = t.listener.Close()
	}
}

func (t *Tunnel) Serve() error {
	defer t.Close()
	stop := context.AfterFunc(t.ctx, func() { _ = t.listener.Close() })
	defer stop()
	for {
		local, err := t.listener.Accept()
		if err != nil {
			if t.ctx.Err() != nil {
				return nil
			}
			return err
		}
		go t.handle(local)
	}
}

// handle connects one accepted connection to the tunnel's destination.
func (t *Tunnel) handle(local net.Conn) {
	defer local.Close()
	dial, cancel := context.WithTimeout(t.ctx, dialTimeout)
	defer cancel()
	var target net.Conn
	var err error
	switch t.forward.Kind {
	case RemoteForward:
		target, err = (&net.Dialer{}).DialContext(dial, "tcp", t.forward.target)
	case DynamicForward:
		target, err = t.socks(dial, local)
	default:
		target, err = t.conn.ssh.DialContext(dial, "tcp", t.forward.target)
	}
	if err != nil {
		return
	}
	relay(t.ctx, local, target)
}

// socks reads a SOCKS5 request and dials its destination through the server.
func (t *Tunnel) socks(ctx context.Context, local net.Conn) (net.Conn, error) {
	deadline, _ := ctx.Deadline()
	_ = local.SetDeadline(deadline)
	defer local.SetDeadline(time.Time{})
	address, err := socksRequest(local)
	if err != nil {
		return nil, err
	}
	target, err := t.conn.ssh.DialContext(ctx, "tcp", address)
	if err != nil {
		socksReply(local, socksHostUnreachable)
		return nil, err
	}
	socksReply(local, socksSucceeded)
	return target, nil
}

// relay copies both ways until either side ends or ctx does, passing on a
// half close so protocols that finish their request that way still work.
func relay(ctx context.Context, local, target net.Conn) {
	closeBoth := func() {
		_ = local.Close()
		_ = target.Close()
	}
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()
	defer closeBoth()

	copyStream := func(dst io.Writer, src io.Reader) {
		if _, err := io.Copy(dst, src); err != nil {
			closeBoth()
			return
		}
		if half, ok := dst.(interface{ CloseWrite() error }); ok {
			if err := half.CloseWrite(); err != nil {
				closeBoth()
			}
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		copyStream(target, local)
	}()
	copyStream(local, target)
	<-done
}
