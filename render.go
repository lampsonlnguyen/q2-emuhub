package main

import (
	"image"
	"image/color"
	"image/draw"
	_ "image/png"
	"strings"
)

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
