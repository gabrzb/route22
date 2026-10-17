package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// The Windows OpenSSH agent listens on this named pipe.
const defaultAgentPipe = `\\.\pipe\openssh-ssh-agent`

var systemKnownHosts = filepath.Join(os.Getenv("ProgramData"), "ssh", "ssh_known_hosts")

// dialAgent uses SSH_AUTH_SOCK when it names a Unix socket, as Git for Windows
// and WSL tools set it, and the named pipe of the Windows OpenSSH agent otherwise.
func dialAgent(ctx context.Context) (io.ReadWriteCloser, error) {
	p := os.Getenv("SSH_AUTH_SOCK")
	if p != "" && !strings.HasPrefix(p, `\\.\pipe\`) {
		return dialAgentSocket(ctx, p)
	}
	if p == "" {
		p = defaultAgentPipe
	}
	return dialAgentPipe(ctx, p)
}

// dialAgentPipe opens the pipe for overlapped I/O, which lets the runtime
// poller apply deadlines, so an agent that stops answering cannot hold the
// connection past the context deadline.
func dialAgentPipe(ctx context.Context, p string) (io.ReadWriteCloser, error) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil, errNoAgent
	}
	if err != nil {
		return nil, err
	}
	pipe := os.NewFile(uintptr(handle), p)
	if deadline, ok := ctx.Deadline(); ok {
		if err := pipe.SetDeadline(deadline); err != nil {
			_ = pipe.Close()
			return nil, fmt.Errorf("prazo do pipe do ssh-agent: %w", err)
		}
	}
	return pipe, nil
}
