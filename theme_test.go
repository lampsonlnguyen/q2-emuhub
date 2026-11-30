package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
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

func TestThemeReadsQ2PopupAndRefusesPartValues(t *testing.T) {
	c := parseTheme(classicValue())
	if !c.set || c.style != styleClassic || c.pick != rgb(0x2f6fd6) || c.head[0] != rgb(0xeeeeee) || c.band[1] != rgb(0x307fde) {
		t.Fatalf("%+v", c)
	}
	m := parseTheme("modern 1c1c1c 3a3a3a ffffff aaaaaa ff3b30 ffffff")
	if m.style != styleModern || m.pick != rgb(0xff3b30) || !m.set {
		t.Fatalf("%+v", m)
	}
	if parseTheme("minimal 000000 4a4a4a ffffff 8e8e93 ffffff ffffff more later").style != styleMinimal {
		t.Fatal("later fields refused")
	}
	for _, junk := range []string{"", "minimal", "sepia 000000 000000 000000 000000 000000 000000",
		"modern 000000 000000 000000 000000 000000", "modern 000000 000000 000000 000000 000000 00000g",
		"modern 000000 000000 000000 000000 000000 0000000", "classic 000000 000000 000000 000000 000000 000000",
		"modern 000000 000000 000000 000000 000000 FFFFFF"} {
		if p := parseTheme(junk); p.set {
			t.Errorf("%q taken", junk)
		}
	}
}

func at(im *image.RGBA, x, y int) color.RGBA { return im.RGBAAt(x, y) }

func TestTheScreenWearsTheTheme(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r)
	for _, v := range []string{classicValue(), "modern 1c1c1c 3a3a3a ffffff aaaaaa ff3b30 ffffff",
		"minimal 000000 4a4a4a ffffff 8e8e93 ffffff ffffff"} {
		th := parseTheme(v)
		im := frame(r, gs, view{idx: 1, progress: -1}, &th)
		if at(im, 2, 200) != th.box {
			t.Errorf("%s: background %v", v[:7], at(im, 2, 200))
		}
		if at(im, 2, barH) != th.frame {
			t.Errorf("%s: the bar's line %v", v[:7], at(im, 2, barH))
		}
		if th.style == styleClassic && at(im, 2, 3) != th.head[3] {
			t.Errorf("classic: the strip's row 3 %v", at(im, 2, 3))
		}
		// the selected entry's dot is the accent, the others the frame
		n := len(gs)
		if c := at(im, viewW/2-n*7+1*14+3, dotsY+3); c != th.pick {
			t.Errorf("%s: selected dot %v", v[:7], c)
		}
		if c := at(im, viewW/2-n*7+3*14+3, dotsY+3); c != th.frame {
			t.Errorf("%s: other dot %v", v[:7], c)
		}
		// the question: its chosen row as the theme marks it
		q := frame(r, gs, view{idx: 1, progress: -1, ask: "Install N64?", askSel: 1}, &th)
		h := popH(&th, 2)
		y, x := (viewH-h)/2, (viewW-popW)/2
		row := y + popTop(&th) + popRow
		switch th.style {
		case styleClassic:
			if c := at(q, x+popW-20, row+16); c != th.band[16] {
				t.Errorf("classic band %v", c)
			}
			if c := at(q, x+popW-20, y+3); c != th.head[3] {
				t.Errorf("classic strip %v", c)
			}
		case styleModern:
			if c := at(q, x+popW-14, row+16); c != th.pick {
				t.Errorf("modern bar %v", c)
			}
		case styleMinimal:
			if c := at(q, x+dotX+3, row+16); c != th.pick {
				t.Errorf("minimal dot %v", c)
			}
		}
		if askRowAt(&th, viewW/2, row+5) != 1 || askRowAt(&th, 5, row+5) != -1 {
			t.Errorf("%s: touch rows", v[:7])
		}
	}
}

func TestMinimalWritesCapitals(t *testing.T) {
	if string(shown("Pocket Boy", true)) != "POCKET BOY" || string(shown("Pocket Boy", false)) != "Pocket Boy" {
		t.Fatal("capitals")
	}
	if font20.width("ab", true) != font20.adv['A'-32]+font20.adv['B'-32]+capsTrack {
		t.Fatal("tracking")
	}
	all := []string{"Centre  Play", "Play/Pause  Updates", "Return  Exit"}
	if h := fitHints(all, false); strings.Count(h, "     ") != 2 {
		t.Fatalf("all three hints fit plain: %q", h)
	}
	if h := fitHints(all, true); font14.width(h, true) > viewW-16 || strings.Contains(h, "...") {
		t.Fatalf("minimal's hints cut: %q", h)
	}
	if w := font14.width(font14.fit(strings.Repeat("Long name ", 20), 200, false), false); w > 200 {
		t.Fatal("not fitted", w)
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
