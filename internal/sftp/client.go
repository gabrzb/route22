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
	"time"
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

// Client uses one SFTP channel. Callers must serialize operations.
type Client struct {
	out     io.Writer
	in      io.Reader
	closer  io.Closer
	timeout time.Duration
	id      uint32
	err     error
}

// replyTimeout bounds the wait for each reply, so slow but steady transfers
// never expire while a stalled server releases only this channel.
const replyTimeout = 30 * time.Second

// New starts SFTP v3 on a channel. closer must end the channel so a stalled read returns.
func New(out io.Writer, in io.Reader, closer io.Closer) (*Client, error) {
	c := &Client{out: out, in: in, closer: closer, timeout: replyTimeout}
	if err := c.write(fxpInit, packet{}.number(3)); err != nil {
		return nil, err
	}
	reply, err := c.read()
	if err != nil {
		return nil, err
	}
	if len(reply) < 5 || reply[0] != fxpVersion || binary.BigEndian.Uint32(reply[1:]) != 3 {
		return nil, c.fail(errors.New("o servidor não negociou SFTP v3"))
	}
	return c, nil
}

// Err reports the failure that closed the channel. A closed client must be replaced.
func (c *Client) Err() error { return c.err }

func (c *Client) fail(err error) error {
	if c.err == nil {
		c.err = err
		_ = c.closer.Close()
	}
	return c.err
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

func (c *Client) write(kind byte, body packet) error {
	if c.err != nil {
		return c.err
	}
	size := 1 + len(body)
	if size > maxPacket {
		return errors.New("requisição SFTP excede o limite")
	}
	msg := append(packet{}.number(uint32(size)), kind)
	msg = append(msg, body...)
	n, err := c.out.Write(msg)
	if err == nil && n != len(msg) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return c.fail(err)
	}
	return nil
}

func (c *Client) read() ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	timer := time.AfterFunc(c.timeout, func() { _ = c.closer.Close() })
	reply, err := c.readPacket()
	if !timer.Stop() {
		err = fmt.Errorf("o servidor SFTP não respondeu em %s", c.timeout)
	}
	if err != nil {
		return nil, c.fail(err)
	}
	return reply, nil
}

func (c *Client) readPacket() ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(c.in, header[:]); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(header[:])
	if length == 0 || length > maxPacket {
		return nil, errors.New("tamanho inválido de pacote SFTP")
	}
	reply := make([]byte, length)
	_, err := io.ReadFull(c.in, reply)
	return reply, err
}

func (c *Client) send(kind byte, body packet) (uint32, error) {
	c.id++
	return c.id, c.write(kind, append(packet{}.number(c.id), body...))
}

// receive returns the next reply, which may answer any pending request.
func (c *Client) receive() (id uint32, kind byte, d *decoder, err error) {
	reply, err := c.read()
	if err != nil {
		return 0, 0, nil, err
	}
	d = &decoder{data: reply[1:]}
	if id = d.number(); d.err != nil {
		return 0, 0, nil, c.fail(errors.New("resposta SFTP sem identificador"))
	}
	return id, reply[0], d, nil
}

// result interprets a reply of type got to a request of type kind.
func result(kind, want, got byte, d *decoder) (*decoder, error) {
	if got == fxpStatus {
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
	if got != want || want == fxpStatus {
		return nil, fmt.Errorf("tipo inesperado de resposta SFTP: %d", got)
	}
	return d, nil
}

func (c *Client) request(kind, want byte, body packet) (*decoder, error) {
	id, err := c.send(kind, body)
	if err != nil {
		return nil, err
	}
	got, reply, d, err := c.receive()
	if err != nil {
		return nil, err
	}
	if got != id {
		return nil, c.fail(errors.New("identificador de resposta SFTP inválido"))
	}
	return result(kind, want, reply, d)
}

type Entry struct {
	Name    string
	Mode    uint32
	Size    uint64
	HasMode bool
	HasSize bool
	// Modified is zero when the server omits it.
	Modified time.Time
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
		_ = d.number() // access time
		e.Modified = time.Unix(int64(d.number()), 0)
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
	defer func() { err = c.closeHandle(h, err) }()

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

// window is how many reads or writes may await a reply at once. Keeping
// several in flight hides the round trip, which otherwise caps throughput.
const window = 16

// drain consumes replies still owed after an operation stopped early,
// so later requests stay matched with their replies.
func (c *Client) drain(n int) {
	for ; n > 0 && c.err == nil; n-- {
		_, _, _, _ = c.receive()
	}
}

// closeHandle closes h unless the channel itself already failed.
func (c *Client) closeHandle(h string, err error) error {
	if c.err != nil {
		return err
	}
	return errors.Join(err, c.close(h))
}

func (c *Client) Read(p string, out io.Writer, limit int64) (err error) {
	h, err := c.handle(fxpOpen, packet{}.field(p).number(1).number(0))
	if err != nil {
		return err
	}
	type span struct {
		offset int64
		size   uint32
	}
	pending := make(map[uint32]span, window)
	defer func() { err = c.closeHandle(h, err) }()
	defer func() {
		if err != nil {
			c.drain(len(pending))
		}
	}()

	ask := func(offset int64, size uint32) error {
		body := packet{}.field(h).number(uint32(offset >> 32)).number(uint32(offset)).number(size)
		id, err := c.send(fxpRead, body)
		if err == nil {
			pending[id] = span{offset, size}
		}
		return err
	}
	arrived := make(map[int64][]byte) // blocks that came before an earlier offset
	var next, written int64
	eof := false
	for {
		for !eof && len(pending) < window && (limit < 0 || next < limit) {
			size := int64(chunkSize)
			if limit >= 0 {
				size = min(size, limit-next)
			}
			if err := ask(next, uint32(size)); err != nil {
				return err
			}
			next += size
		}
		if len(pending) == 0 {
			break
		}
		id, kind, d, err := c.receive()
		if err != nil {
			return err
		}
		s, ok := pending[id]
		if !ok {
			return c.fail(errors.New("identificador de resposta SFTP inválido"))
		}
		delete(pending, id)
		d, err = result(fxpRead, fxpData, kind, d)
		if errors.Is(err, io.EOF) {
			eof = true
			continue
		}
		if err != nil {
			return err
		}
		n := d.number()
		data := d.take(n)
		if d.err != nil || n == 0 || n > s.size {
			return errors.New("bloco SFTP inválido")
		}
		if n < s.size {
			// A short read is not EOF; ask again for the rest of the block.
			if err := ask(s.offset+int64(n), s.size-n); err != nil {
				return err
			}
		}
		arrived[s.offset] = data
		for block, ok := arrived[written]; ok; block, ok = arrived[written] {
			delete(arrived, written)
			if _, err := out.Write(block); err != nil {
				return err
			}
			written += int64(len(block))
		}
	}
	if len(arrived) > 0 {
		return errors.New("leitura SFTP incompleta")
	}
	return nil
}

func (c *Client) WriteNew(p string, in io.Reader, size int64) (err error) {
	const writeCreateExclusive = 2 | 8 | 32
	h, err := c.handle(fxpOpen, packet{}.field(p).number(writeCreateExclusive).number(4).number(0600))
	if err != nil {
		return err
	}
	pending := make(map[uint32]bool, window)
	defer func() {
		err = c.closeHandle(h, err)
		if err != nil && c.err == nil {
			err = errors.Join(err, c.Remove(p, false))
		}
	}()
	defer func() {
		if err != nil {
			c.drain(len(pending))
		}
	}()

	buf := make([]byte, chunkSize)
	for offset := int64(0); offset < size || len(pending) > 0; {
		if offset < size && len(pending) < window {
			chunk := buf[:min(chunkSize, size-offset)]
			if _, err := io.ReadFull(in, chunk); err != nil {
				return err
			}
			body := packet{}.field(h).number(uint32(offset >> 32)).number(uint32(offset))
			id, err := c.send(fxpWrite, append(body.number(uint32(len(chunk))), chunk...))
			if err != nil {
				return err
			}
			pending[id] = true
			offset += int64(len(chunk))
			continue
		}
		id, kind, d, err := c.receive()
		if err != nil {
			return err
		}
		if !pending[id] {
			return c.fail(errors.New("identificador de resposta SFTP inválido"))
		}
		delete(pending, id)
		if _, err := result(fxpWrite, fxpStatus, kind, d); err != nil {
			return err
		}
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
