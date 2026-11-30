// Package sound plays the tap and scan tones on the speakers.
package sound

import (
	"encoding/binary"
	"log"
	"math"
	"os"
	"os/exec"
	"sync"

	"github.com/hexpupper/pm3dbg/internal/event"
)

const (
	sampleRate = 48000
	pcmLevel   = "70%"
	tapWAV     = "/tmp/pm3dbg-tap.wav"
	scanWAV    = "/tmp/pm3dbg-scan.wav"
	warmWAV    = "/tmp/pm3dbg-warm.wav"
	pmdownTime = "/sys/devices/soc0/sound/2028000.ssi-tlv320aic32x4-hifi/pmdown_time"
)

type Player struct {
	mu   sync.Mutex
	cur  *exec.Cmd
	path map[event.Kind]string
}

// New sets up ALSA, writes the tones to /tmp and warms up the codec.
func New() (*Player, error) {
	setupMixer()
	if err := writeTones(); err != nil {
		return nil, err
	}
	warmUp()
	return &Player{path: map[event.Kind]string{event.NFC: tapWAV, event.Barcode: scanWAV}}, nil
}

// Play cuts off whatever is still playing. aplay must read a file: piped input
// is silent on this unit.
func (s *Player) Play(k event.Kind) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cur != nil {
		s.cur.Process.Kill()
	}
	c := exec.Command("aplay", "-q", s.path[k])
	if err := c.Start(); err != nil {
		log.Printf("sound: %v", err)
		s.cur = nil
		return
	}
	s.cur = c
	go c.Wait()
}

func setupMixer() {
	// Routing and the 0 dB Line-Out baseline; PCM is the volume.
	for _, c := range [][]string{
		{"alsactl", "-f", "/etc/asound.state", "restore"},
		{"amixer", "-q", "-c", "0", "sset", "LO Driver Gain", "6"},
		{"amixer", "-q", "-c", "0", "sset", "PCM", pcmLevel},
	} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			log.Printf("sound: %v: %v %s", c, err, out)
		}
	}
}

func writeTones() error {
	for path, notes := range map[string][]note{
		tapWAV:  {{1319, 70}, {1760, 110}},
		scanWAV: {{988, 120}},
		warmWAV: {{0, 300}},
	} {
		if err := os.WriteFile(path, wav(notes), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func warmUp() {
	// The codec powers down 5 s after the last stream; powering back up pops and
	// ramps, so the next tone comes out quiet. Keep it powered after one silent
	// warm-up stream, played now while no one is listening for a tone.
	if err := os.WriteFile(pmdownTime, []byte("2147483647"), 0); err != nil {
		log.Printf("sound: %v", err)
	}
	if out, err := exec.Command("aplay", "-q", warmWAV).CombinedOutput(); err != nil {
		log.Printf("sound: warm-up: %v %s", err, out)
	}
}

type note struct {
	hz float64
	ms int
}

// wav renders notes as 16-bit stereo PCM, each with a short attack and decay.
func wav(notes []note) []byte {
	var pcm []byte
	for _, n := range notes {
		count := sampleRate * n.ms / 1000
		for i := range count {
			t := float64(i) / sampleRate
			env := math.Min(1, t/0.004) * math.Exp(-3*float64(i)/float64(count))
			v := int16(0.45 * env * math.Sin(2*math.Pi*n.hz*t) * math.MaxInt16)
			pcm = binary.LittleEndian.AppendUint16(pcm, uint16(v))
			pcm = binary.LittleEndian.AppendUint16(pcm, uint16(v))
		}
	}
	return append(wavHeader(len(pcm)), pcm...)
}

func wavHeader(pcmLen int) []byte {
	h := []byte("RIFF")
	h = binary.LittleEndian.AppendUint32(h, uint32(36+pcmLen))
	h = append(h, "WAVEfmt "...)
	h = binary.LittleEndian.AppendUint32(h, 16)
	h = binary.LittleEndian.AppendUint16(h, 1) // PCM
	h = binary.LittleEndian.AppendUint16(h, 2)
	h = binary.LittleEndian.AppendUint32(h, sampleRate)
	h = binary.LittleEndian.AppendUint32(h, sampleRate*4)
	h = binary.LittleEndian.AppendUint16(h, 4)
	h = binary.LittleEndian.AppendUint16(h, 16)
	h = append(h, "data"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(pcmLen))
	return h
}
