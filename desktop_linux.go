package main

import (
	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"os"
	"strings"
	"time"
)

type desktop struct{}

var display *xgb.Conn
var keys = map[uint32]byte{}

func initInput() string {
	if strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("DISPLAY") == "" {
		return "This session uses Wayland. Use Bluetooth or sign in to an X11 session."
	}
	c, err := xgb.NewConn()
	if err != nil || xtest.Init(c) != nil {
		return "An X11 display with XTEST is required. You can use Bluetooth instead."
	}
	setup := x.Setup(c)
	k, err := x.GetKeyboardMapping(c, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode)+1).Reply()
	if err != nil || k.KeysymsPerKeycode == 0 {
		return "Could not read X11 keyboard mappings."
	}
	for i, s := range k.Keysyms {
		if i%int(k.KeysymsPerKeycode) != 0 || s == 0 {
			continue
		}
		if keys[uint32(s)] == 0 {
			keys[uint32(s)] = byte(setup.MinKeycode) + byte(i/int(k.KeysymsPerKeycode))
		}
	}
	display = c
	return ""
}
func symbol(v int) uint32 {
	if v >= 'A' && v <= 'Z' {
		return uint32(v + 32)
	}
	if v >= '0' && v <= '9' || v == 32 {
		return uint32(v)
	}
	if v >= 112 && v <= 123 {
		return uint32(v - 112 + 0xffbe)
	}
	return map[int]uint32{8: 0xff08, 9: 0xff09, 13: 0xff0d, 20: 0xffe5, 27: 0xff1b, 33: 0xff55, 34: 0xff56, 35: 0xff57, 36: 0xff50, 37: 0xff51, 38: 0xff52, 39: 0xff53, 40: 0xff54, 44: 0xff61, 45: 0xff63, 46: 0xffff, 0x5b: 0xffeb, 0x5c: 0xffec, 0xa0: 0xffe1, 0xa1: 0xffe2, 0xa2: 0xffe3, 0xa3: 0xffe4, 0xa4: 0xffe9, 0xa5: 0xffea, 0xad: 0x1008ff12, 0xae: 0x1008ff11, 0xaf: 0x1008ff13, 0xb0: 0x1008ff17, 0xb1: 0x1008ff16, 0xb3: 0x1008ff14, 0xba: ';', 0xbb: '=', 0xbc: ',', 0xbd: '-', 0xbe: '.', 0xbf: '/', 0xc0: 96, 0xdb: '[', 0xdc: 92, 0xdd: ']', 0xde: 39}[v]
}
func fake(kind, code byte, dx, dy int) {
	if display != nil {
		xtest.FakeInput(display, kind, code, 0, 0, int16(dx), int16(dy), 0)
	}
}
func (desktop) key(v int, down bool) {
	k := keys[symbol(v)]
	if k == 0 {
		return
	}
	if down {
		fake(2, k, 0, 0)
	} else {
		fake(3, k, 0, 0)
	}
}

// No text-v1 capability is advertised in X11 sessions.
func (desktop) text(string) {}
func (desktop) mouse(dx, dy, vert, horiz int, changed, buttons byte) {
	if dx != 0 || dy != 0 {
		fake(6, 1, dx, dy)
	}
	for i, k := range []byte{1, 3, 2} {
		if changed&(1<<i) != 0 {
			if buttons&(1<<i) != 0 {
				fake(4, k, 0, 0)
			} else {
				fake(5, k, 0, 0)
			}
		}
	}
	scroll := func(n int, pos, neg byte) {
		if n < 0 {
			n = -n
			pos = neg
		}
		for j := 0; j < n; j++ {
			fake(4, pos, 0, 0)
			fake(5, pos, 0, 0)
		}
	}
	scroll(vert, 4, 5)
	scroll(horiz, 7, 6)
}
func (r *receiver) monitor() {
	for range time.Tick(420 * time.Millisecond) {
		if r.snapshot().Peer == "" {
			continue
		}
		v, err := x.QueryPointer(display, x.Setup(display).DefaultScreen(display).Root).Reply()
		if err != nil || v == nil {
			r.Lock()
			r.drop()
			r.Unlock()
			return
		}
		r.Lock()
		r.telemetry = statusPacket{Caps: v.Mask&2 != 0, Shift: v.Mask&1 != 0, Volume: -1}
		r.Unlock()
	}
}
