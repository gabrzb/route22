package remote

import (
	"os"
	"os/exec"
	"syscall"
)

// shellCommand runs a ProxyCommand with cmd.exe. The command line is passed
// as typed, since cmd.exe does not read the escaping other programs expect;
// /s /c "..." keeps the quotes inside it.
func shellCommand(command string) *exec.Cmd {
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = "cmd.exe"
	}
	cmd := exec.Command(shell)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /s /c "` + command + `"`}
	return cmd
}
