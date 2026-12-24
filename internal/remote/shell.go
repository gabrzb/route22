package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

type shellSize struct{ width, height int }

type Shell struct {
	output *io.PipeReader
	input  chan string
	size   chan shellSize
	done   chan struct{}
	close  func()
}

func (c *Connection) OpenShell(ctx context.Context, width, height int) (*Shell, error) {
	c.deadline(time.Now().Add(openTimeout))
	defer c.deadline(time.Time{})

	session, err := c.ssh.NewSession()
	var refused *ssh.OpenChannelError
	if errors.As(err, &refused) {
		return nil, fmt.Errorf("the server refused another terminal on this connection (%s); OpenSSH limits them with MaxSessions", refused.Message)
	}
	if err != nil {
		return nil, err
	}
	input, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	for _, kv := range c.env {
		// A server that refuses a name, as AcceptEnv decides, still opens the terminal.
		name, value, _ := strings.Cut(kv, "=")
		_ = session.Setenv(name, value)
	}
	if c.forwardAgent {
		// A server that refuses it still opens the terminal, as with ssh -A.
		_ = agent.RequestAgentForwarding(session)
	}
	if err := session.RequestPty("xterm-256color", height, width, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
		_ = session.Close()
		return nil, err
	}
	reader, writer := io.Pipe()
	session.Stdout, session.Stderr = writer, writer
	if err := session.Shell(); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		_ = session.Close()
		return nil, err
	}

	s := &Shell{output: reader, input: make(chan string, 128), size: make(chan shellSize, 1), done: make(chan struct{})}
	s.close = func() {
		_ = reader.Close()
		_ = session.Close()
	}
	stop := context.AfterFunc(ctx, s.close)
	go func() {
		err := session.Wait()
		// A shell exits with the status of its last command, which is no failure
		// of the terminal. One ended by a signal still says so.
		var exit *ssh.ExitError
		if errors.As(err, &exit) && exit.Signal() == "" {
			err = nil
		}
		stop()
		_ = writer.CloseWithError(err)
		close(s.done)
	}()
	go s.send(session, input)
	return s, nil
}

func (s *Shell) Read(p []byte) (int, error) { return s.output.Read(p) }

// Close ends the remote shell and its channel, leaving the connection open.
// Read then returns an error.
func (s *Shell) Close() { s.close() }

func (s *Shell) Send(text string) error {
	if text == "" {
		return nil
	}
	select {
	case <-s.done:
		return io.ErrClosedPipe
	default:
	}
	select {
	case s.input <- text:
		return nil
	default:
		return errors.New("terminal busy: input queue is full")
	}
}

// Resize replaces any pending size so the PTY receives the current dimensions.
func (s *Shell) Resize(width, height int) {
	select {
	case <-s.size:
	default:
	}
	s.size <- shellSize{width, height}
}

func (s *Shell) send(session *ssh.Session, input io.Writer) {
	for {
		select {
		case <-s.done:
			return
		case size := <-s.size:
			if session.WindowChange(size.height, size.width) != nil {
				return
			}
		case text := <-s.input:
			if _, err := io.WriteString(input, text); err != nil {
				return
			}
		}
	}
}
