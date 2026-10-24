package sftp

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"time"
)

func TestStalledServerClosesOnlyTheChannel(t *testing.T) {
	replies, _ := io.Pipe()
	c := &Client{out: io.Discard, in: replies, closer: replies, timeout: 20 * time.Millisecond}
	if _, err := c.RealPath("."); err == nil || !strings.Contains(err.Error(), "did not respond") {
		t.Fatalf("a missing reply should time out, got %v", err)
	}
	if c.Err() == nil {
		t.Fatal("a timed out client should stay closed")
	}
	if _, err := c.RealPath("."); err != c.Err() {
		t.Fatalf("later requests should fail with the original error, got %v", err)
	}
}

// fakeServer answers the first window of reads in reverse order, cutting the
// block at offset 0 short, so Read must reorder and refill its output.
func fakeServer(t *testing.T, content []byte, requests io.Reader, replies io.Writer) {
	// Queue replies like an SSH channel window, so the client can send while replies wait.
	queue := make(chan []byte, 4*window)
	defer close(queue)
	go func() {
		for msg := range queue {
			_, _ = replies.Write(msg)
		}
	}()
	frame := func(kind byte, body packet) {
		msg := append(packet{}.number(uint32(1+len(body))), kind)
		queue <- append(msg, body...)
	}
	status := func(id, code uint32) { frame(fxpStatus, packet{}.number(id).number(code).field("").field("")) }
	data := func(id uint32, offset uint64, size uint32) {
		if offset >= uint64(len(content)) {
			status(id, 1)
			return
		}
		end := min(uint64(len(content)), offset+uint64(size))
		frame(fxpData, packet{}.number(id).field(string(content[offset:end])))
	}
	type read struct {
		id     uint32
		offset uint64
		size   uint32
	}
	var held []read
	batched := false
	for {
		var header [4]byte
		if _, err := io.ReadFull(requests, header[:]); err != nil {
			return
		}
		body := make([]byte, binary.BigEndian.Uint32(header[:]))
		if _, err := io.ReadFull(requests, body); err != nil {
			return
		}
		d := &decoder{data: body[1:]}
		switch body[0] {
		case fxpInit:
			frame(fxpVersion, packet{}.number(3))
		case fxpOpen:
			frame(fxpHandle, packet{}.number(d.number()).field("h"))
		case fxpClose:
			status(d.number(), 0)
		case fxpRead:
			id, _ := d.number(), d.field()
			r := read{id, uint64(d.number())<<32 | uint64(d.number()), d.number()}
			if batched {
				data(r.id, r.offset, r.size)
				continue
			}
			if held = append(held, r); len(held) == window {
				batched = true
				for i := len(held) - 1; i >= 0; i-- {
					if held[i].offset == 0 {
						data(held[i].id, 0, 10)
					} else {
						data(held[i].id, held[i].offset, held[i].size)
					}
				}
			}
		}
	}
}

func TestReadReordersPipelinedBlocks(t *testing.T) {
	content := make([]byte, chunkSize+8000)
	for i := range content {
		content[i] = byte(i * 7)
	}
	requests, toServer := io.Pipe()
	fromServer, replies := io.Pipe()
	go fakeServer(t, content, requests, replies)
	c, err := New(toServer, fromServer, toServer)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := c.Read("arquivo", &out, -1); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), content) {
		t.Fatalf("read %d bytes in the wrong order or with gaps", out.Len())
	}
}
