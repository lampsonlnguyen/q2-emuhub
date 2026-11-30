package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The screen, in the 375 x 320 view: a title bar as the theme's pages have it,
// the carousel, the selected emulator's name and state, and the keys' hint.
const (
	barH         = popRow // the title bar; Classic's in its strip's gradient
	cardW, cardH = 180, 130
	cardGap      = 220 // centre to centre
	cardY        = 44
	nameY        = 182
	statusY      = 208
	barY         = 232 // a download's progress
	dotsY        = 248
	hintY        = 294
	progressW    = 200
)

// Sprites are decoded and scaled once; a small cache keeps the carousel's.
var spriteCache = map[string]*image.RGBA{}

func decodeSprite(root string, g game) image.Image {
	for _, p := range []string{filepath.Join(root, "q2-emuhub", "artwork", g.Icon), "assets/sprites/" + g.Icon, "assets/sprites/" + g.ID + ".png"} {
		var f io.ReadCloser
		var e error
		if strings.HasPrefix(p, "assets/") {
			f, e = assets.Open(p)
		} else {
			f, e = os.Open(p)
		}
		if e != nil {
			continue
		}
		b, e := io.ReadAll(io.LimitReader(f, 512<<10))
		f.Close()
		if e != nil {
			continue
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
		if e != nil || cfg.Width > 512 || cfg.Height > 512 || cfg.Width < 1 || cfg.Height < 1 {
			continue
		}
		if im, _, e := image.Decode(bytes.NewReader(b)); e == nil {
			return im
		}
	}
	return nil
}

// sprite: g's art fitted into w x h, nearest-neighbour, aspect kept.
func sprite(root string, g game, w, h int) *image.RGBA {
	key := root + "\x00" + g.ID + "\x00" + g.Icon
	if im, ok := spriteCache[key]; ok {
		return im
	}
	src := decodeSprite(root, g)
	var out *image.RGBA
	if src == nil {
		out = image.NewRGBA(image.Rect(0, 0, 1, 1))
	} else {
		b := src.Bounds()
		if b.Dx()*h > b.Dy()*w {
			h = w * b.Dy() / b.Dx()
		} else {
			w = h * b.Dx() / b.Dy()
		}
		w, h = max(w, 1), max(h, 1)
		out = image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Set(x, y, src.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h))
			}
		}
	}
	if len(spriteCache) >= 16 {
		spriteCache = map[string]*image.RGBA{}
	}
	spriteCache[key] = out
	return out
}

func blit(dst, src *image.RGBA, x, y int) {
	draw.Draw(dst, src.Bounds().Add(image.Pt(x, y)), src, image.Point{}, draw.Over)
}

func fill(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// view is what the screen shows.
type view struct {
	idx      int
	offset   int    // the carousel's slide, in px
	status   string // overrides the selected entry's own
	progress int    // a download's percent; -1 none
	hint     string
	ask      string // a question's title, with Install and Cancel
	askSel   int
	uninstall bool
	msg      string // a pop-up with a title alone
}

func statusOf(root string, g game) string {
	switch {
	case installed(root, g):
		return "Installed"
	case g.Repo == "":
		return "Coming soon"
	}
	return "Not installed"
}

var askRows = []string{"Install", "Cancel"}

func frame(root string, gs []game, v view, t *theme) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	fill(im, im.Bounds(), t.box)
	caps := t.caps()

	// the title bar
	if t.style == styleClassic {
		for i := 0; i < barH; i++ {
			fill(im, image.Rect(0, i, viewW, i+1), t.head[i])
		}
	}
	fill(im, image.Rect(0, barH, viewW, barH+1), t.frame)
	font20.centred(im, viewW/2, (barH-font20.h)/2, "Emu Hub", t.title, caps)

	// the carousel, the centre card last
	for _, d := range []int{-2, -1, 1, 2, 0} {
		if len(gs) == 1 && d != 0 {
			continue
		}
		j := ((v.idx+d)%len(gs) + len(gs)) % len(gs)
		cx := viewW/2 + d*cardGap + v.offset
		if cx+cardW/2 < 0 || cx-cardW/2 > viewW {
			continue
		}
		sp := sprite(root, gs[j], cardW, cardH)
		b := sp.Bounds()
		blit(im, sp, cx-b.Dx()/2, cardY+(cardH-b.Dy())/2)
	}

	font20.centred(im, viewW/2, nameY, gs[v.idx].Name, t.title, caps)
	status := v.status
	if status == "" {
		status = statusOf(root, gs[v.idx])
	}
	font14.centred(im, viewW/2, statusY, status, t.text, caps)
	if v.progress >= 0 {
		x := (viewW - progressW) / 2
		rrect(im, x, barY, progressW, 6, 3, []color.RGBA{t.frame})
		if w := progressW * min(v.progress, 100) / 100; w > 0 {
			rrect(im, x, barY, max(w, 6), 6, 3, []color.RGBA{t.pick})
		}
	} else {
		n := len(gs)
		for j := 0; j < n; j++ {
			c := t.frame
			if j == v.idx {
				c = t.pick
			}
			rrect(im, viewW/2-n*7+j*14, dotsY, 7, 7, 3.5, []color.RGBA{c})
		}
	}
	hints := []string{v.hint}
	if v.hint == "" {
		hints = []string{"Centre  Play", "Hold Play  Uninstall", "Return  Exit"}
	}
	font14.centred(im, viewW/2, hintY, fitHints(hints, caps), t.text, caps)

	switch {
	case v.ask != "":
		dim(im, 0.55)
		rows := askRows; if v.uninstall { rows = []string{"Uninstall", "Cancel"} }; popup(im, t, v.ask, rows, v.askSel)
	case v.msg != "":
		dim(im, 0.35)
		popup(im, t, v.msg, nil, -1)
	}
	return im
}

// fitHints: as many of the keys' hints, from the first, as fit the width;
// Minimal's tracked capitals take more room.
func fitHints(hints []string, caps bool) string {
	for n := len(hints); n > 1; n-- {
		if s := strings.Join(hints[:n], "     "); font14.width(s, caps) <= viewW-16 {
			return s
		}
	}
	return hints[0]
}

// askRowAt: the question's row at a touch, else -1.
func askRowAt(t *theme, x, y int) int {
	h := popH(t, len(askRows))
	top := (viewH-h)/2 + popTop(t)
	px := (viewW - popW) / 2
	if x < px || x >= px+popW || y < top {
		return -1
	}
	if r := (y - top) / popRow; r < len(askRows) {
		return r
	}
	return -1
}
