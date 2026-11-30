package main

import (
	"context"
	"fmt"
	"log"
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
)

type jobResult struct {
	msg string
	err error
}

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
	idx      int
	confirm  bool
	uninstall bool
	playDown time.Time
	askSel   int // the question's chosen row: 0 Install, 1 Cancel
	job      *job
	child    *child
	msg      string
	msgUntil time.Time
	eat      map[int]bool // keys held through an emulator's end: their repeats and release
	wheel    int
	touch    struct {
		down      bool
		x0, x, y0 int
	}
	seenAt time.Time
	quit   bool
	sig    chan os.Signal
	probe  chan func() // tests: run inside the loop
}

func newHub(root string, gs []game, scr screen, in *input) *hub {
	return &hub{root: root, gs: gs, scr: scr, in: in, idx: loadSelection(root, gs), theme: parseTheme(os.Getenv("Q2_POPUP")), eat: map[int]bool{}, sig: make(chan os.Signal, 1), probe: make(chan func())}
}

func (h *hub) run() error {
	signal.Notify(h.sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(h.sig)
	defer saveSelection(h.root, h.gs[h.idx].ID)
	h.draw()
	ticker := time.NewTicker(50 * time.Millisecond)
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
	v := view{idx: h.idx, offset: offset, progress: -1}
	switch {
	case h.job != nil:
		v.status = h.job.label
		if h.job.download {
			v.status = fmt.Sprintf("%s %d%%", h.job.label, h.job.pct)
			v.progress = h.job.pct
		}
		v.hint = "Return  Cancel"
	case h.confirm:
		v.ask, v.askSel = "Install "+h.gs[h.idx].Name+"?", h.askSel
		if h.uninstall { v.ask = "Uninstall "+h.gs[h.idx].Name+"?"; v.uninstall = true }
	}
	if time.Now().Before(h.msgUntil) {
		v.msg = h.msg
	}
	if e := h.scr.present(frame(h.root, h.gs, v, &h.theme)); e != nil {
		log.Print(e)
	}
}

func (h *hub) say(msg string) {
	h.msg, h.msgUntil = msg, time.Now().Add(msgTime)
	h.draw()
}

func (h *hub) tick(now time.Time) {
	if h.child != nil {
		h.child.tick(now)
		return
	}
	if h.msg != "" && !now.Before(h.msgUntil) {
		h.msg = ""
		h.draw()
	}
	if h.job != nil && now.Sub(h.seenAt) >= seenEvery { // a long download is not an idle game
		h.seenAt = now
		touchSeen(now)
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
	if ev.kind == 'k' && h.eat[ev.code] {
		if ev.act == 'u' {
			delete(h.eat, ev.code)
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
			case keyPlay:
				h.playDown = time.Now()
			}
			return
		}
		switch ev.code { // on release, so the release reaches no emulator
		case keyPlay:
			if !h.playDown.IsZero() { held := time.Since(h.playDown); h.playDown = time.Time{}; if held >= 700*time.Millisecond && h.job == nil && installed(h.root,h.gs[h.idx]) { h.confirm,h.uninstall,h.askSel,h.wheel = true,true,1,0; h.draw() } else { h.check() } }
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

func (h *hub) onTouch(ev event) {
	t := &h.touch
	switch ev.act {
	case 'd':
		t.down, t.x0, t.x, t.y0 = true, ev.x, ev.x, ev.y
	case 'm':
		t.x = ev.x
	case 'u':
		if !t.down { // a touch that began under an emulator
			return
		}
		t.down = false
		dx := ev.x - t.x0
		switch {
		case dx > swipePx:
			h.move(-1)
		case dx < -swipePx:
			h.move(1)
		case t.y0 < cardY || t.y0 > cardY+cardH:
		case ev.x < viewW/2-cardW/2:
			h.move(-1)
		case ev.x > viewW/2+cardW/2:
			h.move(1)
		default:
			h.choose()
		}
	}
}

func (h *hub) move(d int) {
	if h.job != nil {
		return
	}
	h.confirm = false
	n := len(h.gs)
	h.idx = ((h.idx+d)%n + n) % n
	if len(h.in.events) == 0 { // a slide, unless more turns are waiting
		for s := 3; s > 0; s-- {
			h.present(d * s * cardGap / 4)
			time.Sleep(12 * time.Millisecond)
		}
	}
	h.draw()
}

func (h *hub) back() {
	switch {
	case h.job != nil:
		h.job.cancel()
	case h.confirm:
		h.confirm = false
		h.uninstall = false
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
	if h.confirm && h.uninstall { h.confirm,h.uninstall = false,false; h.startJob("Uninstalling",false,func(ctx context.Context,_ func(int)) jobResult { if e:=uninstallGame(ctx,h.root,g); e!=nil { return jobResult{msg:"Uninstall failed",err:e} }; return jobResult{msg:"Uninstalled - data kept"} }); return }
	switch {
	case installed(h.root, g):
		h.confirm = false
		h.launch(g)
	case g.Repo == "":
		h.say("No release yet")
	case !h.confirm:
		h.confirm, h.askSel, h.wheel = true, 0, 0
		h.draw()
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
		return jobResult{msg: checkVersion(ctx, h.root, g)}
	})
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
	h.say(r.msg)
}

func (h *hub) launch(g game) {
	saveSelection(h.root, g.ID)
	c, e := startChild(h.root, g)
	if e != nil {
		log.Printf("%s: %v", g.ID, e)
		h.say(launchNote(e))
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
	if note := exitNote(e); note != "" {
		log.Printf("%s: %v", c.g.ID, e)
		h.say(note)
		return
	}
	h.draw()
}
