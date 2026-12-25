package main

import (
	"golang.org/x/sys/windows"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var ctl = windows.NewLazySystemDLL("comctl32.dll")
var shellIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
var defProc = ctl.NewProc("DefSubclassProc")

const trayCallback = 0x8034
const reveal = 0x8035
const finish = 0x8036

type trayIcon struct {
	Size                uint32
	Wnd                 uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                windows.GUID
	Balloon             uintptr
}
type trayHost struct {
	data      trayIcon
	r         *receiver
	installed atomic.Bool
	explorer  uintptr
}

var iconHost *trayHost

func screenFit() (uint, uint) {
	dpi := uintptr(96)
	f := user.NewProc("GetDpiForSystem")
	if f.Find() == nil {
		v, _, _ := f.Call()
		if v > 0 {
			dpi = v
		}
	}
	sw, _, _ := user.NewProc("GetSystemMetrics").Call(0)
	sh, _, _ := user.NewProc("GetSystemMetrics").Call(1)
	return min(1000*uint(dpi)/96, uint(sw)*96/100), min(825*uint(dpi)/96, uint(sh)*92/100)
}
func showExisting() bool {
	h, _, _ := user.NewProc("FindWindowW").Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("PC Remote  •  Receiver"))))
	if h == 0 {
		return false
	}
	user.NewProc("PostMessageW").Call(h, reveal, 0, 0)
	user.NewProc("ShowWindow").Call(h, 9)
	user.NewProc("SetForegroundWindow").Call(h)
	return true
}
func installTray(h uintptr, r *receiver) *trayHost {
	t := &trayHost{r: r}
	t.data = trayIcon{Wnd: h, Size: uint32(unsafe.Sizeof(trayIcon{})), ID: 41, Flags: 7, Callback: trayCallback}
	t.explorer, _, _ = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	ins, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	t.data.Icon, _, _ = user.NewProc("LoadIconW").Call(ins, 2)
	if t.data.Icon == 0 {
		t.data.Icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	copy(t.data.Tip[:], windows.StringToUTF16("PC Remote • Click to open · Right-click for controls"))
	iconHost = t
	a, _, _ := ctl.NewProc("SetWindowSubclass").Call(h, syscall.NewCallback(subProc), 1, 0)
	if a != 0 {
		t.add()
	}
	return t
}
func (t *trayHost) add() {
	ok, _, _ := shellIcon.Call(0, uintptr(unsafe.Pointer(&t.data)))
	t.installed.Store(ok != 0)
}
func (t *trayHost) remove() {
	if t.installed.Swap(false) {
		shellIcon.Call(2, uintptr(unsafe.Pointer(&t.data)))
	}
}
func (t *trayHost) hide() {
	v := uintptr(6)
	if t.installed.Load() {
		v = 0
	}
	user.NewProc("ShowWindow").Call(t.data.Wnd, v)
}
func (t *trayHost) show() {
	user.NewProc("ShowWindow").Call(t.data.Wnd, 9)
	user.NewProc("SetForegroundWindow").Call(t.data.Wnd)
}
func (t *trayHost) exit() { user.NewProc("PostMessageW").Call(t.data.Wnd, finish, 0, 0) }
func (t *trayHost) menu() {
	pop, _, _ := user.NewProc("CreatePopupMenu").Call()
	if pop == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(pop)
	add := func(id uintptr, label string) {
		user.NewProc("AppendMenuW").Call(pop, 0, id, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(label))))
	}
	s := t.r.snapshot()
	add(1, "Open PC Remote")
	if s.Locked {
		add(2, "Unlock pairing…")
	} else {
		add(2, "Lock new connections")
	}
	if s.Studio.WebMic || s.Studio.NativeCamera || s.Studio.NativeMic || s.Studio.Starting || s.Studio.Mirror || s.Studio.Cable || s.Studio.Broadcast {
		add(5, "Stop Studio outputs")
	}
	if s.Peer != "" {
		add(3, "Disconnect phone")
	}
	add(4, "Quit receiver")
	var pt [2]int32
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	user.NewProc("SetForegroundWindow").Call(t.data.Wnd)
	v, _, _ := user.NewProc("TrackPopupMenu").Call(pop, 0x102, uintptr(pt[0]), uintptr(pt[1]), 0, t.data.Wnd, 0)
	switch v {
	case 1:
		t.show()
	case 2:
		if s.Locked || t.r.change("Lock", "", "") != nil {
			t.show()
		}
	case 3:
		t.r.change("Disconnect", "", "")
	case 4:
		t.exit()
	case 5:
		t.r.stopOutputs()

	}
}
func subProc(h, m, w, l, id, ref uintptr) uintptr {
	t := iconHost
	switch m {
	case 0x2e0:
		if l != 0 {
			// WM_DPICHANGED supplies a transient RECT. Copy it before use, and
			// ignore an invalid window message instead of dereferencing LPARAM.
			var a [4]int32
			var copied uintptr
			if e := windows.ReadProcessMemory(windows.CurrentProcess(), l, (*byte)(unsafe.Pointer(&a[0])), unsafe.Sizeof(a), &copied); e != nil || copied != unsafe.Sizeof(a) {
				return 0
			}
			user.NewProc("SetWindowPos").Call(h, 0, uintptr(a[0]), uintptr(a[1]), uintptr(a[2]-a[0]), uintptr(a[3]-a[1]), 0x14)
		}
		return 0
	case trayCallback:
		if l == 0x202 || l == 0x203 {
			t.show()
		} else if l == 0x205 {
			t.menu()
		}
		return 0
	case reveal:
		t.show()
		return 0
	case finish:
		t.remove()
		user.NewProc("DestroyWindow").Call(h)
		return 0
	case 0x10:
		if t.installed.Load() {
			t.hide()
			return 0
		}
	case t.explorer:
		if m != 0 {
			t.add()
			if !t.installed.Load() {
				t.show()
			}
			return 0
		}
	}
	v, _, _ := defProc.Call(h, m, w, l)
	return v
}
