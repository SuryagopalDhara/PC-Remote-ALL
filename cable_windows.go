package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

// Output to the playback endpoint only. VB-CABLE supplies the corresponding
// recording endpoint to meeting apps. The system's default output is unchanged.
var winmm = windows.NewLazySystemDLL("winmm.dll")
var waveOpen = winmm.NewProc("waveOutOpen")
var wavePrepare = winmm.NewProc("waveOutPrepareHeader")
var waveUnprepare = winmm.NewProc("waveOutUnprepareHeader")
var waveWrite = winmm.NewProc("waveOutWrite")
var waveClose = winmm.NewProc("waveOutClose")
var waveReset = winmm.NewProc("waveOutReset")

type waveCaps struct {
	Maker, Product     uint16
	Version            uint32
	Name               [32]uint16
	Formats            uint32
	Channels, Reserved uint16
	Support            uint32
}
type waveFormat struct {
	Format, Channels   uint16
	Rate, ByteRate     uint32
	Align, Bits, Extra uint16
}
type waveHeader struct {
	Data           uintptr
	Length, Used   uint32
	User           uintptr
	Flags, Loops   uint32
	Next, Reserved uintptr
}
type waveBlock struct {
	hdr   waveHeader
	audio [3840]byte
}

func findCable() (uintptr, bool) {
	count, _, _ := winmm.NewProc("waveOutGetNumDevs").Call()
	caps := winmm.NewProc("waveOutGetDevCapsW")
	for i := uintptr(0); i < count; i++ {
		var d waveCaps
		if n, _, _ := caps.Call(i, uintptr(unsafe.Pointer(&d)), unsafe.Sizeof(d)); n != 0 {
			continue
		}
		name := strings.ToLower(windows.UTF16ToString(d.Name[:]))
		if strings.HasPrefix(name, "cable input") && strings.Contains(name, "vb-audio") {
			return i, true
		}
	}
	return 0, false
}
func (r *receiver) routeMic() error {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if s.Cable {
		s.Cable = false
		s.cableQueue = nil
		s.micGeneration++
		return nil
	}
	if r.view.Peer == "" || s.Flags&2 == 0 {
		return errors.New("Start Microphone on your phone first.")
	}
	id, found := findCable()
	if !found {
		return errors.New("CABLE Input was not found. Install VB-CABLE on this PC, restart Windows, then try again.")
	}
	s.stopMicRoute()
	s.Cable = true
	s.cableQueue = nil
	s.micGeneration++
	s.MicError = ""
	go r.writeCable(s.micGeneration, id)
	return nil
}
func (r *receiver) writeCable(token uint64, id uintptr) {
	defer func() {
		r.Lock()
		defer r.Unlock()
		if s := &r.studio; s.micGeneration == token && s.Cable {
			s.Cable = false
			s.cableQueue = nil
			s.MicError = "Cannot open CABLE Input. Check the playback device and its format."
		}
	}()
	var h uintptr
	fmt := waveFormat{Format: 1, Channels: 2, Rate: 48000, ByteRate: 192000, Align: 4, Bits: 16}
	if n, _, _ := waveOpen.Call(uintptr(unsafe.Pointer(&h)), id, uintptr(unsafe.Pointer(&fmt)), 0, 0, 0); n != 0 {
		return
	}
	// Windows retains the buffers between waveOutWrite and waveOutUnprepareHeader.
	var pin runtime.Pinner
	slots := new([6]waveBlock)
	pin.Pin(slots)
	var active [6]bool
	size := unsafe.Sizeof(slots[0].hdr)
	addr := func(i int) uintptr { return uintptr(unsafe.Pointer(&slots[i].hdr)) }
	defer func() {
		waveReset.Call(h)
		for i, a := range active {
			if a {
				waveUnprepare.Call(h, addr(i), size)
			}
		}
		waveClose.Call(h)
		pin.Unpin()
	}()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	cursor := 0
	for range tick.C {
		for i := 0; i < len(slots); i++ {
			r.Lock()
			s := &r.studio
			if !s.Cable || s.micGeneration != token || r.view.Peer == "" || s.Flags&2 == 0 {
				r.Unlock()
				return
			}
			if len(s.cableQueue) < 1920 {
				r.Unlock()
				break
			}
			r.Unlock()
			if active[cursor] {
				n, _, _ := waveUnprepare.Call(h, addr(cursor), size)
				if n == 33 {
					break
				} // WAVERR_STILLPLAYING
				if n != 0 {
					return
				}
				active[cursor] = false
			}
			b := &slots[cursor]
			r.Lock()
			if s.micGeneration != token || !s.Cable || len(s.cableQueue) < 1920 {
				r.Unlock()
				return
			}
			for j := 0; j < 1920; j += 2 {
				lo, hi := s.cableQueue[j], s.cableQueue[j+1]
				b.audio[2*j], b.audio[2*j+1], b.audio[2*j+2], b.audio[2*j+3] = lo, hi, lo, hi
			}
			s.cableQueue = s.cableQueue[1920:]
			r.Unlock()
			b.hdr = waveHeader{Data: uintptr(unsafe.Pointer(&b.audio[0])), Length: uint32(len(b.audio))}
			if n, _, _ := wavePrepare.Call(h, addr(cursor), size); n != 0 {
				return
			}
			active[cursor] = true
			if n, _, _ := waveWrite.Call(h, addr(cursor), size); n != 0 {
				return
			}
			cursor = (cursor + 1) % len(slots)
		}
	}
}
