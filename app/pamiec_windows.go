//go:build windows

package main

import (
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

// RAM komputera w MB (GlobalMemoryStatusEx).
func pamiecSystemu() int {
	var st struct {
		Dlugosc   uint32
		Zajetosc  uint32
		Calosc    uint64
		Wolne     uint64
		PlikCal   uint64
		PlikWol   uint64
		WirtCal   uint64
		WirtWol   uint64
		WirtRozsz uint64
	}
	st.Dlugosc = uint32(unsafe.Sizeof(st))
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return 0
	}
	return int(st.Calosc / (1 << 20))
}

// Czy okno CurseForge jest otwarte.
func curseforgeOtwarty() bool {
	c := exec.Command("tasklist", "/FI", "IMAGENAME eq CurseForge.exe", "/NH")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := c.Output()
	return err == nil && strings.Contains(strings.ToLower(string(out)), "curseforge.exe")
}
