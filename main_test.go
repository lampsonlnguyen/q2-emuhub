package main

import (
	"fmt"
	"image"
	"image/color"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The test binary doubles as a hosted emulator (fakeChild) when the hub runs it.
func TestMain(m *testing.M) {
	if os.Getenv("EMUHUB_FAKE_CHILD") != "" {
		os.Exit(fakeChild(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestConfig(t *testing.T) {
	r := t.TempDir()
	g, e := config(r)
	if e != nil || len(g) != 6 || g[5].ID != "playdate" {
		t.Fatal(g, e)
	}
	p := filepath.Join(r, "q2-emuhub", "sources.json")
	os.WriteFile(p, []byte("[]"), 0644)
	if _, e = config(r); e == nil {
		t.Fatal("accepted empty config")
	}
}

func TestConfigFillsASourcePublishedSince(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, "q2-emuhub"), 0755)
	os.WriteFile(filepath.Join(r, "q2-emuhub", "sources.json"),
		[]byte(`[{"id":"atari2600","name":"Atari 2600","source":"","icon":"atari2600.png"},{"id":"mine","name":"Mine","source":"","icon":"x.png"}]`), 0644)
	g, e := config(r)
	if e != nil || g[0].Repo != "lampsonlnguyen/q2-atari2600" || g[1].Repo != "" {
		t.Fatal(g, e)
	}
}

func TestSelection(t *testing.T) {
	r := t.TempDir()
	g, e := config(r)
	if e != nil {
		t.Fatal(e)
	}
	saveSelection(r, g[4].ID)
	if loadSelection(r, g) != 4 {
		t.Fatal("selection not restored")
	}
}

func TestVersionRecord(t *testing.T) {
	r := t.TempDir()
	g, e := config(r)
	if e != nil {
		t.Fatal(e)
	}
	g[0].Tag = "v1"
	if e = recordVersion(r, g[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(versionPath(r, g[0])); e != nil {
		t.Fatal(e)
	}
}

func TestParseEvent(t *testing.T) {
	for _, c := range []struct {
		in   string
		ok   bool
		want event
	}{
		{"k d 218", true, event{kind: 'k', act: 'd', code: 218}},
		{"k u 170", true, event{kind: 'k', act: 'u', code: 170}},
		{"t m 120 33", true, event{kind: 't', act: 'm', x: 120, y: 33}},
		{"w -57", true, event{kind: 'w', code: -57}},
		{"v 41 h41", true, event{kind: 'v'}},
		{"k x 1", false, event{}},
		{"t d 1", false, event{}},
		{"w", false, event{}},
		{"", false, event{}},
	} {
		ev, ok := parseEvent([]byte(c.in))
		if ok != c.ok {
			t.Errorf("%q: ok %v", c.in, ok)
			continue
		}
		if ok && (ev.kind != c.want.kind || ev.act != c.want.act || ev.code != c.want.code || ev.x != c.want.x || ev.y != c.want.y || string(ev.raw) != c.in) {
			t.Errorf("%q: %+v", c.in, ev)
		}
	}
}

func TestManifest(t *testing.T) {
	p := filepath.Join(t.TempDir(), "q2app")
	os.WriteFile(p, []byte("name=PICO-8\r\ngame=1\r\naudio=2\r\ngameview=1\r\nroot=1\r\n"), 0644)
	m, e := readManifest(p)
	if e != nil || m != (manifest{name: "PICO-8", game: true, audio: 2, gameview: true, root: true}) {
		t.Fatal(m, e)
	}
}

// The view is landscape, turned into the portrait panel: view (x, y) is panel (319-y, x).
func TestPresentTurnsTheViewIntoThePanel(t *testing.T) {
	fb := &framebuffer{mem: make([]byte, panelW*4*panelH), stride: panelW * 4, bpp: 32, rows: panelH}
	fb.shift = [4]uint{16, 8, 0, 24}
	fb.width = [4]uint{8, 8, 8, 0}
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	im.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	im.SetRGBA(374, 319, color.RGBA{0, 255, 0, 255})
	im.SetRGBA(10, 20, color.RGBA{0, 0, 255, 255})
	if e := fb.present(im); e != nil {
		t.Fatal(e)
	}
	px := func(x, y int) uint32 {
		o := y*fb.stride + x*4
		return uint32(fb.mem[o]) | uint32(fb.mem[o+1])<<8 | uint32(fb.mem[o+2])<<16
	}
	if px(319, 0) != 0xff0000 || px(0, 374) != 0x00ff00 || px(299, 10) != 0x0000ff {
		t.Fatalf("%06x %06x %06x", px(319, 0), px(0, 374), px(299, 10))
	}
}

// framed: v drawn over a screen of another colour, as the hub draws over its last.
func framed(root string, gs []game, v view, t *theme) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, viewW, viewH))
	fill(im, im.Rect, rgb(0xff00ff))
	frame(im, root, gs, v, t)
	return im
}

func TestTheScreenOpensFromALine(t *testing.T) {
	r := t.TempDir()
	g, _ := config(r)
	im := framed(r, g, view{idx: 2, pos: 1.4, moving: true, msg: "Downloading 42%", progress: 42, crt: 0.3}, &testTheme)
	if c := im.RGBAAt(viewW/2, 10); c != rgb(0) {
		t.Error("over the picture", c)
	}
	if c := im.RGBAAt(viewW/2, viewH/2); c == rgb(0) {
		t.Error("the picture", c)
	}
}

func TestMirrorCopiesWhicheverSideChanged(t *testing.T) {
	d := t.TempDir()
	m := &mirror{game: filepath.Join(d, "g"), hub: filepath.Join(d, "h")}
	os.WriteFile(m.game, []byte("now"), 0644)
	m.step()
	if b, _ := os.ReadFile(m.hub); string(b) != "now" {
		t.Fatal("game's request not passed on:", string(b))
	}
	os.WriteFile(m.hub, []byte("open"), 0644)
	m.step()
	if b, _ := os.ReadFile(m.game); string(b) != "open" {
		t.Fatal("firmware's answer not passed back:", string(b))
	}
	os.Remove(m.hub)
	m.step()
	if _, e := os.Stat(m.game); e == nil {
		t.Fatal("removal not passed back")
	}
}

// --- the hub's loop, with a fake panel and the real socket ---

type fakeScreen struct {
	mu                sync.Mutex
	frames, refreshes int
	last              *image.RGBA // the frame on the panel
}

func (f *fakeScreen) present(im *image.RGBA) error {
	f.mu.Lock()
	f.frames++
	f.last = image.NewRGBA(im.Rect) // the hub draws on im again
	copy(f.last.Pix, im.Pix)
	f.mu.Unlock()
	return nil
}
func (f *fakeScreen) refresh() error { f.mu.Lock(); f.refreshes++; f.mu.Unlock(); return nil }
func (f *fakeScreen) close()         {}
func (f *fakeScreen) count() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.frames, f.refreshes
}

type rig struct {
	t    *testing.T
	root string
	h    *hub
	scr  *fakeScreen
	done chan error
	tx   *net.UnixConn
	sock string
}

// newRig starts a hub; games, if given, makes its entries once the card is there.
func newRig(t *testing.T, games func(root string) []game) *rig {
	d, e := os.MkdirTemp("", "eh") // short: a socket path fits 108 bytes
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	tmpDir, capsFile, seenFile = d, filepath.Join(d, "q2-addon.caps"), filepath.Join(d, "q2-addon.seen")
	autoCheck = false // no GitHub from the tests
	os.WriteFile(capsFile, []byte("game audio2 gameview volume dim seen\n"), 0644)
	root := filepath.Join(d, "card")
	os.MkdirAll(filepath.Join(root, "q2-emuhub"), 0755)
	var gs []game
	if games != nil {
		gs = games(root)
	} else {
		gs, _ = config(root)
	}
	sock := filepath.Join(d, "q2-emuhub.input.sock")
	in, e := listenInput(sock)
	if e != nil {
		t.Fatal(e)
	}
	tx, e := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: sock, Net: "unixgram"})
	if e != nil {
		t.Fatal(e)
	}
	r := &rig{t: t, root: root, scr: &fakeScreen{}, done: make(chan error, 1), tx: tx, sock: sock}
	r.h = newHub(root, gs, r.scr, in)
	go func() { r.done <- r.h.run(); in.close() }()
	t.Cleanup(func() {
		r.h.sig <- os.Interrupt
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
		}
	})
	return r
}

// get runs f inside the hub's loop, where its state may be read.
func (r *rig) get(f func(h *hub)) {
	done := make(chan struct{})
	r.h.probe <- func() { f(r.h); close(done) }
	<-done
}

func (r *rig) send(s string) {
	if _, e := r.tx.Write([]byte(s)); e != nil {
		r.t.Fatal(e)
	}
}

func (r *rig) wait(what string, ok func() bool) {
	r.t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	r.t.Fatal("timed out waiting for " + what)
}

func (r *rig) ended() (error, bool) {
	select {
	case e := <-r.done:
		r.done <- e
		return e, true
	default:
		return nil, false
	}
}

// The bug seen in the emulator: input that ends must end the hub, not hang it.
func TestADeadInputSocketEndsTheHubWithAnError(t *testing.T) {
	r := newRig(t, nil)
	r.wait("first frame", func() bool { f, _ := r.scr.count(); return f > 0 })
	r.h.in.conn.Close() // the reader fails, as an EOF or error would
	r.wait("hub end", func() bool { _, ok := r.ended(); return ok })
	if e, _ := r.ended(); e == nil {
		t.Fatal("ended without an error")
	}
}

func TestKeysWheelAndTouchMoveTheCarousel(t *testing.T) {
	r := newRig(t, nil)
	idx := func() (i int) { r.get(func(h *hub) { i = h.idx }); return }
	frames := func() int { f, _ := r.scr.count(); return f }
	step := func(msg string, want int) {
		t.Helper()
		before := frames()
		r.send(msg)
		r.wait(msg, func() bool { return frames() > before })
		time.Sleep(60 * time.Millisecond)
		if idx() != want {
			t.Fatalf("after %q: %d, want %d", msg, idx(), want)
		}
	}
	step("k d 223", 1)
	step("k d 222", 0)
	step("k d 222", 5) // wraps
	step("w -28", 0)   // clockwise: next
	step("w 28", 5)    // anticlockwise: back
	r.send("t d 300 100")
	step("t u 200 100", 0) // swiped left: next
	r.send("k u 170")
	r.wait("Return to end the hub", func() bool { e, ok := r.ended(); return ok && e == nil })
	if b, _ := os.ReadFile(filepath.Join(r.root, "q2-emuhub", "selected")); string(b) != "boy" {
		t.Fatalf("selection saved as %q", b)
	}
}

func TestInstallAsksFirstAndReturnCancels(t *testing.T) {
	r := newRig(t, func(string) []game {
		return []game{{ID: "ps1", Name: "PlayStation 1", Icon: "ps1.png"}, {ID: "n64", Name: "N64", Repo: "lampsonlnguyen/q2-n64", Icon: "n64.png"}}
	})
	asking := func() (c bool) { r.get(func(h *hub) { c = h.sheet != nil }); return }
	r.send("k d 223")
	r.send("k u 218")
	r.wait("the question", asking)
	if title, rows, sel := r.sheet(); title != "Install N64?" || strings.Join(rows, ",") != "Cancel,Install" || sel != 1 {
		t.Fatalf("%q %v sel %d", title, rows, sel)
	}
	r.send("k u 170")
	r.wait("the question withdrawn", func() bool { return !asking() })
	if _, ok := r.ended(); ok {
		t.Fatal("Return ended the hub instead of the question")
	}
}

// --- a hosted emulator ---

// fakeChild is the hosted game: it binds its socket, writes what it got as
// arguments and a .dim request, ends on Centre, and records its input.
func fakeChild(args []string) int {
	id, dir := os.Getenv("FAKE_ID"), os.Getenv("FAKE_TMP")
	// what it got and its .dim first: the tests read them once its socket is there
	os.WriteFile(filepath.Join(dir, id+".args"), []byte(strings.Join(args, ",")), 0644)
	os.WriteFile(filepath.Join(dir, "q2-"+id+".dim"), nil, 0644)
	sock := filepath.Join(dir, "q2-"+id+".input.sock")
	os.Remove(sock)
	c, e := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sock, Net: "unixgram"})
	if e != nil {
		return 9
	}
	log, _ := os.Create(filepath.Join(dir, id+".got"))
	buf := make([]byte, 64)
	for {
		n, e := c.Read(buf)
		if e != nil {
			return 8
		}
		log.Write(append(buf[:n:n], '\n'))
		log.Sync()
		if string(buf[:n]) == "k d 218" {
			return 0
		}
		if string(buf[:n]) == "k d 171" {
			return 3
		}
	}
}

func installFake(root, id, q2app string) game {
	exe, _ := os.Executable()
	dir := filepath.Join(root, "."+id)
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, "q2app"), []byte(q2app), 0644)
	script := "#!/bin/sh\nEMUHUB_FAKE_CHILD=1 FAKE_ID=" + id + " FAKE_TMP=" + tmpDir + " exec " + exe + " \"$@\"\n"
	os.WriteFile(filepath.Join(dir, "q2-"+id), []byte(script), 0755)
	return game{ID: id, Name: id, Icon: id + ".png"}
}

// fakeFirmware answers the hub's sound requests as the firmware's game_sound does.
func fakeFirmware(t *testing.T, stop chan struct{}) {
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			p := hubFile("audio")
			switch s := strings.TrimSpace(readState(p).data); s {
			case "game":
				writeState(p, fileState{true, "plug:bluealsa 40\n"})
			case "music":
				os.Remove(p)
			}
		}
	}()
}

func childUp(r *rig, id string) func() bool {
	return func() bool { _, e := os.Stat(gameFile(id, "input.sock")); return e == nil }
}

func TestAHostedAudio1GameGetsTheSoundInputAndFilesThenTheCarouselComesBack(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "fake", "name=Fake\ngame=1\naudio=1\n")} })
	stop := make(chan struct{})
	defer close(stop)
	fakeFirmware(t, stop)

	r.send("k d 218")
	r.send("k u 218") // chosen on release
	r.wait("the game's socket", childUp(r, "fake"))
	if b, _ := os.ReadFile(filepath.Join(tmpDir, "fake.args")); string(b) != "plug:bluealsa,40" {
		t.Fatalf("arguments %q, want the firmware's sound answer", b)
	}
	r.wait("the game's .dim at the hub's", func() bool { _, e := os.Stat(hubFile("dim")); return e == nil })
	r.send("w -12")
	r.send("k d 218") // the game ends on it
	r.wait("the game's end", func() bool { _, n := r.scr.count(); return n > 0 })
	got, _ := os.ReadFile(filepath.Join(tmpDir, "fake.got"))
	if !strings.Contains(string(got), "w -12\n") {
		t.Fatalf("input not passed on: %q", got)
	}
	r.wait("the sound given back", func() bool { _, e := os.Stat(hubFile("audio")); return e != nil })
	if _, e := os.Stat(hubFile("dim")); e == nil {
		t.Fatal("the hub's .dim outlived the game")
	}
	// Centre's release after the game's end is eaten: no second start.
	r.send("k u 218")
	time.Sleep(200 * time.Millisecond)
	var running bool
	r.get(func(h *hub) { running = h.child != nil })
	if running {
		t.Fatal("the release that ended the game started it again")
	}
}

func TestReturnHeldEndsAGameWithoutGameview(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "plain", "name=Plain\ngame=1\n")} })
	r.send("k u 218")
	r.wait("the game's socket", childUp(r, "plain"))
	r.send("k d 170")
	r.wait("the game TERMed and the carousel back", func() bool { _, n := r.scr.count(); return n > 0 })
	var msg string
	r.get(func(h *hub) { msg = h.msg })
	if msg != "" {
		t.Fatalf("a hold's end said %q", msg)
	}
}

func TestAGameviewGameKeepsReturnAndAFailedExitIsTold(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "view", "name=View\ngame=1\ngameview=1\n")} })
	r.send("k u 218")
	r.wait("the game's socket", childUp(r, "view"))
	r.send("k d 170")
	time.Sleep(holdQuit + 300*time.Millisecond)
	if _, n := r.scr.count(); n != 0 {
		t.Fatal("Return's hold ended a gameview game")
	}
	r.send("k d 171") // exits 3
	r.wait("the carousel back", func() bool { _, n := r.scr.count(); return n > 0 })
	r.wait("the exit told once the screen is open", func() bool {
		var msg string
		r.get(func(h *hub) { msg = h.msg })
		return strings.Contains(msg, "error 3")
	})
}

func TestTermToTheHubEndsTheGameFirst(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "term", "name=Term\ngame=1\ngameview=1\n")} })
	r.send("k u 218")
	r.wait("the game's socket", childUp(r, "term"))
	var pid int
	r.get(func(h *hub) { pid = h.child.cmd.Process.Pid })
	r.h.sig <- os.Interrupt
	r.wait("the hub's end", func() bool { _, ok := r.ended(); return ok })
	if e := syscall.Kill(pid, 0); e == nil {
		t.Fatal("the game outlived the hub")
	}
}

func TestPSXMigration(t *testing.T) {
	r := t.TempDir()
	os.MkdirAll(filepath.Join(r, "q2-emuhub"), 0755)
	os.WriteFile(filepath.Join(r, "q2-emuhub", "sources.json"), []byte(`[{"id":"ps1","name":"PlayStation 1","source":"","icon":"ps1.png"}]`), 0644)
	g, e := config(r)
	if e != nil || g[0].ID != "psxemu" || g[0].Repo != "Carbon-66/Q2-PSXEmu" || g[0].Icon != "ps1.png" {
		t.Fatal(g, e)
	}
}

func TestWheelMatchesFirmwareSensitivity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.ini")
	if got := wheelUnits(path); got != 448 {
		t.Fatalf("default = %d, want 448", got)
	}
	if err := os.WriteFile(path, []byte("[OTHER]\nWHEELSENSITIVITY=50\n[Q2POD]\nWHEELSENSITIVITY=150\n"), 0644); err != nil {
		t.Fatal(err)
	}
	w := wheelMotion{units: wheelUnits(path)}
	if w.units != 149 {
		t.Fatalf("150%% = %d, want 149", w.units)
	}
	at := time.Now()
	for _, step := range []struct{ travel, want int }{{9, 0}, {1, -1}, {-9, 0}, {-1, 1}, {-27, 2}} {
		if got := w.steps(step.travel, at); got != step.want {
			t.Fatalf("travel %d: got %d steps, want %d", step.travel, got, step.want)
		}
	}
	if got := w.steps(-2, at.Add(wheelIdle)); got != 0 {
		t.Fatalf("idle gap retained travel: %d steps", got)
	}
}

func TestACardPulledWhileOpenLeavesTheHubRunning(t *testing.T) {
	r := newRig(t, func(root string) []game {
		a, b := installFake(root, "one", "name=One\ngame=1\n"), installFake(root, "two", "name=Two\ngame=1\n")
		a.Repo = "o/q2-one"
		return []game{a, b}
	})
	os.RemoveAll(r.root)
	r.send("k u 171")
	r.wait("the menu of one no longer there", func() bool { _, rows, _ := r.sheet(); return strings.Join(rows, ",") == "Install" })
	r.send("k u 170")
	r.send("k u 218") // Centre asks, and starts nothing
	r.wait("the question", func() bool { title, _, _ := r.sheet(); return title == "Install one?" })
	r.send("k u 170")
	r.send("k d 223")
	r.send("k u 218")
	r.wait("told", func() bool { var m string; r.get(func(h *hub) { m = h.msg }); return m == "No release yet" })
	r.send("k u 170")
	r.wait("Return to end the hub", func() bool { e, ok := r.ended(); return ok && e == nil })
}

func TestMenuOpensWithAForgivingTapAndPlayPause(t *testing.T) {
	r := newRig(t, nil)
	x, y := menuCentre(&testTheme)
	r.send(fmt.Sprintf("t d %d %d", x-30, y+15))
	r.send(fmt.Sprintf("t u %d %d", x-42, y+22))
	r.wait("menu opened by touch", func() bool {
		title, _, _ := r.sheet()
		return title != ""
	})
	r.send("k u 170")
	r.wait("menu closed", func() bool {
		title, _, _ := r.sheet()
		return title == ""
	})
	r.send("k d 171")
	r.send("k u 171")
	r.wait("menu opened by Play/Pause", func() bool {
		title, _, _ := r.sheet()
		return title != ""
	})
}
