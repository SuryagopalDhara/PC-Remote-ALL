//go:build windows

package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const cameraClass = `SOFTWARE\Classes\CLSID\{87822CD6-4BD1-44AE-AB44-1A6FACB74C22}\InprocServer32`
const microphonePath = `\\.\PCRMic18`
const audioWrite = 0x8421<<16 | 2<<14 | 0x902<<2

var cameraOnce sync.Mutex

func cameraPath() string {
	if runtime.GOARCH != "amd64" || windows.RtlGetVersion().BuildNumber < 22000 {
		return ""
	}
	key, e := registry.OpenKey(registry.LOCAL_MACHINE, cameraClass, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if e != nil {
		return ""
	}
	defer key.Close()
	path, _, e := key.GetStringValue("")
	if e != nil {
		return ""
	}
	pf, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return ""
	}
	expected := filepath.Join(pf, "Sursite", "PC Remote", "PCRemoteCamera.dll")
	if !strings.EqualFold(path, expected) {
		return ""
	}
	if _, e = os.Stat(expected); e != nil {
		return ""
	}
	return expected
}
func micAvailable() bool {
	var name [512]uint16
	n, e := windows.QueryDosDevice(windows.StringToUTF16Ptr("PCRMic18"), &name[0], uint32(len(name)))
	return e == nil && n > 0 && strings.EqualFold(windows.UTF16ToString(name[:]), `\Device\PCRMic18`)
}
func (r *receiver) nativeCamera() error {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if s.NativeCamera || s.Starting {
		s.endCamera()
		return nil
	}
	if s.Flags&1 == 0 || r.view.Peer == "" {
		return errors.New("Start Camera on your phone first.")
	}
	path := cameraPath()
	if path == "" {
		return errors.New("Install PC Remote Camera using Windows 11 x64 Setup.")
	}
	s.Starting = true
	s.CameraError = ""
	s.camGen++
	go r.cameraLoop(s.camGen, path)
	return nil
}
func (r *receiver) cameraLoop(gen uint64, path string) {
	cameraOnce.Lock()
	defer cameraOnce.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var issue string
	defer func() {
		r.Lock()
		defer r.Unlock()
		if s := &r.studio; s.camGen == gen {
			s.endCamera()
			s.CameraError = issue
		}
	}()
	r.Lock()
	valid := r.studio.camGen == gen
	r.Unlock()
	if !valid {
		return
	}
	h, e := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32|windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR)
	if e != nil {
		issue = "Camera component could not load. Check Windows Media Feature Pack and reinstall Setup."
		return
	}
	defer windows.FreeLibrary(h)
	dll := &windows.DLL{Handle: h, Name: path}
	begin, e := dll.FindProc("PCRStart")
	if e != nil {
		issue = e.Error()
		return
	}
	push, e := dll.FindProc("PCRFrame")
	if e != nil {
		issue = e.Error()
		return
	}
	stop, e := dll.FindProc("PCRStop")
	if e != nil {
		issue = e.Error()
		return
	}
	hr, _, _ := begin.Call()
	if int32(hr) < 0 {
		issue = fmt.Sprintf("Camera could not start (0x%08X). Check camera access in Windows Settings.", uint32(hr))
		return
	}
	defer stop.Call()
	r.Lock()
	if r.studio.camGen != gen {
		r.Unlock()
		return
	}
	r.studio.Starting = false
	r.studio.NativeCamera = true
	r.Unlock()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	frame := make([]byte, cameraBytes)
	var prev time.Time
	for range ticker.C {
		r.Lock()
		s := &r.studio
		if s.camGen != gen || r.view.Peer == "" || s.Flags&1 == 0 {
			r.Unlock()
			return
		}
		raw, at := s.nativeFrame, s.nativeTime
		r.Unlock()
		if raw == nil || time.Since(at) > 1100*time.Millisecond {
			continue
		}
		if prev != at {
			if video18(raw, frame) != nil {
				continue
			}
			prev = at
		}
		r.Lock()
		if r.studio.camGen != gen {
			r.Unlock()
			return
		}
		code, _, _ := push.Call(uintptr(unsafe.Pointer(&frame[0])), uintptr(len(frame)))
		runtime.KeepAlive(frame)
		r.studio.Viewing = code == 0
		r.Unlock()
		if int32(code) < 0 {
			issue = "Camera frame delivery stopped."
			return
		}
	}
}
func (r *receiver) nativeMic() error {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if s.NativeMic {
		s.NativeMic = false
		s.nativeAudio = nil
		s.nativeMicGen++
		return nil
	}
	if s.Flags&2 == 0 || r.view.Peer == "" {
		return errors.New("Start Mic on your phone first.")
	}
	if !micAvailable() {
		return errors.New("PC Remote Microphone needs a Microsoft-signed driver. This test installer omits the unsigned driver.")
	}
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(microphonePath), windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return fmt.Errorf("Open PC Remote Microphone: %w", err)
	}
	s.stopMicRoute()
	s.NativeMic = true
	s.nativeAudio = nil
	s.nativeMicGen++
	s.MicError = ""
	go r.writeMic(h, s.nativeMicGen)
	return nil
}
func (r *receiver) writeMic(h windows.Handle, gen uint64) {
	defer windows.CloseHandle(h)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	var out [7680]byte
	for range tick.C {
		r.Lock()
		s := &r.studio
		if s.nativeMicGen != gen || !s.NativeMic || s.Flags&2 == 0 || r.view.Peer == "" {
			r.Unlock()
			return
		}
		size := min(len(s.nativeAudio), 1920)
		if size < 480 {
			r.Unlock()
			continue
		}
		n := mic18(s.nativeAudio[:size], out[:])
		s.nativeAudio = s.nativeAudio[size:]
		r.Unlock()
		var wrote uint32
		if err := windows.DeviceIoControl(h, audioWrite, &out[0], uint32(n), nil, 0, &wrote, nil); err != nil {
			r.Lock()
			if s.nativeMicGen == gen {
				s.MicError = "Windows microphone stopped. Reconnect the device."
				s.NativeMic = false
				s.nativeAudio = nil
			}
			r.Unlock()
			return
		}
	}
}
