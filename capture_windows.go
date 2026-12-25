package main

import (
	"encoding/binary"
	"github.com/go-ole/go-ole"
	"runtime"
	"time"
	"unsafe"
)

func (r *receiver) captureLoop(epoch uint64) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		_ = recover()
		r.Lock()
		defer r.Unlock()
		if r.studio.epoch == epoch {
			r.studio.Mirror = false
			r.studio.speaker = nil
			r.studio.Issue = "Check the Windows default playback device, then share again."
		}
	}()
	hr, _, _ := ole32.NewProc("CoInitializeEx").Call(0, 0)
	if int32(hr) < 0 {
		return
	}
	defer ole32.NewProc("CoUninitialize").Call()
	var en, dev, client, reader *ole.IUnknown
	cls := ole.NewGUID("BCDE0395-E52F-467C-8E3D-C4579291692E")
	iid := ole.NewGUID("A95664D2-9614-4F35-A746-DE8DB63617E6")
	hr, _, _ = ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(cls)), 0, 1, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&en)))
	if int32(hr) < 0 || en == nil {
		return
	}
	defer en.Release()
	if !vcall(en, 4, 0, 1, uintptr(unsafe.Pointer(&dev))) || dev == nil {
		return
	}
	defer dev.Release()
	ca := ole.NewGUID("1CB9AD4C-DBFA-4C32-B178-C2F568A703B2")
	if !vcall(dev, 3, uintptr(unsafe.Pointer(ca)), 23, 0, uintptr(unsafe.Pointer(&client))) || client == nil {
		return
	}
	defer client.Release()
	var fmt *byte
	if !vcall(client, 8, uintptr(unsafe.Pointer(&fmt))) || fmt == nil {
		return
	}
	defer ole32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(fmt)))
	b := unsafe.Slice(fmt, 18)
	f16 := func(i int) int { return int(binary.LittleEndian.Uint16(b[i:])) }
	a := converter{frequency: int(binary.LittleEndian.Uint32(b[4:])), channels: f16(2), bits: f16(14), step: f16(12)}
	tag := f16(0)
	if tag == 65534 && f16(16) >= 22 {
		b = unsafe.Slice(fmt, 40)
		tag = f16(24)
	}
	a.floats = tag == 3
	if !(tag == 1 || tag == 3) || a.frequency < 8000 || a.frequency > 384000 || a.channels < 1 || a.channels > 32 || a.step != a.channels*(a.bits/8) || a.bits != 16 && a.bits != 24 && a.bits != 32 || a.floats && a.bits != 32 {
		return
	}
	var ok bool
	if runtime.GOARCH == "386" {
		ok = vcall(client, 3, 0, 0x20000, 600000, 0, 0, 0, uintptr(unsafe.Pointer(fmt)), 0)
	} else {
		ok = vcall(client, 3, 0, 0x20000, 600000, 0, uintptr(unsafe.Pointer(fmt)), 0)
	}
	if !ok {
		return
	}
	capID := ole.NewGUID("C8ADBD64-E71E-48A0-A4DE-185C395CD317")
	if !vcall(client, 14, uintptr(unsafe.Pointer(capID)), uintptr(unsafe.Pointer(&reader))) || reader == nil {
		return
	}
	defer reader.Release()
	if !vcall(client, 10) {
		return
	}
	defer vcall(client, 11)
	tick := time.NewTicker(time.Millisecond * 6)
	defer tick.Stop()
	for range tick.C {
		r.Lock()
		active := r.studio.Mirror && r.studio.epoch == epoch && r.view.Peer != ""
		r.Unlock()
		if !active {
			return
		}
		for batch := 0; batch < 12; batch++ {
			var n, flags uint32
			if !vcall(reader, 5, uintptr(unsafe.Pointer(&n))) {
				return
			}
			if n == 0 {
				break
			}
			var data *byte
			if !vcall(reader, 3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&flags)), 0, 0) {
				return
			}
			if int(n) > a.frequency/5 {
				return
			}
			var src []byte
			if flags&2 == 0 && data != nil {
				src = unsafe.Slice(data, int(n)*a.step)
			}
			pcm := a.convert(src, int(n))
			if !vcall(reader, 4, uintptr(n)) {
				return
			}
			r.Lock()
			if r.studio.epoch != epoch || !r.studio.Mirror {
				r.Unlock()
				return
			}
			r.studio.speaker = append(r.studio.speaker, pcm...)
			if n := len(r.studio.speaker); n > 23040 {
				r.studio.speaker = r.studio.speaker[n-23040:]
			}
			r.Unlock()
		}
	}
}
