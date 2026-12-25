//go:build !windows && !darwin && !linux

package main

type desktop struct{}

func (desktop) text(value string) {}

func (desktop) key(v int, down bool)            { _ = v; _ = down }
func (desktop) mouse(x, y, v, h int, c, b byte) {}
