package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

type Forward struct {
	local  string
	target string
}

func NewForward(localPort, host, remotePort string) (Forward, error) {
	local, err := parsePort(localPort)
	if err != nil {
		return Forward{}, fmt.Errorf("local port: %w", err)
	}
	target, err := parsePort(remotePort)
	if err != nil {
		return Forward{}, fmt.Errorf("remote port: %w", err)
	}
	host, ok := parseHost(host)
	if !ok {
		return Forward{}, errors.New("enter a valid destination host, without the port")
	}
	return Forward{
		local:  net.JoinHostPort("127.0.0.1", local),
		target: net.JoinHostPort(host, target),
	}, nil
}

type Tunnel struct {
	forward  Forward
	listener *net.TCPListener
	ctx      context.Context
	cancel   context.CancelFunc
	conn     *Connection
}

func (c *Connection) ListenForward(ctx context.Context, forward Forward) (*Tunnel, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", forward.local)
	if err != nil {
		return nil, fmt.Errorf("open local port: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	t := &Tunnel{forward: forward, listener: listener.(*net.TCPListener), ctx: ctx, cancel: cancel, conn: c}
	return t, nil
}

// Forward is what the tunnel forwards, to open it again on a new connection.
func (t *Tunnel) Forward() Forward { return t.forward }

// String shows the address the tunnel listens on and its destination. Before it
// listens, it shows the local address it was configured with.
func (t *Tunnel) String() string {
	if t.listener == nil {
		return t.forward.local + " → " + t.forward.target
	}
	return t.listener.Addr().String() + " → " + t.forward.target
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
		local, err := t.listener.AcceptTCP()
		if err != nil {
			if t.ctx.Err() != nil {
				return nil
			}
			return err
		}
		go t.relay(local)
	}
}

func (t *Tunnel) relay(local net.Conn) {
	defer local.Close()
	dial, cancel := context.WithTimeout(t.ctx, 10*time.Second)
	target, err := t.conn.ssh.DialContext(dial, "tcp", t.forward.target)
	cancel()
	if err != nil {
		return
	}
	closeBoth := func() {
		_ = local.Close()
		_ = target.Close()
	}
	stop := context.AfterFunc(t.ctx, closeBoth)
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
