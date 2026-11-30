// Package pic sets up the PIC32 power controller on /dev/ttymxc2.
package pic

import (
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"github.com/hexpupper/pm3dbg/internal/ipp"
)

const (
	tty = "/dev/ttymxc2"

	typeRead       = 0x02
	typeWrite      = 0x04
	typeEEPROMRead = 0x0a

	keyAmp          = 0x07E0
	keyWatchdog     = 0x4003
	keyBacklightMin = 0x4030
	keyBacklightMax = 0x4031

	backlight = 10000
)

// Setup disables the watchdog once; an expired watchdog powers this unit off and
// it stays off until the power button is pressed.
func Setup() error {
	p, err := ipp.Open(tty)
	if err != nil {
		return err
	}
	defer p.Close()
	c := controller{p}

	if err := c.disableWatchdog(); err != nil {
		return err
	}
	log.Print("watchdog disabled")

	if err := c.write8(keyAmp, 1); err != nil {
		return err
	}
	if err := c.write16(keyBacklightMin, backlight); err != nil {
		return err
	}
	if err := c.write16(keyBacklightMax, backlight); err != nil {
		return err
	}

	if err := c.fixClock(); err != nil {
		log.Printf("clock: %v", err)
	}
	return nil
}

type controller struct{ port *ipp.Port }

func (c controller) write(key uint16, val []byte) error {
	data := append(binary.BigEndian.AppendUint16(nil, key), val...)
	_, err := c.port.Request(typeWrite, data, time.Second)
	return err
}

func (c controller) write8(key uint16, val byte) error {
	return c.write(key, []byte{val})
}

func (c controller) write16(key, val uint16) error {
	return c.write(key, binary.BigEndian.AppendUint16(nil, val))
}

// read16 returns a u16 value; the reply is the key echoed, then the value.
func (c controller) read16(key uint16) (uint16, bool) {
	r, err := c.port.Request(typeRead, binary.BigEndian.AppendUint16(nil, key), time.Second)
	if err != nil || r == nil || len(r.Data) < 4 {
		return 0, false
	}
	return binary.BigEndian.Uint16(r.Data[2:4]), true
}

// disableWatchdog writes timeout 0 and confirms it by reading it back.
func (c controller) disableWatchdog() error {
	for range 3 {
		if err := c.write16(keyWatchdog, 0); err != nil {
			return err
		}
		if v, ok := c.read16(keyWatchdog); ok && v == 0 {
			return nil
		}
	}
	return fmt.Errorf("watchdog 0x4003 did not read back 0")
}
