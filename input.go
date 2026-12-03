package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// AWTK key codes, as the firmware sends them (q2-pod patch/addon.c).
const (
	keyReturn = 170
	keyPlay   = 171
	keyCentre = 218
	keyPrev   = 222
	keyNext   = 223
)

// event is one datagram from the firmware:
//
//	k d|u CODE   a key down or up
//	t d|m|u X Y  a touch, in the 375 x 320 view's pixels
//	w N          the wheel's raw travel since the last (200 a turn, rising anticlockwise)
//	v ...        the volume, to a game with the sound
//
// raw keeps the datagram as sent, for a hosted emulator.
type event struct {
	kind byte // 'k', 't', 'w', 'v'
	act  byte // 'd', 'u', 'm' for keys and touches
	code int  // key code, or wheel travel
	x, y int
	raw  []byte
}

func parseEvent(b []byte) (event, bool) {
	f := strings.Fields(string(b))
	ev := event{raw: append([]byte(nil), b...)}
	if len(f) == 0 || len(f[0]) != 1 {
		return ev, false
	}
	ev.kind = f[0][0]
	num := func(i int) (int, bool) {
		if i >= len(f) {
			return 0, false
		}
		n, e := strconv.Atoi(f[i])
		return n, e == nil
	}
	var ok bool
	switch ev.kind {
	case 'k':
		if len(f) != 3 || (f[1] != "d" && f[1] != "u") {
			return ev, false
		}
		ev.act = f[1][0]
		ev.code, ok = num(2)
		return ev, ok
	case 't':
		if len(f) != 4 || (f[1] != "d" && f[1] != "m" && f[1] != "u") {
			return ev, false
		}
		ev.act = f[1][0]
		var okx, oky bool
		ev.x, okx = num(2)
		ev.y, oky = num(3)
		return ev, okx && oky
	case 'w':
		ev.code, ok = num(1)
		return ev, ok && len(f) == 2
	case 'v':
		return ev, len(f) >= 2
	}
	return ev, false
}

// input is the hub's datagram socket. Its reader ends with an error on errs;
// the hub treats that as fatal, never as a quiet stop.
type input struct {
	conn   *net.UnixConn
	path   string
	events chan event
	errs   chan error
	closed chan struct{}
}

func listenInput(path string) (*input, error) {
	os.Remove(path) // an earlier run's
	conn, e := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if e != nil {
		return nil, fmt.Errorf("input socket: %w", e)
	}
	in := &input{conn: conn, path: path, events: make(chan event, 64), errs: make(chan error, 1), closed: make(chan struct{})}
	go in.read()
	return in, nil
}

func (in *input) read() {
	buf := make([]byte, 256)
	for {
		n, e := in.conn.Read(buf)
		if e != nil {
			select {
			case <-in.closed:
			default:
				in.errs <- fmt.Errorf("input socket: %w", e)
			}
			return
		}
		ev, ok := parseEvent(buf[:n])
		if !ok {
			continue
		}
		select {
		case in.events <- ev:
		case <-in.closed:
			return
		}
	}
}

// forward sends a datagram as received to another game's socket. A game that
// has not bound its socket yet misses it, as it would from the firmware.
func (in *input) forward(path string, b []byte) {
	in.conn.WriteToUnix(b, &net.UnixAddr{Name: path, Net: "unixgram"})
}

func (in *input) close() {
	select {
	case <-in.closed:
		return
	default:
	}
	close(in.closed)
	in.conn.Close()
	os.Remove(in.path)
}

const (
	wheelFine    = 16
	wheelDefault = 28 * wheelFine // Q2 Pod's travel per tick at 50%
	wheelIdle    = time.Second
)

// wheelUnits reads Q2 Pod's saved sensitivity, using its rounding and default.
func wheelUnits(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return wheelDefault
	}
	defer f.Close()

	var section string
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || section != "Q2POD" || strings.TrimSpace(key) != "WHEELSENSITIVITY" {
			continue
		}
		value = strings.TrimSpace(value)
		pct, err := strconv.Atoi(value)
		if err == nil && pct >= 10 && pct <= 200 && pct%10 == 0 && strconv.Itoa(pct) == value {
			return (wheelDefault*50 + pct/2) / pct
		}
		return wheelDefault
	}
	return wheelDefault
}

type wheelMotion struct {
	units int
	carry int
	last  time.Time
}

// Card games receive raw travel without wheel lift events. Discard the carry
// after an idle gap or on reversal. Clockwise ticks advance the selection.
func (w *wheelMotion) steps(travel int, now time.Time) int {
	if travel == 0 {
		return 0
	}
	if now.Sub(w.last) >= wheelIdle || (travel^w.carry) < 0 {
		w.carry = 0
	}
	w.last = now
	w.carry += travel * wheelFine
	ticks := w.carry / w.units
	w.carry %= w.units
	return -ticks
}
