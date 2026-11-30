package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"syscall"
	"unsafe"
)

// The panel is 320 x 375 portrait; the view everyone draws is 375 x 320, the
// panel turned anticlockwise: view (x, y) is panel (319-y, x), as the
// firmware's touch coordinates and every Q2 Pod game have it.
const (
	panelW, panelH = 320, 375
	viewW, viewH   = panelH, panelW
)

const (
	fbiogetVscreeninfo = 0x4600
	fbiogetFscreeninfo = 0x4602
	fbiopanDisplay     = 0x4606
)

type screen interface {
	present(*image.RGBA) error
	refresh() error // read the panel's state again: a hosted game may have panned it
	close()
}

type framebuffer struct {
	f      *os.File
	mem    []byte
	vinfo  [160]byte // struct fb_var_screeninfo
	stride int       // bytes a panel row
	bpp    int
	rows   int // panel rows mapped
	front  int // the row the panel shows from (yoffset)
	double bool
	origY  int
	shift  [4]uint // R, G, B, transparency: offset
	width  [4]uint // and length
}

func openFramebuffer(path string) (*framebuffer, error) {
	f, e := os.OpenFile(path, os.O_RDWR, 0)
	if e != nil {
		return nil, e
	}
	fb := &framebuffer{f: f}
	if e = fb.refresh(); e != nil {
		f.Close()
		return nil, e
	}
	fb.origY = fb.front
	return fb, nil
}

func ioctl(fd uintptr, req uintptr, p unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func (fb *framebuffer) u(i int) int { return int(binary.LittleEndian.Uint32(fb.vinfo[i:])) }

func (fb *framebuffer) refresh() error {
	var fix [80]byte // struct fb_fix_screeninfo, 32-bit layout
	if e := ioctl(fb.f.Fd(), fbiogetVscreeninfo, unsafe.Pointer(&fb.vinfo[0])); e != nil {
		return fmt.Errorf("framebuffer: %w", e)
	}
	if e := ioctl(fb.f.Fd(), fbiogetFscreeninfo, unsafe.Pointer(&fix[0])); e != nil {
		return fmt.Errorf("framebuffer: %w", e)
	}
	w, h, bpp := fb.u(0), fb.u(4), fb.u(24)
	smem := int(binary.LittleEndian.Uint32(fix[20:]))
	stride := int(binary.LittleEndian.Uint32(fix[44:]))
	if w != panelW || h != panelH || (bpp != 16 && bpp != 32) || stride < w*bpp/8 || stride > 8192 {
		return fmt.Errorf("unsupported framebuffer %dx%d %d bpp stride %d", w, h, bpp, stride)
	}
	rows := smem / stride
	if v := fb.u(12); v > 0 && v < rows {
		rows = v
	}
	front := fb.u(20)
	if rows < panelH || front < 0 || front+panelH > rows {
		return fmt.Errorf("framebuffer page %d of %d rows not addressable", front, rows)
	}
	if fb.mem == nil || len(fb.mem) != rows*stride {
		if fb.mem != nil {
			syscall.Munmap(fb.mem)
			fb.mem = nil
		}
		mem, e := syscall.Mmap(int(fb.f.Fd()), 0, rows*stride, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
		if e != nil {
			return fmt.Errorf("framebuffer mmap: %w", e)
		}
		fb.mem = mem
	}
	fb.stride, fb.bpp, fb.rows, fb.front = stride, bpp, rows, front
	fb.double = rows >= 2*panelH && (front == 0 || front == panelH)
	for i := 0; i < 4; i++ {
		off, n := uint(fb.u(32+i*12)), uint(fb.u(36+i*12))
		if n > 8 || off+n > uint(bpp) {
			n = 0
		}
		fb.shift[i], fb.width[i] = off, n
	}
	return nil
}

// present rotates the view into the back page and pans to it, or draws on the
// shown page when the panel has only one.
func (fb *framebuffer) present(im *image.RGBA) error {
	page := fb.front
	if fb.double {
		page = panelH - fb.front
	}
	bytes := fb.bpp / 8
	if bytes == 4 && fb.shift == [4]uint{16, 8, 0, 24} && fb.width[0] == 8 && fb.width[1] == 8 && fb.width[2] == 8 {
		// XRGB/ARGB8888, the Q2's: a word a pixel, no per-channel work
		alpha := uint32(0)
		if fb.width[3] > 0 {
			alpha = 0xff000000
		}
		for vx := 0; vx < viewW; vx++ {
			row := fb.mem[(page+vx)*fb.stride:]
			p := vx * 4
			for vy := 0; vy < viewH; vy++ {
				c := im.Pix[p : p+3 : p+3]
				v := alpha | uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2])
				binary.LittleEndian.PutUint32(row[(panelW-1-vy)*4:], v)
				p += im.Stride
			}
		}
	} else {
		fb.slowPresent(im, page, bytes)
	}
	if fb.double && fb.pan(page) != nil {
		fb.double = false // the panel can't pan: draw on the shown page from now on
		return fb.present(im)
	}
	return nil
}

func (fb *framebuffer) slowPresent(im *image.RGBA, page, bytes int) {
	for vx := 0; vx < viewW; vx++ { // a panel row
		row := fb.mem[(page+vx)*fb.stride:]
		for vy := 0; vy < viewH; vy++ {
			p := im.Pix[vy*im.Stride+vx*4:]
			v := uint32(0)
			for i, c := range [4]uint8{p[0], p[1], p[2], 255} {
				if n := fb.width[i]; n > 0 {
					v |= uint32(c>>(8-n)) << fb.shift[i]
				}
			}
			o := (panelW - 1 - vy) * bytes
			if bytes == 2 {
				binary.LittleEndian.PutUint16(row[o:], uint16(v))
			} else {
				binary.LittleEndian.PutUint32(row[o:], v)
			}
		}
	}
}

func (fb *framebuffer) pan(y int) error {
	binary.LittleEndian.PutUint32(fb.vinfo[20:], uint32(y))
	if e := ioctl(fb.f.Fd(), fbiopanDisplay, unsafe.Pointer(&fb.vinfo[0])); e != nil {
		binary.LittleEndian.PutUint32(fb.vinfo[20:], uint32(fb.front))
		return e
	}
	fb.front = y
	return nil
}

// close puts the panel back on the page demo showed.
func (fb *framebuffer) close() {
	if fb.mem == nil {
		return
	}
	if fb.front != fb.origY {
		fb.pan(fb.origY)
	}
	syscall.Munmap(fb.mem)
	fb.mem = nil
	fb.f.Close()
}
