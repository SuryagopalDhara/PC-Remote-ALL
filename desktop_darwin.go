package main

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"runtime"
	"time"
	"unicode/utf16"
)

type desktop struct{}
type point struct{ X, Y float64 }
type rect struct{ X, Y, W, H float64 }

var cg struct {
	check   func() bool
	release func(uintptr)
	ev      func(uintptr) uintptr
	mouse   func(uintptr, uint32, point, uint32) uintptr
	wheel   func(uintptr, uint32, uint32, int32, int32, int32) uintptr
	loc     func(uintptr) point
	key     func(uintptr, uint16, bool) uintptr
	set     func(uintptr, uint64)
	text    func(uintptr, uintptr, *uint16)
	flags   func(int32) uint64
	post    func(uint32, uintptr)
}

func init() { runtime.LockOSThread() }
func framework(name string) uintptr {
	h, e := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if e != nil {
		panic(e)
	}
	return h
}
func initInput() string {
	framework("Cocoa")
	framework("WebKit")
	h := framework("CoreGraphics")
	reg := func(fn any, s string) { purego.RegisterLibFunc(fn, h, s) }
	reg(&cg.check, "CGPreflightPostEventAccess")
	reg(&cg.ev, "CGEventCreate")
	reg(&cg.loc, "CGEventGetLocation")
	reg(&cg.key, "CGEventCreateKeyboardEvent")
	reg(&cg.set, "CGEventSetFlags")
	reg(&cg.flags, "CGEventSourceFlagsState")
	reg(&cg.mouse, "CGEventCreateMouseEvent")
	reg(&cg.wheel, "CGEventCreateScrollWheelEvent2")
	reg(&cg.text, "CGEventKeyboardSetUnicodeString")
	reg(&cg.post, "CGEventPost")
	purego.RegisterLibFunc(&cg.release, framework("CoreFoundation"), "CFRelease")
	if !cg.check() {
		return "In System Settings → Privacy & Security → Accessibility, allow PC Remote Receiver and reopen it."
	}
	return ""
}

var vk = map[int]uint16{
	'A': 0, 'B': 11, 'C': 8, 'D': 2, 'E': 14, 'F': 3, 'G': 5, 'H': 4, 'I': 34, 'J': 38, 'K': 40, 'L': 37, 'M': 46, 'N': 45, 'O': 31, 'P': 35, 'Q': 12, 'R': 15, 'S': 1, 'T': 17, 'U': 32, 'V': 9, 'W': 13, 'X': 7, 'Y': 16, 'Z': 6,
	'1': 18, '2': 19, '3': 20, '4': 21, '5': 23, '6': 22, '7': 26, '8': 28, '9': 25, '0': 29,
	13: 36, 27: 53, 8: 51, 9: 48, 32: 49, 20: 57, 0xbd: 27, 0xbb: 24, 0xdb: 33, 0xdd: 30, 0xdc: 42, 0xba: 41, 0xde: 39, 0xc0: 50, 0xbc: 43, 0xbe: 47, 0xbf: 44,
	0xa2: 59, 0xa0: 56, 0xa4: 58, 0x5b: 55, 0xa3: 62, 0xa1: 60, 0xa5: 61, 0x5c: 54,
	112: 122, 113: 120, 114: 99, 115: 118, 116: 96, 117: 97, 118: 98, 119: 100, 120: 101, 121: 109, 122: 103, 123: 111,
	37: 123, 38: 126, 39: 124, 40: 125, 35: 119, 36: 115, 33: 116, 34: 121, 45: 114, 46: 117,
	0xad: 74, 0xae: 73, 0xaf: 72,
}
var mod uint64
var flag = map[int]uint64{0xa0: 1 << 17, 0xa1: 1 << 17, 0xa2: 1 << 18, 0xa3: 1 << 18, 0xa4: 1 << 19, 0xa5: 1 << 19, 0x5b: 1 << 20, 0x5c: 1 << 20}

func post(e uintptr) {
	if e == 0 {
		return
	}
	cg.set(e, mod|cg.flags(1)&(1<<16))
	cg.post(0, e)
	cg.release(e)
}
func (d desktop) key(v int, down bool) {
	if id, ok := map[int]int{0xb3: 16, 0xb0: 17, 0xb1: 18, 0xad: 7, 0xae: 1, 0xaf: 0}[v]; ok {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := class("NSAutoreleasePool").Send(sel("new"))
		defer pool.Send(sel("drain"))
		state := 0xa00
		if !down {
			state = 0xb00
		}
		event := class("NSEvent").Send(sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"), uintptr(14), point{}, uintptr(state), float64(0), uintptr(0), objc.ID(0), int16(8), id<<16|state, -1)
		if event != 0 {
			if ref := event.Send(sel("CGEvent")); ref != 0 {
				cg.post(0, uintptr(ref))
			}
		}
		return
	}
	k, ok := vk[v]
	if !ok {
		return
	}
	if down {
		mod |= flag[v]
	} else {
		mod &^= flag[v]
	}
	e := cg.key(0, k, down)
	if v == 20 && down && e != 0 {
		cg.set(e, cg.flags(1)^(1<<16))
		cg.post(0, e)
		cg.release(e)
		return
	}
	post(e)
}
func (desktop) text(s string) {
	for _, r := range s {
		u := utf16.Encode([]rune{r})
		for _, down := range []bool{true, false} {
			e := cg.key(0, 0, down)
			if e != 0 {
				cg.text(e, uintptr(len(u)), &u[0])
				post(e)
			}
		}
	}
}
func (desktop) mouse(dx, dy, v, h int, changed, buttons byte) {
	e := cg.ev(0)
	if e == 0 {
		return
	}
	p := cg.loc(e)
	cg.release(e)
	p.X += float64(dx)
	p.Y += float64(dy)
	if dx != 0 || dy != 0 {
		kind, b := uint32(5), uint32(0)
		if buttons&1 != 0 {
			kind = 6
		} else if buttons&2 != 0 {
			kind = 7
			b = 1
		} else if buttons&4 != 0 {
			kind = 27
			b = 2
		}
		post(cg.mouse(0, kind, p, b))
	}
	for i, k := range []uint32{1, 3, 25} {
		if changed&(1<<i) != 0 {
			if buttons&(1<<i) == 0 {
				k++
			}
			post(cg.mouse(0, k, p, uint32(i)))
		}
	}
	if v != 0 || h != 0 {
		post(cg.wheel(0, 1, 2, int32(v), -int32(h), 0))
	}
}
func (r *receiver) monitor() {
	for range time.Tick(410 * time.Millisecond) {
		if r.snapshot().Peer == "" {
			continue
		}
		f := cg.flags(1)
		r.Lock()
		r.telemetry = statusPacket{Caps: f&(1<<16) != 0, Shift: f&(1<<17) != 0, Volume: -1}
		r.Unlock()
	}
}

var sel = objc.RegisterName

func class(s string) objc.ID { return objc.ID(objc.GetClass(s)) }
func str(s string) objc.ID   { return class("NSString").Send(sel("stringWithUTF8String:"), s) }
func openGUI(link string) error {
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	app := class("NSApplication").Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 0)
	bounds := rect{0, 0, 958, 750}
	w := class("NSWindow").Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), bounds, 15, 2, false)
	w.Send(sel("setTitle:"), str("PC Remote • Receiver"))
	w.Send(sel("center"))
	del, err := objc.RegisterClass("PCRemoteDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{Cmd: sel("windowWillClose:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) { quit() }}})
	if err != nil {
		return err
	}
	w.Send(sel("setDelegate:"), objc.ID(del).Send(sel("new")))
	conf := class("WKWebViewConfiguration").Send(sel("new"))
	view := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), bounds, conf)
	w.Send(sel("setContentView:"), view)
	url := class("NSURL").Send(sel("URLWithString:"), str(link))
	view.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), url))
	w.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	app.Send(sel("activateIgnoringOtherApps:"), true)
	app.Send(sel("run"))
	return nil
}
