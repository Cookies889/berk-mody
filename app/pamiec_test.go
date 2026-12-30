package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sztuczna instancja i storage.json CurseForge w katalogu tymczasowym.
func przygotuj(t *testing.T, storage string) (inst, plikCF string) {
	t.Helper()
	kat := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(kat, "config"))
	t.Setenv("APPDATA", filepath.Join(kat, "config"))
	inst = filepath.Join(kat, "inst")
	os.MkdirAll(inst, 0o755)
	os.WriteFile(filepath.Join(inst, "minecraftinstance.json"),
		[]byte(`{"name":"Berk","isMemoryOverride":false,"allocatedMemory":4096,"x":[1,2]}`), 0o644)
	plikCF = filepath.Join(kat, "config", "CurseForge", "storage.json")
	if storage != "" {
		os.MkdirAll(filepath.Dir(plikCF), 0o755)
		os.WriteFile(plikCF, []byte(storage), 0o600)
	}
	stary := czyCFOtwarty
	t.Cleanup(func() { czyCFOtwarty = stary })
	czyCFOtwarty = func() bool { return false }
	return inst, plikCF
}

const storageNapis = `{"a":1,"minecraft-settings":"{\"maxMemoryAllocation\":15840,\"javaArgs\":\"-XX:+UseG1GC\"}","b":"x"}`

func TestZapisObuMiejsc(t *testing.T) {
	inst, plikCF := przygotuj(t, storageNapis)
	if err := ustawPamiec(inst, 11264); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(inst, "minecraftinstance.json"))
	if string(b) != `{"name":"Berk","isMemoryOverride":true,"allocatedMemory":11264,"x":[1,2]}` {
		t.Fatalf("instancja: %s", b)
	}
	s, _ := os.ReadFile(plikCF)
	if string(s) != strings.Replace(storageNapis, "15840", "11264", 1) {
		t.Fatalf("storage: %s", s)
	}
	if m, ok := pamiecOgolnaCF(); !ok || m != 11264 {
		t.Fatalf("odczyt ogólnej: %d %v", m, ok)
	}
	if k, _ := os.ReadFile(plikCF + ".berk-kopia"); string(k) != storageNapis {
		t.Fatal("brak kopii storage.json")
	}
	if info, _ := os.Stat(plikCF); info.Mode().Perm() != 0o600 {
		t.Fatalf("prawa storage.json: %v", info.Mode().Perm())
	}
}

func TestZwyklyObiekt(t *testing.T) {
	inst, plikCF := przygotuj(t, `{"minecraft-settings":{"maxMemoryAllocation": 8192}}`)
	if err := ustawPamiec(inst, 6144); err != nil {
		t.Fatal(err)
	}
	if s, _ := os.ReadFile(plikCF); string(s) != `{"minecraft-settings":{"maxMemoryAllocation": 6144}}` {
		t.Fatalf("storage: %s", s)
	}
}

func TestOtwartyCurseForge(t *testing.T) {
	inst, plikCF := przygotuj(t, storageNapis)
	czyCFOtwarty = func() bool { return true }
	if err := ustawPamiec(inst, 11264); err != bladCFOtwarty {
		t.Fatalf("oczekiwany bladCFOtwarty, jest %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(inst, "minecraftinstance.json"))
	s, _ := os.ReadFile(plikCF)
	if !strings.Contains(string(b), `"allocatedMemory":4096`) || string(s) != storageNapis {
		t.Fatal("przy otwartym CurseForge pliki się zmieniły")
	}
}

func TestBezStorage(t *testing.T) {
	inst, _ := przygotuj(t, "")
	if err := ustawPamiec(inst, 8192); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(inst, "minecraftinstance.json"))
	if !strings.Contains(string(b), `"allocatedMemory":8192`) {
		t.Fatalf("instancja: %s", b)
	}
}

func TestStorageBezPola(t *testing.T) {
	inst, plikCF := przygotuj(t, `{"inne":"{\"cos\":1}"}`)
	if err := ustawPamiec(inst, 8192); err != nil {
		t.Fatal(err)
	}
	if s, _ := os.ReadFile(plikCF); string(s) != `{"inne":"{\"cos\":1}"}` {
		t.Fatalf("storage bez pola zmieniony: %s", s)
	}
}
