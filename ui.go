package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	wheelStep = 34 // raw travel a carousel step: about six a turn (200)
	swipePx   = 40 // a touch that moves this far sideways is a swipe
	msgTime   = 2200 * time.Millisecond
	seenEvery = 20 * time.Second // the firmware ends an idle game after 2 min

	playHold   = 700 * time.Millisecond // Play/Pause held this long: uninstall
	frameEvery = 33 * time.Millisecond  // about 30 frames a second while anything moves
	springW    = 17.0                   // the shelf's spring, rad/s: critically damped
	dragPx     = 6                      // a touch that moves this far drags the shelf
	launchTime = 560 * time.Millisecond
	launchRise = 0.42 // of it, the console rising; the rest, the screen switching over
	openTime   = 380 * time.Millisecond
)

// What plays over the shelf.
const (
	animNone   = iota
	animLaunch // the chosen console rises, the screen collapses, then the emulator
	animOpen   // the screen opens again after one
)

type jobResult struct {
	msg   string
	err   error
	offer *game // an update check's newer release: asked about, not just told
}

// What a question asks.
const (
	askInstall = iota
	askUninstall
	askUpdate
)

// job is an install or a release check, run off the UI loop.
type job struct {
	label    string
	download bool
	pct      int
	cancel   context.CancelFunc
	progress chan int
	done     chan jobResult
}

type hub struct {
	root string
	gs   []game
	scr  screen
	in   *input

	theme    theme
	idx      int     // the chosen console: target, wrapped
	target   int     // the shelf's goal, unwrapped
	pos, vel float64 // where the shelf is, and how fast it goes
	dirty    bool    // a frame is due
	anim     struct {
		kind  int
		start time.Time
		g     game
		note  string // a message once the screen is open
	}
	drag struct {
		on   bool
		from float64
	}
	minute    int
	st        status      // the bar's battery and Wi-Fi
	restAt    time.Time   // when the shelf came to rest: the chosen GIF plays from there
	shown     *image.RGBA // the GIF frame last shown
	stAt      time.Time   // when it was read
	confirm   bool
	askKind   int       // what the open question asks (confirm): askInstall, askUninstall, askUpdate
	pending   game      // the release an update question offers
	playDown  time.Time // Play/Pause's first press, while it is held (its repeats don't move it)
	playFired bool      // the hold has opened its question: the release does nothing more
	askSel    int       // the question's chosen row: 0 Install, 1 Cancel
	job       *job
	child     *child
	msg       string
	msgUntil  time.Time
	eat       map[int]bool // keys held through an emulator's end: their repeats and release
	wheel     int
	touch     struct {
		down      bool
		x0, x, y0 int
	}
	seenAt time.Time
	quit   bool
	sig    chan os.Signal
	probe  chan func() // tests: run inside the loop
}

func newHub(root string, gs []game, scr screen, in *input) *hub {
	idx := loadSelection(root, gs)
	return &hub{root: root, gs: gs, scr: scr, in: in, idx: idx, target: idx, pos: float64(idx), st: readStatus(), stAt: time.Now(), theme: parseTheme(os.Getenv("Q2_POPUP")), eat: map[int]bool{}, sig: make(chan os.Signal, 1), probe: make(chan func())}
}

func (h *hub) run() error {
	signal.Notify(h.sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(h.sig)
	defer saveSelection(h.root, h.gs[h.idx].ID)
	h.draw()
	ticker := time.NewTicker(frameEvery)
	defer ticker.Stop()
	for !h.quit {
		var progress chan int
		var jobDone chan jobResult
		var childDone chan error
		if h.job != nil {
			progress, jobDone = h.job.progress, h.job.done
		}
		if h.child != nil {
			childDone = h.child.done
		}
		select {
		case ev := <-h.in.events:
			h.onEvent(ev)
		case e := <-h.in.errs:
			h.shutdown()
			return e
		case <-h.sig:
			h.shutdown()
			return nil
		case now := <-ticker.C:
			h.tick(now)
		case p := <-progress:
			h.job.pct = p
			h.draw()
		case r := <-jobDone:
			h.jobEnded(r)
		case e := <-childDone:
			h.childEnded(e)
		case f := <-h.probe:
			f()
		}
	}
	h.shutdown()
	return nil
}

func (h *hub) shutdown() {
	if h.job != nil {
		h.job.cancel()
		<-h.job.done
		h.job = nil
	}
	if h.child != nil {
		h.child.stop()
		h.child = nil
	}
}

func (h *hub) draw() {
	if h.child != nil {
		return
	}
	h.present(0)
}

func (h *hub) present(offset int) {
	now := time.Now()
	v := view{idx: h.idx, pos: h.pos, moving: h.pos != float64(h.target), progress: -1, now: now, st: h.st}
	h.dirty, h.minute = false, now.Minute()
	switch h.anim.kind {
	case animLaunch:
		u := float64(now.Sub(h.anim.start)) / float64(launchTime)
		v.launch = ease(math.Min(u/launchRise, 1))
		if u > launchRise {
			v.crt = math.Min((u-launchRise)/(1-launchRise), 1)
		}
	case animOpen:
		v.crt = 1 - math.Min(float64(now.Sub(h.anim.start))/float64(openTime), 1)
	}
	switch {
	case h.job != nil:
		v.status = h.job.label
		if h.job.download {
			v.status = fmt.Sprintf("%s %d%%", h.job.label, h.job.pct)
			v.progress = h.job.pct
		}
	case h.confirm:
		g := h.gs[h.idx]
		v.askSel = h.askSel
		switch h.askKind {
		case askUninstall:
			v.ask, v.askYes = "Uninstall "+g.Name+"?", "Delete app and data"
		case askUpdate:
			v.ask, v.askYes = "Update "+g.Name+"?", "Update to "+h.pending.Tag
		default:
			v.ask, v.askYes = "Install "+g.Name+"?", "Install"
		}
	}
	if time.Now().Before(h.msgUntil) {
		v.msg = h.msg
	}
	h.shown = nil
	if h.animating(now) {
		v.animate, v.animT = true, now.Sub(h.restAt)
		h.shown = artOf(h.root, h.gs[h.idx]).frameAt(v.animT)
	}
	if e := h.scr.present(frame(h.root, h.gs, v, &h.theme)); e != nil {
		log.Print(e)
	}
}

func (h *hub) say(msg string) {
	h.msg, h.msgUntil = msg, time.Now().Add(msgTime)
	h.draw()
}

// ease: slow out of rest, slow into it.
func ease(u float64) float64 { return u * u * (3 - 2*u) }

func (h *hub) tick(now time.Time) {
	if h.child != nil {
		h.child.tick(now)
		return
	}
	h.stepSpring(now)
	switch h.anim.kind {
	case animLaunch:
		h.dirty = true
		if now.Sub(h.anim.start) >= launchTime {
			// The last of it, black, drawn while the launch is still under way (present draws the
			// switch-over from it): the screen stays black until the emulator's first frame, as
			// the hub draws nothing more while it runs.
			h.present(0)
			h.anim.kind = animNone
			h.launch(h.anim.g)
			return
		}
	case animOpen:
		h.dirty = true
		if now.Sub(h.anim.start) >= openTime {
			h.anim.kind = animNone
			if h.anim.note != "" {
				h.say(h.anim.note)
				h.anim.note = ""
			}
		}
	}
	if h.msg != "" && !now.Before(h.msgUntil) {
		h.msg = ""
		h.dirty = true
	}
	if h.animating(now) {
		a := artOf(h.root, h.gs[h.idx])
		if h.shown == nil {
			h.restAt = now // it has just become ready: from its first frame
		}
		if a.frameAt(now.Sub(h.restAt)) != h.shown {
			h.dirty = true
		}
	}
	// Play/Pause held: the uninstall question opens at the hold's time, the button still down
	if !h.playDown.IsZero() && !h.playFired && now.Sub(h.playDown) >= playHold {
		h.playFired = true
		if h.job == nil && !h.confirm && installed(h.root, h.gs[h.idx]) {
			h.ask(askUninstall, 1) // Cancel first: a deletion is never one press away
		}
	}
	if now.Minute() != h.minute { // the clock turns
		h.dirty = true
	}
	if now.Sub(h.stAt) >= statusRead {
		h.stAt = now
		if st := readStatus(); st != h.st {
			h.st, h.dirty = st, true
		}
	}
	if h.dirty {
		h.draw()
	} else {
		h.warm()
	}
	if h.job != nil && now.Sub(h.seenAt) >= seenEvery { // a long download is not an idle game
		h.seenAt = now
		touchSeen(now)
	}
}

// animating: the chosen console's GIF plays now: the shelf rests and nothing
// covers it (a pop-up's draw is too dear to repeat each frame here).
func (h *hub) animating(now time.Time) bool {
	return h.child == nil && h.anim.kind == animNone && !h.drag.on && h.pos == float64(h.target) &&
		!h.confirm && !now.Before(h.restAt) && !now.Before(h.msgUntil) && artOf(h.root, h.gs[h.idx]).animated()
}

// stepSpring moves the shelf towards its target, critically damped, unless a
// finger holds it.
func (h *hub) stepSpring(now time.Time) {
	t := float64(h.target)
	if h.drag.on || (h.pos == t && h.vel == 0) {
		return
	}
	dt := frameEvery.Seconds()
	for step := 0; step < 4; step++ {
		a := -springW*springW*(h.pos-t) - 2*springW*h.vel
		h.vel += a * dt / 4
		h.pos += h.vel * dt / 4
	}
	if math.Abs(h.pos-t) < 0.004 && math.Abs(h.vel) < 0.03 {
		h.pos, h.vel = t, 0
		h.restAt = now
	}
	h.dirty = true
}

// warm makes one console size ahead of need while nothing moves.
func (h *hub) warm() {
	if artOf(h.root, h.gs[h.idx]).warm() { // the chosen console's first: its GIF plays sooner
		return
	}
	for _, g := range h.gs { // the others' sizes; their animations wait until they are chosen
		if a := artOf(h.root, g); a.warmLevels() {
			return
		}
	}
}

func touchSeen(now time.Time) {
	if f, e := os.OpenFile(seenFile, os.O_WRONLY|os.O_CREATE, 0644); e == nil {
		f.Close()
		os.Chtimes(seenFile, now, now)
	}
}

func (h *hub) onEvent(ev event) {
	if h.child != nil {
		h.child.event(h.in, ev)
		return
	}
	if h.anim.kind == animLaunch { // the switch-over is under way
		return
	}
	if ev.kind == 'k' && h.eat[ev.code] {
		if ev.act == 'u' {
			delete(h.eat, ev.code)
		}
		return
	}
	if ev.kind == 'k' && ev.code == keyPlay { // a press checks for an update; a hold uninstalls
		if ev.act == 'd' {
			if h.playDown.IsZero() { // the first press, not the firmware's repeats while held
				h.playDown, h.playFired = time.Now(), false
			}
			return
		}
		pressed := !h.playDown.IsZero() && !h.playFired
		h.playDown, h.playFired = time.Time{}, false
		if pressed && !h.confirm {
			h.check()
		}
		return
	}
	if h.confirm {
		h.onAsk(ev)
		return
	}
	switch ev.kind {
	case 'k':
		if ev.act == 'd' {
			switch ev.code {
			case keyPrev:
				h.move(-1)
			case keyNext:
				h.move(1)
			}
			return
		}
		switch ev.code { // on release, so the release reaches no emulator
		case keyCentre:
			h.choose()
		case keyReturn:
			h.back()
		}
	case 'w':
		h.wheel += ev.code
		for h.wheel >= wheelStep { // rising anticlockwise: back
			h.wheel -= wheelStep
			h.move(-1)
		}
		for h.wheel <= -wheelStep {
			h.wheel += wheelStep
			h.move(1)
		}
	case 't':
		h.onTouch(ev)
	}
}

// onAsk: the install question, a pop-up of Install and Cancel. The wheel and
// Previous/Next choose, Centre or a tap on a row picks, Return or a tap
// outside cancels.
func (h *hub) onAsk(ev event) {
	pick := func(sel int) {
		if sel == 0 {
			h.choose()
		} else {
			h.back()
		}
	}
	switch ev.kind {
	case 'k':
		switch {
		case ev.act == 'd' && (ev.code == keyPrev || ev.code == keyNext):
			h.askSel = map[int]int{keyPrev: 0, keyNext: 1}[ev.code]
			h.draw()
		case ev.act == 'u' && ev.code == keyCentre:
			pick(h.askSel)
		case ev.act == 'u' && ev.code == keyReturn:
			h.back()
		}
	case 'w':
		h.wheel += ev.code
		if h.wheel >= wheelStep || h.wheel <= -wheelStep {
			if h.wheel > 0 {
				h.askSel = 0
			} else {
				h.askSel = 1
			}
			h.wheel = 0
			h.draw()
		}
	case 't':
		t := &h.touch
		switch ev.act {
		case 'd':
			t.down, t.x0, t.x, t.y0 = true, ev.x, ev.x, ev.y
		case 'u':
			if !t.down {
				return
			}
			t.down = false
			if r := askRowAt(&h.theme, ev.x, ev.y); r >= 0 {
				pick(r)
			} else {
				h.back()
			}
		}
	}
}

// onTouch: a finger on the shelf drags it, and it settles on the nearest
// console as the finger lifts; a swipe moves one at least. A tap on the chosen
// console picks it, on either side moves to that side.
func (h *hub) onTouch(ev event) {
	t := &h.touch
	switch ev.act {
	case 'd':
		t.down, t.x0, t.x, t.y0 = true, ev.x, ev.x, ev.y
	case 'm':
		if !t.down || h.job != nil {
			return
		}
		t.x = ev.x
		if !h.drag.on && abs(t.x-t.x0) > dragPx && t.y0 < plankBottom {
			h.drag.on, h.drag.from, h.confirm = true, h.pos, false
		}
		if h.drag.on {
			h.pos, h.vel = h.drag.from-float64(t.x-t.x0)/spacing, 0
			h.dirty = true
		}
	case 'u':
		if !t.down { // a touch that began under an emulator
			return
		}
		t.down = false
		dx := ev.x - t.x0
		if h.drag.on {
			h.drag.on = false
			goal := int(math.Round(h.pos))
			if from := int(math.Round(h.drag.from)); goal == from && abs(dx) > swipePx {
				goal = from - sign(dx)
			}
			h.moveTo(goal)
			return
		}
		switch {
		case dx > swipePx:
			h.move(-1)
		case dx < -swipePx:
			h.move(1)
		case t.y0 > plankBottom:
		case ev.x < viewW/2-artW/2:
			h.move(-1)
		case ev.x > viewW/2+artW/2:
			h.move(1)
		default:
			h.choose()
		}
	}
}

func sign(x int) int {
	if x < 0 {
		return -1
	}
	return 1
}

// move: the shelf on by d consoles; the spring carries it there.
func (h *hub) move(d int) { h.moveTo(h.target + d) }

func (h *hub) moveTo(target int) {
	if h.job != nil {
		return
	}
	h.confirm, h.askKind = false, askInstall
	n := len(h.gs)
	h.target = target
	h.idx = ((target % n) + n) % n
	for j, g := range h.gs { // only the chosen console keeps an animation's frames
		if j != h.idx {
			artOf(h.root, g).drop()
		}
	}
	if math.Abs(h.pos-float64(target)) > float64(n) { // a long way round: keep it short
		h.pos = float64(target) + math.Mod(h.pos-float64(target), float64(n))
	}
	h.dirty = true
	h.draw()
}

func (h *hub) back() {
	switch {
	case h.job != nil:
		h.job.cancel()
	case h.confirm:
		h.confirm, h.askKind = false, askInstall
		h.draw()
	default:
		h.quit = true
	}
}

func (h *hub) choose() {
	if h.job != nil {
		return
	}
	g := h.gs[h.idx]
	if h.confirm && h.askKind == askUpdate {
		h.confirm, h.askKind = false, askInstall
		p := h.pending
		h.startJob("Updating", true, func(ctx context.Context, progress func(int)) jobResult {
			return updateGame(ctx, h.root, p, progress)
		})
		return
	}
	if h.confirm && h.askKind == askUninstall {
		h.confirm, h.askKind = false, askInstall
		h.startJob("Uninstalling", false, func(ctx context.Context, _ func(int)) jobResult {
			if e := uninstallGame(ctx, h.root, g); e != nil {
				return jobResult{msg: "Uninstall failed", err: e}
			}
			return jobResult{msg: "Uninstalled"}
		})
		return
	}
	switch {
	case installed(h.root, g):
		h.confirm = false
		h.anim.kind, h.anim.start, h.anim.g = animLaunch, time.Now(), g
		askSound(h.root, g)
		h.pos, h.vel = float64(h.target), 0 // settled under it
		h.draw()
	case g.Repo == "":
		h.say("No release yet")
	case !h.confirm:
		h.ask(askInstall, 0)
	default:
		h.confirm = false
		h.startJob("Downloading", true, func(ctx context.Context, progress func(int)) jobResult {
			return installGame(ctx, h.root, g, progress)
		})
	}
}

func (h *hub) check() {
	if h.job != nil || h.confirm {
		return
	}
	g := h.gs[h.idx]
	h.startJob("Checking for updates", false, func(ctx context.Context, _ func(int)) jobResult {
		return checkUpdate(ctx, h.root, g)
	})
}

// ask opens a question of kind, sel its first chosen row.
func (h *hub) ask(kind, sel int) {
	h.confirm, h.askKind, h.askSel, h.wheel = true, kind, sel, 0
	h.draw()
}

func (h *hub) startJob(label string, download bool, run func(context.Context, func(int)) jobResult) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	j := &job{label: label, download: download, cancel: cancel, progress: make(chan int, 1), done: make(chan jobResult, 1)}
	h.job, h.seenAt = j, time.Now()
	go func() {
		defer cancel()
		j.done <- run(ctx, func(p int) {
			select {
			case <-j.progress: // only the latest counts
			default:
			}
			j.progress <- p
		})
	}()
	h.draw()
}

func (h *hub) jobEnded(r jobResult) {
	h.job = nil
	if r.err != nil {
		log.Print(r.err)
	}
	if r.offer != nil && r.offer.ID == h.gs[h.idx].ID { // a newer release: ask
		h.pending = *r.offer
		h.ask(askUpdate, 0)
		return
	}
	h.say(r.msg)
}

func (h *hub) launch(g game) {
	saveSelection(h.root, g.ID)
	c, e := startChild(h.root, g)
	if e != nil {
		log.Printf("%s: %v", g.ID, e)
		giveSound() // asked ahead for a game that didn't start
		h.anim.kind, h.anim.start, h.anim.note = animOpen, time.Now(), launchNote(e)
		h.draw()
		return
	}
	h.child = c
}

func launchNote(e error) string {
	switch e.Error() {
	case "needs a newer Q2 Pod for sound":
		return "Update Q2 Pod for sound"
	case "the firmware gave no sound":
		return "Sound unavailable"
	case "not a card game":
		return "Not a Q2 card game"
	}
	return "It couldn't start"
}

func (h *hub) childEnded(e error) {
	c := h.child
	h.child = nil
	c.end()
	for k := range c.down { // their repeats and release are no carousel's
		h.eat[k] = true
	}
	h.touch.down = false
	h.wheel = 0
	if err := h.scr.refresh(); err != nil {
		log.Print(err)
	}
	h.anim.kind, h.anim.start, h.anim.note = animOpen, time.Now(), ""
	if note := exitNote(e); note != "" {
		log.Printf("%s: %v", c.g.ID, e)
		h.anim.note = note
	}
	h.draw()
}
