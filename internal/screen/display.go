package screen

import (
	"image"
	"os"

	"golang.org/x/sys/unix"
)

const (
	fbW, fbH   = 800, 480
	kdSetMode  = 0x4B3A
	kdText     = 0
	kdGraphics = 1
)

// console keeps fbcon off the framebuffer while the app owns it.
type console struct{ tty *os.File }

func takeConsole() (*console, error) {
	tty, err := os.OpenFile("/dev/tty1", os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}

	// Turn off the blank timer that Qt leaves armed when nx exits.
	tty.WriteString("\033[9;0]")
	os.WriteFile("/sys/class/graphics/fbcon/cursor_blink", []byte("0"), 0)

	if err := unix.IoctlSetInt(int(tty.Fd()), kdSetMode, kdGraphics); err != nil {
		tty.Close()
		return nil, err
	}
	return &console{tty: tty}, nil
}

func (c *console) release() {
	unix.IoctlSetInt(int(c.tty.Fd()), kdSetMode, kdText)
	c.tty.Close()
}

// fb is /dev/fb0 mapped: 800x480, 32 bpp BGRX, stride 3200.
type fb struct{ mem []byte }

func openFB() (*fb, error) {
	f, err := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	mem, err := unix.Mmap(int(f.Fd()), 0, fbW*fbH*4, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	return &fb{mem: mem}, nil
}

func (f *fb) show(img *image.RGBA) {
	src := img.Pix
	for i := 0; i < len(src); i += 4 {
		f.mem[i] = src[i+2]
		f.mem[i+1] = src[i+1]
		f.mem[i+2] = src[i]
		f.mem[i+3] = 0
	}
}
