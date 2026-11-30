// Package service installs pm3dbg on the unit and starts it in place of nx.
package service

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const (
	installDir = "/init/pm3dbg"
	installBin = installDir + "/pm3dbg"
	hookPath   = "/init/autorun/96-pm3dbg.sh"
	hook       = "#!/bin/sh\nexec " + installBin + " boot\n"
	unit       = "pm3dbg"
)

// Install copies this binary to /init/pm3dbg and adds the autorun hook. With now
// set, it also starts it, replacing a running copy.
func Install(now bool) error {
	exe, err := self()
	if err != nil {
		return err
	}

	if exe != installBin {
		if err := copyExe(exe, installBin); err != nil {
			return err
		}
	}
	if err := os.WriteFile(hookPath, []byte(hook), 0o755); err != nil {
		return err
	}

	// The unit is usually powered off by cutting power, and ext4 then loses files
	// written in the last ~30 s as empty files.
	unix.Sync()

	fmt.Println("installed", installBin, "and", hookPath)

	if now {
		return start(installBin)
	}
	return nil
}

// copyExe writes a temp file and renames it over dst, so a running copy of dst
// does not fail the install with ETXTBSY.
func copyExe(src, dst string) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(dir, ".pm3dbg-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), dst)
}

// Boot starts the app unless it is already running, as when a USB stick started
// it first. It runs from the autorun hook before nx starts, so it must return quickly.
func Boot() error {
	if exec.Command("systemctl", "is-active", "--quiet", unit).Run() == nil {
		fmt.Println(unit, "already running")
		return nil
	}

	exe, err := self()
	if err != nil {
		return err
	}
	return start(exe)
}

// start stops nx and starts bin as the transient systemd unit, replacing a
// running copy.
func start(bin string) error {
	systemctl("stop", "nx.service", "init-abtproxy.service")

	// Clear a previous run; both fail harmlessly when there is none.
	exec.Command("systemctl", "stop", unit).Run()
	exec.Command("systemctl", "reset-failed", unit).Run()

	out, err := exec.Command("systemd-run", "--unit="+unit,
		"-p", "Restart=on-failure", "-p", "RestartSec=2", bin, "run").CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-run: %v: %s", err, out)
	}
	fmt.Println("started", unit)
	return nil
}

// Uninstall removes the hook and the binary and starts nx again.
func Uninstall() error {
	if err := os.Remove(hookPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	systemctl("stop", unit)
	if err := os.RemoveAll(installDir); err != nil {
		return err
	}

	unix.Sync() // See Install.

	systemctl("start", "init-abtproxy.service", "nx.service")
	fmt.Println("uninstalled, nx started")
	return nil
}

// self is the path of the running binary.
func self() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func systemctl(args ...string) {
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		log.Printf("systemctl %v: %v %s", args, err, out)
	}
}
