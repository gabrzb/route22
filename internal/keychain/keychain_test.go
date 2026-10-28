package keychain

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"runtime"
	"testing"
)

// TestSystemKeychainRoundTrip uses the real keychain. It runs on Windows, whose
// Credential Manager needs no setup; elsewhere set ROUTE22_KEYCHAIN_TEST=1,
// since the macOS Keychain and the Secret Service may be locked or ask for a password.
func TestSystemKeychainRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" && os.Getenv("ROUTE22_KEYCHAIN_TEST") != "1" {
		t.Skip("set ROUTE22_KEYCHAIN_TEST=1 to use the system keychain")
	}
	var suffix [8]byte
	rand.Read(suffix[:])
	account := "route22-test-" + hex.EncodeToString(suffix[:]) + "@example.invalid:22"
	var s System
	t.Cleanup(func() { _ = s.Delete(account) })

	const secret = "pässword \"with\" quotes\\ and\nnewline"
	if err := s.Set(account, secret); err != nil {
		if runtime.GOOS == "windows" && isNoLogonSession(err) {
			t.Skip("the Credential Manager needs an interactive logon session")
		}
		t.Fatal(err)
	}
	if got, err := s.Get(account); err != nil || got != secret {
		t.Fatalf("Get = %q, %v; want the saved secret", got, err)
	}
	if err := s.Set(account, "replaced"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(account); err != nil || got != "replaced" {
		t.Fatalf("Set should replace the secret, Get = %q, %v", got, err)
	}
	if err := s.Delete(account); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(account); err == nil {
		t.Fatal("a deleted secret should not be found")
	}
}
