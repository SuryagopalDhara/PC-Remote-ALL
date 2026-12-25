package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"
)

// The OBS source is loopback-only. It never receives pairing credentials, input controls or audio.
//
//go:embed obs.html
var obsPage string

func (r *receiver) stopOutputs() {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	s.endCamera()
	s.endMic()
	s.Broadcast = false
	s.obsFrame = nil
	s.Cable = false
	s.cableQueue = nil
	s.micGeneration++
	s.Mirror = false
	s.speaker = nil
	s.epoch++
}

func (r *receiver) cameraOutput() error {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if s.Broadcast {
		s.Broadcast = false
		s.obsFrame = nil
		return nil
	}
	if r.view.Peer == "" || s.Flags&1 == 0 {
		return errors.New("Start Camera on your phone first.")
	}
	if r.cameraURL == "" {
		c := r.cfg
		if len(c.CameraKey) != 48 {
			var key [24]byte
			if _, e := rand.Read(key[:]); e != nil {
				return e
			}
			c.CameraKey = hex.EncodeToString(key[:])
			if err := save(c); err != nil {
				return errors.New("Could not save the camera link.")
			}
			r.cfg = c
		}
		const addr = "127.0.0.1:41763"
		ln, e := net.Listen("tcp4", addr)
		if e != nil {
			return errors.New("Local OBS camera port 41763 is busy. Close the other receiver first.")
		}
		path := "/camera/" + c.CameraKey + "/"
		srv := &http.Server{Handler: r.source(addr, path), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 4 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096}
		r.cameraURL = "http://" + addr + path
		go srv.Serve(ln)
	}
	s.Broadcast = true
	return nil
}
func (r *receiver) source(host, path string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		if req.Method != "GET" || req.Host != host || req.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.NotFound(w, req)
			return
		}
		if req.URL.Path == path {
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(obsPage))
			return
		}
		if req.URL.Path != path+"frame" || req.Header.Get("X-Source") != "PCRemote" {
			http.NotFound(w, req)
			return
		}
		r.Lock()
		s := &r.studio
		on := r.view.Peer != "" && s.Broadcast && s.Flags&1 != 0 && time.Since(s.captured) < 1500*time.Millisecond
		frame := s.obsFrame
		id := strconv.FormatInt(s.captured.UnixNano(), 10)
		r.Unlock()
		if !on || len(frame) == 0 {
			w.WriteHeader(204)
			return
		}
		if req.Header.Get("X-Last") == id {
			w.WriteHeader(205)
			return
		}
		h.Set("Content-Type", "application/octet-stream")
		h.Set("X-Frame", id)
		w.Write(frame)
	})
}
