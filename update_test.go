package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	for name, want := range map[string]string{
		"q2-x": mipsELF + " v2", "core.so": "core v2", "lib/new.so": "new", "q2app": "name=X\ngame=1\naudio=2\n",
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
	g.SHA256 = sum1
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

func TestAnUpdateCheckAsksAboutTheNewerRelease(t *testing.T) {
	r := newRig(t, nil)
	asking := func() (kind int, open bool, sel int, tag string) {
		r.get(func(h *hub) { kind, open, sel, tag = h.askKind, h.confirm, h.askSel, h.pending.Tag })
		return
	}
	r.get(func(h *hub) {
		g := h.gs[h.idx]
		g.Tag = "v9.9"
		h.jobEnded(jobResult{offer: &g})
	})
	if kind, open, sel, tag := asking(); !open || kind != askUpdate || sel != 0 || tag != "v9.9" {
		t.Fatalf("question: open %v kind %d sel %d tag %q", open, kind, sel, tag)
	}
	r.send("k u 170") // Return: no update
	r.wait("the question withdrawn", func() bool { _, open, _, _ := asking(); return !open })
	time.Sleep(50 * time.Millisecond)
	if _, ok := r.ended(); ok {
		t.Fatal("Return left the hub instead of the question")
	}
}

// Holding Play/Pause: the firmware repeats its key-down while it is held. The
// question opens at the hold's time, still held, and the release does nothing.
func TestHoldingPlayAsksToUninstallWhileHeld(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "held", "name=Held\ngame=1\n")} })
	asking := func() (open bool, kind, sel int, job bool) {
		r.get(func(h *hub) { open, kind, sel, job = h.confirm, h.askKind, h.askSel, h.job != nil })
		return
	}
	r.send("k d 171")
	for i := 0; i < 8; i++ { // repeats, as the firmware sends them, about every 100 ms
		time.Sleep(100 * time.Millisecond)
		r.send("k d 171")
	}
	r.wait("the question, the button still down", func() bool { open, _, _, _ := asking(); return open })
	if _, kind, sel, _ := asking(); kind != askUninstall || sel != 1 {
		t.Fatalf("kind %d sel %d: want uninstall with Cancel chosen", kind, sel)
	}
	r.send("k u 171")
	time.Sleep(150 * time.Millisecond)
	if open, kind, _, job := asking(); !open || kind != askUninstall || job {
		t.Fatalf("the release changed it: open %v kind %d job %v", open, kind, job)
	}
}

func TestAShortPlayPressDoesNotUninstall(t *testing.T) {
	r := newRig(t, func(root string) []game { return []game{installFake(root, "tap", "name=Tap\ngame=1\n")} })
	r.send("k d 171")
	time.Sleep(200 * time.Millisecond)
	r.send("k d 171") // one repeat
	time.Sleep(100 * time.Millisecond)
	var kind int
	var open bool
	r.get(func(h *hub) {
		kind, open = h.askKind, h.confirm
		h.playDown = time.Time{} // leave the release out: it would check GitHub
	})
	if open || kind == askUninstall {
		t.Fatal("a short press asked to uninstall")
	}
}
