package main

// Q2 Pod's look, as it hands it to a card game in Q2_POPUP (q2-pod
// docs/librespot.md, patch/games.c popup_env):
//
//	<style> <box> <frame> <title> <text> <pick> <pick_text>
//
// each colour RRGGBB as the screen shows it, Light Mode included. style is
// minimal (a dark box, rows in capitals, a dot beside the chosen one), modern
// (a rounded box, the chosen row on the accent's bar) or classic (a rounded
// panel: box its paper, frame its line; then 64 more colours, the title
// strip's 32 rows and the chosen row's band, a gradient each). Later fields
// after a space are ignored. Anything short of a whole value is no theme: the
// hub then takes Modern's dark look, as firmware before the variable had.
// Emulators started from the hub inherit the variable as it is.

import (
	"image/color"
	"strconv"
	"strings"
)

const popRow = 32 // a pop-up's title strip and each of its rows

type style int

const (
	styleModern style = iota
	styleMinimal
	styleClassic
)

type theme struct {
	style                                   style
	set                                     bool // from Q2_POPUP, not the fallback
	box, frame, title, text, pick, pickText color.RGBA
	head, band                              [popRow]color.RGBA // classic's title strip and chosen row
}

// fallbackTheme: Modern's dark pop-up (popup_env's own colours, accent blue).
var fallbackTheme = theme{
	style: styleModern,
	box:   rgb(0x1c1c1c), frame: rgb(0x3a3a3a), title: rgb(0xffffff),
	text: rgb(0xaaaaaa), pick: rgb(0x0a84ff), pickText: rgb(0xffffff),
}

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255} }

func hexColour(s string) (color.RGBA, bool) {
	if len(s) != 6 || strings.ToLower(s) != s {
		return color.RGBA{}, false
	}
	v, e := strconv.ParseUint(s, 16, 32)
	return rgb(uint32(v)), e == nil
}

func parseTheme(s string) theme {
	f := strings.Split(s, " ")
	t := theme{set: true}
	switch {
	case len(f) == 0:
		return fallbackTheme
	case f[0] == "minimal":
		t.style = styleMinimal
	case f[0] == "modern":
		t.style = styleModern
	case f[0] == "classic":
		t.style = styleClassic
	default:
		return fallbackTheme
	}
	need := 7
	if t.style == styleClassic {
		need += 2 * popRow
	}
	if len(f) < need {
		return fallbackTheme
	}
	cs := []*color.RGBA{&t.box, &t.frame, &t.title, &t.text, &t.pick, &t.pickText}
	for i := 1; i < need; i++ {
		c, ok := hexColour(f[i])
		if !ok {
			return fallbackTheme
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
	return t
}

// caps: Minimal writes its rows in capitals, a little apart.
func (t *theme) caps() bool { return t.style == styleMinimal }
