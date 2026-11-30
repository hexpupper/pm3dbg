// Package event is the card tap or barcode scan passed from the input devices to
// the screen and speaker.
package event

import (
	"fmt"
	"strings"
	"time"
)

type Kind int

const (
	NFC Kind = iota
	Barcode
)

// Read is one card tap or barcode scan.
type Read struct {
	Kind     Kind
	Time     time.Time
	Badge    string
	TypeName string
	Value    string // as displayed
	Raw      string // barcode text as received
	Fields   []Field
}

// Field is one labeled detail of a read, such as ATQA or the AIM ID.
type Field struct{ Key, Value string }

func (r Read) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s %q", r.Badge, r.Value, r.TypeName)
	for _, f := range r.Fields {
		fmt.Fprintf(&b, " %s=%s", f.Key, f.Value)
	}
	if r.Kind == Barcode {
		fmt.Fprintf(&b, " raw=%q", r.Raw)
	}
	return b.String()
}
