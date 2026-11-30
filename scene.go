package main

// The shelf, after Slot's (slot-cfw.fyi) cartridge shelf, with consoles: Q2
// Pod's status bar along the top (statusbar.go), a lit wall in the theme's
// colours, a plank the consoles stand on, the chosen one lifted forward and
// its neighbours smaller at the edges, and under the plank the name, its
// state and the page dots. Launching collapses the screen like a CRT
// switching over; coming back opens it again.

import (
	"image"
	"image/color"
	"math"
	"time"
)

const (
	plankTop    = 204 // the plank's top surface, where the consoles stand
	plankFront  = 214 // its front edge
	plankBottom = 228
	feetY       = 210
	nameY       = 238
	statusY     = 263
	dotsY       = 290
	progressY   = 291
	spacing     = 150 // centre to neighbour
	spacingFar  = 105 // and on past it
	liftPx      = 8   // the chosen console, off the plank
	progressW   = 120
)

// view is what the screen shows.
type view struct {
	idx      int
	pos      float64 // the shelf's place, in consoles; used when moving
	moving   bool
	status   string        // overrides the chosen entry's own
	progress int           // a download's percent; -1 none
	st       status        // the bar's battery and Wi-Fi
	animate  bool          // the chosen console's GIF plays: the shelf rests, nothing over it
	animT    time.Duration // and how far into it
	launch   float64       // 0..1: the chosen console rises, the rest step aside
	crt      float64       // 0..1: the screen collapsing to a line, then a dot
	ask      string        // a pop-up's title: the menu, or a question
	rows     []string      // its rows
	askSel   int           // its chosen row
	menuDot  bool          // the menu button marks an update
	msg      string        // a pop-up with a title alone
	now      time.Time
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

// --- the backdrop: made once per theme ---

var backdropCache struct {
	t  theme
	im *image.RGBA
}

func luma(c color.RGBA) int { return (int(c.R)*299 + int(c.G)*587 + int(c.B)*114) / 1000 }

func backdrop(t *theme) *image.RGBA {
	if backdropCache.im != nil && backdropCache.t == *t {
		return backdropCache.im
	}
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	dark := luma(t.box) < 128
	black, white := rgb(0), rgb(0xffffff)
	spot := mix(t.box, white, 0.10)
	if !dark {
		spot = mix(t.box, white, 0.6)
	}
	// the wall, in integers (fixed point, 4096 = 1; the hub is soft-float): darker up top, a soft
	// light behind the chosen console, a faint grain, the corners falling off. Floats only make
	// the per-row and per-column terms.
	const one = 4096
	const turn = 1024 // the sine table's length
	sinT := make([]int, turn)
	for i := range sinT {
		sinT[i] = int(math.Round(math.Sin(2*math.Pi*float64(i)/turn) * one))
	}
	u := turn / (2 * math.Pi) // table steps a radian
	colA, colB, colC := make([]int, viewW), make([]int, viewW), make([]int, viewW)
	colV := make([]int, viewW)
	for x := 0; x < viewW; x++ {
		colA[x] = int(2.2 * u * math.Sin(float64(x)/53)) // a1's slow wander
		colB[x] = int(float64(x) * u / 17)               // a1's inner sine, x's part
		colC[x] = int(float64(x) * 1.7 * u)              // a2, x's part
		vx := abs(x-viewW/2) * one / (viewW / 2)
		colV[x] = vx * vx / one
	}
	for y := 0; y < plankTop; y++ {
		base := mixI(t.box, black, 901*(plankTop-y)/plankTop) // 0.22 at the top, 0 at the plank
		rowA, rowB, rowC := int(float64(y)*0.9*u), int(float64(y)*u/31), int(float64(y)*0.31*u)
		vfall := one - y*one/plankTop/2
		dyq := (y - 125) * one / 120
		for x := 0; x < viewW; x++ {
			c := base
			dxq := (x - viewW/2) * one / 190
			if d := (dxq*dxq + dyq*dyq) / one; d < one {
				w := (one - d) * (one - d) / one
				c = mixI(c, spot, w)
			}
			a1 := rowA + colA[x] + 8*sinT[(colB[x]+rowB)&(turn-1)]*int(u)/10/one
			s1, s2 := sinT[a1&(turn-1)], sinT[(colC[x]+rowC)&(turn-1)]
			if g := (6*s1 + 4*s2) * 11 / 10000; g > 0 {
				c = mixI(c, white, g)
			} else {
				c = mixI(c, black, -g)
			}
			c = mixI(c, black, 737*colV[x]/one*vfall/one)
			im.SetRGBA(x, y, c)
		}
	}
	top := mix(t.box, t.title, 0.12)
	edge := mix(t.box, t.title, 0.30)
	front := mix(t.box, black, 0.35)
	for y := plankTop; y < plankFront; y++ { // the top surface, lighter towards its edge
		fill(im, image.Rect(0, y, viewW, y+1), mix(mix(top, black, 0.25), top, float64(y-plankTop)/float64(plankFront-plankTop)))
	}
	fill(im, image.Rect(0, plankFront, viewW, plankFront+1), edge)
	for y := plankFront + 1; y < plankBottom; y++ {
		fill(im, image.Rect(0, y, viewW, y+1), mix(front, black, float64(y-plankFront)/float64(plankBottom-plankFront)*0.4))
	}
	below := mix(t.box, black, 0.12)
	for y := plankBottom; y < viewH; y++ { // the plank's shadow on the wall under it
		k := float64(y-plankBottom) / 10
		c := below
		if k < 1 {
			c = mix(mix(below, black, 0.5), below, k)
		}
		fill(im, image.Rect(0, y, viewW, y+1), c)
	}
	backdropCache.t, backdropCache.im = *t, im
	return im
}

// mixI: a and b, k/4096 of the way to b, with integers.
func mixI(a, b color.RGBA, k int) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(int(x) + (int(y)-int(x))*k/4096) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

// --- the frame ---

// place: a console d places from the chosen one: its x, its size's percent
// and its lift.
func place(d, launch float64) (x, pct, lift int) {
	a := math.Abs(d)
	off := a * spacing
	if a > 1 {
		off = spacing + (a-1)*spacingFar
	}
	off *= 1 + 1.6*launch // the rest step aside
	if d < 0 {
		off = -off
	}
	near := 1 - math.Min(a, 1)
	pct = 60 + int(40*near+0.5)
	lift = int(liftPx*near + 0.5)
	if a < 0.5 {
		pct += int(12 * launch)
		lift += int(14 * launch)
	}
	return viewW/2 + int(math.Round(off)), pct, lift
}

func frame(root string, gs []game, v view, t *theme) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	copy(im.Pix, backdrop(t).Pix)
	caps := t.caps()
	n := len(gs)
	pos := float64(v.idx)
	if v.moving {
		pos = v.pos
	}
	// each console's place from the chosen one, the farthest drawn first
	type item struct {
		j int
		d float64
	}
	var items []item
	for j := range gs {
		d := math.Mod(float64(j)-pos, float64(n))
		if d < -float64(n)/2 {
			d += float64(n)
		} else if d >= float64(n)/2 {
			d -= float64(n)
		}
		items = append(items, item{j, d})
	}
	for a := 0; a < len(items); a++ { // a few: an insertion sort by distance, far to near
		for b := a; b > 0 && math.Abs(items[b].d) > math.Abs(items[b-1].d); b-- {
			items[b], items[b-1] = items[b-1], items[b]
		}
	}
	for _, it := range items {
		if n == 1 && it.d != 0 {
			continue
		}
		x, pct, lift := place(it.d, v.launch)
		if r := artW * pct / 200; x+r < 0 || x-r > viewW { // off the screen: not even decoded
			continue
		}
		a := artOf(root, gs[it.j])
		sp, sh := a.level(nearestLevel(pct))
		if it.j == v.idx && v.animate && a.animated() {
			sp, sh = a.frameAt(v.animT), a.shade[chosenLevel]
		}
		w, h := sp.Rect.Dx(), sp.Rect.Dy()
		if x+w/2 < 0 || x-w/2 > viewW {
			continue
		}
		blit(im, sh, x-sh.Rect.Dx()/2, feetY-sh.Rect.Dy()/2)
		blit(im, sp, x-w/2, feetY-h-lift)
	}

	cur := gs[v.idx]
	font20.centred(im, viewW/2, nameY, cur.Name, t.title, caps)
	status := v.status
	if status == "" {
		status = statusOf(root, cur)
	}
	font14.centred(im, viewW/2, statusY, status, t.text, caps)
	if v.progress >= 0 {
		x := (viewW - progressW) / 2
		fill(im, image.Rect(x, progressY, x+progressW, progressY+3), t.frame)
		fill(im, image.Rect(x, progressY, x+progressW*min(v.progress, 100)/100, progressY+3), t.pick)
	} else { // the page dots, as Q2 Pod's pages have them
		for j := 0; j < n; j++ {
			c := t.frame
			if j == v.idx {
				c = t.pick
			}
			drawDot(im, viewW/2-(n-1)*7+j*14, dotsY, c)
		}
	}
	drawStatusBar(im, t, v.st, v.now, "Emu Hub")
	drawMenuButton(im, t, v.menuDot)

	switch {
	case v.ask != "":
		dim(im, 0.55)
		popup(im, t, v.ask, v.rows, v.askSel)
	case v.msg != "":
		dim(im, 0.35)
		popup(im, t, v.msg, nil, -1)
	}
	if v.crt > 0 {
		collapse(im, v.crt)
	}
	return im
}

// drawDot: a page dot, 7 px across, at (cx, cy).
func drawDot(im *image.RGBA, cx, cy int, c color.RGBA) {
	for y := -4; y <= 4; y++ {
		for x := -4; x <= 4; x++ {
			switch d := x*x + y*y; {
			case d <= 9:
				blendInt(im, cx+x, cy+y, c, 255)
			case d <= 16:
				blendInt(im, cx+x, cy+y, c, 255*(16-d)/7)
			}
		}
	}
}

// drawLED: a 6 px light with a soft glow, at (cx, cy).
func drawLED(im *image.RGBA, cx, cy int, c color.RGBA) {
	for y := -8; y <= 8; y++ {
		for x := -8; x <= 8; x++ {
			d := x*x + y*y
			switch {
			case d <= 9:
				blendInt(im, cx+x, cy+y, c, 255)
			case d <= 64:
				blendInt(im, cx+x, cy+y, c, 70*(64-d)/55)
			}
		}
	}
}

// collapse: the picture squeezed to a bright line, then the line to a dot,
// as an old set switching off (c 0..1); everything else black.
func collapse(im *image.RGBA, c float64) {
	src := image.NewRGBA(im.Rect)
	copy(src.Pix, im.Pix)
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2] = 0, 0, 0
	}
	white := rgb(0xffffff)
	mid := viewH / 2
	if c < 0.6 { // squeeze
		k := 1 - c/0.6
		k = k * k
		hh := max(int(float64(viewH)*k/2), 1)
		glow := int((1 - k) * (1 - k) * 170)
		for y := mid - hh; y < mid+hh; y++ {
			sy := mid + (y-mid)*viewH/2/hh
			sy = min(max(sy, 0), viewH-1)
			copy(im.Pix[y*im.Stride:(y+1)*im.Stride], src.Pix[sy*src.Stride:(sy+1)*src.Stride])
			for x := 0; x < viewW; x++ {
				blendInt(im, x, y, white, glow)
			}
		}
		return
	}
	k := 1 - (c-0.6)/0.4 // the line to a dot
	hw := int(float64(viewW) / 2 * k * k)
	a := int(255 * math.Min(1, k*3))
	for y := mid - 2; y < mid+2; y++ {
		for x := viewW/2 - hw - 6; x <= viewW/2+hw+6; x++ {
			edge := 255
			if dx := abs(x-viewW/2) - hw; dx > 0 {
				edge = 255 * (6 - dx) / 6
			}
			blendInt(im, x, y, white, a*edge/255)
		}
	}
	if k > 0 { // the dot's glow
		drawLED(im, viewW/2, mid, mix(white, rgb(0xbfd8ff), 0.3))
	}
}

// The menu button, under the status bar at the right, as Q2 Pod's Now
// Playing has its More: three dots in a soft disc, and the accent's dot on it
// when the chosen console has an update.
const menuR = 15

func menuCentre(t *theme) (int, int) { return viewW - 30, barHeight(t) + 21 }

// menuHit: a touch at (x, y) is on the menu button (a finger's room round it).
func menuHit(t *theme, x, y int) bool {
	cx, cy := menuCentre(t)
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= 26*26
}

func drawMenuButton(im *image.RGBA, t *theme, dot bool) {
	cx, cy := menuCentre(t)
	disc(im, cx, cy, menuR, mix(t.box, t.title, 0.16))
	for _, dx := range []int{-6, 0, 6} {
		disc(im, cx+dx, cy, 2, t.title)
	}
	if dot {
		disc(im, cx+11, cy-11, 6, t.box)
		disc(im, cx+11, cy-11, 4, t.pick)
	}
}

// disc: a filled circle of radius r at (cx, cy), its edge softened, with integers.
func disc(im *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := -r - 1; y <= r+1; y++ {
		for x := -r - 1; x <= r+1; x++ {
			d := x*x + y*y
			switch {
			case d <= (r-1)*(r-1):
				blendInt(im, cx+x, cy+y, c, 255)
			case d <= (r+1)*(r+1):
				// across the 2 px rim, d runs (r-1)^2..(r+1)^2: 4r wide
				blendInt(im, cx+x, cy+y, c, 255*((r+1)*(r+1)-d)/(4*r))
			}
		}
	}
}
