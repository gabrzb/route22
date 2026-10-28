package keychain

import (
	"errors"

	"golang.org/x/sys/windows"
)

func isNoLogonSession(err error) bool { return errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION) }
