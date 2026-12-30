// Berk Mody: sprawdza mody w instancji Minecrafta i porównuje je z listą na serwerze (Pi).
// Brakujące i zmienione mody pobiera z serwera, zbędne przenosi do folderu mody-wylaczone.
package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// wersjaAplikacji ustawia build: -ldflags "-X main.wersjaAplikacji=1.0.1"
var wersjaAplikacji = "1.2.0"

const domyslnyAdres = "http://100.108.68.76:25580"

type plikPaczki struct {
	Folder  string `json:"folder"`
	Plik    string `json:"plik"`
	Sha1    string `json:"sha1"`
	Rozmiar int64  `json:"rozmiar"`
}

type manifest struct {
	Nazwa     string       `json:"nazwa"`
	Wersja    string       `json:"wersja"`
	Minecraft string       `json:"minecraft"`
	Loader    string       `json:"loader"`
	Serwer    string       `json:"serwer"`
	RamMB     int          `json:"ramZalecany"`
	Utworzono string       `json:"utworzono"`
	Mody      []plikPaczki `json:"mody"`
	Dodatki   []plikPaczki `json:"dodatki"`
	Paczka    string       `json:"paczka"`
}

type ustawienia struct {
	Adres  string `json:"adres"`
	Folder string `json:"folder"`
	BezCF  bool   `json:"bezCurseForge,omitempty"` // wyłączone samo zamykanie i start gry
}

var wejscie = bufio.NewReader(os.Stdin)

func main() {
	wlaczKolory()
	adres := flag.String("adres", "", "adres serwera z modami, np. "+domyslnyAdres)
	folder := flag.String("folder", "", "folder instancji Minecrafta (ten z folderem mods)")
	zmien := flag.Bool("zmien", false, "wybierz instancję od nowa")
	tylko := flag.Bool("sprawdz", false, "tylko sprawdź, niczego nie zmieniaj")
	tak := flag.Bool("tak", false, "napraw bez pytania")
	bezAkt := flag.Bool("bez-aktualizacji", false, "nie sprawdzaj nowej wersji aplikacji")
	konsola := flag.Bool("konsola", false, "stara wersja w oknie terminala, bez przeglądarki")
	bezPrzegladarki := flag.Bool("bez-przegladarki", false, "uruchom stronę, ale nie otwieraj przeglądarki")
	port := flag.Int("port", 0, "stały port strony (domyślnie losowy)")
	zostan := flag.Bool("zostan", false, "nie zamykaj się po zamknięciu karty")
	karta := flag.Bool("karta", false, "otwórz stronę w zwykłej karcie przeglądarki zamiast w osobnym oknie")
	flag.StringVar(&stalyLink, "staly-link", "", "do testów: stała końcówka adresu strony (32 znaki hex)")
	flag.StringVar(&zrodloAktualizacji, "zrodlo-aktualizacji", zrodloAktualizacji, "do testów: adres z opisem najnowszego wydania")
	flag.Parse()

	if !*konsola && !*tylko && !*tak {
		// W trybie strony aktualizację sprawdza i pokazuje strona (okno z postępem).
		if exe, err := plikAplikacji(); err == nil {
			os.Remove(exe + ".stara")
		}
		os.Exit(uruchomStrone(opcjeStrony{adres: *adres, folder: *folder, zmien: *zmien, otworz: !*bezPrzegladarki,
			port: *port, zostan: *zostan, autoAkt: !*bezAkt, karta: *karta}))
	}

	if !*bezAkt {
		if kod, uruchomiona := aktualizuj(); uruchomiona {
			os.Exit(kod)
		}
	}

	kod := uruchom(*adres, *folder, *zmien, *tylko, *tak)
	if !*tak {
		fmt.Print("\nNaciśnij Enter, żeby zamknąć.")
		wejscie.ReadString('\n')
	}
	os.Exit(kod)
}

func uruchom(adresFlaga, folderFlaga string, zmien, tylkoSprawdz, bezPytania bool) int {
	ust := wczytajUstawienia()
	if adresFlaga != "" {
		ust.Adres = strings.TrimRight(adresFlaga, "/")
	}
	if ust.Adres == "" {
		ust.Adres = domyslnyAdres
	}
	if zmien {
		ust.Folder = ""
	}
	if folderFlaga != "" {
		ust.Folder = folderFlaga
	}

	naglowek("Berk Mody " + wersjaAplikacji)

	// 1. Lista modów z serwera
	krok("Pobieram listę modów z serwera")
	m, err := pobierzManifest(ust.Adres)
	if err != nil {
		blad("Nie mogę pobrać listy modów z " + ust.Adres)
		fmt.Println("   " + szary(err.Error()))
		fmt.Println("   Sprawdź, czy Tailscale jest włączony i zalogowany, i uruchom jeszcze raz.")
		return 1
	}
	dobrze(fmt.Sprintf("%s %s: mody w paczce: %d (lista z %s)", m.Nazwa, m.Wersja, len(m.Mody), m.Utworzono))

	// 2. Czy serwer gry działa
	if m.Serwer != "" {
		krok("Sprawdzam serwer gry " + m.Serwer)
		st, err := pingMinecraft(m.Serwer)
		if err != nil {
			uwaga("Serwer gry nie odpowiada: " + err.Error())
		} else {
			gracze := ""
			if len(st.Gracze) > 0 {
				gracze = ": " + strings.Join(st.Gracze, ", ")
			}
			dobrze(fmt.Sprintf("Serwer działa, %s, graczy %d/%d%s", st.Wersja, st.Online, st.Max, gracze))
		}
	}

	// 3. Instancja
	krok("Szukam instancji Minecrafta")
	inst, err := wybierzInstancje(ust.Folder, m)
	if err != nil {
		blad(err.Error())
		if m.Paczka != "" {
			fmt.Println("   Najpierw zaimportuj paczkę w CurseForge (Create Custom Profile > Import):")
			fmt.Println("   " + ust.Adres + "/" + sciezkaURL(m.Paczka))
		}
		return 1
	}
	ust.Folder = inst
	zapiszUstawienia(ust)
	dobrze("Instancja: " + inst)
	for _, u := range sprawdzInstancje(inst, m) {
		uwaga(u)
	}

	// 4. Porównanie
	krok("Porównuję mody")
	wynik, err := porownaj(inst, m)
	if err != nil {
		blad(err.Error())
		return 1
	}
	wynik.wypisz()

	if wynik.pusty() {
		fmt.Println()
		dobrze(zielony("Wszystko się zgadza. Możesz grać."))
		return 0
	}
	if tylkoSprawdz {
		fmt.Println()
		uwaga("Tryb tylko sprawdzania: niczego nie zmieniłem.")
		return 2
	}
	if !bezPytania {
		fmt.Print("\n" + pogrub("Naprawić teraz? [T/n] "))
		odp, _ := wejscie.ReadString('\n')
		odp = strings.ToLower(strings.TrimSpace(odp))
		if odp == "n" || odp == "nie" {
			uwaga("Niczego nie zmieniłem.")
			return 2
		}
	}

	// 5. Naprawa
	if err := napraw(inst, ust.Adres, wynik); err != nil {
		blad(err.Error())
		fmt.Println("   Jeśli gra jest włączona, zamknij ją i uruchom tę aplikację jeszcze raz.")
		return 1
	}
	krok("Sprawdzam jeszcze raz")
	po, err := porownaj(inst, m)
	if err != nil || !po.pusty() {
		if err == nil {
			po.wypisz()
		}
		blad("Coś się nie zgadza po naprawie. Uruchom aplikację jeszcze raz.")
		return 1
	}
	fmt.Println()
	dobrze(zielony("Gotowe. Mody zgadzają się z serwerem. Możesz grać."))
	return 0
}

// ---------- manifest ----------

var klient = &http.Client{Timeout: 0}

func pobierzManifest(adres string) (*manifest, error) {
	c := &http.Client{Timeout: 15 * time.Second}
	r, err := c.Get(adres + "/manifest.json")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("serwer odpowiedział %s", r.Status)
	}
	var m manifest
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		return nil, fmt.Errorf("zła lista modów: %v", err)
	}
	if len(m.Mody) == 0 {
		return nil, errors.New("lista modów na serwerze jest pusta")
	}
	return &m, nil
}

func sciezkaURL(p string) string {
	czesci := strings.Split(p, "/")
	for i, c := range czesci {
		czesci[i] = url.PathEscape(c)
	}
	return strings.Join(czesci, "/")
}

// ---------- instancja ----------

type kandydat struct {
	sciezka string
	trafien int
}

func folderyStartowe() []string {
	dom, _ := os.UserHomeDir()
	var f []string
	for _, dok := range []string{"", "Documents", "Dokumenty", filepath.Join("OneDrive", "Documents"), filepath.Join("OneDrive", "Dokumenty")} {
		f = append(f, filepath.Join(dom, dok, "curseforge", "minecraft", "Instances"))
	}
	if ad := os.Getenv("APPDATA"); ad != "" {
		f = append(f, filepath.Join(ad, "ModrinthApp", "profiles"), filepath.Join(ad, "com.modrinth.theseus", "profiles"))
	}
	f = append(f,
		filepath.Join(dom, ".local", "share", "ModrinthApp", "profiles"),
		filepath.Join(dom, "Library", "Application Support", "ModrinthApp", "profiles"),
	)
	for _, l := range "DEFGH" {
		f = append(f, string(l)+`:\curseforge\minecraft\Instances`)
	}
	return f
}

func znajdzKandydatow(m *manifest) []kandydat {
	wzor := map[string]bool{}
	for _, p := range m.Mody {
		wzor[p.Plik] = true
	}
	widziane := map[string]bool{}
	var wynik []kandydat
	for _, start := range folderyStartowe() {
		wpisy, err := os.ReadDir(start)
		if err != nil {
			continue
		}
		for _, w := range wpisy {
			if !w.IsDir() {
				continue
			}
			s := filepath.Join(start, w.Name())
			if widziane[s] {
				continue
			}
			widziane[s] = true
			mody, err := os.ReadDir(filepath.Join(s, "mods"))
			if err != nil {
				continue
			}
			n := 0
			for _, md := range mody {
				if wzor[md.Name()] {
					n++
				}
			}
			if strings.Contains(strings.ToLower(w.Name()), "berk") {
				n += 5
			}
			wynik = append(wynik, kandydat{s, n})
		}
	}
	sort.Slice(wynik, func(i, j int) bool { return wynik[i].trafien > wynik[j].trafien })
	return wynik
}

func maMods(s string) bool {
	st, err := os.Stat(filepath.Join(s, "mods"))
	return err == nil && st.IsDir()
}

func wybierzInstancje(zapisana string, m *manifest) (string, error) {
	wybrana, k := wykryjInstancje(zapisana, m)
	if wybrana != "" {
		return wybrana, nil
	}
	if len(k) == 0 {
		fmt.Println("   Nie znalazłem żadnej instancji CurseForge ani Modrinth.")
	} else {
		fmt.Println("   Którą instancją grasz na Berku?")
		for i, c := range k {
			if i >= 9 {
				break
			}
			fmt.Printf("   %d. %s\n", i+1, c.sciezka)
		}
	}
	fmt.Print("   Wpisz numer albo wklej ścieżkę folderu instancji: ")
	odp, _ := wejscie.ReadString('\n')
	odp = strings.Trim(strings.TrimSpace(odp), `"`)
	if n, err := strconv.Atoi(odp); err == nil && n >= 1 && n <= len(k) && n <= 9 {
		return k[n-1].sciezka, nil
	}
	if odp != "" && maMods(odp) {
		return odp, nil
	}
	if odp != "" && filepath.Base(odp) == "mods" && maMods(filepath.Dir(odp)) {
		return filepath.Dir(odp), nil
	}
	return "", errors.New("nie wybrano instancji z folderem mods")
}

// wykryjInstancje zwraca pewną instancję (albo "") i listę kandydatów.
func wykryjInstancje(zapisana string, m *manifest) (string, []kandydat) {
	k := znajdzKandydatow(m)
	if zapisana != "" && maMods(zapisana) {
		return zapisana, k
	}
	prog := len(m.Mody) / 3
	if len(k) > 0 && k[0].trafien >= prog && (len(k) == 1 || k[0].trafien > k[1].trafien*2) {
		return k[0].sciezka, k
	}
	return "", k
}

// folderInstancji przyjmuje ścieżkę instancji albo jej folderu mods.
func folderInstancji(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"`)
	if s == "" {
		return ""
	}
	if maMods(s) {
		return filepath.Clean(s)
	}
	if filepath.Base(s) == "mods" && maMods(filepath.Dir(s)) {
		return filepath.Dir(s)
	}
	return ""
}

// Ustawienia instancji CurseForge z minecraftinstance.json.
type daneInstancji struct {
	Nazwa        string `json:"name"`
	Guid         string `json:"guid"`
	Pamiec       int    `json:"allocatedMemory"`
	WlasnaPamiec bool   `json:"isMemoryOverride"`
	Loader       struct {
		Name string `json:"name"`
	} `json:"baseModLoader"`
}

func czytajInstancje(inst string) (d daneInstancji, ok bool) {
	b, err := os.ReadFile(filepath.Join(inst, "minecraftinstance.json"))
	if err != nil {
		return d, false
	}
	return d, json.Unmarshal(b, &d) == nil
}

// zlyLoader zwraca ostrzeżenie, gdy instancja ma inny loader niż serwer.
func zlyLoader(d daneInstancji, m *manifest) string {
	if m.Loader != "" && d.Loader.Name != "" && d.Loader.Name != m.Loader {
		return "Instancja ma " + d.Loader.Name + ", a serwer " + m.Loader + ". Zaimportuj paczkę od nowa."
	}
	return ""
}

// Ostrzeżenia o ustawieniach instancji CurseForge (wersja NeoForge, pamięć).
func sprawdzInstancje(inst string, m *manifest) (uwagi []string) {
	d, ok := czytajInstancje(inst)
	if !ok {
		return
	}
	if u := zlyLoader(d, m); u != "" {
		uwagi = append(uwagi, u)
	}
	if mb, _ := pamiecGry(d); m.RamMB > 0 && mb > 0 && mb < m.RamMB {
		uwagi = append(uwagi, fmt.Sprintf("Gra dostaje %d MB pamięci, zalecane %d MB. Ustaw suwakiem w oknie aplikacji (bez -konsola).", mb, m.RamMB))
	}
	return
}

// ---------- porównanie ----------

type wynikPorownania struct {
	brakujace []plikPaczki
	zmienione []plikPaczki
	zbedne    []string
	dodatki   []plikPaczki
	dobre     int
}

func (w *wynikPorownania) pusty() bool {
	return len(w.brakujace)+len(w.zmienione)+len(w.zbedne)+len(w.dodatki) == 0
}

func (w *wynikPorownania) wypisz() {
	dobrze(fmt.Sprintf("Zgodne mody: %d", w.dobre))
	if len(w.brakujace) > 0 {
		blad(fmt.Sprintf("Brakujące mody: %d (pobiorę):", len(w.brakujace)))
		for _, p := range w.brakujace {
			fmt.Println("     + " + p.Plik)
		}
	}
	if len(w.zmienione) > 0 {
		blad(fmt.Sprintf("Inne pliki niż na serwerze: %d (podmienię):", len(w.zmienione)))
		for _, p := range w.zmienione {
			fmt.Println("     ~ " + p.Plik)
		}
	}
	if len(w.zbedne) > 0 {
		uwaga(fmt.Sprintf("Mody spoza paczki: %d (przeniosę do mody-wylaczone):", len(w.zbedne)))
		for _, p := range w.zbedne {
			fmt.Println("     - " + p)
		}
	}
	if len(w.dodatki) > 0 {
		uwaga(fmt.Sprintf("Brakujące dodatki (paczki zasobów, shadery): %d (pobiorę):", len(w.dodatki)))
		for _, p := range w.dodatki {
			fmt.Println("     + " + p.Folder + "/" + p.Plik)
		}
	}
}

func sha1Pliku(s string) (string, error) {
	f, err := os.Open(s)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func porownaj(inst string, m *manifest) (*wynikPorownania, error) {
	folderMods := filepath.Join(inst, "mods")
	wpisy, err := os.ReadDir(folderMods)
	if err != nil {
		return nil, fmt.Errorf("nie mogę odczytać %s: %v", folderMods, err)
	}
	lokalne := map[string]bool{}
	for _, w := range wpisy {
		if !w.IsDir() && strings.HasSuffix(strings.ToLower(w.Name()), ".jar") {
			lokalne[w.Name()] = true
		}
	}
	wzor := map[string]bool{}
	w := &wynikPorownania{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, p := range m.Mody {
		wzor[p.Plik] = true
		if !lokalne[p.Plik] {
			w.brakujace = append(w.brakujace, p)
			continue
		}
		wg.Add(1)
		go func(p plikPaczki) {
			defer wg.Done()
			sem <- struct{}{}
			h, err := sha1Pliku(filepath.Join(folderMods, p.Plik))
			<-sem
			mu.Lock()
			defer mu.Unlock()
			if err != nil || !strings.EqualFold(h, p.Sha1) {
				w.zmienione = append(w.zmienione, p)
			} else {
				w.dobre++
			}
		}(p)
	}
	wg.Wait()
	for n := range lokalne {
		if !wzor[n] {
			w.zbedne = append(w.zbedne, n)
		}
	}
	for _, d := range m.Dodatki {
		if _, err := os.Stat(filepath.Join(inst, d.Folder, d.Plik)); err != nil {
			w.dodatki = append(w.dodatki, d)
		}
	}
	sort.Slice(w.zmienione, func(i, j int) bool { return w.zmienione[i].Plik < w.zmienione[j].Plik })
	sort.Strings(w.zbedne)
	return w, nil
}

// ---------- naprawa ----------

// naPostep (gdy ustawione) dostaje każdy skończony plik; używa go strona.
var naPostep func(plik string, gotowe, razem int, bajty, wszystkie int64, err error)

func napraw(inst, adres string, w *wynikPorownania) error {
	folderMods := filepath.Join(inst, "mods")
	kosz := filepath.Join(inst, "mody-wylaczone", time.Now().Format("2006-01-02_15-04"))

	przenies := func(nazwa string) error {
		if err := os.MkdirAll(kosz, 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(folderMods, nazwa), filepath.Join(kosz, nazwa)); err != nil {
			return fmt.Errorf("nie mogę przenieść %s: %v", nazwa, err)
		}
		return nil
	}

	for _, n := range w.zbedne {
		if err := przenies(n); err != nil {
			return err
		}
	}
	if len(w.zbedne) > 0 {
		dobrze(fmt.Sprintf("Przeniesione mody: %d, do %s", len(w.zbedne), kosz))
	}

	type zadanie struct {
		p      plikPaczki
		cel    string
		stary  bool
		urlPot string
	}
	var zad []zadanie
	for _, p := range w.brakujace {
		zad = append(zad, zadanie{p, filepath.Join(folderMods, p.Plik), false, "mody/" + p.Plik})
	}
	for _, p := range w.zmienione {
		zad = append(zad, zadanie{p, filepath.Join(folderMods, p.Plik), true, "mody/" + p.Plik})
	}
	for _, p := range w.dodatki {
		zad = append(zad, zadanie{p, filepath.Join(inst, p.Folder, p.Plik), false, "dodatki/" + p.Folder + "/" + p.Plik})
	}
	if len(zad) == 0 {
		return nil
	}
	var razem int64
	for _, z := range zad {
		razem += z.p.Rozmiar
	}
	krok(fmt.Sprintf("Pobieram pliki: %d (%s)", len(zad), rozmiar(razem)))

	var mu sync.Mutex
	var pierwszyBlad error
	gotowe := 0
	var bajty int64
	if naPostep != nil {
		naPostep("", 0, len(zad), 0, razem, nil)
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, z := range zad {
		wg.Add(1)
		go func(z zadanie) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			err := pobierz(adres+"/"+sciezkaURL(z.urlPot), z.cel, z.p.Sha1, z.stary, przenies, z.p.Plik)
			mu.Lock()
			defer mu.Unlock()
			gotowe++
			if err == nil {
				bajty += z.p.Rozmiar
			}
			if naPostep != nil {
				naPostep(z.p.Plik, gotowe, len(zad), bajty, razem, err)
			}
			if err != nil {
				if pierwszyBlad == nil {
					pierwszyBlad = err
				}
				fmt.Printf("   %s [%d/%d] %s: %v\n", czerwony("[!!]"), gotowe, len(zad), z.p.Plik, err)
				return
			}
			fmt.Printf("   %s [%d/%d] %s %s\n", zielony("[OK]"), gotowe, len(zad), z.p.Plik, szary(rozmiar(z.p.Rozmiar)))
		}(z)
	}
	wg.Wait()
	return pierwszyBlad
}

func pobierz(adres, cel, sha string, stary bool, przenies func(string) error, nazwa string) error {
	if err := os.MkdirAll(filepath.Dir(cel), 0o755); err != nil {
		return err
	}
	tymczasowy := cel + ".pobieranie"
	var ostatni error
	for proba := 0; proba < 3; proba++ {
		ostatni = func() error {
			r, err := klient.Get(adres)
			if err != nil {
				return err
			}
			defer r.Body.Close()
			if r.StatusCode != 200 {
				return fmt.Errorf("serwer: %s", r.Status)
			}
			f, err := os.Create(tymczasowy)
			if err != nil {
				return err
			}
			h := sha1.New()
			_, err = io.Copy(io.MultiWriter(f, h), r.Body)
			f.Close()
			if err != nil {
				return err
			}
			if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sha) {
				return errors.New("plik uszkodzony w drodze (zła suma)")
			}
			return nil
		}()
		if ostatni == nil {
			break
		}
		os.Remove(tymczasowy)
	}
	if ostatni != nil {
		return ostatni
	}
	if stary {
		if err := przenies(nazwa); err != nil {
			os.Remove(tymczasowy)
			return err
		}
	}
	return os.Rename(tymczasowy, cel)
}

// ---------- ping serwera Minecraft ----------

type stanSerwera struct {
	Wersja      string
	Online, Max int
	Gracze      []string
}

func pisz(b []byte, v int) []byte {
	u := uint32(v)
	for {
		if u&^0x7F == 0 {
			return append(b, byte(u))
		}
		b = append(b, byte(u&0x7F|0x80))
		u >>= 7
	}
}

func czytajVarInt(r io.ByteReader) (int, error) {
	var w uint32
	for i := 0; i < 5; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		w |= uint32(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return int(int32(w)), nil
		}
	}
	return 0, errors.New("zły varint")
}

func pingMinecraft(adres string) (*stanSerwera, error) {
	host, portS, err := net.SplitHostPort(adres)
	if err != nil {
		host, portS = adres, "25565"
	}
	port, _ := strconv.Atoi(portS)
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, portS), 5*time.Second)
	if err != nil {
		return nil, errors.New("brak połączenia")
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(8 * time.Second))

	var dane []byte
	dane = pisz(dane, 0)
	dane = pisz(dane, 767)
	dane = pisz(dane, len(host))
	dane = append(dane, host...)
	dane = binary.BigEndian.AppendUint16(dane, uint16(port))
	dane = pisz(dane, 1)
	pakiet := pisz(nil, len(dane))
	pakiet = append(pakiet, dane...)
	pakiet = append(pakiet, 1, 0)
	if _, err := c.Write(pakiet); err != nil {
		return nil, err
	}
	r := bufio.NewReader(c)
	if _, err := czytajVarInt(r); err != nil {
		return nil, err
	}
	if _, err := czytajVarInt(r); err != nil {
		return nil, err
	}
	n, err := czytajVarInt(r)
	if err != nil || n <= 0 || n > 4<<20 {
		return nil, errors.New("zła odpowiedź")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	var s struct {
		Version struct {
			Name string `json:"name"`
		} `json:"version"`
		Players struct {
			Online int `json:"online"`
			Max    int `json:"max"`
			Sample []struct {
				Name string `json:"name"`
			} `json:"sample"`
		} `json:"players"`
	}
	if err := json.Unmarshal(buf, &s); err != nil {
		return nil, err
	}
	st := &stanSerwera{Wersja: s.Version.Name, Online: s.Players.Online, Max: s.Players.Max}
	for _, g := range s.Players.Sample {
		st.Gracze = append(st.Gracze, g.Name)
	}
	return st, nil
}

// ---------- ustawienia ----------

func plikUstawien() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "berk-mody", "ustawienia.json")
}

func wczytajUstawienia() ustawienia {
	var u ustawienia
	if p := plikUstawien(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			json.Unmarshal(b, &u)
		}
	}
	return u
}

func zapiszUstawienia(u ustawienia) error {
	p := plikUstawien()
	if p == "" {
		return errors.New("brak folderu ustawień")
	}
	os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(u, "", "  ")
	return os.WriteFile(p, b, 0o644)
}

// ---------- drobne ----------

func nowsza(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func rozmiar(b int64) string {
	switch {
	case b >= 1<<30:
		return strings.Replace(fmt.Sprintf("%.1f GB", float64(b)/(1<<30)), ".", ",", 1)
	case b >= 1<<20:
		return strings.Replace(fmt.Sprintf("%.1f MB", float64(b)/(1<<20)), ".", ",", 1)
	default:
		return fmt.Sprintf("%d kB", b/1024+1)
	}
}

var kolory = true

func kolor(k, s string) string {
	if !kolory {
		return s
	}
	return "\x1b[" + k + "m" + s + "\x1b[0m"
}
func zielony(s string) string  { return kolor("32", s) }
func czerwony(s string) string { return kolor("31", s) }
func zolty(s string) string    { return kolor("33", s) }
func szary(s string) string    { return kolor("90", s) }
func pogrub(s string) string   { return kolor("1", s) }

func naglowek(s string) { fmt.Println(pogrub(s)); fmt.Println(strings.Repeat("=", len([]rune(s)))) }
func krok(s string)     { fmt.Println("\n" + pogrub("> "+s)) }
func dobrze(s string)   { fmt.Println("   " + zielony("[OK]") + " " + s) }
func blad(s string)     { fmt.Println("   " + czerwony("[!!]") + " " + s) }
func uwaga(s string)    { fmt.Println("   " + zolty("[..]") + " " + s) }
