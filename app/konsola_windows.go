//go:build windows

package main

import "syscall"

// Włącza UTF-8 (polskie litery) i kolory ANSI w konsoli Windows.
func wlaczKolory() {
	k := syscall.NewLazyDLL("kernel32.dll")
	k.NewProc("SetConsoleOutputCP").Call(65001)
	k.NewProc("SetConsoleCP").Call(65001)
	h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	if err != nil {
		kolory = false
		return
	}
	var tryb uint32
	if r, _, _ := k.NewProc("GetConsoleMode").Call(uintptr(h), uintptr(unsafePtr(&tryb))); r == 0 {
		kolory = false
		return
	}
	if r, _, _ := k.NewProc("SetConsoleMode").Call(uintptr(h), uintptr(tryb|0x0004)); r == 0 {
		kolory = false
	}
}
