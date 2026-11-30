package main

// The status bar along the top, as Q2 Pod's own (docs/ipod.md, Status bar):
//
//   - Modern and Minimal: 30 rows, black (in Light Mode, Modern's a light grey
//     and Minimal's the paper), the clock in the middle, Wi-Fi and the battery
//     at the right, inside the glass's rounded corners;
//   - Classic: 26 rows of the theme's gloss (the bar stops Q2_POPUP hands a
//     game as its title strip) over its line, the title in the middle, the
//     clock at the left and the icons at the right, all in the ink.
//
// The battery is read from the kernel's power supply and Wi-Fi from
// /proc/net/wireless, every few seconds; where they can't be read (the
// emulator) their icons aren't drawn. Q2 Pod doesn't tell an app its 24-hour
// setting, so the clock is its 12-hour one, as it is out of the box.

import (
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	barModern  = 30
	barClassic = 26
	barInset   = 56 // the glass's corners: Q2 Pod's bar keeps its ink this far in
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
	wifi     int // 0..3 arcs lit; -1 no link
}

func readStatus() status {
	s := status{battery: -1, wifi: -1}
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
			f := strings.Fields(line)
			if len(f) < 3 || !strings.HasSuffix(f[0], ":") || f[0] == "Inter-|" {
				continue
			}
			q, e := strconv.ParseFloat(strings.TrimSuffix(f[2], "."), 64)
			if e != nil {
				continue
			}
			switch { // link quality, out of 70
			case q >= 50:
				s.wifi = 3
			case q >= 30:
				s.wifi = 2
			case q > 0:
				s.wifi = 1
			default:
				s.wifi = 0
			}
		}
	}
	return s
}

func barHeight(t *theme) int {
	if t.style == styleClassic {
		return barClassic
	}
	return barModern
}

// clockText: Q2 Pod's 12-hour clock: "2:09 AM", or on Classic's bar, beside
// its title, "2:09".
func clockText(now time.Time, classic bool) string {
	if classic {
		return now.Format("3:04")
	}
	return now.Format("3:04 PM")
}

func drawStatusBar(im *image.RGBA, t *theme, st status, now time.Time, title string) {
	h := barHeight(t)
	ink := rgb(0xffffff)
	dark := luma(t.box) < 128
	switch {
	case t.style == styleClassic:
		for i := 0; i < h-1; i++ {
			fill(im, image.Rect(0, i, viewW, i+1), t.head[i*popRow/(h-1)])
		}
		fill(im, image.Rect(0, h-1, viewW, h), t.frame)
		ink = t.title
	case dark:
		fill(im, image.Rect(0, 0, viewW, h), rgb(0))
	case t.style == styleModern:
		fill(im, image.Rect(0, 0, viewW, h), mix(t.box, rgb(0), 0.07))
		ink = t.title
	default:
		fill(im, image.Rect(0, 0, viewW, h), t.box)
		ink = t.title
	}
	caps := t.caps()
	y := (h - font14.h) / 2
	if t.style == styleClassic {
		font14.centred(im, viewW/2, y, title, ink, caps)
		font14.draw(im, barInset, y, clockText(now, true), ink, caps)
	} else {
		font14.centred(im, viewW/2, y, clockText(now, false), ink, caps)
	}
	// the right-hand group: Wi-Fi, then the battery at the inset
	x := viewW - barInset
	cy := h / 2
	if st.battery >= 0 {
		x -= 25
		drawBattery(im, x, cy-6, st, ink)
		x -= 6
	}
	if st.wifi >= 0 {
		x -= 15
		drawWifi(im, x+7, cy+5, st.wifi, ink)
	}
}

var (
	battCharge = rgb(0x34c759)
	battLow    = rgb(0xff1448) // Q2 Pod's BATT_LOW_RGB
)

// drawBattery: a 23 x 12 battery at (x, y), its terminal at the right, filled
// to the level: green while charging, red when low.
func drawBattery(im *image.RGBA, x, y int, st status, ink color.RGBA) {
	w, h := 21, 11
	fillC := ink
	switch {
	case st.charging:
		fillC = battCharge
	case st.battery < 15:
		fillC = battLow
	}
	outline := image.Rect(x, y, x+w, y+h)
	for _, r := range []image.Rectangle{
		{outline.Min, image.Pt(outline.Max.X, y+1)}, {image.Pt(x, y+h-1), outline.Max},
		{outline.Min, image.Pt(x+1, y+h)}, {image.Pt(x+w-1, y), outline.Max},
	} {
		fill(im, r, ink)
	}
	fill(im, image.Rect(x+w, y+3, x+w+2, y+h-3), ink) // the terminal
	if fw := (w - 4) * st.battery / 100; fw > 0 {
		fill(im, image.Rect(x+2, y+2, x+2+max(fw, 1), y+h-2), fillC)
	}
}

// drawWifi: a dot and three arcs over it, centred on (cx, by), the arcs past
// the signal's level faint.
func drawWifi(im *image.RGBA, cx, by, level int, ink color.RGBA) {
	rings := [3][2]int{{12, 20}, {36, 56}, {81, 110}} // squared radii: about 3.5-4.5, 6-7.5, 9-10.5
	for y := by - 11; y <= by; y++ {                  // the battery's height, as Q2 Pod's arcs
		for x := cx - 11; x <= cx+11; x++ {
			dx, dy := x-cx, by-y
			d := dx*dx + dy*dy
			if d <= 2 {
				blendInt(im, x, y, ink, 255)
				continue
			}
			if abs(dx) > dy { // a quarter turn either side of up
				continue
			}
			for i, r := range rings {
				if d >= r[0] && d <= r[1] {
					a := 255
					if i >= level {
						a = 70
					}
					blendInt(im, x, y, ink, a)
				}
			}
		}
	}
}
