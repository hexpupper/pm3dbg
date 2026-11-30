// pm3dbg is a debug/demo reader for the PROXmobil3 that replaces nx: it shows
// each card tap and barcode scan on the screen and plays a sound.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/hexpupper/pm3dbg/internal/app"
	"github.com/hexpupper/pm3dbg/internal/service"
)

type command struct {
	name, args, usage string
	run               func(args []string) error
}

var commands = []command{
	{"run", "", "the reader app (foreground)", run},
	{"install", "[-now]", "install to /init/pm3dbg and the autorun hook; -now also starts it", install},
	{"uninstall", "", "remove it and start nx again", func([]string) error { return service.Uninstall() }},
	{"boot", "", "boot hook: stop nx, start the app unless running", func([]string) error { return service.Boot() }},
}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
	}

	for _, c := range commands {
		if c.name != os.Args[1] {
			continue
		}
		if err := c.run(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	usage()
}

func usage() {
	fmt.Fprint(os.Stderr, "usage: pm3dbg <command>\n\n")
	for _, c := range commands {
		fmt.Fprintf(os.Stderr, "  %-16s %s\n", strings.TrimSpace(c.name+" "+c.args), c.usage)
	}
	os.Exit(2)
}

func run([]string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	return app.Run(ctx)
}

func install(args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	now := fs.Bool("now", false, "also start it")
	fs.Parse(args)
	return service.Install(*now)
}
