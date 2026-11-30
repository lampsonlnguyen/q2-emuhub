package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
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
