package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

// lookOf: the look of a config.ini and a card theme ("" no file).
func lookOf(t *testing.T, config, card string, now time.Time) look {
	t.Helper()
	d := t.TempDir()
	for name, text := range map[string]string{"config.ini": config, "theme": card} {
		if text != "" {
			os.WriteFile(filepath.Join(d, name), []byte(text), 0644)
		}
	}
	return readLook(filepath.Join(d, "config.ini"), filepath.Join(d, "theme"), now)
}

func testLook(t *testing.T, theme int, light bool, popup string) theme {
	t.Helper()
	l := 0
	if light {
		l = 1
	}
	return newTheme(lookOf(t, fmt.Sprintf("[IPOD]\nTHEME=%d\nLIGHT=%d\n", theme, l), "", noon), popup)
}

func TestTheLookOfEachTheme(t *testing.T) {
	for _, c := range []struct {
		config                                   string
		page, ink, quiet, bar, accent, lit, rest uint32
	}{
		{"", 0x000000, 0xffffff, 0x8c8c8c, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e},
		{"[IPOD]\nLIGHT=1\n", 0xf4f4f4, 0x161616, 0x7b7b7b, 0xf4f4f4, 0xbbbbbb, 0x383838, 0xe9e9ec},
		{"[IPOD]\nMINIMAL_ACCENT=7\n", 0x000000, 0xffffff, 0x8c8c8c, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e}, // Ivory is Minimal's
		{"[IPOD]\nMINIMAL_ACCENT=9\n", 0x000000, 0xffffff, 0x8c8c8c, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e}, // Classic Blue isn't
		{"[IPOD]\nTHEME=1\nLIGHT=1\n", 0xffffff, 0x000000, 0x000000, 0xcecbce, 0x007dde, 0x207cde, 0xe9e9ec},
		{"[IPOD]\nTHEME=3\nLIGHT=1\nCLASSIC_LIGHT_ACCENT=0\n", 0xffffff, 0x000000, 0x000000, 0xcecbce, 0x424242, 0x272727, 0xe9e9ec}, // Graphite's band, either half
		{"[IPOD]\nTHEME=1\nCLASSIC_LIGHT_ACCENT=7\n", 0x000000, 0xffffff, 0x8a8a8a, 0x1c1c1c, 0x007dde, 0x207cde, 0x2c2c2e},          // Ivory isn't Classic's
		{"[IPOD]\nTHEME=1\nCLASSIC_LIGHT_ACCENT=0\n", 0x000000, 0xffffff, 0x8a8a8a, 0x1c1c1c, 0x424242, 0xd8d8d8, 0x2c2c2e},
		{"[IPOD]\nTHEME=3\nCLASSIC_LIGHT_ACCENT=10\nACCENT=1\n", 0x000000, 0xffffff, 0x8a8a8a, 0x1c1c1c, 0xffbbd9, 0xffb6de, 0x2c2c2e},
		{"[IPOD]\nTHEME=2\nACCENT=4\n", 0x000000, 0xffffff, 0xaaaaaa, 0x000000, 0x2a6ad8, 0x2a6ad8, 0x2c2c2e},
		{"[IPOD]\nTHEME=2\nACCENT=4\nLIGHT=1\n", 0xf4f4f4, 0x161616, 0x606060, 0xdedede, 0x2a6ad8, 0x2a6ad8, 0xe9e9ec},
		{"[IPOD]\nTHEME=2\nACCENT=9\n", 0x000000, 0xffffff, 0xaaaaaa, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e},
		// not as the firmware writes it: its defaults
		{"THEME=2\n[IPOD]\nTHEME=4\nMINIMAL_ACCENT=x\nLIGHT=3\n[Q2POD]\nTHEME=2\n", 0x000000, 0xffffff, 0x8c8c8c, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e},
		{"[IPOD]\r\n THEME = 2 \r\nACCENT=0004\r\nTHEME=1\r\n", 0x000000, 0xffffff, 0xaaaaaa, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e},
		{"[IPOD]\nTHEME=-1\nMINIMAL_ACCENT=\nLIGHT=+1\n[", 0x000000, 0xffffff, 0x8c8c8c, 0x000000, 0x424242, 0xd8d8d8, 0x2c2c2e},
	} {
		l := lookOf(t, c.config, "", noon)
		if l.page != rgb(c.page) || l.ink != rgb(c.ink) || l.quiet != rgb(c.quiet) || l.bar != rgb(c.bar) || l.accent != rgb(c.accent) || l.lit != rgb(c.lit) || l.rest != rgb(c.rest) {
			t.Errorf("%.80q: %+v", c.config, l)
		}
	}
	if l := lookOf(t, "[IPOD]\nTHEME=3\nCLASSIC_LIGHT_ACCENT=10\n", "", noon); l.on != rgb(0x171717) || !l.classic() {
		t.Errorf("Pink's ink %v", l.on)
	}
}

func TestLightModeByTheClock(t *testing.T) {
	for hour, want := range map[int]bool{0: false, 6: false, 7: true, 18: true, 19: false} {
		if l := lookOf(t, "[IPOD]\nLIGHT=2\n", "", time.Date(2026, 12, 3, hour, 59, 0, 0, time.UTC)); l.light != want {
			t.Errorf("%d:59 light %v", hour, l.light)
		}
	}
}

func TestTheCardTheme(t *testing.T) {
	const aubergine = "q2theme 1\nname Aubergine\naccent #c04a8a\ncolor bg #1e1226\nbattery inside\nend\n"
	for _, theme := range []string{"0", "2"} { // Minimal and Modern take it, in its own half
		l := lookOf(t, "[IPOD]\nLIGHT=1\nTHEME="+theme+"\n", aubergine, noon)
		if l.light || l.page != rgb(0x1e1226) || l.bar != rgb(0x1e1226) || l.accent != rgb(0xc04a8a) || l.lit != rgb(0xc04a8a) || l.ink != rgb(0xffffff) || l.rest != l.drawn(0x2c2c2c) || l.rest == rgb(0x2c2c2c) {
			t.Errorf("theme %s: %+v", theme, l)
		}
	}
	for _, theme := range []string{"1", "3"} { // Classic doesn't
		if l := lookOf(t, "[IPOD]\nTHEME="+theme+"\n", aubergine, noon); l.page != rgb(0) || l.accent != rgb(0x007dde) {
			t.Errorf("theme %s: %+v", theme, l)
		}
	}
	// a light page, made pale enough for its ink; a CRLF file after a byte order mark; the last line of two
	l := lookOf(t, "[IPOD]\nTHEME=2\n", "\xef\xbb\xbfq2theme 1\r\ncolor bg #112233\r\ncolor bg #C8C0A8\r\nend\r\n\r\n", noon)
	if !l.light || l.ink != rgb(0x161616) || l.bar != l.page || l.page != rgb(readable(0xc8c0a8, 0xffffff, 5830)) || luma(0xc8c0a8) < 125 {
		t.Errorf("light page: %+v", l)
	}
	// an accent too bright for white text is darkened; a grey one's lighter tone is silver
	if l := lookOf(t, "", "q2theme 1\naccent #ffffff\nend", noon); l.accent == rgb(0xffffff) || l.lit != rgb(0xd8d8d8) {
		t.Errorf("white accent: %+v", l)
	}
	plain := lookOf(t, "", "", noon)
	for _, junk := range []string{"q2theme 1\naccent #c04a8a\n", "q2theme 2\naccent #c04a8a\nend\n", "accent #c04a8a\nend\n",
		"q2theme 1\naccent #c04a8a\nend\nmore\n", "q2theme 1\naccent #c04a8a\x00\nend\n", "q2theme 1\naccent #c04a8\nend\n",
		"q2theme 1\naccent  #c04a8a\nend\n", "q2theme 1\naccent #c04a8ag\nend\n", "q2theme 1\naccent #+04a8a\nend\n",
		"\n", "q2theme 1", "end", "q2theme 1\naccent #c04a8a\n#" + strings.Repeat("x", 16384) + "\nend\n"} {
		if l := lookOf(t, "", junk, noon); l != plain {
			t.Errorf("%.80q taken", junk)
		}
	}
}

func TestTheClockAndTheTitleAsTheFirmwareHasThem(t *testing.T) {
	at := time.Date(2026, 11, 30, 14, 9, 0, 0, time.UTC)
	for config, want := range map[string]string{
		"": "14:09", "[SYSSET]\nTIME24H=0\n": "2:09 PM", "[IPOD]\nTIME24H=0\n": "14:09",
		"[SYSSET]\nTIME24H=0\n[IPOD]\nTHEME=3\n": "2:09", "[SYSSET]\nTIME24H=1\n[IPOD]\nTHEME=1\n": "14:09",
	} {
		l := lookOf(t, config, "", noon)
		if got := l.clockText(at); got != want {
			t.Errorf("%q: %q, want %q", config, got, want)
		}
	}
	if lookOf(t, "", "", noon).titled || !lookOf(t, "[IPOD]\nTIMETITLE=0\n", "", noon).titled {
		t.Error("Time in Title")
	}
}

func TestAZoneThatIsARuleIsReadAsOne(t *testing.T) {
	for tz, want := range map[string]int{"CST6": -6 * 3600, "<+0330>-3:30": 3*3600 + 1800, "<+12>-12": 12 * 3600, "<-12>12": -12 * 3600, "UTC0": 0} {
		z := zoneOf(tz)
		if z == nil {
			t.Errorf("%q not read", tz)
		} else if _, got := noon.In(z).Zone(); got != want {
			t.Errorf("%q: %d, want %d", tz, got, want)
		}
	}
	for _, tz := range []string{"", "UTC", "Asia/Kolkata", "EST5EDT", "EST5EDT,M3.2.0,M11.1.0", "<+12-12", "CST", "CST600", "Etc/GMT+5"} {
		if zoneOf(tz) != nil {
			t.Errorf("%q taken as a rule", tz)
		}
	}
}
