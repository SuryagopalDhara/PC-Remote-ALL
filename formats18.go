package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
)

const camW, camH = 1280, 720
const cameraBytes = camW * camH * 3 / 2

// Map the rotated crop to an even NV12 rectangle, preserving its aspect ratio.
func video18(raw, frame []byte) error {
	if len(raw) < 10 || len(frame) != cameraBytes || raw[0] > 3 || raw[1] > 1 {
		return errors.New("invalid frame")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw[5:]))
	if err != nil || cfg.Width < 2 || cfg.Height < 2 || cfg.Width > 1920 || cfg.Height > 1920 || cfg.Width*cfg.Height > 1920*1080 {
		return errors.New("invalid dimensions")
	}
	im, err := jpeg.Decode(bytes.NewReader(raw[5:]))
	if err != nil {
		return err
	}
	src, ok := im.(*image.YCbCr)
	if !ok {
		return errors.New("expected colour JPEG")
	}
	w, h := cfg.Width, cfg.Height
	turn, mirror := raw[0], raw[1] == 1
	a, b := w, h
	if turn%2 == 1 {
		a, b = h, w
	}
	dw, dh := min(camW, camH*a/b)&^1, min(camH, camW*b/a)&^1
	left, top := ((camW-dw)/2)&^1, ((camH-dh)/2)&^1
	for i := range frame[:camW*camH] {
		frame[i] = 16
	}
	for i := camW * camH; i < len(frame); i++ {
		frame[i] = 128
	}
	bright := max(60, min(150, int(raw[2])))
	soft := min(int(raw[3]), 100)
	var yTable, uvTable [256]byte
	for i := 0; i < 256; i++ {
		yTable[i] = byte(16 + min(219, (i*bright*219+12750)/25500))
		uvTable[i] = byte(128 + ((i-128)*224)/255)
	}
	var col [camW]int
	for x := 0; x < dw; x++ {
		j := x
		if mirror {
			j = dw - 1 - x
		}
		col[x] = (2*j + 1) * a / (dw * 2)
	}
	for y := 0; y < dh; y++ {
		v := (2*y + 1) * b / (dh * 2)
		for x := 0; x < dw; x++ {
			sx, sy := col[x], v
			switch turn {
			case 1:
				sx, sy = v, h-1-sx
			case 2:
				sx, sy = w-1-sx, h-1-v
			case 3:
				sx, sy = w-1-v, sx
			}
			off := sy*src.YStride + sx
			value := int(src.Y[off])
			if soft != 0 && sx > 0 && sy > 0 && sx < w-1 && sy < h-1 {
				neighbors := int(src.Y[off-1]) + int(src.Y[off+1]) + int(src.Y[off-src.YStride]) + int(src.Y[off+src.YStride])
				value = (value*(500-4*soft) + neighbors*soft) / 500
			}
			frame[(y+top)*camW+left+x] = yTable[value]
			if (x|y)&1 == 0 {
				z := src.COffset(sx, sy)
				i := camW*camH + ((y+top)/2)*camW + x + left
				frame[i] = uvTable[src.Cb[z]]
				frame[i+1] = uvTable[src.Cr[z]]
			}
		}
	}
	return nil
}

// Input is signed mono PCM16. The capture endpoint consumes signed stereo PCM32.
// Preserve sign, duplicate channels and pad the low 16 bits with zero.
func mic18(mono, out []byte) int {
	if len(mono) == 0 || len(mono) > 1920 || len(mono)%2 != 0 || len(out) < 4*len(mono) {
		return 0
	}
	for j := 0; j < len(mono); j += 2 {
		p := out[j*4 : j*4+8]
		p[0], p[1], p[2], p[3] = 0, 0, mono[j], mono[j+1]
		copy(p[4:], p[:4])
	}
	return len(mono) * 4
}
