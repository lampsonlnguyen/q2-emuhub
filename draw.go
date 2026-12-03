package main

import (
	"image"
	"image/color"
	"math"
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
	sans20, sans17       = loadFace("sans20"), loadFace("sans17") // Minimal and Modern
	bold18               = loadFace("bold18")                     // Modern's title
	classic19, classic15 = loadFace("classic19"), loadFace("classic15")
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

// centred draws s centred on cx.
func (f *face) centred(im *image.RGBA, cx, y int, s string, c color.RGBA, caps bool) {
	s = f.fit(s, im.Bounds().Dx()-16, caps)
	f.draw(im, cx-f.width(s, caps)/2, y, s, c, caps)
}

func blend(im *image.RGBA, x, y int, c color.RGBA, a float64) {
	if a > 0 {
		blendInt(im, x, y, c, int(min(a, 1)*255+0.5))
	}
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

// rrect: a box rounded r, antialiased, its row i rows[i] (the last past them),
// as Q2 Pod's and Buddy's pop-ups draw theirs.
func rrect(im *image.RGBA, x, y, w, h int, r float64, rows []color.RGBA) {
	hw, hh := float64(w)/2, float64(h)/2
	cx, cy := float64(x)+hw, float64(y)+hh
	for Y := y; Y < y+h; Y++ {
		c := rows[min(Y-y, len(rows)-1)]
		for X := x; X < x+w; X++ {
			qx := math.Abs(float64(X)+0.5-cx) - hw + r
			qy := math.Abs(float64(Y)+0.5-cy) - hh + r
			d := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
			blend(im, X, Y, c, 0.5-d)
		}
	}
}

// dim darkens the whole view under a pop-up, as Buddy's menu does.
func dim(im *image.RGBA, by float64) {
	k := 256 - int(by*256)
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i] = uint8(int(im.Pix[i]) * k >> 8)
		im.Pix[i+1] = uint8(int(im.Pix[i+1]) * k >> 8)
		im.Pix[i+2] = uint8(int(im.Pix[i+2]) * k >> 8)
	}
}

const (
	popW  = 281 // a pop-up's width, as Q2 Pod's
	dotX  = 24  // Minimal's dot, from the box's left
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

// popup draws Q2 Pod's pop-up centred in the view: the title, then rows, sel
// the chosen one (-1 none) on Classic's band, Modern's accent bar or beside
// Minimal's dot. It returns the first row's y.
func popup(im *image.RGBA, t *theme, title string, rows []string, sel int) int {
	x, h := (viewW-popW)/2, popH(t, len(rows))
	y := (viewH - h) / 2
	top := y + popTop(t)
	caps := t.caps()
	if t.style == styleClassic {
		rrect(im, x-1, y-1, popW+2, h+2, 13, []color.RGBA{t.frame})
		fill := make([]color.RGBA, h)
		for i := range fill {
			switch {
			case i < popRow:
				fill[i] = t.head[i]
			case i == popRow:
				fill[i] = t.frame
			default:
				fill[i] = t.box
			}
		}
		for i := 0; sel >= 0 && i < popRow; i++ {
			fill[top-y+sel*popRow+i] = t.band[i]
		}
		rrect(im, x, y, popW, h, 12, fill)
	} else {
		r := 6.0
		if t.style == styleModern {
			r = 12
		}
		rrect(im, x, y, popW, h, r, []color.RGBA{t.frame})
		rrect(im, x+2, y+2, popW-4, h-4, r-2, []color.RGBA{t.box})
	}
	tf := t.big // a title too wide for it takes the smaller face before it is cut
	if tf.width(title, caps) > popW-24 {
		tf = t.small
	}
	ty := y + (popRow-tf.h)/2
	if t.style != styleClassic {
		ty += 4
	}
	title = tf.fit(title, popW-24, caps)
	tf.draw(im, viewW/2-tf.width(title, caps)/2, ty, title, t.title, caps)
	for i, s := range rows {
		ry, on := top+i*popRow, i == sel
		if on && t.style == styleModern {
			rrect(im, x+10, ry+1, popW-20, popRow-2, 6, []color.RGBA{t.pick})
		}
		if on && t.style == styleMinimal {
			rrect(im, x+dotX, ry+(popRow-6)/2, 6, 6, 3, []color.RGBA{t.pick})
		}
		rx := x + (popW-t.big.width(s, caps))/2
		switch t.style {
		case styleClassic:
			rx = x + popIn
		case styleMinimal:
			rx = x + dotX + 16
		}
		c := t.text
		if on {
			c = t.pickText
		}
		// a row too wide for its room takes the smaller face, centred again, before it is cut
		rf, room := t.big, popW-(rx-x)-12
		if t.style == styleModern {
			room = popW - 24
		}
		if rf.width(s, caps) > room {
			rf = t.small
			s = rf.fit(s, room, caps)
			if t.style == styleModern {
				rx = x + (popW-rf.width(s, caps))/2
			}
		}
		rf.draw(im, rx, ry+(popRow-rf.h)/2, s, c, caps)
	}
	return top
}

// toast: a message in the middle for a moment, as Q2 Pod's: one flat box.
func toast(im *image.RGBA, t *theme, msg string) {
	const h = 39
	msg = t.small.fit(msg, 331-44, false)
	w := t.small.width(msg, false) + 44
	box := t.drawn(0x2b2b2b)
	rrect(im, (viewW-w)/2, 138, w, h, 12, []color.RGBA{box})
	t.small.centred(im, viewW/2, 138+(h-t.small.h)/2, msg, t.ink, false)
}
