//go:build !windows

package main

func (r *receiver) captureLoop(epoch uint64) {}
