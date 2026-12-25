//go:build windows

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	web "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"
)

//go:embed desktop.html
var page string
var base = filepath.Join(os.Getenv("LOCALAPPDATA"), "Sursite", "PC Remote")
var dataFile = filepath.Join(base, "receiver.dat")
var user = windows.NewLazySystemDLL("user32.dll")

func dialog(s string) {
	user.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(s))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("PC Remote"))), 0x40)
}
func protect(b []byte, encode bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("empty settings")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var e error
	if encode {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, int(out.Size))...), nil
}
func save(c settings) error {
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	b, e = protect(b, true)
	if e != nil {
		return e
	}
	if e = os.WriteFile(dataFile+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(dataFile+".tmp", dataFile)
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "PC Remote Receiver"

func startup(on bool) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if !on {
		e = k.DeleteValue(runName)
		if errors.Is(e, registry.ErrNotExist) {
			return nil
		}
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	return k.SetStringValue(runName, `"`+exe+`" --signin`)
}
func starts() bool {
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e != nil {
		return false
	}
	defer k.Close()
	s, _, e := k.GetStringValue(runName)
	return s != "" && e == nil
}
func runApp() error {
	runtime.LockOSThread()
	m, e := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Local\Sursite.PCRemote.Receiver`))
	if e == windows.ERROR_ALREADY_EXISTS {
		if showExisting() {
			return nil
		}
		return errors.New("Use the PC Remote tray icon to open the window.")
	}
	if e != nil {
		return e
	}
	defer windows.CloseHandle(m)
	if e = os.MkdirAll(base, 0700); e != nil {
		return e
	}
	r := &receiver{cfg: settings{Discover: true, Media: true}, telemetry: statusPacket{Volume: -1}}
	b, e := os.ReadFile(dataFile)
	if e == nil {
		b, e = protect(b, false)
		if e != nil || json.Unmarshal(b, &r.cfg) != nil {
			return errors.New("Cannot open the receiver settings for this Windows user.")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	r.cfg.Locked = r.cfg.Locked || r.cfg.BootLock
	r.cert, r.view.ID, r.pin, e = r.cfg.pair()
	if e != nil {
		return e
	}
	if e = save(r.cfg); e != nil {
		return e
	}
	r.view.Name, _ = os.Hostname()
	r.view.Start = starts()
	r.view.Windows11 = windows.RtlGetVersion().BuildNumber >= 22000 && runtime.GOARCH == "amd64"
	r.view.CameraInstalled = cameraPath() != ""
	r.view.MicInstalled = micAvailable()
	var secret [24]byte
	if _, e = rand.Read(secret[:]); e != nil {
		return e
	}
	token := fmt.Sprintf("%x", secret)
	width, height := screenFit()
	w := web.NewWithOptions(web.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(base, "WebView"), WindowOptions: web.WindowOptions{IconId: 2, Title: "PC Remote  •  Receiver", Width: width, Height: height, Center: true}})
	if w == nil {
		return errors.New("PC Remote needs the Microsoft Edge WebView2 runtime.")
	}
	defer w.Destroy()
	w.SetSize(610, 460, web.HintMin)
	tray := installTray(uintptr(w.Window()), r)
	defer tray.remove()
	e = w.Bind("receiver", func(key, k, p, q string) (deviceState, error) {
		if key != token {
			return deviceState{}, errors.New("Unknown window")
		}
		var err error
		if k == "WebMic" {
			err = r.allowWeb()
		} else if k == "OpenWebFolder" {
			err = openWebFolder()
		} else if k == "NativeCamera" {
			err = r.nativeCamera()
		} else if k == "NativeMic" {
			err = r.nativeMic()
		} else if k == "CameraOutput" {
			err = r.cameraOutput()
		} else if k == "Cable" {
			err = r.routeMic()
		} else if k == "StopOutputs" {
			r.stopOutputs()
		} else if k == "Listen" {
			err = r.shareAudio()
		} else if k == "Quit" {
			tray.exit()
		} else if k == "Hide" {
			tray.hide()
		} else if k != "" {
			err = r.change(k, p, q)
		}
		s := r.snapshot()
		if err != nil {
			s.Error = err.Error()
		}
		return s, nil
	})
	if e != nil {
		return e
	}
	if err := w.Bind("preview", func(k string) preview {
		if k != token {
			return preview{}
		}
		return r.previewData()
	}); err != nil {
		return err
	}
	w.SetHtml(strings.Replace(strings.ReplaceAll(page, "Windows x64", "Windows "+map[string]string{"386": "x86", "amd64": "x64", "arm64": "ARM64"}[runtime.GOARCH]), "__NATIVE_SESSION__", token, 1))
	go r.network()
	go r.discover()
	go r.monitor()
	if len(os.Args) == 2 && os.Args[1] == "--signin" && r.view.Start {
		tray.hide()
	}
	w.Run()
	r.Lock()
	r.drop()
	r.Unlock()
	return nil
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == webOrigin {
		webHost()
		return
	}
	if e := runApp(); e != nil {
		dialog(e.Error())
	}
}
