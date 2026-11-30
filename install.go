package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const maxZip int64 = 128 << 20

// discover finds g's newest release with a ZIP that GitHub gives a SHA-256 for.
func discover(ctx context.Context, c *http.Client, g game) (game, error) {
	if g.Repo == "" {
		return g, fmt.Errorf("source not configured")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+g.Repo+"/releases", nil)
	if e != nil {
		return g, e
	}
	req.Header.Set("User-Agent", "q2-emuhub")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, e := c.Do(req)
	if e != nil {
		return g, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return g, fmt.Errorf("GitHub status %d", res.StatusCode)
	}
	var releases []struct {
		Tag    string `json:"tag_name"`
		Draft  bool   `json:"draft"`
		Assets []struct{ Name, Digest string }
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&releases); e != nil {
		return g, e
	}
	for _, rel := range releases {
		if rel.Draft || !partRE.MatchString(rel.Tag) {
			continue
		}
		for _, a := range rel.Assets {
			if a.Name != "q2-"+g.ID+".zip" && a.Name != g.ID+".zip" && !(g.ID == "psxemu" && strings.EqualFold(g.Repo, "Carbon-66/Q2-PSXEmu") && a.Name == "psxemu-card.zip") {
				continue
			}
			d := strings.TrimPrefix(a.Digest, "sha256:")
			if !digestRE.MatchString(d) {
				continue
			}
			g.Tag, g.Asset, g.SHA256 = rel.Tag, a.Name, d
			return g, nil
		}
	}
	return g, fmt.Errorf("no compatible ZIP with SHA256")
}

// installGame: g's newest release, downloaded, checked and put on the card.
func installGame(ctx context.Context, root string, g game, progress func(int)) jobResult {
	c, e := newClient()
	if e == nil {
		g, e = discover(ctx, c, g)
	}
	if e == nil {
		e = install(ctx, c, root, g, progress)
	}
	if e == nil {
		e = recordVersion(root, g)
		if e != nil { // installed all the same; only its version is unknown
			return jobResult{"Installed", e}
		}
		return jobResult{msg: "Installed"}
	}
	if errors.Is(e, context.Canceled) {
		return jobResult{"Cancelled", nil}
	}
	if strings.Contains(e.Error(), "already exists") {
		return jobResult{"Its folder is already on the card", e}
	}
	return jobResult{"Install failed", fmt.Errorf("%s: %w", g.ID, e)}
}

const maxExpanded uint64 = 256 << 20

func newClient() (*http.Client, error) {
	roots, _ := x509.SystemCertPool()
	if roots == nil {
		roots = x509.NewCertPool()
	}
	for _, p := range []string{"/etc/scrobble-ca.pem", "/mnt/mmc/.emuhub/cacert.pem", "/tmp/q2-emuhub.ca.pem"} {
		if b, e := os.ReadFile(p); e == nil {
			roots.AppendCertsFromPEM(b)
		}
	}
	return &http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" {
			return fmt.Errorf("unsafe redirect")
		}
		host := r.URL.Hostname()
		if host != "raw.githubusercontent.com" && host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com" && host != "github-releases.githubusercontent.com" {
			return fmt.Errorf("unexpected download host")
		}
		return nil
	}}, nil
}

func install(ctx context.Context, client *http.Client, root string, g game, progress func(int)) error {
	work, e := os.MkdirTemp(root, ".emuhub-stage-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(work)
	req, e := http.NewRequestWithContext(ctx, "GET", "https://github.com/"+g.Repo+"/releases/download/"+g.Tag+"/"+g.Asset, nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "q2-emuhub/0.1")
	resp, e := client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > maxZip {
		return fmt.Errorf("download status/size: %d", resp.StatusCode)
	}
	zipPath := filepath.Join(work, "download.zip")
	f, e := os.OpenFile(zipPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	hash := sha256.New()
	w := io.MultiWriter(f, hash)
	buf := make([]byte, 32<<10)
	var n int64
	for {
		k, err := resp.Body.Read(buf)
		if k > 0 {
			n += int64(k)
			if n > maxZip {
				f.Close()
				return fmt.Errorf("download too large")
			}
			if _, e = w.Write(buf[:k]); e != nil {
				f.Close()
				return e
			}
			if resp.ContentLength > 0 {
				progress(int(n * 80 / resp.ContentLength))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			f.Close()
			return err
		}
	}
	if e = f.Close(); e != nil {
		return e
	}
	if hex.EncodeToString(hash.Sum(nil)) != g.SHA256 {
		return fmt.Errorf("SHA-256 mismatch")
	}
	progress(85)
	z, e := zip.OpenReader(zipPath)
	if e != nil {
		return e
	}
	defer z.Close()
	if e = extract(ctx, &z.Reader, work, g.ID); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	target := filepath.Join(root, "."+g.ID)
	if _, e = os.Lstat(target); !os.IsNotExist(e) {
		return fmt.Errorf("game folder already exists")
	}
	if e = os.Rename(filepath.Join(work, "."+g.ID), target); e != nil {
		return e
	}
	progress(100)
	return nil
}

func extract(ctx context.Context, z *zip.Reader, work, id string) error {
	prefix := "." + id
	if len(z.File) == 0 || len(z.File) > 4096 {
		return fmt.Errorf("unexpected archive entry count")
	}
	seen := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		if e := ctx.Err(); e != nil {
			return e
		}
		name := strings.TrimSuffix(f.Name, "/")
		if strings.HasPrefix(name, "Source/") || name == "Source" {
			continue
		}
		if name == "" || strings.ContainsAny(name, "\\:\x00") || path.Clean(name) != name || strings.HasPrefix(name, "/") || !(name == prefix || strings.HasPrefix(name, prefix+"/")) {
			return fmt.Errorf("invalid archive path %q", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("duplicate archive path")
		}
		seen[key] = true
		mode := f.Mode()
		if !mode.IsRegular() && !mode.IsDir() {
			return fmt.Errorf("unsupported archive file type")
		}
		if strings.HasSuffix(key, ".ipg") {
			return fmt.Errorf("original game assets are not allowed")
		}
		if f.UncompressedSize64 > maxExpanded-total {
			return fmt.Errorf("expanded archive too large")
		}
		total += f.UncompressedSize64
		dest := filepath.Join(work, filepath.FromSlash(name))
		if mode.IsDir() {
			if e := os.MkdirAll(dest, 0755); e != nil {
				return e
			}
			continue
		}
		if e := os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
			return e
		}
		in, e := f.Open()
		if e != nil {
			return e
		}
		perm := os.FileMode(0644)
		if name == prefix+"/q2-"+id || name == prefix+"/run" {
			perm = 0755
		}
		out, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if e != nil {
			in.Close()
			return e
		}
		n, e := io.Copy(out, io.LimitReader(in, int64(f.UncompressedSize64)+1))
		ie, oe := in.Close(), out.Close()
		if e != nil || ie != nil || oe != nil || uint64(n) != f.UncompressedSize64 {
			return fmt.Errorf("archive extraction failed: %s", name)
		}
	}
	dir := filepath.Join(work, prefix)
	for _, n := range []string{"q2app", "q2-" + id} {
		s, e := os.Stat(filepath.Join(dir, n))
		if e != nil || !s.Mode().IsRegular() || s.Size() == 0 {
			return fmt.Errorf("missing %s", n)
		}
	}
	manifest, e := os.ReadFile(filepath.Join(dir, "q2app"))
	if e != nil {
		return e
	}
	isGame := false
	for _, line := range strings.Split(string(manifest), "\n") {
		line = strings.TrimSpace(line)
		if line == "game=1" {
			isGame = true
		}
		if line == "root=1" || line == "takeover=1" {
			return fmt.Errorf("privileged manifest not allowed")
		}
	}
	if !isGame {
		return fmt.Errorf("not a Q2 game")
	}
	exe, e := os.Open(filepath.Join(dir, "q2-"+id))
	if e != nil {
		return e
	}
	defer exe.Close()
	var h [20]byte
	if _, e = io.ReadFull(exe, h[:]); e != nil || string(h[:6]) != "\x7fELF\x01\x01" || h[18] != 8 || h[19] != 0 {
		return fmt.Errorf("not a little-endian MIPS ELF")
	}
	return nil
}
