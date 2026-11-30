package main

// Console art for the shelf. Each picture is decoded once, its flat dark
// backdrop lifted away (art painted on black would stand on the shelf as a
// black poster), and kept at a few sizes, box-filtered with integers: the
// hub is built soft-float, so nothing scales or blends with floats per frame.
//
// A console's art is an animated GIF where one is supplied, else a PNG: for
// an icon "n64.png" the hub looks for n64.gif and then n64.png, first in the
// card's q2-emuhub/artwork/ (the user's, kept across the hub's updates), then
// in the app's own .emuhub/artwork/ (shipped with it as plain files, so they
// can be looked at and changed; an update of the hub replaces them). A GIF plays on the chosen
// console while the shelf rests on it; elsewhere it shows its first frame.
// Its frames are made one an idle tick at the chosen console's size, and it
// plays once all are made. Past animMaxFrames frames or animMaxBytes of them
// it stays still on its first frame. Only the chosen console keeps its frames:
// moving on lets them go (drop), and coming back makes them again.
//
// Art is never enlarged: a picture smaller than the chosen console's box is
// shown at its own size, so a small GIF stays crisp and costs no more.

import (
	"bytes"
	"image"
	"image/draw"
	"image/gif"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	artMaxBytes   = 512 << 10 // a PNG
	gifMaxBytes   = 4 << 20   // a GIF's file
	animMaxFrames = 96
	animMaxBytes  = 6 << 20 // its frames, made
	animMinDelay  = 40 * time.Millisecond
	animDefault   = 100 * time.Millisecond // a frame that gives no delay
)

// artPaths: where g's art may be, the GIFs first.
func artPaths(root string, g game) []string {
	base := strings.TrimSuffix(strings.TrimSuffix(g.Icon, ".png"), ".gif")
	card := filepath.Join(root, "q2-emuhub", "artwork")
	return []string{
		filepath.Join(card, base+".gif"), filepath.Join(card, base+".png"),
		filepath.Join(appArt, base+".gif"), filepath.Join(appArt, base+".png"), filepath.Join(appArt, g.ID+".png"),
	}
}

func readArt(p string) ([]byte, bool) {
	f, e := os.Open(p)
	if e != nil {
		return nil, false
	}
	defer f.Close()
	limit := int64(artMaxBytes)
	if strings.HasSuffix(p, ".gif") {
		limit = gifMaxBytes
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	return b, e == nil && int64(len(b)) <= limit
}

// decodeArt: g's first picture that decodes, whole, and a GIF's bytes. Only
// a GIF's first frame is decoded here: the rest wait until the console is
// chosen (art.warm), as the shelf shows a still until then.
func decodeArt(root string, g game) (image.Image, []byte) {
	for _, p := range artPaths(root, g) {
		b, ok := readArt(p)
		if !ok {
			continue
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
		if e != nil || cfg.Width > 512 || cfg.Height > 512 || cfg.Width < 1 || cfg.Height < 1 {
			continue
		}
		if strings.HasSuffix(p, ".gif") {
			fr, e := gif.Decode(bytes.NewReader(b)) // the first frame alone
			if e != nil {
				continue
			}
			first := image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
			draw.Draw(first, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
			return first, b
		}
		if im, _, e := image.Decode(bytes.NewReader(b)); e == nil {
			return im, nil
		}
	}
	return nil, nil
}

// composer lays a GIF's frames over one another as a viewer would, each
// frame's disposal honoured.
type composer struct {
	g      *gif.GIF
	canvas *image.RGBA
	keep   *image.RGBA // the canvas before a frame that restores it
	i      int
}

func newComposer(g *gif.GIF) *composer {
	w, h := g.Config.Width, g.Config.Height
	if w == 0 || h == 0 {
		b := g.Image[0].Bounds()
		w, h = b.Max.X, b.Max.Y
	}
	return &composer{g: g, canvas: image.NewRGBA(image.Rect(0, 0, w, h))}
}

// next: the next frame, whole.
func (c *composer) next() *image.RGBA {
	fr := c.g.Image[c.i]
	disposal := byte(0)
	if c.i < len(c.g.Disposal) {
		disposal = c.g.Disposal[c.i]
	}
	if disposal == gif.DisposalPrevious {
		c.keep = image.NewRGBA(c.canvas.Rect)
		copy(c.keep.Pix, c.canvas.Pix)
	}
	draw.Draw(c.canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
	out := image.NewRGBA(c.canvas.Rect)
	copy(out.Pix, c.canvas.Pix)
	switch disposal {
	case gif.DisposalBackground:
		draw.Draw(c.canvas, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
	case gif.DisposalPrevious:
		copy(c.canvas.Pix, c.keep.Pix)
	}
	c.i = (c.i + 1) % len(c.g.Image)
	return out
}

// The shelf's sizes, as fractions of the selected console's: a neighbour is
// levels[0], the selected one levels[4], a launch grows it to the last.
var levels = [...]int{60, 70, 80, 90, 100, 112} // percent

const (
	artW, artH = 214, 146 // the selected console fits this box
)

type art struct {
	src   *image.RGBA // keyed, premultiplied
	sizes [len(levels)]*image.RGBA
	shade [len(levels)]*image.RGBA // its shadow on the plank

	// an animated GIF's: its frames at the chosen console's size, made one a
	// tick, each frame's delay, and the whole loop's length
	gifData []byte   // a GIF's file, decoded whole once it is chosen
	gif     *gif.GIF // and decoded: more than one frame
	comp    *composer
	frames  []*image.RGBA
	delays  []time.Duration
	loop    time.Duration
	still   bool // too long or too large: its first frame only
}

const chosenLevel = 4 // levels[chosenLevel] is 100: the chosen console's size

// drop lets an animation's frames go, to be made again when it is chosen.
func (a *art) drop() {
	if a.gif == nil || a.still || len(a.frames) == 0 {
		return
	}
	a.frames, a.delays, a.loop = nil, nil, 0
	a.comp = newComposer(a.gif)
}

// animated: the art plays (all its frames made).
func (a *art) animated() bool { return a.gif != nil && !a.still && len(a.frames) == len(a.gif.Image) }

// frameAt: the frame shown t into the loop.
func (a *art) frameAt(t time.Duration) *image.RGBA {
	t %= a.loop
	for i, d := range a.delays {
		if t < d {
			return a.frames[i]
		}
		t -= d
	}
	return a.frames[len(a.frames)-1]
}

// nextFrameIn: how long until the frame after the one shown t into the loop.
func (a *art) nextFrameIn(t time.Duration) time.Duration {
	t %= a.loop
	for _, d := range a.delays {
		if t < d {
			return d - t
		}
		t -= d
	}
	return animMinDelay
}

var arts = map[string]*art{}

func artKey(root string, g game) string { return root + "\x00" + g.ID + "\x00" + g.Icon }

func artOf(root string, g game) *art {
	k := artKey(root, g)
	if a, ok := arts[k]; ok {
		return a
	}
	a := &art{}
	if src, data := decodeArt(root, g); src != nil {
		a.src, a.gifData = keyed(src), data
	} else {
		a.src = image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if len(arts) >= 16 {
		arts = map[string]*art{}
	}
	arts[k] = a
	return a
}

// chosenSize: the art's size on the chosen console: fitted to artW x artH,
// or its own if it is smaller.
func (a *art) chosenSize(b image.Rectangle) (int, int) {
	if b.Dx() <= artW && b.Dy() <= artH {
		return max(b.Dx(), 1), max(b.Dy(), 1)
	}
	w, h := artW, artW*b.Dy()/max(b.Dx(), 1)
	if h > artH {
		w, h = artH*b.Dx()/max(b.Dy(), 1), artH
	}
	return max(w, 1), max(h, 1)
}

// level: the art at levels[i], made when first asked for.
func (a *art) level(i int) (*image.RGBA, *image.RGBA) {
	if a.sizes[i] == nil {
		w, h := a.chosenSize(a.src.Bounds())
		w, h = max(w*levels[i]/100, 1), max(h*levels[i]/100, 1)
		a.sizes[i] = boxScale(a.src, w, h)
		a.shade[i] = shadow(w*3/4, max(h/9, 6))
	}
	return a.sizes[i], a.shade[i]
}

// warmLevels makes one missing size; false once all are made.
func (a *art) warmLevels() bool {
	for i := range levels {
		if a.sizes[i] == nil {
			a.level(i)
			return true
		}
	}
	return false
}

// warm makes one missing level, or an animation's next frame, for idle
// ticks; false once all are made.
func (a *art) warm() bool {
	for i := range levels {
		if a.sizes[i] == nil {
			a.level(i)
			return true
		}
	}
	if a.gifData != nil && a.gif == nil && !a.still { // chosen: the GIF whole, at last
		anim, e := gif.DecodeAll(bytes.NewReader(a.gifData))
		w, h := a.chosenSize(a.src.Bounds())
		switch {
		case e != nil || len(anim.Image) < 2: // a still
			a.still = true
		case len(anim.Image) > animMaxFrames || len(anim.Image)*w*h*4 > animMaxBytes:
			a.still = true
		default:
			a.gif, a.comp = anim, newComposer(anim)
		}
		a.gifData = nil
		return true
	}
	if a.gif == nil || a.still || len(a.frames) == len(a.gif.Image) {
		return false
	}
	i := len(a.frames)
	w, h := a.chosenSize(a.src.Bounds())
	a.frames = append(a.frames, boxScale(keyed(a.comp.next()), w, h))
	d := animDefault
	if i < len(a.gif.Delay) && a.gif.Delay[i] > 0 {
		d = time.Duration(a.gif.Delay[i]) * 10 * time.Millisecond
	}
	a.delays = append(a.delays, max(d, animMinDelay))
	a.loop += a.delays[i]
	if len(a.frames) == len(a.gif.Image) {
		a.comp = nil // its work is done
	}
	return true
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
