package main

import (
	"os/exec"
)

func openGUI(link string) error {
	if nativeView(link) {
		return nil
	}
	if e := exec.Command("xdg-open", link).Start(); e != nil {
		return e
	}
	select {}
}
