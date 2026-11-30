// Package reader listens to the cVEND NFC reader on /dev/ttymxc3 without keys.
package reader

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hexpupper/pm3dbg/internal/event"
	"github.com/hexpupper/pm3dbg/internal/ipp"
)

const (
	tty = "/dev/ttymxc3"

	typeStatus    = 0x04
	typeHeartbeat = 0x07
	typeStartup   = 0x0F
	typeRestart   = 0x10
	typeUnhandled = 0xBE

	asleepAfter    = 15 * time.Second
	restartBackoff = 60 * time.Second
)

// Reader owns the cVEND port: keyless listen, 0x04 keepalive, 0xBE card frames.
type Reader struct {
	lastFrame atomic.Int64 // unix nanos of the last frame of any type
}

func (r *Reader) Alive() bool {
	return time.Since(time.Unix(0, r.lastFrame.Load())) < 5*time.Second
}

func (r *Reader) Run(ctx context.Context, out chan<- event.Read) {
	p, err := open(ctx)
	if err != nil {
		return
	}
	defer p.Close()

	// nx's enables stop the keyless scan until the reader restarts, so restart it
	// once it is up. On a cold boot it may still be booting its own OS.
	log.Print("reader: waiting for the reader")
	for len(r.frames(ctx, p)) == 0 {
		if ctx.Err() != nil {
			return
		}
	}
	r.restart(ctx, p)

	r.listen(ctx, p, out)
}

// open retries until the port opens or ctx ends.
func open(ctx context.Context) (*ipp.Port, error) {
	for {
		p, err := ipp.Open(tty)
		if err == nil {
			return p, nil
		}
		log.Printf("reader: %v", err)
		if err := sleep(ctx, 2*time.Second); err != nil {
			return nil, err
		}
	}
}

// frames receives once and records when the reader was last heard from.
func (r *Reader) frames(ctx context.Context, p *ipp.Port) []ipp.Frame {
	fs, err := p.Recv()
	if err != nil {
		log.Printf("reader: %v", err)
		sleep(ctx, time.Second)
		return nil
	}
	if len(fs) > 0 {
		r.lastFrame.Store(time.Now().UnixNano())
	}
	return fs
}

func (r *Reader) restart(ctx context.Context, p *ipp.Port) {
	log.Print("reader: restarting (0x10 02)")
	p.Send(typeRestart, []byte{0x02})

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		for _, f := range r.frames(ctx, p) {
			if f.Type == typeStartup {
				log.Print("reader: startup seen, scanning")
				return
			}
		}
	}
	log.Print("reader: no startup frame within 20s")
}

// listen keeps the reader polled and awake and sends each card it reports.
func (r *Reader) listen(ctx context.Context, p *ipp.Port, out chan<- event.Read) {
	lastRestart := time.Now()
	lastAwake := time.Now()
	var lastStatus time.Time

	for ctx.Err() == nil {
		if time.Since(lastStatus) >= time.Second {
			p.Send(typeStatus, nil)
			lastStatus = time.Now()
		}

		for _, f := range r.frames(ctx, p) {
			if f.Type != typeHeartbeat {
				lastAwake = time.Now()
			}
			if f.Type != typeUnhandled {
				continue
			}

			rd, ok := parseBE(f.Data)
			if !ok {
				log.Printf("reader: unparsed 0xBE %x", f.Data)
				continue
			}
			select {
			case out <- rd:
			case <-ctx.Done():
				return
			}
		}

		// Only heartbeats means the reader went to sleep; 0x10 02 wakes it.
		if time.Since(lastAwake) > asleepAfter && time.Since(lastRestart) > restartBackoff {
			log.Print("reader: only heartbeats, assuming asleep")
			r.restart(ctx, p)
			lastRestart = time.Now()
			lastAwake = time.Now()
		}
	}
}

// parseBE decodes a 0xBE UnhandledCard payload.
func parseBE(d []byte) (event.Read, bool) {
	if len(d) < 20 {
		return event.Read{}, false
	}
	atqa := binary.LittleEndian.Uint16(d[18:20])
	n := uidLen(atqa)
	if n == 0 {
		return event.Read{}, false
	}

	fields := []event.Field{{Key: "ATQA", Value: fmt.Sprintf("%04X", atqa)}}
	var sak byte
	if len(d) > 20 {
		sak = d[20]
		fields = append(fields, event.Field{Key: "SAK", Value: fmt.Sprintf("%02X", sak)})
	}
	if len(d) > 21 && d[21] > 0 {
		end := min(21+int(d[21]), len(d))
		fields = append(fields, event.Field{Key: "ATS", Value: hexBytes(d[21:end], " ")})
	}

	return event.Read{
		Kind:     event.NFC,
		Badge:    "NFC",
		TypeName: cardType(d[1], atqa, sak),
		Value:    hexBytes(d[18-n:18], ":"),
		Fields:   fields,
	}, true
}

// uidLen is the UID size from ATQA bits 7-6, or 0 for the reserved value.
func uidLen(atqa uint16) int {
	switch (atqa >> 6) & 3 {
	case 0:
		return 4
	case 1:
		return 7
	case 2:
		return 10
	}
	return 0
}

func cardType(class byte, atqa uint16, sak byte) string {
	switch {
	case atqa == 0x0044 && sak == 0x00:
		return "MIFARE Ultralight"
	case class == 0x0c:
		return "MIFARE DESFire"
	case class == 0x06 && sak == 0x08:
		return "MIFARE Classic 1K"
	case class == 0x06 && sak == 0x18:
		return "MIFARE Classic 4K"
	case sak == 0x09:
		return "MIFARE Mini"
	case class == 0x06:
		return "MIFARE Classic"
	case class == 0x02:
		return "ISO14443-4A"
	}
	return "ISO14443A"
}

func hexBytes(b []byte, sep string) string {
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = fmt.Sprintf("%02X", v)
	}
	return strings.Join(parts, sep)
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
