// Package screen draws the reads on the 800x480 panel at /dev/fb0.
package screen

import "github.com/hexpupper/pm3dbg/internal/event"

const historyMax = 4

type Screen struct {
	r   *renderer
	fb  *fb
	con *console
}

// Open maps the framebuffer and takes it from the console.
func Open() (*Screen, error) {
	f, err := openFB()
	if err != nil {
		return nil, err
	}
	con, err := takeConsole()
	if err != nil {
		return nil, err
	}
	return &Screen{r: newRenderer(), fb: f, con: con}, nil
}

func (s *Screen) Show(st *State) { s.fb.show(s.r.draw(st)) }

// Close hands the framebuffer back to the console.
func (s *Screen) Close() { s.con.release() }

// State is everything on screen.
type State struct {
	hero    *event.Read
	history []event.Read // reads before the hero, newest first
	count   int
	nfcOK   bool
	scanOK  bool
}

// SetStatus updates the reader and scanner dots and reports whether they changed.
func (s *State) SetStatus(nfc, scan bool) bool {
	if nfc == s.nfcOK && scan == s.scanOK {
		return false
	}
	s.nfcOK, s.scanOK = nfc, scan
	return true
}

func (s *State) Add(r event.Read) {
	if s.hero != nil {
		s.history = append([]event.Read{*s.hero}, s.history...)
		s.history = s.history[:min(len(s.history), historyMax)]
	}
	s.hero = &r
	s.count++
}
