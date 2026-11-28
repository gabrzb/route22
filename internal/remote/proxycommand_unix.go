//go:build !windows

package remote

import "os/exec"

// shellCommand runs a ProxyCommand with the shell, as OpenSSH does.
func shellCommand(command string) *exec.Cmd { return exec.Command("/bin/sh", "-c", command) }
