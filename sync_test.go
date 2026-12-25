package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"runtime"
	"testing"
	"time"
)

func TestStatusAndCredentials(t *testing.T) {
	var c settings
	_, id, pin, e := c.pair()
	if e != nil || len(id) != 12 || !c.matches(pin, pin, false) {
		t.Fatal("PIN")
	}
	_, other, _, e := c.pair()
	if e != nil || other != id || c.set("short") == nil || c.set("a private password") != nil || c.matches(pin, pin, true) || c.matches("a private password", pin, false) || !c.matches("a private password", pin, true) {
		t.Fatal("Credential persistence")
	}
	s, phone := net.Pipe()
	defer phone.Close()
	phone.SetDeadline(time.Now().Add(5 * time.Second))
	out := new(recorder)
	done := make(chan error, 1)
	i := 0
	go func() {
		done <- session(s, out, func(p string, v2 bool) bool { return c.matches(p, pin, v2) }, func() {}, func() statusPacket {
			i++
			return statusPacket{Song: nowPlaying{Active: true, Playing: i == 1, Title: "গান", Cover: "YWJj"}, Caps: true, Shift: true, Volume: 33, Mute: i == 2, YouTube: true}
		})
	}()
	phone.Write([]byte("PCR2\x00\x12a private password"))
	var k [1]byte
	if _, e = io.ReadFull(phone, k[:]); e != nil || k[0] != 1 {
		t.Fatal("Handshake")
	}
	for j := 0; j < 2; j++ {
		phone.Write([]byte{6})
		var header [5]byte
		if _, e = io.ReadFull(phone, header[:]); e != nil || header[0] != 6 {
			t.Fatal("status")
		}
		data := make([]byte, binary.BigEndian.Uint32(header[1:]))
		if _, e = io.ReadFull(phone, data); e != nil {
			t.Fatal(e)
		}
		var st statusPacket
		if json.Unmarshal(data, &st) != nil || !st.Caps || !st.Shift || st.Volume != 33 || st.Song.Title != "গান" || st.Song.Playing != (j == 0) || st.Mute != (j == 1) || (st.Song.Cover != "") != (j == 0) || st.Picture == "" || st.Platform != runtime.GOOS {
			t.Fatal(st)
		}
	}
	phone.Write([]byte{1, 0, 0, 4, 0, 0, 0, 0, 0})
	phone.Close()
	<-done
	if fmt.Sprint(out.keys) != "[65/true 65/false]" {
		t.Fatal("release on disconnect", out.keys)
	}
}
func TestArtwork(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 512, 256)), nil)
	v, e := base64.StdEncoding.DecodeString(resizeArt(b.Bytes()))
	cfg, x := jpeg.DecodeConfig(bytes.NewReader(v))
	if e != nil || x != nil || cfg.Width != 256 || cfg.Height != 256 || resizeArt([]byte("garbage")) != "" {
		t.Fatal("artwork")
	}
}
