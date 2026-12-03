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
// panel: box its paper, frame its line). Later fields after a space are
// ignored, Classic's gradients among them: its title strip is the bar's colour
// and its chosen row the look's accent, each flat. Anything short of a whole value is no
// pop-up: the hub then makes the look's own, as popup_env would. Emulators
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
}

type theme struct {
	look
	popupLook
	// its faces: a name, a name's second line, the bar and a pop-up's title, the
	// bar's title, a pop-up's rows, a message
	big, line, small, bold, row, note *face
}

func readTheme() theme {
	return newTheme(readLook(q2Config, q2Card, time.Now()), os.Getenv("Q2_POPUP"))
}

func newTheme(l look, env string) theme {
	t := theme{look: l, big: sans20, line: sans17, small: sans17, bold: sans17, row: sans15, note: sans19}
	switch {
	case l.classic():
		t.big, t.line, t.small, t.bold, t.row, t.note = classic19, classic19, classic15, classic15, classic16, classic15
	case l.theme == themeModern:
		t.bold = bold18
	}
	var whole bool
	if t.popupLook, whole = parsePopup(env); !whole {
		t.popupLook = l.popup()
	}
	if t.classic() && t.style == styleClassic { // the pages' flat row, not the band's middle
		t.pick = l.accent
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
	return popupLook{style: styleClassic, box: l.page, frame: l.barLine, title: l.ink, text: l.ink, pick: l.accent, pickText: l.on}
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
	if len(f) < 7 {
		return t, false
	}
	for i, to := range []*color.RGBA{&t.box, &t.frame, &t.title, &t.text, &t.pick, &t.pickText} {
		c, ok := hexColour(f[i+1])
		if !ok {
			return t, false
		}
		*to = c
	}
	return t, true
}

// caps: Minimal writes a pop-up's rows in capitals, a little apart.
func (t *theme) caps() bool { return t.style == styleMinimal }
