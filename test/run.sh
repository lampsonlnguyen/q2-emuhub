#!/bin/sh
# Host tests for q2-emuhub (x86-64 Linux, clang, python3 with Pillow, the host's libcurl): the real
# launcher on fbshim.so's fake /dev/fb0, a GitHub made of files, test/fakegame as PSX Emu.
# AT_FONT names your Ronaldo .ttf; OUT (default test/out) gets the frames as PNGs.
set -e
cd "$(dirname "$0")/.."
OUT=${OUT:-test/out}
./test/hostbuild.sh
mkdir -p "$OUT"
python3 -I test/drive.py build/host "$OUT"
mkdir -p "$OUT/vi"
Q2_TEST_LANG=vi python3 -I test/drive.py build/host "$OUT/vi"
for f in "$OUT"/*.raw "$OUT"/vi/*.raw; do python3 -I test/view.py "$f" "${f%.raw}.png" && rm "$f"; done

sh ./test/crash.sh
