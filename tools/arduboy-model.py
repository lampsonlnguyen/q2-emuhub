#!/usr/bin/env python3
"""Generate a small original Q2M2 Arduboy model for the EmuHub carousel.
Uses direct indexed textures and six faces, no downloaded art or mesh.
The label uses the same font selected by EmuHub's host build (AT_FONT).
"""
import math, os, struct, sys
from PIL import Image, ImageDraw, ImageFont

def front():
    im = Image.new("RGB", (128, 208), (216, 222, 223))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((2, 2, 125, 205), 9, outline=(130, 138, 139), width=2)
    d.rounded_rectangle((8, 12, 119, 83), 5, fill=(25, 29, 32))
    d.rectangle((15, 20, 112, 68), fill=(5, 8, 10))
    # Original illustrative pixels, not a commercial ROM screenshot.
    d.rectangle((18, 60, 109, 64), fill=(205, 221, 226))
    d.rectangle((35, 52, 46, 59), fill=(230, 238, 240))
    d.rectangle((39, 48, 44, 52), fill=(230, 238, 240))
    d.rectangle((78, 46, 86, 59), fill=(182, 205, 211))
    d.rectangle((93, 30, 96, 33), fill=(230, 238, 240))
    d.rectangle((22, 108, 38, 156), fill=(45, 48, 51))
    d.rectangle((6, 124, 54, 140), fill=(45, 48, 51))
    d.ellipse((68, 134, 90, 156), fill=(49, 52, 55))
    d.ellipse((96, 108, 118, 130), fill=(49, 52, 55))
    d.ellipse((74, 140, 80, 146), fill=(103, 110, 112))
    d.ellipse((102, 114, 108, 120), fill=(103, 110, 112))
    d.rounded_rectangle((19, 178, 109, 194), 3, outline=(172, 179, 180))
    d.text((29, 179), "ARDUBOY", fill=(74, 84, 87))
    return im

def back():
    im = Image.new("RGB", (128, 208), (166, 173, 175))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((2, 2, 125, 205), 9, outline=(116, 123, 126), width=2)
    for x in (8, 116):
        for y in (8, 196):
            d.ellipse((x, y, x+4, y+4), fill=(78, 86, 90))
    d.rounded_rectangle((27, 78, 100, 131), 6, outline=(133, 143, 146), width=2)
    return im

def main(path):
    # Approximate credit-card proportions, thin enclosure. Coordinates normalized.
    x, y, z = .50, .80, .075
    norm = math.sqrt(x*x+y*y+z*z)
    x,y,z = x/norm,y/norm,z/norm
    f, b = front(), back()
    side = Image.new("RGB",(4,4),(134,143,146))
    faces = [
        ((0,0,1), [(-x,y,z),(-x,-y,z),(x,-y,z),(x,y,z)], f),
        ((0,0,-1), [(x,y,-z),(x,-y,-z),(-x,-y,-z),(-x,y,-z)], b),
        ((1,0,0), [(x,y,z),(x,-y,z),(x,-y,-z),(x,y,-z)], side),
        ((-1,0,0), [(-x,y,-z),(-x,-y,-z),(-x,-y,z),(-x,y,z)], side),
        ((0,1,0), [(-x,y,-z),(-x,y,z),(x,y,z),(x,y,-z)], side),
        ((0,-1,0), [(-x,-y,z),(-x,-y,-z),(x,-y,-z),(x,-y,z)], side),
    ]
    head = b"Q2M2"+struct.pack("<IIHH",24,12,6,0)
    verts, tris, textures = bytearray(), bytearray(), bytearray()
    for i,(n,points,im) in enumerate(faces):
        tex = im.quantize(colors=32)
        used = max(tex.getdata())+1
        head += struct.pack("<HHIIHBBBBBB",tex.width,tex.height,i*2,2,used,145,0,0,128,0,0)
        textures += bytes(tex.getpalette()[:used*3])+tex.tobytes()
        for p,(u,v) in zip(points,[(0,0),(0,1),(1,1),(1,0)]):
            verts += struct.pack("<hhhbbbBhh",*(round(a*32767) for a in p),*(round(a*127) for a in n),0,u*2048,v*2048)
        k=i*4
        tris += struct.pack("<6H",k,k+1,k+2,k,k+2,k+3)
    font_path=os.environ.get("AT_FONT","")
    font=ImageFont.truetype(font_path,28) if font_path else ImageFont.truetype("DejaVuSans.ttf",28)
    label="Arduboy"
    l,t,r,b=font.getbbox(label)
    im=Image.new("L",(r-l+2,b-t+2))
    ImageDraw.Draw(im).text((1-l,1-t),label,font=font,fill=255)
    with open(path,"wb") as out:
        out.write(head+verts+tris+textures+b"LBL1"+struct.pack("<HH",im.width,im.height)+im.tobytes())

if __name__ == "__main__":
    main(sys.argv[1])
