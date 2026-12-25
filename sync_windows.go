//go:build windows

package main

import (
	"github.com/go-ole/go-ole"
	f "github.com/saltosystems/winrt-go/windows/foundation"
	mc "github.com/saltosystems/winrt-go/windows/media/control"
	"golang.org/x/sys/windows"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var ole32 = windows.NewLazySystemDLL("ole32.dll")
var openStream = windows.NewLazySystemDLL("shcore.dll").NewProc("CreateStreamOverRandomAccessStream")
var shiftState = user.NewProc("GetAsyncKeyState")
var queryKey = user.NewProc("GetKeyState")
var foreground = user.NewProc("GetForegroundWindow")
var owner = user.NewProc("GetWindowThreadProcessId")
var peek = user.NewProc("PeekMessageW")

// Only the match flag is shared, never the window title.
func youtubeFocused(app string) bool {
	switch app {
	case "msedge", "chrome", "firefox", "opera", "brave", "vivaldi", "vivaldi-bin", "chromium", "arc":
	default:
		return false
	}
	h, _, _ := foreground.Call()
	var title [512]uint16
	n, _, _ := user.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	if n == 0 {
		return false
	}
	return strings.Contains(strings.ToLower(windows.UTF16ToString(title[:])), " - youtube")
}
func activeApp() string {
	h, _, _ := foreground.Call()
	if h == 0 {
		return ""
	}
	var pid uint32
	owner.Call(h, uintptr(unsafe.Pointer(&pid)))
	p, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	path := make([]uint16, 1024)
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(p, 0, &path[0], &n) != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(filepath.Base(windows.UTF16ToString(path))), ".exe")
}

// Keep Go pointers passed to the native COM method valid across stack growth.
//
//go:uintptrescapes
//go:uintptrescapes
func vcall(o *ole.IUnknown, slot int, args ...uintptr) bool {
	if o == nil {
		return false
	}
	fn := (*[50]uintptr)(unsafe.Pointer(o.RawVTable))[slot]
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	runtime.KeepAlive(o)
	return int32(hr) >= 0
}

func audio() (int, bool) {
	var enumerator, device, endpoint *ole.IUnknown
	cl := ole.NewGUID("BCDE0395-E52F-467C-8E3D-C4579291692E")
	iid := ole.NewGUID("A95664D2-9614-4F35-A746-DE8DB63617E6")
	hr, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(cl)), 0, 1, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&enumerator)))
	if int32(hr) < 0 || enumerator == nil {
		return -1, false
	}
	defer enumerator.Release()
	// IMMDeviceEnumerator::GetDefaultAudioEndpoint(eRender,eMultimedia)
	if !vcall(enumerator, 4, 0, 1, uintptr(unsafe.Pointer(&device))) || device == nil {
		return -1, false
	}
	defer device.Release()
	ep := ole.NewGUID("5CDF2C82-841E-4546-9722-0CF74078229A")
	if !vcall(device, 3, uintptr(unsafe.Pointer(ep)), 23, 0, uintptr(unsafe.Pointer(&endpoint))) || endpoint == nil {
		return -1, false
	}
	defer endpoint.Release()
	var level float32
	var mute int32
	if !vcall(endpoint, 9, uintptr(unsafe.Pointer(&level))) || !vcall(endpoint, 15, uintptr(unsafe.Pointer(&mute))) {
		return -1, false
	}
	return int(level*100 + 0.5), mute != 0
}
func await(op *f.IAsyncOperation, err error) unsafe.Pointer {
	if err != nil || op == nil {
		return nil
	}
	defer op.Release()
	info, e := op.QueryInterface(ole.NewGUID(f.GUIDIAsyncInfo))
	if e != nil || info == nil {
		return nil
	}
	defer info.Release()
	job := (*f.IAsyncInfo)(unsafe.Pointer(info))
	for i := 0; i < 120; i++ {
		st, e := job.GetStatus()
		if e != nil || st > 1 {
			return nil
		}
		if st == 1 {
			p, e := op.GetResults()
			if e == nil {
				return p
			}
			return nil
		}
		time.Sleep(time.Millisecond * 10)
	}
	job.Cancel()
	return nil
}
func artwork(props *mc.GlobalSystemMediaTransportControlsSessionMediaProperties) (result string) {
	defer func() {
		if recover() != nil {
			result = ""
		}
	}()
	ref, e := props.GetThumbnail()
	if e != nil || ref == nil || openStream.Find() != nil {
		return ""
	}
	defer ref.Release()
	random := (*ole.IUnknown)(await(ref.OpenReadAsync()))
	if random == nil {
		return ""
	}
	defer random.Release()
	var stream *ole.IUnknown
	id := ole.NewGUID("0000000c-0000-0000-c000-000000000046")
	hr, _, _ := openStream.Call(uintptr(unsafe.Pointer(random)), uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&stream)))
	if int32(hr) < 0 || stream == nil {
		return ""
	}
	defer stream.Release()
	data := make([]byte, 0, 65536)
	buf := make([]byte, 65536)
	for len(data) < 5<<20 {
		var n uint32
		if !vcall(stream, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n))) || n > 65536 {
			return ""
		}
		data = append(data, buf[:n]...)
		if n < 65536 {
			break
		}
	}
	return resizeArt(data)
}
func snapshotSong(mgr *mc.GlobalSystemMediaTransportControlsSessionManager, last nowPlaying, refresh bool) (result nowPlaying) {
	defer func() {
		if recover() != nil {
			result = nowPlaying{}
		}
	}()
	ses, e := mgr.GetCurrentSession()
	if ses == nil || e != nil {
		return
	}
	defer ses.Release()
	inf, e := ses.GetPlaybackInfo()
	if e != nil || inf == nil {
		return
	}
	defer inf.Release()
	status, e := inf.GetPlaybackStatus()
	if e != nil || status < 3 {
		return
	}
	result.Active = true
	result.Playing = status == mc.GlobalSystemMediaTransportControlsSessionPlaybackStatusPlaying
	readTimeline(ses, inf, &result)
	props := (*mc.GlobalSystemMediaTransportControlsSessionMediaProperties)(await(ses.TryGetMediaPropertiesAsync()))
	if props == nil {
		return
	}
	defer props.Release()
	result.Title, _ = props.GetTitle()
	result.Artist, _ = props.GetArtist()
	if result.Title == "" {
		result.Title, _ = props.GetAlbumTitle()
	}
	if len(result.Title) > 2048 {
		result.Title = result.Title[:2048]
	}
	if len(result.Artist) > 1024 {
		result.Artist = result.Artist[:1024]
	}
	if result.Title != last.Title || result.Artist != last.Artist || refresh {
		result.Cover = artwork(props)
	} else {
		result.Cover = last.Cover
	}
	return
}
func (r *receiver) monitor() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole.RoInitialize(1)
	var mgr *mc.GlobalSystemMediaTransportControlsSessionManager
	var old nowPlaying
	var i int
	for {
		time.Sleep(300 * time.Millisecond)
		st := r.snapshot()
		if st.Peer == "" {
			old = nowPlaying{}
			i = 0
			continue
		}
		s := statusPacket{Volume: -1}
		var msg [64]byte
		peek.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0)
		caps, _, _ := queryKey.Call(0x14)
		shift, _, _ := shiftState.Call(0x10)
		s.Caps = caps&1 == 1
		s.Shift = shift&0x8000 != 0
		s.Volume, s.Mute = audio()
		if st.Apps {
			s.App = activeApp()
			s.YouTube = st.Media && youtubeFocused(s.App)
		}
		if st.Media {
			if mgr == nil && i%25 == 0 {
				mgr = (*mc.GlobalSystemMediaTransportControlsSessionManager)(await(mc.GlobalSystemMediaTransportControlsSessionManagerRequestAsync()))
			}
			if mgr != nil {
				r.Lock()
				cmd := r.studio.pending
				r.studio.pending = nil
				r.Unlock()
				if cmd != nil && cmd.title == old.Title && time.Since(cmd.when) < 1500*time.Millisecond && !operate(mgr, cmd.value) {
					if key := map[int32]int{-3: 0xb3, -4: 0xb1, -5: 0xb0}[cmd.value]; key != 0 {
						desktop{}.key(key, true)
						desktop{}.key(key, false)
					} else {
						s.Problem = "The player did not accept this action"
					}
				}
				old = snapshotSong(mgr, old, i%20 == 0 || old.Cover == "" && i%5 == 0)
			}
			s.Song = old
		} else {
			old = nowPlaying{}
		}
		r.Lock()
		if r.view.Peer == st.Peer && r.view.Peer != "" {
			if r.telemetry.Problem != "" && s.Problem == "" {
				s.Problem = r.telemetry.Problem
			}
			r.telemetry = s
		}
		r.Unlock()
		i++
	}
}

func readTimeline(ses *mc.GlobalSystemMediaTransportControlsSession, inf *mc.GlobalSystemMediaTransportControlsSessionPlaybackInfo, d *nowPlaying) {
	defer func() { _ = recover() }()
	t, e := ses.GetTimelineProperties()
	if e != nil || t == nil {
		return
	}
	defer t.Release()
	a, _ := t.GetStartTime()
	z, _ := t.GetEndTime()
	p, _ := t.GetPosition()
	updated, _ := t.GetLastUpdatedTime()
	length := (z.Duration - a.Duration) / 10000
	if length <= 0 || length >= 2147483647 {
		return
	}
	d.Duration = length
	pos := (p.Duration - a.Duration) / 10000
	delta := time.Now().UnixMilli() - (updated.UniversalTime/10000 - 11644473600000)
	if d.Playing && delta > 0 && delta < length {
		pos += delta
	}
	d.Position = min(length, max(int64(0), pos))
	c, e := inf.GetControls()
	if e == nil && c != nil {
		defer c.Release()
		d.CanSeek, _ = c.GetIsPlaybackPositionEnabled()
	}
}
func accepted(op *f.IAsyncOperation, err error) bool {
	if op == nil || err != nil {
		return false
	}
	defer op.Release()
	ptr, e := op.QueryInterface(ole.NewGUID(f.GUIDIAsyncInfo))
	if e != nil || ptr == nil {
		return false
	}
	defer ptr.Release()
	job := (*f.IAsyncInfo)(unsafe.Pointer(ptr))
	for i := 0; i < 65; i++ {
		st, e := job.GetStatus()
		if e != nil || st > 1 {
			return false
		}
		if st == 1 {
			var result byte
			return vcall((*ole.IUnknown)(unsafe.Pointer(op)), 8, uintptr(unsafe.Pointer(&result))) && result != 0
		}
		time.Sleep(10 * time.Millisecond)
	}
	job.Cancel()
	return false
}
func operate(mgr *mc.GlobalSystemMediaTransportControlsSessionManager, value int32) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	ses, e := mgr.GetCurrentSession()
	if e != nil || ses == nil {
		return false
	}
	defer ses.Release()
	switch value {
	case -3:
		return accepted(ses.TryTogglePlayPauseAsync())
	case -4:
		return accepted(ses.TrySkipPreviousAsync())
	case -5:
		return accepted(ses.TrySkipNextAsync())
	}
	if value == -1 {
		return accepted(ses.TryPauseAsync())
	}
	if value == -2 {
		return accepted(ses.TryPlayAsync())
	}
	t, e := ses.GetTimelineProperties()
	if e != nil || t == nil {
		return false
	}
	defer t.Release()
	a, _ := t.GetStartTime()
	z, _ := t.GetEndTime()
	if z.Duration <= a.Duration {
		return false
	}
	to := min(z.Duration, a.Duration+int64(value)*10000)
	if runtime.GOARCH != "386" {
		return accepted(ses.TryChangePlaybackPositionAsync(to))
	}
	// 32-bit stdcall needs two stack slots for the 64-bit timeline value.
	q, e := ses.QueryInterface(ole.NewGUID(mc.GUIDiGlobalSystemMediaTransportControlsSession))
	if e != nil || q == nil {
		return false
	}
	defer q.Release()
	var op *f.IAsyncOperation
	if !vcall((*ole.IUnknown)(unsafe.Pointer(q)), 24, uintptr(uint32(to)), uintptr(uint64(to)>>32), uintptr(unsafe.Pointer(&op))) {
		return false
	}
	return accepted(op, nil)
}
