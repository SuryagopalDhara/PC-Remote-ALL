//go:build !windows && !linux

package main

func openPad() virtualPad { return nil }
