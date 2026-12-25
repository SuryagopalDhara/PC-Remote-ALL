//go:build windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

const webOrigin = "chrome-extension://ehjogakcaehnlbgpocombkapbmokioie/"
const webPipe = `\\.\pipe\Sursite.PCRemote.WebMic.18`

// Connect only the native host from this installation in the same user account.
func ownClient(pipe windows.Handle) bool {
	var id uint32
	if windows.GetNamedPipeClientProcessId(pipe, &id) != nil {
		return false
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(proc)
	var buf [2048]uint16
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &n) != nil {
		return false
	}
	exe, err := os.Executable()
	return err == nil && strings.EqualFold(filepath.Clean(exe), windows.UTF16ToString(buf[:n]))
}
func (r *receiver) allowWeb() error {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if s.WebMic {
		s.endWeb()
		return nil
	}
	if r.view.Peer == "" || s.Flags&2 == 0 {
		return errors.New("Start Mic on the connected phone first.")
	}
	sid, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	h, err := windows.CreateNamedPipe(windows.StringToUTF16Ptr(webPipe), windows.PIPE_ACCESS_OUTBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_NOWAIT|windows.PIPE_REJECT_REMOTE_CLIENTS|windows.PIPE_TYPE_MESSAGE, 1, 15360, 0, 100, &sa)
	runtime.KeepAlive(sd)
	if err != nil {
		return errors.New("Web mic is busy. Wait a moment and try again.")
	}
	s.stopMicRoute()
	s.webGen++
	s.WebMic = true
	s.WebLive = false
	s.webPCM = nil
	go r.pipeAudio(h, s.webGen)
	return nil
}
func (r *receiver) pipeAudio(h windows.Handle, gen uint64) {
	defer windows.CloseHandle(h)
	defer func() {
		r.Lock()
		if r.studio.webGen == gen {
			r.studio.endWeb()
		}
		r.Unlock()
	}()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	connected := false
	until := time.Now().Add(3 * time.Minute)
	for range tick.C {
		r.Lock()
		s := &r.studio
		if !s.WebMic || s.webGen != gen || s.Flags&2 == 0 || r.view.Peer == "" {
			r.Unlock()
			return
		}
		if !connected {
			r.Unlock()
			if time.Now().After(until) {
				return
			}
			e := windows.ConnectNamedPipe(h, nil)
			if e == windows.ERROR_PIPE_LISTENING {
				continue
			}
			if e != nil && e != windows.ERROR_PIPE_CONNECTED {
				return
			}
			var client uint32
			if e == nil && (windows.GetNamedPipeClientProcessId(h, &client) != nil || client == 0) {
				continue
			}
			if !ownClient(h) {
				return
			}
			r.Lock()
			if s.webGen != gen {
				r.Unlock()
				return
			}
			connected = true
			s.WebLive = true
			s.webPCM = nil
		}
		if len(s.webPCM) < 1920 {
			r.Unlock()
			continue
		}
		var n uint32
		err := windows.WriteFile(h, s.webPCM[:1920], &n, nil)
		s.webPCM = s.webPCM[1920:]
		r.Unlock()
		if err != nil {
			return
		}
	}
}
func hostSend(v interface{}) bool {
	raw, e := json.Marshal(v)
	if e != nil {
		return false
	}
	data := binary.LittleEndian.AppendUint32(nil, uint32(len(raw)))
	_, e = os.Stdout.Write(append(data, raw...))
	return e == nil
}

// Chrome starts a second, headless process with stdio pipes. No general
// receiver control interface or commands are exposed to this process.
func webHost() {
	var n uint32
	if binary.Read(os.Stdin, binary.LittleEndian, &n) != nil || n > 128 || n == 0 {
		return
	}
	msg := make([]byte, n)
	if _, err := io.ReadFull(os.Stdin, msg); err != nil || string(msg) != `"start"` {
		return
	}
	h, e := windows.CreateFile(windows.StringToUTF16Ptr(webPipe), windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
	if e != nil {
		hostSend(map[string]string{"error": "In Receiver → Studio, enable Web mic first."})
		return
	}
	pipe := os.NewFile(uintptr(h), "mic")
	defer pipe.Close()
	if !hostSend(map[string]bool{"ready": true}) {
		return
	}
	go func() { var b [1]byte; os.Stdin.Read(b[:]); os.Exit(0) }()
	var buf [1920]byte
	for {
		if _, err := io.ReadFull(pipe, buf[:]); err != nil {
			return
		}
		if !hostSend(struct{ PCM []byte }{buf[:]}) {
			return
		}
	}
}

func openWebFolder() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	folder := filepath.Join(filepath.Dir(exe), "WebMic")
	if _, e := os.Stat(filepath.Join(folder, "manifest.json")); e != nil {
		return errors.New("Install the PC Remote 1.9 Windows setup to add the WebMic folder.")
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(folder), nil, nil, 1)
}
