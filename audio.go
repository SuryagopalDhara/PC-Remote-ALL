package main

import (
	"encoding/binary"
	"math"
)

// The phone always receives 48 kHz stereo PCM16. Keep phase across capture packets.
type converter struct {
	frequency, channels, bits, step, phase int
	floats                                 bool
}

func (a converter) sample(p []byte) int16 {
	if a.floats {
		f := math.Float32frombits(binary.LittleEndian.Uint32(p))
		if math.IsNaN(float64(f)) {
			return 0
		}
		return int16(max(float32(-1), min(float32(1), f)) * 32767)
	}
	off := a.bits/8 - 2
	return int16(binary.LittleEndian.Uint16(p[off:]))
}
func (a *converter) convert(p []byte, frames int) []byte {
	out := make([]byte, 0, frames*4)
	for i := 0; i < frames; i++ {
		a.phase += 48000
		if a.phase < a.frequency {
			continue
		}
		var left, right int16
		if p != nil {
			v := p[i*a.step:]
			left = a.sample(v)
			right = left
			if a.channels > 1 {
				right = a.sample(v[a.bits/8:])
			}
		}
		for a.phase >= a.frequency {
			out = append(out, byte(left), byte(left>>8), byte(right), byte(right>>8))
			a.phase -= a.frequency
		}
	}
	return out
}
