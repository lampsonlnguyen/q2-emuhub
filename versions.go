package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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

// checkResult: what the update check found for a console: its newest
// release, and whether that is newer than the one the hub installed (known
// only for the hub's own installs: one by the App Store or by hand has no
// record, and is offered the release without being marked).
type checkResult struct {
	id     string
	latest *game
	newer  bool
}

func checkRelease(ctx context.Context, root string, g game) checkResult {
	r := checkResult{id: g.ID}
	if g.Repo == "" || !installed(root, g) {
		return r
	}
	c, e := newClient()
	if e != nil {
		return r
	}
	latest, e := discover(ctx, c, g)
	if e != nil {
		return r
	}
	r.latest = &latest
	b, e := os.ReadFile(versionPath(root, g))
	var v versionRecord
	if e == nil && json.Unmarshal(b, &v) == nil && v.Source == g.Repo {
		r.newer = v.Digest != latest.SHA256
	}
	return r
}
