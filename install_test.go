package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAssetNamesAsReleasesSpellThem(t *testing.T) {
	for _, c := range []struct {
		id, name string
		rank     int
	}{
		{"boy", "q2-boy.zip", 3}, {"boy", "boy.zip", 3}, {"boy", "q2-boy_v0.4.4.zip", 2},
		{"atari2600", "q2-atari2600-v0.3.0-beta.zip", 2}, {"n64", "n64-1.2.zip", 2},
		{"psxemu", "psxemu-card.zip", 1}, {"boy", "Q2-Boy.ZIP", 3},
		{"boy", "q2-boy-source.zip", 0}, {"boy", "q2-boyish.zip", 0}, {"boy", "q2-boy.tar.gz", 0},
		{"n64", "q2-n64x.zip", 0}, {"boy", "q2-boy_v0.4.4.zip.sha256", 0},
	} {
		if r := assetRank(game{ID: c.id}, c.name); r != c.rank {
			t.Errorf("%s %s: rank %d, want %d", c.id, c.name, r, c.rank)
		}
	}
}

type entry struct {
	name, body string
	mode       os.FileMode
}

func zipOf(t *testing.T, es []entry) *zip.Reader {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(e.body))
	}
	w.Close()
	r, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var mipsELF = "\x7fELF\x01\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x08\x00 the rest"

func TestAPackageAsReleasesShipThemInstalls(t *testing.T) {
	// Pocket Boy's: a README and Source/ beside the folder, root=1, a helper program
	w := t.TempDir()
	z := zipOf(t, []entry{
		{".boy/", "", os.ModeDir | 0755}, {".boy/q2app", "name=Pocket Boy\ngame=1\nroot=1\n", 0644},
		{".boy/q2-boy", mipsELF, 0755}, {".boy/q2-boy-itch", mipsELF, 0755}, {".boy/core.so", "lib", 0644},
		{"README.txt", "read me", 0644}, {"Source/main.c", "int main;", 0644},
	})
	if e := extract(context.Background(), z, w, "boy"); e != nil {
		t.Fatal(e)
	}
	for name, exec := range map[string]bool{"q2-boy": true, "q2-boy-itch": true, "core.so": false} {
		fi, e := os.Stat(filepath.Join(w, ".boy", name))
		if e != nil || (fi.Mode()&0111 != 0) != exec {
			t.Errorf("%s: %v %v", name, fi, e)
		}
	}
	if _, e := os.Stat(filepath.Join(w, "README.txt")); e == nil {
		t.Error("README.txt installed beside the app")
	}
	// N64's: a launcher script starting the program, marked executable in the ZIP
	w = t.TempDir()
	z = zipOf(t, []entry{
		{".n64/q2app", "name=N64\ngame=1\naudio=1\n", 0644}, {".n64/q2-n64", "#!/bin/sh\nexec \"${0%/*}/q2-n64.bin\"\n", 0755},
		{".n64/q2-n64.bin", mipsELF, 0755},
	})
	if e := extract(context.Background(), z, w, "n64"); e != nil {
		t.Fatal(e)
	}
	if fi, _ := os.Stat(filepath.Join(w, ".n64", "q2-n64.bin")); fi.Mode()&0111 == 0 {
		t.Error("the launcher's program isn't executable")
	}
}

func TestPackagesTheHubStillRefuses(t *testing.T) {
	for _, c := range []struct {
		why  string
		es   []entry
		want error
	}{
		{"takeover", []entry{{".x/q2app", "game=1\ntakeover=1\n", 0644}, {".x/q2-x", mipsELF, 0755}}, errNotGame},
		{"no game=1", []entry{{".x/q2app", "name=X\n", 0644}, {".x/q2-x", mipsELF, 0755}}, errNotGame},
		{"another machine's program", []entry{{".x/q2app", "game=1\n", 0644}, {".x/q2-x", "\x7fELF\x02\x01" + mipsELF[6:], 0755}}, errNotQ2},
		{"no program", []entry{{".x/q2app", "game=1\n", 0644}}, errPackage},
		{"wrapped in a folder", []entry{{"x-1.0/.x/q2app", "game=1\n", 0644}, {"x-1.0/.x/q2-x", mipsELF, 0755}}, errPackage},
		{"a path out", []entry{{"../evil", "x", 0644}, {".x/q2app", "game=1\n", 0644}, {".x/q2-x", mipsELF, 0755}}, errPackage},
	} {
		e := extract(context.Background(), zipOf(t, c.es), t.TempDir(), "x")
		if !errors.Is(e, c.want) {
			t.Errorf("%s: %v, want %v", c.why, e, c.want)
		}
		if installNote(e) == "Install failed" {
			t.Errorf("%s: no reason told", c.why)
		}
	}
}
