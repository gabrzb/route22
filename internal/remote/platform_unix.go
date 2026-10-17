//go:build !windows

package remote

import (
	"context"
	"io"
	"os"
)

const systemKnownHosts = "/etc/ssh/ssh_known_hosts"

func dialAgent(ctx context.Context) (io.ReadWriteCloser, error) {
	p := os.Getenv("SSH_AUTH_SOCK")
	if p == "" {
		return nil, errNoAgent
	}
	return dialAgentSocket(ctx, p)
}
