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

var (
	colBG    = color.RGBA{23, 25, 34, 255}
	colDot   = color.RGBA{85, 90, 105, 255}
	colLit   = color.RGBA{230, 235, 245, 255}
	colText  = color.RGBA{235, 235, 240, 255}
	colDim   = color.RGBA{140, 145, 160, 255}
	colPanel = color.RGBA{36, 39, 52, 255}
)

const (
	cardW, cardH = 200, 150
	cardGap      = 230 // centre to centre
	cardY        = 30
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
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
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

// blit draws src over dst at (x, y), clipped, alpha blended.
func blit(dst, src *image.RGBA, x, y int) {
	draw.Draw(dst, src.Bounds().Add(image.Pt(x, y)), src, image.Point{}, draw.Over)
}

func fill(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// view is what the carousel shows.
type view struct {
	idx    int
	offset int    // the slide, in px
	status string // overrides the selected entry's own
	msg    string
	hint   string
}

func statusOf(root string, g game) string {
	switch {
	case installed(root, g):
		return "INSTALLED"
	case g.Repo == "":
		return "COMING SOON"
	}
	return "NOT INSTALLED"
}

func frame(root string, gs []game, v view) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	fill(im, im.Bounds(), colBG)
	for _, d := range []int{-2, -1, 1, 2, 0} { // the centre card last, on top
		j := ((v.idx+d)%len(gs) + len(gs)) % len(gs)
		if len(gs) == 1 && d != 0 {
			continue
		}
		cx := viewW/2 + d*cardGap + v.offset
		if cx+cardW/2 < 0 || cx-cardW/2 > viewW {
			continue
		}
		sp := sprite(root, gs[j], cardW, cardH)
		b := sp.Bounds()
		blit(im, sp, cx-b.Dx()/2, cardY+(cardH-b.Dy())/2)
	}
	label(im, gs[v.idx].Name, 196, 2, colText)
	status := v.status
	if status == "" {
		status = statusOf(root, gs[v.idx])
	}
	label(im, status, 222, 1, colDim)
	n := len(gs)
	for j := 0; j < n; j++ {
		c := colDot
		if j == v.idx {
			c = colLit
		}
		x := viewW/2 - n*7 + j*14
		fill(im, image.Rect(x, 240, x+8, 248), c)
	}
	if v.msg != "" {
		fill(im, image.Rect(0, 258, viewW, 290), colPanel)
		label(im, v.msg, 267, 2, colText)
	}
	hint := v.hint
	if hint == "" {
		hint = "CENTRE PLAY   PLAY CHECK UPDATE   RETURN EXIT"
	}
	label(im, hint, 302, 1, colDim)
	return im
}
