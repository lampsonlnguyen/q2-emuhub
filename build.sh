#!/bin/sh
# Builds q2-emuhub for the Shanling Q2 (Ingenic X2000, MIPS32r2 little-endian, glibc 2.28, o32 with
# FR=1 and NaN2008, as Q2 Pod's own helpers and the other card games are built) and lays out the card
# folder (after iPod Classic: Collection's build.sh).
#
#   AT_FONT=".../Ronaldo Regular.ttf" ./build.sh   -> dist/.emuhub/ (copy .emuhub to the card's root)
#
# Needs clang, ld.lld and python3 with Pillow, no MIPS sysroot: sysroot/include declares what the
# launcher uses, and the stub libraries made by sysroot/stubs/gen.py carry the real sonames and symbol
# versions, so on the Q2 the rootfs's own libc, libpthread and libdl are what run (and its libcurl,
# opened at run time). rt/ is glibc's crt1 and libgcc's 64-bit division.
#
# The type is baked from Ronaldo (tools/font.py, AT_FONT: the font isn't in this repository).
# cacert.pem is Mozilla's roots (CACERT, by default Python's certifi bundle), for GitHub's certificates.
set -e
cd "$(dirname "$0")"

TARGET="--target=mipsel-linux-gnu -march=mips32r2 -mabi=32 -mfp64 -mnan=2008 -mabs=2008"
# -G0: no $gp-relative small data. glibc calls main with its own $gp (libc is PIC), so a
# gp-relative global in our non-PIC code would land in libc's memory.
COMMON="$TARGET -mabicalls -fno-pic -G0 -O2 -fno-strict-aliasing -ffunction-sections -fdata-sections \
        -fno-stack-protector -fno-unwind-tables -fno-asynchronous-unwind-tables -fno-math-errno"
STRICT="-Wall -Wextra -Wno-unused-parameter -Werror"

rm -rf build/obj
mkdir -p build/obj
python3 sysroot/stubs/gen.py build/stubs
python3 tools/font.py build/font_data.c
for src in src/*.c build/font_data.c; do
    clang $COMMON -nostdlibinc -isystem sysroot/include -Isrc $STRICT -c "$src" -o build/obj/$(basename "$src" .c).o
done
for src in rt/*.c; do
    clang $COMMON -nostdlibinc -isystem sysroot/include -w -c "$src" -o build/obj/rt_$(basename "$src" .c).o
done

ld.lld -m elf32ltsmip -e __start --dynamic-linker /lib/ld-linux-mipsn8.so.1 \
    --image-base=0x400000 -z noexecstack --gc-sections --hash-style=sysv --build-id=none -s \
    --export-dynamic-symbol=_IO_stdin_used \
    --as-needed build/obj/*.o build/stubs/libpthread.so.0 build/stubs/libdl.so.2 build/stubs/libc.so.6 \
    -o build/q2-emuhub

CACERT=${CACERT:-$(python3 -c 'import certifi; print(certifi.where())')}
rm -rf dist
mkdir -p dist/.emuhub/assets
cp build/q2-emuhub dist/.emuhub/q2-emuhub
cp card/.emuhub/q2app catalog.txt dist/.emuhub/
cp card/.emuhub/assets/look.q2l card/.emuhub/assets/*.q2m card/.emuhub/assets/[0-9]*.txt dist/.emuhub/assets/
# The languages Q2 Pod can be set to (tools/langpack.py).
python3 tools/langpack.py check
mkdir -p dist/.emuhub/lang
cp lang/*.q2l dist/.emuhub/lang/
python3 tools/arduboy-model.py dist/.emuhub/assets/10-arduboy.q2m
cp "$CACERT" dist/.emuhub/assets/cacert.pem
echo "built: build/q2-emuhub ($(wc -c < build/q2-emuhub) bytes), card folder: dist/.emuhub"
