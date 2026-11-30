// Package app is the reader app: it shows each card tap and barcode scan on the
// screen and plays its tone.
package app

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/hexpupper/pm3dbg/internal/event"
	"github.com/hexpupper/pm3dbg/internal/pic"
	"github.com/hexpupper/pm3dbg/internal/reader"
	"github.com/hexpupper/pm3dbg/internal/scanner"
	"github.com/hexpupper/pm3dbg/internal/screen"
	"github.com/hexpupper/pm3dbg/internal/sound"
)

type app struct {
	screen  *screen.Screen
	sound   *sound.Player // nil when sound failed to set up
	reader  reader.Reader
	scanner scanner.Scanner
	state   screen.State
	repeats repeatFilter
}

// Run sets up the unit and shows reads until ctx ends.
func Run(ctx context.Context) error {
	if err := pic.Setup(); err != nil {
		return err
	}

	scr, err := screen.Open()
	if err != nil {
		return err
	}
	defer scr.Close()

	snd, err := sound.New()
	if err != nil {
		log.Printf("sound off: %v", err)
	}

	a := &app{screen: scr, sound: snd}
	a.loop(ctx)
	return nil
}

func (a *app) loop(ctx context.Context) {
	reads := make(chan event.Read, 8)
	go a.reader.Run(ctx, reads)
	scanDone := make(chan struct{})
	go a.scanner.Run(ctx, reads, scanDone)

	a.screen.Show(&a.state)

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			select {
			case <-scanDone:
			case <-time.After(5 * time.Second):
			}
			return
		case <-tick.C:
			if a.state.SetStatus(a.reader.Alive(), a.scanner.Connected()) {
				a.screen.Show(&a.state)
			}
		case rd := <-reads:
			a.handle(rd)
		}
	}
}

func (a *app) handle(rd event.Read) {
	now := time.Now()
	if a.repeats.seen(rd, now) {
		return
	}

	rd.Time = now
	a.state.Add(rd)
	fmt.Println(rd.Time.Format("15:04:05"), rd)
	if a.sound != nil {
		a.sound.Play(rd.Kind)
	}
	a.screen.Show(&a.state)
}

// repeatFilter drops repeats: a card held on the reader or a code held under the
// scanner repeats; it counts once until it has been gone for 2 s.
type repeatFilter struct {
	kind  event.Kind
	value string
	at    time.Time
}

func (f *repeatFilter) seen(rd event.Read, now time.Time) bool {
	repeat := rd.Kind == f.kind && rd.Value == f.value && now.Sub(f.at) < 2*time.Second
	f.kind, f.value, f.at = rd.Kind, rd.Value, now
	return repeat
}
