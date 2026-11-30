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

func blit(dst, src *image.RGBA, x, y int) {
	draw.Draw(dst, src.Bounds().Add(image.Pt(x, y)), src, image.Point{}, draw.Over)
}

func fill(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src)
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
