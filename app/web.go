// Strona aplikacji: lokalny serwer na 127.0.0.1, który otwiera się w przeglądarce.
package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed strona.html
var strona []byte

var stalyLink string

// Jersey 10 (SIL OFL 1.1, LICENSE-jersey-10): krój pikselowy w klimacie Minecrafta.
//
//go:embed jersey-latin.woff2
var krojLatin []byte

//go:embed jersey-latin-ext.woff2
var krojLatinExt []byte

type plikWidoku struct {
	Plik    string `json:"plik"`
	Rozmiar int64  `json:"rozmiar"`
}

type stanStrony struct {
	Aplikacja string        `json:"aplikacja"`
	Blad      string        `json:"blad,omitempty"`
	Paczka    string        `json:"paczka,omitempty"`
	Wersja    string        `json:"wersja,omitempty"`
	Data      string        `json:"data,omitempty"`
	ModowPacz int           `json:"modowWPaczce"`
	LinkZip   string        `json:"linkZip,omitempty"`
	Gra       *widokGry     `json:"gra,omitempty"`
	Folder    string        `json:"folder"`
	Kandydaci []string      `json:"kandydaci"`
	Uwagi     []string      `json:"uwagi"`
	Inst      *widokInst    `json:"instancja,omitempty"`
	Pamiec    *widokPamieci `json:"pamiec,omitempty"`
	Loader    string        `json:"loader,omitempty"`
	SamCF     bool          `json:"samCF"`
	Graj      bool          `json:"graj"` // da się uruchomić przez CurseForge
	Zgodne    int           `json:"zgodne"`
	Brakujace []plikWidoku  `json:"brakujace"`
	Zmienione []plikWidoku  `json:"zmienione"`
	Zbedne    []plikWidoku  `json:"zbedne"`
	Dodatki   []plikWidoku  `json:"dodatki"`
}

type widokInst struct {
	Nazwa  string `json:"nazwa"`
	Loader string `json:"loader"`
	Mody   int    `json:"mody"`
	Pamiec int    `json:"pamiec"`
}

type widokPamieci struct {
	Ma       int  `json:"ma"`     // z tym CurseForge uruchomi grę, 0 = nie wiadomo
	Wlasna   bool `json:"wlasna"` // własne ustawienie profilu, nie ogólne CurseForge
	Zalecane int  `json:"zalecane"`
	Min      int  `json:"min"`
	Maks     int  `json:"maks"`
	Krok     int  `json:"krok"`
	System   int  `json:"system"`
	CFOtwart bool `json:"cfOtwarty"`
}

// Stan aktualizacji aplikacji: etap "", "pobieram", "gotowe" albo "blad".
type stanAktualizacji struct {
	Etap      string `json:"etap"`
	Obecna    string `json:"obecna"`
	Nowa      string `json:"nowa,omitempty"`
	Bajty     int64  `json:"bajty"`
	Wszystkie int64  `json:"wszystkie"`
	Blad      string `json:"blad,omitempty"`
}

type opcjeStrony struct {
	adres, folder                string
	zmien, otworz, zostan, karta bool
	autoAkt                      bool
	port                         int
}

type widokGry struct {
	Adres  string   `json:"adres"`
	Dziala bool     `json:"dziala"`
	Online int      `json:"online"`
	Max    int      `json:"max"`
	Gracze []string `json:"gracze"`
}

type postepNaprawy struct {
	Trwa      bool     `json:"trwa"`
	Etap      string   `json:"etap,omitempty"`
	Plik      string   `json:"plik"`
	Gotowe    int      `json:"gotowe"`
	Razem     int      `json:"razem"`
	Bajty     int64    `json:"bajty"`
	Wszystkie int64    `json:"wszystkie"`
	Bledy     []string `json:"bledy"`
	Skonczone []string `json:"skonczone"` // pobrane bez błędu, do odhaczania na stronie
}

type aplikacjaWeb struct {
	token string

	praca sync.Mutex // jedno sprawdzanie albo naprawa naraz
	ust   ustawienia
	man   *manifest

	autoAkt bool
	wyd     *wydanie
	restart func() // zamyka serwer strony i uruchamia nową wersję

	mu      sync.Mutex
	akt     stanAktualizacji
	postep  postepNaprawy
	karty   int       // otwarte karty przeglądarki
	ostatni time.Time // kiedy ostatnio ktoś był na stronie
}

func uruchomStrone(o opcjeStrony) int {
	adres, folder, zmien, otworz, port, zostan := o.adres, o.folder, o.zmien, o.otworz, o.port, o.zostan
	a := &aplikacjaWeb{ust: wczytajUstawienia(), ostatni: time.Now(), autoAkt: o.autoAkt}
	a.akt.Obecna = wersjaAplikacji
	if adres != "" {
		a.ust.Adres = strings.TrimRight(adres, "/")
	}
	if a.ust.Adres == "" {
		a.ust.Adres = domyslnyAdres
	}
	if zmien {
		a.ust.Folder = ""
	}
	if folder != "" {
		a.ust.Folder = folder
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		blad(err.Error())
		return 1
	}
	a.token = hex.EncodeToString(b)
	// Do testów: ten sam adres po restarcie, żeby podgląd nie tracił strony.
	if _, err := hex.DecodeString(stalyLink); err == nil && len(stalyLink) == 32 {
		a.token = stalyLink
	}

	// Po aktualizacji stara wersja zwalnia port chwilę przed startem nowej, więc próbuj przez kilka sekund.
	var l net.Listener
	var err error
	for i := 0; i < 25; i++ {
		if l, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil || port == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		blad("Nie mogę uruchomić strony: " + err.Error())
		return 1
	}
	host := l.Addr().String()
	link := "http://" + host + "/?k=" + a.token

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(strona)
	})
	kroj := func(b []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "font/woff2")
			w.Write(b)
		}
	}
	mux.HandleFunc("GET /kroj/latin.woff2", kroj(krojLatin))
	mux.HandleFunc("GET /kroj/latin-ext.woff2", kroj(krojLatinExt))
	mux.HandleFunc("GET /api/stan", a.obsluzStan)
	mux.HandleFunc("POST /api/folder", a.obsluzFolder)
	mux.HandleFunc("POST /api/napraw", a.obsluzNaprawe)
	mux.HandleFunc("POST /api/pamiec", a.obsluzPamiec)
	mux.HandleFunc("POST /api/opcje", a.obsluzOpcje)
	mux.HandleFunc("POST /api/graj", a.obsluzGraj)
	mux.HandleFunc("GET /api/zdarzenia", a.obsluzZdarzenia)
	mux.HandleFunc("GET /api/wersja", func(w http.ResponseWriter, r *http.Request) {
		odpowiedz(w, map[string]string{"aplikacja": wersjaAplikacji})
	})
	mux.HandleFunc("GET /api/aktualizacja", a.obsluzSprawdzenieAktualizacji)
	mux.HandleFunc("POST /api/aktualizuj", a.obsluzAktualizacje)

	a.restart = func() {
		exe, err := plikAplikacji()
		if err != nil {
			return
		}
		_, p, _ := net.SplitHostPort(host)
		arg := append(append([]string{}, os.Args[1:]...), "-port", p, "-staly-link", a.token, "-bez-przegladarki")
		// Nowa wersja startuje pierwsza i czeka na port; wyjście tej zwalnia go od razu.
		c := exec.Command(exe, arg...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			blad("Nie mogę uruchomić nowej wersji: " + err.Error())
			os.Exit(1)
		}
		dobrze("Uruchomiona nowa wersja, zamykam starą.")
		os.Exit(0)
	}

	// Tylko ta maszyna i tylko ktoś, kto zna klucz z adresu (obce strony go nie znają).
	ochrona := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.Query().Get("k") != a.token {
			http.Error(w, "Otwórz stronę z aplikacji Berk Mody.", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})

	if !zostan {
		go a.pilnujZamkniecia()
	}

	naglowek("Berk Mody " + wersjaAplikacji)
	fmt.Println("\nStrona działa pod adresem:\n" + link)
	fmt.Println("\nTo okno zamknie się samo po zamknięciu karty w przeglądarce.")
	if otworz {
		if err := otworzOkno(link, o.karta); err != nil {
			uwaga("Nie mogę otworzyć przeglądarki. Wklej adres ręcznie.")
		}
	}
	if err := http.Serve(l, ochrona); err != nil {
		blad(err.Error())
		return 1
	}
	return 0
}

func otworzPrzegladarke(link string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	case "darwin":
		c = exec.Command("open", link)
	default:
		c = exec.Command("xdg-open", link)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

// Kończy aplikację, gdy nikt już na nią nie patrzy. Trwającej naprawy nie przerywa.
func (a *aplikacjaWeb) pilnujZamkniecia() {
	bylKtos := false
	for range time.Tick(time.Second) {
		a.mu.Lock()
		if a.karty > 0 {
			bylKtos = true
			a.ostatni = time.Now()
		}
		cisza, trwa := time.Since(a.ostatni), a.postep.Trwa
		a.mu.Unlock()
		limit := 5 * time.Minute // przeglądarka jeszcze się nie otworzyła
		if bylKtos {
			limit = 15 * time.Second // karta zamknięta (zapas na odświeżenie)
		}
		if !trwa && cisza > limit {
			os.Exit(0)
		}
	}
}

func (a *aplikacjaWeb) obsluzZdarzenia(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "brak", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	a.mu.Lock()
	a.karty++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.karty--
		a.ostatni = time.Now()
		a.mu.Unlock()
	}()
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	type zdarzenie struct {
		postepNaprawy
		Akt stanAktualizacji `json:"akt"`
	}
	for {
		a.mu.Lock()
		b, _ := json.Marshal(zdarzenie{a.postep, a.akt})
		a.mu.Unlock()
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return
		}
		f.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
		}
	}
}

func odpowiedz(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

// sprawdz buduje cały obraz: serwer modów, serwer gry, instancja, różnice.
func (a *aplikacjaWeb) sprawdz() stanStrony {
	s := stanStrony{Aplikacja: wersjaAplikacji, SamCF: !a.ust.BezCF, Kandydaci: []string{}, Uwagi: []string{},
		Brakujace: []plikWidoku{}, Zmienione: []plikWidoku{}, Zbedne: []plikWidoku{}, Dodatki: []plikWidoku{}}
	m, err := pobierzManifest(a.ust.Adres)
	if err != nil {
		a.man = nil
		s.Blad = "Nie mogę pobrać listy modów. Włącz Tailscale i sprawdź jeszcze raz."
		return s
	}
	a.man = m
	s.Paczka, s.Wersja, s.Data, s.ModowPacz = m.Nazwa, m.Wersja, m.Utworzono, len(m.Mody)
	if m.Paczka != "" {
		s.LinkZip = a.ust.Adres + "/" + sciezkaURL(m.Paczka)
	}
	if m.Serwer != "" {
		s.Gra = &widokGry{Adres: m.Serwer, Gracze: []string{}}
		if st, err := pingMinecraft(m.Serwer); err == nil {
			s.Gra.Dziala, s.Gra.Online, s.Gra.Max = true, st.Online, st.Max
			s.Gra.Gracze = append(s.Gra.Gracze, st.Gracze...)
		}
	}
	inst, kand := wykryjInstancje(a.ust.Folder, m)
	for i, k := range kand {
		if i == 9 {
			break
		}
		s.Kandydaci = append(s.Kandydaci, k.sciezka)
	}
	if inst == "" {
		return s
	}
	wyn, err := porownaj(inst, m)
	if err != nil {
		s.Blad = err.Error()
		return s
	}
	a.ust.Folder = inst
	zapiszUstawienia(a.ust)
	s.Folder, s.Zgodne, s.Graj = inst, wyn.dobre, linkGry(inst) != ""
	s.Inst = &widokInst{Nazwa: filepath.Base(inst), Mody: liczJary(filepath.Join(inst, "mods"))}
	if d, ok := czytajInstancje(inst); ok {
		if d.Nazwa != "" {
			s.Inst.Nazwa = d.Nazwa
		}
		mb, wlasna := pamiecGry(d)
		s.Inst.Loader, s.Inst.Pamiec = d.Loader.Name, mb
		if u := zlyLoader(d, m); u != "" {
			s.Uwagi = append(s.Uwagi, u)
		}
		s.Pamiec = &widokPamieci{Ma: mb, Wlasna: wlasna, Zalecane: m.RamMB, Min: pamiecMin,
			Maks: pamiecMaks(), Krok: pamiecKrok, System: pamiecSystemu(), CFOtwart: curseforgeOtwarty()}
	}
	for _, p := range wyn.brakujace {
		s.Brakujace = append(s.Brakujace, plikWidoku{p.Plik, p.Rozmiar})
	}
	for _, p := range wyn.zmienione {
		s.Zmienione = append(s.Zmienione, plikWidoku{p.Plik, p.Rozmiar})
	}
	for _, n := range wyn.zbedne {
		s.Zbedne = append(s.Zbedne, plikWidoku{Plik: n})
	}
	for _, p := range wyn.dodatki {
		s.Dodatki = append(s.Dodatki, plikWidoku{p.Folder + "/" + p.Plik, p.Rozmiar})
	}
	return s
}

func (a *aplikacjaWeb) obsluzStan(w http.ResponseWriter, r *http.Request) {
	a.praca.Lock()
	defer a.praca.Unlock()
	odpowiedz(w, a.sprawdz())
}

// obsluzPamiec zapisuje pamięć z suwaka we własnym ustawieniu profilu CurseForge.
func (a *aplikacjaWeb) obsluzPamiec(w http.ResponseWriter, r *http.Request) {
	var d struct {
		MB int `json:"mb"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&d) != nil {
		http.Error(w, "Złe dane.", 400)
		return
	}
	if !a.praca.TryLock() {
		http.Error(w, "Trwa sprawdzanie albo naprawa, spróbuj za chwilę.", 409)
		return
	}
	defer a.praca.Unlock()
	if a.ust.Folder == "" {
		http.Error(w, "Najpierw wskaż instancję.", 409)
		return
	}
	if !a.ust.BezCF && d.MB >= pamiecMin && d.MB <= pamiecMaks() {
		if err := zamknijCurseForge(); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
	}
	if err := ustawPamiec(a.ust.Folder, d.MB); err != nil {
		if err == bladZakresu {
			http.Error(w, fmt.Sprintf("Wybierz od %d do %d MB.", pamiecMin, pamiecMaks()), 400)
			return
		}
		if err == bladCFOtwarty {
			http.Error(w, "Najpierw zamknij CurseForge: otwarty nadpisuje pamięć gry przy starcie.", 409)
			return
		}
		http.Error(w, "Nie zapisałem: "+err.Error(), 500)
		return
	}
	odpowiedz(w, a.sprawdz())
}

func (a *aplikacjaWeb) obsluzFolder(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Folder string `json:"folder"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&d) != nil {
		http.Error(w, "Złe dane.", 400)
		return
	}
	f := folderInstancji(d.Folder)
	if f == "" {
		http.Error(w, "W tym folderze nie ma folderu mods.", 400)
		return
	}
	a.praca.Lock()
	defer a.praca.Unlock()
	a.ust.Folder = f
	zapiszUstawienia(a.ust)
	odpowiedz(w, a.sprawdz())
}

func (a *aplikacjaWeb) obsluzNaprawe(w http.ResponseWriter, r *http.Request) {
	if !a.praca.TryLock() {
		http.Error(w, "Już pracuję.", 409)
		return
	}
	defer a.praca.Unlock()
	if a.man == nil || !maMods(a.ust.Folder) {
		http.Error(w, "Najpierw sprawdź mody.", 409)
		return
	}
	wyn, err := porownaj(a.ust.Folder, a.man)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	a.mu.Lock()
	a.postep = postepNaprawy{Trwa: true, Bledy: []string{}, Skonczone: []string{}}
	a.mu.Unlock()
	etap := func(s string) { a.mu.Lock(); a.postep.Etap = s; a.mu.Unlock() }
	defer func() { a.mu.Lock(); a.postep.Trwa = false; a.mu.Unlock() }()
	if !a.ust.BezCF && linkGry(a.ust.Folder) != "" {
		etap("Zamykam CurseForge")
		if err := zamknijCurseForge(); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
	}
	etap("")
	_, przedCzysto := straznik("sprawdz")
	naPostep = func(plik string, gotowe, razem int, bajty, wszystkie int64, err error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		p := &a.postep
		p.Plik, p.Gotowe, p.Razem, p.Bajty, p.Wszystkie = plik, gotowe, razem, bajty, wszystkie
		if err != nil {
			p.Bledy = append(p.Bledy, plik+": "+err.Error())
		} else if plik != "" {
			p.Skonczone = append(p.Skonczone, plik)
		}
	}
	err = napraw(a.ust.Folder, a.ust.Adres, wyn)
	naPostep = nil
	if err != nil {
		http.Error(w, "Nie udało się naprawić. Zamknij grę i spróbuj jeszcze raz. ("+err.Error()+")", 500)
		return
	}
	s := a.sprawdz()
	if u := zatwierdzUStraznika(a.ust.Adres, przedCzysto); u != "" {
		s.Uwagi, s.Graj = append(s.Uwagi, u), false
	}
	odpowiedz(w, s)
}

func liczJary(folder string) int {
	w, _ := filepath.Glob(filepath.Join(folder, "*.jar"))
	return len(w)
}

// ---------- aktualizacja z okienkiem na stronie ----------

func (a *aplikacjaWeb) obsluzSprawdzenieAktualizacji(w http.ResponseWriter, r *http.Request) {
	odp := map[string]any{"obecna": wersjaAplikacji, "jest": false}
	if r.URL.Query().Get("auto") == "1" && !a.autoAkt {
		odpowiedz(w, odp)
		return
	}
	wyd, err := najnowszeWydanie()
	if err != nil {
		odp["blad"] = "Nie mogę sprawdzić. Brak połączenia z GitHubem."
		odpowiedz(w, odp)
		return
	}
	a.mu.Lock()
	a.wyd = wyd
	a.mu.Unlock()
	if wyd != nil {
		odp["jest"], odp["nowa"], odp["rozmiar"] = true, wyd.Wersja, wyd.Rozmiar
	}
	odpowiedz(w, odp)
}

func (a *aplikacjaWeb) obsluzAktualizacje(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	wyd, etap := a.wyd, a.akt.Etap
	a.mu.Unlock()
	if etap == "pobieram" || etap == "gotowe" {
		http.Error(w, "Aktualizacja już trwa.", 409)
		return
	}
	if wyd == nil {
		http.Error(w, "Najpierw sprawdź aktualizacje.", 409)
		return
	}
	// Naprawy modów nie przerywamy. Sprawdzanie trwa kilka sekund, więc na nie czekamy.
	a.mu.Lock()
	naprawa := a.postep.Trwa
	a.mu.Unlock()
	if naprawa {
		http.Error(w, "Trwa naprawa modów. Spróbuj po niej.", 409)
		return
	}
	a.praca.Lock()
	exe, err := plikAplikacji()
	if err != nil {
		a.praca.Unlock()
		http.Error(w, err.Error(), 500)
		return
	}
	a.mu.Lock()
	a.akt = stanAktualizacji{Etap: "pobieram", Obecna: wersjaAplikacji, Nowa: wyd.Wersja, Wszystkie: wyd.Rozmiar}
	krok("Aktualizuję aplikację " + wersjaAplikacji + " -> " + wyd.Wersja)
	a.mu.Unlock()
	go func() {
		ostatnio := time.Time{}
		err := podmien(exe, wyd, func(n, razem int64) {
			if time.Since(ostatnio) < 50*time.Millisecond && n < razem {
				return
			}
			ostatnio = time.Now()
			a.mu.Lock()
			a.akt.Bajty, a.akt.Wszystkie = n, razem
			a.mu.Unlock()
		})
		a.mu.Lock()
		if err != nil {
			a.akt.Etap, a.akt.Blad = "blad", "Nie udało się pobrać nowej wersji ("+err.Error()+")."
			a.mu.Unlock()
			a.praca.Unlock()
			return
		}
		a.akt.Etap, a.akt.Bajty = "gotowe", a.akt.Wszystkie
		a.mu.Unlock()
		// Czas na wybuch w okienku, zanim strona straci połączenie.
		time.Sleep(2500 * time.Millisecond)
		a.restart()
	}()
	odpowiedz(w, map[string]string{"nowa": wyd.Wersja})
}

// ---------- okno aplikacji ----------

// przegladarkiOkna to przeglądarki, które umieją otworzyć stronę jako osobne okno bez kart (--app).
func przegladarkiOkna() []string {
	if runtime.GOOS == "windows" {
		var w []string
		for _, z := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			b := os.Getenv(z)
			if b == "" {
				continue
			}
			for _, s := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`} {
				w = append(w, filepath.Join(b, s))
			}
		}
		return w
	}
	var w []string
	for _, n := range []string{"microsoft-edge", "google-chrome", "chromium", "chromium-browser", "brave", "brave-browser"} {
		if s, err := exec.LookPath(n); err == nil {
			w = append(w, s)
		}
	}
	return w
}

// otworzOkno otwiera stronę w osobnym oknie aplikacji (Edge, Chrome albo Brave).
// Takie okno strona umie zmniejszyć do okienka aktualizacji. Gdy się nie da, zwykła karta.
func otworzOkno(link string, karta bool) error {
	if !karta {
		for _, p := range przegladarkiOkna() {
			if _, err := os.Stat(p); err != nil {
				continue
			}
			c := exec.Command(p, "--app="+link+"&okno=1", "--window-size=640,920", "--no-first-run", "--no-default-browser-check")
			if c.Start() == nil {
				go c.Wait()
				return nil
			}
		}
	}
	return otworzPrzegladarke(link)
}
