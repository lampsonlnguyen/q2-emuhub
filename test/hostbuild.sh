#!/bin/sh
# host build of Emu Hub (x86-64 Linux), for the tests: the host's libcurl stands in for the Q2's
set -e
cd "$(dirname "$0")/.."
mkdir -p build/host
python3 tools/font.py build/font_data.c
clang -DHOST -O2 -g -fno-math-errno -Wall -Wextra -Wno-unused-parameter -Werror -Isrc -pthread src/*.c build/font_data.c -o build/host/q2-emuhub -ldl
clang -shared -fPIC -O1 -w test/fbshim.c -o build/host/fbshim.so -ldl
clang -O1 -Wall -Werror test/fakegame.c -o build/host/fakegame
