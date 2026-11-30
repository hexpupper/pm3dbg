#!/bin/sh
# Run from an MP_SD stick by the PROXdongl3 [TestMode] payload. pm3dbg runs from
# /tmp, so nothing is installed and the stick can come out.
HERE=$(cd "$(dirname "$0")" && pwd)
cp "$HERE/pm3dbg" /tmp/pm3dbg && chmod 755 /tmp/pm3dbg && /tmp/pm3dbg boot
