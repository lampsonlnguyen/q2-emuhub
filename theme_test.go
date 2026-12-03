package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// classicValue: a whole classic Q2_POPUP, its gradients (the strip a grey ramp, the band a blue one) not read.
func classicValue() string {
	v := "classic ffffff 8a8a8a 000000 222222 2f6fd6 ffffff"
	for i := 0; i < popRow; i++ {
		g := 0xee - i*2
		v += fmt.Sprintf(" %02x%02x%02x", g, g, g)
	}
	for i := 0; i < popRow; i++ {
		v += fmt.Sprintf(" %02x%02x%02x", 0x30, 0x80-i, 0xe0-i*2)
	}
	return v
}

// testTheme: the look with no config, Minimal's dark one, and its own pop-up.
var testTheme = newTheme(readLook("", "", time.Time{}), "")

func TestThePopupReadsQ2PopupAndRefusesPartValues(t *testing.T) {
	c, ok := parsePopup(classicValue())
	if !ok || c.style != styleClassic || c.box != rgb(0xffffff) || c.frame != rgb(0x8a8a8a) || c.title != rgb(0) || c.text != rgb(0x222222) || c.pick != rgb(0x2f6fd6) || c.pickText != rgb(0xffffff) {
		t.Fatalf("%+v", c)
	}
	m, ok := parsePopup("modern 1c1c1c 3a3a3a ffffff aaaaaa ff3b30 ffffff")
	if !ok || m.style != styleModern || m.pick != rgb(0xff3b30) {
		t.Fatalf("%+v", m)
	}
	if m, ok := parsePopup("minimal 000000 4a4a4a ffffff 8e8e93 ffffff ffffff more later"); !ok || m.style != styleMinimal {
		t.Fatal("later fields refused")
	}
	for _, junk := range []string{"", "minimal", "sepia 000000 000000 000000 000000 000000 000000",
		"modern 000000 000000 000000 000000 000000", "modern 000000 000000 000000 000000 000000 00000g",
		"modern 000000 000000 000000 000000 000000 0000000", "classic 000000 000000 000000 000000 000000", " ",
		"modern 000000 000000 000000 000000 000000 FFFFFF"} {
		if _, ok := parsePopup(junk); ok {
			t.Errorf("%q taken", junk)
		}
	}
}

func at(im *image.RGBA, x, y int) color.RGBA { return im.RGBAAt(x, y) }

func TestTheScreenWearsTheTheme(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r)
	for _, c := range []struct {
		theme int
		light bool
		popup string
	}{
		{themeMinimal, false, ""}, {themeMinimal, true, "minimal f4f4f4 b4b4b4 161616 7a7a7a 161616 161616"},
		{themeClassic, false, ""}, {themeClassic, true, classicValue()},
		{themeModern, false, "modern 1c1c1c 3a3a3a ffffff aaaaaa ff3b30 ffffff"}, {themeModern, true, ""},
		{themeClassicModern, true, ""},
	} {
		th := testLook(t, c.theme, c.light, c.popup)
		name := fmt.Sprint(c.theme, c.light)
		im := framed(r, gs, view{idx: 1, progress: -1}, &th)
		// the page, the plank and nothing else behind the consoles
		for _, p := range []struct {
			y    int
			want color.RGBA
		}{{60, th.page}, {plankTop - 1, th.page}, {plankTop, th.rest}, {plankBottom - 1, th.rest}, {plankBottom, th.page}, {viewH - 1, th.page}} {
			if got := at(im, 250, p.y); got != p.want {
				t.Errorf("%s: row %d %v, want %v", name, p.y, got, p.want)
			}
		}
		// the bar: one colour, and Classic's line under it
		line, rows := th.bar, th.barHeight()
		if th.classic() {
			line = th.barLine
		}
		for y := 0; y < rows; y++ {
			want := th.bar
			if y == rows-1 {
				want = line
			}
			if got := at(im, 30, y); got != want {
				t.Errorf("%s: bar's row %d %v, want %v", name, y, got, want)
			}
		}
		if got := at(im, 30, rows); got != th.page {
			t.Errorf("%s: under the bar %v", name, got)
		}
		// the page dots, the chosen one in the ink's tone; the menu's three dots, on no disc
		n := len(gs)
		if got := at(im, viewW/2-(n-1)*8+1*16, dotsY); got != th.drawn(0xeeeeee) {
			t.Errorf("%s: chosen dot %v", name, got)
		}
		if got := at(im, viewW/2-(n-1)*8+3*16, dotsY); got != th.drawn(0x555555) {
			t.Errorf("%s: other dot %v", name, got)
		}
		cx, cy := menuCentre(&th)
		for dx, want := range map[int]color.RGBA{-9: th.ink, 0: th.ink, 9: th.ink, 5: th.page, 14: th.page} {
			if got := at(im, cx+dx, cy); got != want {
				t.Errorf("%s: menu button at %d %v, want %v", name, dx, got, want)
			}
		}
		// the question: its chosen row as the pop-up marks it
		q := framed(r, gs, view{idx: 1, progress: -1, ask: "Install N64?", rows: []string{"Cancel", "Install"}, askSel: 1}, &th)
		h := popH(&th, 2)
		y, x := (viewH-h)/2, (viewW-popW)/2
		row := y + popTop(&th) + popRow
		switch th.style {
		case styleClassic:
			for i := 0; i < h; i++ { // flat: the strip the bar's colour, its line, the rows, the chosen one pick
				want := th.box
				switch {
				case i < popRow:
					want = th.bar
				case i == popRow:
					want = th.frame
				case i >= row-y:
					want = th.pick
				}
				if got := at(q, x+popW-20, y+i); got != want {
					t.Errorf("%s: pop-up's row %d %v, want %v", name, i, got, want)
				}
			}
		case styleModern:
			if got := at(q, x+popW-14, row+16); got != th.pick {
				t.Errorf("%s: row %v", name, got)
			}
		case styleMinimal:
			if got := at(q, x+76+3, row+16); got != th.pick {
				t.Errorf("%s: dot %v", name, got)
			}
			long := framed(r, gs, view{idx: 1, progress: -1, ask: "N64", rows: []string{"Update to v1.4.0-beta.2", "Remove"}, askSel: 1}, &th)
			if at(long, x+24+3, row+16) != th.pick || at(long, x+76+3, row+16) == th.pick {
				t.Errorf("%s: the dot beside a long row", name)
			}
		}
		if rowAt(&th, 2, viewW/2, row+5) != 1 || rowAt(&th, 2, 5, row+5) != -1 {
			t.Errorf("%s: touch rows", name)
		}
		// a message: one flat box in the middle
		m := framed(r, gs, view{idx: 1, progress: -1, msg: "Removed"}, &th)
		box, under, got := th.drawn(0x2b2b2b), at(im, viewW/2, 140), at(m, viewW/2, 140)
		if want := uint8(int(under.R) + (int(box.R)-int(under.R))*0xee/255); got.R != want {
			t.Errorf("%s: toast %v, want %d", name, got, want)
		}
	}
}

func TestMinimalWritesCapitals(t *testing.T) {
	if string(shown("Pocket Boy", true)) != "POCKET BOY" || string(shown("Pocket Boy", false)) != "Pocket Boy" {
		t.Fatal("capitals")
	}
	if sans20.width("ab", true) != sans20.adv['A'-32]+sans20.adv['B'-32]+capsTrack {
		t.Fatal("tracking")
	}
	if s := sans17.fit(strings.Repeat("Long name ", 20), 200, false); sans17.width(s, false) > 200 || !strings.HasSuffix(s, "…") {
		t.Fatalf("not fitted: %q", s)
	}
}

func TestTheHubTakesItsThemeFromQ2Popup(t *testing.T) {
	t.Setenv("Q2_POPUP", "modern 1c1c1c 3a3a3a ffffff aaaaaa ff3b30 ffffff")
	r := newRig(t, nil)
	var th theme
	r.get(func(h *hub) { th = h.theme })
	if th.style != styleModern || th.pick != rgb(0xff3b30) {
		t.Fatalf("%+v", th)
	}
	for _, config := range []string{"THEME=1", "THEME=3\nLIGHT=1"} { // Classic Blue's flat row, not the value's 2f6fd6
		for _, value := range []string{classicValue(), ""} {
			if th := newTheme(lookOf(t, "[IPOD]\n"+config+"\n", "", noon), value); th.pick != rgb(0x007dde) || th.style != styleClassic {
				t.Errorf("%s, %.7q: %+v", config, value, th.popupLook)
			}
		}
	}
	// a pop-up that isn't Classic's keeps its own
	if th := newTheme(lookOf(t, "[IPOD]\nTHEME=1\n", "", noon), "modern 1c1c1c 3a3a3a ffffff aaaaaa ff3b30 ffffff"); th.pick != rgb(0xff3b30) {
		t.Errorf("%+v", th.popupLook)
	}
}

func TestACaptionsLinesAreAsFarApartAsCoverFlows(t *testing.T) {
	r := t.TempDir()
	for theme, apart := range []int{themeMinimal: 32, themeClassic: 24, themeModern: 32, themeClassicModern: 24} {
		th := testLook(t, theme, true, "")
		draw := func(status string) *image.RGBA {
			return framed(r, []game{{ID: "x", Name: "Hi", Icon: "x.png"}}, view{progress: -1, status: status}, &th)
		}
		want := draw(" ")
		th.line.centred(want, viewW/2, nameY+apart, "Hi", th.quiet, false)
		if !bytes.Equal(draw("Hi").Pix, want.Pix) {
			t.Errorf("theme %d: the second line isn't %d under the first", theme, apart)
		}
	}
}

func TestTheShelfGlidesAndAFingerDragsIt(t *testing.T) {
	r := newRig(t, nil)
	state := func() (pos float64, target, idx int) {
		r.get(func(h *hub) { pos, target, idx = h.pos, h.target, h.idx })
		return
	}
	r.send("k d 223")
	r.wait("the spring under way", func() bool { p, tg, _ := state(); return tg == 1 && p > 0 && p < 1 })
	r.wait("the spring settled", func() bool { p, tg, _ := state(); return p == float64(tg) })
	r.send("t d 200 100")
	r.send("t m 160 100")
	r.send("t m 80 100") // 120 px left: most of a console on
	r.wait("the shelf held by the finger", func() bool { p, _, _ := state(); return p > 1.7 && p < 1.9 })
	r.send("t u 80 100")
	r.wait("settled on the nearest", func() bool { p, tg, i := state(); return tg == 2 && i == 2 && p == 2 })
}

func TestTheBarReadsTheBatteryAndWifi(t *testing.T) {
	d := t.TempDir()
	powerDir, wirelessFile = d, filepath.Join(d, "wireless")
	defer func() { powerDir, wirelessFile = "/sys/class/power_supply/battery", "/proc/net/wireless" }()
	if s := readStatus(); s.battery != -1 || s.wifi {
		t.Fatalf("nothing to read: %+v", s)
	}
	os.WriteFile(filepath.Join(d, "capacity"), []byte("12\n"), 0644)
	os.WriteFile(filepath.Join(d, "status"), []byte("Charging\n"), 0644)
	os.WriteFile(wirelessFile, []byte("Inter-| sta-|   Quality        |   Discarded packets\n face | tus | link level noise |  nwid  crypt\n wlan0: 0000   54.  -56.  -256        0      0\n"), 0644)
	s := readStatus()
	if s.battery != 12 || !s.charging || !s.wifi {
		t.Fatalf("%+v", s)
	}
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	drawStatusBar(im, &testTheme, s, time.Date(2026, 11, 30, 2, 9, 0, 0, time.UTC), "Emu Hub")
	if c := at(im, viewW-barRight-battW+3, barFlat/2); c != rgb(0x34c759) { // charging: green, though low
		t.Fatalf("battery fill %v", c)
	}
}

func TestTheBarsMiddleAndTheBatterys(t *testing.T) {
	bar := func(config string, st status, minute int) *image.RGBA {
		th := newTheme(lookOf(t, config, "", noon), "")
		im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
		drawStatusBar(im, &th, st, time.Date(2026, 11, 30, 14, minute, 0, 0, time.UTC), "Emu Hub")
		return im
	}
	for _, theme := range []string{"0", "1", "2", "3"} { // a title, or the clock
		for title, clock := range map[string]bool{"": true, "TIMETITLE=0\n": false} {
			c := "[IPOD]\nTHEME=" + theme + "\n" + title
			if bytes.Equal(bar(c, status{battery: -1}, 9).Pix, bar(c, status{battery: -1}, 10).Pix) == clock {
				t.Errorf("%q: the clock shows: %v", c, !clock)
			}
		}
	}
	const x = viewW - barRightC - battClassic
	green, red, empty := rgb(0x92ce68), rgb(0xd9402e), rgb(0x85878d)
	for _, c := range []struct {
		st          status
		left, right color.RGBA
	}{
		{status{battery: 100}, green, green}, {status{battery: 50}, green, empty},
		{status{battery: 9}, red, empty}, {status{battery: 9, charging: true}, green, green},
	} {
		im := bar("[IPOD]\nTHEME=1\nLIGHT=1\n", c.st, 9)
		for y := 6; y < 17; y++ { // flat: every row the same
			if at(im, x+2, y) != c.left || at(im, x+24, y) != c.right {
				t.Errorf("%+v: row %d %v %v", c.st, y, at(im, x+2, y), at(im, x+24, y))
			}
		}
	}
}

func TestLongTextStaysInItsRoom(t *testing.T) {
	r := t.TempDir()
	long := strings.Repeat("Long name ", 20)
	gs := []game{{ID: "x", Name: long, Icon: "x.png"}}
	for theme := range accentRow {
		th := testLook(t, theme, true, "")
		im := framed(r, gs, view{progress: -1, status: long}, &th)
		for y := nameY; y < dotsY-4; y++ {
			for _, x := range []int{0, textEdge - 2, viewW - textEdge + 2, viewW - 1} {
				if got := at(im, x, y); got != th.page {
					t.Fatalf("theme %d: %d, %d %v", theme, x, y, got)
				}
			}
		}
		// over the page at half, and a pop-up's words in its box
		q := framed(r, gs, view{progress: -1, ask: long, rows: []string{long, long}, askSel: 1}, &th)
		for y := 120; y < 200; y++ {
			for _, x := range []int{20, (viewW-popW)/2 - 3, (viewW+popW)/2 + 3} {
				if got, p := at(q, x, y), th.page; got != (color.RGBA{p.R / 2, p.G / 2, p.B / 2, 255}) {
					t.Fatalf("theme %d: beside the pop-up %d, %d %v", theme, x, y, got)
				}
			}
			if got := at(q, (viewW+popW)/2-6, y); y > 150 && y < 170 && got != th.box && got != th.pick {
				t.Fatalf("theme %d: at the pop-up's edge, row %d %v", theme, y, got)
			}
		}
	}
}

func TestRoundBoxesAreRoundAndDrawingStaysOnTheScreen(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 40, 40))
	c := rgb(0x123456)
	rrect(im, 4, 4, 24, 24, 12, c) // a disc
	for p, want := range map[image.Point]color.RGBA{{4, 4}: {}, {27, 27}: {}, {6, 6}: {}, {16, 4}: c, {4, 16}: c, {27, 16}: c, {16, 27}: c, {9, 9}: c} {
		if got := at(im, p.X, p.Y); got != want {
			t.Errorf("%v: %v", p, got)
		}
	}
	fill(im, image.Rect(-9, -9, 2, 2), c)
	fill(im, image.Rect(38, 38, 99, 99), c)
	fill(im, image.Rect(50, 0, 60, 9), c)
	rrect(im, 30, -6, 20, 20, 5, c)
	if at(im, 1, 1) != c || at(im, 2, 2) == c || at(im, 39, 39) != c || at(im, 37, 39) == c {
		t.Error("a box past the edge")
	}
}
