package main

// Hosting an emulator. The firmware knows only the hub: it sends the hub's
// input, reads the hub's /tmp files and TERMs the hub. So while an emulator
// runs, the hub stands in for the firmware towards it:
//
//   - every datagram goes on to /tmp/q2-<id>.input.sock as received;
//   - a game without gameview=1 ends on Return held 700 ms (TERM, then KILL
//     3 s on), as the firmware ends one;
//   - an audio=1 game gets the output device as its arguments: the hub
//     (audio=2) asks the firmware for the sound in /tmp/q2-emuhub.audio first
//     and gives it back when the game ends;
//   - the game's /tmp/q2-<id>.{dim,volume,audio,view,quit} are mirrored to the
//     hub's own, both ways, so .dim, the volume, an audio=2 game's handover and
//     gameview's Now Playing work through the hub;
//   - a TERM to the hub ends the game first.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	holdQuit  = 700 * time.Millisecond // the firmware's GAME_HOLD_MS
	killAfter = 3 * time.Second        // GAME_KILL_MS
	soundWait = 5 * time.Second        // the firmware answers an .audio request within ADDON_POLL_MS
)

var mirrored = []string{"dim", "volume", "audio", "view", "quit"}

func hubFile(ext string) string          { return filepath.Join(tmpDir, "q2-"+hubID+"."+ext) }
func gameFile(id, ext string) string     { return filepath.Join(tmpDir, "q2-"+id+"."+ext) }
func gameSocket(id string) string        { return gameFile(id, "input.sock") }
func gameDir(root string, g game) string { return filepath.Join(root, "."+g.ID) }

const hubManifest = "q2app.emuhub"

func gameManifest(dir string) string {
	public := filepath.Join(dir, "q2app")
	if _, err := os.Lstat(public); !os.IsNotExist(err) {
		return public
	}
	return filepath.Join(dir, hubManifest)
}

// Keep the emulator at its original path for packages that hard-code it.
// Q2 Pod registers only the public manifest in that directory.
func makeManifestPrivate(dir string) error {
	public := filepath.Join(dir, "q2app")
	info, err := os.Lstat(public)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: invalid q2app", errPackage)
	}
	m, err := readManifest(public)
	if err != nil {
		return err
	}
	if !m.game || m.takeover {
		return errNotGame
	}
	private := filepath.Join(dir, hubManifest)
	if info, err := os.Lstat(private); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%w: invalid %s", errPackage, hubManifest)
	}
	return os.Rename(public, private)
}

type manifest struct {
	takeover bool
	name     string
	game     bool
	audio    int
	gameview bool
	root     bool
}

func readManifest(path string) (manifest, error) {
	var m manifest
	f, e := os.Open(path)
	if e != nil {
		return m, e
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(s.Text()), "=")
		if !ok {
			continue
		}
		switch k {
		case "name":
			m.name = v
		case "game":
			m.game = v == "1"
		case "audio":
			m.audio, _ = strconv.Atoi(v)
		case "gameview":
			m.gameview = v == "1"
		case "takeover":
			m.takeover = v == "1"
		case "root":
			m.root = v == "1"
		}
	}
	return m, s.Err()
}

// fileState is a small /tmp file as last seen: there or not, and its text.
type fileState struct {
	ok   bool
	data string
}

func readState(p string) fileState {
	f, e := os.Open(p)
	if e != nil {
		return fileState{}
	}
	defer f.Close()
	b := make([]byte, 256)
	n, _ := f.Read(b)
	return fileState{true, string(b[:n])}
}

// writeState makes p match s; a write replaces the file whole, as the firmware's do.
func writeState(p string, s fileState) {
	if !s.ok {
		os.Remove(p)
		return
	}
	tmp := filepath.Join(filepath.Dir(p), "."+filepath.Base(p)+".hub")
	if os.WriteFile(tmp, []byte(s.data), 0644) == nil {
		if os.Rename(tmp, p) != nil {
			os.Remove(tmp)
		}
	}
}

// mirror keeps a game's file and the hub's alike: whichever side changed
// since the last look is copied to the other, the game's first.
type mirror struct {
	game, hub    string
	lastG, lastH fileState
}

func (m *mirror) step() {
	g, h := readState(m.game), readState(m.hub)
	switch {
	case g != m.lastG:
		writeState(m.hub, g)
		h = g
	case h != m.lastH:
		writeState(m.game, h)
		g = h
	}
	m.lastG, m.lastH = g, h
}

type child struct {
	g         game
	m         manifest
	cmd       *exec.Cmd
	done      chan error
	sock      string
	mirrors   []*mirror
	down      map[int]bool // keys held, eaten at the end
	holdAt    time.Time    // Return's down, for a game without gameview
	termAt    time.Time
	killed    bool
	tookSound bool
}

// takeSound asks the firmware for the sound (an audio=2 game's request) and
// returns its answer, the output device's arguments: "plughw:0,0",
// "plug:bluealsa 40", "usb h40".
func takeSound(wait time.Duration) ([]string, error) {
	p := hubFile("audio")
	if f := strings.Fields(readState(p).data); len(f) > 0 && f[0] != "game" && f[0] != "music" {
		return f, nil
	} else if len(f) == 0 || f[0] != "game" {
		writeState(p, fileState{true, "game\n"})
	}
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		s := readState(p)
		if !s.ok {
			continue
		}
		if f := strings.Fields(s.data); len(f) > 0 && f[0] != "game" && f[0] != "music" {
			return f, nil
		}
	}
	writeState(p, fileState{true, "music\n"}) // withdraw it
	return nil, errors.New("the firmware gave no sound")
}

// giveSound hands the sound back if the hub holds it or asked for it.
func giveSound() {
	p := hubFile("audio")
	if s := readState(p); s.ok && strings.TrimSpace(s.data) != "music" {
		writeState(p, fileState{true, "music\n"})
	}
}

func startChild(root string, g game) (*child, error) {
	dir := gameDir(root, g)
	m, e := readManifest(gameManifest(dir))
	if e != nil {
		return nil, e
	}
	if !m.game {
		return nil, errors.New("not a card game")
	}
	for _, ext := range mirrored { // an earlier run's
		os.Remove(gameFile(g.ID, ext))
		if ext != "audio" {
			os.Remove(hubFile(ext))
		}
	}
	c := &child{g: g, m: m, sock: gameSocket(g.ID), down: map[int]bool{}, done: make(chan error, 1)}
	var args []string
	if m.audio == 1 {
		if !hasCap("audio2") {
			return nil, errors.New("needs a newer Q2 Pod for sound")
		}
		if args, e = takeSound(soundWait); e != nil {
			return nil, e
		}
		c.tookSound = true
	}
	for _, ext := range mirrored {
		if ext == "audio" && m.audio != 2 || (ext == "view" || ext == "quit") && !m.gameview {
			continue
		}
		c.mirrors = append(c.mirrors, &mirror{game: gameFile(g.ID, ext), hub: hubFile(ext)})
	}
	if m.root {
		fmt.Fprintf(os.Stderr, "q2-emuhub: %s asks for root=1; it runs as the hub does\n", g.ID)
	}
	bin := filepath.Join(dir, "q2-"+g.ID)
	c.cmd = exec.Command(bin, args...)
	c.cmd.Dir = dir
	c.cmd.Stdout, c.cmd.Stderr = os.Stdout, os.Stderr
	for _, kv := range os.Environ() { // a screen row's variables are the hub's run's, not the game's
		if !strings.HasPrefix(kv, "Q2_URI=") && !strings.HasPrefix(kv, "Q2_CONTEXT=") {
			c.cmd.Env = append(c.cmd.Env, kv)
		}
	}
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM} // the hub KILLed: the game still ends
	if e = c.cmd.Start(); e != nil {
		if c.tookSound {
			giveSound()
		}
		return nil, e
	}
	go func() { c.done <- c.cmd.Wait() }()
	return c, nil
}

// event: one datagram, passed on.
func (c *child) event(in *input, ev event) {
	if ev.kind == 'k' {
		if ev.act == 'd' {
			if ev.code == keyReturn && !c.down[keyReturn] {
				c.holdAt = time.Now()
			}
			c.down[ev.code] = true
		} else {
			delete(c.down, ev.code)
			if ev.code == keyReturn {
				c.holdAt = time.Time{}
			}
		}
	}
	in.forward(c.sock, ev.raw)
}

// tick: the mirrors, Return's hold, the KILL after a TERM.
func (c *child) tick(now time.Time) {
	for _, m := range c.mirrors {
		m.step()
	}
	if !c.m.gameview && !c.holdAt.IsZero() && now.Sub(c.holdAt) >= holdQuit {
		c.holdAt = time.Time{}
		c.term(now)
	}
	if !c.termAt.IsZero() && !c.killed && now.Sub(c.termAt) >= killAfter {
		c.killed = true
		c.cmd.Process.Kill()
	}
}

func (c *child) term(now time.Time) {
	if c.termAt.IsZero() {
		c.termAt = now
		c.cmd.Process.Signal(syscall.SIGTERM)
	}
}

// end tidies up after the game has gone: the sound back, the panel's dim and
// Now Playing given up, the files gone.
func (c *child) end() {
	for _, m := range c.mirrors {
		m.step() // a last request, such as "music"
	}
	giveSound()
	for _, ext := range mirrored {
		os.Remove(gameFile(c.g.ID, ext))
		if ext != "audio" {
			os.Remove(hubFile(ext))
		}
	}
	os.Remove(c.sock)
}

// stop ends the game for the hub's own end: TERM, a wait, KILL.
func (c *child) stop() {
	c.term(time.Now())
	select {
	case <-c.done:
	case <-time.After(killAfter - 500*time.Millisecond): // within the firmware's KILL of the hub
		c.cmd.Process.Kill()
		<-c.done
	}
	c.end()
}

// exitNote: what to tell after the game's end; nothing for a clean exit or a signal.
func exitNote(e error) string {
	var x *exec.ExitError
	if errors.As(e, &x) {
		if st, ok := x.Sys().(syscall.WaitStatus); ok && st.Signaled() {
			return ""
		}
		return fmt.Sprintf("Exited with error %d", x.ExitCode())
	}
	if e != nil {
		return "It stopped unexpectedly"
	}
	return ""
}
