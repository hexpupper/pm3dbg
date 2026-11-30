# pm3dbg

A debug/demo reader for the INIT PROXmobil3 that runs in place of the stock nx
app. Tap a card or scan a barcode and the screen shows what was read, with a
sound from the speakers. Cards show UID, type, ATQA, SAK and ATS (no keys
needed); barcodes show the decoded text and symbology.

Device protocols and access are documented in
[proxmobil3-toolkit](https://github.com/hexpupper/proxmobil3-toolkit). You need
root SSH on the unit first.

## Install

Download `pm3dbg_<version>_linux_armv7` from
[Releases](https://github.com/hexpupper/pm3dbg/releases), then:

```sh
scp -O pm3dbg_<version>_linux_armv7 root@<unit>:/tmp/pm3dbg
ssh root@<unit> /tmp/pm3dbg install -now
```

`install` copies the binary to `/init/pm3dbg/` and adds the autorun hook
`/init/autorun/96-pm3dbg.sh`, which starts it at every boot instead of nx.
`-now` also starts it immediately. Nothing on the read-only rootfs changes.

To go back to stock:

```sh
ssh root@<unit> /init/pm3dbg/pm3dbg uninstall
```

Logs, one line per read: `journalctl -u pm3dbg -f`.

## Run from a USB stick

With a PROXdongl3 plugged in, pm3dbg can run from a USB stick without installing
anything. Flash `pm3dbg_<version>_mp_sd.img.gz` from
[Releases](https://github.com/hexpupper/pm3dbg/releases) with
[Etcher](https://etcher.balena.io) or `dd` (this erases the stick), plug it in and
power on.

```sh
gunzip -c pm3dbg_<version>_mp_sd.img.gz | sudo dd of=/dev/rdiskN bs=1m            # macOS
gunzip -c pm3dbg_<version>_mp_sd.img.gz | sudo dd of=/dev/sdX bs=1M conv=fsync   # Linux
```

Pull the stick and power-cycle to go back to nx.

## Build

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags="-s -w" ./cmd/pm3dbg
```

Pushing a `v*` tag builds a release with GoReleaser.

## Notes

- pm3dbg disables the PIC32 watchdog once at startup. An expired watchdog powers
  the unit off, and on a bench supply it stays off until the power button is
  pressed.
- The RTC holds local time but the kernel reads it as UTC. When the clock still
  matches the RTC, pm3dbg applies the internal EEPROM's `UTCOffset` to correct it.
- At startup it restarts the reader app (`0x10 02`) so taps arrive keyless even
  if nx initialized the reader earlier.
- It turns on AIM ID and every disabled symbology on the scanner, unsaved, and
  turns them back off when it exits.
- `pm3dbg run` runs it in the foreground over SSH, after `pm3.py nx-stop`.

Fonts: Inter and JetBrains Mono, SIL Open Font License (see `fonts/`).
