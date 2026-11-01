package remote

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// UnknownHostError reports a server whose host has no entry in known_hosts.
// A host whose saved key differs gets a different error and is never trusted.
type UnknownHostError struct {
	Host string // host:port as dialed
	Key  ssh.PublicKey
}

func (e *UnknownHostError) Error() string {
	return fmt.Sprintf("host %s is not in known_hosts (presented key %s)", e.Host, e.Fingerprint())
}

// Fingerprint is the SHA-256 fingerprint OpenSSH shows for the key.
func (e *UnknownHostError) Fingerprint() string { return ssh.FingerprintSHA256(e.Key) }

// TrustHost saves the key of an unknown host to the user's known_hosts, as
// OpenSSH does when the user accepts a new host. Port 22 is saved as the bare
// host and other ports as [host]:port.
func TrustHost(e *UnknownHostError) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return trustHost(filepath.Join(home, ".ssh", "known_hosts"), e)
}

func trustHost(path string, e *UnknownHostError) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	line := knownhosts.Line([]string{knownhosts.Normalize(e.Host)}, e.Key) + "\n"
	// Start on a new line if the file does not end with one.
	if info, err := file.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := file.ReadAt(last, info.Size()-1); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if last[0] != '\n' {
			line = "\n" + line
		}
	}
	_, err = file.WriteString(line)
	return err
}
