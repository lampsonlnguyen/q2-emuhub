package main

// The status bar along the top, as Q2 Pod's own (q2-pod docs/ipod.md, Status
// bar and clock):
//
//   - Modern and Minimal: 30 rows, the page's colour (Modern's grey in Light
//     Mode), the clock in the middle, or the title with Time in Title off,
//     Wi-Fi and the battery at the right;
//   - Classic and Classic Modern: 26 rows, its gloss in Light Mode and flat in
//     the dark, the title at the left, the clock in the middle (none with Time
//     in Title off), the icons at the right.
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

// barLine: the line under Classic's bar.
func (l *look) barLine() color.RGBA {
	if l.light {
		return rgb(0x5a595a)
	}
	return rgb(0x333333)
}

// ramp: row j of h of a top to bottom run of colours, each at its percent.
func ramp(stops [][2]int, j, h int) color.RGBA {
	p, k := j*25600/(h-1), 0
	for k+2 < len(stops) && p > stops[k+1][1]*256 {
		k++
	}
	lo, hi := stops[k], stops[k+1]
	return rgb(mixRGB(uint32(lo[0]), uint32(hi[0]), uint32(p-lo[1]*256), uint32((hi[1]-lo[1])*256)))
}

// gloss: row j of h of Classic's bar.
func (l *look) gloss(j, h int) color.RGBA {
	if !l.light {
		return rgb(0x1c1c1c)
	}
	return ramp([][2]int{{0xffffff, 0}, {0xe7e7e7, 26}, {0xcecbce, 53}, {0xadaaad, 79}, {0x9c9e9c, 100}}, j, h)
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
	battClassic = 29 // and Classic's, its edge's soft column too
)

func drawStatusBar(im *image.RGBA, t *theme, st status, now time.Time, title string) {
	h := t.barHeight()
	fill(im, image.Rect(0, 0, viewW, h), t.bar)
	if t.classic() {
		for y := 0; y < h-1; y++ {
			fill(im, image.Rect(0, y, viewW, y+1), t.gloss(y, h-1))
		}
		if t.light {
			fill(im, image.Rect(0, h-2, viewW, h-1), rgb(0x848584))
		}
		fill(im, image.Rect(0, h-1, viewW, h), t.barLine())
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
			drawClassicBattery(im, x+1, 5, st, t.light)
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

// Classic's battery: the level's colours over the empty ones, and its bolt.
var (
	battFull = [][2]int{{0x90b27d, 0}, {0xc4ebac, 8}, {0xdcf9c5, 17}, {0xcbefb1, 25}, {0xade586, 33}, {0xa6e27b, 42}, {0x92ce68, 50},
		{0x67a83f, 58}, {0x4e972c, 67}, {0x4e972d, 75}, {0x56a035, 83}, {0x58a437, 92}, {0x539933, 100}}
	battEmpty = [][2]int{{0x56585d, 0}, {0x595a61, 8}, {0x5f6168, 17}, {0x63656c, 25}, {0x6b6d73, 33}, {0x76787e, 42}, {0x85878d, 50},
		{0x898b92, 58}, {0x8d8f96, 67}, {0x94969c, 75}, {0x9ea0a5, 83}, {0xa0a3a6, 92}, {0x797b7c, 100}}
	battBolt = [...]string{"", "    ##", "   +#", "   ##", "  +##++", " +###+", " +++#+", "   +#", "   #+", "   +"}
)

// drawClassicBattery: Classic's, 26 x 13 and its nub, its body at (x, y), as
// the firmware draws it: an icon of its own colours in both halves.
func drawClassicBattery(im *image.RGBA, x, y int, st status, light bool) {
	const w, h = 26, 13
	line, black, white := rgb(0x717070), rgb(0), rgb(0xffffff)
	dot := func(dx, dy, a int, c color.RGBA) { blendInt(im, x+dx, y+dy, c, a) }
	level, low := (w-2)*st.battery/100, false
	switch {
	case st.charging:
		level = w - 2
	case st.battery < battLow:
		level, low = 3, true
	}
	for j := 0; j < h-2; j++ {
		full := ramp(battFull, j, h-2)
		if low {
			full = rgb(0xd9402e)
		}
		fill(im, image.Rect(x+1, y+1+j, x+w-1, y+2+j), ramp(battEmpty, j, h-2))
		fill(im, image.Rect(x+1, y+1+j, x+1+level, y+2+j), full)
		dot(0, 1+j, 255, line)
		dot(w-1, 1+j, 255, line)
		dot(w-2, 1+j, 64, black)
	}
	for i := 1; i < w-1; i++ {
		dot(i, 0, 255, line)
		dot(i, h-1, 255, rgb(0x5b6c52))
	}
	for _, c := range [][3]int{{0, 0, 191}, {w - 1, 0, 191}, {0, h - 1, 128}, {w - 1, h - 1, 128}, // the corners
		{w, 4, 255}, {w, 8, 255}, {w + 1, 4, 191}, {w + 1, 5, 255}, {w + 1, 6, 255}, {w + 1, 7, 255}, {w + 1, 8, 191}} { // the nub
		dot(c[0], c[1], c[2], line)
	}
	if light { // a soft edge, and a white line under it
		for j := 0; j < h; j++ {
			dot(-1, j, 51, black)
		}
		for i := 0; i < w; i++ {
			dot(i, -1, 28, black)
			if i < w-1 {
				dot(i, h+1, 179, white)
			}
		}
		for _, d := range [][2]int{{w, 9}, {w + 1, 9}, {w, 10}, {w + 1, 10}} {
			dot(d[0], d[1], 153, white)
		}
	}
	if st.charging {
		for j, r := range battBolt {
			for i, c := range r {
				if c == '#' {
					dot(8+i, 1+j, 255, rgb(0x3c4a34))
				} else if c == '+' {
					dot(8+i, 1+j, 140, rgb(0x3c4a34))
				}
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
