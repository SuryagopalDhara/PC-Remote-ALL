package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

type recorder struct {
	typed   string
	keys    []string
	pointer []int
}

func (r *recorder) text(s string) { r.typed += s }
func TestText(t *testing.T) {
	r := &recorder{}
	msg := []byte("বাংলা text é 🌿")
	if readText(bytes.NewReader(append([]byte{0, byte(len(msg))}, msg...)), r) != nil || r.typed != string(msg) {
		t.Fatal(r.typed)
	}
	for _, v := range [][]byte{{0, 1, 0}, {0, 2, 1}, {0, 1, 255}, {16, 1}, {0, 0}, {0, 1, 13}} {
		if readText(bytes.NewReader(v), r) == nil {
			t.Fatal(v)
		}
	}
}
func (r *recorder) key(v int, down bool)            { r.keys = append(r.keys, fmt.Sprint(v, "/", down)) }
func (r *recorder) mouse(x, y, v, h int, c, b byte) { r.pointer = []int{x, y, v, h, int(c), int(b)} }
func TestHeldInputs(t *testing.T) {
	r := new(recorder)
	var a inputs
	a.apply(1, []byte{0, 0, 4, 0, 0, 0, 0, 0}, r)
	a.apply(4, []byte{0, 0, 8, 129, 0, 0, 0, 0, 0}, r)
	a.apply(1, make([]byte, 8), r)
	if fmt.Sprint(r.keys) != "[65/true]" {
		t.Fatal(r.keys)
	}
	a.reset(r)
	if fmt.Sprint(r.keys) != "[65/true 65/false]" {
		t.Fatal(r.keys)
	}
	a.apply(2, []byte{1, 254, 3, 255, 1}, r)
	if fmt.Sprint(r.pointer) != "[-2 3 -1 1 1 1]" {
		t.Fatal(r.pointer)
	}
	a.reset(r)
	if fmt.Sprint(r.pointer) != "[0 0 0 0 1 0]" {
		t.Fatal(r.pointer)
	}
}
func TestAuthenticatedReports(t *testing.T) {
	cert, _, pin, e := identity()
	if e != nil {
		t.Fatal(e)
	}
	leaf, _ := x509.ParseCertificate(cert.Certificate[0])
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	for _, valid := range []bool{false, true, true} {
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		r := new(recorder)
		done := make(chan error, 1)
		go func() {
			raw, e := ln.Accept()
			if e != nil {
				done <- e
				return
			}
			done <- process(tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}), pin, r, func() {})
		}()
		c, e := tls.Dial("tcp4", ln.Addr().String(), &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12})
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		pass := "bad00000"
		if valid {
			pass = pin
		}
		if _, e = c.Write([]byte("PCR1" + pass)); e != nil {
			t.Fatal(e)
		}
		var status [1]byte
		if _, e = io.ReadFull(c, status[:]); e != nil || (status[0] == 1) != valid {
			t.Fatal(status, e)
		}
		if valid {
			c.Write([]byte{5, 0, 3, 0xe0, 0xa6, 0x95, 1, 1, 0, 4, 0, 0, 0, 0, 0, 0})
			if _, e = io.ReadFull(c, status[:]); e != nil || status[0] != 0 {
				t.Fatal("heartbeat", status, e)
			}
		}
		c.Close()
		<-done
		ln.Close()
		if (valid && r.typed != "ক") || (!valid && r.typed != "") {
			t.Fatal(r.typed)
		}
		if valid && len(r.keys) != 4 || !valid && len(r.keys) != 0 {
			t.Fatal(r.keys)
		}
	}
}
