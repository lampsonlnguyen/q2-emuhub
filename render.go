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

// fill: r in c, allocating nothing (a frame fills many small boxes).
func fill(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	if r = r.Intersect(im.Rect); r.Empty() {
		return
	}
	at := im.PixOffset(r.Min.X, r.Min.Y)
	row := im.Pix[at : at+4*r.Dx()]
	for i := 0; i < len(row); i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, c.A
	}
	for y := 1; y < r.Dy(); y++ {
		copy(im.Pix[at+y*im.Stride:], row)
	}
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
