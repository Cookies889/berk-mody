#!/usr/bin/env python3
"""Serwer modów Berka na Pi: oddaje manifest.json i pliki modów (GET),
a nową paczkę przyjmuje przez POST /wgraj (archiwum tar, nagłówek X-Token)."""
import hmac, http.server, os, shutil, socketserver, sys, tarfile, tempfile, time

KORZEN = os.environ.get("BERK_MODY_KORZEN") or os.path.expanduser("~/berk-mody")
WWW = os.path.join(KORZEN, "www")
TOKEN = open(os.path.join(KORZEN, "token")).read().strip()
ADRES = sys.argv[1] if len(sys.argv) > 1 else "0.0.0.0"
PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 25580


class Obsluga(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a, **k):
        super().__init__(*a, directory=WWW, **k)

    def list_directory(self, path):
        self.send_error(404)

    def end_headers(self):
        if self.path.endswith("manifest.json"):
            self.send_header("Cache-Control", "no-store")
        super().end_headers()

    def do_POST(self):
        if self.path != "/wgraj" or not hmac.compare_digest(self.headers.get("X-Token", ""), TOKEN):
            self.send_error(403)
            return
        dlugosc = int(self.headers.get("Content-Length", "0"))
        nowy = tempfile.mkdtemp(prefix="www-", dir=KORZEN)
        try:
            with tempfile.TemporaryFile(dir=KORZEN) as f:
                zostalo = dlugosc
                while zostalo > 0:
                    kawalek = self.rfile.read(min(1 << 20, zostalo))
                    if not kawalek:
                        raise IOError("przerwane wysyłanie")
                    f.write(kawalek)
                    zostalo -= len(kawalek)
                f.seek(0)
                with tarfile.open(fileobj=f) as t:
                    t.extractall(nowy, filter="data")
            if not os.path.isfile(os.path.join(nowy, "manifest.json")):
                raise IOError("brak manifest.json w archiwum")
            os.chmod(nowy, 0o755)
            stary = WWW + ".stary-" + time.strftime("%Y%m%d%H%M%S")
            if os.path.isdir(WWW):
                os.rename(WWW, stary)
            os.rename(nowy, WWW)
            shutil.rmtree(stary, ignore_errors=True)
        except Exception as e:
            shutil.rmtree(nowy, ignore_errors=True)
            self.send_error(400, str(e))
            return
        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"ok\n")


class Serwer(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True


os.makedirs(WWW, exist_ok=True)
Serwer((ADRES, PORT), Obsluga).serve_forever()
