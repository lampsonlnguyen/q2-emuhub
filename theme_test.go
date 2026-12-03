package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// classicValue: a whole classic Q2_POPUP, the strip a grey ramp and the band a blue one.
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
	if !ok || c.style != styleClassic || c.pick != rgb(0x2f6fd6) || c.head[0] != rgb(0xeeeeee) || c.band[1] != rgb(0x307fde) {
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
		"modern 000000 000000 000000 000000 000000 0000000", "classic 000000 000000 000000 000000 000000 000000",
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
		im := frame(r, gs, view{idx: 1, progress: -1}, &th)
		// the page, the plank and nothing else behind the consoles
		for _, p := range []struct {
			y    int
			want color.RGBA
		}{{60, th.page}, {plankTop - 1, th.page}, {plankTop, th.rest}, {plankBottom - 1, th.rest}, {plankBottom, th.page}, {viewH - 1, th.page}} {
			if got := at(im, 250, p.y); got != p.want {
				t.Errorf("%s: row %d %v, want %v", name, p.y, got, p.want)
			}
		}
		bar := th.bar
		if th.classic() {
			bar = th.gloss(3, barClassic-1)
			if got := at(im, 30, barClassic-1); got != th.barLine() {
				t.Errorf("%s: the bar's line %v", name, got)
			}
		}
		if got := at(im, 30, 3); got != bar {
			t.Errorf("%s: bar %v, want %v", name, got, bar)
		}
		// the page dots: the chosen one lit
		n := len(gs)
		if got := at(im, viewW/2-(n-1)*7+1*14, dotsY); got != th.lit {
			t.Errorf("%s: chosen dot %v", name, got)
		}
		if got := at(im, viewW/2-(n-1)*7+3*14, dotsY); got != th.unlit {
			t.Errorf("%s: other dot %v", name, got)
		}
		// the question: its chosen row as the pop-up marks it
		q := frame(r, gs, view{idx: 1, progress: -1, ask: "Install N64?", rows: []string{"Cancel", "Install"}, askSel: 1}, &th)
		h := popH(&th, 2)
		y, x := (viewH-h)/2, (viewW-popW)/2
		row := y + popTop(&th) + popRow
		switch th.style {
		case styleClassic:
			if got := at(q, x+popW-20, row+16); got != th.band[16] {
				t.Errorf("%s: band %v", name, got)
			}
			if got := at(q, x+popW-20, y+3); got != th.head[3] {
				t.Errorf("%s: strip %v", name, got)
			}
		case styleModern:
			if got := at(q, x+popW-14, row+16); got != th.pick {
				t.Errorf("%s: row %v", name, got)
			}
		case styleMinimal:
			if got := at(q, x+dotX+3, row+16); got != th.pick {
				t.Errorf("%s: dot %v", name, got)
			}
		}
		if rowAt(&th, 2, viewW/2, row+5) != 1 || rowAt(&th, 2, 5, row+5) != -1 {
			t.Errorf("%s: touch rows", name)
		}
		// a message: one flat box in the middle
		m := frame(r, gs, view{idx: 1, progress: -1, msg: "Removed"}, &th)
		if got := at(m, viewW/2, 140); got != th.drawn(0x2b2b2b) {
			t.Errorf("%s: toast %v", name, got)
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
	if !th.set || th.pick != rgb(0xff3b30) {
		t.Fatalf("%+v", th)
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
