// A local, user-started Windows input receiver. Pairing lock does not interrupt a live session.
// Four fixed-length HID reports, heartbeat and bounded single-line UTF-8 text.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/pbkdf2"
	"io"
	"math/big"
	"net"
	"runtime"
	"sort"
	"sync"
	"time"
	"unicode/utf8"
)

const port = 41762

type endpoint struct {
	name    string
	ip      net.IP
	network *net.IPNet
}

func choices() []endpoint {
	var list []endpoint
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, addr := range addresses {
			n, ok := addr.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			list = append(list, endpoint{iface.Name, n.IP.To4(), n})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	return list
}
func identity() (tls.Certificate, string, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", "", err
	}
	v, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return tls.Certificate{}, "", "", err
	}
	cert := x509.Certificate{DNSNames: []string{"localhost", "text-v1.localhost", "remote-v2.localhost"}, SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "PC Remote"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(5, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if runtime.GOOS == "linux" {
		cert.DNSNames = []string{"localhost", "remote-v2.localhost"}
	}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", "", err
	}
	hash := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, fmt.Sprintf("%X", hash[:6]), fmt.Sprintf("%08d", v.Int64()), nil
}

var sizes = [5]int{0, 8, 5, 2, 9}

func process(c net.Conn, pin string, out output, announce func()) error {
	return session(c, out, func(p string, v2 bool) bool { return subtle.ConstantTimeCompare([]byte(pin), []byte(p)) == 1 }, announce, nil)
}

type nowPlaying struct {
	Position, Duration   int64
	CanSeek              bool
	Title, Artist, Cover string
	Playing              bool
	Active               bool
}
type statusPacket struct {
	PadMode     string
	PadWarning  string
	PadPress    uint32
	V19         bool
	PadSeq      uint32
	V16         bool
	V17         bool
	Studio      sharing
	Problem     string
	Platform    string
	NoLED       bool
	YouTube     bool
	App         string
	Caps, Shift bool
	Volume      int
	Mute        bool
	Song        nowPlaying
	Picture     string
}

func session(c net.Conn, out output, allow func(string, bool) bool, announce func(), syncState func() statusPacket, host ...*receiver) error {
	defer c.Close()
	c.SetDeadline(time.Now().Add(7 * time.Second))
	var kind [4]byte
	if _, err := io.ReadFull(c, kind[:]); err != nil {
		return err
	}
	var pass []byte
	v2 := string(kind[:]) == "PCR2"
	if v2 {
		var n [2]byte
		if _, err := io.ReadFull(c, n[:]); err != nil {
			return err
		}
		count := int(binary.BigEndian.Uint16(n[:]))
		if count < 1 || count > 256 {
			return errors.New("bad length")
		}
		pass = make([]byte, count)
	} else if string(kind[:]) == "PCR1" {
		pass = make([]byte, 8)
	} else {
		return errors.New("unsupported protocol")
	}
	if _, err := io.ReadFull(c, pass); err != nil {
		return err
	}
	if !utf8.Valid(pass) || !allow(string(pass), v2) {
		c.Write([]byte{0})
		return errors.New("pairing rejected")
	}
	if _, err := c.Write([]byte{1}); err != nil {
		return err
	}
	announce()
	lastArt := ""
	var state inputs
	var pad padRouter
	defer pad.close()
	defer state.reset(out)
	var buf [9]byte
	for {
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.ReadFull(c, buf[:1]); err != nil {
			return err
		}
		id := int(buf[0])
		if id == 12 && v2 && len(host) == 1 {
			if _, err := io.ReadFull(c, buf[:1]); err != nil {
				return err
			}
			if buf[0] > 3 {
				return errors.New("invalid gamepad mode")
			}
			if pad.wanted != buf[0] {
				pad.configure(buf[0], &state, out)
				host[0].showPad(&pad, nil)
			}
			continue
		}
		if v2 && id >= 7 && id <= 11 && len(host) == 1 {
			if err := host[0].studioReport(c, id); err != nil {
				return err
			}
			continue
		}
		if id == 6 && v2 && syncState != nil {
			st := syncState()
			st.PadMode, st.PadSeq = pad.mode, pad.seq
			st.V19 = len(host) == 1
			st.PadPress = pad.presses
			st.PadWarning = pad.warning
			st.Platform = runtime.GOOS
			st.V16 = len(host) == 1
			st.V17 = st.V16
			if st.Song.Cover != "" {
				st.Picture = fmt.Sprintf("%x", sha256.Sum256([]byte(st.Song.Cover)))
			}
			if st.Picture == lastArt {
				st.Song.Cover = ""
			}
			lastArt = st.Picture
			data, err := json.Marshal(st)
			if err != nil || len(data) > 220000 {
				return errors.New("invalid status")
			}
			var prefix [5]byte
			prefix[0] = 6
			binary.BigEndian.PutUint32(prefix[1:], uint32(len(data)))
			if _, err = c.Write(append(prefix[:], data...)); err != nil {
				return err
			}
			continue
		}
		if id == 0 {
			if _, err := c.Write([]byte{0}); err != nil {
				return err
			}
			continue
		}
		// Explicit Unicode text. Report 5 has a two-byte byte count followed by UTF-8.
		if id == 5 {
			if err := readText(c, out); err != nil {
				return err
			}
			continue
		}
		if id >= len(sizes) {
			return errors.New("invalid report")
		}
		data := buf[:sizes[id]]
		if _, err := io.ReadFull(c, data); err != nil {
			return err
		}
		if id == 4 {
			sent := pad.accept(data)
			if len(host) == 1 && pad.mode != "" {
				host[0].showPad(&pad, data)
			}
			if sent {
				continue
			}
		}
		state.apply(id, data, out)
		if id == 1 && (pad.wanted == 2 || pad.wanted == 3) {
			pad.seq++
			active := false
			for _, k := range data {
				if k != 0 {
					active = true
					break
				}
			}
			if active {
				pad.presses++
			}
			if len(host) == 1 {
				host[0].showKeyPad(&pad, active)
			}
		}
		if (id == 1 || id == 4) && pad.mode != "" {
			if win, ok := out.(interface{ keyBlocked() bool }); ok {
				pad.warning = ""
				if win.keyBlocked() {
					pad.warning = "Windows rejected keyboard input. Focus the game and use normal user permissions."
				}
			}
		}
	}
}
func readText(c io.Reader, out output) error {
	var size [2]byte
	if _, err := io.ReadFull(c, size[:]); err != nil {
		return err
	}
	n := int(binary.BigEndian.Uint16(size[:]))
	if n < 1 || n > 4096 {
		return errors.New("invalid text length")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(c, data); err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return errors.New("invalid text encoding")
	}
	for _, r := range string(data) {
		if r < 32 || r == 127 {
			return errors.New("unexpected control character")
		}
	}
	out.text(string(data))
	return nil
}

type settings struct {
	CameraKey                                         string
	Key, Cert, Salt, Hash                             []byte
	Media, Apps, Discover, BootLock, Locked, Welcomed bool
}

func (c *settings) set(p string) error {
	if !utf8.ValidString(p) || utf8.RuneCountInString(p) < 10 || utf8.RuneCountInString(p) > 64 {
		return errors.New("Use 10 to 64 characters.")
	}
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return e
	}
	c.Salt = salt
	c.Hash = pbkdf2.Key([]byte(p), salt, 600000, 32, sha256.New)
	return nil
}
func (c settings) matches(password, pin string, v2 bool) bool {
	if len(c.Hash) == 0 {
		return len(pin) == 8 && subtle.ConstantTimeCompare([]byte(password), []byte(pin)) == 1
	}
	return v2 && subtle.ConstantTimeCompare(pbkdf2.Key([]byte(password), c.Salt, 600000, 32, sha256.New), c.Hash) == 1
}
func (c *settings) pair() (tls.Certificate, string, string, error) {
	fresh, _, pin, e := identity()
	if e != nil {
		return fresh, "", "", e
	}
	leaf, err := x509.ParseCertificate(c.Cert)
	key, kerr := x509.ParseECPrivateKey(c.Key)
	if err == nil && kerr == nil && leaf.NotAfter.After(time.Now().Add(24*time.Hour)) && key.PublicKey.Equal(leaf.PublicKey) {
		fresh = tls.Certificate{Certificate: [][]byte{c.Cert}, PrivateKey: key}
	} else {
		c.Cert = fresh.Certificate[0]
		c.Key, e = x509.MarshalECPrivateKey(fresh.PrivateKey.(*ecdsa.PrivateKey))
		if e != nil {
			return fresh, "", "", e
		}
	}
	return fresh, fmt.Sprintf("%X", sha256.Sum256(c.Cert))[:12], pin, nil
}

type deviceState struct {
	CameraInstalled, MicInstalled, Windows11                           bool
	Pad                                                                padDisplay
	CameraURL                                                          string
	Studio                                                             sharing
	Windows                                                            bool
	Name, ID, Pin, Peer, Issue, Error                                  string
	Addresses                                                          []string
	Password, Start, Apps, Media, Locked, Discover, BootLock, Welcomed bool
}
type receiver struct {
	sync.Mutex
	cfg        settings
	view       deviceState
	cert       tls.Certificate
	pin        string
	conn       net.Conn
	failures   int
	pauseUntil time.Time
	telemetry  statusPacket
	studio     studioState
	cameraURL  string
}

func (r *receiver) snapshot() deviceState {
	r.Lock()
	defer r.Unlock()
	s := r.view
	s.Studio = r.studio.sharing
	if s.Studio.Broadcast {
		s.CameraURL = r.cameraURL
	}
	s.Windows = runtime.GOOS == "windows"
	s.Media = r.cfg.Media
	s.Apps = r.cfg.Apps
	s.Locked = r.cfg.Locked
	s.Discover = r.cfg.Discover
	s.BootLock = r.cfg.BootLock
	s.Welcomed = r.cfg.Welcomed
	s.Password = len(r.cfg.Hash) > 0
	if !s.Password && !s.Locked {
		s.Pin = r.pin
	}
	if r.pauseUntil.After(time.Now()) {
		s.Issue = "Too many attempts. Pairing is paused for one minute."
	}
	return s
}
func (r *receiver) drop() {
	if r.conn != nil {
		r.conn.Close()
	}
	r.studio.reset()
	r.view.Peer = ""
	r.view.Pad = padDisplay{}
	r.telemetry = statusPacket{Volume: -1}
}
func (r *receiver) accept(c *net.TCPConn) {
	defer c.Close()
	r.Lock()
	if r.cfg.Locked || r.conn != nil || time.Now().Before(r.pauseUntil) {
		r.Unlock()
		return
	}
	r.conn = c
	r.Unlock()
	defer func() {
		r.Lock()
		r.conn = nil
		r.studio.reset()
		r.view.Peer = ""
		r.view.Pad = padDisplay{}
		r.telemetry = statusPacket{Volume: -1}
		r.Unlock()
	}()
	c.SetNoDelay(true)
	conn := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{r.cert}, MinVersion: tls.VersionTLS12, SessionTicketsDisabled: true})
	session(conn, desktop{}, func(p string, v2 bool) bool {
		r.Lock()
		cfg, pin := r.cfg, r.pin
		r.Unlock()
		ok := cfg.matches(p, pin, v2)
		r.Lock()
		defer r.Unlock()
		if r.cfg.Locked || !ok || !subtleSameHash(cfg.Hash, r.cfg.Hash) {
			r.failures++
			if r.failures >= 5 {
				r.pauseUntil = time.Now().Add(time.Minute)
				r.failures = 0
			}
			return false
		}
		r.failures = 0
		r.view.Peer = c.RemoteAddr().(*net.TCPAddr).IP.String()
		return true
	}, func() {},
		func() statusPacket {
			r.Lock()
			defer r.Unlock()
			s := r.telemetry
			s.Studio = r.studio.sharing
			r.telemetry.Problem = ""
			if !r.cfg.Media {
				s.Song = nowPlaying{}
				s.YouTube = false
			}
			if !r.cfg.Apps {
				s.App = ""
				s.YouTube = false
			}
			return s
		}, r)
}
func (r *receiver) network() {
	listeners := map[string]*net.TCPListener{}
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	for {
		list := choices()
		ips := map[string]bool{}
		addresses := []string{}
		for _, d := range list {
			ip := d.ip.String()
			if ips[ip] {
				continue
			}
			ips[ip] = true
			if listeners[ip] == nil {
				l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: d.ip, Port: port})
				if e != nil {
					continue
				}
				listeners[ip] = l
				go func(network *net.IPNet) {
					for {
						c, err := l.AcceptTCP()
						if err != nil {
							return
						}
						addr := c.RemoteAddr().(*net.TCPAddr).IP
						if addr.IsPrivate() && network.Contains(addr) {
							go r.accept(c)
						} else {
							c.Close()
						}
					}
				}(d.network)
			}
			addresses = append(addresses, ip)
		}
		for ip, l := range listeners {
			if !ips[ip] {
				l.Close()
				delete(listeners, ip)
			}
		}
		r.Lock()
		r.view.Addresses = addresses
		r.view.Issue = ""
		if len(addresses) == 0 {
			r.view.Issue = "Connect to a private network or turn on USB tethering. Close other receivers."
		}
		r.Unlock()
		time.Sleep(3 * time.Second)
	}
}

// Replies contain no credentials. The phone verifies the displayed ID against the TLS certificate.
func (r *receiver) discover() {
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return
	}
	defer sock.Close()
	buf := make([]byte, 64)
	for {
		n, peer, e := sock.ReadFromUDP(buf)
		if e != nil {
			return
		}
		if string(buf[:n]) != "PCR2 FIND LOCAL" || !peer.IP.IsPrivate() {
			continue
		}
		s := r.snapshot()
		if !s.Discover || s.Locked {
			continue
		}
		for _, d := range choices() {
			if d.network.Contains(peer.IP) {
				b, _ := json.Marshal(map[string]any{"id": s.ID, "name": s.Name, "password": s.Password})
				sock.WriteToUDP(b, peer)
				break
			}
		}
	}
}

func subtleSameHash(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }
