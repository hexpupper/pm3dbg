package screen

import (
	_ "embed"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/hexpupper/pm3dbg/internal/event"
)

var (
	//go:embed fonts/Inter-Regular.ttf
	interRegularTTF []byte
	//go:embed fonts/Inter-Bold.ttf
	interBoldTTF []byte
	//go:embed fonts/JetBrainsMono-Regular.ttf
	monoRegularTTF []byte
	//go:embed fonts/JetBrainsMono-Bold.ttf
	monoBoldTTF []byte
)

var (
	interRegular = mustParse(interRegularTTF)
	interBold    = mustParse(interBoldTTF)
	monoRegular  = mustParse(monoRegularTTF)
	monoBold     = mustParse(monoBoldTTF)
)

var (
	colBG    = rgb(0x0b1020)
	colText  = rgb(0xe8ecf6)
	colMuted = rgb(0x9aa6c8)
	colKey   = rgb(0x8b97bb)
	colDim   = rgb(0x7884aa)
	colRule  = rgb(0x1c2547)
	colBar   = rgb(0x111833)
	colOK    = rgb(0x22c55e)
	colBad   = rgb(0xef4444)
	colWhite = rgb(0xffffff)

	badgeCol = map[event.Kind]color.RGBA{event.NFC: rgb(0x1d4ed8), event.Barcode: rgb(0xb45309)}
	glowCol  = map[event.Kind]color.RGBA{event.NFC: rgb(0x2563eb), event.Barcode: rgb(0xd97706)}
)

const (
	marginX   = 40
	contentW  = fbW - 2*marginX
	headerTop = 30
	headerH   = 26
	heroTop   = 72

	historyTop    = 220
	rowH          = 37
	timeColW      = 86
	badgeColW     = 64
	historyColGap = 16

	barH    = 34
	barPadX = 32
	dotD    = 10
	dotGap  = 8
	itemGap = 18
)

func rgb(v uint32) color.RGBA {
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
}

func mustParse(ttf []byte) *opentype.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	return f
}

type faceKey struct {
	f    *opentype.Font
	size float64
}

type renderer struct {
	faces map[faceKey]font.Face
	bg    map[event.Kind]*image.RGBA
	img   *image.RGBA
}

func newRenderer() *renderer {
	r := &renderer{
		faces: map[faceKey]font.Face{},
		bg:    map[event.Kind]*image.RGBA{},
		img:   image.NewRGBA(image.Rect(0, 0, fbW, fbH)),
	}
	for k, c := range glowCol {
		r.bg[k] = glow(c)
	}
	return r
}

// glow is the background: navy with a soft accent-colored light off the top right.
func glow(c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, fbW, fbH))
	const cx, cy, inner, falloff, strength = 740.0, 0.0, 80.0, 340.0, 0.38
	for y := range fbH {
		for x := range fbW {
			d := math.Hypot(float64(x)-cx, float64(y)-cy)
			t := math.Max(0, math.Min(1, (inner+falloff-d)/falloff))
			a := strength * t * t * (3 - 2*t)
			i := img.PixOffset(x, y)
			img.Pix[i] = mix(colBG.R, c.R, a)
			img.Pix[i+1] = mix(colBG.G, c.G, a)
			img.Pix[i+2] = mix(colBG.B, c.B, a)
			img.Pix[i+3] = 0xff
		}
	}
	return img
}

func mix(a, b uint8, t float64) uint8 {
	return uint8(float64(a)*(1-t) + float64(b)*t + 0.5)
}

func (r *renderer) face(f *opentype.Font, size float64) font.Face {
	k := faceKey{f, size}
	if fc, ok := r.faces[k]; ok {
		return fc
	}
	fc, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	r.faces[k] = fc
	return fc
}

func (r *renderer) draw(s *State) *image.RGBA {
	if s.hero == nil {
		copy(r.img.Pix, r.bg[event.NFC].Pix)
		r.idle()
	} else {
		copy(r.img.Pix, r.bg[s.hero.Kind].Pix)
		r.heroRead(s.hero)
	}
	r.historyRows(s.history)
	r.statusBar(s)
	return r.img
}

func (r *renderer) idle() {
	f := r.face(interRegular, 18)
	r.text(f, marginX, centerBase(f, headerTop, headerH), colMuted, "pm3dbg")

	big := r.face(interBold, 44)
	r.text(big, marginX, heroTop+ascent(big), colText, "Tap a card or scan a code")
}

func (r *renderer) heroRead(rd *event.Read) {
	style := badgeStyle{face: r.face(interBold, 16), h: headerH, padX: 12}
	bw := r.badge(marginX, headerTop, style, rd.Badge, badgeCol[rd.Kind])
	tf := r.face(interRegular, 18)
	r.text(tf, marginX+bw+10, centerBase(tf, headerTop, headerH), colMuted, rd.TypeName)

	y := heroTop
	if rd.Kind == event.NFC {
		y = r.uid(y, rd.Value)
	} else {
		y = r.barcodeText(y, rd.Value)
	}

	r.fields(y+14, rd.Fields)
}

// uid draws a card UID at top and returns the y below it.
func (r *renderer) uid(top int, s string) int {
	f := r.face(monoBold, 54)
	if measure(f, s) > contentW {
		f = r.face(monoBold, 40) // 10-byte UIDs
	}
	r.text(f, marginX, top+ascent(f), colText, s)
	return top + lineH(f)
}

// barcodeText draws scanned text at top and returns the y below it. Up to two
// lines at 34 px, else up to three at 26 px.
func (r *renderer) barcodeText(top int, s string) int {
	f := r.face(monoBold, 34)
	lines := wrap(f, s, contentW)
	lh := 42
	if len(lines) > 2 {
		f = r.face(monoBold, 26)
		lines = clampLines(f, wrap(f, s, contentW), 3, contentW)
		lh = 32
	}

	y := top
	for _, l := range lines {
		r.text(f, marginX, y+(lh-lineH(f))/2+ascent(f), colText, l)
		y += lh
	}
	return y
}

// fields draws a read's key/value pairs in one row at top.
func (r *renderer) fields(top int, fields []event.Field) {
	f := r.face(monoRegular, 18)
	base := top + ascent(f)
	x := marginX
	for _, fl := range fields {
		x = r.text(f, x, base, colKey, fl.Key) + 8
		x = r.text(f, x, base, colText, fl.Value) + 28
	}
}

func (r *renderer) historyRows(rows []event.Read) {
	f := r.face(monoRegular, 17)
	style := badgeStyle{face: r.face(interBold, 12), w: 52, h: 18}

	const timeX = marginX
	const badgeX = timeX + timeColW + historyColGap
	const dataX = badgeX + badgeColW + historyColGap
	typeW := 0
	for _, rd := range rows {
		typeW = max(typeW, measure(f, rd.TypeName))
	}
	right := fbW - marginX
	dataW := right - typeW - historyColGap - dataX

	for i, rd := range rows {
		top := historyTop + i*rowH
		base := centerBase(f, top, rowH)
		r.fill(marginX, top, contentW, 1, colRule)
		r.text(f, timeX, base, colDim, rd.Time.Format("15:04:05"))
		r.badge(badgeX, top+(rowH-style.h)/2, style, rd.Badge, badgeCol[rd.Kind])
		r.text(f, dataX, base, colText, ellipsize(f, rd.Value, dataW))
		r.text(f, right-measure(f, rd.TypeName), base, colDim, rd.TypeName)
	}
}

func (r *renderer) statusBar(s *State) {
	top := fbH - barH
	r.fill(0, top, fbW, barH, colBar)
	f := r.face(interRegular, 15)
	base := centerBase(f, top, barH)

	// Padded well in: the device bezel covers the panel's edges.
	r.text(f, barPadX, base, colMuted, "reads "+strconv.Itoa(s.count))

	items := []struct {
		label string
		ok    bool
	}{{"NFC", s.nfcOK}, {"SCAN", s.scanOK}}
	w := -itemGap
	for _, it := range items {
		w += measure(f, it.label) + dotGap + dotD + itemGap
	}

	x := fbW - barPadX - w
	for _, it := range items {
		x = r.text(f, x, base, colMuted, it.label) + dotGap
		c := colBad
		if it.ok {
			c = colOK
		}
		r.circle(x+dotD/2, top+barH/2, dotD/2, c)
		x += dotD + itemGap
	}
}

// badgeStyle sizes a badge. A zero w fits the label plus padX on each side.
type badgeStyle struct {
	face font.Face
	w, h int
	padX int
}

// badge draws a pill with a centered label and returns its width.
func (r *renderer) badge(x, y int, s badgeStyle, label string, c color.RGBA) int {
	tw := measure(s.face, label)
	w := s.w
	if w == 0 {
		w = tw + 2*s.padX
	}
	r.pill(x, y, w, s.h, c)
	r.text(s.face, x+(w-tw)/2, centerBase(s.face, y, s.h), colWhite, label)
	return w
}

// text draws s with its baseline at y and returns the x where it ends.
func (r *renderer) text(f font.Face, x, y int, c color.Color, s string) int {
	d := font.Drawer{Dst: r.img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}
	d.DrawString(s)
	return d.Dot.X.Ceil()
}

func (r *renderer) fill(x, y, w, h int, c color.RGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			r.blend(xx, yy, c, 1)
		}
	}
}

// pill is a fully rounded rectangle, antialiased.
func (r *renderer) pill(x, y, w, h int, c color.RGBA) {
	rad := float64(h) / 2
	cy := float64(y) + rad
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			px, py := float64(xx)+0.5, float64(yy)+0.5
			cx := math.Max(float64(x)+rad, math.Min(float64(x+w)-rad, px))
			d := math.Hypot(px-cx, py-cy) - rad
			r.blend(xx, yy, c, math.Max(0, math.Min(1, 0.5-d)))
		}
	}
}

func (r *renderer) circle(cx, cy, rad int, c color.RGBA) {
	r.pill(cx-rad, cy-rad, 2*rad, 2*rad, c)
}

func (r *renderer) blend(x, y int, c color.RGBA, a float64) {
	if a <= 0 {
		return
	}
	i := r.img.PixOffset(x, y)
	p := r.img.Pix
	p[i] = mix(p[i], c.R, a)
	p[i+1] = mix(p[i+1], c.G, a)
	p[i+2] = mix(p[i+2], c.B, a)
}

func ascent(f font.Face) int { return f.Metrics().Ascent.Ceil() }

func lineH(f font.Face) int {
	m := f.Metrics()
	return (m.Ascent + m.Descent).Ceil()
}

// centerBase is the baseline that centers a line of f in a box of height h.
func centerBase(f font.Face, top, h int) int {
	m := f.Metrics()
	return top + (h+m.Ascent.Ceil()-m.Descent.Ceil())/2
}

func measure(f font.Face, s string) int { return font.MeasureString(f, s).Ceil() }

// wrap breaks s anywhere (barcode text has no reliable word breaks) to fit width.
func wrap(f font.Face, s string, width int) []string {
	var lines []string
	var cur strings.Builder
	for _, c := range s {
		if cur.Len() > 0 && measure(f, cur.String()+string(c)) > width {
			lines = append(lines, cur.String())
			cur.Reset()
		}
		cur.WriteRune(c)
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}

func clampLines(f font.Face, lines []string, n, width int) []string {
	if len(lines) <= n {
		return lines
	}
	lines = lines[:n]
	lines[n-1] = ellipsize(f, lines[n-1]+"...", width)
	return lines
}

func ellipsize(f font.Face, s string, width int) string {
	if measure(f, s) <= width {
		return s
	}
	rs := []rune(strings.TrimSuffix(s, "..."))
	for len(rs) > 0 && measure(f, string(rs)+"...") > width {
		rs = rs[:len(rs)-1]
	}
	return string(rs) + "..."
}
