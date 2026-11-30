// Package scanner reads the barcode scanner on /dev/ttyUSB0.
package scanner

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"go.bug.st/serial"

	"github.com/hexpupper/pm3dbg/internal/event"
	"github.com/hexpupper/pm3dbg/internal/uart"
)

const (
	tty       = "/dev/ttyUSB0"
	scanReply = "Cmd "
)

type symbology struct{ badge, name string }

// AIM ID (ISO/IEC 15424) code character to symbology.
var symbologies = map[byte]symbology{
	'A': {"C39", "Code 39"}, 'B': {"TEL", "Telepen"}, 'C': {"C128", "Code 128"},
	'E': {"EAN", "UPC/EAN"}, 'F': {"CBAR", "Codabar"}, 'G': {"C93", "Code 93"},
	'H': {"C11", "Code 11"}, 'I': {"I25", "Interleaved 2 of 5"}, 'K': {"16K", "Code 16K"},
	'L': {"PDF", "PDF417"}, 'M': {"MSI", "MSI"}, 'O': {"CBLK", "Codablock"},
	'P': {"PLSY", "Plessey"}, 'Q': {"QR", "QR Code"}, 'T': {"C49", "Code 49"},
	'U': {"MAXI", "MaxiCode"}, 'd': {"DM", "Data Matrix"}, 'e': {"GS1", "GS1 DataBar"},
	'h': {"HX", "Han Xin"}, 'z': {"AZ", "Aztec"},
}

var (
	reSY     = regexp.MustCompile(`(?s)<SY>(.*?)</SY>`)
	reOff    = regexp.MustCompile(`<(\w+) EN="0"`)
	reAIMOff = regexp.MustCompile(`<OP [^>]*\bAS="0"`)
)

type Scanner struct {
	open atomic.Bool
}

// Connected reports whether the scanner's port is open.
func (s *Scanner) Connected() bool { return s.open.Load() }

// Run reads scans until ctx ends, then undoes its scanner settings and closes done.
func (s *Scanner) Run(ctx context.Context, out chan<- event.Read, done chan<- struct{}) {
	defer close(done)

	for ctx.Err() == nil {
		p, err := uart.Open(tty)
		if err != nil {
			sleep(ctx, 2*time.Second)
			continue
		}

		if err := s.session(ctx, p, out); err != nil {
			log.Printf("scanner: %v", err)
			sleep(ctx, 2*time.Second)
		}
	}
}

// session owns one open port: it enables every symbology, reads scans until the
// port fails or ctx ends, and undoes the settings when ctx ended.
func (s *Scanner) session(ctx context.Context, p serial.Port, out chan<- event.Read) error {
	s.open.Store(true)
	defer s.open.Store(false)
	defer p.Close()

	undo := enableAll(p)
	err := listen(ctx, p, out)
	if ctx.Err() != nil {
		for _, c := range undo {
			send(p, c)
		}
	}
	return err
}

func send(p serial.Port, cmd string) {
	p.Write([]byte(cmd + "\r\n"))
	time.Sleep(50 * time.Millisecond)
}

// readUntil collects bytes until marker appears or timeout passes.
func readUntil(p serial.Port, marker string, timeout time.Duration) string {
	var out []byte
	buf := make([]byte, 4096)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) && !strings.Contains(string(out), marker) {
		n, err := p.Read(buf)
		if err != nil {
			break
		}
		out = append(out, buf[:n]...)
	}
	return string(out)
}

// enableAll turns on AIM ID and every disabled symbology with P (unsaved), and
// returns the commands that turn them back off.
func enableAll(p serial.Port) (undo []string) {
	send(p, "CFG")
	cfg := readUntil(p, "</CFG>", 5*time.Second)
	sy := reSY.FindStringSubmatch(cfg)
	if sy == nil {
		log.Print("scanner: no CFG reply, leaving settings alone")
		return nil
	}

	var on []string
	for _, m := range reOff.FindAllStringSubmatch(sy[1], -1) {
		on = append(on, "SY"+m[1]+"PEN1")
		undo = append(undo, "SY"+m[1]+"PEN0")
	}
	if reAIMOff.MatchString(cfg) {
		on = append(on, "CDOPPAS1")
		undo = append(undo, "CDOPPAS0")
	}

	for _, c := range on {
		send(p, c)
	}
	log.Printf("scanner: enabled %d settings", len(on))
	return undo
}

// listen splits scans on an idle gap: a read that returns nothing (one
// uart.ReadTimeout of quiet) ends the current scan.
func listen(ctx context.Context, p serial.Port, out chan<- event.Read) error {
	buf := make([]byte, 4096)
	var scan []byte
	for ctx.Err() == nil {
		n, err := p.Read(buf)
		if err != nil {
			return err
		}
		if n > 0 {
			scan = append(scan, buf[:n]...)
			continue
		}
		if len(scan) == 0 {
			continue
		}

		raw := string(scan)
		scan = nil
		if strings.HasPrefix(raw, scanReply) {
			log.Printf("scanner: %s", strings.TrimSpace(raw))
			continue
		}

		select {
		case out <- parseScan(raw):
		case <-ctx.Done():
		}
	}
	return nil
}

func parseScan(raw string) event.Read {
	r := event.Read{Kind: event.Barcode, Badge: "BAR", TypeName: "Barcode"}
	text := raw
	if len(raw) >= 3 && raw[0] == ']' {
		if sym, ok := symbologies[raw[1]]; ok {
			r.Badge, r.TypeName = sym.badge, sym.name
		}
		r.Fields = append(r.Fields, event.Field{Key: "AIM", Value: raw[:3]})
		text = raw[3:]
	}

	r.Fields = append(r.Fields, event.Field{Key: "LEN", Value: fmt.Sprint(len(text))})
	r.Raw = text
	r.Value = printable(text)
	return r
}

// printable shows control characters (GS1 separators and the like) as <XX>.
func printable(s string) string {
	s = strings.ToValidUTF8(s, "?")
	var b strings.Builder
	for len(s) > 0 {
		c, size := utf8.DecodeRuneInString(s)
		if c < 0x20 || c == 0x7f {
			fmt.Fprintf(&b, "<%02X>", c)
		} else {
			b.WriteRune(c)
		}
		s = s[size:]
	}
	return b.String()
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}
