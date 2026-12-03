package main

// Q2 Pod's look, read once as the hub opens and as the firmware reads it
// (patch/theme_engine.c, patch/card_theme.c): the theme, its accent, Light
// Mode, the clock's form and what the bar's middle shows, from its
// config.ini, and, under Minimal and Modern, the card theme. A missing file,
// or a key that is no number of its own, is the firmware's default.

import (
	"bufio"
	"image/color"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Where the firmware keeps them.
const (
	q2Config = "/mnt/data/config.ini"
	q2Card   = "/mnt/data/q2pod-theme"
)

// Q2 Pod's themes, as THEME stores them.
const (
	themeMinimal = iota
	themeClassic
	themeModern
	themeClassicModern
)

// look is what the hub's own screen is drawn in. Colours are as the screen
// shows them.
type look struct {
	theme            int
	light            bool
	page, ink, quiet color.RGBA // the page, its text, a caption's second line
	rest, lit        color.RGBA // a surface at rest; what is on
	dot, dots        color.RGBA // the chosen page's dot, and the others'
	bar, barLine     color.RGBA // the status bar, and Classic's line under it
	accent, on       color.RGBA // the chosen row's, and its text
	titled, clock24  bool       // the bar's middle names the page; the clock's form
}

// accents: the firmware's ACCENTS, each its row colour, its lighter tone and the
// middle of the band Classic paints its chosen row with.
var accents = [...][3]uint32{
	{0x424242, 0xd8d8d8, 0x424242}, // Graphite
	{0xe8123f, 0xff1448, 0xe81232}, // Crimson
	{0x13838d, 0x30929b, 0x137c8d}, // Tidal
	{0x8c732c, 0x9a8446, 0x8c792c}, // Champagne
	{0x2a6ad8, 0x447cdd, 0x2a60d8}, // Cobalt
	{0xc45400, 0xcb681e, 0xc45f00}, // Tangerine
	{0x903868, 0x9d4f7a, 0x903863}, // Plum
	{0x424242, 0xd8d8d8, 0x424242}, // Ivory
	{0x647f34, 0x778e4c, 0x607f34}, // Green
	{0x008ade, 0x207cde, 0x007dde}, // Classic Blue
	{0xffbbdd, 0xffb6de, 0xffbbd9}, // Pink
}

// accentRow: each theme's accent key, its default and the accents it offers
// (bit v, accent v). Classic Modern's are Classic's.
var accentRow = [...]struct {
	key     string
	def     int
	offered uint
}{
	themeMinimal:       {"IPOD MINIMAL_ACCENT", 0, 0x5ff},
	themeClassic:       {"IPOD CLASSIC_LIGHT_ACCENT", 9, 0x77f},
	themeModern:        {"IPOD ACCENT", 0, 0x57f},
	themeClassicModern: {"IPOD CLASSIC_LIGHT_ACCENT", 9, 0x77f},
}

func (l *look) classic() bool { return l.theme == themeClassic || l.theme == themeClassicModern }

func readLook(config, card string, now time.Time) look {
	s := readSettings(config)
	l := look{theme: s.num("IPOD THEME", 4, themeMinimal)}
	switch s.num("IPOD LIGHT", 3, 0) {
	case 1:
		l.light = true
	case 2: // by the clock
		l.light = now.Hour() >= 7 && now.Hour() < 19
	}
	l.titled = s.num("IPOD TIMETITLE", 2, 1) == 0
	l.clock24 = s.num("SYSSET TIME24H", 2, 1) == 1
	row := accentRow[l.theme]
	a := s.num(row.key, len(accents), row.def)
	if row.offered>>a&1 == 0 {
		a = row.def
	}
	tone, lit := accents[a][0], accents[a][1]

	var themed, paged uint32 // the card theme's accent and page
	if !l.classic() {
		themed, paged = readCardTheme(card)
	}
	if themed != 0 {
		tone = readable(themed&0xffffff, 0, 2900)
		if lit = mixRGB(tone, 0xffffff, 12, 100); neutral(lit) {
			lit = 0xd8d8d8
		}
	}
	paper := uint32(0)
	if paged != 0 { // its own half, whatever Light Mode says
		c := paged & 0xffffff
		if l.light = luma(c) >= 125; l.light {
			paper = readable(c, 0xffffff, 5830)
		} else {
			paper = readable(c, 0, 700)
		}
	}
	ink := uint32(0xffffff)
	switch {
	case !l.light:
	case l.classic():
		paper, ink = 0xffffff, 0
	default:
		ink = 0x161616
		if paged == 0 {
			paper = 0xf4f4f4
		}
	}
	l.page, l.ink = rgb(paper), rgb(ink)
	l.bar, l.accent, l.on = l.page, l.drawn(tone), rgb(0xffffff)
	if luma(tone) > 160 { // a pale accent: Pink
		l.on = rgb(0x171717)
	}
	l.dot, l.dots = l.drawn(0xeeeeee), l.drawn(0x555555) // Now Playing's page dots
	// a caption's second line is Cover Flow's artist; Classic's bar is one flat
	// colour, in the light the middle of the firmware's gloss
	switch l.theme {
	case themeMinimal:
		l.quiet = l.drawn(0x8c8c8c)
	case themeModern:
		l.quiet = l.drawn(0xaaaaaa)
		if l.light && paged == 0 {
			l.bar = rgb(0xdedede)
		}
	default:
		l.accent = rgb(accents[a][2])
		if l.bar, l.barLine, l.quiet = rgb(0x1c1c1c), rgb(0x333333), rgb(0x8a8a8a); l.light {
			l.bar, l.barLine, l.quiet = rgb(0xcecbce), rgb(0x5a595a), l.ink
		}
	}
	switch {
	case paged != 0:
		l.rest = l.drawn(0x2c2c2c)
	case l.light:
		l.rest = rgb(0xe9e9ec)
	default:
		l.rest = rgb(0x2c2c2e)
	}
	// what is on: the chosen row's colour, or where that is a grey, and over
	// Classic's pages, its lighter tone
	if l.lit = l.accent; l.classic() || neutral(tone) {
		l.lit = l.drawn(lit)
	}
	return l
}

// zoneRule: a TZ that is a rule of one offset, west of Greenwich: "CST6",
// "<+0330>-3:30".
var zoneRule = regexp.MustCompile(`^(?:[A-Za-z]{3,}|<[A-Za-z0-9+-]+>)([+-]?)(\d{1,2})(?::(\d\d))?$`)

// zoneOf: the zone of such a TZ, else nil. Q2 Pod sets one where the Q2's zone
// files are out of date (Mexico City, Tehran, Fiji, Baker Island); Go knows the
// files' names alone.
func zoneOf(tz string) *time.Location {
	m := zoneRule.FindStringSubmatch(tz)
	if m == nil {
		return nil
	}
	hours, _ := strconv.Atoi(m[2])
	minutes, _ := strconv.Atoi(m[3])
	west := (hours*60 + minutes) * 60
	if m[1] == "-" {
		west = -west
	}
	return time.FixedZone(tz, -west)
}

// drawn: c as Light Mode, or a card theme's page, has it: a grey from the
// page (black) to its ink (white); a hue as it is.
func (l *look) drawn(c uint32) color.RGBA {
	if !neutral(c) {
		return rgb(c)
	}
	k := rgb(c)
	f := func(v, paper, ink uint8) uint8 { return uint8(int(paper) + int(v)*(int(ink)-int(paper))/255) }
	return color.RGBA{f(k.R, l.page.R, l.ink.R), f(k.G, l.page.G, l.ink.G), f(k.B, l.page.B, l.ink.B), 255}
}

// settings: config.ini's values by "SECTION KEY", the first of each.
type settings map[string]string

func readSettings(path string) settings {
	s := settings{}
	f, err := os.Open(path)
	if err != nil {
		return s
	}
	defer f.Close()
	section := ""
	for scan := bufio.NewScanner(f); scan.Scan(); {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = section + " " + strings.TrimSpace(key)
		if _, had := s[key]; ok && !had {
			s[key] = strings.TrimSpace(value)
		}
	}
	return s
}

// num: the value of key when it is a number below n, in three digits at most
// (the firmware's config_value); else def.
func (s settings) num(key string, n, def int) int {
	v, err := strconv.ParseUint(s[key], 10, 16)
	if err != nil || len(s[key]) > 3 || int(v) >= n {
		return def
	}
	return int(v)
}

// readCardTheme: a card theme's accent and page colour, each 1<<24 | its
// RRGGBB, 0 for none. A file that isn't whole (its first line, its last) has
// neither; of a line given twice the last counts.
func readCardTheme(path string) (accent, page uint32) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 16384 {
		return 0, 0
	}
	text := strings.TrimRight(strings.TrimPrefix(string(b), "\xef\xbb\xbf"), "\r\n")
	lines := strings.Split(text, "\n")
	if strings.TrimSuffix(lines[0], "\r") != "q2theme 1" || lines[len(lines)-1] != "end" || strings.Contains(text, "\x00") {
		return 0, 0
	}
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		for verb, to := range map[string]*uint32{"accent #": &accent, "color bg #": &page} {
			hex, ok := strings.CutPrefix(line, verb)
			if v, err := strconv.ParseUint(hex, 16, 24); ok && err == nil && len(hex) == 6 {
				*to = 1<<24 | uint32(v)
			}
		}
	}
	return accent, page
}

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255} }

func luma(c uint32) uint32 { return ((c>>16)*299 + (c>>8&255)*587 + (c&255)*114) / 1000 }

// neutral: a grey, its channels within 16 of each other.
func neutral(c uint32) bool {
	k := rgb(c)
	return max(k.R, k.G, k.B)-min(k.R, k.G, k.B) <= 16
}

// mixRGB: a and b, j/n of the way to b, a channel at a time.
func mixRGB(a, b uint32, j, n uint32) uint32 {
	c := uint32(0)
	for s := 0; s < 24; s += 8 {
		c |= ((a>>s&255)*(n-j) + (b>>s&255)*j) / n << s
	}
	return c
}

// readable: c a sixteenth at a time towards to, black or white, until its
// luminance (the firmware's, in 1/10000) is at most limit, or at least it.
func readable(c, to, limit uint32) uint32 {
	for {
		lum := uint32(0)
		for s, w := range [3]uint32{722, 7152, 2126} {
			v := c >> (8 * s) & 255
			lum += w * (v * v * (1020 + v) / 1275)
		}
		if to == 0 && lum <= limit*255*255 || to != 0 && lum >= limit*255*255 {
			return c
		}
		c = mixRGB(c, to, 1, 16)
	}
}
