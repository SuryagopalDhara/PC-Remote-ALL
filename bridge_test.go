package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOutputsAndPhoneConsent(t *testing.T) {
	r := new(receiver)
	if r.cameraOutput() == nil {
		t.Fatal("missing consent")
	}
	r.view.Peer = "test phone"
	r.studio.set(7)
	r.studio.Broadcast, r.studio.Cable, r.studio.Mirror = true, true, true
	send := func(id int, b []byte) {
		a, c := net.Pipe()
		defer a.Close()
		defer c.Close()
		go func() { c.Write(binary.BigEndian.AppendUint32(nil, uint32(len(b)))); c.Write(b) }()
		if err := r.studioReport(a, id); err != nil {
			t.Fatal(err)
		}
	}
	const host = "127.0.0.1:41763"
	const path = "/camera/secret/"
	srv := r.source(host, path)
	get := func(hostname, p, site, id string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://"+hostname+p, nil)
		if site != "" {
			req.Header.Set("X-Source", "PCRemote")
		}
		req.Header.Set("Sec-Fetch-Site", site)
		req.Header.Set("X-Last", id)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	for _, req := range [][3]string{{"unrelated.invalid", path, "same-origin"}, {host, path + "frame", "cross-site"}, {host, path + "frame", ""}, {host, "/camera/wrong/frame", "same-origin"}} {
		if get(req[0], req[1], req[2], "").Code != 404 {
			t.Fatal(req)
		}
	}
	frame := func(id string) *httptest.ResponseRecorder { return get(host, path+"frame", "same-origin", id) }
	if get(host, path, "none", "").Code != 200 || frame("").Code != 204 {
		t.Fatal("initial")
	}
	var b bytes.Buffer
	b.Write([]byte{0, 0, 100, 0, 0})
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 32)), nil)
	send(8, b.Bytes())
	send(9, []byte{1, 2, 3, 4})
	pv := r.previewData()
	w := frame("")
	if !bytes.Equal(pv.Frame, b.Bytes()) || !bytes.Equal(pv.Mic, r.studio.cableQueue) || len(pv.Mic) != 4 || !bytes.Equal(w.Body.Bytes(), pv.Frame) {
		t.Fatal("independent routing")
	}
	if frame(w.Header().Get("X-Frame")).Code != 205 {
		t.Fatal("repeat frame")
	}
	r.studio.captured = time.Now().Add(-3 * time.Second)
	if frame("").Code != 204 {
		t.Fatal("stale feed")
	}
	r.stopOutputs()
	if frame("").Code != 204 || r.studio.Cable || r.studio.Mirror || len(r.studio.obsFrame)+len(r.studio.cableQueue) > 0 {
		t.Fatal("stop outputs")
	}
	if r.studio.Flags != 7 {
		t.Fatal("keep preview")
	}
	r.studio.set(0)
	if r.cameraOutput() == nil {
		t.Fatal("source closed")
	}
}

type padTest struct {
	packet       [12]byte
	closed, fail bool
}

func (p *padTest) name() string         { return "Xbox 360" }
func (p *padTest) send(v [12]byte) bool { p.packet = v; return !p.fail }
func (p *padTest) close()               { p.closed = true }
func TestGamepadRouting(t *testing.T) {
	m := new(padTest)
	p := padRouter{device: m, mode: m.name()}
	b := []byte{0x51, 0x03, 8, 127, 129, 129, 127, 255, 0}
	if !p.accept(b) || m.packet != [12]byte{48, 17, 255, 0, 255, 127, 255, 127, 1, 128, 1, 128} {
		t.Fatal(m.packet)
	}
	for i, v := range []uint16{4096, 8192, 16384, 32768, 256, 512, 0, 0, 32, 16, 64, 128, 1, 8, 2, 4} {
		btn := uint16(1 << i)
		g := xboxPacket([]byte{byte(btn), byte(btn >> 8), 8, 0, 0, 0, 0, 0, 0})
		if binary.LittleEndian.Uint16(g[:]) != v || i == 6 && g[2] != 255 || i == 7 && g[3] != 255 {
			t.Fatal(i)
		}
	}
	m.fail = true
	if p.accept(b) || p.mode != "WASD" || !m.closed || m.packet != [12]byte{} {
		t.Fatal("reset on failure")
	}
	out := new(recorder)
	state := new(inputs)
	p.configure(3, state, out)
	state.apply(4, []byte{1, 0, 8, 31, 0, 0, 0, 0, 0}, out)
	p.configure(2, state, out)
	if len(out.keys) != 4 || fmt.Sprint(out.keys[:2]) != "[32/true 39/true]" {
		t.Fatal(out.keys)
	}
	state.apply(4, []byte{1, 0, 8, 31, 0, 0, 0, 0, 0}, out)
	state.reset(out)
	if len(out.keys) != 8 || fmt.Sprint(out.keys[4:6]) != "[32/true 68/true]" {
		t.Fatal(out.keys)
	}
}
func TestReceiverGamepadDisplay(t *testing.T) {
	r := new(receiver)
	r.view.Peer = "phone"
	g := &padRouter{mode: "Arrows"}
	r.showPad(g, nil)
	r.showPad(g, []byte{3, 0, 8, 0, 129, 0, 0, 0, 0})
	r.showPad(g, []byte{0, 0, 8, 0, 0, 0, 0, 0, 0})
	if state := r.snapshot().Pad; state.Mode != "Arrows" || state.Reports != 2 || state.Last != "Up + A + B" {
		t.Fatal(state)
	}
	g.mode = ""
	r.showPad(g, nil)
	if r.snapshot().Pad != (padDisplay{}) {
		t.Fatal("stale gamepad")
	}
}
