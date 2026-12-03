package main

// The status bar along the top, as Q2 Pod's own (q2-pod docs/ipod.md, Status
// bar and clock):
//
//   - Modern and Minimal: 30 rows, the page's colour (Modern's grey in Light
//     Mode), the clock in the middle, or the title with Time in Title off,
//     Wi-Fi and the battery at the right;
//   - Classic and Classic Modern: 26 rows, flat (one grey and a line), the title
//     at the left, the clock in the middle (none with Time in Title off), the
//     icons at the right.
//
// The battery is read from the kernel's power supply and Wi-Fi from
// /proc/net/wireless, every few seconds; where they can't be read (the
// emulator) their icons aren't drawn.
// ponytail: the battery is always the plain icon (Q2 Pod's Battery setting can
// add or choose the number), the bar the theme's own whatever Status Bar says,
// and nothing is drawn at the left: no Q2 mark, and no play state, which the
// firmware doesn't tell a game.

import (
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	barFlat    = 30
	barClassic = 26
	statusRead = 5 * time.Second
)

// Where the status comes from; tests point them elsewhere.
var (
	powerDir     = "/sys/class/power_supply/battery"
	wirelessFile = "/proc/net/wireless"
)

type status struct {
	battery  int // percent; -1 unknown
	charging bool
	wifi     bool // a link
}

func readStatus() status {
	s := status{battery: -1}
	if b, e := os.ReadFile(powerDir + "/capacity"); e == nil {
		if v, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && v >= 0 && v <= 100 {
			s.battery = v
		}
	}
	if b, e := os.ReadFile(powerDir + "/status"); e == nil {
		s.charging = strings.TrimSpace(string(b)) == "Charging" || strings.TrimSpace(string(b)) == "Full"
	}
	if b, e := os.ReadFile(wirelessFile); e == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) > 2 && strings.HasSuffix(f[0], ":") {
				s.wifi = true
			}
		}
	}
	return s
}

func (l *look) barHeight() int {
	if l.classic() {
		return barClassic
	}
	return barFlat
}

// clockText: the firmware's clock, "14:09" or "2:09 PM", and on Classic's bar,
// beside its title, "2:09".
func (l *look) clockText(now time.Time) string {
	switch {
	case l.clock24:
		return now.Format("15:04")
	case l.classic():
		return now.Format("3:04")
	}
	return now.Format("3:04 PM")
}

const (
	barTitleX   = 59 // Classic's title
	barRight    = 54 // the icons' end, from the right, clear of the glass's corner
	barRightC   = 60 // and Classic's
	barGap      = 4
	wifiW       = 14
	battW       = 18 // the battery with its nub
	battClassic = 28 // and Classic's
)

func drawStatusBar(im *image.RGBA, t *theme, st status, now time.Time, title string) {
	h := t.barHeight()
	fill(im, image.Rect(0, 0, viewW, h), t.bar)
	if t.classic() {
		fill(im, image.Rect(0, h-1, viewW, h), t.barLine)
		y := (h - 2 - t.small.h) / 2
		t.bold.draw(im, barTitleX, y, title, t.ink, false)
		if !t.titled {
			t.small.centred(im, viewW/2, y, t.clockText(now), t.ink, false)
		}
	} else if t.titled {
		t.bold.centred(im, viewW/2, (h-t.bold.h)/2, title, t.ink, false)
	} else {
		t.small.centred(im, viewW/2, (h-t.small.h)/2-1, t.clockText(now), t.ink, false)
	}
	// the icons, from the right
	x, wifiY := viewW-barRight, 7
	if t.classic() {
		x, wifiY = viewW-barRightC, 3
	}
	if st.battery >= 0 {
		if t.classic() {
			x -= battClassic
			drawClassicBattery(im, x, 5, st)
		} else {
			x -= battW
			drawBattery(im, x, 10, st, t.ink)
		}
		x -= barGap
	}
	if st.wifi {
		drawWifi(im, x-wifiW, wifiY, t.ink)
	}
}

const battLow = 15 // under it, the battery is low

// drawBattery: the flat bars' battery, 16 x 11 and its nub, at (x, y), filled
// to the level; green and full while charging, red when low.
func drawBattery(im *image.RGBA, x, y int, st status, ink color.RGBA) {
	const w, h = 16, 11
	level := st.battery
	switch {
	case st.charging:
		ink, level = rgb(0x34c759), 100
	case level < battLow:
		ink = rgb(0xff1448)
	}
	box := func(x0, y0, x1, y1 int) { fill(im, image.Rect(x+x0, y+y0, x+x1, y+y1), ink) }
	box(1, 0, w-1, 1)
	box(1, h-1, w-1, h)
	box(0, 1, 1, h-1)
	box(w-1, 1, w, h-1)
	box(w, 3, w+2, 8)
	box(2, 2, 2+(w-4)*level/100, h-2)
}

var battBolt = [...]string{"", "    ##", "   +#", "   ##", "  +##++", " +###+", " +++#+", "   +#", "   #+", "   +"}

// drawClassicBattery: Classic's, 26 x 13 and its nub, at (x, y): the firmware's
// shape and green, one flat colour, the same in both halves.
func drawClassicBattery(im *image.RGBA, x, y int, st status) {
	const w, h = 26, 13
	line, full, bolt := rgb(0x717070), rgb(0x92ce68), rgb(0x3c4a34)
	box := func(x0, y0, x1, y1 int, c color.RGBA) { fill(im, image.Rect(x+x0, y+y0, x+x1, y+y1), c) }
	level := (w - 2) * st.battery / 100
	switch {
	case st.charging:
		level = w - 2
	case st.battery < battLow:
		level, full = 3, rgb(0xd9402e)
	}
	rrect(im, x, y, w, h, 1, line)
	box(1, 1, w-1, h-1, rgb(0x85878d))
	box(1, 1, 1+level, h-1, full)
	box(w, 4, w+2, 9, line)
	if !st.charging {
		return
	}
	for j, r := range battBolt {
		for i, c := range r {
			if c == '#' {
				blendInt(im, x+8+i, y+1+j, bolt, 255)
			} else if c == '+' {
				blendInt(im, x+8+i, y+1+j, bolt, 140)
			}
		}
	}
}

// drawWifi: the bars' Wi-Fi, a dot and three arcs over it, 14 px wide, its box
// at (x, y); each pixel of its edges by sixteen samples.
func drawWifi(im *image.RGBA, x, y int, ink color.RGBA) {
	rings := [...][2]int{{0, 14 * 14}, {23 * 23, 38 * 38}, {50 * 50, 66 * 66}, {79 * 79, 98 * 98}} // squared radii, in tenths
	for j := 0; j < wifiW; j++ {
		for i := 0; i < wifiW; i++ {
			n := 0
			for k := 0; k < 16; k++ {
				dx, dy := abs((8*i+2*(k&3)+1)*10/8-70), 126-(8*j+2*(k>>2)+1)*10/8
				d := dx*dx + dy*dy
				for r, ring := range rings {
					if d >= ring[0] && d <= ring[1] && (r == 0 || dx <= dy) { // an arc: a quarter turn
						n++
					}
				}
			}
			blendInt(im, x+i, y+j, ink, n*255/16)
		}
	}
}
