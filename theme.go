package main

// The theme the hub draws in: Q2 Pod's look (look.go) for its screen, and for
// its pop-ups the one the firmware hands a card game in Q2_POPUP (q2-pod
// docs/librespot.md, patch/games.c popup_env):
//
//	<style> <box> <frame> <title> <text> <pick> <pick_text>
//
// each colour RRGGBB as the screen shows it, Light Mode included. style is
// minimal (a dark box, rows in capitals, a dot beside the chosen one), modern
// (a rounded box, the chosen row on the accent's bar) or classic (a rounded
// panel: box its paper, frame its line; then 64 more colours, the title
// strip's 32 rows and the chosen row's band, a gradient each). Later fields
// after a space are ignored. Anything short of a whole value is no pop-up: the
// hub then makes the look's own, as popup_env would, Classic's flat. Emulators
// started from the hub inherit the variable as it is.

import (
	"image/color"
	"os"
	"strconv"
	"strings"
	"time"
)

const popRow = 32 // a pop-up's title strip and each of its rows

type style int

const (
	styleModern style = iota
	styleMinimal
	styleClassic
)

type popupLook struct {
	style                                   style
	box, frame, title, text, pick, pickText color.RGBA
	head, band                              [popRow]color.RGBA // classic's title strip and chosen row
}

type theme struct {
	look
	popupLook
	set bool // the pop-up is Q2_POPUP's
	// its faces: a name, a name's second line, the bar and small print, the bar's title
	big, line, small, bold *face
}

func readTheme() theme {
	return newTheme(readLook(q2Config, q2Card, time.Now()), os.Getenv("Q2_POPUP"))
}

func newTheme(l look, env string) theme {
	t := theme{look: l, big: sans20, line: sans17, small: sans17, bold: sans17}
	switch {
	case l.classic():
		t.big, t.line, t.small, t.bold = classic19, classic19, classic15, classic15
	case l.theme == themeModern:
		t.bold = bold18
	}
	if t.popupLook, t.set = parsePopup(env); !t.set {
		t.popupLook = l.popup()
	}
	return t
}

// popup: the look's own pop-up, as popup_env has it.
func (l *look) popup() popupLook {
	grey := func(v uint32) color.RGBA { return l.drawn(v * 0x010101) }
	switch l.theme {
	case themeMinimal:
		return popupLook{style: styleMinimal, box: l.page, frame: grey(0x4a), title: l.ink, text: grey(0x8c), pick: l.ink, pickText: l.ink}
	case themeModern:
		return popupLook{style: styleModern, box: grey(0x1c), frame: grey(0x3a), title: l.ink, text: grey(0xaa), pick: l.accent, pickText: l.on}
	}
	p := popupLook{style: styleClassic, box: l.page, frame: l.barLine(), title: l.ink, text: l.ink, pick: l.accent, pickText: l.on}
	for i := range p.head {
		p.head[i], p.band[i] = l.gloss(i, popRow), l.accent
	}
	return p
}

func hexColour(s string) (color.RGBA, bool) {
	if len(s) != 6 || strings.ToLower(s) != s {
		return color.RGBA{}, false
	}
	v, e := strconv.ParseUint(s, 16, 32)
	return rgb(uint32(v)), e == nil
}

func parsePopup(s string) (t popupLook, whole bool) {
	f := strings.Split(s, " ")
	switch f[0] {
	case "minimal":
		t.style = styleMinimal
	case "modern":
		t.style = styleModern
	case "classic":
		t.style = styleClassic
	default:
		return t, false
	}
	need := 7
	if t.style == styleClassic {
		need += 2 * popRow
	}
	if len(f) < need {
		return t, false
	}
	cs := []*color.RGBA{&t.box, &t.frame, &t.title, &t.text, &t.pick, &t.pickText}
	for i := 1; i < need; i++ {
		c, ok := hexColour(f[i])
		if !ok {
			return t, false
		}
		switch {
		case i <= 6:
			*cs[i-1] = c
		case i <= 6+popRow:
			t.head[i-7] = c
		default:
			t.band[i-7-popRow] = c
		}
	}
	return t, true
}

// caps: Minimal writes a pop-up's rows in capitals, a little apart.
func (t *theme) caps() bool { return t.style == styleMinimal }
