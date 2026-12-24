package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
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
	stderr stderrTail // read only once the command has ended
	close  sync.Once
	err    error
}

// maxStderr is how much of what a command last said is kept.
const maxStderr = 1 << 10

// stderrTail keeps the end of a command's error output, which says why it failed.
type stderrTail struct{ data []byte }

func (s *stderrTail) Write(p []byte) (int, error) {
	s.data = append(s.data, p...)
	s.data = append([]byte(nil), s.data[max(0, len(s.data)-maxStderr):]...)
	return len(p), nil
}

// lastLine is the last line with text.
func (s *stderrTail) lastLine() string {
	text := strings.TrimSpace(string(s.data))
	return strings.TrimSpace(text[strings.LastIndexByte(text, '\n')+1:])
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
	c := &commandConn{cmd: cmd, in: in, out: out, remote: proxyAddr(address)}
	cmd.Stderr = &c.stderr
	// A process left in the background, such as ssh's ControlPersist, may hold
	// the error output open after the command ends.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		_ = c.Close()
		return nil, ctx.Err()
	}
	// Deadlines close the command, as for other connections without them.
	return &timedConn{Conn: c}, nil
}

// Read says why the command ended, when it ended by itself with a message.
func (c *commandConn) Read(p []byte) (int, error) {
	n, err := c.out.Read(p)
	if n == 0 && errors.Is(err, io.EOF) {
		_ = c.Close()
		if line := c.stderr.lastLine(); line != "" {
			return 0, fmt.Errorf("ProxyCommand: %s", line)
		}
	}
	return n, err
}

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
