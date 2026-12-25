package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestPhoneCamera18(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for y := 0; y < 36; y++ {
		for x := 0; x < 64; x++ {
			c := uint8(23)
			if x > 31 {
				c = 232
			}
			im.SetRGBA(x, y, color.RGBA{c, c, c, 255})
		}
	}
	var b bytes.Buffer
	b.Write([]byte{0, 0, 100, 0, 0})
	if e := jpeg.Encode(&b, im, nil); e != nil {
		t.Fatal(e)
	}
	data := b.Bytes()
	frame := make([]byte, cameraBytes)
	for turn := byte(0); turn < 4; turn++ {
		for mirror := byte(0); mirror < 2; mirror++ {
			data[0] = turn
			data[1] = mirror
			data[3] = mirror * 60
			if e := video18(data, frame); e != nil {
				t.Fatal(e)
			}
			a, z := frame[360*camW+100], frame[360*camW+1180]
			if turn%2 == 1 {
				if a != 16 || z != 16 {
					t.Fatal("pillarbox is not black")
				}
				a, z = frame[64*camW+640], frame[660*camW+640]
			}
			if turn >= 2 {
				a, z = z, a
			}
			if mirror == 1 && turn%2 == 0 {
				a, z = z, a
			}
			if a >= 48 || z <= 194 || frame[camW*camH] != 128 {
				t.Fatalf("turn=%d mirror=%d Y=%d,%d", turn, mirror, a, z)
			}
		}
	}
	data[0] = 4
	if video18(data, frame) == nil || video18(nil, frame) == nil || video18(make([]byte, 12), frame) == nil {
		t.Fatal("malformed input accepted")
	}
}
func TestPhoneMic18(t *testing.T) {
	want := []int16{-32768, -63, -1, 0, 1, 64, 32767}
	var mono bytes.Buffer
	binary.Write(&mono, binary.LittleEndian, want)
	out := make([]byte, mono.Len()*4)
	if mic18(mono.Bytes(), out) != len(out) || mic18(mono.Bytes(), out[:5]) != 0 || mic18([]byte{33}, out) != 0 {
		t.Fatal("packet length")
	}
	for i, v := range want {
		for _, pos := range []int{i * 8, i*8 + 4} {
			if got := int32(binary.LittleEndian.Uint32(out[pos:])); got != int32(v)<<16 {
				t.Errorf("%d: %d", pos, got)
			}
		}
	}
}
func TestPhoneSession18(t *testing.T) {
	r := &receiver{}
	s := &r.studio
	s.Flags = 7
	s.WebMic = true
	s.WebLive = true
	s.NativeCamera = true
	s.NativeMic = true
	s.webPCM = []byte{1}
	s.nativeAudio = []byte{2}
	s.nativeFrame = []byte{3}
	s.set(5)
	if s.WebMic || s.WebLive || s.NativeMic || s.webPCM != nil || s.nativeAudio != nil || s.webGen == 0 || !s.NativeCamera || s.nativeFrame == nil {
		t.Fatal("mic-only stop")
	}
	r.stopOutputs()
	if s.NativeCamera || s.nativeFrame != nil || s.camGen == 0 || s.Flags != 5 {
		t.Fatal("output stop")
	}
	gen, web, cam := s.nativeMicGen, s.webGen, s.camGen
	s.reset()
	if gen == s.nativeMicGen || web == s.webGen || cam == s.camGen || s.Flags != 0 {
		t.Fatal("disconnect did not expire the session")
	}
}
