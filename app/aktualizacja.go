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

// zrodloAktualizacji można podmienić flagą -zrodlo-aktualizacji (testy na lokalnym serwerze).
var zrodloAktualizacji = "https://api.github.com/repos/" + repo + "/releases/latest"

func nazwaPliku() string {
	if runtime.GOOS == "windows" {
		return "Berk-Mody.exe"
	}
	return "berk-mody-linux"
}

type wydanie struct {
	Wersja  string
	Adres   string
	Skrot   string
	Rozmiar int64
}

// najnowszeWydanie zwraca wydanie nowsze od tej aplikacji albo nil, gdy takiego nie ma.
func najnowszeWydanie() (*wydanie, error) {
	c := &http.Client{Timeout: 8 * time.Second}
	req, _ := http.NewRequest("GET", zrodloAktualizacji, nil)
	req.Header.Set("User-Agent", "berk-mody")
	req.Header.Set("Accept", "application/vnd.github+json")
	r, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, errors.New(r.Status)
	}
	var w struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&w); err != nil {
		return nil, err
	}
	nowa := strings.TrimPrefix(w.Tag, "v")
	if !nowsza(nowa, wersjaAplikacji) {
		return nil, nil
	}
	for _, a := range w.Assets {
		if a.Name == nazwaPliku() {
			return &wydanie{nowa, a.URL, strings.TrimPrefix(a.Digest, "sha256:"), a.Size}, nil
		}
	}
	return nil, nil
}

// sciezkaStartu to plik, z którego aplikacja wystartowała. Liczona raz, bo po podmianie
// pliku Linux wskazuje przez /proc/self/exe na przemianowaną starą kopię.
var sciezkaStartu, bladSciezki = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}()

func plikAplikacji() (string, error) { return sciezkaStartu, bladSciezki }

// aktualizuj (tryb -konsola) sprawdza najnowsze wydanie na GitHubie. Gdy jest nowsze,
// podmienia plik aplikacji i uruchamia nową wersję. Zwraca (kod, true), gdy nowa wersja
// już się wykonała i ta ma się tylko zamknąć.
func aktualizuj() (int, bool) {
	exe, err := plikAplikacji()
	if err != nil {
		return 0, false
	}
	os.Remove(exe + ".stara")
	w, err := najnowszeWydanie()
	if err != nil || w == nil {
		return 0, false
	}
	fmt.Println(pogrub("> Aktualizuję aplikację " + wersjaAplikacji + " -> " + w.Wersja))
	if err := podmien(exe, w, nil); err != nil {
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

// licznik przekazuje postęp pobierania (bajty) dalej.
type licznik struct {
	n      int64
	razem  int64
	postep func(n, razem int64)
}

func (l *licznik) Write(p []byte) (int, error) {
	l.n += int64(len(p))
	if l.postep != nil {
		l.postep(l.n, l.razem)
	}
	return len(p), nil
}

// podmien pobiera nową wersję obok, sprawdza sumę i dopiero wtedy zamienia pliki.
func podmien(exe string, w *wydanie, postep func(n, razem int64)) error {
	r, err := (&http.Client{Timeout: 5 * time.Minute}).Get(w.Adres)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New(r.Status)
	}
	razem := r.ContentLength
	if razem <= 0 {
		razem = w.Rozmiar
	}
	tmp := exe + ".nowa"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, &licznik{razem: razem, postep: postep}), r.Body)
	f.Close()
	if err == nil && n < 1<<20 {
		err = errors.New("plik za mały")
	}
	if err == nil && w.Skrot != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), w.Skrot) {
		err = errors.New("zła suma pliku")
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// Działającego .exe nie da się nadpisać, ale da się go przemianować.
	os.Remove(exe + ".stara")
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
