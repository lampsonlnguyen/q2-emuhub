#!/usr/bin/env python3
"""Generate original controller icons and package the Q2 card."""
import pathlib
import struct
import sys
import zipfile
import zlib

stage = pathlib.Path(sys.argv[1])
out = pathlib.Path(sys.argv[2])
binary = stage / "q2-ipodgames"
data = bytearray(binary.read_bytes())
assert data[:7] == b"\x7fELF\x01\x01\x01" and struct.unpack_from("<H", data, 18)[0] == 8
flags = struct.unpack_from("<I", data, 36)[0]
struct.pack_into("<I", data, 36, flags | 0x400)
binary.write_bytes(data)

def chunk(kind, data):
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xffffffff)

def icon(n, pane=False):
    rows = bytearray()
    for y in range(n):
        rows.append(0)
        for x in range(n):
            u, v = (x+.5)/n, (y+.5)/n
            disc = (u-.5)**2+(v-.5)**2 < .46**2
            body = .15 < u < .85 and .32 < v < .69 and ((u-.5)/.38)**2+((v-.505)/.24)**2 < 1
            cross = (.26<u<.42 and .47<v<.54) or (.305<u<.375 and .425<v<.585)
            dot = (u-.64)**2+(v-.46)**2<.033**2 or (u-.73)**2+(v-.55)**2<.033**2
            if pane:
                rgba = (255,255,255,255 if body and not (cross or dot) else 0)
            else:
                rgba = (30,95,155,255) if disc else (0,0,0,0)
                if body: rgba = (235,245,255,255)
                if cross or dot: rgba = (30,95,155,255)
            rows.extend(rgba)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR",struct.pack(">IIBBBBB",n,n,8,6,0,0,0)) + chunk(b"IDAT",zlib.compress(rows)) + chunk(b"IEND",b"")

for name, n, pane in [("icon.png",52,False),("icon-40.png",40,False),("pane.png",96,True)]:
    (stage/name).write_bytes(icon(n,pane))
with zipfile.ZipFile(out,"w",zipfile.ZIP_DEFLATED) as z:
    for name in ["q2app","run","q2-ipodgames","cacert.pem","icon.png","icon-40.png","pane.png"]:
        info=zipfile.ZipInfo(".ipodgames/"+name,(2026,1,1,0,0,0))
        info.compress_type=zipfile.ZIP_DEFLATED
        info.external_attr=(0o100000 | (0o755 if name in ("run","q2-ipodgames") else 0o644))<<16
        z.writestr(info,(stage/name).read_bytes())
print(out)
