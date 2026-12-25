//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

func main() {
	arch := os.Getenv("PROCESSOR_ARCHITEW6432")
	if arch == "" {
		arch = os.Getenv("PROCESSOR_ARCHITECTURE")
	}
	cpu := map[string]string{"AMD64": "amd64", "ARM64": "arm64", "X86": "386"}[strings.ToUpper(arch)]
	if cpu == "" {
		cpu = "386"
	}
	exe, e := os.Executable()
	if e == nil {
		e = exec.Command(filepath.Join(filepath.Dir(exe), "bin", "Receiver-"+cpu+".exe")).Start()
	}
	if e != nil {
		windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Extract the complete receiver folder before opening PC Remote."))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("PC Remote"))), 0x40)
	}
}
