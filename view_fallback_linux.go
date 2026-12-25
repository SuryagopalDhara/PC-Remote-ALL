//go:build !amd64 && !arm64

package main

func nativeView(string) bool { return false }
