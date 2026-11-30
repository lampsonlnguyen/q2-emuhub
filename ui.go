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
	fresh string // a console whose install, update or removal is done: its update finding goes
}

// sheet is a pop-up: a title and rows, each row's action (nil closes it).
type sheet struct {
	title string
	rows  []string
	acts  []func()
	sel   int
}

type row struct {
	label string
	act   func()
}

// autoCheck: the hub looks for updates as it opens; tests turn it off.
var autoCheck = true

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
	minute   int
	st       status                 // the bar's battery and Wi-Fi
	restAt   time.Time              // when the shelf came to rest: the chosen GIF plays from there
	shown    *image.RGBA            // the GIF frame last shown
	stAt     time.Time              // when it was read
	sheet    *sheet                 // an open pop-up: the menu, or a question
	updates  map[string]checkResult // the update check's findings, by console
	checks   chan checkResult       // the update check's, as each arrives
	stop     chan struct{}          // closed as the hub ends: the update check stops
	job      *job
	child    *child
	msg      string
	msgUntil time.Time
	eat      map[int]bool // keys held through an emulator's end: their repeats and release
	wheel    int
	touch    struct {
		down      bool
		menu      bool // it began on the menu button
		x0, x, y0 int
	}
	seenAt time.Time
	quit   bool
	sig    chan os.Signal
	probe  chan func() // tests: run inside the loop
}

func newHub(root string, gs []game, scr screen, in *input) *hub {
	idx := loadSelection(root, gs)
	return &hub{root: root, gs: gs, scr: scr, in: in, idx: idx, target: idx, pos: float64(idx), st: readStatus(), stAt: time.Now(), theme: parseTheme(os.Getenv("Q2_POPUP")), eat: map[int]bool{}, sig: make(chan os.Signal, 1), probe: make(chan func()),
		updates: map[string]checkResult{}, checks: make(chan checkResult), stop: make(chan struct{})}
}

func (h *hub) run() error {
	signal.Notify(h.sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(h.sig)
	defer saveSelection(h.root, h.gs[h.idx].ID)
	defer close(h.stop)
	h.draw()
	if autoCheck {
		go h.checkAll()
	}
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
		case r := <-h.checks:
			h.updates[r.id] = r
			h.dirty = true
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
	case h.sheet != nil:
		v.ask, v.rows, v.askSel = h.sheet.title, h.sheet.rows, h.sheet.sel
	}
	if g := h.gs[h.idx]; h.updates[g.ID].newer && installed(h.root, g) {
		v.menuDot = true
		if v.status == "" {
			v.status = "Update available: " + h.updates[g.ID].latest.Tag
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
		h.sheet == nil && !now.Before(h.restAt) && !now.Before(h.msgUntil) && artOf(h.root, h.gs[h.idx]).animated()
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
	if h.sheet != nil {
		h.onSheet(ev)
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

// onSheet: the open pop-up. The wheel and Previous/Next move through its
// rows, Centre or a tap on a row picks one, Return or a tap outside closes it.
func (h *hub) onSheet(ev event) {
	sh := h.sheet
	step := func(d int) {
		sh.sel = min(max(sh.sel+d, 0), len(sh.rows)-1)
		h.draw()
	}
	switch ev.kind {
	case 'k':
		switch {
		case ev.act == 'd' && ev.code == keyPrev:
			step(-1)
		case ev.act == 'd' && ev.code == keyNext:
			step(1)
		case ev.act == 'u' && ev.code == keyCentre:
			h.pick(sh.sel)
		case ev.act == 'u' && ev.code == keyReturn:
			h.closeSheet()
		}
	case 'w':
		h.wheel += ev.code
		for ; h.wheel >= wheelStep; h.wheel -= wheelStep { // anticlockwise: up
			step(-1)
		}
		for ; h.wheel <= -wheelStep; h.wheel += wheelStep {
			step(1)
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
			if r := rowAt(&h.theme, len(sh.rows), ev.x, ev.y); r >= 0 {
				h.pick(r)
			} else {
				h.closeSheet()
			}
		}
	}
}

// openSheet shows a pop-up of rows, sel chosen first.
func (h *hub) openSheet(title string, sel int, rows ...row) {
	sh := &sheet{title: title, sel: sel}
	for _, r := range rows {
		sh.rows, sh.acts = append(sh.rows, r.label), append(sh.acts, r.act)
	}
	h.sheet, h.wheel = sh, 0
	h.draw()
}

func (h *hub) closeSheet() {
	h.sheet = nil
	h.draw()
}

// pick: row i's action, the sheet closed first (an action may open another).
func (h *hub) pick(i int) {
	act := h.sheet.acts[i]
	h.sheet = nil
	if act != nil {
		act()
	}
	h.draw()
}

// openMenu: the menu button's pop-up for the chosen console: its update when a
// newer release is out, Uninstall, or Install; and Cancel.
func (h *hub) openMenu() {
	if h.job != nil || h.anim.kind != animNone {
		return
	}
	g := h.gs[h.idx]
	var rows []row
	switch {
	case installed(h.root, g):
		if r := h.updates[g.ID]; r.latest != nil {
			label := "Update to " + r.latest.Tag
			if !r.newer { // its installed version isn't on record (the App Store's, or by hand)
				label = "Get latest: " + r.latest.Tag
			}
			latest := *r.latest
			rows = append(rows, row{label, func() { h.updateJob(latest) }})
		}
		rows = append(rows, row{"Uninstall", func() {
			h.openSheet("Uninstall "+g.Name+"?", 1, // Cancel first: a deletion is never one press away
				row{"Delete app and data", func() { h.uninstallJob(g) }}, row{"Cancel", nil})
		}})
	case g.Repo != "":
		rows = append(rows, row{"Install", func() { h.installJob(g) }})
	}
	rows = append(rows, row{"Cancel", nil})
	h.openSheet(g.Name, 0, rows...)
}

// onTouch: a finger on the shelf drags it, and it settles on the nearest
// console as the finger lifts; a swipe moves one at least. A tap on the chosen
// console picks it, on either side moves to that side.
func (h *hub) onTouch(ev event) {
	t := &h.touch
	switch ev.act {
	case 'd':
		t.down, t.x0, t.x, t.y0 = true, ev.x, ev.x, ev.y
		t.menu = menuHit(&h.theme, ev.x, ev.y)
	case 'm':
		if !t.down || h.job != nil || t.menu {
			return
		}
		t.x = ev.x
		if !h.drag.on && abs(t.x-t.x0) > dragPx && t.y0 < plankBottom {
			h.drag.on, h.drag.from = true, h.pos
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
		if t.menu { // the menu button: a tap that ends on it opens the menu
			t.menu = false
			if menuHit(&h.theme, ev.x, ev.y) {
				h.openMenu()
			}
			return
		}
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
	h.sheet = nil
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
	case h.sheet != nil:
		h.closeSheet()
	default:
		h.quit = true
	}
}

// choose: Centre on the shelf. An installed emulator starts; one not
// installed asks to install it.
func (h *hub) choose() {
	if h.job != nil {
		return
	}
	g := h.gs[h.idx]
	switch {
	case installed(h.root, g):
		h.anim.kind, h.anim.start, h.anim.g = animLaunch, time.Now(), g
		askSound(h.root, g)
		h.pos, h.vel = float64(h.target), 0 // settled under it
		h.draw()
	case g.Repo == "":
		h.say("No release yet")
	default:
		h.openSheet("Install "+g.Name+"?", 0, row{"Install", func() { h.installJob(g) }}, row{"Cancel", nil})
	}
}

func (h *hub) installJob(g game) {
	h.startJob("Downloading", true, func(ctx context.Context, progress func(int)) jobResult {
		r := installGame(ctx, h.root, g, progress)
		r.fresh = g.ID
		return r
	})
}

func (h *hub) updateJob(latest game) {
	h.startJob("Updating", true, func(ctx context.Context, progress func(int)) jobResult {
		r := updateGame(ctx, h.root, latest, progress)
		if r.err == nil {
			r.fresh = latest.ID
		}
		return r
	})
}

func (h *hub) uninstallJob(g game) {
	h.startJob("Uninstalling", false, func(ctx context.Context, _ func(int)) jobResult {
		if e := uninstallGame(ctx, h.root, g); e != nil {
			return jobResult{msg: "Uninstall failed", err: e}
		}
		return jobResult{msg: "Uninstalled", fresh: g.ID}
	})
}

// checkAll looks for each installed emulator's newest release, one after
// another, as the hub opens; what it finds marks the menu button.
func (h *hub) checkAll() {
	select { // the shelf first
	case <-time.After(1500 * time.Millisecond):
	case <-h.stop:
		return
	}
	for _, g := range h.gs {
		if g.Repo == "" || !installed(h.root, g) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		r := checkRelease(ctx, h.root, g)
		cancel()
		select {
		case h.checks <- r:
		case <-h.stop:
			return
		}
	}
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
	if r.fresh != "" { // installed, updated or gone: nothing to update now
		delete(h.updates, r.fresh)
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
