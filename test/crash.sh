#!/bin/sh
# A crash while Downloads asks GitHub: the log gets a "crash: signal 11" line, the input socket goes,
# and the signal still ends Emu-Hub. Also checks OpenSSL is found through libcurl's own handle.
set -e
cd "$(dirname "$0")/.."
R=$(pwd)
T=$(mktemp -d)
A=$T/card/.emuhub
mkdir -p "$A"
cp build/host/q2-emuhub catalog.txt card/.emuhub/q2app "$A/"
cp -r card/.emuhub/assets "$A/"
rm -f /tmp/q2-emuhub.input.sock
cd "$T"
LD_PRELOAD=$R/build/host/fbshim.so FB_DUMP=$T/fb.raw FB_MEM=$T/fb.mem AT_API=file:///nonexistent AT_TEST_DELAY_MS=4000 "$A/q2-emuhub" &
P=$!
sleep 2
python3 -c "
import socket; s = socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM)
for m in (b't d 49 40', b't u 49 40'): s.sendto(m, '/tmp/q2-emuhub.input.sock')"
sleep 1.5
kill -SEGV $P
code=0; wait $P || code=$?
fail=0
grep -q "^crash: signal 11" "$A/emuhub.log" && echo "ok: a crash writes its line to the log" || { echo "FAIL: no crash line"; fail=1; }
[ $code -eq 139 ] && echo "ok: the signal still ends Emu-Hub" || { echo "FAIL: exit $code"; fail=1; }
[ ! -e /tmp/q2-emuhub.input.sock ] && echo "ok: the input socket goes" || { echo "FAIL: socket left"; fail=1; }
grep -q "certificate dates unchecked" "$A/emuhub.log" && echo "ok: OpenSSL found through libcurl" || { echo "FAIL: OpenSSL not found through libcurl"; fail=1; }
rm -rf "$T"
exit $fail
