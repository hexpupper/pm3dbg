// Package uart opens the unit's serial ports as raw 115200 8N1 links.
package uart

import (
	"time"

	"go.bug.st/serial"
)

// ReadTimeout is the longest a Read waits; it then returns with whatever
// arrived, possibly nothing.
const ReadTimeout = 100 * time.Millisecond

// Open opens path with its buffers flushed.
func Open(path string) (serial.Port, error) {
	p, err := serial.Open(path, &serial.Mode{BaudRate: 115200})
	if err != nil {
		return nil, err
	}

	if err := p.SetReadTimeout(ReadTimeout); err != nil {
		p.Close()
		return nil, err
	}
	p.ResetInputBuffer()
	p.ResetOutputBuffer()

	return p, nil
}
