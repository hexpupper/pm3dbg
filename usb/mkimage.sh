#!/bin/sh
# Builds a gzipped MP_SD stick image: an MBR with one FAT32 partition holding
# autorun.sh and the binary as pm3dbg.
# Usage: mkimage.sh <pm3dbg binary> <out.img.gz>
set -eu

# FAT stores local time; UTC keeps a 1980 SOURCE_DATE_EPOCH from wrapping.
export TZ=UTC

bin=$1
out=$2
dir=$(dirname "$0")

img=$(mktemp)
trap 'rm -f "$img"' EXIT

# One 64 MiB partition at 1 MiB; FAT32 needs at least 65525 clusters.
dd if=/dev/zero of="$img" bs=1048576 count=0 seek=65 2>/dev/null
echo 'start=2048, size=131072, type=c' | sfdisk -q "$img"
mformat -i "$img@@1M" -T 131072 -h 64 -s 32 -F -v MP_SD ::
mcopy -i "$img@@1M" "$dir/autorun.sh" ::/autorun.sh
mcopy -i "$img@@1M" "$bin" ::/pm3dbg

gzip -9n <"$img" >"$out"
