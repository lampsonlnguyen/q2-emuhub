package main

// The shelf, after Slot's (slot-cfw.fyi) cartridge shelf, with consoles: a
// lit wall in the theme's colours, a plank the consoles stand on, the chosen
// one lifted forward and its neighbours smaller at the edges, the name under
// the plank, and a bezel along the bottom with an LED, the place and the
// clock. Launching collapses the screen like a CRT switching over; coming
// back opens it again.

import (
	"fmt"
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
	nameY       = 240
	statusY     = 265
	progressY   = 285
	bezelY      = 296
	spacing     = 150 // centre to neighbour
	spacingFar  = 105 // and on past it
	liftPx      = 8   // the chosen console, off the plank
	progressW   = 120
)

// view is what the screen shows.
type view struct {
	idx       int
	pos       float64 // the shelf's place, in consoles; used when moving
	moving    bool
	status    string  // overrides the chosen entry's own
	progress  int     // a download's percent; -1 none
	pulse     bool    // the LED breathes: a job runs
	launch    float64 // 0..1: the chosen console rises, the rest step aside
	crt       float64 // 0..1: the screen collapsing to a line, then a dot
	ask       string  // a question's title, with Install and Cancel
	askSel    int
	uninstall bool
	msg       string // a pop-up with a title alone
	now       time.Time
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
	for y := 0; y < plankTop; y++ {
		for x := 0; x < viewW; x++ {
			// the wall: darker up top, a soft light behind the chosen console, a faint grain
			c := mix(t.box, black, 0.22*(1-float64(y)/plankTop))
			dx, dy := float64(x-viewW/2)/190, float64(y-125)/120
			if d := dx*dx + dy*dy; d < 1 {
				c = mix(c, spot, (1-d)*(1-d))
			}
			g := (math.Sin(float64(y)*0.9+2.2*math.Sin(float64(x)/53)+0.8*math.Sin(float64(x)/17+float64(y)/31))*0.6 +
				math.Sin(float64(x)*1.7+float64(y)*0.31)*0.4) * 0.011 // a fine grain, felt more than seen
			if g > 0 {
				c = mix(c, white, g)
			} else {
				c = mix(c, black, -g)
			}
			// the corners fall off
			vx, vy := math.Abs(float64(x-viewW/2))/float64(viewW/2), float64(y)/plankTop
			c = mix(c, black, 0.18*vx*vx*(1-vy*0.5))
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
	for y := plankBottom; y < bezelY; y++ { // the plank's shadow on the wall under it
		k := float64(y-plankBottom) / 10
		c := below
		if k < 1 {
			c = mix(mix(below, black, 0.5), below, k)
		}
		fill(im, image.Rect(0, y, viewW, y+1), c)
	}
	// the bezel: Classic's in its title strip's gradient, the others a dark plate
	for i := 0; bezelY+i < viewH; i++ {
		c := mix(t.box, black, 0.5)
		if t.style == styleClassic {
			c = t.head[i*popRow/(viewH-bezelY)]
		}
		fill(im, image.Rect(0, bezelY+i, viewW, bezelY+i+1), c)
	}
	fill(im, image.Rect(0, bezelY, viewW, bezelY+1), mix(t.box, t.title, 0.22))
	notch := mix(im.RGBAAt(viewW/2, viewH-4), black, 0.45)
	rrect(im, viewW/2-34, bezelY+7, 68, 11, 5.5, []color.RGBA{notch})
	backdropCache.t, backdropCache.im = *t, im
	return im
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
		a := artOf(root, gs[it.j])
		sp, sh := a.level(nearestLevel(pct))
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
	}

	// the bezel: the LED, the place, the clock
	ink := t.text
	if t.style == styleClassic {
		ink = t.title
	}
	led := t.frame
	if installed(root, cur) {
		led = t.pick
	}
	if v.pulse { // a job: breathing, about once a second
		ms := v.now.UnixMilli() % 1200
		k := int(ms)
		if k > 600 {
			k = 1200 - k
		}
		led = mix(t.frame, t.pick, float64(k)/600)
	}
	drawLED(im, viewW/2, bezelY+12, led)
	by := bezelY + (viewH-bezelY-font14.h)/2 + 1
	font14.draw(im, 12, by, fmt.Sprintf("%d / %d", v.idx+1, n), ink, caps)
	clock := v.now.Format("15:04")
	font14.draw(im, viewW-12-font14.width(clock, caps), by, clock, ink, caps)

	switch {
	case v.ask != "":
		dim(im, 0.55)
		rows := askRows
		if v.uninstall {
			rows = []string{"Uninstall", "Cancel"}
		}
		popup(im, t, v.ask, rows, v.askSel)
	case v.msg != "":
		dim(im, 0.35)
		popup(im, t, v.msg, nil, -1)
	}
	if v.crt > 0 {
		collapse(im, v.crt)
	}
	return im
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
