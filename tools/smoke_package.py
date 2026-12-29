"""Teste local com dados sintéticos. Uso: python tools/smoke_package.py ./alece"""
import argparse
import http.cookiejar
import json
import os
import secrets
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path


def verify(url, previous=None):
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                                        urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def post(action, body):
        req = urllib.request.Request(url + "/api/" + action, data=json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json"})
        with opener.open(req, timeout=15) as response:
            return json.load(response)

    initialized = post("status", {})["initialized"]
    if initialized != (previous is not None):
        raise RuntimeError("Estado inesperado da instalação")
    if previous is None:
        password = secrets.token_urlsafe(22)
        post("bootstrap", {"registration": {"Username": "teste", "DisplayName": "Teste",
                                            "Password": password, "Email": "teste@example.test"}})
    else:
        password, profile = previous
    post("login", {"identifier": "teste", "password": password})
    if previous is None:
        post("codes", {})
        profile = post("profile", {"profileData": {"name": "Casa", "timezone": "UTC"}})["id"]
        post("account", {"profile": profile, "account": {
            "name": "Teste", "kind": "bank", "owner": "Teste", "institution": "Banco",
            "currency": "BRL", "opening_balance_cents": "50000", "reference_date": "2026-01-01"}})
    if post("profiles", {})[0]["id"] != profile or post("balances", {
            "profile": profile, "date": "2026-12-01"})["known_subtotal_cents"] != "50000":
        raise RuntimeError("Perfil ou saldo divergente")
    layout = {"date_column": "Data", "description_column": "Descricao", "amount_column": "Valor",
              "delimiter": ";", "encoding": "utf-8-sig", "date_format": "%d/%m/%Y",
              "decimal_separator": ",", "thousands_separator": ".", "invert_sign": False,
              "external_id_column": None}
    query = urllib.parse.urlencode({"profile": profile, "layout": json.dumps(layout)})
    req = urllib.request.Request(url + "/api/preview?" + query,
                                 data=b"Data;Descricao;Valor\n01/01/2026;Teste;12,34\n",
                                 headers={"Content-Type": "application/octet-stream"})
    with opener.open(req, timeout=35) as response:
        if json.load(response)["net_cents"] != "1234":
            raise RuntimeError("Divergência na prévia")

    return password, profile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--fixture", action="store_true", help="Manter dados na pasta temporária do teste Go")
    args = parser.parse_args()
    exe = args.binary.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="alece-smoke-") as directory:
        if args.fixture:
            directory = exe.parent
            if not (directory / ".fixture-alece").is_file() or (directory / "data").exists():
                parser.error("Esperada pasta vazia reservada pelo teste")
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            addr = "127.0.0.1:" + str(sock.getsockname()[1])
        url = "http://" + addr
        env = {k: v for k, v in os.environ.items() if not k.startswith("ALECE_")}
        with subprocess.Popen([exe, "-addr", addr, "-data-dir", directory], cwd=directory,
                              env=env, stderr=subprocess.DEVNULL) as server:
            try:
                for _ in range(100):
                    if server.poll() is not None:
                        raise RuntimeError("O servidor não iniciou")
                    try:
                        with urllib.request.urlopen(url + "/healthz", timeout=1) as response:
                            if response.status == 200 and response.headers.get("X-Alece") == "local":
                                break
                    except urllib.error.URLError:
                        time.sleep(0.1)
                else:
                    raise TimeoutError("Servidor indisponível")
                verify(url)
            finally:
                server.terminate()
                try:
                    server.wait(timeout=40)
                except subprocess.TimeoutExpired:
                    server.kill()
        print("Servidor, autenticação e leitor empacotado OK")


if __name__ == "__main__":
    main()
