package main

import (
	"bytes"
	"encoding/base64"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
)

func resizeArt(data []byte) string {
	cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 5000 || cfg.Height > 5000 || cfg.Width*cfg.Height > 14000000 {
		return ""
	}
	src, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return ""
	}
	w, h := cfg.Width, cfg.Height
	side := min(w, h)
	crop := image.Rect((w-side)/2, (h-side)/2, (w-side)/2+side, (h-side)/2+side)
	for _, target := range []int{720, 576, 448, 320} {
		n := min(side, target)
		dst := image.NewRGBA(image.Rect(0, 0, n, n))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
		for _, q := range []int{95, 90, 85} {
			var b bytes.Buffer
			if jpeg.Encode(&b, dst, &jpeg.Options{Quality: q}) == nil && b.Len() < 145000 {
				return base64.StdEncoding.EncodeToString(b.Bytes())
			}
		}
	}
	return ""
}
