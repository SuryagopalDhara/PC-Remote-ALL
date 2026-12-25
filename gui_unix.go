//go:build linux || darwin

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed desktop.html
var webPage string
var configFile string
var exit = make(chan struct{}, 1)

func quit() {
	select {
	case exit <- struct{}{}:
	default:
	}
}
func startup(bool) error { return errors.New("Use your system login items.") }
func save(c settings) error {
	data, e := json.Marshal(c)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(configFile), "pcremote-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), configFile)
}
func unixPage(token string) string {
	label, note := "Linux · "+runtime.GOARCH, "X11 with XTEST"
	if runtime.GOOS == "darwin" {
		label, note = "macOS · "+runtime.GOARCH, "Allow Accessibility in System Settings"
	}
	page := strings.NewReplacer("Windows x64", label, "this Windows account", "this user account", "connect-src 'none'", "connect-src 'self'", "default-src 'none';", "default-src 'none'; connect-src 'self';", "__NATIVE_SESSION__", token, "<script>", `<script>
 window.receiver=async function(t,k,p,q){
 const response=await fetch(location.pathname,{method:"POST",headers:{"X-Remote-Session":t,"Content-Type":"application/json"},body:JSON.stringify([k,p,q])})
 return response.json()
 }
 window.addEventListener("pagehide",()=>{fetch(location.pathname,{method:"POST",keepalive:true,headers:{"X-Remote-Session":"`+token+`"},body:JSON.stringify(["Quit","",""])})})
 `).Replace(webPage)
	i := strings.Index(page, "const start=()=>")
	j := strings.Index(page, "function nav(x)")
	return page[:i] + `
 const start=()=>entry('Overview','Device input','` + note + `')
 const sync=()=>entry('music','Media keys','Use YouTube mode with the player in focus')
 const apps=()=>entry('power','Stop receiving','Close the remote session and exit','<button onclick="act(\'Quit\')">Quit</button>')
 ` + page[j:]
}
func serveGUI(r *receiver, addr, token, issue string) http.Handler {
	page := unixPage(token)
	var once sync.Once
	var mu sync.Mutex
	last := time.Now()
	go func() {
		for range time.Tick(10 * time.Second) {
			mu.Lock()
			idle := time.Since(last)
			mu.Unlock()
			if idle > 100*time.Second {
				quit()
				return
			}
		}
	}()
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if req.Host != addr || req.URL.Path != "/"+token {
			http.NotFound(w, req)
			return
		}
		if req.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, page)
			return
		}
		if req.Method != "POST" || req.Header.Get("X-Remote-Session") != token || req.Header.Get("Origin") != "http://"+addr {
			http.Error(w, "Forbidden", 403)
			return
		}
		var a []string
		if e := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096)).Decode(&a); e != nil || len(a) != 3 {
			http.Error(w, "Check request", 400)
			return
		}
		mu.Lock()
		last = time.Now()
		mu.Unlock()
		var err error
		if issue == "" {
			once.Do(func() { go r.network(); go r.discover(); go r.monitor() })
		}
		if a[0] == "Frame" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(r.previewData())
			return
		}
		switch a[0] {
		case "Quit":
			r.Lock()
			r.drop()
			r.Unlock()
			time.AfterFunc(120*time.Millisecond, quit)
		case "CameraOutput":
			err = r.cameraOutput()
		case "StopOutputs":
			r.stopOutputs()
		case "Lock", "Unlock", "Password", "Disconnect", "Discover", "BootLock":
			err = r.change(a[0], a[1], a[2])
		case "":
		default:
			err = errors.New("Unavailable setting")
		}
		s := r.snapshot()
		if issue != "" {
			s.Issue = issue
			s.Pin = ""
			s.Locked = true
		}
		if err != nil {
			s.Error = err.Error()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s)
	})
}
func runApp() error {
	root, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	root = filepath.Join(root, "Sursite", "PC Remote")
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	file, e := os.OpenFile(filepath.Join(root, "receiver.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer file.Close()
	if e = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return errors.New("PC Remote is already open")
	}
	configFile = filepath.Join(root, "receiver.json")
	r := &receiver{cfg: settings{Welcomed: true, Discover: true}, telemetry: statusPacket{Volume: -1, NoLED: true}}
	data, e := os.ReadFile(configFile)
	if e == nil {
		if e = json.Unmarshal(data, &r.cfg); e != nil {
			return e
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
	issue := initInput()
	var id [24]byte
	if _, e = rand.Read(id[:]); e != nil {
		return e
	}
	t := fmt.Sprintf("%x", id)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	addr := l.Addr().String()
	local := &http.Server{Handler: serveGUI(r, addr, t, issue), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 10 * time.Second}
	go local.Serve(l)
	defer local.Close()
	go func() {
		<-exit
		r.Lock()
		r.cfg.Locked = true
		r.drop()
		r.Unlock()
		os.Exit(0)
	}()
	e = openGUI("http://" + addr + "/" + t)
	r.Lock()
	r.cfg.Locked = true
	r.drop()
	r.Unlock()
	return e
}
func main() {
	if e := runApp(); e != nil {
		fmt.Fprintln(os.Stderr, e)
	}
}
