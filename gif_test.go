package main

import (
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeGIF: an n-frame GIF, each frame a different colour on transparency.
func writeGIF(t *testing.T, path string, n, w, h int) {
	t.Helper()
	a := &gif.GIF{}
	for i := 0; i < n; i++ {
		p := make(color.Palette, 0, 256)
		p = append(p, color.RGBA{}, palette.Plan9[(i*37+20)%256])
		im := image.NewPaletted(image.Rect(0, 0, w, h), p)
		for y := h / 4; y < h*3/4; y++ {
			for x := w / 4; x < w*3/4; x++ {
				im.SetColorIndex(x, y, 1)
			}
		}
		a.Image = append(a.Image, im)
		a.Delay = append(a.Delay, 5) // 50 ms
		a.Disposal = append(a.Disposal, gif.DisposalBackground)
	}
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = gif.EncodeAll(f, a); e != nil {
		t.Fatal(e)
	}
}

func makeArt(root string, a *art) *art {
	for a.warm() {
	}
	return a
}

func TestAGIFBesideThePNGIsPlayed(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r) // n64's icon is n64.png
	writeGIF(t, filepath.Join(r, "q2-emuhub", "artwork", "n64.gif"), 3, 64, 48)
	arts = map[string]*art{}
	a := makeArt(r, artOf(r, gs[1]))
	if !a.animated() || len(a.frames) != 3 || a.loop != 150*time.Millisecond {
		t.Fatalf("animated %v frames %d loop %v", a.animated(), len(a.frames), a.loop)
	}
	if a.frameAt(10*time.Millisecond) == a.frameAt(60*time.Millisecond) || a.frameAt(10*time.Millisecond) != a.frameAt(160*time.Millisecond) {
		t.Fatal("frames don't follow their delays round the loop")
	}
	if d := a.nextFrameIn(70 * time.Millisecond); d != 30*time.Millisecond {
		t.Fatal("next frame in", d)
	}
	// the chosen console shows the frame; a neighbour the still
	v := view{idx: 1, progress: -1, animate: true, animT: 60 * time.Millisecond}
	if frame(r, gs, v, &fallbackTheme) == nil {
		t.Fatal("no frame")
	}
}

func TestWithoutAGIFThePNGIsUsed(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r)
	arts = map[string]*art{}
	a := makeArt(r, artOf(r, gs[5])) // Playdate: a PNG alone
	if a.gif != nil || a.animated() || a.src.Bounds().Dx() < 100 {
		t.Fatalf("the embedded PNG: %v", a.src.Bounds())
	}
}

func TestAGIFIconAndAStillOneAreTaken(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, "q2-emuhub", "artwork"), 0755)
	os.WriteFile(filepath.Join(r, "q2-emuhub", "sources.json"),
		[]byte(`[{"id":"mine","name":"Mine","source":"","icon":"mine.gif"}]`), 0644)
	gs, e := config(r)
	if e != nil {
		t.Fatal(e)
	}
	writeGIF(t, filepath.Join(r, "q2-emuhub", "artwork", "mine.gif"), 1, 40, 30)
	arts = map[string]*art{}
	a := makeArt(r, artOf(r, gs[0]))
	if a.gif != nil || a.src.Bounds().Dx() != 40 {
		t.Fatalf("a one-frame GIF is a still: %v %v", a.gif != nil, a.src.Bounds())
	}
}

func TestAGIFTooLongStaysOnItsFirstFrame(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r)
	writeGIF(t, filepath.Join(r, "q2-emuhub", "artwork", "n64.gif"), animMaxFrames+1, 32, 24)
	arts = map[string]*art{}
	a := makeArt(r, artOf(r, gs[1]))
	if a.animated() || !a.still || a.src == nil {
		t.Fatal("a GIF over the cap plays")
	}
}

func TestTheHubPlaysTheChosenGIFWhileResting(t *testing.T) {
	arts = map[string]*art{}
	r := newRig(t, func(root string) []game {
		gs, _ := config(root)
		writeGIF(t, filepath.Join(root, "q2-emuhub", "artwork", "boy.gif"), 4, 64, 48)
		return gs
	})
	frames := func() int { f, _ := r.scr.count(); return f }
	r.wait("the GIF made and playing", func() bool {
		var on bool
		r.get(func(h *hub) { on = h.animating(time.Now()) })
		return on
	})
	before := frames()
	time.Sleep(600 * time.Millisecond) // 50 ms frames: about a dozen
	if got := frames() - before; got < 6 {
		t.Fatalf("%d redraws in 600 ms of a 50 ms GIF", got)
	}
	r.send("k d 223") // on to N64, a PNG: the redraws stop once the shelf rests
	r.wait("the shelf at rest on a still", func() bool {
		var p float64
		var tg int
		r.get(func(h *hub) { p, tg = h.pos, h.target })
		return tg == 1 && p == float64(tg)
	})
	time.Sleep(100 * time.Millisecond)
	before = frames()
	time.Sleep(400 * time.Millisecond)
	if got := frames() - before; got > 1 {
		t.Fatalf("%d redraws resting on a still", got)
	}
}

func TestEveryBundledGIFPlaysAtItsOwnSizeOrSmaller(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r)
	arts = map[string]*art{}
	for _, g := range gs {
		if !strings.HasSuffix(g.Icon, ".gif") {
			continue
		}
		a := makeArt(r, artOf(r, g))
		if !a.animated() {
			t.Errorf("%s: still (frames %d of %d)", g.ID, len(a.frames), len(a.gif.Image))
			continue
		}
		b, f := a.src.Bounds(), a.frames[0].Bounds()
		if f.Dx() > max(b.Dx(), artW) || f.Dy() > max(b.Dy(), artH) || f.Dx() > artW || f.Dy() > artH {
			t.Errorf("%s: frames %v from %v", g.ID, f, b)
		}
		if b.Dx() <= artW && b.Dy() <= artH && f != b {
			t.Errorf("%s: a small GIF enlarged: %v from %v", g.ID, f, b)
		}
	}
}

func TestOnlyTheChosenConsoleKeepsItsFrames(t *testing.T) {
	arts = map[string]*art{}
	r := newRig(t, nil) // Pocket Boy first, its GIF bundled
	playing := func() (on bool) { r.get(func(h *hub) { on = h.animating(time.Now()) }); return }
	r.wait("Pocket Boy playing", playing)
	r.send("k d 223")
	r.wait("Pocket Boy's frames let go", func() bool {
		var n int
		r.get(func(h *hub) { n = len(artOf(h.root, h.gs[0]).frames) })
		return n == 0
	})
	r.wait("N64 playing", func() bool {
		var idx int
		r.get(func(h *hub) { idx = h.idx })
		return idx == 1 && playing()
	})
}

func TestTheSoundIsAskedForAsTheLaunchBegins(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "loud", "name=Loud\ngame=1\naudio=1\n")} })
	r.send("k u 218")
	// the request is there before the launch's animation is over
	r.wait("the sound asked for during the launch", func() bool {
		var launching bool
		r.get(func(h *hub) { launching = h.anim.kind == animLaunch })
		return launching && strings.TrimSpace(readState(hubFile("audio")).data) == "game"
	})
}

func TestTheAppsArtFolderIsReadAndTheCardsWins(t *testing.T) {
	r := t.TempDir()
	gs, _ := config(r)
	app := t.TempDir()
	defer func(a string) { appArt = a }(appArt)
	appArt = app
	arts = map[string]*art{}
	if a := artOf(r, gs[1]); a.src.Bounds().Dx() != 1 { // nothing anywhere: a blank, no crash
		t.Fatal("art from nowhere")
	}
	writeGIF(t, filepath.Join(app, "n64.gif"), 3, 80, 60) // changed in .emuhub/artwork
	arts = map[string]*art{}
	if a := makeArt(r, artOf(r, gs[1])); !a.animated() || a.src.Bounds().Dx() != 80 {
		t.Fatal("the app folder's GIF unused")
	}
	writeGIF(t, filepath.Join(r, "q2-emuhub", "artwork", "n64.gif"), 2, 50, 40) // the user's own
	arts = map[string]*art{}
	if a := makeArt(r, artOf(r, gs[1])); a.src.Bounds().Dx() != 50 {
		t.Fatal("the card's art doesn't win")
	}
}

// The panel shows black from the launch's end until the emulator draws: the
// shelf must not come back in between.
func TestTheScreenStaysBlackWhileTheEmulatorStarts(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "slow", "name=Slow\ngame=1\n")} })
	r.send("k u 218")
	r.wait("the emulator's socket", childUp(r, "slow"))
	r.scr.mu.Lock()
	last := r.scr.last
	r.scr.mu.Unlock()
	for y := 0; y < viewH; y += 7 {
		for x := 0; x < viewW; x += 7 {
			if c := last.RGBAAt(x, y); c.R|c.G|c.B != 0 {
				t.Fatalf("the panel shows more than black at (%d, %d): %v", x, y, c)
			}
		}
	}
}
