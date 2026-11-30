package main

import (
	"context"
	"encoding/json"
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
func checkVersion(ctx context.Context, root string, g game) string {
	if g.Repo == "" {
		return "No release yet"
	}
	c, e := newClient()
	if e != nil {
		return "No network"
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	latest, e := discover(ctx, c, g)
	if e != nil {
		if ctx.Err() == context.Canceled {
			return "Cancelled"
		}
		return "Couldn't check"
	}
	if !installed(root, g) {
		return "Ready to install"
	}
	b, e := os.ReadFile(versionPath(root, g))
	var v versionRecord
	if e != nil || json.Unmarshal(b, &v) != nil || v.Source != g.Repo {
		return "Installed version unknown"
	}
	if v.Digest == latest.SHA256 {
		return "Up to date"
	}
	return "Update available"
}
