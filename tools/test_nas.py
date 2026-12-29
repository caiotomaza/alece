"""Testa uma imagem local com dois contêineres. Uso: python tools/test_nas.py alece-local:dev"""
import argparse
import json
import subprocess
import time
import urllib.error
import urllib.request
from contextlib import contextmanager

from smoke_package import verify


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, timeout=80).strip()


@contextmanager
def running(*args):
    container = docker("run", "--rm", "--pull=never", "-d", "--platform", "linux/amd64",
                       "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
                       "--tmpfs", "/tmp:size=256m,mode=1777", *args)
    try:
        yield container
    finally:
        docker("stop", "--time", "45", container)


def check(image):
    info = json.loads(docker("image", "inspect", image))[0]
    config = info["Config"]
    if (info["Os"], info["Architecture"], config["User"], config["Labels"].get(
            "org.opencontainers.image.licenses"), list(config["Volumes"])) != (
            "linux", "amd64", "10001:10001", "GPL-3.0-only", ["/data"]):
        raise RuntimeError("Metadados de distribuição inesperados")
    image = info["Id"]
    # O processo auxiliar mantém o volume anônimo novo durante a troca.
    with running("--network", "none", "--entrypoint", "sleep", image, "300") as holder:
        previous = None
        for cycle in range(2):
            with running("--volumes-from", holder, "-p", "127.0.0.1::8080", image) as server:
                url = "http://" + docker("port", server, "8080/tcp")
                client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
                for _ in range(100):
                    try:
                        with client.open(url + "/healthz", timeout=2) as response:
                            if response.status == 200 and response.headers.get("X-Alece") == "local":
                                break
                    except OSError:
                        pass
                    time.sleep(.2)
                else:
                    raise TimeoutError("Servidor indisponível")
                previous = verify(url, previous)
                docker("exec", server, "python", "-c", """
import sqlite3, zipfile, pathlib, os
assert os.getuid() == 10001
for name in ['LICENSE','THIRD-PARTY.txt']:
    assert (pathlib.Path('/opt/alece') / name).stat().st_size > 1000
with sqlite3.connect('file:/data/alece.db?mode=ro', uri=True) as db:
    assert db.execute('SELECT count(*) FROM profiles').fetchone()[0] == 1
    assert db.execute('PRAGMA integrity_check').fetchone()[0] == 'ok'
    assert not db.execute('PRAGMA foreign_key_check').fetchall()
""")
            docker("exec", holder, "python", "-c", """
import glob,zipfile
with zipfile.ZipFile(glob.glob('/data/backups/*.zip')[0]) as archive:
    assert archive.testzip() is None and 'alece.db' in archive.namelist()
""")
            print(f"Ciclo {cycle+1} OK. Perfil, R$ 500,00, prévia, integridade e backup.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("image", help="Imagem AMD64 já construída no Docker local")
    check(parser.parse_args().image)
