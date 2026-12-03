package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type serveZip []byte

func (z serveZip) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(z)), ContentLength: int64(len(z)), Request: r}, nil
}

func packageOf(t *testing.T, es []entry) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		f, _ := w.CreateHeader(h)
		f.Write([]byte(e.body))
	}
	w.Close()
	sum := sha256.Sum256(b.Bytes())
	return b.Bytes(), hex.EncodeToString(sum[:])
}

func TestAnUpdateReplacesThePackagesFilesAndKeepsTheRest(t *testing.T) {
	root := t.TempDir()
	g := game{ID: "x", Repo: "o/q2-x", Tag: "v1", Asset: "q2-x.zip"}
	v1, sum1 := packageOf(t, []entry{
		{".x/q2app", "name=X\ngame=1\n", 0644}, {".x/q2-x", mipsELF + " v1", 0755}, {".x/core.so", "core v1", 0644},
	})
	g.SHA256 = sum1
	if e := install(context.Background(), &http.Client{Transport: serveZip(v1)}, root, g, func(int) {}, false); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(gameDir(root, g), "q2app")); !os.IsNotExist(e) || !installed(root, g) {
		t.Fatal("fresh install must be visible only to Emu Hub")
	}
	if e := os.MkdirAll(filepath.Dir(versionPath(root, g)), 0755); e != nil {
		t.Fatal(e)
	}
	if e := recordVersion(root, g); e != nil {
		t.Fatal(e)
	}
	if e := install(context.Background(), nil, root, g, func(int) {}, true); !errors.Is(e, errAlreadyCurrent) {
		t.Fatalf("same release should be skipped before download: %v", e)
	}
	if e := install(context.Background(), nil, root, g, func(int) {}, false); !errors.Is(e, errOnTheCard) {
		t.Fatalf("installed folder should be skipped before download: %v", e)
	}
	// The App Store's tag must also stop a same-version download.
	if e := os.Remove(versionPath(root, g)); e != nil {
		t.Fatal(e)
	}
	storeDir := filepath.Join(root, ".q2", "apps")
	if e := os.MkdirAll(storeDir, 0755); e != nil {
		t.Fatal(e)
	}
	storeTag := filepath.Join(storeDir, "x.tag")
	if e := os.WriteFile(storeTag, []byte("v1\n"), 0644); e != nil {
		t.Fatal(e)
	}
	if e := install(context.Background(), nil, root, g, func(int) {}, true); !errors.Is(e, errAlreadyCurrent) {
		t.Fatalf("current App Store release should skip the download: %v", e)
	}
	if e := os.Remove(storeTag); e != nil {
		t.Fatal(e)
	}
	// Simulate the old public layout without a version record.
	if e := os.Rename(filepath.Join(gameDir(root, g), hubManifest), filepath.Join(gameDir(root, g), "q2app")); e != nil {
		t.Fatal(e)
	}
	// the user's: ROMs, a save, settings
	dir := filepath.Join(root, ".x")
	os.MkdirAll(filepath.Join(dir, "ROMs"), 0755)
	os.WriteFile(filepath.Join(dir, "ROMs", "game.rom"), []byte("rom"), 0644)
	os.WriteFile(filepath.Join(dir, "save.dat"), []byte("save"), 0644)
	os.WriteFile(filepath.Join(dir, "core.so.cfg"), []byte("cfg"), 0644)

	v2, sum2 := packageOf(t, []entry{
		{".x/q2app", "name=X\ngame=1\naudio=2\n", 0644}, {".x/q2-x", mipsELF + " v2", 0755},
		{".x/core.so", "core v2", 0644}, {".x/lib/new.so", "new", 0755}, {"README.txt", "beside", 0644},
	})
	g.Tag, g.SHA256 = "v2", sum2
	if e := install(context.Background(), &http.Client{Transport: serveZip(v2)}, root, g, func(int) {}, true); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "q2app")); !os.IsNotExist(e) || !installed(root, g) {
		t.Fatal("updated install must be visible only to Emu Hub")
	}
	for name, want := range map[string]string{
		"q2-x": mipsELF + " v2", "core.so": "core v2", "lib/new.so": "new", hubManifest: "name=X\ngame=1\naudio=2\n",
		"ROMs/game.rom": "rom", "save.dat": "save", "core.so.cfg": "cfg",
	} {
		if b, e := os.ReadFile(filepath.Join(dir, name)); e != nil || string(b) != want {
			t.Errorf("%s: %q %v", name, b, e)
		}
	}
	if fi, _ := os.Stat(filepath.Join(dir, "lib", "new.so")); fi.Mode()&0111 == 0 {
		t.Error("an executable file landed not executable")
	}
	if _, e := os.Stat(filepath.Join(root, "README.txt")); e == nil {
		t.Error("a file beside the package's folder was installed")
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".emuhub-stage-*")); len(left) != 0 {
		t.Errorf("staging left behind: %v", left)
	}
	// a damaged download changes nothing
	g.SHA256 = strings.Repeat("0", 64)
	if e := install(context.Background(), &http.Client{Transport: serveZip(v2)}, root, g, func(int) {}, true); !errors.Is(e, errDamaged) {
		t.Fatalf("damaged: %v", e)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "q2-x")); string(b) != mipsELF+" v2" {
		t.Error("a damaged download touched the install")
	}
}

func TestAnUpdateNeverGoesThroughALinkOrOverAFolder(t *testing.T) {
	to, from, outside := t.TempDir(), t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(from, "lib"), 0755)
	os.WriteFile(filepath.Join(from, "lib", "a.so"), []byte("a"), 0644)
	os.Symlink(outside, filepath.Join(to, "lib"))
	if e := placeUpdate(from, to, "x"); !errors.Is(e, errPackage) {
		t.Fatalf("through a link: %v", e)
	}
	if _, e := os.Stat(filepath.Join(outside, "a.so")); e == nil {
		t.Fatal("written outside the app's folder")
	}
	to2 := t.TempDir()
	os.MkdirAll(filepath.Join(to2, "lib", "a.so"), 0755) // a folder where the file goes
	if e := placeUpdate(from, to2, "x"); !errors.Is(e, errPackage) {
		t.Fatalf("over a folder: %v", e)
	}
	if e := placeUpdate(from, filepath.Join(to, "missing"), "x"); !errors.Is(e, errNotInstalled) {
		t.Fatalf("nothing installed: %v", e)
	}
}

func TestTheProgramGoesInLast(t *testing.T) {
	to, from := t.TempDir(), t.TempDir()
	for _, n := range []string{"a", "q2-x", "z", "q2app"} {
		os.WriteFile(filepath.Join(from, n), []byte(n), 0644)
	}
	// a folder where z goes stops the update before the program is moved
	os.Mkdir(filepath.Join(to, "z"), 0755)
	if e := placeUpdate(from, to, "x"); e == nil {
		t.Fatal("no error")
	}
	if _, e := os.Stat(filepath.Join(to, "q2-x")); e == nil {
		t.Fatal("the new program went in among old files")
	}
}

func (r *rig) sheet() (title string, rows []string, sel int) {
	r.get(func(h *hub) {
		if h.sheet != nil {
			title, rows, sel = h.sheet.title, append([]string(nil), h.sheet.rows...), h.sheet.sel
		}
	})
	return
}

func (r *rig) tapMenu() {
	x, y := menuCentre(&testTheme)
	r.send(fmt.Sprintf("t d %d %d", x, y))
	r.send(fmt.Sprintf("t u %d %d", x, y))
}

func TestTheMenuButtonRemovesAfterAsking(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "menu", "name=Menu\ngame=1\n")} })
	r.tapMenu()
	r.wait("the menu", func() bool { title, _, _ := r.sheet(); return title == "menu" })
	if _, rows, sel := r.sheet(); strings.Join(rows, ",") != "Remove" || sel != 0 {
		t.Fatalf("rows %v sel %d", rows, sel)
	}
	r.send("k u 218") // Remove: asks first, Cancel chosen
	r.wait("the question", func() bool { title, _, _ := r.sheet(); return title == "Remove menu?" })
	if _, rows, sel := r.sheet(); strings.Join(rows, ",") != "Cancel,Remove with Data" || sel != 0 {
		t.Fatalf("rows %v sel %d", rows, sel)
	}
	r.send("k d 223") // down to Remove
	r.send("k u 218")
	r.wait("the folder gone", func() bool { _, e := os.Stat(filepath.Join(r.root, ".menu")); return os.IsNotExist(e) })
	r.wait("told", func() bool { var m string; r.get(func(h *hub) { m = h.msg }); return m == "Removed" })
}

func TestTheMenuOffersAnUpdateTheCheckFound(t *testing.T) {
	r := newRig(t, func(root string) []game {
		g := installFake(root, "upd", "name=Upd\ngame=1\n")
		g.Repo = "o/q2-upd"
		return []game{g}
	})
	r.get(func(h *hub) { // the check's finding, as the loop takes it from h.checks
		latest := h.gs[0]
		latest.Tag = "v2.0"
		h.updates["upd"] = checkResult{id: "upd", latest: &latest, newer: true}
		h.draw()
	})
	r.scr.mu.Lock()
	im := r.scr.last
	r.scr.mu.Unlock()
	var want, busy, wantBusy *image.RGBA
	r.get(func(h *hub) {
		want = framed(r.root, h.gs, view{progress: -1, status: "Update available: v2.0"}, &testTheme)
		wantBusy = framed(r.root, h.gs, view{progress: -1, status: "Removing…"}, &testTheme)
		h.job = &job{label: "Removing…"}
		h.draw()
		h.job = nil
		r.scr.mu.Lock()
		busy = r.scr.last
		r.scr.mu.Unlock()
	})
	band := func(im *image.RGBA) []byte { return im.Pix[(nameY-2)*im.Stride : (dotsY-6)*im.Stride] }
	if !bytes.Equal(band(im), band(want)) {
		t.Error("the update isn't named under the console")
	}
	if !bytes.Equal(band(busy), band(wantBusy)) {
		t.Error("the update's name hides what the hub is doing")
	}
	r.tapMenu()
	r.wait("the menu", func() bool { title, _, _ := r.sheet(); return title == "upd" })
	if _, rows, _ := r.sheet(); strings.Join(rows, ",") != "Update to v2.0,Remove" {
		t.Fatalf("rows %v", rows)
	}
	// An unknown installation can explicitly ask for the latest release.
	r.get(func(h *hub) {
		u := h.updates["upd"]
		u.newer = false
		h.updates["upd"] = u
		h.closeSheet()
	})
	r.tapMenu()
	r.wait("the menu again", func() bool { _, rows, _ := r.sheet(); return strings.Join(rows, ",") == "Get Latest,Remove" })
	storeDir := filepath.Join(r.root, ".q2", "apps")
	if err := os.MkdirAll(storeDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "upd.tag"), []byte("v2.0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	r.get(func(h *hub) { h.closeSheet() })
	r.tapMenu()
	r.wait("the current App Store install has no download action", func() bool {
		_, rows, _ := r.sheet()
		return strings.Join(rows, ",") == "Remove"
	})
}

func TestTheMenuOfAConsoleNotInstalled(t *testing.T) {
	r := newRig(t, func(string) []game {
		return []game{{ID: "n64", Name: "N64", Repo: "lampsonlnguyen/q2-n64", Icon: "n64.png"}, {ID: "ps9", Name: "PS9", Icon: "x.png"}}
	})
	r.tapMenu()
	r.wait("the menu", func() bool { _, rows, _ := r.sheet(); return strings.Join(rows, ",") == "Install" })
	r.send("k u 170") // Return closes it
	r.wait("closed", func() bool { title, _, _ := r.sheet(); return title == "" })
	r.send("k d 223") // a console with no release has no menu
	r.tapMenu()
	r.wait("told", func() bool { var m string; r.get(func(h *hub) { m = h.msg }); return m == "No release yet" })
}

func TestHoldingPlayPauseOnlyOpensTheMenu(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "quiet", "name=Quiet\ngame=1\n")} })
	r.send("k d 171")
	time.Sleep(900 * time.Millisecond) // a long hold
	r.send("k u 171")
	r.wait("menu opened", func() bool {
		title, rows, _ := r.sheet()
		return title == "quiet" && strings.Join(rows, ",") == "Remove"
	})
	r.get(func(h *hub) {
		if h.job != nil || !installed(h.root, h.gs[0]) {
			t.Error("holding Play/Pause changed the installation")
		}
	})
}
