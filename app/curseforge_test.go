package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkGry(t *testing.T) {
	d := t.TempDir()
	zapisz := func(s string) { os.WriteFile(filepath.Join(d, "minecraftinstance.json"), []byte(s), 0o644) }
	if linkGry(d) != "" {
		t.Fatal("link bez pliku instancji")
	}
	zapisz(`{"guid":"db7301ff-e4f0-4625-b359-60c0157a6ece"}`)
	if l := linkGry(d); l != "curseforge://launch-game?gameId=432&instanceId=db7301ff-e4f0-4625-b359-60c0157a6ece" {
		t.Fatal(l)
	}
	zapisz(`{"guid":"x&code=zly"}`)
	if linkGry(d) != "" {
		t.Fatal("zły identyfikator przeszedł")
	}
}

func TestToGra(t *testing.T) {
	for _, p := range []struct {
		n, c string
		tak  bool
	}{{"java", "java\x00--gameDir\x00/x", true}, {"javaw.exe", "javaw.exe --gameDir C:", true}, {"java.prawdziwa", "a --gameDir b", true},
		{"java", "java -version", false}, {"python3", "straz.py java --gameDir x", false}, {"bwrap", "bwrap java --gameDir x", false}} {
		if toGra(p.n, p.c) != p.tak {
			t.Fatal(p)
		}
	}
}

func TestStareUstawieniaMajaOpcjeWlaczona(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	u := ustawienia{Adres: "http://a", Folder: "/b"}
	if err := zapiszUstawienia(u); err != nil || wczytajUstawienia().BezCF {
		t.Fatal("opcja ma być domyślnie włączona", err)
	}
	u.BezCF = true
	zapiszUstawienia(u)
	if wczytajUstawienia() != u {
		t.Fatal("wyłączenie się nie zapisało")
	}
}
