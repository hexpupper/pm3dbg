// Package ipp speaks INIT's IPP framing to the PIC32 and the cVEND reader:
// BC seq replyTo type lenHi lenLo crc8 [payload] [crc32].
package ipp

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"time"

	"go.bug.st/serial"

	"github.com/hexpupper/pm3dbg/internal/uart"
)

const (
	syncByte  = 0xBC
	headerLen = 7
	crc32Len  = 4
)

type Frame struct {
	Seq, ReplyTo, Type byte
	Data               []byte
}

// hasCRC32 reports whether frames of type typ end with a CRC-32 of the payload.
func hasCRC32(typ byte) bool { return typ >= 0x80 }

func crc8(b []byte) byte {
	var c byte
	for _, v := range b {
		c ^= v
		for range 8 {
			if c&1 != 0 {
				c = c>>1 ^ 0x8C
			} else {
				c >>= 1
			}
		}
	}
	return c
}

// crc32OK checks a payload against its trailing CRC-32.
func crc32OK(data, sum []byte) bool {
	// cVEND uses CRC-32/JAMCRC, the PIC32 standard CRC-32.
	got := binary.LittleEndian.Uint32(sum)
	want := crc32.ChecksumIEEE(data)
	return got == want || got == ^want
}

func encode(typ byte, data []byte, seq byte) []byte {
	out := []byte{syncByte, seq, 0, typ, byte(len(data) >> 8), byte(len(data))}
	out = append(out, crc8(out))
	out = append(out, data...)
	if hasCRC32(typ) {
		out = binary.LittleEndian.AppendUint32(out, ^crc32.ChecksumIEEE(data))
	}
	return out
}

type decoder struct{ buf []byte }

// feed appends raw bytes and returns every complete frame, resyncing on 0xBC.
func (d *decoder) feed(b []byte) []Frame {
	d.buf = append(d.buf, b...)

	var frames []Frame
	for {
		i := bytes.IndexByte(d.buf, syncByte)
		if i < 0 {
			d.buf = d.buf[:0]
			return frames
		}
		d.buf = d.buf[i:]
		if len(d.buf) < headerLen {
			return frames
		}
		if crc8(d.buf[:headerLen-1]) != d.buf[headerLen-1] {
			d.buf = d.buf[1:]
			continue
		}

		typ := d.buf[3]
		n := int(binary.BigEndian.Uint16(d.buf[4:6]))
		total := headerLen + n
		if hasCRC32(typ) {
			total += crc32Len
		}
		if len(d.buf) < total {
			return frames
		}

		data := append([]byte(nil), d.buf[headerLen:headerLen+n]...)
		if !hasCRC32(typ) || crc32OK(data, d.buf[headerLen+n:total]) {
			frames = append(frames, Frame{Seq: d.buf[1], ReplyTo: d.buf[2], Type: typ, Data: data})
		}
		d.buf = d.buf[total:]
	}
}

// Port is an IPP link over a serial port.
type Port struct {
	port serial.Port
	dec  decoder
	seq  byte
	buf  []byte
}

func Open(path string) (*Port, error) {
	p, err := uart.Open(path)
	if err != nil {
		return nil, err
	}
	return &Port{port: p, buf: make([]byte, 4096)}, nil
}

func (p *Port) Close() error { return p.port.Close() }

// Send writes one frame and returns its sequence number.
func (p *Port) Send(typ byte, data []byte) (byte, error) {
	p.seq = p.seq%255 + 1
	_, err := p.port.Write(encode(typ, data, p.seq))
	return p.seq, err
}

// Recv reads for at most uart.ReadTimeout and returns the frames that completed.
func (p *Port) Recv() ([]Frame, error) {
	n, err := p.port.Read(p.buf)
	if err != nil {
		return nil, err
	}
	return p.dec.feed(p.buf[:n]), nil
}

// Request sends a frame and returns the reply to it, or nil after timeout.
func (p *Port) Request(typ byte, data []byte, timeout time.Duration) (*Frame, error) {
	seq, err := p.Send(typ, data)
	if err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		frames, err := p.Recv()
		if err != nil {
			return nil, err
		}
		for _, f := range frames {
			if f.ReplyTo == seq {
				return &f, nil
			}
		}
	}
	return nil, nil
}
