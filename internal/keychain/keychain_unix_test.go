//go:build !windows

package keychain

func isNoLogonSession(error) bool { return false }
