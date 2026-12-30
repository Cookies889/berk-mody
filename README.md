# Berk Mody

Aplikacja dla graczy serwera Berk (Minecraft 1.21.1, NeoForge). Po uruchomieniu otwiera stronę w przeglądarce
(działa tylko na Twoim komputerze, pod `127.0.0.1`) i:

1. pobiera z serwera listę modów (`manifest.json` z sumami SHA-1),
2. sprawdza, czy serwer gry działa i kto gra,
3. sama znajduje instancję CurseForge albo Modrinth (albo pyta, którą wybrać),
4. porównuje mody: brakujące i inne pliki pobiera, a mody spoza paczki przenosi do `mody-wylaczone/`,
5. zamyka CurseForge na czas naprawy, potem otwiera go i uruchamia paczkę (do wyłączenia w Opcjach),
6. ostrzega, gdy instancja ma za mało pamięci albo inną wersję NeoForge.

Niczego nie kasuje: zbędne i stare mody trafiają do `mody-wylaczone/<data>/` w folderze instancji.

## Pobieranie

Najnowsza wersja: [Releases](../../releases/latest)

- Windows: `Berk-Mody.exe` (Windows może ostrzec, że plik jest nieznany: „Więcej informacji”, potem „Uruchom mimo to”)
- Linux: `berk-mody-linux` (`chmod +x berk-mody-linux`)

Do połączenia z serwerem potrzebny jest włączony Tailscale.

## Aktualizacja aplikacji

Przy każdym starcie aplikacja sprawdza najnowsze wydanie w tym repozytorium. Gdy jest nowsze,
pobiera je, sprawdza sumę SHA-256, podmienia swój plik i uruchamia się od nowa.

Nowa wersja (dla autora):

```sh
./buduj.sh 1.0.1
gh release create v1.0.1 dist/Berk-Mody.exe dist/berk-mody-linux --title "Berk Mody 1.0.1" --notes "Co nowego"
```

## Opcje

```
-konsola            stara wersja w terminalu, bez przeglądarki
-bez-przegladarki   nie otwieraj przeglądarki, tylko wypisz adres strony
-port <numer>       stały port strony (domyślnie losowy)
-zostan             nie zamykaj się po zamknięciu karty
-sprawdz            tylko sprawdź, niczego nie zmieniaj
-tak                napraw bez pytania (w terminalu)
-zmien              wybierz instancję od nowa
-folder <ścieżka>   wskaż instancję ręcznie
-adres <url>        inny serwer z modami (domyślnie http://100.108.68.76:25580)
-bez-aktualizacji   nie sprawdzaj nowej wersji aplikacji
```

Ustawienia (wybrana instancja, adres) zapisują się w folderze ustawień użytkownika:
`berk-mody/ustawienia.json` (na Windows w AppData\Roaming, na Linuksie w ~/.config).

## Serwer modów (Pi)

- `pi/serwer.py`: oddaje `manifest.json`, `mody/`, `dodatki/` i zip paczki; nową paczkę przyjmuje przez `POST /wgraj` z tokenem.
- `pi/berk-mody.service`: usługa użytkownika systemd (`systemctl --user`), port 25580.
- `pc/wyslij.py`: z zipa paczki CurseForge robi manifest i wysyła wszystko na Pi.
  Po każdej zmianie paczki: `python3 pc/wyslij.py ścieżka/do/paczki.zip`.
