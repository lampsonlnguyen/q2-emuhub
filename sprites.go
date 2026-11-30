package main

// Console art for the shelf. Each picture is decoded once, its flat dark
// backdrop lifted away (art painted on black would stand on the shelf as a
// black poster), and kept at a few sizes, box-filtered with integers: the
// hub is built soft-float, so nothing scales or blends with floats per frame.

import (
	"image"
	"image/draw"
)

// The shelf's sizes, as fractions of the selected console's: a neighbour is
// levels[0], the selected one levels[4], a launch grows it to the last.
var levels = [...]int{60, 70, 80, 90, 100, 112} // percent

const (
	artW, artH = 214, 146 // the selected console fits this box
)

type art struct {
	src   *image.RGBA // keyed, premultiplied; dropped once every level is made
	sizes [len(levels)]*image.RGBA
	shade [len(levels)]*image.RGBA // its shadow on the plank
}

var arts = map[string]*art{}

func artKey(root string, g game) string { return root + "\x00" + g.ID + "\x00" + g.Icon }

func artOf(root string, g game) *art {
	k := artKey(root, g)
	if a, ok := arts[k]; ok {
		return a
	}
	a := &art{}
	if src := decodeSprite(root, g); src != nil {
		a.src = keyed(src)
	} else {
		a.src = image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if len(arts) >= 16 {
		arts = map[string]*art{}
	}
	arts[k] = a
	return a
}

// level: the art at levels[i], made when first asked for.
func (a *art) level(i int) (*image.RGBA, *image.RGBA) {
	if a.sizes[i] == nil {
		b := a.src.Bounds()
		w, h := artW, artW*b.Dy()/max(b.Dx(), 1)
		if h > artH {
			w, h = artH*b.Dx()/max(b.Dy(), 1), artH
		}
		w, h = max(w*levels[i]/100, 1), max(h*levels[i]/100, 1)
		a.sizes[i] = boxScale(a.src, w, h)
		a.shade[i] = shadow(w*3/4, max(h/9, 6))
	}
	return a.sizes[i], a.shade[i]
}

// warm makes one missing level, for idle ticks; false once all are made.
func (a *art) warm() bool {
	for i := range levels {
		if a.sizes[i] == nil {
			a.level(i)
			return true
		}
	}
	return false
}

// nearestLevel: the index of the level closest to pct.
func nearestLevel(pct int) int {
	best := 0
	for i, l := range levels {
		if abs(l-pct) < abs(levels[best]-pct) {
			best = i
		}
	}
	return best
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// keyed: src premultiplied, with a flat near-black backdrop that reaches the
// edges made transparent and its border feathered. Art already cut out (its
// edges mostly clear) is left as drawn.
func keyed(src image.Image) *image.RGBA {
	b := src.Bounds()
	n := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(n, n.Bounds(), src, b.Min, draw.Src)
	w, h := n.Rect.Dx(), n.Rect.Dy()
	at := func(x, y int) []uint8 { o := n.PixOffset(x, y); return n.Pix[o : o+4 : o+4] }
	opaque, border := 0, 0
	for x := 0; x < w; x++ {
		for _, y := range []int{0, h - 1} {
			border++
			if at(x, y)[3] > 240 {
				opaque++
			}
		}
	}
	if opaque*2 > border {
		lo := func(p []uint8) (int, int) {
			mx, mn := int(p[0]), int(p[0])
			for _, c := range p[1:3] {
				mx, mn = max(mx, int(c)), min(mn, int(c))
			}
			return mx, mn
		}
		dark := func(p []uint8) bool { mx, mn := lo(p); return mx < 44 && mx-mn < 22 }
		bg := make([]bool, w*h)
		queue := make([]int, 0, w*4)
		push := func(x, y int) {
			if x >= 0 && y >= 0 && x < w && y < h && !bg[y*w+x] && dark(at(x, y)) {
				bg[y*w+x] = true
				queue = append(queue, y*w+x)
			}
		}
		for x := 0; x < w; x++ {
			push(x, 0)
			push(x, h-1)
		}
		for y := 0; y < h; y++ {
			push(0, y)
			push(w-1, y)
		}
		for len(queue) > 0 {
			i := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			x, y := i%w, i/w
			push(x+1, y)
			push(x-1, y)
			push(x, y+1)
			push(x, y-1)
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				p := at(x, y)
				if bg[y*w+x] {
					p[3] = 0
					continue
				}
				// beside the backdrop: dim pixels fade into it
				near := false
				for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					if X, Y := x+d[0], y+d[1]; X >= 0 && Y >= 0 && X < w && Y < h && bg[Y*w+X] {
						near = true
					}
				}
				if mx, _ := lo(p); near && mx < 96 {
					p[3] = uint8(int(p[3]) * max(mx-30, 0) / 66)
				}
			}
		}
	}
	out := image.NewRGBA(n.Rect)
	draw.Draw(out, out.Rect, n, image.Point{}, draw.Src) // premultiplies
	return out
}

// boxScale: src averaged into w x h, premultiplied, with integers.
func boxScale(src *image.RGBA, w, h int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var s [4]int
			for Y := y0; Y < y1; Y++ {
				o := src.PixOffset(x0, Y)
				for X := x0; X < x1; X++ {
					s[0] += int(src.Pix[o])
					s[1] += int(src.Pix[o+1])
					s[2] += int(src.Pix[o+2])
					s[3] += int(src.Pix[o+3])
					o += 4
				}
			}
			n := (y1 - y0) * (x1 - x0)
			o := out.PixOffset(x, y)
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = uint8(s[0]/n), uint8(s[1]/n), uint8(s[2]/n), uint8(s[3]/n)
		}
	}
	return out
}

// shadow: a soft black ellipse w x h, darkest at its middle.
func shadow(w, h int) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	rx, ry := w/2, h/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := (x-rx)*1000/max(rx, 1), (y-ry)*1000/max(ry, 1)
			d := (dx*dx + dy*dy) / 1000 // 0 at the middle, 1000 at the edge
			if d < 1000 {
				a := uint8((1000 - d) * 110 / 1000)
				o := im.PixOffset(x, y)
				im.Pix[o+3] = a // black, premultiplied
			}
		}
	}
	return im
}
