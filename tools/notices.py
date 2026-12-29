"""Gera avisos com os módulos instalados. Uso: python tools/notices.py pasta."""
import argparse
import importlib.metadata as metadata
import json
import re
import subprocess
import sys
import sysconfig
from pathlib import Path


def generate(root, cache, goroot, python_license):
    yield "ALECE | GPL-3.0-only | Copyright (C) 2026 Caio Tomaz e contribuidores do ALECE"
    yield "O arquivo LICENSE contém os termos do projeto. Os componentes abaixo têm termos próprios."

    def include(label, paths):
        items = sorted(p for p in paths if p.is_file())
        if not items:
            raise ValueError(f"Aviso ausente para {label}")
        for p in items:
            try:
                body = p.read_text(encoding="utf-8-sig")
            except UnicodeDecodeError:
                body = p.read_text(encoding="latin-1")
            yield f"=== {label} / {p.name} ===\n{body.strip()}"

    go_licenses = [p for p in (goroot / "LICENSE", Path("/usr/share/licenses/go/LICENSE")) if p.is_file()]
    yield from include("Go", go_licenses[:1])
    mods = re.findall(r"^\s*([\w./-]+) (v\S+)", (root / "go.mod").read_text(), re.M)
    if not mods:
        raise ValueError("go.mod sem módulos")
    for name, version in mods:
        yield from include(f"{name} {version}", (cache / f"{name}@{version}").glob("LICENSE*"))
    packages = json.loads((root / "web/package-lock.json").read_text("utf8"))["packages"]
    for key, pkg in sorted(packages.items()):
        if not key or pkg.get("dev"):
            continue
        paths = (root / "web" / key).glob("LICENSE*")
        if key.endswith("/@vue/devtools-api") and pkg["version"] == "6.6.4":
            paths = [root / "docs/assets/vue-devtools-6-license.txt"]
        yield from include(f"{key} {pkg['version']}", paths)
    yield from include("Python " + sys.version.split()[0], [python_license])
    for name in ("openpyxl", "et_xmlfile", "pdfplumber", "pdfminer.six", "pillow",
                 "pypdfium2", "charset-normalizer", "cryptography", "cffi", "pycparser"):
        d = metadata.distribution(name)
        paths = (Path(d.locate_file(f)) for f in d.files
                 if re.search(r"/(licen[cs]e|copying|notice|authors)", str(f), re.I))
        yield from include(f"{d.name} {d.version}", paths)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--container", action="store_true")
    args = parser.parse_args()
    if args.container:
        cache, goroot = Path("/go/pkg/mod"), Path("/usr/local/go")
    else:
        env = json.loads(subprocess.check_output(["go", "env", "-json", "GOMODCACHE", "GOROOT"]))
        cache, goroot = Path(env["GOMODCACHE"]), Path(env["GOROOT"])
    if sys.platform == "win32":
        license_path = Path(sys.base_prefix) / "LICENSE.txt"
    else:
        py_candidates = (
            Path(sysconfig.get_path("stdlib")) / "LICENSE.txt",
            Path("/usr/share/licenses/python/LICENSE"),
        )
        license_path = next((p for p in py_candidates if p.is_file()), py_candidates[0])
    parts = generate(Path.cwd(), cache, goroot, license_path)
    (args.output / "THIRD-PARTY.txt").write_text("\n\n".join(parts) + "\n", encoding="utf8", newline="\n")
