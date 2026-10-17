package remote

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The Windows OpenSSH agent listens on this named pipe.
const defaultAgentPipe = `\.\pipe\openssh-ssh-agent`

var systemKnownHosts = filepath.Join(os.Getenv("ProgramData"), "ssh", "ssh_known_hosts")

// dialAgent uses SSH_AUTH_SOCK when it names a Unix socket, as Git for Windows
// and WSL tools set it, and the named pipe of the Windows OpenSSH agent otherwise.
func dialAgent(ctx context.Context) (io.ReadWriteCloser, error) {
	p := os.Getenv("SSH_AUTH_SOCK")
	if p != "" && !strings.HasPrefix(p, `\.\pipe\`) {
		return dialAgentSocket(ctx, p)
	}
	if p == "" {
		p = defaultAgentPipe
	}
	pipe, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, errNoAgent
		}
		return nil, err
	}
	return pipe, nil
}
