//go:build amd64 || arm64

package main

import (
	"github.com/ebitengine/purego"
	"runtime"
)

func nativeView(link string) (ok bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	kit, err := purego.Dlopen("libwebkit2gtk-4.1.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return false
	}
	var initCheck func(uintptr, uintptr) int32
	var create func(int32) uintptr
	var title func(uintptr, string)
	var size func(uintptr, int32, int32)
	var appendChild func(uintptr, uintptr)
	var show func(uintptr)
	var makeView func() uintptr
	var load func(uintptr, string)
	var loop, stop func()
	var bind func(uintptr, string, uintptr, uintptr, uintptr, int32) uintptr
	purego.RegisterLibFunc(&initCheck, gtk, "gtk_init_check")
	if initCheck(0, 0) == 0 {
		return false
	}
	purego.RegisterLibFunc(&create, gtk, "gtk_window_new")
	purego.RegisterLibFunc(&title, gtk, "gtk_window_set_title")
	purego.RegisterLibFunc(&size, gtk, "gtk_window_set_default_size")
	purego.RegisterLibFunc(&appendChild, gtk, "gtk_container_add")
	purego.RegisterLibFunc(&show, gtk, "gtk_widget_show_all")
	purego.RegisterLibFunc(&loop, gtk, "gtk_main")
	purego.RegisterLibFunc(&stop, gtk, "gtk_main_quit")
	purego.RegisterLibFunc(&bind, gtk, "g_signal_connect_data")
	purego.RegisterLibFunc(&makeView, kit, "webkit_web_view_new")
	purego.RegisterLibFunc(&load, kit, "webkit_web_view_load_uri")
	wnd := create(0)
	size(wnd, 958, 752)
	title(wnd, "PC Remote • Receiver")
	bind(wnd, "destroy", purego.NewCallback(func(w, d uintptr) { stop() }), 0, 0, 0)
	view := makeView()
	appendChild(wnd, view)
	load(view, link)
	show(wnd)
	loop()
	return true
}
