//go:build !windows

package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// RAM komputera w MB z /proc/meminfo (Linux); gdzie indziej 0.
func pamiecSystemu() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	sk := bufio.NewScanner(f)
	for sk.Scan() {
		p := strings.Fields(sk.Text())
		if len(p) >= 2 && p[0] == "MemTotal:" {
			kb, _ := strconv.Atoi(p[1])
			return kb / 1024
		}
	}
	return 0
}

// Czy CurseForge działa (proces o nazwie curseforge).
func curseforgeOtwarty() bool {
	pliki, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, p := range pliki {
		if b, err := os.ReadFile(p); err == nil && strings.HasPrefix(strings.TrimSpace(string(b)), "curseforge") {
			return true
		}
	}
	return false
}
