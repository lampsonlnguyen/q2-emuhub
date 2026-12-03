// Emu Hub: a Q2 Pod card game that lists the emulator card games in a carousel,
// installs missing ones from their GitHub releases and runs them in its place.
//
// The firmware treats the hub as one card game (game=1, gameview=1, audio=2):
// it draws on /dev/fb0 and gets its input on /tmp/q2-emuhub.input.sock. While an
// emulator runs, the hub hosts it as the firmware would (host.go).
package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed assets/font/*.bin sources.json
var assets embed.FS

const hubID = "emuhub"

// Paths the firmware fixes; tests point them elsewhere.
var (
	// appArt: the console art shipped as files in the app's folder
	// (.emuhub/artwork/), beside the binary; main sets it. Tests read the
	// repository's own.
	appArt   = "assets/sprites"
	tmpDir   = "/tmp"
	capsFile = "/tmp/q2-addon.caps"
	seenFile = "/tmp/q2-addon.seen"
)

type game struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Repo string `json:"source"`
	Icon string `json:"icon"`

	Tag, Asset, SHA256 string `json:"-"`
}

var (
	idRE     = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,14}$") // the firmware's id: 1 to 15 of a-z0-9-
	repoRE   = regexp.MustCompile("^[A-Za-z0-9-]+/[A-Za-z0-9][A-Za-z0-9_.-]*$")
	partRE   = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
	digestRE = regexp.MustCompile("^[a-f0-9]{64}$")
)

// config reads <root>/q2-emuhub/sources.json, writing the defaults there first.
func config(root string) ([]game, error) {
	dir := filepath.Join(root, "q2-emuhub")
	if e := os.MkdirAll(filepath.Join(dir, "artwork"), 0755); e != nil {
		return nil, e
	}
	defaults, _ := assets.ReadFile("sources.json")
	p := filepath.Join(dir, "sources.json")
	f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e == nil {
		_, e = f.Write(defaults)
		f.Close()
		if e != nil {
			return nil, e
		}
	} else if !os.IsExist(e) {
		return nil, e
	}
	f, e = os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil || len(b) > 65536 {
		return nil, fmt.Errorf("invalid source file")
	}
	var gs []game
	if e = json.Unmarshal(b, &gs); e != nil {
		return nil, e
	}
	if len(gs) == 0 || len(gs) > 32 {
		return nil, fmt.Errorf("invalid entry count")
	}
	// A source the card's copy leaves blank that the defaults now have (one
	// published since the copy was written) is taken from the defaults.
	var def []game
	json.Unmarshal(defaults, &def)
	hasPSX := false
	for _, g := range gs {
		if g.ID == "psxemu" {
			hasPSX = true
		}
	}
	for i := range gs {
		if !hasPSX && gs[i].ID == "ps1" && gs[i].Repo == "" {
			gs[i].ID = "psxemu"
			hasPSX = true
		}
		for _, d := range def {
			if gs[i].Repo == "" && d.ID == gs[i].ID {
				gs[i].Repo = d.Repo
			}
		}
	}
	// Add Playdate to existing configurations without replacing custom entries.
	for _, d := range def {
		if d.ID != "playdate" {
			continue
		}
		found := false
		for _, g := range gs {
			if g.ID == d.ID {
				found = true
			}
		}
		if !found && len(gs) < 32 {
			gs = append(gs, d)
		}
	}
	seen := map[string]bool{}
	for _, g := range gs {
		if !idRE.MatchString(g.ID) || g.ID == hubID || seen[g.ID] || len(g.Name) == 0 || len(g.Name) > 80 ||
			g.Repo != "" && !repoRE.MatchString(g.Repo) || !partRE.MatchString(g.Icon) || !strings.HasSuffix(g.Icon, ".png") && !strings.HasSuffix(g.Icon, ".gif") {
			return nil, fmt.Errorf("invalid source %q", g.ID)
		}
		seen[g.ID] = true
	}
	return gs, nil
}

func installed(root string, g game) bool {
	dir := gameDir(root, g)
	for _, path := range []string{gameManifest(dir), filepath.Join(dir, "q2-"+g.ID)} {
		s, e := os.Stat(path)
		if e != nil || !s.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// hasCap: the firmware's card-app features are words in /tmp/q2-addon.caps.
func hasCap(word string) bool {
	b, e := os.ReadFile(capsFile)
	if e != nil {
		return false
	}
	for _, w := range strings.Fields(string(b)) {
		if w == word {
			return true
		}
	}
	return false
}

func main() {
	log.SetFlags(log.Ltime)
	log.SetPrefix("q2-emuhub: ")
	if exe, e := os.Executable(); e == nil {
		appArt = filepath.Join(filepath.Dir(exe), "artwork")
	}
	if zone := zoneOf(os.Getenv("TZ")); zone != nil {
		time.Local = zone
	}
	root := os.Getenv("Q2_CARD")
	if root == "" {
		root = "/mnt/mmc"
	}
	gs, e := config(root)
	if e != nil {
		log.Fatal(e)
	}
	scr, e := openFramebuffer("/dev/fb0")
	if e != nil {
		log.Fatal(e)
	}
	defer scr.close()
	in, e := listenInput(filepath.Join(tmpDir, "q2-"+hubID+".input.sock"))
	if e != nil {
		scr.close()
		log.Fatal(e)
	}
	defer in.close()
	if e = newHub(root, gs, scr, in).run(); e != nil {
		in.close()
		scr.close()
		log.Fatal(e)
	}
}
