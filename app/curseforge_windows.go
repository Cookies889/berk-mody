//go:build windows

package main

import (
	"os/exec"
	"strings"
	"syscall"
)

func ukryte(nazwa string, arg ...string) *exec.Cmd {
	c := exec.Command(nazwa, arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func graDziala() bool {
	out, err := ukryte("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`Get-CimInstance Win32_Process -Filter "Name='javaw.exe' OR Name='java.exe'" | ForEach-Object { $_.Name + ' ' + $_.CommandLine }`).Output()
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(out), "\n") {
		if toGra(l, l) {
			return true
		}
	}
	return false
}

// Bez /T: drzewo procesów CurseForge może zawierać uruchomioną grę.
func zakonczCurseForge(sila bool) {
	arg := []string{"/IM", "CurseForge.exe"}
	if sila {
		arg = append(arg, "/F")
	}
	ukryte("taskkill", arg...).Run()
}

func otworzLinkCF(link string) error {
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
