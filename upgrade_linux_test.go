package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestPairingLockPreservesAuthenticatedSession(t *testing.T) {
	old := configFile
	defer func() { configFile = old }()
	configFile = filepath.Join(t.TempDir(), "settings.json")
	r := &receiver{cfg: settings{Media: true}, telemetry: statusPacket{Volume: 44, Song: nowPlaying{Title: "Audio", Active: true}}}
	var err error
	r.cert, r.view.ID, r.pin, err = r.cfg.pair()
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	leaf, err := x509.ParseCertificate(r.cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots.AddCert(leaf)
	tlsCfg := &tls.Config{ServerName: "localhost", RootCAs: roots, MinVersion: tls.VersionTLS12}
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	connect := func() (*tls.Conn, chan struct{}) {
		done := make(chan struct{})
		client, e := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
		if e != nil {
			t.Fatal(e)
		}
		client.SetDeadline(time.Now().Add(3 * time.Second))
		sock, e := ln.AcceptTCP()
		if e != nil {
			t.Fatal(e)
		}
		go func() { r.accept(sock); close(done) }()
		return tls.Client(client, tlsCfg), done
	}
	phone, closed := connect()
	defer phone.Close()
	if _, err = phone.Write([]byte("PCR2\x00\x08" + r.pin)); err != nil {
		t.Fatal(err)
	}
	var reply [5]byte
	if _, err = io.ReadFull(phone, reply[:1]); err != nil || reply[0] != 1 {
		t.Fatal("Pairing failed", err)
	}
	if err = r.change("Lock", "", ""); err != nil {
		t.Fatal(err)
	}
	if s := r.snapshot(); !s.Locked || s.Peer == "" || s.Pin != "" {
		t.Fatal("Wrong lock state", s)
	}
	// Send authenticated mic data, a seek request and status while locked.
	if _, err = phone.Write([]byte{10, 2, 9, 0, 0, 0, 2, 54, 23, 7, 0, 0, 0, 44, 6}); err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadFull(phone, reply[:]); err != nil || reply[0] != 6 {
		t.Fatal("Existing session interrupted", err)
	}
	buf := make([]byte, binary.BigEndian.Uint32(reply[1:]))
	if _, err = io.ReadFull(phone, buf); err != nil {
		t.Fatal(err)
	}
	var st statusPacket
	if json.Unmarshal(buf, &st) != nil || !st.V16 || st.Volume != 44 || st.Song.Title != "Audio" || st.Studio.Flags != 2 {
		t.Fatal(st)
	}
	if !bytes.Equal(r.previewData().Mic, []byte{54, 23}) || len(r.previewData().Mic) != 0 {
		t.Fatal("Mic output")
	}
	r.Lock()
	cmd := r.studio.pending
	r.Unlock()
	if cmd == nil || cmd.value != 44 {
		t.Fatal("seek")
	}
	if err = r.change("Disconnect", "", ""); err != nil {
		t.Fatal(err)
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("receiver did not close")
	}
	if s := r.snapshot(); s.Peer != "" || s.Studio.Flags != 0 || !s.Locked {
		t.Fatal(s)
	}
	// Block a new session even when the original device has disconnected.
	other, done := connect()
	if other.Handshake() == nil {
		t.Fatal("Accepted connection while locked")
	}
	other.Close()
	<-done
	if err = r.change("Lock", "", ""); err != nil || r.snapshot().Locked {
		t.Fatal("unlock", err)
	}
	ok, done := connect()
	if err = ok.Handshake(); err != nil {
		t.Fatal(err)
	}
	ok.Close()
	<-done
}
func TestStudioQueuesAndConsent(t *testing.T) {
	r := new(receiver)
	send := func(id int, data []byte) error {
		left, right := net.Pipe()
		defer left.Close()
		go func() { right.Write(data); right.Close() }()
		return r.studioReport(left, id)
	}
	if send(10, []byte{7}) != nil || r.studio.Flags != 7 || send(10, []byte{8}) == nil || send(9, []byte{0, 0, 0, 1}) == nil || send(8, []byte{0, 20, 0, 0}) == nil {
		t.Fatal("invalid media packet accepted")
	}
	if r.shareAudio() == nil {
		t.Fatal("audio without peer")
	}
	if err := send(10, []byte{1}); err != nil {
		t.Fatal(err)
	}
	var packet bytes.Buffer
	packet.Write([]byte{0, 0, 0, 0, 1, 0, 104, 55, 0})
	if err := jpeg.Encode(&packet, image.NewRGBA(image.Rect(0, 0, 120, 100)), nil); err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(packet.Bytes(), uint32(packet.Len()-4))
	if err := send(8, packet.Bytes()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(r.previewData().Frame, packet.Bytes()[4:]) || r.previewData().Frame != nil {
		t.Fatal("JPEG queue")
	}
	r.studio.Mirror = true
	r.studio.speaker = []byte{1, 2, 3, 4}
	if err := send(10, []byte{0}); err != nil || r.studio.Mirror || r.studio.speaker != nil {
		t.Fatal("privacy reset")
	}
	a := converter{frequency: 44100, channels: 1, bits: 16, step: 2}
	if v := a.convert(bytes.Repeat([]byte{0x12, 0x34}, 441), 441); len(v) != 480*4 || !bytes.Equal(v[:4], []byte{18, 52, 18, 52}) {
		t.Fatal("converter")
	}
}
