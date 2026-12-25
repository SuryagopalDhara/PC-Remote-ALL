package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"io"
	"net"
	"runtime"
	"time"
)

type sharing struct {
	WebMic, WebLive                            bool
	NativeMic, NativeCamera, Starting, Viewing bool
	CameraError                                string
	Broadcast, Cable                           bool
	MicError                                   string
	Flags                                      byte
	Mirror                                     bool
	Issue                                      string
}
type mediaOp struct {
	value int32
	title string
	when  time.Time
}
type studioState struct {
	webGen                   uint64
	webPCM                   []byte
	camGen, nativeMicGen     uint64
	nativeFrame, nativeAudio []byte
	nativeTime               time.Time
	sharing
	frame                []byte
	obsFrame, cableQueue []byte
	captured             time.Time
	micGeneration        uint64
	mic                  []byte
	speaker              []byte
	epoch                uint64
	pending              *mediaOp
}
type preview struct {
	Frame, Mic []byte
	Flags      byte
	Mirror     bool
	Issue      string
}

func (r *receiver) previewData() preview {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	p := preview{s.frame, s.mic, s.Flags, s.Mirror, s.Issue}
	s.frame = nil
	s.mic = nil
	return p
}
func (s *studioState) reset() {
	*s = studioState{webGen: s.webGen + 1, camGen: s.camGen + 1, nativeMicGen: s.nativeMicGen + 1, epoch: s.epoch + 1, micGeneration: s.micGeneration + 1}
}
func (s *studioState) endCamera() {
	s.camGen++
	s.NativeCamera = false
	s.Starting = false
	s.Viewing = false
	s.nativeFrame = nil
	s.CameraError = ""
}
func (s *studioState) endWeb() { s.webGen++; s.WebMic = false; s.WebLive = false; s.webPCM = nil }
func (s *studioState) endMic() {
	s.endWeb()
	s.nativeMicGen++
	s.NativeMic = false
	s.nativeAudio = nil
}

// One microphone destination at a time. Validate/open the next one before
// revoking the user's previous destination so failed changes leave it intact.
func (s *studioState) stopMicRoute() {
	s.endMic()
	s.Cable = false
	s.cableQueue = nil
	s.micGeneration++
	s.MicError = ""
}
func (s *studioState) set(v byte) {
	if v&1 == 0 {
		s.endCamera()
		s.frame = nil
		s.obsFrame = nil
		s.Broadcast = false
	}
	if v&2 == 0 {
		s.endMic()
		s.mic = nil
		s.Cable = false
		s.cableQueue = nil
		s.MicError = ""
		s.micGeneration++
	}
	if v&4 == 0 {
		s.Mirror = false
		s.speaker = nil
		s.epoch++
		s.Issue = ""
	}
	s.Flags = v
}
func (r *receiver) shareAudio() error {
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if r.view.Peer == "" || s.Flags&4 == 0 || runtime.GOOS != "windows" {
		return errors.New("Open Studio on your connected phone and request PC sound first.")
	}
	s.Mirror = !s.Mirror
	s.Issue = ""
	s.speaker = nil
	s.epoch++
	if s.Mirror {
		go r.captureLoop(s.epoch)
	}
	return nil
}
func (r *receiver) studioReport(c net.Conn, id int) error {
	var size [4]byte
	if id == 10 {
		if _, err := io.ReadFull(c, size[:1]); err != nil {
			return err
		}
		v := size[0]
		if v > 7 {
			return errors.New("invalid stream flags")
		}
		r.Lock()
		r.studio.set(v)
		r.Unlock()
		return nil
	}
	if id == 11 {
		r.Lock()
		if !r.studio.Mirror || r.studio.Flags&4 == 0 {
			r.Unlock()
			return nil
		}
		out := r.studio.speaker
		r.studio.speaker = nil
		r.Unlock()
		if len(out) == 0 {
			return nil
		}
		var h [5]byte
		h[0] = 11
		binary.BigEndian.PutUint32(h[1:], uint32(len(out)))
		_, e := c.Write(append(h[:], out...))
		return e
	}
	if _, err := io.ReadFull(c, size[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(size[:])
	if id == 7 {
		v := int32(n)
		r.Lock()
		defer r.Unlock()
		if r.view.Peer != "" && r.cfg.Media && r.telemetry.Song.Active && v >= -5 {
			r.studio.pending = &mediaOp{v, r.telemetry.Song.Title, time.Now()}
		}
		return nil
	}
	if (id == 8 && (n < 10 || n > 1048576)) || (id == 9 && (n < 2 || n > 9600 || n%2 != 0)) {
		return errors.New("invalid studio packet")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(c, raw); err != nil {
		return err
	}
	if id == 8 {
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(raw[5:]))
		if e != nil || cfg.Width > 1920 || cfg.Height > 1920 || cfg.Width*cfg.Height > 2073600 {
			return errors.New("invalid preview size")
		}
	}
	r.Lock()
	defer r.Unlock()
	s := &r.studio
	if id == 8 && s.Flags&1 != 0 {
		s.frame = raw
		if s.NativeCamera || s.Starting {
			s.nativeFrame = raw
			s.nativeTime = time.Now()
		}
		if s.Broadcast {
			s.obsFrame = raw
			s.captured = time.Now()
		}
	}
	if id == 9 && s.Flags&2 != 0 {
		if s.WebLive {
			if len(s.webPCM)+len(raw) > 15360 {
				s.webPCM = nil
			}
			s.webPCM = append(s.webPCM, raw...)
		}
		if s.NativeMic {
			if len(s.nativeAudio)+len(raw) > 15360 {
				s.nativeAudio = nil
			}
			s.nativeAudio = append(s.nativeAudio, raw...)
		}
		if s.Cable {
			if len(s.cableQueue)+len(raw) > 15360 {
				s.cableQueue = nil
			}
			s.cableQueue = append(s.cableQueue, raw...)
		}
		if len(s.mic)+len(raw) > 19200 {
			s.mic = nil
		}
		s.mic = append(s.mic, raw...)
	}
	return nil
}
