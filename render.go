package main

import (
	"image"
	"image/color"
	"image/draw"
	_ "image/png"
)

func blit(dst, src *image.RGBA, x, y int) {
	draw.Draw(dst, src.Bounds().Add(image.Pt(x, y)), src, image.Point{}, draw.Over)
}

func fill(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// rowAt: the row of a pop-up of n rows at a touch, else -1.
func rowAt(t *theme, n, x, y int) int {
	h := popH(t, n)
	top := (viewH-h)/2 + popTop(t)
	px := (viewW - popW) / 2
	if x < px || x >= px+popW || y < top {
		return -1
	}
	if r := (y - top) / popRow; r < n {
		return r
	}
	return -1
}
