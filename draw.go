package main

import (
	"image"
	"image/color"
	"strings"
)

const glyphs = 96 // a face's: printable ASCII and the ellipsis

// face is one of Q2 Pod's faces at one size, an alpha byte a pixel (tools/font.py).
type face struct {
	h   int
	adv [glyphs]int
	off [glyphs]int
	px  []byte
}

var (
	sans20, sans19 = loadFace("sans20"), loadFace("sans19") // Minimal and Modern
	sans17, sans15 = loadFace("sans17"), loadFace("sans15")
	bold18         = loadFace("bold18") // Modern's title
	classic19      = loadFace("classic19")
	classic16      = loadFace("classic16")
	classic15      = loadFace("classic15")
)

func loadFace(name string) *face {
	b, e := assets.ReadFile("assets/font/" + name + ".bin")
	if e != nil || len(b) < 1+glyphs {
		panic("font " + name)
	}
	f := &face{h: int(b[0]), px: b[1+glyphs:]}
	o := 0
	for i := range f.adv {
		f.adv[i], f.off[i] = int(b[1+i]), o
		o += (f.adv[i] + 2) * f.h
	}
	return f
}

const capsTrack = 2 // Minimal's capitals, this far apart: Q2 Pod's SUDO_TRACK

// shown: s as the theme writes it, with what the face lacks dropped, the ellipsis as 127.
func shown(s string, caps bool) []byte {
	if caps {
		s = strings.ToUpper(s)
	}
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r == '·' || r == '•':
			out = append(out, '-')
		case r == '…':
			out = append(out, 127)
		case r >= 32 && r < 127:
			out = append(out, byte(r))
		}
	}
	return out
}

func (f *face) width(s string, caps bool) int {
	w := 0
	b := shown(s, caps)
	for _, c := range b {
		w += f.adv[c-32]
		if caps {
			w += capsTrack
		}
	}
	if caps && len(b) > 0 {
		w -= capsTrack
	}
	return w
}

// fit: s cut with an ellipsis to at most w px.
func (f *face) fit(s string, w int, caps bool) string {
	if f.width(s, caps) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && f.width(string(r)+"…", caps) > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (f *face) draw(im *image.RGBA, x, y int, s string, c color.RGBA, caps bool) {
	for _, ch := range shown(s, caps) {
		k := ch - 32
		w := f.adv[k] + 2
		g := f.px[f.off[k]:]
		for r := 0; r < f.h; r++ {
			for i := 0; i < w; i++ {
				if a := g[r*w+i]; a != 0 {
					blendInt(im, x-1+i, y+r, c, int(a))
				}
			}
		}
		x += f.adv[k]
		if caps {
			x += capsTrack
		}
	}
}

const textEdge = 36 // a line's room from the sides, clear of the glass's corners: Cover Flow's captions'

// centred draws s centred on cx.
func (f *face) centred(im *image.RGBA, cx, y int, s string, c color.RGBA, caps bool) {
	s = f.fit(s, viewW-2*textEdge, caps)
	f.draw(im, cx-f.width(s, caps)/2, y, s, c, caps)
}

// blendInt: c over the pixel at a/255, with integers (the hub is soft-float).
func blendInt(im *image.RGBA, x, y int, c color.RGBA, a int) {
	if a <= 0 || !(image.Point{x, y}.In(im.Rect)) {
		return
	}
	o := im.PixOffset(x, y)
	p := im.Pix[o : o+4 : o+4]
	p[0] = uint8(int(p[0]) + (int(c.R)-int(p[0]))*a/255)
	p[1] = uint8(int(p[1]) + (int(c.G)-int(p[1]))*a/255)
	p[2] = uint8(int(p[2]) + (int(c.B)-int(p[2]))*a/255)
	p[3] = 255
}

// rrect: a box rounded r, its edge softened with integers, at its colours'
// alpha; row i is rows[i] (the last past them).
func rrect(im *image.RGBA, x, y, w, h, r int, rows ...color.RGBA) {
	for j := 0; j < h; j++ {
		c, in, edge := rows[min(j, len(rows)-1)], 0, min(j, h-1-j)
		for ; edge < r && in < r; in++ { // a corner's pixel: how much of it is in the circle, by sixteen samples
			n := 0
			for k := 0; k < 16; k++ {
				dx, dy := 8*(r-in)-(2*(k&3)+1), 8*(r-edge)-(2*(k>>2)+1)
				if dx*dx+dy*dy <= 64*r*r {
					n++
				}
			}
			blendInt(im, x+in, y+j, c, n*int(c.A)/16)
			blendInt(im, x+w-1-in, y+j, c, n*int(c.A)/16)
		}
		if c.A == 255 {
			fill(im, image.Rect(x+in, y+j, x+w-in, y+j+1), c)
			continue
		}
		for i := x + in; i < x+w-in; i++ {
			blendInt(im, i, y+j, c, int(c.A))
		}
	}
}

// dim darkens the whole view by half under a pop-up, as Q2 Pod's do.
func dim(im *image.RGBA) {
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i] >>= 1
		im.Pix[i+1] >>= 1
		im.Pix[i+2] >>= 1
	}
}

const (
	popW  = 281 // a pop-up's width, as Q2 Pod's
	popIn = 16  // Classic's rows, from the box's left
)

func popTop(t *theme) int {
	if t.style == styleClassic {
		return popRow + 1
	}
	return popRow + 6
}

func popH(t *theme, n int) int {
	h := popTop(t) + n*popRow
	if t.style != styleClassic {
		h += 8
	}
	return h
}

// dotIn: Minimal's dot from the box's left, its rows 16 px on: Q2 Pod's 76, or
// 24 when a row is too long for that.
func dotIn(t *theme, rows []string) int {
	for _, s := range rows {
		if t.row.width(s, true) > popW-76-16-12 {
			return 24
		}
	}
	return 76
}

// popup draws Q2 Pod's pop-up centred in the view: the title, then rows, sel
// the chosen one on Classic's band, Modern's accent bar or beside
// Minimal's dot.
func popup(im *image.RGBA, t *theme, title string, rows []string, sel int) {
	x, h := (viewW-popW)/2, popH(t, len(rows))
	y := (viewH - h) / 2
	top, caps, ty := y+popTop(t), t.caps(), y
	if t.style == styleClassic {
		rrect(im, x-1, y-1, popW+2, h+2, 13, t.frame)
		fill := make([]color.RGBA, h)
		for i := range fill {
			switch {
			case i < popRow:
				fill[i] = t.bar
			case i == popRow:
				fill[i] = t.frame
			case (y+i-top)/popRow == sel:
				fill[i] = t.pick
			default:
				fill[i] = t.box
			}
		}
		rrect(im, x, y, popW, h, 12, fill...)
	} else {
		r := 6
		if t.style == styleModern {
			r = 12
		}
		rrect(im, x, y, popW, h, r, t.frame)
		rrect(im, x+2, y+2, popW-4, h-4, r-2, t.box)
		ty += 4
	}
	title = t.small.fit(title, popW-24, caps)
	t.small.draw(im, viewW/2-t.small.width(title, caps)/2, ty+(popRow-t.small.h)/2, title, t.title, caps)
	for i, s := range rows {
		ry, on, c := top+i*popRow, i == sel, t.text
		if on {
			c = t.pickText
		}
		rx, room := x+popIn, popW-popIn-12
		switch t.style {
		case styleModern:
			room = popW - 24
			s = t.row.fit(s, room, caps)
			rx = x + (popW-t.row.width(s, caps))/2
			if on {
				rrect(im, x+10, ry+1, popW-20, popRow-2, 6, t.pick)
			}
		case styleMinimal:
			dot := dotIn(t, rows)
			rx, room = x+dot+16, popW-dot-16-12
			if on {
				rrect(im, x+dot, ry+(popRow-6)/2, 6, 6, 3, t.pick)
			}
		}
		t.row.draw(im, rx, ry+(popRow-t.row.h)/2, t.row.fit(s, room, caps), c, caps)
	}
}

// toast: a message in the middle for a moment, as Q2 Pod's: one flat box.
func toast(im *image.RGBA, t *theme, msg string) {
	const h = 39
	msg = t.note.fit(msg, 331-44, false)
	w := t.note.width(msg, false) + 44
	box := t.drawn(0x2b2b2b)
	box.A = 0xee
	rrect(im, (viewW-w)/2, 138, w, h, 12, box)
	t.note.centred(im, viewW/2, 138+(h-t.note.h)/2, msg, t.ink, false)
}
