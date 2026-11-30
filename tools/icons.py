#!/usr/bin/env python3
"""Generate native Q2 icons from the approved controller design."""
import pathlib
import struct
import sys
import zlib

def rounded(x,y,a,b,c,d,r):
    return max(a+r-x,0,x-c+r)**2+max(b+r-y,0,y-d+r)**2 <= r*r

def pixel(x,y,pane):
    # Controller outline: capsule with a shallow central lower notch.
    def body(x,y,inset):
        return rounded(x,y,12+inset,29+inset,88-inset,71-inset,21-inset) and not (y>66-inset and abs(x-50)<9+inset)
    cross = (30<=x<=36 and 40<=y<=60) or (23<=x<=43 and 47<=y<=53)
    buttons = any((x-a)**2+(y-b)**2<=3.5**2 for a,b in ((68,40),(61,50),(75,50),(68,60)))
    if (body(x,y,0) and not body(x,y,4.5)) or cross or buttons:
        return (255,255,255,255)
    if pane or not rounded(x,y,0,0,100,100,22):
        return (0,0,0,0)
    v=round(35-20*y/100)
    return (v,v,v+3,255)

def png(n,pane):
    rows=bytearray()
    for y in range(n):
        rows.append(0)
        for x in range(n):
            samples=[pixel((x+(i+.5)/4)*100/n,(y+(j+.5)/4)*100/n,pane) for i in range(4) for j in range(4)]
            a=sum(c[3] for c in samples)
            rows.extend([round(sum(c[k]*c[3] for c in samples)/a) if a else 0 for k in range(3)]+[round(a/16)])
    def chunk(k,d):
        return struct.pack(">I",len(d))+k+d+struct.pack(">I",zlib.crc32(k+d)&0xffffffff)
    return b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",n,n,8,6,0,0,0))+chunk(b"IDAT",zlib.compress(rows,9))+chunk(b"IEND",b"")

if __name__=="__main__":
    out=pathlib.Path(sys.argv[1])
    out.mkdir(parents=True,exist_ok=True)
    for name,n,pane in (("icon.png",52,False),("icon-40.png",40,False),("pane.png",96,True)):
        (out/name).write_bytes(png(n,pane))
