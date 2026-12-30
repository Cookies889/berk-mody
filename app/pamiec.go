// Pamięć gry: ile naprawdę dostaje Minecraft z CurseForge i zapis suwaka.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

const (
	pamiecMin   = 4096  // poniżej paczka z ponad 200 modami nie wstaje
	pamiecSufit = 16384 // więcej nic nie daje, a pauzy GC rosną
	pamiecKrok  = 512
)

// Ustawienia ogólne CurseForge (Settings > Minecraft > Allocated Memory).
func plikUstawienCF() string {
	kat, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(kat, "CurseForge", "storage.json")
}

func pamiecOgolnaCF() (int, bool) {
	p := plikUstawienCF()
	if p == "" {
		return 0, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, false
	}
	return pamiecZUstawienCF(b)
}

// pamiecZUstawienCF czyta maxMemoryAllocation z treści storage.json.
func pamiecZUstawienCF(b []byte) (int, bool) {
	var st map[string]json.RawMessage
	if json.Unmarshal(b, &st) != nil {
		return 0, false
	}
	raw, ok := st["minecraft-settings"]
	if !ok {
		return 0, false
	}
	// Zwykle napis z JSON-em w środku, na wszelki wypadek też zwykły obiekt.
	var napis string
	if json.Unmarshal(raw, &napis) == nil {
		raw = json.RawMessage(napis)
	}
	var mc struct {
		Max int `json:"maxMemoryAllocation"`
	}
	if json.Unmarshal(raw, &mc) != nil || mc.Max <= 0 {
		return 0, false
	}
	return mc.Max, true
}

// pamiecGry zwraca pamięć, z którą CurseForge uruchomi grę, i skąd ją bierze.
// Pole allocatedMemory liczy się tylko przy własnym ustawieniu profilu
// (isMemoryOverride), inaczej CurseForge bierze ustawienie ogólne.
func pamiecGry(d daneInstancji) (mb int, wlasna bool) {
	if d.WlasnaPamiec {
		return d.Pamiec, true
	}
	if mb, ok := pamiecOgolnaCF(); ok {
		return mb, false
	}
	return 0, false
}

// Najwyższa wartość suwaka: RAM komputera minus 4 GB dla systemu, najwyżej 16 GB.
func pamiecMaks() int {
	m := pamiecSufit
	if sys := pamiecSystemu(); sys > 0 && sys-4096 < m {
		m = sys - 4096
	}
	m -= m % pamiecKrok
	if m < pamiecMin {
		m = pamiecMin
	}
	return m
}

var (
	wzorPamieci   = regexp.MustCompile(`"allocatedMemory"\s*:\s*-?\d+`)
	wzorWlasnej   = regexp.MustCompile(`"isMemoryOverride"\s*:\s*(true|false)`)
	bladZakresu   = errors.New("poza zakresem")
	bladInstancji = errors.New("brak pól pamięci w minecraftinstance.json")
	bladCFOtwarty = errors.New("CurseForge jest otwarty")
	// Liczba w "maxMemoryAllocation", także w napisie z JSON-em (cudzysłowy z ukośnikiem).
	wzorOgolnej = regexp.MustCompile(`(\\?"maxMemoryAllocation\\?"\s*:\s*)\d+`)
	// Podmieniana w próbach, żeby nie zależały od otwartego CurseForge.
	czyCFOtwarty = curseforgeOtwarty
)

// ustawPamiec zapisuje pamięć gry w dwóch miejscach CurseForge:
// własne ustawienie profilu (minecraftinstance.json) i ustawienie ogólne
// (storage.json). Otwarty CurseForge trzyma swoje dane w pamięci i przy
// starcie gry nadpisuje oba pliki starymi wartościami, więc wtedy nic
// nie zapisujemy. Zmieniamy tylko liczby w tekście, reszta zostaje bajt w bajt.
func ustawPamiec(inst string, mb int) error {
	if mb < pamiecMin || mb > pamiecMaks() || mb%pamiecKrok != 0 {
		return bladZakresu
	}
	if czyCFOtwarty() {
		return bladCFOtwarty
	}
	plik := filepath.Join(inst, "minecraftinstance.json")
	b, err := os.ReadFile(plik)
	if err != nil {
		return err
	}
	if len(wzorPamieci.FindAllIndex(b, 2)) != 1 || len(wzorWlasnej.FindAllIndex(b, 2)) != 1 {
		return bladInstancji
	}
	nowy := wzorPamieci.ReplaceAll(b, []byte(`"allocatedMemory":`+strconv.Itoa(mb)))
	nowy = wzorWlasnej.ReplaceAll(nowy, []byte(`"isMemoryOverride":true`))
	var d daneInstancji
	if err := json.Unmarshal(nowy, &d); err != nil || d.Pamiec != mb || !d.WlasnaPamiec {
		return fmt.Errorf("zmieniony plik się nie czyta, nic nie zapisałem")
	}
	// Ogólne najpierw: gdy się nie uda, profil zostaje bez zmian.
	if err := ustawPamiecOgolna(mb); err != nil {
		return err
	}
	return zapiszZKopia(plik, b, nowy)
}

// ustawPamiecOgolna zmienia maxMemoryAllocation w storage.json CurseForge.
// Brak pliku albo pola to nie błąd: wtedy zostaje samo ustawienie profilu.
func ustawPamiecOgolna(mb int) error {
	plik := plikUstawienCF()
	if plik == "" {
		return nil
	}
	b, err := os.ReadFile(plik)
	if err != nil {
		return nil
	}
	if len(wzorOgolnej.FindAllIndex(b, 2)) != 1 {
		return nil
	}
	if _, ok := pamiecZUstawienCF(b); !ok {
		return nil
	}
	nowy := wzorOgolnej.ReplaceAll(b, []byte("${1}"+strconv.Itoa(mb)))
	if m, ok := pamiecZUstawienCF(nowy); !ok || m != mb {
		return fmt.Errorf("zmienione ustawienia CurseForge się nie czytają, nic nie zapisałem")
	}
	return zapiszZKopia(plik, b, nowy)
}

// zapiszZKopia robi raz kopię .berk-kopia i podmienia plik przez plik tymczasowy.
func zapiszZKopia(plik string, stary, nowy []byte) error {
	info, err := os.Stat(plik)
	if err != nil {
		return err
	}
	kopia := plik + ".berk-kopia"
	if _, err := os.Stat(kopia); errors.Is(err, os.ErrNotExist) {
		os.WriteFile(kopia, stary, info.Mode().Perm()) // pierwsza kopia, gdyby trzeba było wrócić
	}
	tmp := plik + ".berk-tmp"
	if err := os.WriteFile(tmp, nowy, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, plik)
}
