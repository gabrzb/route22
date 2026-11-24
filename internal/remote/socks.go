package remote

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
)

// The subset of SOCKS5 (RFC 1928) a dynamic forward serves: CONNECT without
// authentication, to an IPv4 or IPv6 address or a host name, which the
// server resolves, as ssh -D does.
const (
	socksVersion         = 5
	socksNoAuth          = 0
	socksNoMethod        = 0xff
	socksConnect         = 1
	socksSucceeded       = 0
	socksHostUnreachable = 4
	socksNotSupported    = 7
)

// socksRequest reads the greeting and the request and returns the
// destination as host:port.
func socksRequest(c io.ReadWriter) (string, error) {
	var head [2]byte
	if _, err := io.ReadFull(c, head[:]); err != nil {
		return "", err
	}
	if head[0] != socksVersion {
		return "", errors.New("only SOCKS5 is supported")
	}
	methods := make([]byte, head[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return "", err
	}
	if !slices.Contains(methods, socksNoAuth) {
		_, _ = c.Write([]byte{socksVersion, socksNoMethod})
		return "", errors.New("the SOCKS client needs authentication")
	}
	if _, err := c.Write([]byte{socksVersion, socksNoAuth}); err != nil {
		return "", err
	}
	var request [4]byte // version, command, reserved, address type
	if _, err := io.ReadFull(c, request[:]); err != nil {
		return "", err
	}
	if request[1] != socksConnect {
		socksReply(c, socksNotSupported)
		return "", errors.New("only SOCKS CONNECT is supported")
	}
	var host string
	switch request[3] {
	case 1, 4: // IPv4, IPv6
		ip := make(net.IP, 4)
		if request[3] == 4 {
			ip = make(net.IP, 16)
		}
		if _, err := io.ReadFull(c, ip); err != nil {
			return "", err
		}
		host = ip.String()
	case 3: // a host name, after its length
		var length [1]byte
		if _, err := io.ReadFull(c, length[:]); err != nil {
			return "", err
		}
		name := make([]byte, length[0])
		if _, err := io.ReadFull(c, name); err != nil {
			return "", err
		}
		host = string(name)
	default:
		socksReply(c, socksNotSupported)
		return "", errors.New("unknown SOCKS address type")
	}
	var port [2]byte
	if _, err := io.ReadFull(c, port[:]); err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(port[:])))), nil
}

// socksReply answers the request. The bound address is left empty, which
// clients accept for CONNECT.
func socksReply(c io.Writer, code byte) {
	_, _ = c.Write([]byte{socksVersion, code, 0, 1, 0, 0, 0, 0, 0, 0})
}
