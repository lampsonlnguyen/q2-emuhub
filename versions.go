package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type versionRecord struct{ Source, Tag, Digest string }

func versionPath(root string, g game) string {
	return filepath.Join(root, "q2-emuhub", g.ID+".version.json")
}
func recordVersion(root string, g game) error {
	b, e := json.Marshal(versionRecord{g.Repo, g.Tag, g.SHA256})
	if e != nil {
		return e
	}
	p := versionPath(root, g)
	f, e := os.CreateTemp(filepath.Dir(p), ".version-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), p)
}

// checkUpdate asks GitHub for g's newest release: a message to tell, or, for
// an installed emulator that is behind it or whose version isn't on record
// (installed by hand or by the App Store), the release to offer as an update.
func checkUpdate(ctx context.Context, root string, g game) jobResult {
	if g.Repo == "" {
		return jobResult{msg: "No release yet"}
	}
	c, e := newClient()
	if e != nil {
		return jobResult{msg: "No network", err: e}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	latest, e := discover(ctx, c, g)
	if e != nil {
		if errors.Is(e, context.Canceled) {
			return jobResult{msg: "Cancelled"}
		}
		return jobResult{msg: installNote(e), err: e}
	}
	if !installed(root, g) {
		return jobResult{msg: "Not installed yet"}
	}
	b, e := os.ReadFile(versionPath(root, g))
	var v versionRecord
	if e == nil && json.Unmarshal(b, &v) == nil && v.Source == g.Repo && v.Digest == latest.SHA256 {
		return jobResult{msg: "Up to date: " + latest.Tag}
	}
	return jobResult{offer: &latest}
}
