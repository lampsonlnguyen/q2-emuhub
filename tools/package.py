#!/usr/bin/env python3
"""Package the Q2 card with generated native icons."""
import pathlib
import struct
import sys
import zipfile

stage = pathlib.Path(sys.argv[1])
out = pathlib.Path(sys.argv[2])
binary = stage / "q2-emuhub"
data = bytearray(binary.read_bytes())
assert data[:7] == b"\x7fELF\x01\x01\x01" and struct.unpack_from("<H", data, 18)[0] == 8
flags = struct.unpack_from("<I", data, 36)[0]
struct.pack_into("<I", data, 36, flags | 0x400)
binary.write_bytes(data)

with zipfile.ZipFile(out,"w",zipfile.ZIP_DEFLATED) as z:
    for name in ["q2app","q2-emuhub","cacert.pem","icon.png","icon-40.png","pane.png"]:
        info=zipfile.ZipInfo(".emuhub/"+name,(2026,1,1,0,0,0))
        info.compress_type=zipfile.ZIP_DEFLATED
        info.external_attr=(0o100000 | (0o755 if name in ("q2-emuhub",) else 0o644))<<16
        z.writestr(info,(stage/name).read_bytes())
    for art in sorted((stage/"artwork").iterdir()):  # the console art, as plain files
        info=zipfile.ZipInfo(".emuhub/artwork/"+art.name,(2026,1,1,0,0,0))
        info.compress_type=zipfile.ZIP_STORED if art.suffix==".gif" else zipfile.ZIP_DEFLATED
        info.external_attr=(0o100000 | 0o644)<<16
        z.writestr(info,art.read_bytes())
print(out)
