//go:build !windows

package localfs

import "golang.org/x/sys/unix"

// openFlags keeps a FIFO or device from blocking the open before the type check.
const (
	openFlags = unix.O_NONBLOCK
	dirFlags  = unix.O_NONBLOCK | unix.O_DIRECTORY
)
