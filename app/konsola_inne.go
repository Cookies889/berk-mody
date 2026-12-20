//go:build !windows

package main

import "os"

func wlaczKolory() {
	if st, err := os.Stdout.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		kolory = false
	}
}
