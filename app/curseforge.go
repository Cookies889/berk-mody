// CurseForge: zamknięcie na czas naprawy, ponowne otwarcie i start paczki.
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	wzorGuid        = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	bladGraDziala   = errors.New("Gra jest włączona. Zamknij ją i spróbuj jeszcze raz.")
	bladZamykaniaCF = errors.New("Nie mogę zamknąć CurseForge. Zamknij go ręcznie i spróbuj jeszcze raz.")
)

// linkGry to odnośnik, którym CurseForge uruchamia profil (ten sam co jego skrót na pulpicie).
// Puste, gdy instancja nie jest z CurseForge.
func linkGry(inst string) string {
	d, ok := czytajInstancje(inst)
	if !ok || !wzorGuid.MatchString(d.Guid) {
		return ""
	}
	return "curseforge://launch-game?" + url.Values{"instanceId": {d.Guid}, "gameId": {"432"}}.Encode()
}

// zamknijCurseForge najpierw prosi o zamknięcie, a dopiero po czasie zamyka na siłę.
// Gry nigdy nie zamyka: gdy działa, zwraca błąd i nic nie rusza.
func zamknijCurseForge() error {
	if graDziala() {
		return bladGraDziala
	}
	if !curseforgeOtwarty() {
		return nil
	}
	for _, sila := range []bool{false, true} {
		zakonczCurseForge(sila)
		for koniec := time.Now().Add(20 * time.Second); time.Now().Before(koniec); time.Sleep(250 * time.Millisecond) {
			if !curseforgeOtwarty() {
				time.Sleep(500 * time.Millisecond) // zwolnienie plików i blokady jednej kopii
				return nil
			}
		}
	}
	return bladZamykaniaCF
}

// ---------- strażnik gry ----------

// Lista z dysku tego komputera. Tylko jej wynik wolno zatwierdzić u strażnika:
// plik z malinki albo z innego adresu ma go zatrzymać.
const adresListyLokalnej = "http://127.0.0.1:25583"

func straznik(polecenie string) (jest, ok bool) {
	kat, err := os.UserHomeDir()
	if err != nil {
		return false, false
	}
	p := filepath.Join(kat, ".local", "share", "berk-straz", "straz.py")
	if _, err := os.Stat(p); err != nil {
		return false, false
	}
	return true, exec.Command("/usr/bin/python3", "-I", p, polecenie).Run() == nil
}

// zatwierdzUStraznika mówi strażnikowi o nowych modach. przedCzysto: przed naprawą
// wszystko zgadzało się z wzorcem, więc jedyną zmianą jest ta naprawa.
func zatwierdzUStraznika(adres string, przedCzysto bool) string {
	jest, ok := straznik("sprawdz")
	if !jest || ok {
		return ""
	}
	if adres == adresListyLokalnej && przedCzysto {
		if _, ok := straznik("zatwierdz"); ok {
			return ""
		}
	}
	return "Strażnik gry nie zna części plików, więc jej nie uruchomi."
}

// ---------- strona ----------

func (a *aplikacjaWeb) obsluzOpcje(w http.ResponseWriter, r *http.Request) {
	var d struct {
		SamCF *bool `json:"samCF"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&d) != nil || d.SamCF == nil {
		http.Error(w, "Złe dane.", 400)
		return
	}
	a.praca.Lock()
	defer a.praca.Unlock()
	a.ust.BezCF = !*d.SamCF
	if err := zapiszUstawienia(a.ust); err != nil {
		a.ust.BezCF = !a.ust.BezCF
		http.Error(w, "Nie zapisałem opcji.", 500)
		return
	}
	odpowiedz(w, map[string]bool{"samCF": !a.ust.BezCF})
}

// obsluzGraj uruchamia paczkę przez CurseForge i czeka, aż gra naprawdę ruszy.
func (a *aplikacjaWeb) obsluzGraj(w http.ResponseWriter, r *http.Request) {
	if !a.praca.TryLock() {
		http.Error(w, "Już pracuję.", 409)
		return
	}
	defer a.praca.Unlock()
	link := linkGry(a.ust.Folder)
	if link == "" {
		http.Error(w, "Tej paczki nie da się uruchomić przez CurseForge.", 409)
		return
	}
	if graDziala() {
		odpowiedz(w, map[string]bool{"ruszyla": true})
		return
	}
	if err := otworzLinkCF(link); err != nil {
		http.Error(w, "Nie mogę otworzyć CurseForge. Uruchom go ręcznie.", 500)
		return
	}
	for koniec := time.Now().Add(2 * time.Minute); time.Now().Before(koniec); {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(time.Second):
		}
		if graDziala() {
			odpowiedz(w, map[string]bool{"ruszyla": true})
			return
		}
	}
	odpowiedz(w, map[string]bool{"ruszyla": false})
}

// toGra: proces Javy z folderem gry w poleceniu startu.
func toGra(nazwa, polecenie string) bool {
	return strings.HasPrefix(strings.ToLower(nazwa), "java") && strings.Contains(polecenie, "--gameDir")
}
