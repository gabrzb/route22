package remote

import (
	"context"
	"errors"
	"io"
	"time"

	"golang.org/x/crypto/ssh"
)

type shellSize struct{ width, height int }

// Shell is an interactive SSH channel with a server-side PTY.
type Shell struct {
	output *io.PipeReader
	input  chan string
	size   chan shellSize
	done   chan struct{}
}

func (c *Connection) OpenShell(ctx context.Context, width, height int) (*Shell, error) {
	c.Deadline(time.Now().Add(15 * time.Second))
	defer c.Deadline(time.Time{})

	session, err := c.ssh.NewSession()
	if err != nil {
		return nil, err
	}
	input, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	if err := session.RequestPty("xterm", height, width, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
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
	stop := context.AfterFunc(ctx, func() {
		_ = reader.Close()
		_ = session.Close()
	})
	go func() {
		err := session.Wait()
		stop()
		_ = writer.CloseWithError(err)
		close(s.done)
	}()
	go s.send(session, input)
	return s, nil
}

func (s *Shell) Read(p []byte) (int, error) { return s.output.Read(p) }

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
		return errors.New("terminal ocupado: fila de entrada cheia")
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
