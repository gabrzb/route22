//go:build !windows

package tui

import "golang.org/x/sys/unix"

const dirFlags = unix.O_DIRECTORY | unix.O_NONBLOCK
