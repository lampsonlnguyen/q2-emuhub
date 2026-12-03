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

func installedVersion(root string, g game) (versionRecord, bool) {
	var v versionRecord
	b, err := os.ReadFile(versionPath(root, g))
	ok := err == nil && json.Unmarshal(b, &v) == nil && v.Source == g.Repo && digestRE.MatchString(v.Digest)
	return v, ok
}

// checkResult describes an available update to a recorded installation.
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
	v, ok := installedVersion(root, g)
	if !ok {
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
	if v.Digest != latest.SHA256 {
		r.latest, r.newer = &latest, true
	}
	return r
}
