// Package sftp implements the subset of SFTP v3 used by the file browser.
package sftp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

const (
	fxpInit     = 1
	fxpVersion  = 2
	fxpOpen     = 3
	fxpClose    = 4
	fxpRead     = 5
	fxpWrite    = 6
	fxpOpendir  = 11
	fxpReaddir  = 12
	fxpRemove   = 13
	fxpMkdir    = 14
	fxpRmdir    = 15
	fxpRealpath = 16
	fxpRename   = 18
	fxpStatus   = 101
	fxpHandle   = 102
	fxpData     = 103
	fxpName     = 104

	chunkSize = 32 << 10
	maxPacket = 256 << 10
)

// Client uses a single request at a time. Callers must serialize operations.
type Client struct {
	out io.Writer
	in  io.Reader
	id  uint32
}

func New(out io.Writer, in io.Reader) (*Client, error) {
	c := &Client{out: out, in: in}
	reply, err := c.exchange(fxpInit, packet{}.number(3))
	if err != nil {
		return nil, err
	}
	if len(reply) < 5 || reply[0] != fxpVersion || binary.BigEndian.Uint32(reply[1:]) != 3 {
		return nil, errors.New("o servidor não negociou SFTP v3")
	}
	return c, nil
}

type packet []byte

func (p packet) number(n uint32) packet { return binary.BigEndian.AppendUint32(p, n) }
func (p packet) field(s string) packet  { return append(p.number(uint32(len(s))), s...) }

type decoder struct {
	data []byte
	err  error
}

func (d *decoder) take(n uint32) []byte {
	if n > uint32(len(d.data)) {
		d.err = errors.New("resposta SFTP incompleta")
		return nil
	}
	p := d.data[:n]
	d.data = d.data[n:]
	return p
}

func (d *decoder) number() uint32 {
	p := d.take(4)
	if p == nil {
		return 0
	}
	return binary.BigEndian.Uint32(p)
}

func (d *decoder) field() string { return string(d.take(d.number())) }

func (c *Client) exchange(kind byte, body packet) ([]byte, error) {
	size := 1 + len(body)
	if size > maxPacket {
		return nil, errors.New("requisição SFTP excede o limite")
	}
	msg := append(packet{}.number(uint32(size)), kind)
	msg = append(msg, body...)
	n, err := c.out.Write(msg)
	if err != nil {
		return nil, err
	}
	if n != len(msg) {
		return nil, io.ErrShortWrite
	}
	var header [4]byte
	if _, err := io.ReadFull(c.in, header[:]); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(header[:])
	if length == 0 || length > maxPacket {
		return nil, errors.New("tamanho inválido de pacote SFTP")
	}
	reply := make([]byte, length)
	_, err = io.ReadFull(c.in, reply)
	return reply, err
}

func (c *Client) request(kind, want byte, body packet) (*decoder, error) {
	c.id++
	reply, err := c.exchange(kind, append(packet{}.number(c.id), body...))
	if err != nil {
		return nil, err
	}
	d := &decoder{data: reply[1:]}
	if id := d.number(); d.err != nil || id != c.id {
		return nil, errors.New("identificador de resposta SFTP inválido")
	}
	if reply[0] == fxpStatus {
		code := d.number()
		message := d.field()
		_ = d.field() // language tag
		if d.err != nil {
			return nil, d.err
		}
		switch {
		case code == 0 && want == fxpStatus:
			return d, nil
		case code == 1 && (kind == fxpRead || kind == fxpReaddir):
			return nil, io.EOF
		default:
			return nil, fmt.Errorf("SFTP %d: %s", code, message)
		}
	}
	if reply[0] != want || want == fxpStatus {
		return nil, fmt.Errorf("tipo inesperado de resposta SFTP: %d", reply[0])
	}
	return d, nil
}

type Entry struct {
	Name    string
	Mode    uint32
	Size    uint64
	HasMode bool
	HasSize bool
}

func (e Entry) IsDir() bool  { return e.Mode&0170000 == 0040000 }
func (e Entry) IsFile() bool { return e.Mode&0170000 == 0100000 }

func (d *decoder) attrs() (e Entry) {
	flags := d.number()
	if flags&1 != 0 {
		e.HasSize = true
		e.Size = uint64(d.number())<<32 | uint64(d.number())
	}
	if flags&2 != 0 {
		d.take(8)
	}
	if flags&4 != 0 {
		e.HasMode = true
		e.Mode = d.number()
	}
	if flags&8 != 0 {
		d.take(8)
	}
	if flags&0x80000000 != 0 {
		count := d.number()
		for i := uint32(0); i < count && d.err == nil; i++ {
			_ = d.field()
			_ = d.field()
		}
	}
	return e
}

func (c *Client) RealPath(p string) (string, error) {
	d, err := c.request(fxpRealpath, fxpName, packet{}.field(p))
	if err != nil {
		return "", err
	}
	if d.number() != 1 {
		return "", errors.New("resposta inválida para o caminho remoto")
	}
	result := d.field()
	_ = d.field()
	_ = d.attrs()
	if d.err != nil {
		return "", d.err
	}
	if !path.IsAbs(result) || strings.ContainsRune(result, 0) {
		return "", errors.New("caminho remoto inválido")
	}
	return path.Clean(result), nil
}

func (c *Client) handle(kind byte, body packet) (string, error) {
	d, err := c.request(kind, fxpHandle, body)
	if err != nil {
		return "", err
	}
	handle := d.field()
	return handle, d.err
}

func (c *Client) close(h string) error {
	_, err := c.request(fxpClose, fxpStatus, packet{}.field(h))
	return err
}

func ValidName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 4096 &&
		!strings.ContainsAny(name, "/\x00")
}

func (c *Client) ReadDir(p string) (entries []Entry, err error) {
	h, err := c.handle(fxpOpendir, packet{}.field(p))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, c.close(h)) }()

	// shortcut: cap entries per listing, add paged reads for larger directories.
	const maxEntries = 20_000
	total := uint32(0)
	for {
		d, err := c.request(fxpReaddir, fxpName, packet{}.field(h))
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		count := d.number()
		if count == 0 || count > maxEntries-total {
			return nil, errors.New("listagem SFTP vazia ou acima de 20.000 entradas")
		}
		total += count
		for i := uint32(0); i < count; i++ {
			name := d.field()
			_ = d.field()
			entry := d.attrs()
			if d.err != nil {
				return nil, d.err
			}
			if ValidName(name) {
				entry.Name = name
				entries = append(entries, entry)
			}
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

func (c *Client) Read(p string, out io.Writer, limit int64) (err error) {
	h, err := c.handle(fxpOpen, packet{}.field(p).number(1).number(0))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.close(h)) }()

	for offset := int64(0); limit < 0 || offset < limit; {
		size := int64(chunkSize)
		if limit >= 0 {
			size = min(size, limit-offset)
		}
		body := packet{}.field(h).number(uint32(offset >> 32)).number(uint32(offset)).number(uint32(size))
		d, err := c.request(fxpRead, fxpData, body)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		n := d.number()
		data := d.take(n)
		if d.err != nil || n == 0 || int64(n) > size {
			return errors.New("bloco SFTP inválido")
		}
		written, err := out.Write(data)
		if err != nil {
			return err
		}
		if written != len(data) {
			return io.ErrShortWrite
		}
		offset += int64(written)
	}
	return nil
}

func (c *Client) WriteNew(p string, in io.Reader, size int64) (err error) {
	const writeCreateExclusive = 2 | 8 | 32
	h, err := c.handle(fxpOpen, packet{}.field(p).number(writeCreateExclusive).number(4).number(0600))
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, c.close(h))
		if err != nil {
			err = errors.Join(err, c.Remove(p, false))
		}
	}()

	buf := make([]byte, chunkSize)
	for offset := int64(0); offset < size; {
		chunk := buf[:min(chunkSize, size-offset)]
		if _, err := io.ReadFull(in, chunk); err != nil {
			return err
		}
		body := packet{}.field(h).number(uint32(offset >> 32)).number(uint32(offset))
		body = append(body.number(uint32(len(chunk))), chunk...)
		if _, err := c.request(fxpWrite, fxpStatus, body); err != nil {
			return err
		}
		offset += int64(len(chunk))
	}
	return nil
}

func (c *Client) Mkdir(p string) error {
	_, err := c.request(fxpMkdir, fxpStatus, packet{}.field(p).number(4).number(0700))
	return err
}

func (c *Client) Rename(oldPath, newPath string) error {
	_, err := c.request(fxpRename, fxpStatus, packet{}.field(oldPath).field(newPath))
	return err
}

func (c *Client) Remove(p string, isDir bool) error {
	kind := byte(fxpRemove)
	if isDir {
		kind = fxpRmdir
	}
	_, err := c.request(kind, fxpStatus, packet{}.field(p))
	return err
}
