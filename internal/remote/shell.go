package remote

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/muesli/cancelreader"
	"golang.org/x/term"
)

// Shell implements Bubble Tea's ExecCommand so the SSH channel owns the terminal
// until the remote shell exits.
type Shell struct {
	Connection *Connection
	in         io.Reader
	out        io.Writer
	errOut     io.Writer
}

func (s *Shell) SetStdin(r io.Reader)  { s.in = r }
func (s *Shell) SetStdout(w io.Writer) { s.out = w }
func (s *Shell) SetStderr(w io.Writer) { s.errOut = w }

func (s *Shell) Run() error {
	terminal, ok := s.in.(*os.File)
	if !ok || !term.IsTerminal(int(terminal.Fd())) {
		return errors.New("o shell SSH precisa de um terminal interativo")
	}
	fd := int(terminal.Fd())
	width, height, err := term.GetSize(fd)
	if err != nil {
		return err
	}

	c := s.Connection
	c.Deadline(time.Now().Add(15 * time.Second))
	defer c.Deadline(time.Time{})
	session, err := c.ssh.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	input, err := session.StdinPipe()
	if err != nil {
		return err
	}
	session.Stdout, session.Stderr = s.out, s.errOut

	termType := os.Getenv("TERM")
	if termType == "" {
		termType = "xterm"
	}
	if err := session.RequestPty(termType, height, width, nil); err != nil {
		return err
	}
	reader, err := cancelreader.NewReader(terminal)
	if err != nil {
		return err
	}
	defer reader.Close()
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, state)
	if err := session.Shell(); err != nil {
		return err
	}
	c.Deadline(time.Time{})

	inputDone := make(chan struct{})
	go func() {
		defer close(inputDone)
		_, _ = io.Copy(input, reader)
		_ = input.Close()
	}()
	defer func() {
		reader.Cancel()
		// Closing the SSH channel also releases a blocked write from the reader.
		_ = session.Close()
		<-inputDone
	}()

	stopResize := make(chan struct{})
	resizeDone := make(chan struct{})
	go func() {
		defer close(resizeDone)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopResize:
				return
			case <-ticker.C:
				w, h, err := term.GetSize(fd)
				if err == nil && (w != width || h != height) {
					if session.WindowChange(h, w) != nil {
						return
					}
					width, height = w, h
				}
			}
		}
	}()
	err = session.Wait()
	c.Deadline(time.Now().Add(2 * time.Second))
	close(stopResize)
	_ = session.Close()
	<-resizeDone
	return err
}
