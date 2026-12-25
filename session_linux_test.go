package main

import (
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"os"
	"testing"
)

func TestIsolatedDisplay(t *testing.T) {
	if os.Getenv("PC_REMOTE_TEST_VIRTUAL_DISPLAY") != "yes" {
		t.Skip("needs a disposable Xvfb session")
	}
	if err := initInput(); err != "" {
		t.Fatal(err)
	}
	defer display.Close()
	root := xproto.Setup(display).DefaultScreen(display).Root
	p := func() *xproto.QueryPointerReply {
		q, e := xproto.QueryPointer(display, root).Reply()
		if e != nil {
			t.Fatal(e)
		}
		return q
	}
	start := p()
	d := desktop{}
	d.mouse(6, -4, 0, 0, 1, 1)
	d.key(0xa0, true)
	q := p()
	if q.RootX-start.RootX != 6 || q.RootY-start.RootY != -4 || q.Mask&1 == 0 || q.Mask&256 == 0 {
		t.Fatal("pointer and modifiers", q)
	}
	d.mouse(0, 0, -1, 1, 1, 0)
	d.key(0xa0, false)
	if p().Mask != start.Mask {
		t.Fatal("release")
	}
	if _, e := xtest.GetVersion(display, 2, 2).Reply(); e != nil {
		t.Fatal(e)
	}
}
