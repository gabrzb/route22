package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Forward struct {
	local  string
	target string
}

func NewForward(localPort, host, remotePort string) (Forward, error) {
	local, err := forwardPort(localPort)
	if err != nil {
		return Forward{}, fmt.Errorf("porta local: %w", err)
	}
	target, err := forwardPort(remotePort)
	if err != nil {
		return Forward{}, fmt.Errorf("porta remota: %w", err)
	}
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if host == "" || strings.ContainsAny(host, "/\\[]") ||
		strings.ContainsFunc(host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return Forward{}, errors.New("informe um host de destino válido")
	}
	if strings.Contains(host, ":") {
		if addr, err := netip.ParseAddr(host); err != nil || !addr.Is6() {
			return Forward{}, errors.New("informe o host de destino sem a porta")
		}
	}
	return Forward{
		local:  net.JoinHostPort("127.0.0.1", local),
		target: net.JoinHostPort(host, target),
	}, nil
}

func forwardPort(value string) (string, error) {
	port, err := strconv.ParseUint(strings.TrimSpace(value), 10, 16)
	if err != nil || port == 0 {
		return "", errors.New("informe um número entre 1 e 65535")
	}
	return strconv.FormatUint(port, 10), nil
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
		return nil, fmt.Errorf("abrir porta local: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	t := &Tunnel{forward: forward, listener: listener.(*net.TCPListener), ctx: ctx, cancel: cancel, conn: c}
	return t, nil
}

func (t *Tunnel) String() string {
	return t.listener.Addr().String() + " → " + t.forward.target
}

func (t *Tunnel) Close() {
	t.cancel()
	_ = t.listener.Close()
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
