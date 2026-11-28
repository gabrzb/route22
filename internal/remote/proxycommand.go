package remote

import (
	"context"
	"errors"
	"io"
	"net"
	"os/exec"
	"sync"
	"time"
)

// commandConn is the connection a ProxyCommand provides on its standard
// input and output, as OpenSSH uses it.
type commandConn struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    io.ReadCloser
	remote proxyAddr
	close  sync.Once
	err    error
}

// proxyAddr names the destination, so host keys are checked against it.
type proxyAddr string

func (a proxyAddr) Network() string { return "proxycommand" }
func (a proxyAddr) String() string  { return string(a) }

// dialCommand starts command with the system's shell and connects through
// it. The command ends when the connection closes or ctx ends first.
func dialCommand(ctx context.Context, command, address string) (net.Conn, error) {
	cmd := shellCommand(command)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &commandConn{cmd: cmd, in: in, out: out, remote: proxyAddr(address)}
	if ctx.Err() != nil {
		_ = c.Close()
		return nil, ctx.Err()
	}
	// Deadlines close the command, as for other connections without them.
	return &timedConn{Conn: c}, nil
}

func (c *commandConn) Read(p []byte) (int, error)  { return c.out.Read(p) }
func (c *commandConn) Write(p []byte) (int, error) { return c.in.Write(p) }

// Close ends the command: closing its input lets it exit, and it is killed
// if it does not soon.
func (c *commandConn) Close() error {
	c.close.Do(func() {
		c.err = c.in.Close()
		done := make(chan struct{})
		go func() { _ = c.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Second):
			_ = c.cmd.Process.Kill()
			<-done
		}
		if errors.Is(c.err, io.ErrClosedPipe) {
			c.err = nil
		}
	})
	return c.err
}

func (c *commandConn) LocalAddr() net.Addr              { return proxyAddr("local") }
func (c *commandConn) RemoteAddr() net.Addr             { return c.remote }
func (c *commandConn) SetDeadline(time.Time) error      { return nil }
func (c *commandConn) SetReadDeadline(time.Time) error  { return nil }
func (c *commandConn) SetWriteDeadline(time.Time) error { return nil }
