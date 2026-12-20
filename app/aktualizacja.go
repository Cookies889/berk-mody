package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Repozytorium z wydaniami aplikacji (GitHub Releases).
const repo = "Cookies889/berk-mody"

func nazwaPliku() string {
	if runtime.GOOS == "windows" {
		return "Berk-Mody.exe"
	}
	return "berk-mody-linux"
}

// aktualizuj sprawdza najnowsze wydanie na GitHubie. Gdy jest nowsze, podmienia
// plik aplikacji i uruchamia nową wersję. Zwraca (kod, true), gdy nowa wersja
// już się wykonała i ta ma się tylko zamknąć.
func aktualizuj() (int, bool) {
	exe, err := os.Executable()
	if err != nil {
		return 0, false
	}
	exe, _ = filepath.EvalSymlinks(exe)
	os.Remove(exe + ".stara")

	c := &http.Client{Timeout: 8 * time.Second}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("User-Agent", "berk-mody")
	req.Header.Set("Accept", "application/vnd.github+json")
	r, err := c.Do(req)
	if err != nil {
		return 0, false
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return 0, false
	}
	var w struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if json.NewDecoder(r.Body).Decode(&w) != nil {
		return 0, false
	}
	nowa := strings.TrimPrefix(w.Tag, "v")
	if !nowsza(nowa, wersjaAplikacji) {
		return 0, false
	}
	var adres, skrot string
	for _, a := range w.Assets {
		if a.Name == nazwaPliku() {
			adres, skrot = a.URL, strings.TrimPrefix(a.Digest, "sha256:")
		}
	}
	if adres == "" {
		return 0, false
	}

	fmt.Println(pogrub("> Aktualizuję aplikację " + wersjaAplikacji + " -> " + nowa))
	if err := podmien(exe, adres, skrot); err != nil {
		uwaga("Nie udało się zaktualizować (" + err.Error() + "). Działam na starej wersji.")
		return 0, false
	}
	dobrze("Zaktualizowano. Uruchamiam nową wersję.\n")
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), true
		}
		uwaga("Nie mogę uruchomić nowej wersji: " + err.Error() + ". Uruchom aplikację jeszcze raz.")
		return 1, true
	}
	return 0, true
}

func podmien(exe, adres, skrot string) error {
	r, err := (&http.Client{Timeout: 5 * time.Minute}).Get(adres)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New(r.Status)
	}
	tmp := exe + ".nowa"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), r.Body)
	f.Close()
	if err == nil && n < 1<<20 {
		err = errors.New("plik za mały")
	}
	if err == nil && skrot != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), skrot) {
		err = errors.New("zła suma pliku")
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// Działającego .exe nie da się nadpisać, ale da się go przemianować.
	if err := os.Rename(exe, exe+".stara"); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(exe+".stara", exe)
		return err
	}
	return nil
}
