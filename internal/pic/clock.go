package pic

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const rtcSinceEpoch = "/sys/class/rtc/rtc0/since_epoch"

var reUTCOffset = regexp.MustCompile(`UTCOffset=(-?\d+)`)

// utcOffset reads UTCOffset (minutes) from the internal EEPROM's [GeraeteParam].
func (c controller) utcOffset() (int, error) {
	r, err := c.port.Request(typeEEPROMRead, []byte{0x18, 0, 0, 0, 0, 0, 0x80}, 2*time.Second)
	if err != nil {
		return 0, err
	}
	if r == nil || len(r.Data) < 5 {
		return 0, fmt.Errorf("no internal EEPROM reply")
	}

	m := reUTCOffset.FindSubmatch(r.Data[5:])
	if m == nil {
		return 0, fmt.Errorf("no UTCOffset in internal EEPROM")
	}
	return strconv.Atoi(string(m[1]))
}

// fixClock applies the EEPROM's UTC offset, as nx does at startup. The RTC holds
// local time but the kernel reads it as UTC, so the clock is off by the offset
// until something corrects it. A clock that no longer matches the RTC has already
// been corrected (by nx, or an earlier run) and is left alone.
func (c controller) fixClock() error {
	now := time.Now()
	match, err := matchesRTC(now)
	if err != nil {
		return err
	}
	if !match {
		return nil
	}

	off, err := c.utcOffset()
	if err != nil {
		return err
	}

	fixed := now.Add(-time.Duration(off) * time.Minute)
	tv := unix.NsecToTimeval(fixed.UnixNano())
	if err := unix.Settimeofday(&tv); err != nil {
		return err
	}
	log.Printf("clock: applied UTCOffset %d, now %s", off, fixed.Format(time.DateTime))
	return nil
}

// matchesRTC reports whether t is within 30 s of the RTC.
func matchesRTC(t time.Time) (bool, error) {
	b, err := os.ReadFile(rtcSinceEpoch)
	if err != nil {
		return false, err
	}
	rtc, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return false, err
	}

	d := t.Unix() - rtc
	return d >= -30 && d <= 30, nil
}
