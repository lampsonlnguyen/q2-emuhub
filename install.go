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
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxZip int64 = 128 << 20

var (
	errNoRelease = errors.New("no release ZIP with a SHA-256 for this app")
	errNotGame   = errors.New("not a Q2 card game")
	errNotQ2     = errors.New("its program is not built for the Q2")
	errPackage   = errors.New("package not as expected")
	errDamaged   = errors.New("SHA-256 mismatch")
	errOnTheCard = errors.New("game folder already exists")
)

// assetRank: how well a release file names g's package, 0 not at all: the
// plain names first ("q2-boy.zip", "boy.zip"), then with a version
// ("q2-boy_v0.4.4.zip", "n64-1.2.zip"), then a card package ("<id>-card.zip",
// as PSX Emu's psxemu-card.zip).
func assetRank(g game, name string) int {
	n := strings.ToLower(name)
	if !strings.HasSuffix(n, ".zip") {
		return 0
	}
	stem := strings.TrimSuffix(n, ".zip")
	for _, base := range []string{"q2-" + g.ID, g.ID} {
		switch {
		case stem == base:
			return 3
		case strings.HasPrefix(stem, base) && versionTailRE.MatchString(stem[len(base):]):
			return 2
		case stem == base+"-card":
			return 1
		}
	}
	return 0
}

var versionTailRE = regexp.MustCompile(`^[-_.]v?[0-9][0-9a-z.+-]*$`)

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
		best, rank := -1, 0
		for i, a := range rel.Assets {
			r := assetRank(g, a.Name)
			if r == 0 || !digestRE.MatchString(strings.TrimPrefix(a.Digest, "sha256:")) {
				continue
			}
			if r > rank {
				best, rank = i, r
			}
		}
		if best >= 0 {
			a := rel.Assets[best]
			g.Tag, g.Asset, g.SHA256 = rel.Tag, a.Name, strings.TrimPrefix(a.Digest, "sha256:")
			return g, nil
		}
	}
	return g, errNoRelease
}

// installNote: what an install's failure tells on the screen.
func installNote(e error) string {
	switch {
	case errors.Is(e, context.Canceled):
		return "Cancelled"
	case errors.Is(e, errOnTheCard):
		return "Its folder is already on the card"
	case errors.Is(e, errNoRelease):
		return "No release to install"
	case errors.Is(e, errNotGame):
		return "Not a Q2 card game"
	case errors.Is(e, errNotQ2):
		return "Not built for the Q2"
	case errors.Is(e, errPackage):
		return "Package not as expected"
	case errors.Is(e, errDamaged):
		return "Download damaged"
	case errors.Is(e, context.DeadlineExceeded):
		return "Timed out"
	}
	var ne net.Error
	if errors.As(e, &ne) || strings.Contains(e.Error(), "GitHub status") {
		return "Can't reach GitHub"
	}
	return "Install failed"
}

// installGame: g's newest release, downloaded, checked and put on the card.
func installGame(ctx context.Context, root string, g game, progress func(int)) jobResult {
	if installed(root, g) {
		return jobResult{msg: "Already installed"}
	}
	c, e := newClient()
	if e == nil {
		g, e = discover(ctx, c, g)
	}
	if e == nil {
		e = install(ctx, c, root, g, progress, false)
	}
	if e == nil {
		e = recordVersion(root, g)
		if e != nil { // installed all the same; only its version is unknown
			return jobResult{msg: "Installed", err: e}
		}
		return jobResult{msg: "Installed"}
	}
	return jobResult{msg: installNote(e), err: fmt.Errorf("%s: %w", g.ID, e)}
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

// install downloads g's release, checks it and puts its .<id>/ folder on the
// card: a new folder, or, as an update, each of the package's files over the
// installed one's, the program last; files the package doesn't have (ROMs,
// saves, settings) stay, as an App Store update leaves them.
func install(ctx context.Context, client *http.Client, root string, g game, progress func(int), update bool) error {
	target := gameDir(root, g)
	if update {
		if !installed(root, g) {
			return errNotInstalled
		}
		v, ok := installedVersion(root, g)
		if !ok {
			return errUnknownVersion
		}
		if v.Digest == g.SHA256 {
			return errAlreadyCurrent
		}
	} else if _, e := os.Lstat(target); !os.IsNotExist(e) {
		return errOnTheCard
	}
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
		return errDamaged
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
	staged := gameDir(work, g)
	if e = makeManifestPrivate(staged); e != nil {
		return e
	}
	if update {
		if st, err := os.Lstat(target); err != nil || !st.IsDir() {
			return errNotInstalled
		}
		if e = makeManifestPrivate(target); e != nil {
			return e
		}
		if e = placeUpdate(staged, target, g.ID); e != nil {
			return e
		}
		progress(100)
		return nil
	}
	if _, e = os.Lstat(target); !os.IsNotExist(e) {
		return errOnTheCard
	}
	if e = os.Rename(staged, target); e != nil {
		return e
	}
	progress(100)
	return nil
}

var (
	errNotInstalled   = errors.New("not installed: nothing to update")
	errAlreadyCurrent = errors.New("Already up to date")
	errUnknownVersion = errors.New("Installed version unknown")
)

// placeUpdate moves each file staged in from over the same path in to, its
// folders made, the program (q2-<id>) last so a part update never runs a new
// program among old files. Nothing goes through a link or replaces a folder.
func placeUpdate(from, to, id string) error {
	if st, e := os.Lstat(to); e != nil || !st.IsDir() {
		return errNotInstalled
	}
	var files []string
	e := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(from, p)
			files = append(files, rel)
		}
		return nil
	})
	if e != nil {
		return e
	}
	bin := "q2-" + id
	sort.SliceStable(files, func(i, j int) bool { return files[i] != bin && files[j] == bin })
	for _, rel := range files {
		dst := filepath.Join(to, rel)
		dir := to
		for _, part := range strings.Split(filepath.Dir(rel), string(filepath.Separator)) {
			if part == "." {
				continue
			}
			dir = filepath.Join(dir, part)
			st, e := os.Lstat(dir)
			switch {
			case os.IsNotExist(e):
				if e = os.Mkdir(dir, 0755); e != nil {
					return e
				}
			case e != nil:
				return e
			case !st.IsDir():
				return fmt.Errorf("%w: %s is in the way", errPackage, dir)
			}
		}
		if st, e := os.Lstat(dst); e == nil && !st.Mode().IsRegular() {
			return fmt.Errorf("%w: %s is in the way", errPackage, dst)
		}
		if e := os.Rename(filepath.Join(from, rel), dst); e != nil {
			return fmt.Errorf("update stopped at %s: %w", rel, e)
		}
	}
	return nil
}

// updateGame: g's release (found by checkUpdate) over the installed one.
func updateGame(ctx context.Context, root string, g game, progress func(int)) jobResult {
	c, e := newClient()
	if e == nil {
		e = install(ctx, c, root, g, progress, true)
	}
	if e != nil {
		if errors.Is(e, errAlreadyCurrent) || errors.Is(e, errUnknownVersion) {
			return jobResult{msg: e.Error()}
		}
		if errors.Is(e, errNotInstalled) {
			return jobResult{msg: "Not installed", err: e}
		}
		return jobResult{msg: installNote(e), err: fmt.Errorf("%s: %w", g.ID, e)}
	}
	if e = recordVersion(root, g); e != nil {
		return jobResult{msg: "Updated to " + g.Tag, err: e}
	}
	return jobResult{msg: "Updated to " + g.Tag}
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
		if name == "" || strings.ContainsAny(name, "\\:\x00") || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || name == ".." {
			return fmt.Errorf("%w: archive path %q", errPackage, name)
		}
		if !(name == prefix || strings.HasPrefix(name, prefix+"/")) {
			continue // beside the app's folder (README.txt, Source/, other apps'): not installed
		}
		key := strings.ToLower(name)
		if key == prefix+"/"+hubManifest || strings.HasPrefix(key, prefix+"/"+hubManifest+"/") {
			return fmt.Errorf("%w: reserved manifest path", errPackage)
		}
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
		if name == prefix+"/q2-"+id || name == prefix+"/run" || mode&0111 != 0 {
			perm = 0755 // the binary, and whatever the package marks executable (a launcher's program)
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
			return fmt.Errorf("%w: no %s in .%s", errPackage, n, id)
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
		if line == "takeover=1" { // it would replace the firmware at boot: not a hub's to install
			return fmt.Errorf("%w: takeover=1", errNotGame)
		}
		// root=1 is allowed, as the App Store allows it: started from the hub the game runs as
		// the hub's user all the same (host.go)
	}
	if !isGame {
		return errNotGame
	}
	exe, e := os.Open(filepath.Join(dir, "q2-"+id))
	if e != nil {
		return e
	}
	defer exe.Close()
	// a little-endian MIPS program, or a script that starts one (N64's launcher)
	var h [20]byte
	k, _ := io.ReadFull(exe, h[:])
	if k >= 2 && string(h[:2]) == "#!" {
		return nil
	}
	if k < 20 || string(h[:6]) != "\x7fELF\x01\x01" || h[18] != 8 || h[19] != 0 {
		return errNotQ2
	}
	return nil
}
