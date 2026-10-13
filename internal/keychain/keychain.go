// Package keychain keeps SSH secrets in the system keychain: the macOS Keychain
// or the Secret Service on Linux. Secrets never reach the settings database.
package keychain

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

const service = "Route22"

// System uses the keychain of the running operating system.
type System struct{}

func (System) Get(account string) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("security", "find-generic-password", "-s", service, "-a", account, "-w")
	} else {
		cmd = exec.Command("secret-tool", "lookup", "service", service, "account", account)
	}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	secret, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
	return string(secret), err
}

// Set stores the secret as base64, so any character survives the command line
// tools, and passes it on stdin, so it never appears in the process list.
func (s System) Set(account, secret string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(secret))
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		if strings.ContainsAny(account, "\"\\\n") {
			return errors.New("conta inválida para o chaveiro")
		}
		cmd = exec.Command("security", "-i")
		cmd.Stdin = strings.NewReader(fmt.Sprintf("add-generic-password -U -s %q -a %q -w %s\n", service, account, encoded))
	} else {
		cmd = exec.Command("secret-tool", "store", "--label", service+" "+account, "service", service, "account", account)
		cmd.Stdin = strings.NewReader(encoded)
	}
	if err := run(cmd); err != nil {
		return err
	}
	// security -i exits successfully even when a command fails.
	if saved, err := s.Get(account); err != nil || saved != secret {
		return errors.New("o chaveiro não confirmou a gravação")
	}
	return nil
}

func (System) Delete(account string) error {
	if runtime.GOOS == "darwin" {
		return run(exec.Command("security", "delete-generic-password", "-s", service, "-a", account))
	}
	return run(exec.Command("secret-tool", "clear", "service", service, "account", account))
}

func run(cmd *exec.Cmd) error {
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("chaveiro: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
