#!/usr/bin/env python3
"""Wysyła paczkę Berka na Pi: z zipa CurseForge robi manifest.json z sumami SHA-1,
pakuje mody, dodatki i samą paczkę do tar i wgrywa przez POST /wgraj.

Użycie: python3 wyslij.py [paczka.zip] [--adres http://100.108.68.76:25580] [--sucho]
Token wgrywania leży w ~/.config/berk-mody/token-wgrywania."""
import argparse, hashlib, io, json, os, sys, tarfile, tempfile, time, urllib.request, zipfile

DOMYSLNA = os.path.expanduser("~/Pulpit/minecraft_vps/berk-121/Berk-1.21.1-smoki-curseforge.zip")
p = argparse.ArgumentParser()
p.add_argument("paczka", nargs="?", default=DOMYSLNA)
p.add_argument("--adres", default="http://100.108.68.76:25580")
p.add_argument("--serwer-gry", default="100.108.68.76:25566")
p.add_argument("--ram", type=int, default=6144)
p.add_argument("--sucho", action="store_true", help="tylko zbuduj archiwum, nie wysyłaj")
a = p.parse_args()
CONFIG_DODATKI = {"DistantHorizons.toml"}

z = zipfile.ZipFile(a.paczka)
cf = json.loads(z.read("manifest.json"))
if cf.get("files"):
    sys.exit("Paczka ma odnośniki do CurseForge (files). Aplikacja obsługuje tylko mody w overrides/mods.")
loader = next((l["id"] for l in cf["minecraft"]["modLoaders"] if l.get("primary")), "")

mody, dodatki = [], []
tar_plik = tempfile.NamedTemporaryFile(suffix=".tar", delete=False)
with tarfile.open(fileobj=tar_plik, mode="w") as t:
    def dodaj(nazwa, dane):
        info = tarfile.TarInfo(nazwa)
        info.size, info.mtime, info.mode = len(dane), int(time.time()), 0o644
        t.addfile(info, io.BytesIO(dane))

    for i in z.infolist():
        if i.is_dir() or not i.filename.startswith("overrides/"):
            continue
        czesci = i.filename.split("/")
        # Menu główne (FancyMenu) ma podfoldery. Aplikacja graczy traktuje je jak dodatki:
        # pobiera tylko brakujące pliki, więc nie nadpisuje ustawień gracza.
        if czesci[1:3] == ["config", "fancymenu"] and ".." not in czesci:
            folder, plik = "/".join(czesci[1:-1]), czesci[-1]
            dane = z.read(i)
            dodatki.append({"folder": folder, "plik": plik, "sha1": hashlib.sha1(dane).hexdigest(), "rozmiar": len(dane)})
            dodaj(f"dodatki/{folder}/{plik}", dane)
            continue
        if len(czesci) != 3:
            continue
        folder, plik = czesci[1], czesci[2]
        # Wybrane pliki ustawień (lżejsze Distant Horizons): też jak dodatki, czyli tylko gdy ich brakuje,
        # więc gracz, który już ustawił coś po swojemu, zostaje przy swoim.
        if folder == "config" and plik in CONFIG_DODATKI:
            dane = z.read(i)
            dodatki.append({"folder": folder, "plik": plik, "sha1": hashlib.sha1(dane).hexdigest(), "rozmiar": len(dane)})
            dodaj(f"dodatki/{folder}/{plik}", dane)
            continue
        if folder == "mods" and plik.endswith(".jar"):
            dane = z.read(i)
            mody.append({"plik": plik, "sha1": hashlib.sha1(dane).hexdigest(), "rozmiar": len(dane)})
            dodaj("mody/" + plik, dane)
        elif folder in ("resourcepacks", "shaderpacks"):
            dane = z.read(i)
            dodatki.append({"folder": folder, "plik": plik, "sha1": hashlib.sha1(dane).hexdigest(), "rozmiar": len(dane)})
            dodaj(f"dodatki/{folder}/{plik}", dane)

    nazwa_paczki = os.path.basename(a.paczka)
    with open(a.paczka, "rb") as f:
        dodaj(nazwa_paczki, f.read())

    manifest = {
        "nazwa": cf["name"], "wersja": cf["version"], "minecraft": cf["minecraft"]["version"],
        "loader": loader, "serwer": a.serwer_gry, "ramZalecany": a.ram,
        "utworzono": time.strftime("%Y-%m-%d %H:%M"), "paczka": nazwa_paczki,
        "mody": sorted(mody, key=lambda m: m["plik"].lower()), "dodatki": dodatki,
    }
    dodaj("manifest.json", json.dumps(manifest, ensure_ascii=False, indent=1).encode())
tar_plik.close()

rozmiar = os.path.getsize(tar_plik.name)
print(f"{cf['name']} {cf['version']}: {len(mody)} modów, {len(dodatki)} dodatków, archiwum {rozmiar/2**20:.0f} MB")
if a.sucho:
    print("Archiwum:", tar_plik.name)
    sys.exit(0)

token = open(os.path.expanduser("~/.config/berk-mody/token-wgrywania")).read().strip()
with open(tar_plik.name, "rb") as f:
    req = urllib.request.Request(a.adres + "/wgraj", data=f, method="POST",
                                 headers={"X-Token": token, "Content-Length": str(rozmiar),
                                          "Content-Type": "application/x-tar"})
    start = time.time()
    with urllib.request.urlopen(req, timeout=1800) as r:
        print("Pi:", r.read().decode().strip(), f"({time.time()-start:.0f} s)")
os.unlink(tar_plik.name)
