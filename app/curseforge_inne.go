//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func procesy(f func(pid int, nazwa, polecenie string)) {
	pliki, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, p := range pliki {
		n, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		pol, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "cmdline"))
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(p)))
		f(pid, strings.TrimSpace(string(n)), string(pol))
	}
}

func graDziala() (tak bool) {
	procesy(func(_ int, n, pol string) { tak = tak || toGra(n, pol) })
	return
}

// Prośba idzie do głównego procesu (bez --type), on sam zamyka resztę i zapisuje swoje dane.
func zakonczCurseForge(sila bool) {
	procesy(func(pid int, n, pol string) {
		if n != "curseforge" {
			return
		}
		if sila {
			syscall.Kill(pid, syscall.SIGKILL)
		} else if !strings.Contains(pol, "--type=") {
			syscall.Kill(pid, syscall.SIGTERM)
		}
	})
}

func otworzLinkCF(link string) error {
	prog := "xdg-open"
	if runtime.GOOS == "darwin" {
		prog = "open"
	}
	c := exec.Command(prog, link)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // CurseForge zostaje po zamknięciu tej aplikacji
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
